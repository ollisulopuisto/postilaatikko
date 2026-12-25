<script lang="ts" generics="C">
  // Draws something made of a late part: at once when its code is here, and
  // otherwise as soon as it has come. `wanted` false waits for the background
  // load instead of asking for the code.
  import type { Snippet } from 'svelte'
  import type { LatePart } from './latePart.svelte'
  import { toasts } from '$lib/stores/toast'
  import { _ } from '$lib/i18n'

  let { part, wanted = true, onFail, children }: { part: LatePart<C>; wanted?: boolean; onFail?: () => void; children: Snippet<[C]> } = $props()

  $effect(() => {
    if (!wanted || part.current) return
    let still = true
    part.bring().catch((error: unknown) => {
      console.error('[late] a part of the app did not load:', error)
      if (!still) return
      toasts.error($_('common.partFailed'))
      onFail?.()
    })
    return () => { still = false }
  })
</script>

{#if part.current}{@render children(part.current)}{/if}
