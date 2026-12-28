<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsCheck from './SettingsCheck.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import SidebarLayoutSettings from './SidebarLayoutSettings.svelte'
  import SidebarCardsSettings from './SidebarCardsSettings.svelte'
  import { _ } from '$lib/i18n'
  import { getSidebarWidth, setSidebarWidth } from '$lib/stores/uiState.svelte'
  import { prefersReducedMotion } from 'svelte/motion'
  import { getMotion, setMotion } from '$lib/motionSetting.svelte'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings, titleBarFallback = false, onNativeTitleBar }: { settings: AppSettings<SettingValues>; titleBarFallback?: boolean; onNativeTitleBar: () => void } = $props()
  const values = $derived(settings.values)
  let arranging = $state(false)

  // Theme mode options
  const themes = $derived([
    { value: 'system', label: $_('settingsGeneral.themeSystem') },
    { value: 'light', label: $_('settingsGeneral.themeLight') },
    { value: 'light-blue', label: $_('settingsGeneral.themeLightBlue') },
    { value: 'light-orange', label: $_('settingsGeneral.themeLightOrange') },
    { value: 'light-balanced', label: $_('settingsGeneral.themeLightBalanced') },
    { value: 'adwaita-light', label: 'Adwaita (Light)' },
    { value: 'breeze-light', label: 'Breeze (Light)' },
    { value: 'catppuccin-latte', label: 'Catppuccin Latte' },
    { value: 'github-light', label: 'GitHub (Light)' },
    { value: 'nord-light', label: 'Nord (Light)' },
    { value: 'pop-light', label: 'Pop! (Light)' },
    { value: 'vs-code-light', label: 'VS Code (Light)' },
    { value: 'yaru-light', label: 'Yaru (Light)' },
    { value: 'dark', label: $_('settingsGeneral.themeDark') },
    { value: 'dark-gray', label: $_('settingsGeneral.themeDarkGray') },
    { value: 'dark-balanced', label: $_('settingsGeneral.themeDarkBalanced') },
    { value: 'adwaita-dark', label: 'Adwaita (Dark)' },
    { value: 'breeze-dark', label: 'Breeze (Dark)' },
    { value: 'catppuccin-frappe', label: 'Catppuccin Frappé' },
    { value: 'catppuccin-macchiato', label: 'Catppuccin Macchiato' },
    { value: 'catppuccin-mocha', label: 'Catppuccin Mocha' },
    { value: 'dracula', label: 'Dracula' },
    { value: 'github-dark', label: 'GitHub (Dark)' },
    { value: 'github-soft-dark', label: 'GitHub (Soft Dark)' },
    { value: 'nord-dark', label: 'Nord (Dark)' },
    { value: 'pop-dark', label: 'Pop! (Dark)' },
    { value: 'tokyo-night', label: 'Tokyo Night' },
    { value: 'vs-code-dark', label: 'VS Code (Dark)' },
    { value: 'yaru-dark', label: 'Yaru (Dark)' },
  ])

  const motions = $derived([
    { value: 'full', label: $_('settingsPanes.motionFull') },
    { value: 'subtle', label: $_('settingsPanes.motionSubtle') },
    { value: 'off', label: $_('settingsPanes.motionOff') },
  ])

  // Message list density options
  const densityOptions = $derived([
    { value: 'micro', label: $_('settingsGeneral.densityMicro') },
    { value: 'compact', label: $_('settingsGeneral.densityCompact') },
    { value: 'standard', label: $_('settingsGeneral.densityStandard') },
    { value: 'large', label: $_('settingsGeneral.densityLarge') },
  ])

  const sidebarSizes = $derived([
    { value: '280', label: $_('settingsGeneral.sidebarCompact') },
    { value: '320', label: $_('settingsGeneral.sidebarMedium') },
    { value: '360', label: $_('settingsGeneral.sidebarLarge') },
  ])
  const sidebarSize = $derived(getSidebarWidth() >= 350 ? '360' : getSidebarWidth() >= 310 ? '320' : '280')

  const titleBars = $derived([
    { value: 'own', label: $_('settingsGeneral.titleBarPostilaatikko') },
    { value: 'native', label: $_('settingsGeneral.titleBarNative') },
    { value: 'none', label: $_('settingsPanes.titleBarNone') },
  ])
  const titleBar = $derived(values.nativeTitleBar ? 'native' : values.showTitleBar ? 'own' : 'none')

  async function setTitleBar(value: string) {
    const native = value === 'native'
    const changed = native !== values.nativeTitleBar
    void settings.change('showTitleBar', value === 'own')
    if (!changed) return
    await settings.change('nativeTitleBar', native)
    if (values.nativeTitleBar === native) onNativeTitleBar()
  }
