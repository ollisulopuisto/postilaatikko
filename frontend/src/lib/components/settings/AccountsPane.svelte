<script lang="ts">
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import AccountDialog from './AccountDialog.svelte'
  import DeleteAccountDialog from './DeleteAccountDialog.svelte'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import OAuthCredentials from './OAuthCredentials.svelte'
  import MacOSContacts from './MacOSContacts.svelte'
  import ContactSources from './ContactSources.svelte'
  import MailboxServiceSummary from './MailboxServiceSummary.svelte'
  import MailboxServiceAccess from './MailboxServiceAccess.svelte'
  // @ts-ignore - wailsjs path
  import type { account } from '../../../../wailsjs/go/models'
  import { _ } from '$lib/i18n'

  // Filter out shared mailboxes — they're managed from the parent account's Identity tab
  const regularAccounts = $derived(accountStore.accounts.filter(acc => !acc.account.sharedMailboxParentId))

  let credentialsOpen = $state(false)
  let contactsOpen = $state(false)
  let serviceOpen = $state(false)

  // Dialog state
  let showAccountDialog = $state(false)
  let editingAccount = $state<account.Account | null>(null)

  // Delete confirmation state. Reuses the same DeleteAccountDialog that
  // the sidebar's 3-dot menu uses, so both entry points share the warning
  // copy, destructive styling, and accountStore.removeAccount cleanup.
  let showDeleteDialog = $state(false)
  let deletingAccount = $state<account.Account | null>(null)

  function openEdit(acc: account.Account) {
    editingAccount = acc
    showAccountDialog = true
  }

  function openAdd() {
    editingAccount = null
    showAccountDialog = true
  }

  function openDelete(acc: account.Account) {
    deletingAccount = acc
    showDeleteDialog = true
  }

  function handleDialogClose() {
    showAccountDialog = false
    editingAccount = null
  }

  function handleDeleteDialogClose() {
    showDeleteDialog = false
    deletingAccount = null
  }

  async function moveUp(index: number) {
    if (index <= 0) return
    const ids = accountStore.accounts.map(a => a.account.id)
    // Swap with previous
    ;[ids[index - 1], ids[index]] = [ids[index], ids[index - 1]]
    await accountStore.reorderAccounts(ids)
  }

  async function moveDown(index: number) {
    if (index >= accountStore.accounts.length - 1) return
    const ids = accountStore.accounts.map(a => a.account.id)
    // Swap with next
    ;[ids[index], ids[index + 1]] = [ids[index + 1], ids[index]]
    await accountStore.reorderAccounts(ids)
  }
</script>

<SettingsRow id="accounts" label={$_('settingsPanes.email')} wide>
  {#if accountStore.loading}
    <Icon icon="lucide:loader-circle" class="w-5 h-5 animate-spin text-muted-foreground" />
  {:else if regularAccounts.length === 0}
    <p class="settings-help">{$_('settingsAccounts.noAccountsConfigured')}</p>
  {:else}
    <div class="settings-table">
      {#each regularAccounts as accWithFolders, index (accWithFolders.account.id)}
        {@const acc = accWithFolders.account}
        <div class="flex items-center gap-3">
          <!-- Account color dot -->
          <div
            class="w-3 h-3 rounded-full shrink-0"
            style:background-color={acc.color || '#6b7280'}
          ></div>

          <!-- Account info -->
          <div class="flex-1 min-w-0">
            <div class="font-medium text-sm truncate">{acc.name}</div>
            <div class="text-xs text-muted-foreground truncate">{acc.email}</div>
          </div>

          <!-- Up/Down buttons -->
          <div class="flex items-center gap-1">
            <Button
              size="icon"
              variant="ghost"
              class="h-7 w-7"
              onclick={() => moveUp(index)}
              disabled={index === 0}
              title={$_('settingsAccounts.moveUp')}
            >
              <Icon icon="lucide:chevron-up" class="w-4 h-4" />
            </Button>
            <Button
              size="icon"
              variant="ghost"
              class="h-7 w-7"
              onclick={() => moveDown(index)}
              disabled={index === accountStore.accounts.length - 1}
              title={$_('settingsAccounts.moveDown')}
            >
              <Icon icon="lucide:chevron-down" class="w-4 h-4" />
            </Button>
          </div>

          <!-- Edit button -->
          <Button
            size="icon"
            variant="ghost"
            class="h-7 w-7"
            onclick={() => openEdit(acc)}
            title={$_('settingsAccounts.editAccount')}
          >
            <Icon icon="lucide:pencil" class="w-4 h-4" />
          </Button>

          <!-- Delete button -->
          <Button
            size="icon"
            variant="ghost"
            class="h-7 w-7 text-destructive hover:text-destructive hover:bg-destructive/10"
            onclick={() => openDelete(acc)}
            title={$_('settingsAccounts.deleteAccount')}
          >
            <Icon icon="lucide:trash-2" class="w-4 h-4" />
          </Button>
        </div>
      {/each}
    </div>
  {/if}
  <Button size="sm" variant="outline" class="mt-2" onclick={openAdd}>{$_('settingsPanes.addAccount')}</Button>
</SettingsRow>
<hr />
<SettingsRow id="signIn" label={$_('settingsPanes.signIn')}>
  <Button variant="outline" size="sm" onclick={() => { credentialsOpen = true }}>{$_('settingsPanes.signInButton')}</Button>
</SettingsRow>
<SettingsRow id="contacts" label={$_('settings.contacts')}>
  <Button variant="outline" size="sm" onclick={() => { contactsOpen = true }}>{$_('settingsPanes.contactsButton')}</Button>
</SettingsRow>
<hr />
<SettingsRow id="mailService" label={$_('settingsPanes.mailFrom')}>
  <!-- Asked anew after the sheet closes: the answer may have changed there. -->
  {#key serviceOpen}<MailboxServiceSummary />{/key}
  <Button variant="outline" size="sm" onclick={() => { serviceOpen = true }}>{$_('settingsPanes.changeService')}</Button>
</SettingsRow>

<SettingsSheet bind:open={credentialsOpen} title={$_('oauthCreds.title')}>
  <OAuthCredentials />
</SettingsSheet>
<SettingsSheet bind:open={contactsOpen} title={$_('settingsPanes.contactsTitle')}>
  <MacOSContacts />
  <ContactSources />
</SettingsSheet>
<SettingsSheet bind:open={serviceOpen} title={$_('settingsGeneral.mailboxService')}>
  <MailboxServiceAccess />
</SettingsSheet>

<!-- Account Dialog -->
<AccountDialog
  bind:open={showAccountDialog}
  editAccount={editingAccount}
  onClose={handleDialogClose}
/>

<!-- Delete confirmation (same dialog used by the sidebar 3-dot menu) -->
<DeleteAccountDialog
  bind:open={showDeleteDialog}
  account={deletingAccount}
  onClose={handleDeleteDialogClose}
/>
