<script lang="ts">
  import type { Snippet } from 'svelte'
  import { clampDockOffset } from './dockPosition'

  // Holds the compact composer over the mail view: docked bottom right, moved
  // by its title bar, or collapsed to that bar (owner 2026-12-22).
  let { collapsed = false, leftClearance, children }: {
    collapsed?: boolean
    leftClearance: string
    children: Snippet
  } = $props()

  const DRAG_START = 4
  const KEY_STEP = 40
  let host = $state<HTMLDivElement>()
  let offset = $state({ x: 0, y: 0 })
  let drag: { pointer: number; startX: number; startY: number; from: { x: number; y: number }; moved: boolean } | null = null

  function place(next: { x: number; y: number }) {
    const area = host?.offsetParent
    if (!host || !area) return
    const clamped = clampDockOffset(next, {
      left: host.offsetLeft, top: host.offsetTop, width: host.offsetWidth, height: host.offsetHeight,
    }, { width: area.clientWidth, height: area.clientHeight })
    if (clamped.x !== offset.x || clamped.y !== offset.y) offset = clamped
  }

  // Expanding, collapsing or a smaller window must not leave it out of reach.
  $effect(() => {
    const area = host?.offsetParent
    if (!host || !area) return
    const observer = new ResizeObserver(() => place(offset))
    observer.observe(host)
    observer.observe(area)
    return () => observer.disconnect()
  })

  function onpointerdown(event: PointerEvent) {
    const target = event.target as HTMLElement
    if (event.button !== 0 || !target.closest('[data-composer-titlebar]')) return
    if (target.closest('input, button') && !target.closest('[data-composer-move]')) return
    drag = { pointer: event.pointerId, startX: event.clientX, startY: event.clientY, from: { ...offset }, moved: false }
  }
  function onpointermove(event: PointerEvent) {
    if (!drag || event.pointerId !== drag.pointer) return
    const x = event.clientX - drag.startX, y = event.clientY - drag.startY
    if (!drag.moved) {
      if (Math.hypot(x, y) < DRAG_START) return
      drag.moved = true
      host?.setPointerCapture(event.pointerId)
    }
    event.preventDefault()
    place({ x: drag.from.x + x, y: drag.from.y + y })
  }
  function endDrag(event: PointerEvent) {
    if (!drag || event.pointerId !== drag.pointer) return
    // The click that ends a drag must not also expand the bar.
    if (drag.moved) {
      const swallow = (click: MouseEvent) => { click.stopPropagation(); click.preventDefault() }
      window.addEventListener('click', swallow, { capture: true, once: true })
      setTimeout(() => window.removeEventListener('click', swallow, { capture: true }), 0)
    }
    drag = null
  }
  function onkeydown(event: KeyboardEvent) {
    if (!(event.target as HTMLElement).closest('[data-composer-grip]')) return
    const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[event.key]
    if (!step) return
    event.preventDefault()
    event.stopPropagation()
    place({ x: offset.x + step[0] * KEY_STEP, y: offset.y + step[1] * KEY_STEP })
  }
</script>

<!-- On the window: a quick drag leaves the panel before it starts to follow. -->
<svelte:window {onpointermove} onpointerup={endDrag} onpointercancel={endDrag} />

<div bind:this={host} class="compact-composer-host" class:collapsed role="presentation"
  style:--composer-left-clearance={leftClearance} style:transform={offset.x || offset.y ? `translate(${offset.x}px, ${offset.y}px)` : undefined}
  {onpointerdown} {onkeydown}>
  {@render children()}
</div>

<style>
  .compact-composer-host {
    position: absolute;
    z-index: 40;
    right: 20px;
    bottom: 20px;
    width: min(720px, calc(100% - var(--composer-left-clearance) - 20px));
    height: min(540px, calc(100% - 40px));
    min-width: 0;
    overflow: hidden;
    border-radius: 12px;
    box-shadow: 0 8px 28px rgb(0 0 0 / 18%);
  }
  @media (min-width: 800px) and (max-width: 1199px) {
    .compact-composer-host { width: min(600px, calc(100% - var(--composer-left-clearance) - 20px)); }
  }
  @media (max-width: 799px) {
    .compact-composer-host {
      right: 8px;
      bottom: 8px;
      width: calc(100% - 16px);
      height: min(540px, calc(100% - 16px));
    }
  }
  .compact-composer-host.collapsed {
    width: min(380px, calc(100% - 16px));
    height: 54px;
  }
</style>
