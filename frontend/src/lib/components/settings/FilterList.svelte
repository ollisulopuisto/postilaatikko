<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { wholeRows } from '$lib/settings/wholeRows'
  import { Button } from '$lib/components/ui/button'
  import {
    GetFilterRules,
    UpdateFilterRule,
    DeleteFilterRule,
    CreateFilterRule,
    ReorderFilterRules,
  } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - wailsjs path
  import { mailfilter } from '../../../../wailsjs/go/models'
  import { toasts } from '$lib/stores/toast'
  import { _ } from '$lib/i18n'
  import FilterDialog from '../common/FilterDialog.svelte'
  import { filterAccountIDs } from '$lib/filters/scope'
  import NativeGmailFilterDialog from '../common/NativeGmailFilterDialog.svelte'

  let { onCount }: { onCount?: (count: number) => void } = $props()
  $effect(() => onCount?.(rules.length))

  let rules = $state<mailfilter.Rule[]>([])
  let loading = $state(true)
  let busy = $state(false)
  let showEditor = $state(false)
  let editingRule = $state<mailfilter.Rule | null>(null)
  let gmailRuleId = $state('')
  let showGmail = $state(false)
  // The last deleted rule and the order it stood in, for Undo. Shown in the
  // list, not as a toast: Settings keeps the keyboard inside its window.
  let deleted = $state<{ rule: mailfilter.Rule; order: string[] } | null>(null)

  async function load() {
    loading = true
    try {
      rules = (await GetFilterRules()) || []
    } catch (err) {
      console.error('Failed to load filter rules:', err)
      toasts.error(`${$_('filters.loadFailed')}: ${String(err)}`)
      rules = []
    } finally {
      loading = false
    }
  }

  onMount(() => { void load() })

  function criteriaSummary(rule: mailfilter.Rule): string {
    const parts: string[] = []
    if (rule.fromContains?.length) parts.push(`${$_('filters.from')}: ${rule.fromContains.join(', ')}`)
    if (rule.toContains?.length) parts.push(`${$_('filters.to')}: ${rule.toContains.join(', ')}`)
    if (rule.subjectContains?.length) parts.push(`${$_('filters.subject')}: ${rule.subjectContains.join(', ')}`)
    if (rule.listIdContains?.length) parts.push(`${$_('filters.listId')}: ${rule.listIdContains.join(', ')}`)
    return parts.join(' · ')
  }

  function actionSummary(rule: mailfilter.Rule): string {
    const parts: string[] = []
    if (rule.destFolderId) parts.push($_('filters.actionMove'))
    if (rule.actionMarkRead) parts.push($_('filters.actionMarkRead'))
    if (rule.actionArchive) parts.push($_('filters.actionArchive'))
    if (rule.actionTrash) parts.push($_('filters.actionTrash'))
    return parts.join(' · ')
  }

  function summary(rule: mailfilter.Rule): string {
    return [criteriaSummary(rule), actionSummary(rule)].filter(Boolean).join(' → ')
  }

  async function toggle(rule: mailfilter.Rule, box: HTMLInputElement) {
    await toggleEnabled(rule, box.checked)
    // A change that was not saved is not shown as made.
    box.checked = rules.find(item => item.id === rule.id)?.enabled ?? false
  }

  async function toggleEnabled(rule: mailfilter.Rule, enabled: boolean) {
    if (busy) return
    busy = true
    try {
      const updated = mailfilter.Rule.createFrom(rule)
      updated.enabled = enabled
      await UpdateFilterRule(updated)
      rule.enabled = enabled
    } catch (err) {
      toasts.error(`${$_('filters.saveFailed')}: ${String(err)}`)
      await load()
    } finally { busy = false }
  }

  async function move(index: number, direction: -1 | 1) {
    if (busy) return
    const target = index + direction
    if (index < 0 || target < 0 || target >= rules.length) return
    busy = true
    const reordered = [...rules]
    const [item] = reordered.splice(index, 1)
    reordered.splice(target, 0, item)
    try {
      await ReorderFilterRules(reordered.map(rule => rule.id))
      await load()
    } catch (err) {
      toasts.error(`${$_('filters.saveFailed')}: ${String(err)}`)
      await load()
    } finally { busy = false }
  }

  async function deleteRule(rule: mailfilter.Rule) {
    if (busy) return
    busy = true
    const order = rules.map(item => item.id)
    try {
      await DeleteFilterRule(rule.id)
      rules = rules.filter(item => item.id !== rule.id)
      deleted = { rule: mailfilter.Rule.createFrom($state.snapshot(rule)), order }
    } catch (err) {
      toasts.error(`${$_('filters.deleteFailed')}: ${String(err)}`)
    } finally { busy = false }
  }

  async function undoDelete() {
    if (!deleted || busy) return
    busy = true
    const { rule, order } = deleted
    try {
      if (!rules.some(item => item.id === rule.id)) await CreateFilterRule(rule)
      deleted = null
      // Order decides which rule runs, so put it back exactly; rules made
      // since then stay after the old ones.
      const now = [...rules.map(item => item.id).filter(id => id !== rule.id), rule.id]
      const place = (id: string) => { const at = order.indexOf(id); return at < 0 ? order.length : at }
      await ReorderFilterRules(now.sort((a, b) => place(a) - place(b)))
      await load()
    } catch (err) {
      toasts.error(`${$_('filters.restoreFailed')}: ${String(err)}`)
      await load()
    } finally { busy = false }
  }

  function openCreate() {
    editingRule = null
    showEditor = true
  }

  function openEdit(rule: mailfilter.Rule) {
    editingRule = mailfilter.Rule.createFrom(rule)
    showEditor = true
  }
