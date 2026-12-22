<script lang="ts">
  import { acceptSuggestions } from './recipientSuggestions'
  import { getContext } from 'svelte'
  import { RECIPIENT_MIME, endRecipientDrag, insertionIndex, recipientDrag } from './recipientDrag.svelte'
  import Icon from '@iconify/svelte'
  // @ts-ignore - Wails generated imports
  import { smtp, contact } from '../../../../wailsjs/go/models'
  import { type ComposerApi, COMPOSER_API_KEY, createMainWindowApi } from '$lib/composerApi'

  interface Props {
    recipients: smtp.Address[]
    placeholder?: string
    /** Tighter field treatment for the inline compact composer. */
    compact?: boolean
    /** Optional: search contacts function override */
    searchContactsFn?: (query: string, limit: number) => Promise<contact.Contact[]>
  }

  let { recipients = $bindable([]), placeholder = 'Add recipients...', searchContactsFn, compact = false }: Props = $props()

  // Get API from context or create default
  const contextApi = getContext<ComposerApi | undefined>(COMPOSER_API_KEY)
  const api: ComposerApi = contextApi || createMainWindowApi()

  // Use the prop function or fall back to API (evaluated each call to handle prop changes)
  function doSearchContacts(query: string, limit: number) {
    return searchContactsFn ? searchContactsFn(query, limit) : api.searchContacts(query, limit)
  }

  // State
  let inputValue = $state('')
  let suggestions = $state<contact.Contact[]>([])
  let showSuggestions = $state(false)
  let selectedIndex = $state(-1)
  let inputElement: HTMLInputElement
  let containerElement: HTMLDivElement
  let debounceTimer: ReturnType<typeof setTimeout> | null = null

  // Search contacts as user types
  async function searchContacts(query: string) {
    if (query.length < 2) {
      suggestions = []
      showSuggestions = false
      return
    }

    try {
      const results = await doSearchContacts(query, 10)
      suggestions = acceptSuggestions(results, {
        query,
        currentQuery: inputValue,
        focused: document.activeElement === inputElement,
        recipients,
      })
      showSuggestions = suggestions.length > 0
      selectedIndex = -1
    } catch (err) {
      console.error('Failed to search contacts:', err)
      suggestions = []
    }
  }

  function handleInput() {
    // Debounce the search
    if (debounceTimer) {
      clearTimeout(debounceTimer)
    }
    debounceTimer = setTimeout(() => {
      searchContacts(inputValue)
    }, 200)
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      if (showSuggestions && selectedIndex < suggestions.length - 1) {
        selectedIndex++
      }
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      if (showSuggestions && selectedIndex > 0) {
        selectedIndex--
      }
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (showSuggestions && selectedIndex >= 0) {
        selectSuggestion(suggestions[selectedIndex])
      } else if (inputValue.trim()) {
        addRecipient(inputValue.trim())
      }
    } else if (e.key === 'Escape') {
      showSuggestions = false
      selectedIndex = -1
    } else if (e.key === 'Backspace' && inputValue === '' && recipients.length > 0) {
      // Remove last recipient
      removeRecipient(recipients.length - 1)
    } else if (e.key === ',' || e.key === ';' || e.key === 'Tab') {
      if (inputValue.trim()) {
        e.preventDefault()
        addRecipient(inputValue.trim())
      }
    }
  }

  function selectSuggestion(contact: contact.Contact) {
    const address = new smtp.Address({
      name: contact.display_name || '',
      address: contact.email,
    })
    recipients = [...recipients, address]
    inputValue = ''
    suggestions = []
    showSuggestions = false
    selectedIndex = -1
    inputElement?.focus()
  }

  function addRecipient(value: string) {
    // Parse email address (handle "Name <email@example.com>" format)
    const emailRegex = /^(?:(.+?)\s*<)?([^\s<>]+@[^\s<>]+)>?$/
    const match = value.match(emailRegex)

    if (match) {
      const name = match[1]?.trim() || ''
      const email = match[2].toLowerCase()

      // Check if already added (handle both 'address' and 'email' field names)
      if (recipients.some(r => (r.address || (r as any).email || '').toLowerCase() === email)) {
        inputValue = ''
        return
      }

      const address = new smtp.Address({
        name: name,
        address: email,
      })
      recipients = [...recipients, address]
      inputValue = ''
      suggestions = []
      showSuggestions = false
    }
  }

  function removeRecipient(index: number) {
    recipients = recipients.filter((_, i) => i !== index)
    inputElement?.focus()
  }

  // ─── Drag-and-drop: reorder within field, move between To/Cc/Bcc fields ───
  // The whole row takes the drop, label and empty space included (owner
  // 2026-12-22: it was "SUPER particular about the location").

  const field = Symbol('recipient field')
  const draggingIndex = $derived(recipientDrag.current?.source === field ? recipients.indexOf(recipientDrag.current.recipient) : -1)
  const dropIndex = $derived(recipientDrag.over?.field === field ? recipientDrag.over.index : -1)

  function handleChipDragStart(e: DragEvent, index: number) {
    if (!e.dataTransfer) return
    const recipient = recipients[index]
    e.dataTransfer.setData(RECIPIENT_MIME, '1')
    e.dataTransfer.effectAllowed = 'move'
    const composer = containerElement.closest('[data-composer-root]')
    // Fields that were hidden appear now; changing the page inside dragstart
    // itself would cancel the drag.
    setTimeout(() => {
      recipientDrag.current = { source: field, recipient, composer, take: () => { recipients = recipients.filter(item => item !== recipient) } }
    }, 0)
  }

  function accepts(e: DragEvent): boolean {
    const drag = recipientDrag.current
    return !!drag && !!e.dataTransfer?.types.includes(RECIPIENT_MIME) && !!drag.composer?.contains(containerElement)
  }

  function handleRowDragOver(e: DragEvent) {
    if (!accepts(e)) return
    e.preventDefault()  // required to allow drop
    e.stopPropagation()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    const chips = [...containerElement.querySelectorAll('[data-recipient-chip]')].map(chip => chip.getBoundingClientRect())
    const index = insertionIndex(chips, e.clientX, e.clientY)
    if (recipientDrag.over?.field !== field || recipientDrag.over.index !== index) recipientDrag.over = { field, index }
  }

  function handleRowDrop(e: DragEvent) {
    const drag = recipientDrag.current
    if (!drag || !accepts(e)) return
    e.preventDefault()
    e.stopPropagation()
    const index = dropIndex < 0 ? recipients.length : dropIndex
    endRecipientDrag()
    const addressOf = (item: smtp.Address) => (item.address || (item as any).email || '').trim().toLowerCase()
    if (drag.source === field) {
      const from = recipients.indexOf(drag.recipient)
      if (from < 0) return
      const next = recipients.filter((_, i) => i !== from)
      next.splice(from < index ? index - 1 : index, 0, drag.recipient)
      recipients = next
      return
    }
    if (!recipients.some(item => addressOf(item) === addressOf(drag.recipient))) {
      recipients = [...recipients.slice(0, index), drag.recipient, ...recipients.slice(index)]
    }
    drag.take()
  }

  $effect(() => {
    const row = containerElement.closest<HTMLElement>('[data-recipient-row]') || containerElement
    row.addEventListener('dragenter', handleRowDragOver)
    row.addEventListener('dragover', handleRowDragOver)
    row.addEventListener('drop', handleRowDrop)
    return () => {
      row.removeEventListener('dragenter', handleRowDragOver)
      row.removeEventListener('dragover', handleRowDragOver)
      row.removeEventListener('drop', handleRowDrop)
    }
  })
  $effect(() => {
    containerElement.closest<HTMLElement>('[data-recipient-row]')?.toggleAttribute('data-drop-target', dropIndex >= 0)
  })

  function handleBlur() {
    // A pending search must not reopen the list once the user has moved on.
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    // Delay hiding to allow click on suggestion (mousedown-based selection
    // runs before blur and clears inputValue, so the auto-commit below becomes
    // a no-op for that path).
    setTimeout(() => {
      showSuggestions = false
      // Auto-commit typed text on blur so the user doesn't have to press
      // Tab/Enter to turn a typed address into a chip. Invalid input is left
      // in the field for the user to fix (addRecipient is a no-op on regex
      // miss).
      if (inputValue.trim()) {
        addRecipient(inputValue.trim())
      }
    }, 200)
  }

  // Allow parent to focus the input programmatically
  export function focus() {
    inputElement?.focus()
  }

  function handleFocus() {
    if (inputValue.length >= 2 && suggestions.length > 0) {
      showSuggestions = true
    }
  }

  function handlePaste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text')
    if (text) {
      // Handle pasted email addresses (comma or semicolon separated)
      const addresses = text.split(/[,;]/).map(a => a.trim()).filter(Boolean)
      if (addresses.length > 1) {
        e.preventDefault()
        addresses.forEach(addRecipient)
      }
    }
  }
