<script lang="ts">
  import Icon from '@iconify/svelte'
  import { InstallOrUpdatePunakyna } from '../../../../wailsjs/go/app/App.js'
  import { proofreader } from '$lib/proofread/client'
  import * as Select from '$lib/components/ui/select'
  import { Label } from '$lib/components/ui/label'
  import Switch from '$lib/components/ui/switch/Switch.svelte'
  import { _ } from '$lib/i18n'
  import { supportedLocales } from '$lib/i18n'
  import { SPELLCHECK_DICTS } from '$lib/spellcheck/locales'
  import { getSpellcheckCustomWords } from '$lib/stores/settings.svelte'
  import { removeCustomWord } from '$lib/spellcheck/settings'
  import SpellWordList from '$lib/spellcheck/SpellWordList.svelte'

  interface Props {
    composerMode: string
    mailtoMode: string
    composerFormat: string
    readReceiptResponsePolicy: string
    spellcheckEnabled: boolean
    spellcheckLanguages: string[]
    proofreaderEnabled: boolean
    proofreaderStatus: { installed: boolean; error: string; path: string; appVersion?: string } | null
    onProofreaderEnabledChange: (value: boolean) => void
    onComposerModeChange: (value: string) => void
    onMailtoModeChange: (value: string) => void
    onFormatChange: (value: string) => void
    onPolicyChange: (value: string) => void
    onSpellcheckEnabledChange: (value: boolean) => void
    onSpellcheckLanguagesChange: (value: string[]) => void
  }

  let {
    composerMode = $bindable(),
    mailtoMode = $bindable(),
    composerFormat = $bindable(),
    readReceiptResponsePolicy = $bindable(),
    spellcheckEnabled = $bindable(),
    spellcheckLanguages = $bindable(),
    proofreaderEnabled = $bindable(),
    proofreaderStatus = null,
    onProofreaderEnabledChange,
    onComposerModeChange,
    onMailtoModeChange,
    onFormatChange,
    onPolicyChange,
    onSpellcheckEnabledChange,
    onSpellcheckLanguagesChange,
  }: Props = $props()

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

  // Dictionaries Aerion ships, with their native display names.
  const dictLanguages = SPELLCHECK_DICTS.map((code) => ({
    code,
    name: supportedLocales.find((l) => l.code === code)?.name ?? code,
  }))

  // Added-words list — read straight from the store (persists immediately on
  // add/remove, independent of the dialog's Save flow).
  const addedWords = $derived(getSpellcheckCustomWords())

  const modeOptions = $derived([
    { value: 'inline', label: $_('settings.composerModeInline') },
    { value: 'detached', label: $_('settings.composerModeDetached') },
  ])

  const formatOptions = $derived([
    { value: 'markdown', label: $_('settings.composerFormatMarkdown') },
    { value: 'rich', label: $_('settings.composerFormatRich') },
  ])

  const readReceiptResponseOptions = $derived([
    { value: 'never', label: $_('settingsGeneral.neverSendReceipts') },
    { value: 'ask', label: $_('settingsGeneral.askEachTime') },
    { value: 'always', label: $_('settingsGeneral.alwaysSendReceipts') },
  ])

  function getModeLabel(mode: string): string {
    return modeOptions.find(o => o.value === mode)?.label ?? mode
  }

  function getPolicyLabel(value: string): string {
    return readReceiptResponseOptions.find(o => o.value === value)?.label ?? value
  }

  function handleComposerModeChange(value: string | undefined) {
    if (!value) return
    composerMode = value
    onComposerModeChange?.(value)
  }

  function handleMailtoModeChange(value: string | undefined) {
    if (!value) return
    mailtoMode = value
    onMailtoModeChange?.(value)
  }

  function getFormatLabel(value: string): string {
    return formatOptions.find(o => o.value === value)?.label ?? value
  }

  function handleFormatChange(value: string | undefined) {
    if (!value) return
    composerFormat = value
    onFormatChange?.(value)
  }

  function handlePolicyChange(value: string | undefined) {
    if (!value) return
    readReceiptResponsePolicy = value
    onPolicyChange?.(value)
  }

  function handleSpellcheckEnabledChange(value: boolean) {
    spellcheckEnabled = value
    onSpellcheckEnabledChange?.(value)
  }

  function handleLangToggle(code: string, on: boolean) {
    const next = on
      ? [...spellcheckLanguages, code]
      : spellcheckLanguages.filter((c) => c !== code)
    spellcheckLanguages = next
    onSpellcheckLanguagesChange?.(next)
  }
</script>

