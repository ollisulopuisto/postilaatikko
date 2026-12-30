<script lang="ts">
  import { _ } from '$lib/i18n'

  /** `container` is the scrolling list; the rows inside it say which one is open. */
  let { container }: { container: HTMLElement | null } = $props()

  // The open message's chevron: the list pane's edge bulges toward the reading
  // pane at that row. It crosses the pane edge, so it is drawn fixed on top of
  // both panes and follows the row on scroll, resize and list changes.
  const OPEN_MARKER_DEPTH = 18
  let openMarker = $state<{ left: number, base: number, top: number, height: number, fill: string, tip: string, highlight: boolean, rowFill: string, rowStroke: string, pinned: '' | 'top' | 'bottom', clipTop: number, clipBottom: number } | null>(null)

  function paneBackground(node: HTMLElement | null): string {
    for (let element = node; element; element = element.parentElement) {
      const color = getComputedStyle(element).backgroundColor
      if (color && color !== 'transparent' && !/rgba\([^)]*,\s*0\)$/.test(color)) return color
    }
    return 'var(--background)'
  }

  // The reading pane's colour, lifted a little toward the text colour: in the
  // dark theme the list and the reading pane share one background, so the pure
  // colour would not show (owner picked the sketch's lifted tip, 2026-12-14).
  const OPEN_MARKER_LIFT = 0.06
  function readingPaneColor(): string | null {
    const viewer = document.querySelector<HTMLElement>('.spark-viewer-scroll')
    if (!viewer) return null
    const base = paneBackground(viewer).match(/[\d.]+/g)?.map(Number)
    const text = getComputedStyle(viewer).color.match(/[\d.]+/g)?.map(Number)
    if (!base || base.length < 3 || !text || text.length < 3) return paneBackground(viewer)
    const mix = [0, 1, 2].map(i => Math.round(base[i] + (text[i] - base[i]) * OPEN_MARKER_LIFT))
    return `rgb(${mix.join(', ')})`
  }

  function updateOpenMarker() {
    const row = container?.querySelector<HTMLElement>('[data-conversation-row][data-open="true"]')
    if (!container || !row) { openMarker = null; return }
    const rowRect = row.getBoundingClientRect(), rowStyle = getComputedStyle(row)
    // The last ticked row has room for the action bar under its mail; the
    // chevron belongs to the mail only.
    const barRoom = row.style.paddingBottom ? parseFloat(rowStyle.paddingBottom) - parseFloat(rowStyle.paddingTop) : 0
    const mailHeight = rowRect.height - barRoom
    const box = container.getBoundingClientRect()
    const middle = rowRect.top + mailHeight / 2
    if (rowRect.height === 0) { openMarker = null; return }
    // Scrolled out of view: the chevron stays at that edge, half height and
    // dimmed, with an arrow toward the message (owner 2026-12-14, sketch B).
    const pinned = middle < box.top ? 'top' : middle > box.bottom ? 'bottom' : ''
    const pane = container.closest<HTMLElement>('.spark-mail-list-pane') ?? container.closest<HTMLElement>('.spark-message-list') ?? container
    const height = pinned ? mailHeight / 2 : mailHeight
    const edge = pane.getBoundingClientRect().right
    // The scrollbar lane runs along the edge; the chevron starts at its left
    // side and covers it at the open row (owner 2026-12-14), so the bulge does
    // not look fused to the scrollbar.
    const laneLeft = Math.min(edge, box.left + container.clientLeft + container.clientWidth)
    // The row's highlight runs into the chevron as one shape (owner 2026-12-14).
    // Only while mail is selected is an open row that is not ticked left plain. The row's right end is square then (sidebar-polish
    // CSS); the point starts on its right border and takes its fill and outline.
    const highlight = !pinned && (row.dataset.selecting !== 'true' || row.dataset.active === 'true' || row.dataset.bulkChecked === 'true' || !!row.dataset.stamped)
    // Open but left plain: the row's right end fades into the reading pane's
    // colour (sidebar-polish CSS) and the point carries it on (owner 2026-12-14).
    const tip = readingPaneColor() ?? paneBackground(pane)
    const left = pinned ? laneLeft : Math.min(laneLeft, rowRect.right - 1)
    const top = pinned === 'top' ? box.top : pinned === 'bottom' ? box.bottom - height : middle - height / 2
    openMarker = { left, base: edge - left, top, height, fill: paneBackground(pane), tip, highlight, rowFill: rowStyle.backgroundColor, rowStroke: rowStyle.borderTopColor, pinned,
      // A row partly under the list header: clip the chevron to the scroll
      // area so it never covers the header (owner 2026-12-15).
      clipTop: Math.max(0, box.top - top), clipBottom: Math.max(0, top + height - box.bottom) }
    // On the row itself, after everything is measured: written to the list, it
    // restyles every loaded row.
    const fade = `linear-gradient(to right, transparent calc(100% - 28px), ${tip})`
    if (row.style.getPropertyValue('--open-marker-fade') !== fade) row.style.setProperty('--open-marker-fade', fade)
  }

  function scrollToOpenRow() {
    container?.querySelector<HTMLElement>('[data-conversation-row][data-open="true"]')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  }

  $effect(() => {
    const list = container
    if (!list) return
    let frame = 0
    const schedule = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(updateOpenMarker) }
    const mutations = new MutationObserver(schedule)
    mutations.observe(list, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-open', 'data-active', 'data-bulk-checked', 'data-selecting', 'data-stamped'] })
    // The row highlight fades in; read its colours once the fade ends.
    list.addEventListener('transitionend', schedule)
    const sizes = new ResizeObserver(schedule)
    sizes.observe(list)
    list.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    schedule()
    return () => {
      cancelAnimationFrame(frame)
      mutations.disconnect()
      sizes.disconnect()
      list.removeEventListener('scroll', schedule)
      list.removeEventListener('transitionend', schedule)
      window.removeEventListener('resize', schedule)
    }
  })
