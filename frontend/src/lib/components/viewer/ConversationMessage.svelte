<script lang="ts">
  // Body of one message in the conversation timeline (UX-008). It asks the
  // backend to split the stored body into new text, quoted history and a
  // signature, shows the new text, and keeps the rest in the original view. Text the
  // extractor could not classify is never folded, and when the split is
  // unavailable, uncertain or fails, the original message is shown exactly as
  // before. Every piece is still rendered by EmailBody, so link handling,
  // remote-image blocking, inline images and dark mode behave as they always did.
  import Icon from '@iconify/svelte'
  import { GetReplyContent } from '../../../../wailsjs/go/app/App'
  import EmailBody from './EmailBody.svelte'
  import { _ } from '$lib/i18n'
  import type { BodyPlan } from './replyContent'
  import { keptReplyPlan, loadReplyPlan } from './replyPlans'
  import type { ReaderMode } from './readerMode'

  interface Props {
    conversationId?: string
    messageId: string
    accountId: string
    /** What EmailBody would show for this message today (decrypted when it is). */
    bodyHtml?: string
    bodyText?: string
    fromEmail?: string
    /** False for header-only and encrypted messages: they show the original. */
    extractable?: boolean
    /** Traditional shows every message in full and asks for no split. */
    mode?: ReaderMode
    onCompose?: (to: string) => void
    onImagesLoaded?: () => void
    encryptedInlineAttachments?: Record<string, string>
    darken?: boolean
    /** The rendered mail's edge colour, or '' when it has none to match. */
    onBackground?: (color: string) => void
  }

  let props: Props = $props()

  // The thread is replaced as a whole when it has been checked against the
  // helper. Values that came back the same must not draw the mail again.
  const conversationId = $derived(props.conversationId ?? '')
  const messageId = $derived(props.messageId)
  const accountId = $derived(props.accountId)
  const bodyHtml = $derived(props.bodyHtml ?? '')
  const bodyText = $derived(props.bodyText ?? '')
  const fromEmail = $derived(props.fromEmail ?? '')
  const extractable = $derived(props.extractable ?? true)
  const mode = $derived(props.mode ?? 'conversation')
  const encryptedInlineAttachments = $derived(props.encryptedInlineAttachments)
  const darken = $derived(props.darken ?? false)
  const onCompose = $derived(props.onCompose)
  const onImagesLoaded = $derived(props.onImagesLoaded)
  const onBackground = $derived(props.onBackground)

  const ORIGINAL: BodyPlan = { mode: 'original', reason: 'unavailable' }

  // null while the split is being prepared.
  let plan = $state.raw<BodyPlan | null>(null)
  let showFull = $state(false)
  let bodyRefs = $state<Record<string, { getPrintableHtml(): Promise<string> }>>({})

  // A different message starts folded again.
  let lastMessageId = ''
  $effect(() => {
    if (messageId !== lastMessageId) {
      lastMessageId = messageId
      showFull = false
    }
  })

  // Before drawing, so that a split already at hand is in the first frame.
  $effect.pre(() => {
    // Re-run when the message or its body changes (for example a late download).
    const html = bodyHtml
    const text = bodyText
    const id = messageId
    const account = accountId
    if (!extractable || mode === 'traditional') {
      plan = ORIGINAL
      return
    }
    const kept = keptReplyPlan(account, id, html, text)
    plan = kept
    if (kept) return
    let stale = false
    loadReplyPlan(account, id, html, text, () => GetReplyContent(account, id, '', false))
      .then((made) => {
        if (!stale) plan = made
      })
      .catch((err) => {
        // Superseded or failed: show the original rather than nothing.
        console.warn('[ConversationMessage] reply content unavailable:', err)
        if (!stale) plan = { mode: 'original', reason: 'error' }
      })
    return () => {
      stale = true
    }
  })

  /** Printable HTML of what is on screen: every shown piece, in order. */
  export async function getPrintableHtml(): Promise<string> {
    const parts: string[] = []
    for (const ref of Object.values(bodyRefs)) {
      try {
        parts.push(await ref.getPrintableHtml())
      } catch {
        // A piece that cannot print is skipped; the others still do.
      }
    }
    return parts.join('')
  }
</script>

{#snippet original()}
  <EmailBody
    {conversationId}
    bind:this={bodyRefs['original']}
    {messageId}
    {accountId}
    {bodyHtml}
    {bodyText}
    {fromEmail}
    {onCompose}
    {onImagesLoaded}
    {encryptedInlineAttachments}
    {darken}
    {onBackground}
    compact={mode === 'conversation' && !showFull}
  />
{/snippet}

{#if plan === null}
  <div class="text-muted-foreground text-sm italic py-4" role="status">
    <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin inline-block align-text-bottom" />
    {$_('viewer.preparingMessage')}
  </div>
{:else if plan.mode === 'original' || showFull}
  {#if plan.mode === 'blocks'}
    <div class="mb-1 flex justify-end">
      <button
        type="button"
        class="text-xs text-muted-foreground hover:text-foreground underline underline-offset-2"
        aria-pressed="true"
        data-original-toggle
        onclick={() => (showFull = false)}
        onkeydown={(e) => e.stopPropagation()}
      >
        {$_('viewer.showSplitMessage')}
      </button>
    </div>
  {/if}
  {@render original()}
{:else}
  <div class="flex justify-end h-5">
    <button type="button" class="px-1 text-muted-foreground hover:text-foreground rounded"
      aria-label={$_('viewer.showFullMessage')} title={$_('viewer.showFullMessage')}
      data-original-toggle onclick={() => (showFull = true)} onkeydown={(e) => e.stopPropagation()}>
      <Icon icon="lucide:ellipsis" class="w-4 h-4" />
    </button>
  </div>
  <div class="space-y-2" data-reply-content="blocks">
    {#each plan.blocks as block (block.id)}
      {#if !block.collapsed}
        <EmailBody
          {conversationId}
          bind:this={bodyRefs[block.id]}
          messageId={messageId}
          {accountId}
          bodyHtml={block.format === 'html' ? block.content : ''}
          bodyText={block.format === 'text' ? block.content : ''}
          {fromEmail}
          {onCompose}
          {onImagesLoaded}
          {encryptedInlineAttachments}
          {darken}
          {onBackground}
          compact
        />
      {/if}
    {/each}
  </div>
{/if}
