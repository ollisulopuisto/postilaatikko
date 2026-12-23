<script lang="ts">
  // The reading pane's commands. At most nine are always visible (owner
  // 2026-12-23); the rest, and those a narrow pane has no room for, are in the
  // ⋯ menu with their keys. One row, whatever the width.
  import type { Snippet } from 'svelte'
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { withShortcut, ariaKeyshortcuts } from '$lib/keyboard/format'
  import ShortcutHint from '$lib/components/shortcuts/ShortcutHint.svelte'
  import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator } from '$lib/components/ui/dropdown-menu'
  import { toolbarOverflow, type ToolbarAction } from './readerToolbar'

  interface Props {
    /** Groups of buttons, in order. */
    groups: ToolbarAction[][]
    /** Groups of menu items that never have a button. */
    more: ToolbarAction[][]
    /** Ids in the order they move into the menu when the pane is narrow. */
    dropOrder: string[]
    /** The way back or a mode that is on, before the commands. */
    lead?: Snippet
    /** Buttons with a state of their own (Later, Snooze). */
    tail?: Snippet
    tailCount?: number
  }

  let { groups, more, dropOrder, lead, tail, tailCount = 0 }: Props = $props()
  let width = $state(0)
  let leadWidth = $state(0)
  const dropped = $derived(toolbarOverflow(groups, dropOrder, width - leadWidth, tailCount))
  const shown = $derived(groups.map(group => group.filter(action => !dropped.has(action.id))).filter(group => group.length))
  const menu = $derived([groups.flat().filter(action => dropped.has(action.id)), ...more].filter(group => group.length))
</script>

<div class="spark-viewer-toolbar relative z-20 shrink-0 border-b border-border" role="toolbar" aria-label={$_('viewer.toolbar')}>
  <div class="flex items-center justify-between gap-4" bind:clientWidth={width}>
    <div class="flex items-center gap-4">
      {#if lead}<div class="flex shrink-0 items-center gap-2" bind:clientWidth={leadWidth}>{@render lead()}</div>{/if}
      {#each shown as group (group[0].id)}
        <div class="flex items-center gap-1" data-toolbar-group>
          {#each group as action (action.id)}
            <button
              type="button"
              class="viewer-toolbar-action"
              data-tooltip={action.shortcut ? withShortcut(action.hint ?? action.label, action.shortcut) : action.hint ?? action.label}
              data-native-action={action.native}
              aria-label={action.label}
              aria-keyshortcuts={action.shortcut ? ariaKeyshortcuts(action.shortcut) : undefined}
              aria-busy={action.busy}
              disabled={action.disabled}
              onclick={action.run}
            >
              <Icon icon={action.icon} class="h-5 w-5 {action.on ? 'text-yellow-500 icon-filled' : ''}" />
            </button>
          {/each}
        </div>
      {/each}
    </div>
    <div class="flex items-center gap-1" data-toolbar-group>
      {@render tail?.()}
      <DropdownMenu>
        <DropdownMenuTrigger class="viewer-toolbar-action" data-tooltip={$_('viewer.moreActions')} aria-label={$_('viewer.moreActions')} data-toolbar-more>
          <Icon icon="lucide:ellipsis" class="h-5 w-5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {#each menu as group, index (group[0].id)}
            {#if index}<DropdownMenuSeparator />{/if}
            {#each group as action (action.id)}
              <DropdownMenuItem disabled={action.disabled} onSelect={action.run}>
                <Icon icon={action.icon} class="mr-2 h-4 w-4 shrink-0 {action.on ? 'text-yellow-500 icon-filled' : 'text-muted-foreground'}" />
                {action.label}
                {#if action.checked}<Icon icon="lucide:check" class="ml-3 h-4 w-4 shrink-0" /><span class="sr-only">{$_('viewer.currentMode')}</span>{/if}
                {#if action.shortcut}<ShortcutHint id={action.shortcut} />{/if}
              </DropdownMenuItem>
            {/each}
          {/each}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  </div>
</div>

<style>
  /* Selkeä, Controls beside the content: a level of its own and soft buttons,
     a fill without an outline, so no button could be taken for a message. */
  .spark-viewer-toolbar {
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-height: 70px;
    padding: 0.75rem 1.5rem;
    background: var(--surface-raised);
  }
  .spark-viewer-toolbar :global(.viewer-toolbar-action) {
    position: relative;
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    width: 2.25rem;
    height: 2.25rem;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: var(--surface-active);
    color: var(--text);
    transition: border-color 90ms ease;
  }
  .spark-viewer-toolbar :global(.viewer-toolbar-action:hover:not(:disabled)) { border-color: var(--text-secondary); }
  .spark-viewer-toolbar :global(.viewer-toolbar-action:focus-visible) { outline: 2px solid var(--focus-ring); outline-offset: 2px; }
  .spark-viewer-toolbar :global(.viewer-toolbar-action:disabled) { background: var(--surface-panel); color: var(--text-disabled); }
  .spark-viewer-toolbar :global(.viewer-toolbar-action[aria-pressed='true']) { border-color: var(--border-strong); color: var(--accent-text); }

  .spark-viewer-toolbar :global(.viewer-toolbar-action::after) {
    content: attr(data-tooltip);
    position: absolute;
    left: 50%;
    top: calc(100% + 0.5rem);
    z-index: 100;
    transform: translateX(-50%);
    width: max-content;
    max-width: 14rem;
    padding: 0.35rem 0.55rem;
    border-radius: var(--radius-md);
    background: var(--popover);
    color: var(--popover-foreground);
    box-shadow: var(--shadow-raised);
    font-size: 0.75rem;
    font-weight: 500;
    line-height: 1rem;
    white-space: nowrap;
    opacity: 0;
    visibility: hidden;
    pointer-events: none;
    transition: opacity 120ms ease, visibility 120ms ease;
  }
  .spark-viewer-toolbar :global([data-toolbar-group]:last-child .viewer-toolbar-action::after) { left: auto; right: 0; transform: none; }
  .spark-viewer-toolbar :global(.viewer-toolbar-action:hover::after),
  .spark-viewer-toolbar :global(.viewer-toolbar-action:focus-visible::after) { opacity: 1; visibility: visible; }
  .spark-viewer-toolbar :global(.viewer-toolbar-action[data-state='open']::after) { opacity: 0; visibility: hidden; }
</style>
