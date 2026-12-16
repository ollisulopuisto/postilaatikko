<script lang="ts">
  interface Props {
    'aria-label'?: string
    checked?: boolean
    disabled?: boolean
    onCheckedChange?: (checked: boolean) => void
    id?: string
    class?: string
  }

  let {
    'aria-label': ariaLabel,
    checked = $bindable(false),
    disabled = false,
    onCheckedChange,
    id,
    class: className = '',
  }: Props = $props()

  function handleClick() {
    if (disabled) return
    checked = !checked
    onCheckedChange?.(checked)
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (disabled) return
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      handleClick()
    }
  }
</script>

<button
  type="button"
  role="switch"
  aria-checked={checked}
  aria-disabled={disabled}
  aria-label={ariaLabel ?? (checked ? 'Toggle on' : 'Toggle off')}
  {id}
  class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:cursor-not-allowed disabled:opacity-50 {checked ? 'bg-primary' : 'bg-muted-foreground'} {className}"
  onclick={handleClick}
  onkeydown={handleKeyDown}
  {disabled}
>
  <span
    class="inline-block h-5 w-5 shrink-0 transform rounded-full bg-background shadow-lg transition-transform {checked ? 'translate-x-5' : 'translate-x-1'}"
  ></span>
</button>
