<script lang="ts">
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { withShortcut, ariaKeyshortcuts } from '$lib/keyboard/format'
  import { snoozeDialog } from '$lib/stores/snoozeDialog.svelte'

  let { nativeMenu=false, accountId, conversationId }: { nativeMenu?: boolean; accountId: string; conversationId: string } = $props()
  const label = $derived($_('snooze.title'))
  const usable = $derived(!!accountId && accountId !== 'unified' && accountId !== 'virtual' && !!conversationId)
</script>

<button type="button" data-native-action={nativeMenu ? 'mail.snooze' : undefined}
  class="viewer-toolbar-action"
  data-tooltip={withShortcut(label, 'mail.snooze')} aria-label={label} aria-keyshortcuts={ariaKeyshortcuts('mail.snooze')}
  disabled={!usable}
  onclick={(event) => { event.preventDefault(); event.stopPropagation(); snoozeDialog.show([{ accountId, conversationId }]) }}
  onkeydown={event => event.stopPropagation()}
>
  <Icon icon="lucide:clock" class="size-5" />
</button>
