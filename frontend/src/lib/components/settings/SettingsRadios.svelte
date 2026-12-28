<script lang="ts">
  /** A choice of two; three or more are a SettingsSelect (Selkeä, Settings). */
  interface Props {
    name: string
    value: string
    options: { value: string; label: string }[]
    onchange: (value: string) => void
  }

  let { name, value, options, onchange }: Props = $props()
</script>

{#each options as option (option.value)}
  <label class="settings-check">
    <input type="radio" name="settings-{name}" class="accent-primary" checked={value === option.value} onchange={() => onchange(option.value)} />
    <span>{option.label}</span>
  </label>
{/each}
