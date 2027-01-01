<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsRadios from './SettingsRadios.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import InboxCards from './InboxCards.svelte'
  import FilterList from './FilterList.svelte'
  import { _ } from '$lib/i18n'
  import { getInboxDisplayMode, initializeInboxDisplayPreferences, setInboxDisplayMode, type InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings }: { settings: AppSettings<SettingValues> } = $props()
  let filterCount = $state(0)
  let cardsOpen = $state(false)

  onMount(initializeInboxDisplayPreferences)

  const views = $derived<{ value: InboxDisplayMode; label: string }[]>([
    { value: 'chronological', label: $_('listHeader.byDay') },
    { value: 'categories', label: $_('listHeader.bySender') },
  ])

  const markAsReadOptions = $derived([
    { value: '0', label: $_('settingsGeneral.markAsReadImmediately') },
    { value: '1000', label: $_('settingsGeneral.markAsReadAfter1s') },
    { value: '2000', label: $_('settingsGeneral.markAsReadAfter2s') },
    { value: '3000', label: $_('settingsGeneral.markAsReadAfter3s') },
    { value: '5000', label: $_('settingsGeneral.markAsReadAfter5s') },
    ...[2, 5, 10].map(seconds => ({ value: String(-seconds), label: $_('settingsGeneral.markAsReadOnLeaveAfter', { values: { seconds } }) })),
    { value: '-1', label: $_('settingsGeneral.markAsReadManual') },
  ])
</script>

<SettingsRow id="filters" label={$_('filters.title')} count={filterCount} wide>
  <FilterList onCount={count => { filterCount = count }} />
</SettingsRow>
<hr />
<SettingsRow id="view" label={$_('settingsPanes.view')}>
  <SettingsRadios name="inbox-view" value={getInboxDisplayMode()} options={views} onchange={value => setInboxDisplayMode(value as InboxDisplayMode)} />
</SettingsRow>
<SettingsRow id="cards" label={$_('settingsPanes.cards')}>
  <Button variant="outline" size="sm" title={$_('settingsPanes.cardsHelp')} onclick={() => { cardsOpen = true }}>{$_('settingsPanes.cardsButton')}</Button>
</SettingsRow>
<SettingsRow id="markAsRead" label={$_('settingsPanes.markAsRead')} for="settings-mark-as-read">
  <SettingsSelect id="settings-mark-as-read" value={String(settings.values.markAsReadDelay)} options={markAsReadOptions} onchange={value => void settings.change('markAsReadDelay', Number(value))} />
</SettingsRow>

<SettingsSheet bind:open={cardsOpen} title={$_('inbox.cardSettings')}>
  <InboxCards />
</SettingsSheet>
