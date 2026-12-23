<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import IdentityEditor from './IdentityEditor.svelte'
  import AccountDialog from '../AccountDialog.svelte'
  import { addToast } from '$lib/stores/toast'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import { _ } from '$lib/i18n'
  // @ts-ignore - wailsjs path
  import { account } from '../../../../../wailsjs/go/models'
  // @ts-ignore - wailsjs path
  import { GetIdentities, CreateIdentity, UpdateIdentity, DeleteIdentity, SetDefaultIdentity, GetGmailAliases, AddMicrosoftSharedMailbox, GetMicrosoftSharedMailboxes, RemoveAccount } from '../../../../../wailsjs/go/app/App'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import * as Dialog from '$lib/components/ui/dialog'
  import { aliasesToImport } from './gmailAliases'
  import { gmailSendAsEnding, serverSummary } from './identityServer'

  interface Props {
    /** The account being edited */
    accountId: string
    /** The full account object (for detecting Microsoft OAuth) */
    editAccount?: account.Account
  }

  let { accountId, editAccount }: Props = $props()

  // State
  let identities = $state<account.Identity[]>([])
  let loading = $state(true)
  let selectedDefaultId = $state('')
  let showEditor = $state(false)
  let editingIdentity = $state<account.Identity | null>(null)
  let deletingId = $state<string | null>(null)

  // Shared mailbox state
  let sharedMailboxes = $state<account.Account[]>([])
  let sharedMailboxLoading = $state(false)
  let showAddSharedMailbox = $state(false)
  let sharedMailboxEmail = $state('')
  let sharedMailboxDisplayName = $state('')
  let addingSharedMailbox = $state(false)
  let showSharedMailboxEditor = $state(false)
  let editingSharedMailbox = $state<account.Account | null>(null)

  const isMicrosoft = $derived(
    editAccount?.authType === 'oauth2' &&
    !editAccount?.sharedMailboxParentId &&
    (editAccount?.imapHost === 'outlook.office365.com' || editAccount?.imapHost === 'imap-mail.outlook.com')
  )

  const isGmail = $derived(editAccount?.authType === 'oauth2' && editAccount?.imapHost === 'imap.gmail.com')
  let importingGmail = $state(false)

  // Adds Gmail's "Send mail as" addresses that are not identities yet. Read
  // only on Gmail's side; each one becomes an ordinary identity here.
  async function importGmailAliases() {
    importingGmail = true
    try {
      const aliases = await GetGmailAliases(accountId)
      const existing = [editAccount?.email || '', ...identities.map(identity => identity.email)]
      const toAdd = aliasesToImport(aliases || [], existing, identities.find(identity => identity.isDefault)?.name || editAccount?.name || '')
      for (const alias of toAdd) {
        await CreateIdentity(accountId, account.IdentityConfig.createFrom({
          email: alias.email, name: alias.name,
          signatureEnabled: true, signatureForNew: true, signatureForReply: true, signatureForForward: true,
          signaturePlacement: 'above', signatureSeparator: false,
        }))
      }
      await loadIdentities()
      addToast({ type: 'success', message: toAdd.length ? $_('identity.gmailImported', { values: { count: toAdd.length } }) : $_('identity.gmailNothingNew') })
    } catch (error) {
      addToast({ type: 'error', message: $_('identity.gmailImportFailed', { values: { error: String(error) } }) })
    } finally {
      importingGmail = false
    }
  }

  onMount(async () => {
    await loadIdentities()
    if (isMicrosoft) {
      await loadSharedMailboxes()
    }
  })

  async function loadSharedMailboxes() {
    sharedMailboxLoading = true
    try {
      sharedMailboxes = (await GetMicrosoftSharedMailboxes(accountId)) || []
    } catch (err) {
      console.error('Failed to load shared mailboxes:', err)
    } finally {
      sharedMailboxLoading = false
    }
  }

  async function handleAddSharedMailbox() {
    if (!sharedMailboxEmail.trim()) return
    addingSharedMailbox = true
    try {
      const newAccount = await AddMicrosoftSharedMailbox(accountId, sharedMailboxEmail.trim(), sharedMailboxDisplayName.trim())
      addToast({ type: 'success', message: $_('identity.sharedMailboxAdded') })
      showAddSharedMailbox = false
      sharedMailboxEmail = ''
      sharedMailboxDisplayName = ''
      await loadSharedMailboxes()
      // Refresh sidebar and trigger initial sync
      await accountStore.load()
      accountStore.syncAccount(newAccount.id)
    } catch (err) {
      console.error('Failed to add shared mailbox:', err)
      addToast({ type: 'error', message: $_('identity.failedToAddSharedMailbox') + ': ' + (err as Error).message })
    } finally {
      addingSharedMailbox = false
    }
  }

  async function handleDeleteSharedMailbox(mailbox: account.Account) {
    try {
      await RemoveAccount(mailbox.id)
      addToast({ type: 'success', message: $_('identity.sharedMailboxRemoved') })
      await loadSharedMailboxes()
    } catch (err) {
      console.error('Failed to delete shared mailbox:', err)
      addToast({ type: 'error', message: $_('identity.failedToDeleteSharedMailbox') })
    }
  }

  async function loadIdentities() {
    loading = true
    try {
      identities = await GetIdentities(accountId)
      selectedDefaultId = identities.find(identity => identity.isDefault)?.id ?? ''
    } catch (err) {
      console.error('Failed to load identities:', err)
      addToast({
        type: 'error',
        message: $_('identity.failedToLoadAddresses'),
      })
    } finally {
      loading = false
    }
  }

  function handleAddIdentity() {
    editingIdentity = null
    showEditor = true
  }

  function handleEditIdentity(identity: account.Identity) {
    editingIdentity = identity
    showEditor = true
  }

  async function handleSaveIdentity(config: account.IdentityConfig) {
    if (editingIdentity) {
      // Update existing
      await UpdateIdentity(editingIdentity.id, config)
      addToast({
        type: 'success',
        message: $_('identity.emailUpdated'),
      })
    } else {
      // Create new
      await CreateIdentity(accountId, config)
      addToast({
        type: 'success',
        message: $_('identity.emailAdded'),
      })
    }
    await loadIdentities()
  }

  async function handleDeleteIdentity(identity: account.Identity) {
    if (identity.isDefault) {
      addToast({
        type: 'error',
        message: $_('identity.cannotDeleteDefault'),
      })
      return
    }

    deletingId = identity.id
    try {
      await DeleteIdentity(identity.id)
      addToast({
        type: 'success',
        message: $_('identity.emailDeleted'),
      })
      await loadIdentities()
    } catch (err) {
      console.error('Failed to delete identity:', err)
      addToast({
        type: 'error',
        message: $_('toast.failedToDeleteIdentity'),
      })
    } finally {
      deletingId = null
    }
  }

  async function handleSetDefault(identity: account.Identity) {
    if (identity.isDefault) return

    try {
      await SetDefaultIdentity(accountId, identity.id)
      // Keep keyed rows mounted: removing them to show a loading spinner loses
      // the radio's focus, breaking the next arrow key in the native group.
      for (const item of identities) item.isDefault = item.id === identity.id
      identities = [...identities]
      addToast({
        type: 'success',
        message: $_('identity.isNowDefault', { values: { email: identity.email } }),
      })
    } catch (err) {
      selectedDefaultId = identities.find(item => item.isDefault)?.id ?? ''
      console.error('Failed to set default identity:', err)
      addToast({
        type: 'error',
        message: $_('identity.failedToSetDefault'),
      })
    }
  }

  // Get a preview of the signature (first line, truncated)
  function getSignaturePreview(identity: account.Identity): string {
    if (!identity.signatureEnabled) return $_('identity.noSignature')
    if (!identity.signatureHtml) return $_('identity.noSignature')

    // Strip HTML and get first line
    const temp = document.createElement('div')
    temp.innerHTML = identity.signatureHtml
    const text = temp.textContent || ''
    const firstLine = text.split('\n')[0].trim()

    if (firstLine.length > 50) {
      return firstLine.substring(0, 50) + '...'
    }
    return firstLine || $_('identity.emptySignature')
  }
