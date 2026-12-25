<script lang="ts">
  import type { Snippet } from 'svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  import { _ } from '$lib/i18n'

  /** What a button ending in … opens: a list or form too long for its pane. */
  interface Props {
    open: boolean
    title: string
    children: Snippet
  }

  let { open = $bindable(false), title, children }: Props = $props()
</script>

<Dialog.Root bind:open>
  <Dialog.Content class="settings-sheet max-w-xl bg-[var(--surface-panel)]" onInteractOutside={event => event.preventDefault()}>
    <Dialog.Header>
      <Dialog.Title>{title}</Dialog.Title>
      <Dialog.Description class="sr-only">{title}</Dialog.Description>
    </Dialog.Header>
    <div class="settings-sheet-content">{@render children()}</div>
    <div class="flex justify-end">
      <Button variant="outline" onclick={() => { open = false }}>{$_('common.close')}</Button>
    </div>
  </Dialog.Content>
</Dialog.Root>