</script>

<SettingsRow id="theme" label={$_('settingsGeneral.theme')} for="settings-theme">
  <SettingsSelect id="settings-theme" value={values.theme} options={themes} onchange={value => void settings.change('theme', value)} />
</SettingsRow>
<SettingsRow id="dark" label={$_('settingsPanes.darkMode')}>
  <SettingsCheck label={$_('settingsPanes.darkMail')} checked={values.darkMailContent} onchange={on => void settings.change('darkMailContent', on)} />
  <SettingsCheck label={$_('settingsPanes.darkComposer')} checked={values.darkComposerBody} onchange={on => void settings.change('darkComposerBody', on)} />
</SettingsRow>
<SettingsRow id="animation" label={$_('settingsPanes.animation')} for="settings-animation" help={prefersReducedMotion.current ? $_('settingsPanes.motionReduced') : ''}>
  <SettingsSelect id="settings-animation" value={prefersReducedMotion.current ? 'off' : getMotion()} options={motions} disabled={prefersReducedMotion.current} onchange={setMotion} />
</SettingsRow>
<hr />
<SettingsRow id="list" label={$_('settingsPanes.list')} for="settings-density">
  <SettingsSelect id="settings-density" value={values.density} options={densityOptions} onchange={value => void settings.change('density', value)} />
</SettingsRow>
<SettingsRow id="listDetails">
  <SettingsCheck label={$_('settingsPanes.photos')} checked={values.listPhotos} disabled={!values.listCircles} onchange={on => void settings.change('listPhotos', on)} />
  <SettingsCheck label={$_('settingsPanes.circles')} checked={values.listCircles} onchange={on => void settings.change('listCircles', on)} />
  <SettingsCheck label={$_('settingsPanes.unreadBar')} checked={values.unreadBar} onchange={on => void settings.change('unreadBar', on)} />
</SettingsRow>
<SettingsRow id="conversation" label={$_('settingsPanes.conversation')}>
  <SettingsCheck label={$_('settingsPanes.circles')} checked={values.viewerCircles} onchange={on => void settings.change('viewerCircles', on)} />
</SettingsRow>
<hr />
<SettingsRow id="sidebar" label={$_('settingsPanes.sidebar')}>
  <div class="settings-line">
    <SettingsSelect id="settings-sidebar-size" aria-label={$_('settingsGeneral.sidebarSize')} value={sidebarSize} options={sidebarSizes} onchange={value => setSidebarWidth(Number(value))} />
    <Button variant="outline" size="sm" onclick={() => { arranging = true }}>{$_('settingsPanes.arrangeSidebar')}</Button>
  </div>
</SettingsRow>
<SettingsRow id="titleBar" label={$_('settingsGeneral.titleBar')} for="settings-title-bar" help={titleBarFallback && !values.nativeTitleBar ? $_('settingsGeneral.titleBarCompatibilityWayland') : ''}>
  <SettingsSelect id="settings-title-bar" value={titleBar} options={titleBars} onchange={value => void setTitleBar(value)} />
</SettingsRow>

<SettingsSheet bind:open={arranging} title={$_('settingsPanes.arrangeSidebarTitle')}>
  <SidebarLayoutSettings />
  <SidebarCardsSettings />
</SettingsSheet>
