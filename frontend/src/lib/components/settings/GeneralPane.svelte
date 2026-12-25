<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsCheck from './SettingsCheck.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import ExtensionChecks from './ExtensionChecks.svelte'
  import { _, supportedLocales } from '$lib/i18n'
  import { addToast } from '$lib/stores/toast'
  import { initializeUpdateChecker, checkForUpdates, getAutoCheckUpdates, setAutoCheckUpdates, getCheckingForUpdates, getLastUpdateCheck, getAvailableUpdate, getNativeUpdater } from '$lib/stores/updateChecker.svelte'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings }: { settings: AppSettings<SettingValues> } = $props()
  const values = $derived(settings.values)

  const languages = $derived([
    ...(supportedLocales.some(l => l.code === values.language) ? [] : [{ value: values.language, label: values.language || 'English' }]),
    ...supportedLocales.map(l => ({ value: l.code, label: l.name })),
  ])

  function setRunBackground(on: boolean) {
    void settings.change('runBackground', on)
    // A hidden start without a background process could never be opened.
    if (!on && values.startHidden) void settings.change('startHidden', false)
  }

  function setStartHidden(on: boolean) {
    if (on && !values.runBackground) void settings.change('runBackground', true)
    void settings.change('startHidden', on)
  }

  let checked = $state<'' | 'up-to-date' | 'error'>('')
  const checking = $derived(getCheckingForUpdates())
  const available = $derived(getAvailableUpdate())

  onMount(() => { void initializeUpdateChecker() })

  async function setAutomatic(on: boolean) {
    try {
      await setAutoCheckUpdates(on)
    } catch (error) {
      console.error('Failed to save automatic update preference:', error)
      addToast({ type: 'error', message: $_('toast.failedToSaveSettings') })
    }
  }

  async function checkNow() {
    checked = ''
    try {
      const info = await checkForUpdates(true)
      // Sparkle answers in its own window.
      if (!getNativeUpdater() && !info?.available) checked = 'up-to-date'
    } catch (error) {
      console.error('Manual update check failed:', error)
      checked = 'error'
    }
  }

  const updateStatus = $derived.by(() => {
    if (checking) return $_('updates.checking')
    if (checked === 'error') return $_('updates.checkFailed')
    if (available) return $_('updates.availableInSettings', { values: { version: available.latestVersion } })
    if (checked === 'up-to-date') return $_('updates.upToDate')
    const time = Date.parse(getLastUpdateCheck())
    return Number.isFinite(time) ? $_('updates.lastChecked', { values: { time: new Date(time).toLocaleString(values.language || undefined, { dateStyle: 'short', timeStyle: 'short' }) } }) : $_('updates.neverChecked')
  })
</script>

<SettingsRow id="language" label={$_('settingsGeneral.language')} for="settings-language">
  <SettingsSelect id="settings-language" value={values.language} options={languages} onchange={value => void settings.change('language', value)} />
</SettingsRow>
<hr />
<SettingsRow id="startup" label={$_('settingsPanes.startup')}>
  <SettingsCheck label={$_('settingsPanes.autostart')} checked={values.autostart} onchange={on => void settings.change('autostart', on)} />
  <SettingsCheck label={$_('settingsPanes.startHidden')} checked={values.startHidden} onchange={setStartHidden} />
  <SettingsCheck label={$_('settingsPanes.runInBackground')} checked={values.runBackground} onchange={setRunBackground} />
</SettingsRow>
<hr />
<SettingsRow id="updates" label={$_('settingsPanes.updates')}>
  <SettingsCheck label={$_('updates.automatic')} help={getNativeUpdater() ? $_('updates.automaticHelpNative') : $_('updates.automaticHelp')} checked={getAutoCheckUpdates()} onchange={on => void setAutomatic(on)} />
  <div class="settings-line">
    <Button variant="outline" size="sm" disabled={checking} onclick={checkNow}>{$_('updates.checkNow')}</Button>
    <span class="settings-help" class:text-destructive={checked === 'error'} role="status">{updateStatus}</span>
  </div>
</SettingsRow>
<hr />
<SettingsRow id="apps" label={$_('settingsPanes.apps')}>
  <ExtensionChecks />
</SettingsRow>
