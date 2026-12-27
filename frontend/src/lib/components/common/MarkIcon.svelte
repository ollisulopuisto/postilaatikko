<script lang="ts">
  // The icon of a button that puts a mark on a thing in a list and takes it off
  // (docs/motion.md): an outline is the offer, a filled icon the mark. In a row
  // the outline is there on the active row only. Pointed at, the icon grows and
  // takes its colour; pressed, the mark leaps up. The button around it needs the
  // class `mark-button`, and `mark-button-row` in a row.
  import Icon from '@iconify/svelte'
  import { DRAWN, markGone, markLeap } from '$lib/markMotion'

  let { icon, on, size = 'size-4', color = 'var(--primary)', name }: { icon: string; on: boolean; size?: string; color?: string; name: string } = $props()
</script>

<span class="mark relative inline-flex" class:mark-on={on} style:--mark={color} style:--drawn={DRAWN}>
  <span class="mark-offer inline-flex"><Icon {icon} class={size} /></span>
  {#if on}<span in:markLeap out:markGone class="mark-set" data-mark={name}><Icon {icon} class="icon-filled size-full" /></span>{/if}
</span>

<style>
  .mark { transition: transform 140ms var(--ease-settle); }
  .mark-offer { transition: opacity 120ms, color 120ms; }
  /* Drawn large and shrunk, so that the leap is sharp. */
  .mark-set {
    position: absolute;
    inset: calc((1 - var(--drawn)) * 50%);
    transform: scale(calc(1 / var(--drawn)));
    color: var(--mark);
  }

  :global(.mark-button-row) .mark-offer { opacity: 0; }
  :global([data-conversation-row][data-active="true"] .mark-button-row) .mark-offer,
  :global(.mark-button-row:focus-visible) .mark-offer { opacity: 1; }
  .mark-on .mark-offer,
  :global([data-conversation-row][data-selecting="true"] .mark-button-row) .mark-offer { opacity: 0 !important; }

  :global(.mark-button:not(:disabled):hover) .mark { transform: scale(1.3); }
  :global(.mark-button:not(:disabled):hover) .mark-offer { opacity: 1; color: var(--mark); }
  :global(.mark-button:not(:disabled):hover) .mark-offer :global([fill="none"]),
  :global(.mark-button:not(:disabled):hover) .mark-offer :global([fill="none"] *) { fill: color-mix(in srgb, currentColor 45%, transparent); }
  /* The leap starts from the icon's own size, or it would be cut by the row. */
  :global(.mark-button:not(:disabled):hover) .mark-on { transform: scale(1.1); }
  :global(.mark-button:not(:disabled):active) .mark { transform: scale(0.88); }

  @media (prefers-reduced-motion: reduce) {
    .mark { transition: none; transform: none !important; }
  }
</style>
