<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import ConfirmDialog from '$lib/components/ui/confirm-dialog/ConfirmDialog.svelte'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsCheck from './SettingsCheck.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import AllowedImages from './AllowedImages.svelte'
  import { _ } from '$lib/i18n'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings }: { settings: AppSettings<SettingValues> } = $props()
  const values = $derived(settings.values)
  let asking = $state(false)
  let sendersOpen = $state(false)

  const receipts = $derived([
    { value: 'never', label: $_('settingsPanes.receiptsNever') },
    { value: 'ask', label: $_('settingsGeneral.askEachTime') },
    { value: 'always', label: $_('settingsPanes.receiptsAlways') },
  ])

  function setAlwaysLoadImages(on: boolean) {
    if (on) asking = true
    else void settings.change('alwaysLoadImages', false)
  }
</script>

<SettingsRow id="images" label={$_('settings.images')}>
  <SettingsCheck label={$_('settingsPanes.alwaysLoadImages')} help={$_('settingsPanes.imagesHelp')} checked={values.alwaysLoadImages} onchange={setAlwaysLoadImages} />
</SettingsRow>
<SettingsRow id="allowedSenders">
  <Button variant="outline" size="sm" onclick={() => { sendersOpen = true }}>{$_('settingsPanes.allowedSenders')}</Button>
</SettingsRow>
<hr />
<SettingsRow id="links" label={$_('settingsPanes.links')}>
  <SettingsCheck label={$_('settingsPanes.stripTracking')} help={$_('settingsPanes.stripTrackingHelp')} checked={values.stripTracking} onchange={on => void settings.change('stripTracking', on)} />
</SettingsRow>
<hr />
<SettingsRow id="readReceipts" label={$_('settingsGeneral.readReceipts')} for="settings-receipts" help={$_('settingsPanes.receiptsHelp')}>
  <SettingsSelect id="settings-receipts" value={values.readReceipts} options={receipts} onchange={value => void settings.change('readReceipts', value)} />
</SettingsRow>

<SettingsSheet bind:open={sendersOpen} title={$_('settingsPanes.allowedSendersTitle')}>
  <AllowedImages />
</SettingsSheet>
<ConfirmDialog
  bind:open={asking}
  title={$_('settingsGeneral.alwaysLoadImagesWarningTitle')}
  description={$_('settingsGeneral.alwaysLoadImagesWarningDescription')}
  confirmLabel={$_('settingsGeneral.disable')}
  variant="destructive"
  onConfirm={() => void settings.change('alwaysLoadImages', true)}
/>
