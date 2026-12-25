<script lang="ts">
  interface Props {
    id: string
    value: string
    options: { value: string; label: string }[]
    disabled?: boolean
    'aria-label'?: string
    onchange: (value: string) => void
  }

  let { id, value, options, disabled = false, 'aria-label': ariaLabel, onchange }: Props = $props()
</script>

<select {id} class="settings-select" {value} {disabled} aria-label={ariaLabel} onchange={event => onchange(event.currentTarget.value)}>
  {#each options as option (option.value)}
    <option value={option.value}>{option.label}</option>
  {/each}
</select>
