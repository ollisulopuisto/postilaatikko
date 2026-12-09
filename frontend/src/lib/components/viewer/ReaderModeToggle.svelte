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

<div class="reader-mode-toggle inline-flex items-center rounded-md border border-border p-0.5" role="group" aria-label={$_('viewer.readerMode')} data-reader-mode={mode}>
  <button
    type="button"
    class="viewer-toolbar-action reader-mode-option p-1 rounded hover:bg-muted transition-colors duration-150"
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
    class="viewer-toolbar-action reader-mode-option p-1 rounded hover:bg-muted transition-colors duration-150"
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
  .reader-mode-toggle .reader-mode-option { color: hsl(var(--muted-foreground)); opacity: 0.75; }
  .reader-mode-toggle .reader-mode-option:hover { opacity: 1; }
  .reader-mode-toggle .reader-mode-option.reader-mode-active { background: hsl(var(--primary)); color: hsl(var(--primary-foreground)); opacity: 1; }
</style>
