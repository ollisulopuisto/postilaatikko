<script lang="ts">
  // The mail is to be encrypted, but not for everybody it goes to: whose key or
  // certificate is missing, with a way to add it or to go without encryption.
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import type { MailSecurity } from './composerSecurity.svelte'

  let { security }: { security: MailSecurity } = $props()
</script>

{#each [{ method: security.smime, text: 'composer.noCertFor' }, { method: security.pgp, text: 'composer.noPGPKeyFor' }] as { method, text } (text)}
  {#if method.missing.length > 0}
    <div class="flex items-center gap-2 text-xs px-3 py-1.5 bg-amber-50 dark:bg-amber-950/30 border-t border-amber-200 dark:border-amber-800 text-amber-700 dark:text-amber-300">
      <Icon icon="lucide:triangle-alert" class="w-3.5 h-3.5 flex-shrink-0" />
      <span class="flex-1">{$_(text, { values: { emails: method.missing.join(', ') } })}</span>
      <button onclick={() => method.importKey()} class="px-2 py-0.5 rounded bg-amber-200 dark:bg-amber-800 hover:bg-amber-300 dark:hover:bg-amber-700 font-medium transition-colors">{$_('composer.import')}</button>
      <button onclick={() => method.encrypt = false} class="px-2 py-0.5 rounded hover:bg-amber-200 dark:hover:bg-amber-800 font-medium transition-colors">{$_('common.cancel')}</button>
    </div>
  {/if}
{/each}
