<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsSelect from './SettingsSelect.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import InboxCards from './InboxCards.svelte'
  import FilterList from './FilterList.svelte'
  import { _ } from '$lib/i18n'
  import { getInboxDisplayMode, initializeInboxDisplayPreferences, setInboxDisplayMode, type InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'
  import type { AppSettings } from '$lib/settings/saveAtOnce'
  import type { SettingValues } from '$lib/settings/appSettings.svelte'

  let { settings }: { settings: AppSettings<SettingValues> } = $props()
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
    { value: '-2', label: $_('settingsGeneral.markAsReadOnLeave') },
    { value: '-1', label: $_('settingsGeneral.markAsReadManual') },
  ])
</script>

<SettingsRow id="view" label={$_('settingsPanes.view')}>
  {#each views as view (view.value)}
    <label class="settings-check">
      <input type="radio" name="settings-inbox-view" class="accent-primary" checked={getInboxDisplayMode() === view.value} onchange={() => setInboxDisplayMode(view.value)} />
      <span>{view.label}</span>
    </label>
  {/each}
</SettingsRow>
<SettingsRow id="markAsRead" label={$_('settingsPanes.markAsRead')} for="settings-mark-as-read">
  <SettingsSelect id="settings-mark-as-read" value={String(settings.values.markAsReadDelay)} options={markAsReadOptions} onchange={value => void settings.change('markAsReadDelay', Number(value))} />
</SettingsRow>
<hr />
<SettingsRow id="cards" label={$_('settingsPanes.cards')}>
  <Button variant="outline" size="sm" title={$_('settingsPanes.cardsHelp')} onclick={() => { cardsOpen = true }}>{$_('settingsPanes.cardsButton')}</Button>
</SettingsRow>
<hr />
<SettingsRow id="filters" label={$_('filters.title')} wide>
  <FilterList />
</SettingsRow>

<SettingsSheet bind:open={cardsOpen} title={$_('inbox.cardSettings')}>
  <InboxCards />
</SettingsSheet>
