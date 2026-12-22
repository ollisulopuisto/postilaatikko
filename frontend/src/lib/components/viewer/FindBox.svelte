<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { messageFind, setFindQuery, findPosition, findTotal, stepFind } from './messageFind.svelte'

  let input = $state<HTMLInputElement>()

  // Only when the user opened the box: it also returns with the next message,
  // where taking the cursor would pull it out of the message list.
  $effect(() => {
    if (!messageFind.focus || !input) return
    messageFind.focus = false
    input.focus()
    input.select()
  })
  onMount(() => () => { messageFind.focus = false })

  const total = $derived(findTotal())
  const buttonClass = 'inline-flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-40'

  function handleKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') messageFind.open = false
    else if (event.key === 'Enter' && event.target === input) {
      event.preventDefault()
      stepFind(event.shiftKey ? -1 : 1)
    } else return
    event.stopPropagation()
  }
</script>

<div role="search" aria-label={$_('searchUI.find')} class="find-box absolute right-4 top-2 z-20 flex h-10 items-center gap-1 rounded-lg pl-3 pr-1.5 shadow-md">
  <Icon icon="lucide:search" class="size-4 shrink-0 text-muted-foreground" />
  <input bind:this={input} type="search" onkeydown={handleKeydown} aria-label={$_('searchUI.find')} placeholder={$_('searchUI.find')} value={messageFind.query} oninput={event => setFindQuery(event.currentTarget.value)}
    class="min-w-0 flex-1 bg-transparent px-1 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none" />
  <span role="status" class="shrink-0 px-1 text-xs tabular-nums text-muted-foreground">{messageFind.query ? (total ? `${findPosition()}/${total}` : $_('searchUI.noMatches')) : ''}</span>
  <button type="button" class={buttonClass} onkeydown={handleKeydown} disabled={!total} title={$_('searchUI.previousMatch')} aria-label={$_('searchUI.previousMatch')} onclick={() => stepFind(-1)}><Icon icon="lucide:chevron-up" class="size-4" /></button>
  <button type="button" class={buttonClass} onkeydown={handleKeydown} disabled={!total} title={$_('searchUI.nextMatch')} aria-label={$_('searchUI.nextMatch')} onclick={() => stepFind(1)}><Icon icon="lucide:chevron-down" class="size-4" /></button>
  <button type="button" class={buttonClass} onkeydown={handleKeydown} title={$_('searchUI.closeFind')} aria-label={$_('searchUI.closeFind')} onclick={() => { messageFind.open = false }}><Icon icon="lucide:x" class="size-4" /></button>
</div>

<style>
  .find-box {
    width: min(21.25rem, calc(100% - 2rem));
    background: var(--surface-raised);
  }
  .find-box:focus-within { outline: 2px solid var(--ring); outline-offset: -1px; }
  /* The box has its own Close button. */
  input::-webkit-search-cancel-button { display: none; }
</style>
