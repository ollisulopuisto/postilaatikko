<script lang="ts">
  import { tick } from 'svelte'

  interface Props {
    checked: boolean
    label: string
    help?: string
    disabled?: boolean
    onchange: (checked: boolean) => void
  }

  let { checked, label, help = '', disabled = false, onchange }: Props = $props()

  const id = $props.id()

  async function change(event: Event & { currentTarget: HTMLInputElement }) {
    const box = event.currentTarget
    onchange(box.checked)
    // The box shows the setting, not the click: a change can wait for an answer.
    await tick()
    box.checked = checked
  }
</script>

<div class="settings-check">
  <input {id} type="checkbox" class="accent-primary" {checked} {disabled} onchange={change} aria-describedby={help ? `${id}-help` : undefined} />
  <div class="min-w-0">
    <label for={id}>{label}</label>
    {#if help}<p id="{id}-help" class="settings-help">{help}</p>{/if}
  </div>
</div>
