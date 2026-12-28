<script lang="ts">
  import { getContext, type Snippet } from 'svelte'

  interface Props {
    /** The row's name in $lib/settings/panes, where search finds it. */
    id: string
    label?: string
    /** The id of the control the label names, when there is only one. */
    for?: string
    help?: string
    /** How many rows its table has: a long one shows only the first ones. */
    count?: number
    /** The content takes the whole width, with the label above it. */
    wide?: boolean
    children: Snippet
  }

  let { id, label: name = '', count = 0, for: control, help = '', wide = false, children }: Props = $props()

  const label = $derived(count > 0 ? `${name} (${count})` : name)
  const search = getContext<{ found: (id: string) => boolean } | undefined>('settings-search')
</script>

<div class="settings-row" class:settings-row-wide={wide} class:settings-row-found={search?.found(id)} data-setting={id}>
  {#if control}
    <label class="settings-label" for={control}>{label}</label>
  {:else}
    <span class="settings-label" id="setting-{id}">{label}</span>
  {/if}
  <div class="settings-field" role={control ? undefined : 'group'} aria-labelledby={control || !label ? undefined : `setting-${id}`}>
    {@render children()}
    {#if help}<p class="settings-help">{help}</p>{/if}
  </div>
</div>