</script>

<div class="space-y-4">
  <div class="flex items-center justify-between">
    <div>
      <h3 class="text-sm font-medium flex items-center gap-2">
        <Icon icon="lucide:mails" class="w-4 h-4" />
        {$_('identity.emailAddresses')}
      </h3>
      <p class="text-xs text-muted-foreground mt-1">
        {$_('identity.emailAddressesHelp')}
      </p>
    </div>
    <div class="flex items-center gap-2">
      {#if isGmail}
        <Button size="sm" variant="outline" onclick={importGmailAliases} disabled={importingGmail}>
          <Icon icon={importingGmail ? 'lucide:loader-circle' : 'mdi:google'} class="w-4 h-4 mr-1 {importingGmail ? 'animate-spin' : ''}" />
          {$_('identity.importFromGmail')}
        </Button>
      {/if}
      <Button size="sm" onclick={handleAddIdentity}>
        <Icon icon="lucide:plus" class="w-4 h-4 mr-1" />
        {$_('identity.addEmailAddress')}
      </Button>
    </div>
  </div>

  {#if loading}
    <div class="flex items-center justify-center py-8">
      <Icon icon="lucide:loader-circle" class="w-6 h-6 animate-spin text-muted-foreground" />
    </div>
  {:else if identities.length === 0}
    <div class="text-center py-8 text-muted-foreground">
      <Icon icon="lucide:mail" class="w-12 h-12 mx-auto mb-2 opacity-50" />
      <p>{$_('identity.noEmailAddresses')}</p>
    </div>
  {:else}
    <div class="space-y-2">
      {#each identities as identity (identity.id)}
        <div class="flex items-center gap-3 p-3 rounded-lg border border-border bg-card hover:bg-accent/50 transition-colors group">
          <!-- Native grouping supplies one tab stop and arrow-key selection. -->
          <input
            type="radio"
            name={`default-identity-${accountId}`}
            value={identity.id}
            bind:group={selectedDefaultId}
            aria-label={`${identity.email}: ${identity.isDefault ? $_('identity.defaultAddress') : $_('identity.setAsDefaultAddress')}`}
            onchange={() => handleSetDefault(identity)}
            class="flex-shrink-0 w-4 h-4 accent-primary cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            title={identity.isDefault ? $_('identity.defaultAddress') : $_('identity.setAsDefaultAddress')}
          />

          <!-- Identity info -->
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-2">
              <span class="font-medium text-sm truncate">{identity.email}</span>
              {#if identity.isDefault}
                <span class="text-xs bg-primary/10 text-primary px-1.5 py-0.5 rounded">{$_('identity.default')}</span>
              {/if}
            </div>
            <div class="text-xs text-muted-foreground truncate">
              {identity.name}
            </div>
            <div class="text-xs text-muted-foreground truncate" data-identity-server-line>
              {serverSummary(identity) ?? $_('identity.accountServer')}
              {#if gmailSendAsEnding(isGmail, identity)}
                · <span class="text-amber-700 dark:text-amber-300" data-gmail-ending>{$_('identity.gmailSendAsEndingShort')}</span>
              {/if}
            </div>
            <div class="text-xs text-muted-foreground truncate mt-0.5">
              <Icon icon="lucide:signature" class="w-3 h-3 inline-block mr-1" />
              {getSignaturePreview(identity)}
            </div>
          </div>

          <!-- Actions -->
          <div class="flex items-center gap-1 opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 focus-within:opacity-100 transition-opacity">
            <Button
              variant="ghost"
              size="sm"
              onclick={() => handleEditIdentity(identity)}
              class="h-8 w-8 p-0"
              aria-label={$_('common.edit')}
              title={$_('common.edit')}
            >
              <Icon icon="lucide:pencil" class="w-4 h-4" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onclick={() => handleDeleteIdentity(identity)}
              disabled={identity.isDefault || deletingId === identity.id}
              class="h-8 w-8 p-0 text-destructive hover:text-destructive"
              aria-label={identity.isDefault ? $_('identity.cannotDeleteDefaultTitle') : $_('common.delete')}
              title={identity.isDefault ? $_('identity.cannotDeleteDefaultTitle') : $_('common.delete')}
            >
              {#if deletingId === identity.id}
                <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin" />
              {:else}
                <Icon icon="lucide:trash-2" class="w-4 h-4" />
              {/if}
            </Button>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  <p class="text-xs text-muted-foreground">
    {$_('identity.defaultHelp')}
  </p>
</div>

{#if isMicrosoft}
  <!-- Shared Mailboxes (Microsoft 365 only) -->
  <div class="space-y-4 mt-6 pt-6 border-t border-border">
    <div class="flex items-center justify-between">
      <div>
        <h3 class="text-sm font-medium flex items-center gap-2">
          <Icon icon="lucide:mails" class="w-4 h-4" />
          {$_('identity.sharedMailboxes')}
        </h3>
        <p class="text-xs text-muted-foreground mt-1">
          {$_('identity.sharedMailboxesHelp')}
        </p>
      </div>
      <Button size="sm" onclick={() => showAddSharedMailbox = true}>
        <Icon icon="lucide:plus" class="w-4 h-4 mr-1" />
        {$_('identity.addSharedMailbox')}
      </Button>
    </div>

    {#if sharedMailboxLoading}
      <div class="flex items-center justify-center py-6">
        <Icon icon="lucide:loader-circle" class="w-5 h-5 animate-spin text-muted-foreground" />
      </div>
    {:else if sharedMailboxes.length === 0}
      <div class="text-center py-6 text-muted-foreground">
        <p class="text-sm">{$_('identity.noSharedMailboxes')}</p>
      </div>
    {:else}
      <div class="space-y-2">
        {#each sharedMailboxes as mailbox (mailbox.id)}
          <div class="flex items-center gap-3 p-3 rounded-lg border border-border bg-card hover:bg-accent/50 transition-colors group">
            <Icon icon="lucide:mail" class="w-4 h-4 text-muted-foreground shrink-0" />
            <div class="flex-1 min-w-0">
              <div class="font-medium text-sm truncate">{mailbox.email}</div>
              {#if mailbox.name && mailbox.name !== mailbox.email}
                <div class="text-xs text-muted-foreground truncate">{mailbox.name}</div>
              {/if}
            </div>
            <div class="flex items-center gap-1 opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 focus-within:opacity-100 transition-opacity">
              <Button
                variant="ghost"
                size="sm"
                onclick={() => { editingSharedMailbox = mailbox; showSharedMailboxEditor = true }}
                class="h-8 w-8 p-0"
                aria-label={$_('common.edit')}
                title={$_('common.edit')}
              >
                <Icon icon="lucide:pencil" class="w-4 h-4" />
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onclick={() => handleDeleteSharedMailbox(mailbox)}
                class="h-8 w-8 p-0 text-destructive hover:text-destructive"
                aria-label={$_('common.delete')}
                title={$_('common.delete')}
              >
                <Icon icon="lucide:trash-2" class="w-4 h-4" />
              </Button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
{/if}

<!-- Add Shared Mailbox Dialog -->
<Dialog.Root bind:open={showAddSharedMailbox}>
  <Dialog.Content class="max-w-sm">
    <Dialog.Header>
      <Dialog.Title>{$_('identity.addSharedMailbox')}</Dialog.Title>
    </Dialog.Header>
    <div class="space-y-4">
      <div class="space-y-2">
        <Label>{$_('identity.sharedMailboxEmail')}</Label>
        <Input
          type="email"
          bind:value={sharedMailboxEmail}
          placeholder="shared@company.com"
        />
      </div>
      <div class="space-y-2">
        <Label>{$_('identity.sharedMailboxDisplayName')}</Label>
        <Input
          bind:value={sharedMailboxDisplayName}
          placeholder={$_('common.optional')}
        />
      </div>
    </div>
    <Dialog.Footer>
      <Button variant="outline" onclick={() => showAddSharedMailbox = false}>
        {$_('common.cancel')}
      </Button>
      <Button
        onclick={handleAddSharedMailbox}
        disabled={!sharedMailboxEmail.trim() || addingSharedMailbox}
      >
        {#if addingSharedMailbox}
          <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin mr-1" />
        {/if}
        {$_('common.add')}
      </Button>
    </Dialog.Footer>
  </Dialog.Content>
</Dialog.Root>

<!-- Identity Editor Dialog -->
<IdentityEditor
  bind:open={showEditor}
  {accountId}
  identity={editingIdentity}
  isGmailAccount={isGmail}
  accountServerLabel={editAccount?.smtpHost || ''}
  onSave={handleSaveIdentity}
  onClose={() => { showEditor = false; editingIdentity = null }}
/>

<!-- Shared Mailbox Editor Dialog (reuses AccountDialog) -->
{#if editingSharedMailbox}
  <AccountDialog
    bind:open={showSharedMailboxEditor}
    editAccount={editingSharedMailbox}
    onClose={() => { showSharedMailboxEditor = false; editingSharedMailbox = null; loadSharedMailboxes() }}
  />
{/if}
