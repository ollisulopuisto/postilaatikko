<script lang="ts">
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  import { BADGE_COLORS, badgeText, type QuickBadge } from '$lib/sidebar/cards'
  import { _ } from '$lib/i18n'
  let { open = $bindable(false), name, current, fallbackText, fallbackColor, onSave }: {
    open: boolean; name: string; current: QuickBadge | undefined; fallbackText: string; fallbackColor: string; onSave: (badge: QuickBadge) => void
  } = $props()
  let text = $state('')
  let color = $state<string | undefined>(undefined)
  $effect(() => {
    if (!open) return
    text = current?.text || ''
    color = current?.color
    dialogGuardOpen()
    return () => dialogGuardClose()
  })
  const preview = $derived(badgeText(text) || fallbackText)
  function save() { onSave({ text, color }); open = false }
  function reset() { onSave({}); open = false }
</script>
<Dialog.Root bind:open>
  <Dialog.Content class="max-w-sm">
    <Dialog.Header>
      <Dialog.Title>{$_('navigation.editBadge')}</Dialog.Title>
      <Dialog.Description>{name}</Dialog.Description>
    </Dialog.Header>
    <form class="flex flex-col gap-4" onsubmit={event => { event.preventDefault(); save() }}>
      <div class="flex items-center gap-4">
        <span data-badge-preview class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-full border border-white/15 text-sm font-semibold text-white shadow-sm" style:background-color={color || fallbackColor}>{preview}</span>
        <label class="flex flex-1 flex-col gap-1 text-sm">
          {$_('navigation.badgeText')}
          <input class="rounded-md border border-input bg-background px-2 py-1.5 text-sm" bind:value={text} placeholder={fallbackText} maxlength="16" />
        </label>
      </div>
      <fieldset class="flex flex-col gap-2">
        <legend class="mb-2 text-sm">{$_('navigation.badgeColor')}</legend>
        <div class="grid grid-cols-6 gap-2">
          {#each BADGE_COLORS as swatch (swatch)}
            <button type="button" class="h-8 w-8 rounded-full border-2 transition-transform hover:scale-110 {color === swatch ? 'border-foreground' : 'border-transparent'}" style:background-color={swatch} aria-label={swatch} aria-pressed={color === swatch} onclick={() => (color = color === swatch ? undefined : swatch)}></button>
          {/each}
        </div>
      </fieldset>
      <Dialog.Footer>
        <Button type="button" variant="ghost" onclick={reset}>{$_('navigation.badgeReset')}</Button>
        <Button type="button" variant="outline" onclick={() => (open = false)}>{$_('common.cancel')}</Button>
        <Button type="submit">{$_('common.save')}</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
