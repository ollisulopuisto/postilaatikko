<script lang="ts">
  // Always-visible two-state switch between the two ways to read a thread.
  // Both modes show at once and the current one is pressed, so the toolbar
  // says which mode is on. Icons only: text labels wrapped the viewer toolbar
  // onto two rows. The name shows on hover.
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import type { ReaderMode } from './readerMode'

  interface Props {
    mode: ReaderMode
    onChange: (mode: ReaderMode) => void
  }

  let { mode, onChange }: Props = $props()
</script>

<div class="reader-mode-toggle inline-flex items-center gap-0.5 rounded-lg p-0.5" role="group" aria-label={$_('viewer.readerMode')} data-reader-mode={mode}>
  <button
    type="button"
    class="viewer-toolbar-action reader-mode-option hover:bg-muted transition-colors duration-150"
    class:reader-mode-active={mode === 'conversation'}
    aria-pressed={mode === 'conversation'}
    data-tooltip={$_('viewer.readerConversation')}
    aria-label={$_('viewer.readerConversation')}
    onclick={() => onChange('conversation')}
  >
    <Icon icon={mode === 'conversation' ? 'mdi:chat' : 'mdi:chat-outline'} class="w-5 h-5" />
  </button>
  <button
    type="button"
    class="viewer-toolbar-action reader-mode-option hover:bg-muted transition-colors duration-150"
    class:reader-mode-active={mode === 'traditional'}
    aria-pressed={mode === 'traditional'}
    data-tooltip={$_('viewer.readerTraditional')}
    aria-label={$_('viewer.readerTraditional')}
    onclick={() => onChange('traditional')}
  >
    <Icon icon="mdi:format-list-bulleted" class="w-5 h-5" />
  </button>
</div>

<style>
  /* A segmented control: a muted track with a raised thumb under the current
     mode. The dark toolbar forces 36px rounded squares on every button, which
     turned each half into a blob, so the sizing is overridden here. */
  .reader-mode-toggle { background: hsl(var(--muted)); }
  :global(.spark-viewer-toolbar) .reader-mode-toggle .reader-mode-option {
    width: 2rem; height: 1.75rem; padding: 0; border-radius: 0.375rem;
    display: inline-flex; align-items: center; justify-content: center;
    color: hsl(var(--muted-foreground)); background: transparent;
  }
  .reader-mode-toggle .reader-mode-option:hover { color: hsl(var(--foreground)); }
  .reader-mode-toggle .reader-mode-option.reader-mode-active,
  .reader-mode-toggle .reader-mode-option.reader-mode-active:hover {
    background: hsl(var(--background)); color: hsl(var(--primary));
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.3);
  }
  .reader-mode-toggle .reader-mode-option :global(svg) { width: 1.125rem; height: 1.125rem; }
</style>
