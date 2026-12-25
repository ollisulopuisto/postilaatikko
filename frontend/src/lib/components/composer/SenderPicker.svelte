<script lang="ts">
  // The From field: every sender of every account, by account.
  import { _ } from '$lib/i18n'
  import * as Select from '$lib/components/ui/select'
  import type { ComposerSenders } from './composerSenders.svelte'

  interface Props {
    senders: ComposerSenders
    onPick: (id: string) => void
    /** In the footer of the docked composer: the address only, and the list opens upward. */
    compact?: boolean
  }

  let { senders, onPick, compact = false }: Props = $props()
</script>

{#snippet list()}
  {#each senders.groups as group (group.account?.id)}
    <Select.Group>
      <Select.GroupHeading class="{compact ? '' : 'flex items-center gap-1.5'} px-2 py-1 text-xs font-medium text-muted-foreground">
        {#if group.account?.color && !compact}
          <span class="inline-block w-2 h-2 rounded-full flex-shrink-0" style="background-color: {group.account.color}"></span>
        {/if}
        {group.account?.name || group.account?.email}
      </Select.GroupHeading>
      {#each group.identities || [] as identity (identity.id)}
        <Select.Item value={identity.id} label="{identity.name} <{identity.email}>" />
      {/each}
    </Select.Group>
  {:else}
    <!-- Single account (detached window) -->
    {#each senders.all as identity (identity.id)}
      <Select.Item value={identity.id} label="{identity.name} <{identity.email}>" />
    {/each}
  {/each}
{/snippet}

{#if compact}
  <Select.Root value={senders.selectedId} onValueChange={onPick}>
    <Select.Trigger data-native-action="composer.identity" class="h-7 max-w-full px-1 border-0 bg-transparent shadow-none focus:ring-0 text-xs text-muted-foreground">
      <Select.Value placeholder={$_('composer.selectIdentity')}>
        {#if senders.selectedId}
          {@const identity = senders.selected}
          {#if identity}
            <span class="truncate" title="{identity.name} <{identity.email}>">{identity.email}</span>
          {/if}
        {/if}
      </Select.Value>
    </Select.Trigger>
    <Select.Content side="top" align="end">
      {@render list()}
    </Select.Content>
  </Select.Root>
{:else}
  <Select.Root value={senders.selectedId} onValueChange={onPick}>
    <Select.Trigger data-native-action="composer.identity" class="h-8 px-0 border-0 bg-transparent shadow-none focus:ring-0">
      <Select.Value placeholder={$_('composer.selectIdentity')}>
        {#if senders.selectedId}
          {@const identity = senders.selected}
          {#if identity}
            {@const group = senders.groups.find(g => g.account?.id === identity.accountId)}
            {#if group?.account?.color}
              <span class="inline-block w-2 h-2 rounded-full mr-1.5 flex-shrink-0" style="background-color: {group.account.color}"></span>
            {/if}
            {identity.name} &lt;{identity.email}&gt;
          {/if}
        {/if}
      </Select.Value>
    </Select.Trigger>
    <Select.Content>
      {@render list()}
    </Select.Content>
  </Select.Root>
{/if}