</script>

<div bind:this={containerElement} class="relative">
  <div class="flex flex-wrap items-center gap-1 {compact ? 'min-h-6' : ''}">
    <!-- Recipient chips -->
    {#each recipients as recipient, index (recipient.address + ':' + index)}
      <div
        role="listitem"
        data-recipient-chip
        draggable="true"
        ondragstart={(e) => handleChipDragStart(e, index)}
        ondragend={endRecipientDrag}
        class="flex items-center gap-1 px-2 py-0.5 bg-muted rounded-md text-sm transition-opacity cursor-grab {compact ? 'rounded-lg' : ''} {draggingIndex === index ? 'opacity-50' : ''} {dropIndex === index ? 'border-l-2 border-primary -ml-0.5 pl-[7px]' : ''}"
      >
        <span>
          {#if recipient.name}
            {recipient.name}
          {:else}
            {recipient.address || (recipient as any).email || ''}
          {/if}
        </span>
        <button
          onclick={() => removeRecipient(index)}
          class="text-muted-foreground hover:text-foreground"
          type="button"
        >
          <Icon icon="mdi:close" class="w-3.5 h-3.5" />
        </button>
      </div>
    {/each}

    <input
      bind:this={inputElement}
      bind:value={inputValue}
      oninput={handleInput}
      onkeydown={handleKeyDown}
      onblur={handleBlur}
      onfocus={handleFocus}
      onpaste={handlePaste}
      type="email"
      {placeholder}
      class="flex-1 min-w-[120px] bg-transparent text-sm focus:outline-none {dropIndex === recipients.length ? 'border-l-2 border-primary' : ''}"
    />
  </div>

  <!-- Suggestions dropdown -->
  {#if showSuggestions}
    <div class="absolute left-0 right-0 top-full mt-1 bg-popover border border-border rounded-md shadow-lg z-50 max-h-60 overflow-auto">
      {#each suggestions as suggestion, index (suggestion.email + ':' + index)}
        <button
          onmousedown={() => selectSuggestion(suggestion)}
          class="w-full px-3 py-2 text-left hover:bg-muted transition-colors flex items-center gap-3 {index === selectedIndex ? 'bg-muted' : ''}"
          type="button"
        >
          <!-- Avatar placeholder -->
          <div class="w-8 h-8 rounded-full bg-primary/10 flex items-center justify-center text-xs font-medium text-primary">
            {(suggestion.display_name || suggestion.email)[0].toUpperCase()}
          </div>
          <div class="flex-1 min-w-0">
            <div class="text-sm font-medium truncate">
              {suggestion.display_name || suggestion.email}
            </div>
            {#if suggestion.display_name}
              <div class="text-xs text-muted-foreground truncate">
                {suggestion.email}
              </div>
            {/if}
          </div>
          {#if suggestion.send_count > 0}
            <div class="text-xs text-muted-foreground">
              {suggestion.send_count}x
            </div>
          {/if}
        </button>
      {/each}
    </div>
  {/if}
</div>
