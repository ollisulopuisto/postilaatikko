<script lang="ts">
  import Icon from '@iconify/svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  import { toasts } from '$lib/stores/toast'
  import { _ } from '$lib/i18n'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  // @ts-ignore - wailsjs path
  import { GetMessageSourceForAccount, SaveMessageSource } from '../../../../wailsjs/go/app/App'
  import type { message as messageModels } from '../../../../wailsjs/go/models'

  let { message, accountId, onClose }: { message: messageModels.Message; accountId: string; onClose: () => void } = $props()

  // Attachments make a source megabytes long; the text worth reading is first.
  const SHOWN = 500_000
  let source = $state<string | null>(null)
  let error = $state('')

  async function load() {
    error = ''
    try { source = await GetMessageSourceForAccount(accountId, message.id) } catch (err) { error = String(err) }
  }
  $effect(() => { void load() })
  // Escape closes this, not the conversation under it.
  $effect(() => { dialogGuardOpen(); return dialogGuardClose })

  async function copy() {
    if (source === null) return
    try {
      await navigator.clipboard.writeText(source)
      toasts.success($_('viewer.copiedToClipboard', { values: { label: $_('viewer.source') } }))
    } catch { toasts.error($_('viewer.failedToCopy')) }
  }
  async function save() {
    try {
      const path = await SaveMessageSource(accountId, message.id, message.subject || '')
      if (path) toasts.success($_('viewer.sourceSaved', { values: { path } }))
    } catch (err) { toasts.error(String(err)) }
  }
</script>

<Dialog.Root open onOpenChange={open => { if (!open) onClose() }}>
  <Dialog.Content class="flex h-[80vh] max-w-4xl flex-col gap-3">
    <Dialog.Header>
      <Dialog.Title>{$_('viewer.source')}</Dialog.Title>
      <Dialog.Description class="truncate">{message.subject}</Dialog.Description>
    </Dialog.Header>
    {#if error}
      <div class="flex flex-1 flex-col items-center justify-center gap-3 text-center" role="alert">
        <p class="text-sm">{$_('viewer.failedToLoadSource')}</p>
        <p class="max-w-full break-words text-xs text-muted-foreground">{error}</p>
        <Button variant="outline" onclick={() => void load()}>{$_('common.retry')}</Button>
      </div>
    {:else if source === null}
      <p class="flex flex-1 items-center justify-center gap-2 text-sm text-muted-foreground" role="status"><Icon icon="lucide:loader-circle" class="h-4 w-4 animate-spin" />{$_('viewer.loadingSource')}</p>
    {:else}
      <!-- Focusable, so arrow keys and select all work in it. -->
      <textarea readonly aria-label={$_('viewer.source')} class="min-h-0 flex-1 resize-none whitespace-pre-wrap break-all rounded-md border border-border bg-muted p-3 font-mono text-xs" value={source.slice(0, SHOWN)}></textarea>
      {#if source.length > SHOWN}<p class="text-xs text-muted-foreground">{$_('viewer.sourceCut')}</p>{/if}
    {/if}
    <Dialog.Footer>
      <Button variant="outline" data-native-action="viewer.copySource" disabled={source === null} onclick={() => void copy()}><Icon icon="lucide:copy" class="mr-2 h-4 w-4" />{$_('viewer.copySource')}</Button>
      <Button variant="outline" disabled={source === null} onclick={() => void save()}><Icon icon="lucide:download" class="mr-2 h-4 w-4" />{$_('viewer.saveSource')}</Button>
      <Button onclick={onClose}>{$_('common.close')}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
