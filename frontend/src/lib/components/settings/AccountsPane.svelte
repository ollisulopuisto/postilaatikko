<script lang="ts">
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import AccountDialog from './AccountDialog.svelte'
  import DeleteAccountDialog from './DeleteAccountDialog.svelte'
  import { wholeRows } from '$lib/settings/wholeRows'
  import SettingsRow from './SettingsRow.svelte'
  import SettingsSheet from './SettingsSheet.svelte'
  import OAuthCredentials from './OAuthCredentials.svelte'
  import MacOSContacts from './MacOSContacts.svelte'
  import ContactSources from './ContactSources.svelte'
  import MailboxServiceSummary from './MailboxServiceSummary.svelte'
  import MailboxServiceAccess from './MailboxServiceAccess.svelte'
  import Phones from './Phones.svelte'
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

  // Swaps two rows. Shared mailboxes have no row, so a row's number is not its
  // place among all the accounts.
  async function move(index: number, step: 1 | -1) {
    const [one, other] = [regularAccounts[index], regularAccounts[index + step]].map(item => item?.account.id)
    if (!one || !other) return
    await accountStore.reorderAccounts(accountStore.accounts.map(({ account: { id } }) => id === one ? other : id === other ? one : id))
  }
</script>

<SettingsRow id="accounts" label={$_('settingsPanes.email')} count={regularAccounts.length} wide>
  {#if accountStore.loading}
    <Icon icon="lucide:loader-circle" class="w-5 h-5 animate-spin text-muted-foreground" />
  {:else if regularAccounts.length === 0}
    <p class="settings-help">{$_('settingsAccounts.noAccountsConfigured')}</p>
  {:else}
    <div class="settings-table" use:wholeRows>
      {#each regularAccounts as accWithFolders, index (accWithFolders.account.id)}
        {@const acc = accWithFolders.account}
        <div class="flex items-center gap-3">
          <!-- Account color dot -->
          <div
            class="w-3 h-3 rounded-full shrink-0"
            style:background-color={acc.color || '#6b7280'}
          ></div>

          <!-- Account info -->
          <div class="flex min-w-0 flex-1 items-baseline gap-2">
            <span class="max-w-[60%] shrink-0 truncate text-sm font-medium">{acc.name}</span>
            <span class="truncate text-xs text-muted-foreground">{acc.email}</span>
          </div>

          <!-- Up/Down buttons -->
          <div class="flex items-center gap-1">
            <Button
              size="icon"
              variant="ghost"
              class="h-7 w-7"
              onclick={() => move(index, -1)}
              disabled={index === 0}
              title={$_('settingsAccounts.moveUp')}
            >
              <Icon icon="lucide:chevron-up" class="w-4 h-4" />
            </Button>
            <Button
              size="icon"
              variant="ghost"
              class="h-7 w-7"
              onclick={() => move(index, 1)}
              disabled={index === regularAccounts.length - 1}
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
  <div class="settings-line">
    <!-- Asked anew after the sheet closes: the answer may have changed there. -->
    {#key serviceOpen}<MailboxServiceSummary short />{/key}
    <Button variant="outline" size="sm" onclick={() => { serviceOpen = true }}>{$_('settingsPanes.changeService')}</Button>
  </div>
</SettingsRow>
<SettingsRow id="phones" label={$_('phones.label')}>
  {#key serviceOpen}<Phones />{/key}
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
