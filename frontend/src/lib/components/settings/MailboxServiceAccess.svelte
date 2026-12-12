<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import { _ } from '$lib/i18n'
  import MailboxServiceSummary from './MailboxServiceSummary.svelte'
  // @ts-ignore - Wails binding path
  import {
    EnableMailboxServiceAccountManagement,
    EnableMailboxServiceDraftAccess,
    EnableMailboxServiceSending,
    EnableMailboxServiceWrites,
    ConfigureRemoteMailboxService,
    DisconnectRemoteMailboxService,
    GetMailboxServiceEndpoint,
    GetMailboxServiceLifecycleStatus,
    GetMailboxServiceStatus,
    InstallMailboxService,
    PairRemoteMailboxService,
    PreviewMailboxPairingCode,
    StartMailboxService,
    StopMailboxService,
  } from '../../../../wailsjs/go/app/App.js'

  interface ServiceStatus {
    connected: boolean
    writeAuthorized: boolean
    accountManagementAuthorized: boolean
    draftAccessAuthorized: boolean
    sendAuthorized: boolean
    errorCode?: string
  }

  interface LifecycleStatus {
    supported: boolean
    helperAvailable: boolean
    installed: boolean
    running: boolean
  }

  type LifecycleAction = 'install' | 'start' | 'stop'

  let status = $state<ServiceStatus | null>(null)
  let lifecycle = $state<LifecycleStatus | null>(null)
  let saving = $state<'mail.write' | 'account.manage' | 'draft.access' | 'mail.send' | null>(null)
  let writeError = $state(false)
  let accountManagementError = $state(false)
  let draftAccessError = $state(false)
  let sendError = $state(false)
  let lifecycleAction = $state<LifecycleAction | null>(null)
  let lifecycleError = $state(false)
  let endpoint = $state('http://127.0.0.1:8029')
  let configuredEndpoint = $state('http://127.0.0.1:8029')
  let deviceToken = $state('')
  let remoteSaving = $state(false)
  let remoteError = $state(false)
  let pairingCode = $state('')
  let pairingDeviceName = $state('')
  let pairingPreview = $state<{ address: string; fingerprint: string } | null>(null)
  let pairing = $state(false)
  let pairingError = $state('')
  let paired = $state(false)

  function errorText(err: unknown): string {
    return String(err instanceof Error ? err.message : err).replace(/^Error:\s*/, '').trim()
  }

  async function previewPairingCode() {
    pairingError = ''
    paired = false
    pairingPreview = null
    if (!pairingCode.trim()) return
    try {
      pairingPreview = await PreviewMailboxPairingCode(pairingCode)
    } catch (err) {
      pairingError = errorText(err)
    }
  }

  async function pairWithHelper() {
    if (pairing || !pairingCode.trim()) return
    pairing = true
    pairingError = ''
    paired = false
    try {
      status = await PairRemoteMailboxService(pairingCode, pairingDeviceName)
      pairingCode = ''
      pairingPreview = null
      paired = true
      await refreshStatus()
    } catch (err) {
      pairingError = errorText(err)
    } finally {
      pairing = false
    }
  }

  let isRemote = $derived((endpoint !== '' && endpoint !== 'http://127.0.0.1:8029') || configuredEndpoint !== 'http://127.0.0.1:8029')
  let endpointPending = $derived(endpoint.trim() !== configuredEndpoint)

  async function refreshStatus() {
    try {
      endpoint = await GetMailboxServiceEndpoint()
      configuredEndpoint = endpoint
    } catch {
      endpoint = 'http://127.0.0.1:8029'
      configuredEndpoint = endpoint
    }
    try {
      status = await GetMailboxServiceStatus()
    } catch {
      status = { connected: false, writeAuthorized: false, accountManagementAuthorized: false, draftAccessAuthorized: false, sendAuthorized: false, errorCode: 'status_failed' }
    }
    try {
      lifecycle = await GetMailboxServiceLifecycleStatus()
    } catch {
      lifecycle = { supported: true, helperAvailable: false, installed: false, running: false }
      lifecycleError = true
    }
  }

  async function connectRemote() {
    if (remoteSaving) return
    remoteSaving = true
    remoteError = false
    try {
      status = await ConfigureRemoteMailboxService(endpoint, deviceToken)
      deviceToken = ''
      await refreshStatus()
    } catch {
      remoteError = true
    } finally {
      remoteSaving = false
    }
  }

  async function disconnectRemote() {
    if (remoteSaving) return
    remoteSaving = true
    remoteError = false
    try {
      status = await DisconnectRemoteMailboxService()
      endpoint = await GetMailboxServiceEndpoint()
      deviceToken = ''
      await refreshStatus()
    } catch {
      remoteError = true
    } finally {
      remoteSaving = false
    }
  }

  async function enableAccess(capability: 'mail.write' | 'account.manage' | 'draft.access' | 'mail.send') {
    if (saving !== null) return
    saving = capability
    writeError = false
    accountManagementError = false
    draftAccessError = false
    sendError = false
    try {
      if (capability === 'mail.write') status = await EnableMailboxServiceWrites()
      else if (capability === 'account.manage') status = await EnableMailboxServiceAccountManagement()
      else if (capability === 'draft.access') status = await EnableMailboxServiceDraftAccess()
      else status = await EnableMailboxServiceSending()
    } catch {
      if (capability === 'mail.write') writeError = true
      else if (capability === 'account.manage') accountManagementError = true
      else if (capability === 'draft.access') draftAccessError = true
      else sendError = true
      await refreshStatus()
    } finally {
      saving = null
    }
  }

  async function manageService(action: LifecycleAction) {
    if (lifecycleAction) return
    lifecycleAction = action
    lifecycleError = false
    try {
      switch (action) {
        case 'install':
          lifecycle = await InstallMailboxService()
          break
        case 'start':
          lifecycle = await StartMailboxService()
          break
        case 'stop':
          lifecycle = await StopMailboxService()
          break
      }
      await refreshStatus()
    } catch {
      lifecycleError = true
      await refreshStatus()
    } finally {
      lifecycleAction = null
    }
  }

  onMount(() => {
    void refreshStatus()
  })
