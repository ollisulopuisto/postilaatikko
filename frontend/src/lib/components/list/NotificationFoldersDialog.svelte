<script lang="ts">
  // The user's own choice of notification folders (#448): All folders "without
  // notifications" leaves these out (and their subfolders).
  import { untrack } from 'svelte'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  import { GetNotificationFolders, SetNotificationFolders } from '../../../../wailsjs/go/app/App'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import { _ } from '$lib/i18n'

  let { open = $bindable(false), onSaved }: { open: boolean; onSaved?: () => void } = $props()
  const SKIP = new Set(['trash', 'spam', 'junk', 'drafts', 'sent', 'all', 'archive'])
  let initial = $state(new Set<string>())
  let chosen = $state(new Set<string>())
  let loading = $state(false)
  let saving = $state(false)
  let error = $state('')
  let generation = 0

  const groups = $derived(
    accountStore.accounts
      .filter(item => item.account.enabled !== false)
      .map(item => ({
        id: item.account.id,
        name: item.account.name || item.account.email,
        folders: flatten(item.folders || []).filter(folder => !folder.hidden && !SKIP.has(folder.type)),
      }))
      .filter(group => group.folders.length > 0),
  )
  type Node = { folder?: { id: string; name: string; path: string; type: string; hidden: boolean }; children?: Node[] }
  function flatten(nodes: Node[]): NonNullable<Node['folder']>[] {
    return nodes.flatMap(node => [...(node.folder ? [node.folder] : []), ...flatten(node.children || [])])
  }
  const key = (accountId: string, folderId: string) => `${accountId}\u0000${folderId}`

  $effect(() => {
    if (!open) return
    dialogGuardOpen()
    return () => dialogGuardClose()
  })
  $effect(() => {
    if (!open) { generation++; return }
    const token = ++generation
    untrack(() => { error = ''; loading = true })
    GetNotificationFolders().then(list => {
      if (generation !== token) return
      const marked = new Set((list || []).map(item => key(item.accountId, item.folderId)))
      initial = marked
      chosen = new Set(marked)
    }).catch(err => { if (generation === token) error = String(err) }).finally(() => { if (generation === token) loading = false })
  })

  function toggle(accountId: string, folderId: string, checked: boolean) {
    const next = new Set(chosen)
    if (checked) next.add(key(accountId, folderId)); else next.delete(key(accountId, folderId))
    chosen = next
  }

  async function save() {
    if (saving || loading) return
    saving = true
    error = ''
    try {
      for (const group of groups) {
        const ids = group.folders.map(folder => folder.id)
        const add = ids.filter(id => chosen.has(key(group.id, id)) && !initial.has(key(group.id, id)))
        const remove = ids.filter(id => !chosen.has(key(group.id, id)) && initial.has(key(group.id, id)))
        if (add.length) await SetNotificationFolders(group.id, add, true)
        if (remove.length) await SetNotificationFolders(group.id, remove, false)
      }
      onSaved?.()
      open = false
    } catch (err) { error = String(err) } finally { saving = false }
  }
</script>

<Dialog.Root bind:open>
  <Dialog.Content class="max-h-[80vh] overflow-y-auto">
    <Dialog.Header>
      <Dialog.Title>{$_('triageScope.foldersTitle')}</Dialog.Title>
      <Dialog.Description>{$_('triageScope.foldersExplanation')}</Dialog.Description>
    </Dialog.Header>
    {#if loading}<p>{$_('common.loading')}</p>{/if}
    {#each groups as group (group.id)}
      <fieldset class="space-y-1">
        <legend class="text-xs font-semibold text-muted-foreground">{group.name}</legend>
        {#each group.folders as folder (folder.id)}
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={chosen.has(key(group.id, folder.id))} disabled={saving || loading} onchange={(e) => toggle(group.id, folder.id, e.currentTarget.checked)} />
            <span class="truncate" title={folder.path}>{folder.path || folder.name}</span>
          </label>
        {/each}
      </fieldset>
    {/each}
    {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
    <Dialog.Footer>
      <Button variant="outline" disabled={saving} onclick={() => (open = false)}>{$_('common.cancel')}</Button>
      <Button disabled={saving || loading || !!error} onclick={save}>{$_('common.save')}</Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>
