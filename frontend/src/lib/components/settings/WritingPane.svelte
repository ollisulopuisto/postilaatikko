<script lang="ts">
  import { onMount } from 'svelte'
  // @ts-ignore - wailsjs path
  import { GetProofreaderStatus, InstallOrUpdatePunakyna } from '../../../../wailsjs/go/app/App.js'
  import { proofreader } from '$lib/proofread/client'
  import { Button } from '$lib/components/ui/button'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsCheck from './SettingsCheck.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import SpellWordList from '$lib/spellcheck/SpellWordList.svelte'
  import { SPELLCHECK_DICTS } from '$lib/spellcheck/locales'
  import { removeCustomWord } from '$lib/spellcheck/settings'
  import { getSpellcheckCustomWords } from '$lib/stores/settings.svelte'
  import { _, supportedLocales } from '$lib/i18n'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings }: { settings: AppSettings<SettingValues> } = $props()
  const values = $derived(settings.values)

  let proofreaderStatus = $state<{ installed: boolean; error: string; path: string; appVersion?: string } | null>(null)
  onMount(() => { GetProofreaderStatus().then((status: typeof proofreaderStatus) => { proofreaderStatus = status }).catch(() => {}) })

  // Punakynä.app install/update from its signed, notarized release.
  let installing = $state(false)
  let installMessage = $state('')
  let installFailed = $state(false)
  async function installPunakyna() {
    installing = true
    installMessage = ''
    installFailed = false
    try {
      const result = await InstallOrUpdatePunakyna()
      installMessage = result.updated
        ? $_('proofreader.installed', { values: { version: result.version } })
        : $_('proofreader.upToDate', { values: { version: result.version } })
      proofreaderStatus = { installed: true, error: '', path: '', appVersion: result.version }
      proofreader.reset()
    } catch (error) {
      installFailed = true
      installMessage = String(error).includes('no release published yet')
        ? $_('proofreader.noRelease')
        : $_('proofreader.installFailed', { values: { error: String(error) } })
    } finally {
      installing = false
    }
  }

  const dictionaries = SPELLCHECK_DICTS.map(code => ({ code, name: supportedLocales.find(l => l.code === code)?.name ?? code }))
  const chosen = $derived(dictionaries.filter(d => values.dictionaries.includes(d.code)).map(d => d.name).join(', '))
  let dictionariesOpen = $state(false)
  let wordsOpen = $state(false)

  function setDictionary(code: string, on: boolean) {
    void settings.change('dictionaries', on ? [...values.dictionaries, code] : values.dictionaries.filter(c => c !== code))
  }

  const windows = $derived([
    { value: 'inline', label: $_('settings.composerModeInline') },
    { value: 'detached', label: $_('settings.composerModeDetached') },
  ])
  const formats = $derived([
    { value: 'markdown', label: $_('settingsPanes.formatMarkdown') },
    { value: 'rich', label: $_('settings.composerFormatRich') },
  ])

  function setWindow(value: string) {
    void settings.change('composerMode', value)
    if (value === 'detached') void settings.change('mailtoMode', 'detached')
  }
</script>

