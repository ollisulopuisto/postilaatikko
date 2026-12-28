<script lang="ts">
  // Selkeä's Settings page: a window drawn over the app's own. The title row
  // drags it, the app behind it stays in use, and while it has the focus its
  // keys are its own.
  import { untrack, type Snippet } from 'svelte'
  import { fade } from 'svelte/transition'
  import { Portal } from 'bits-ui'
  import Icon from '@iconify/svelte'
  import { PANE_KEY } from '$lib/keyboard/shortcuts'
  import { motionTime } from '$lib/motionSetting.svelte'
  import { giveKeysTo, takeKeysFrom } from '$lib/stores/floatingWindow'
  import { _ } from '$lib/i18n'
  import { firstPlace, isInside, savedPlace, savePlace, whollyInside, withinReach, type Place, type Size } from './place'

  interface Props {
    class?: string
    /** Where its place is kept on this computer. */
    placeKey: string
    labelledby: string
    describedby?: string
    title: Snippet
    children: Snippet
    /** Keys while it has them. True: used, nobody else sees the key. */
    onKey?: (event: KeyboardEvent) => boolean
    /** hadKeys: it was in use, so the focus needs a new place. */
    onClose: (hadKeys: boolean) => void
  }

  let { class: className = '', placeKey, labelledby, describedby, title, children, onKey, onClose }: Props = $props()

  const MODAL = '[role="dialog"]:not([aria-modal="false"]), [role="alertdialog"], [role="menu"], [role="listbox"]'
  let panel = $state<HTMLElement>()
  let hasKeys = $state(false)
  let place = $state<Place>({ x: 0, y: 0 })
  let held: { id: number; dx: number; dy: number } | null = null

  // Selkeä's limit for the height of a pane; what is in it comes later.
  const TALLEST = 580
  const view = () => ({ width: window.innerWidth, height: window.innerHeight })
  let before: { view: Size; size: Size } | null = null

  function setKeys(next: boolean) {
    hasKeys = next
    if (next && panel) giveKeysTo(panel)
    else takeKeysFrom(panel)
  }

  // Not the focused element alone: that one can go away (a deleted row), and
  // the next Delete would then reach the mail.
  function touched(event: Event) {
    if (!(event.target instanceof Node)) return
    if (panel?.contains(event.target)) setKeys(true)
    // What Settings opened on top of itself does not take its keys away.
    else if (!document.querySelector(MODAL)) {
      setKeys(false)
      // The focus and the keys go together, also when the click focuses nothing.
      if (event.type === 'pointerdown' && panel?.contains(document.activeElement)) (document.activeElement as HTMLElement).blur()
    }
  }

  // A click in a message's own frame is only seen as the page losing focus.
  function left() {
    if (document.activeElement instanceof HTMLIFrameElement) setKeys(false)
  }

  const inUse = () => hasKeys && !document.querySelector(MODAL)

  export function focus() {
    setKeys(true)
    panel?.focus()
  }

  export function close() {
    const had = hasKeys
    setKeys(false)
    onClose(had)
  }

  function keysFirst(event: KeyboardEvent) {
    if (!inUse() || event.isComposing) return
    const closes = event.key === 'Escape' || (event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'w'
    if (onKey?.(event)) { /* used */ }
    else if (closes) close()
    else return
    event.preventDefault()
    event.stopPropagation()
  }

  // The last stop before the app's own listeners, which are on the window. F6
  // goes on, to the app's panes. A dialog on top listens here too and must get
  // its Esc: then the app itself leaves the keys alone (windowWithKeys).
  function keysLast(event: KeyboardEvent) {
    if (hasKeys && inUse() !== PANE_KEY(event)) event.stopPropagation()
  }

  function hold(event: PointerEvent) {
    if (event.button !== 0 || (event.target as Element).closest('input, button')) return
    held = { id: event.pointerId, dx: event.clientX - place.x, dy: event.clientY - place.y }
    ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  }

  function drag(event: PointerEvent) {
    if (held?.id !== event.pointerId || !panel) return
    place = withinReach({ x: event.clientX - held.dx, y: event.clientY - held.dy }, panel.offsetWidth, view())
  }

  function drop() {
    if (!held) return
    held = null
    savePlace(placeKey, place)
  }

  // In a smaller app window it stays whole, unless it was dragged half outside.
  function fit() {
    if (!panel) return
    const size = { width: panel.offsetWidth, height: panel.offsetHeight }
    place = before && isInside(place, before.size, before.view) ? whollyInside(place, size, view()) : withinReach(place, size.width, view())
    before = { view: view(), size }
  }

  // The portal draws the window a moment after this component is there.
  $effect(() => {
    const shown = panel
    if (!shown) return
    untrack(() => {
      const saved = savedPlace(placeKey), width = shown.offsetWidth
      place = saved ? whollyInside(saved, { width, height: TALLEST }, view()) : firstPlace(width, view())
      before = { view: view(), size: { width, height: shown.offsetHeight } }
      setKeys(true)
    })
    document.addEventListener('keydown', keysLast)
    return () => {
      document.removeEventListener('keydown', keysLast)
      takeKeysFrom(shown)
    }
  })
</script>

<svelte:window onkeydowncapture={keysFirst} onpointerdowncapture={touched} onfocusincapture={touched} onblur={left} onresize={fit} />

<Portal>
  <div
    bind:this={panel}
    class="floating-window rounded-lg shadow-2xl {className}"
    style:left="{place.x}px"
    style:top="{place.y}px"
    role="dialog"
    aria-modal="false"
    aria-labelledby={labelledby}
    aria-describedby={describedby}
    tabindex="-1"
    data-floating-window
    data-has-keys={hasKeys ? '' : undefined}
    transition:fade={{ duration: motionTime(120) }}
  >
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="floating-window-title settings-title" onpointerdown={hold} onpointermove={drag} onpointerup={drop} onpointercancel={drop}>
      {@render title()}
    </div>
    {@render children()}
    <button type="button" class="floating-window-close rounded-sm" onclick={close} aria-label={$_('common.close')}>
      <Icon icon="lucide:x" class="h-4 w-4" />
    </button>
  </div>
</Portal>