<div class="space-y-6 p-1">
  <div class="space-y-2">
    <Label>{$_('settings.composerMode')}</Label>
    <Select.Root value={composerMode} onValueChange={handleComposerModeChange}>
      <Select.Trigger>
        <Select.Value placeholder={$_('settings.composerMode')}>
          {getModeLabel(composerMode)}
        </Select.Value>
      </Select.Trigger>
      <Select.Content>
        {#each modeOptions as opt (opt.value)}
          <Select.Item value={opt.value} label={opt.label} />
        {/each}
      </Select.Content>
    </Select.Root>
    <p class="text-xs text-muted-foreground">
      {$_('settings.composerModeDescription')}
    </p>
  </div>

  <div class="space-y-2">
    <Label>{$_('settings.mailtoMode')}</Label>
    <Select.Root value={mailtoMode} onValueChange={handleMailtoModeChange}>
      <Select.Trigger>
        <Select.Value placeholder={$_('settings.mailtoMode')}>
          {getModeLabel(mailtoMode)}
        </Select.Value>
      </Select.Trigger>
      <Select.Content>
        {#each modeOptions as opt (opt.value)}
          <Select.Item value={opt.value} label={opt.label} />
        {/each}
      </Select.Content>
    </Select.Root>
    <p class="text-xs text-muted-foreground">
      {$_('settings.mailtoModeDescription')}
    </p>
  </div>

  <div class="space-y-2">
    <Label>{$_('settings.composerFormat')}</Label>
    <Select.Root value={composerFormat} onValueChange={handleFormatChange}>
      <Select.Trigger>
        <Select.Value placeholder={$_('settings.composerFormat')}>
          {getFormatLabel(composerFormat)}
        </Select.Value>
      </Select.Trigger>
      <Select.Content>
        {#each formatOptions as opt (opt.value)}
          <Select.Item value={opt.value} label={opt.label} />
        {/each}
      </Select.Content>
    </Select.Root>
    <p class="text-xs text-muted-foreground">
      {$_('settings.composerFormatDescription')}
    </p>
  </div>

  <!-- Divider -->
  <div class="border-t border-border"></div>

  <!-- Read Receipts Section -->
  <div class="space-y-4">
    <h3 class="text-sm font-medium flex items-center gap-2">
      <Icon icon="mdi:email-check-outline" class="w-4 h-4" />
      {$_('settingsGeneral.readReceipts')}
    </h3>

    <div class="space-y-2">
      <Label>{$_('settingsGeneral.readReceiptPolicy')}</Label>
      <Select.Root value={readReceiptResponsePolicy} onValueChange={handlePolicyChange}>
        <Select.Trigger>
          <Select.Value placeholder={$_('settingsGeneral.selectPolicy')}>
            {getPolicyLabel(readReceiptResponsePolicy)}
          </Select.Value>
        </Select.Trigger>
        <Select.Content>
          {#each readReceiptResponseOptions as opt (opt.value)}
            <Select.Item value={opt.value} label={opt.label} />
          {/each}
        </Select.Content>
      </Select.Root>
      <p class="text-xs text-muted-foreground">
        {$_('settingsGeneral.readReceiptPolicyHelp')}
      </p>
    </div>
  </div>

  <!-- Divider -->
  <div class="border-t border-border"></div>

  <!-- Spellcheck Section -->
  <div class="space-y-4">
    <h3 class="text-sm font-medium flex items-center gap-2">
      <Icon icon="mdi:spellcheck" class="w-4 h-4" />
      {$_('spellcheck.title')}
    </h3>

    <div class="flex items-center justify-between">
      <div>
        <Label for="spellcheck-enabled">{$_('spellcheck.enable')}</Label>
        <p class="text-xs text-muted-foreground">{$_('spellcheck.enableHelp')}</p>
      </div>
      <Switch id="spellcheck-enabled" checked={spellcheckEnabled} onCheckedChange={handleSpellcheckEnabledChange} />
    </div>

    <!-- Punakynä: Finnish spelling, grammar and style tips, run locally on demand. -->
    <div class="flex items-start justify-between gap-4 {spellcheckEnabled ? '' : 'opacity-50 pointer-events-none'}">
      <div class="min-w-0">
        <Label for="proofreader-enabled">{$_('proofreader.enable')}</Label>
        <p class="text-xs text-muted-foreground">{$_('proofreader.help')}</p>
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
            {$_('proofreader.appVersion', { values: { version: proofreaderStatus.appVersion } })}
            <button type="button" class="ml-1 text-primary hover:underline disabled:opacity-50" disabled={installing} onclick={installPunakyna}>{installing ? $_('proofreader.installing') : $_('proofreader.checkUpdates')}</button>
          </p>
        {/if}
        {#if installMessage}
          <p class="mt-1 text-xs {installFailed ? 'text-destructive' : 'text-muted-foreground'}" role="status">{installMessage}</p>
        {/if}
        {#if proofreaderStatus?.installed && proofreaderStatus?.error}
          <p class="mt-1 text-xs text-destructive" role="alert">{$_('proofreader.failed', { values: { error: proofreaderStatus.error } })}</p>
        {/if}
      </div>
      <Switch id="proofreader-enabled" checked={proofreaderEnabled} onCheckedChange={(value) => { proofreaderEnabled = value; onProofreaderEnabledChange?.(value) }} />
    </div>

    <div class="space-y-2 {spellcheckEnabled ? '' : 'opacity-50 pointer-events-none'}">
      <Label>{$_('spellcheck.languages')}</Label>
      <div class="space-y-1 max-h-48 overflow-y-auto rounded-md border border-border p-2">
        {#each dictLanguages as lang (lang.code)}
          <div class="flex items-center justify-between px-1 py-1">
            <span class="text-sm">{lang.name}</span>
            <Switch
              id={`spellcheck-lang-${lang.code}`}
              checked={spellcheckLanguages.includes(lang.code)}
              onCheckedChange={(v) => handleLangToggle(lang.code, v)}
            />
          </div>
        {/each}
      </div>
      <p class="text-xs text-muted-foreground">{$_('spellcheck.languagesHelp')}</p>
    </div>

    <SpellWordList
      title={$_('spellcheck.addedWords')}
      words={addedWords}
      emptyText={$_('spellcheck.noAddedWords')}
      removeLabel={$_('spellcheck.removeWord')}
      onRemove={removeCustomWord}
    />
  </div>
</div>