</script>

<div class="flex flex-col gap-2">
  <p class="settings-help">{$_('filters.listDescription')}</p>

  <div role="status" class={deleted ? 'flex items-center gap-2 text-sm text-foreground' : 'hidden'}>
    {#if deleted}
      <span class="min-w-0 truncate">{$_('filters.deletedName', { values: { name: deleted.rule.name } })}</span>
      <Button variant="outline" size="sm" disabled={busy} onclick={() => void undoDelete()}>{$_('common.undo')}</Button>
    {/if}
  </div>

  {#if loading}
    <div class="flex items-center justify-center py-6">
      <Icon icon="lucide:loader-circle" class="h-5 w-5 animate-spin text-muted-foreground" />
    </div>
  {:else if rules.length === 0}
    <p class="settings-help">{$_('filters.empty')}</p>
  {:else}
    <div class="settings-table" use:wholeRows>
      {#each rules as rule, index (rule.id)}
        <div class="flex items-center gap-2 {!rule.enabled ? 'opacity-60' : ''}">
          <input type="checkbox" class="h-4 w-4 shrink-0 accent-primary" checked={rule.enabled} disabled={busy} aria-label={rule.name} onchange={event => void toggle(rule, event.currentTarget)} />
          <div class="flex min-w-0 flex-1 flex-col">
            <span class="truncate text-sm font-medium">{rule.name}</span>
            <span class="truncate text-xs text-muted-foreground" title={summary(rule)}>{summary(rule)}</span>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            {#if !rule.enabled && !rule.destFolderId && !rule.folderIds?.length && filterAccountIDs(rule).length === 1}
              <Button variant="ghost" size="icon" class="h-7 w-7" disabled={busy} title={$_('gmailFilters.open')} onclick={() => { gmailRuleId = rule.id; showGmail = true }}>
                <Icon icon="mdi:google" class="h-4 w-4" />
              </Button>
            {/if}
            <Button variant="ghost" size="icon" class="h-7 w-7" disabled={busy || index === 0} title={$_('filters.moveUp')} onclick={() => void move(index, -1)}>
              <Icon icon="lucide:arrow-up" class="h-4 w-4" />
            </Button>
            <Button variant="ghost" size="icon" class="h-7 w-7" disabled={busy || index === rules.length - 1} title={$_('filters.moveDown')} onclick={() => void move(index, 1)}>
              <Icon icon="lucide:arrow-down" class="h-4 w-4" />
            </Button>
            <Button variant="ghost" size="icon" class="h-7 w-7" disabled={busy} title={$_('filters.edit')} onclick={() => openEdit(rule)}>
              <Icon icon="lucide:pencil" class="h-4 w-4" />
            </Button>
            <Button variant="ghost" size="icon" class="h-7 w-7 text-destructive" disabled={busy} title={$_('filters.delete')} onclick={() => void deleteRule(rule)}>
              <Icon icon="lucide:trash-2" class="h-4 w-4" />
            </Button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
  <div class="flex items-center gap-3">
    <Button size="sm" variant="outline" class="h-7 px-2.5 text-[13px]" onclick={openCreate}>{$_('filters.newFilter')}</Button>
    {#if rules.length > 0}<p class="settings-help min-w-0 flex-1">{$_('gmailFilters.eligibility')}</p>{/if}
  </div>
</div>

{#if showEditor}
  <FilterDialog bind:open={showEditor} rule={editingRule} onSaved={() => void load()} />
{/if}

{#if showGmail}
  <NativeGmailFilterDialog bind:open={showGmail} ruleId={gmailRuleId} onChanged={() => void load()} />
{/if}