<SettingsRow id="window" label={$_('settingsPanes.openIn')}>
  {#each windows as option (option.value)}
    <label class="settings-check">
      <input type="radio" name="settings-composer-window" class="accent-primary" checked={values.composerMode === option.value} onchange={() => setWindow(option.value)} />
      <span>{option.label}</span>
    </label>
  {/each}
</SettingsRow>
<SettingsRow id="mailto" label={$_('settings.mailtoMode')} for="settings-mailto">
  <SettingsSelect id="settings-mailto" value={values.mailtoMode} options={windows} onchange={value => void settings.change('mailtoMode', value)} />
</SettingsRow>
<SettingsRow id="format" label={$_('settings.composerFormat')} for="settings-format" help={values.composerFormat === 'markdown' ? $_('settingsPanes.formatMarkdownHelp') : ''}>
  <SettingsSelect id="settings-format" value={values.composerFormat} options={formats} onchange={value => void settings.change('composerFormat', value)} />
</SettingsRow>
<hr />
<SettingsRow id="spelling" label={$_('spellcheck.title')}>
  <SettingsCheck label={$_('settingsPanes.underline')} checked={values.spellcheck} onchange={on => void settings.change('spellcheck', on)} />
  <SettingsCheck label={$_('proofreader.enable')} help={$_('settingsPanes.proofreaderHelp')} disabled={!values.spellcheck} checked={values.proofreader} onchange={on => void settings.change('proofreader', on)} />
  <div class="pl-6">
    {#if proofreaderStatus && !proofreaderStatus.installed}
      <p class="mt-1 text-xs text-amber-500" role="status">{$_('proofreader.notInstalled')}</p>
      <button type="button" class="mt-1.5 rounded-md bg-primary px-2.5 py-1 text-xs font-medium text-primary-foreground disabled:opacity-50" disabled={installing} onclick={installPunakyna}>
        {installing ? $_('proofreader.installing') : $_('proofreader.install')}
      </button>
      <details class="mt-1 text-[11px] text-muted-foreground">
        <summary class="cursor-pointer">{$_('proofreader.terminalInstead')}</summary>
        <code class="mt-1 block select-text whitespace-pre-wrap rounded bg-muted px-2 py-1">brew install libvoikko voikko-fi
uv tool install git+https://github.com/ollisulopuisto/punakyna</code>
      </details>
    {:else if proofreaderStatus?.appVersion}
      <p class="mt-1 text-xs text-muted-foreground">
        {installMessage && !installFailed ? installMessage : $_('proofreader.appVersion', { values: { version: proofreaderStatus.appVersion } })}
        <button type="button" class="ml-1 text-primary hover:underline disabled:opacity-50" disabled={installing} onclick={installPunakyna}>{installing ? $_('proofreader.installing') : $_('proofreader.checkUpdates')}</button>
      </p>
    {/if}
    {#if installMessage && installFailed}
      <p class="mt-1 text-xs text-destructive" role="status">{installMessage}</p>
    {/if}
    {#if proofreaderStatus?.installed && proofreaderStatus?.error}
      <p class="mt-1 text-xs text-destructive" role="alert">{$_('proofreader.failed', { values: { error: proofreaderStatus.error } })}</p>
    {/if}
  </div>
</SettingsRow>
<SettingsRow id="dictionaries" label={$_('spellcheck.languages')}>
  <Button variant="outline" size="sm" class="max-w-full" disabled={!values.spellcheck} onclick={() => { dictionariesOpen = true }}><span class="truncate">{chosen || $_('settingsPanes.none')}…</span></Button>
</SettingsRow>
<SettingsRow id="words" label={$_('settingsPanes.words')}>
  <Button variant="outline" size="sm" disabled={!values.spellcheck} onclick={() => { wordsOpen = true }}>{$_('settingsPanes.editWords')}</Button>
</SettingsRow>

<SettingsSheet bind:open={dictionariesOpen} title={$_('spellcheck.languages')}>
  <p class="settings-help">{$_('spellcheck.languagesHelp')}</p>
  {#each dictionaries as dictionary (dictionary.code)}
    <SettingsCheck label={dictionary.name} checked={values.dictionaries.includes(dictionary.code)} onchange={on => setDictionary(dictionary.code, on)} />
  {/each}
</SettingsSheet>
<SettingsSheet bind:open={wordsOpen} title={$_('spellcheck.addedWords')}>
  <SpellWordList title={$_('spellcheck.addedWords')} words={getSpellcheckCustomWords()} emptyText={$_('spellcheck.noAddedWords')} removeLabel={$_('spellcheck.removeWord')} onRemove={removeCustomWord} />
</SettingsSheet>
