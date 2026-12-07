<script lang="ts">
  // Always-visible switch between the two ways to read a thread: one icon
  // button that shows the current mode and switches to the other, so the way
  // back to the whole message never takes a search. The name shows on hover;
  // text labels wrapped the viewer toolbar onto two rows.
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import type { ReaderMode } from './readerMode'

  interface Props {
    mode: ReaderMode
    onChange: (mode: ReaderMode) => void
  }

  let { mode, onChange }: Props = $props()
  const next = $derived<ReaderMode>(mode === 'conversation' ? 'traditional' : 'conversation')
  const name = (option: ReaderMode) => option === 'conversation' ? $_('viewer.readerConversation') : $_('viewer.readerTraditional')
  const label = $derived(`${$_('viewer.readerMode')}: ${name(mode)} → ${name(next)}`)
</script>

<button
  type="button"
  class="viewer-toolbar-action reader-mode-toggle p-2 rounded-md hover:bg-muted transition-all duration-150 hover:-translate-y-0.5 hover:scale-105 hover:shadow-sm active:translate-y-0 active:scale-95"
  data-reader-mode={mode}
  data-tooltip={label}
  aria-label={label}
  onclick={() => onChange(next)}
>
  <Icon icon={mode === 'conversation' ? 'mdi:chat-outline' : 'mdi:email-outline'} class="w-5 h-5 text-muted-foreground" />
</button>
