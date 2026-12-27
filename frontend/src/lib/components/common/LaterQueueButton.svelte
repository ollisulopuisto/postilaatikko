<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { markGone, markLeap } from '$lib/markMotion'
  import { _ } from '$lib/i18n'
  import { laterQueue } from '$lib/stores/later.svelte'
  import { undoable } from '$lib/components/list/undoToast'
  import { toasts } from '$lib/stores/toast'
  import { withShortcut, ariaKeyshortcuts } from '$lib/keyboard/format'
  import ShortcutHint from '$lib/components/shortcuts/ShortcutHint.svelte'

  let { nativeMenu=false, accountId, conversationId, variant = 'toolbar', onComplete }: {
    nativeMenu?: boolean; accountId: string; conversationId: string; variant?: 'toolbar' | 'row' | 'menu'; onComplete?: () => void
  } = $props()
  const queue = laterQueue
  const inQueue = $derived(queue.has(accountId, conversationId))
  const busy = $derived(queue.isBusy(accountId, conversationId))
  const label = $derived($_(`readLater.${inQueue ? 'remove' : 'add'}`))
  const shortcut = 'mail.readLater'
  onMount(() => { void laterQueue.load().catch(() => {}) })

  async function toggle(event: MouseEvent) {
    event.preventDefault(); event.stopPropagation()
    const target = !inQueue
    try {
      const result = await laterQueue.setWithUndo(accountId, conversationId, target)
      if (result?.changed) undoable($_(`readLater.${target ? 'added' : 'removed'}`), result.operationId, { after: onComplete })
      onComplete?.()
    } catch (err) { toasts.error(`${$_(`readLater.failed`)}: ${String(err)}`) }
  }
</script>

<button style:width={variant === 'toolbar' ? 'auto' : undefined} style:padding-inline={variant === 'toolbar' ? '0.5rem' : undefined} type="button" data-native-action={nativeMenu && variant==='toolbar' ? 'mail.readLater' : undefined}
  class="{inQueue && variant !== 'row' ? 'text-primary bg-primary/15' : ''} inline-flex whitespace-nowrap shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {variant === 'row' ? 'group/later h-6 w-6' : variant === 'menu' ? 'w-full justify-start gap-2 px-3 py-2 text-sm' : 'viewer-toolbar-action p-2'}"
  title={variant === 'toolbar' ? undefined : withShortcut(label, shortcut)} data-tooltip={variant === 'toolbar' ? withShortcut(label, shortcut) : undefined} aria-label={label} aria-pressed={inQueue} aria-busy={busy} aria-keyshortcuts={ariaKeyshortcuts(shortcut)}
  role={variant === 'menu' ? 'menuitem' : undefined}
  disabled={busy || !queue.ready || !accountId || accountId === 'unified' || accountId === 'virtual' || !conversationId}
  onclick={toggle} onkeydown={event => event.stopPropagation()}
>
  <!-- The filled bookmark is the mark; the outline under it is the offer. -->
  <span class="relative inline-flex">
    <Icon icon="lucide:bookmark" class="{variant === 'toolbar' ? 'size-5' : 'size-4'} {variant === 'row' ? 'opacity-0 group-hover:opacity-100 group-focus-visible/later:opacity-100' : ''}" />
    <span class="absolute inset-0 inline-flex">{#if inQueue}<span in:markLeap out:markGone class="inline-flex text-primary" data-later-mark><Icon icon="lucide:bookmark" class="icon-filled {variant === 'toolbar' ? 'size-5' : 'size-4'}" /></span>{/if}</span>
  </span>
  {#if variant === 'menu'}{label}<ShortcutHint id={shortcut} />{/if}
</button>
