<script lang="ts">
  import { onMount } from 'svelte'
  import { composerPart } from '$lib/late/parts'
  // @ts-ignore - Wails-generated imports
  import { PrepareComposerReply } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - Wails-generated types
  import { smtp } from '../../../../wailsjs/go/models'
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'

  interface Props {
    accountId: string
    messageId: string
    mode: 'reply' | 'reply-all'
    imagesLoaded?: boolean
    onClose: () => void
    onSent: () => void
    onFallback: () => void
  }

  let { accountId, messageId, mode, imagesLoaded = false, onClose, onSent, onFallback }: Props = $props()
  let initialMessage = $state<smtp.ComposeMessage | null>(null)
  let failed = $state(false)

  onMount(() => {
    let current = true
    void Promise.all([PrepareComposerReply(accountId, messageId, mode), composerPart.bring()]).then(([message]: [smtp.ComposeMessage | null, unknown]) => {
      if (current) initialMessage = message
    }).catch((error: unknown) => {
      console.error('Failed to prepare inline reply:', error)
      if (!current) return
      failed = true
      onFallback()
    })
    return () => { current = false }
  })
</script>

<section class="mt-6 mx-auto h-[min(520px,65vh)] min-h-[360px] max-w-5xl overflow-hidden rounded-xl" aria-label={$_(mode === 'reply-all' ? 'shortcuts.action.replyAll' : 'shortcuts.action.reply')}>
  {#if initialMessage && composerPart.current}
    {@const Composer = composerPart.current}
    <Composer
      {accountId}
      {messageId}
      {initialMessage}
      imagesLoaded={imagesLoaded}
      variant="compact"
      onClose={onClose}
      onSent={onSent}
    />
  {:else if !failed}
    <div class="flex h-full items-center justify-center gap-2 rounded-xl border border-border bg-background text-sm text-muted-foreground" role="status">
      <Icon icon="lucide:loader-circle" class="h-4 w-4 animate-spin" />
      {$_('common.loading')}
    </div>
  {/if}
</section>
