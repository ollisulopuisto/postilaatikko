<script lang="ts">
  import Icon from '@iconify/svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  // @ts-ignore - wailsjs path
  import { GetAppInfo, OpenURL } from '../../../../wailsjs/go/app/App.js'
  import logo from '../../../assets/images/logo-universal.png'
  import { _ } from '$lib/i18n'
  import { PRIVACY_URL, TERMS_URL, CREDITS_URL } from '$lib/links'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'

  interface Props {
    open: boolean
    onCheckForUpdates: () => void
    onWhatsNew: () => void
  }

  let { open = $bindable(false), onCheckForUpdates, onWhatsNew }: Props = $props()

  let appInfo = $state<{ name: string; version: string; build?: string; website: string } | null>(null)
  let loading = $state(false)

  async function loadAppInfo() {
    loading = true
    try {
      appInfo = await GetAppInfo()
    } catch (err) {
      console.error('Failed to load app info:', err)
    } finally {
      loading = false
    }
  }

  $effect(() => {
    if (!open) return
    void loadAppInfo()
    dialogGuardOpen()
    return dialogGuardClose
  })

  function openExternal(url: string) {
    OpenURL(url).catch((err: unknown) => console.error('Failed to open URL:', err))
  }

  const links = $derived([
    { label: $_('settingsAbout.privacyPolicy'), run: () => openExternal(PRIVACY_URL) },
    { label: $_('settingsAbout.termsOfUse'), run: () => openExternal(TERMS_URL) },
    { label: $_('settingsPanes.credits'), run: () => openExternal(CREDITS_URL) },
    ...(appInfo?.website ? [{ label: $_('settingsAbout.github'), run: () => openExternal(appInfo?.website ?? '') }] : []),
  ])
</script>

<Dialog.Root bind:open>
  <Dialog.Content class="max-w-sm">
    <div class="flex flex-col items-center gap-3 text-center">
      <img src={logo} alt="" class="h-20 w-20" />
      <Dialog.Title>{appInfo?.name ?? 'Postilaatikko'}</Dialog.Title>
      <Dialog.Description class="sr-only">{$_('settings.about')}</Dialog.Description>
      {#if appInfo}
        <div class="select-text text-sm text-muted-foreground">
          <p>{$_('settingsAbout.version', { values: { version: appInfo.version } })}</p>
          {#if appInfo.build}
            <!-- The commit after the plus is one long word: it goes on a line of its own. -->
            <p class="text-xs [overflow-wrap:anywhere]" data-testid="about-build">{#each $_('settingsAbout.build', { values: { build: appInfo.build } }).split('+') as part, i (i)}{#if i}+<wbr />{/if}{part}{/each}</p>
          {/if}
        </div>
      {:else if loading}
        <Icon icon="lucide:loader-circle" class="h-5 w-5 animate-spin text-muted-foreground" />
      {:else}
        <p role="alert" class="text-sm text-muted-foreground">{$_('settingsAbout.failedToLoad')}</p>
        <Button variant="outline" size="sm" onclick={() => void loadAppInfo()}>{$_('common.retry')}</Button>
      {/if}
      <div class="flex flex-wrap justify-center gap-2">
        <Button variant="outline" size="sm" onclick={() => { open = false; onCheckForUpdates() }}>{$_('menu.app_checkForUpdates')}</Button>
        <Button variant="outline" size="sm" onclick={() => { open = false; onWhatsNew() }}>{$_('menu.app_whatsNew')}</Button>
      </div>
      <div class="flex flex-wrap justify-center gap-x-3 gap-y-1">
        {#each links as link (link.label)}
          <button type="button" class="text-xs text-primary hover:underline" onclick={link.run}>{link.label}</button>
        {/each}
      </div>
    </div>
  </Dialog.Content>
</Dialog.Root>
