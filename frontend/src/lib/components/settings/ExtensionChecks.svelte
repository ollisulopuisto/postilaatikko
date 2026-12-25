<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import SettingsCheck from './SettingsCheck.svelte'
  import { refreshExtensionRegistry, openExtensionSettings } from '$lib/stores/extensionRegistry.svelte'
  import { _ } from '$lib/i18n'
  // @ts-ignore - wailsjs bindings
  import { ListExtensions, SetExtensionEnabled } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - wailsjs bindings
  import type { app } from '../../../../wailsjs/go/models'

  let extensions = $state<app.ExtensionInfo[]>([])
  let loading = $state(true)
  let loadError = $state(false)
  let toggleErrorName = $state('')
  let togglingId = $state<string | null>(null)

  onMount(async () => {
    await load()
  })

  async function load() {
    loading = true
    loadError = false
    try {
      extensions = await ListExtensions() || []
    } catch (err) {
      console.error('Failed to load extensions:', err)
      loadError = true
    } finally {
      loading = false
    }
  }

  async function toggle(ext: app.ExtensionInfo) {
    if (togglingId !== null) return
    togglingId = ext.id
    toggleErrorName = ''
    const next = !ext.enabled
    try {
      await SetExtensionEnabled(ext.id, next)
      // Refresh the registry so the rail / hooks update immediately.
      await refreshExtensionRegistry()
      await load()
    } catch (err) {
      console.error('Failed to toggle extension:', err)
      toggleErrorName = ext.name
    } finally {
      togglingId = null
    }
  }
</script>

{#if loadError}
  <div role="alert" class="space-y-2 rounded-md border border-destructive p-3 text-sm text-foreground">
    <p>{$_('settings.extensionsLoadFailed')}</p>
    <Button size="sm" variant="outline" disabled={loading} onclick={load}>{$_('common.retry')}</Button>
  </div>
{/if}
{#if toggleErrorName}
  <div role="alert" class="rounded-md border border-destructive p-3 text-sm text-foreground">
    {$_('settings.extensionsToggleFailed', { values: { name: toggleErrorName } })}
  </div>
{/if}
{#if !loading && !loadError && extensions.length === 0}
  <p class="settings-help">{$_('settings.extensionsNone')}</p>
{/if}
{#each extensions as ext (ext.id)}
  <div class="flex items-center gap-3">
    <SettingsCheck label={$_(`settingsPanes.app_${ext.id}`, { default: ext.name })} checked={ext.enabled} disabled={togglingId !== null} onchange={() => void toggle(ext)} />
    {#if ext.enabled}
      <Button variant="outline" size="sm" class="h-7 px-2.5 text-[13px]" aria-label={`${$_('settings.extensionsEditSettings')}: ${ext.name}`} onclick={() => openExtensionSettings(ext.id)}>{$_('settingsPanes.appSettings')}</Button>
    {/if}
  </div>
{/each}