</script>

<section class="space-y-3 rounded-lg border border-border p-4">
  <div class="space-y-1">
    <h3 class="text-sm font-medium">{$_('settingsGeneral.mailboxService')}</h3>
    <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceHelp')}</p>
  </div>

  <MailboxServiceSummary />

  <div class="space-y-2 border-t border-border pt-3">
    <h4 class="text-sm font-medium">{$_('settingsGeneral.mailboxServicePairTitle')}</h4>
    <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServicePairHelp')}</p>
    <label class="block space-y-1 text-xs" for="mailbox-service-pairing-code">
      <span>{$_('settingsGeneral.mailboxServicePairCode')}</span>
      <textarea id="mailbox-service-pairing-code" bind:value={pairingCode} oninput={previewPairingCode} rows="3" autocomplete="off" spellcheck="false" class="w-full rounded border border-border bg-background px-2 py-1.5 font-mono text-xs break-all"></textarea>
    </label>
    <label class="block space-y-1 text-xs" for="mailbox-service-pairing-name">
      <span>{$_('settingsGeneral.mailboxServicePairDeviceName')}</span>
      <input id="mailbox-service-pairing-name" bind:value={pairingDeviceName} maxlength="64" autocomplete="off" class="w-full rounded border border-border bg-background px-2 py-1.5 text-sm" />
    </label>
    {#if pairingPreview}
      <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServicePairPreview', { values: { address: pairingPreview.address, fingerprint: pairingPreview.fingerprint } })}</p>
    {/if}
    <Button onclick={pairWithHelper} disabled={pairing || !pairingCode.trim()}>
      {pairing ? $_('settingsGeneral.mailboxServicePairing') : $_('settingsGeneral.mailboxServicePair')}
    </Button>
    {#if pairingError}
      <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServicePairFailed', { values: { error: pairingError } })}</p>
    {/if}
    {#if paired}
      <p class="text-sm text-muted-foreground" role="status">{$_('settingsGeneral.mailboxServicePaired')}</p>
    {/if}
  </div>

  <div class="space-y-2 border-t border-border pt-3">
    <label class="block space-y-1 text-xs" for="mailbox-service-endpoint">
      <span>{$_('settingsGeneral.mailboxServiceEndpoint')}</span>
      <input id="mailbox-service-endpoint" bind:value={endpoint} autocomplete="url" spellcheck="false" class="w-full rounded border border-border bg-background px-2 py-1.5 text-sm" />
    </label>
    {#if isRemote}
      <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceRemoteHelp')}</p>
      <label class="block space-y-1 text-xs" for="mailbox-service-token">
        <span>{$_('settingsGeneral.mailboxServiceDeviceToken')}</span>
        <input id="mailbox-service-token" bind:value={deviceToken} type="password" autocomplete="off" spellcheck="false" class="w-full rounded border border-border bg-background px-2 py-1.5 text-sm" />
      </label>
      <div class="flex gap-2">
        <Button onclick={connectRemote} disabled={remoteSaving || !deviceToken.trim()}>
          {remoteSaving ? $_('settingsGeneral.mailboxServiceConnecting') : $_('settingsGeneral.mailboxServiceConnectRemote')}
        </Button>
        <Button variant="outline" onclick={disconnectRemote} disabled={remoteSaving}>
          {$_('settingsGeneral.mailboxServiceDisconnectRemote')}
        </Button>
      </div>
      {#if remoteError}
        <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceRemoteFailed')}</p>
      {/if}
    {/if}
  </div>

  {#if lifecycle?.supported && !isRemote}
    <div class="space-y-2 border-t border-border pt-3">
      {#if !lifecycle.helperAvailable}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceHelperMissing')}</p>
      {:else if lifecycle.running}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceAgentRunning')}</p>
        <Button onclick={() => manageService('stop')} disabled={lifecycleAction !== null}>
          {lifecycleAction === 'stop' ? $_('settingsGeneral.mailboxServiceManaging') : $_('settingsGeneral.mailboxServiceAgentStop')}
        </Button>
      {:else if lifecycle.installed}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceAgentStopped')}</p>
        <Button onclick={() => manageService('start')} disabled={lifecycleAction !== null}>
          {lifecycleAction === 'start' ? $_('settingsGeneral.mailboxServiceManaging') : $_('settingsGeneral.mailboxServiceAgentStart')}
        </Button>
      {:else}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceAgentNotInstalled')}</p>
        <Button onclick={() => manageService('install')} disabled={lifecycleAction !== null}>
          {lifecycleAction === 'install' ? $_('settingsGeneral.mailboxServiceManaging') : $_('settingsGeneral.mailboxServiceAgentInstall')}
        </Button>
      {/if}
    </div>
  {/if}
  {#if lifecycleError && lifecycle?.supported}
    <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceLifecycleFailed')}</p>
  {/if}

  {#if endpointPending}
    <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceEndpointPending')}</p>
  {:else if !status?.connected}
    <p class="text-sm text-muted-foreground">{isRemote ? $_('settingsGeneral.mailboxServiceRemoteUnavailable') : $_('settingsGeneral.mailboxServiceUnavailable')}</p>
  {:else}
    <div class="space-y-2 border-t border-border pt-3">
      <div class="space-y-1">
        <h4 class="text-sm font-medium">{$_('settingsGeneral.mailboxServiceWriteAccess')}</h4>
        <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceWriteAccessHelp')}</p>
      </div>
      {#if status.writeAuthorized}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceWritesEnabled')}</p>
      {:else if isRemote}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceRemoteGrantRequired')}</p>
      {:else}
        <Button onclick={() => enableAccess('mail.write')} disabled={saving !== null}>
          {saving === 'mail.write' ? $_('settingsGeneral.mailboxServiceEnabling') : $_('settingsGeneral.mailboxServiceEnableWrites')}
        </Button>
      {/if}
      {#if writeError}
        <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceEnableFailed')}</p>
      {/if}
    </div>

    <div class="space-y-2 border-t border-border pt-3">
      <div class="space-y-1">
        <h4 class="text-sm font-medium">{$_('settingsGeneral.mailboxServiceSendAccess')}</h4>
        <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceSendAccessHelp')}</p>
      </div>
      {#if status.sendAuthorized}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceSendAccessEnabled')}</p>
      {:else if isRemote}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceRemoteGrantRequired')}</p>
      {:else}
        <Button onclick={() => enableAccess('mail.send')} disabled={saving !== null}>
          {saving === 'mail.send' ? $_('settingsGeneral.mailboxServiceEnabling') : $_('settingsGeneral.mailboxServiceEnableSendAccess')}
        </Button>
      {/if}
      {#if sendError}
        <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceSendAccessFailed')}</p>
      {/if}
    </div>

    <div class="space-y-2 border-t border-border pt-3">
      <div class="space-y-1">
        <h4 class="text-sm font-medium">{$_('settingsGeneral.mailboxServiceDraftAccess')}</h4>
        <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceDraftReplyAccessHelp')}</p>
      </div>
      {#if status.draftAccessAuthorized}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceDraftReplyAccessEnabled')}</p>
      {:else if isRemote}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceRemoteGrantRequired')}</p>
      {:else}
        <Button onclick={() => enableAccess('draft.access')} disabled={saving !== null}>
          {saving === 'draft.access' ? $_('settingsGeneral.mailboxServiceEnabling') : $_('settingsGeneral.mailboxServiceEnableDraftReplyAccess')}
        </Button>
      {/if}
      {#if draftAccessError}
        <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceDraftAccessFailed')}</p>
      {/if}
    </div>

    <div class="space-y-2 border-t border-border pt-3">
      <div class="space-y-1">
        <h4 class="text-sm font-medium">{$_('settingsGeneral.mailboxServiceAccountManagement')}</h4>
        <p class="text-xs text-muted-foreground">{$_('settingsGeneral.mailboxServiceAccountManagementHelp')}</p>
      </div>
      {#if status.accountManagementAuthorized}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceAccountManagementEnabled')}</p>
      {:else if isRemote}
        <p class="text-sm text-muted-foreground">{$_('settingsGeneral.mailboxServiceRemoteGrantRequired')}</p>
      {:else}
        <Button onclick={() => enableAccess('account.manage')} disabled={saving !== null}>
          {saving === 'account.manage' ? $_('settingsGeneral.mailboxServiceEnabling') : $_('settingsGeneral.mailboxServiceEnableAccountManagement')}
        </Button>
      {/if}
      {#if accountManagementError}
        <p class="text-sm text-destructive" role="alert">{$_('settingsGeneral.mailboxServiceAccountManagementFailed')}</p>
      {/if}
    </div>
  {/if}
</section>