</script>

{#if openMarker}
  {@const base = openMarker.base}
  {@const h = openMarker.height}
  {@const shape = `M0 0 L${base + 1} 0 L${base + OPEN_MARKER_DEPTH + 1} ${h / 2} L${base + 1} ${h} L0 ${h} Z`}
  {#if openMarker.pinned}
    {@const up = openMarker.pinned === 'top'}
    {@const ax = base + OPEN_MARKER_DEPTH * 0.4}
    {@const ay = h / 2}
    <button type="button" data-open-marker data-pinned={openMarker.pinned} aria-label={$_('messageList.showOpenMessage')} title={$_('messageList.showOpenMessage')} class="fixed z-30 cursor-pointer border-0 bg-transparent p-0 opacity-60 transition-opacity hover:opacity-100" style:left="{openMarker.left - 1}px" style:top="{openMarker.top}px" style:width="{base + OPEN_MARKER_DEPTH + 2}px" style:height="{h}px" onclick={scrollToOpenRow}>
      <svg aria-hidden="true" class="block" width={base + OPEN_MARKER_DEPTH + 2} height={h} viewBox="0 0 {base + OPEN_MARKER_DEPTH + 2} {h}">
        <path d={shape} fill={openMarker.tip} />
        <path d="M{base + 1} 0 L{base + OPEN_MARKER_DEPTH + 1} {h / 2} L{base + 1} {h}" fill="none" stroke="var(--border)" stroke-width="1" stroke-linejoin="round" />
        <path data-marker-arrow={up ? 'up' : 'down'} d={up ? `M${ax - 3} ${ay + 1.5} L${ax} ${ay - 1.5} L${ax + 3} ${ay + 1.5}` : `M${ax - 3} ${ay - 1.5} L${ax} ${ay + 1.5} L${ax + 3} ${ay - 1.5}`} fill="none" stroke="var(--muted-foreground)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>
  {:else}
  <svg data-open-marker data-highlight={openMarker.highlight} aria-hidden="true" class="pointer-events-none fixed z-30" style:left="{openMarker.left - 1}px" style:top="{openMarker.top}px" style:clip-path="inset({openMarker.clipTop}px 0 {openMarker.clipBottom}px 0)" width={base + OPEN_MARKER_DEPTH + 2} height={h} viewBox="0 0 {base + OPEN_MARKER_DEPTH + 2} {h}">
    <path d={shape} fill={openMarker.fill} />
    {#if openMarker.highlight}
      <path d={shape} fill={openMarker.rowFill} />
      <path data-marker-outline d="M0 0.5 L{base + 1} 0.5 L{base + OPEN_MARKER_DEPTH + 0.5} {h / 2} L{base + 1} {h - 0.5} L0 {h - 0.5}" fill="none" stroke={openMarker.rowStroke} stroke-width="1" stroke-linejoin="round" />
    {:else}
      <path data-marker-tip d={shape} fill={openMarker.tip} />
      <path data-marker-outline d="M{base + 1} 0 L{base + OPEN_MARKER_DEPTH + 1} {h / 2} L{base + 1} {h}" fill="none" stroke="var(--border)" stroke-width="1" stroke-linejoin="round" />
    {/if}
  </svg>
  {/if}
{/if}
