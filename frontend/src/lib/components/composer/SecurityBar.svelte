<script lang="ts">
  // Sign and encrypt this mail: a row for PGP and one for S/MIME, each only when
  // the sender has a key or a certificate for it.
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import Switch from '$lib/components/ui/switch/Switch.svelte'
  import type { MailSecurity } from './composerSecurity.svelte'

  let { security }: { security: MailSecurity } = $props()

  const rows = [
    { kind: 'pgp', name: 'PGP', icon: 'lucide:lock', sign: 'composer.pgpSign', encrypt: 'composer.pgpEncrypt' },
    { kind: 'smime', name: 'S/MIME', icon: 'lucide:shield', sign: 'composer.smimeSign', encrypt: 'composer.smimeEncrypt' },
  ] as const
</script>

{#each rows as { kind, name, icon, ...titles } (kind)}
  {#if security[kind].available}
    <div class="flex items-center px-4 py-3.5 border-b border-border text-xs {security.keyMode === kind ? 'bg-muted/50' : ''}">
      <div class="flex items-center gap-1.5">
        <Icon {icon} class="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" />
        <span class="text-muted-foreground font-medium">{name}</span>
        {#if security[kind].keyName}
          <span class="text-muted-foreground">|</span>
          <span class="text-muted-foreground font-mono">{security[kind].keyName}</span>
        {/if}
      </div>
      <div class="flex items-center gap-3 ml-auto">
        {#if security.keyMode === kind}
          <span class="text-muted-foreground">{$_('composer.securityModeHint')}</span>
        {/if}
        {#each ['sign', 'encrypt'] as const as choice (choice)}
          <div class="flex items-center gap-1.5" title={$_(titles[choice])}>
            <span>{$_(`composer.${choice}`)}</span>
            <Switch bind:checked={() => security[kind][choice], on => security.set(kind, choice, on)} class="scale-75 origin-left" />
          </div>
        {/each}
      </div>
    </div>
  {/if}
{/each}
