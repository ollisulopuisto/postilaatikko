<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import { ConfirmDialog } from '$lib/components/ui/confirm-dialog'
  import { _, locale } from '$lib/i18n'
  import SettingsSheet from './SettingsSheet.svelte'
  // @ts-ignore - Wails binding path
  import { GetPhones, NewPhoneLink, RemovePhone } from '../../../../wailsjs/go/app/App.js'

  interface Phone { id: string; name: string; createdAt: string }
  interface PhoneLink { link: string; qr: string[]; host: string; expiresAt: string }

  const POLL_MS = 2000

  let problem = $state('')
  let phones = $state<Phone[] | null>(null)
  let open = $state(false)
  let link = $state<PhoneLink | null>(null)
  let expired = $state(false)
  let connected = $state('')
  let copied = $state(false)
  let failed = $state(false)
  let removing = $state<Phone | null>(null)
  let confirming = $state(false)
  let before = new Set<string>()

  async function read() {
    const access: { problem: string; phones: Phone[] } = await GetPhones()
    problem = access.problem
    if (!access.problem) phones = access.phones
    return access
  }

  onMount(() => { void read().catch(() => { problem = 'unreachable' }) })

  // Every link ends the one before it, so an old answer must not come back.
  let asked = 0
  async function newLink() {
    const mine = ++asked
    link = null
    connected = ''
    expired = copied = failed = false
    try {
      const access = await read()
      if (access.problem) throw new Error(access.problem)
      before = new Set(access.phones.map(phone => phone.id))
      const made: PhoneLink = await NewPhoneLink()
      if (mine === asked && open) link = made
    } catch {
      if (mine === asked) failed = true
    }
  }

  function show() {
    link = null
    connected = ''
    failed = false
    open = true
    if (!phones?.length) void newLink()
  }

  // While a code is shown, look for the phone that used it.
  $effect(() => {
    const shown = link
    if (!open || !shown) return
    const timer = setInterval(async () => {
      if (Date.now() >= Date.parse(shown.expiresAt)) { link = null; expired = true; return }
      const access = await read().catch(() => null)
      const added = access?.phones.find(phone => !before.has(phone.id))
      if (added && link === shown) { link = null; connected = added.name }
    }, POLL_MS)
    return () => clearInterval(timer)
  })
  // A code that is no longer on screen is forgotten here.
  $effect(() => { if (!open) { asked++; link = null } })

  async function copy() {
    if (!link) return
    await navigator.clipboard.writeText(link.link)
    copied = true
  }

  async function remove() {
    const phone = removing
    confirming = false
    if (!phone) return
    failed = false
    try {
      await RemovePhone(phone.id)
      connected = ''
      await read()
    } catch {
      failed = true
    }
  }

  const time = (iso: string) => new Date(iso).toLocaleTimeString($locale ?? undefined, { hour: '2-digit', minute: '2-digit' })
  const date = (iso: string) => new Date(iso).toLocaleDateString($locale ?? undefined)
  /** The dark squares as one path, a run of them at a time. */
  const squares = (rows: string[]) => rows.map((row, y) => [...row.matchAll(/1+/g)].map(run => `M${run.index} ${y}h${run[0].length}v1h-${run[0].length}z`).join('')).join('')
</script>

{#if problem && !open}
  <p class="settings-help" data-phones-problem={problem}>{$_(`phones.${problem}`)}</p>
{:else if phones}
  <div class="settings-line">
    <span class="text-[13px]">{phones.length ? $_('phones.count', { values: { count: phones.length } }) : $_('phones.none')}</span>
    <Button variant="outline" size="sm" onclick={show}>{phones.length ? $_('phones.manage') : $_('phones.add')}</Button>
  </div>
{/if}

<SettingsSheet bind:open title={$_('phones.label')}>
  <p class="settings-help">{$_('phones.help')}</p>

  {#if phones?.length}
    <ul class="settings-table mt-3">
      {#each phones as phone (phone.id)}
        <li class="flex items-center gap-3">
          <Icon icon="lucide:smartphone" class="h-4 w-4 shrink-0 text-muted-foreground" />
          <span class="min-w-0 flex-1 truncate text-sm font-medium">{phone.name}</span>
          <span class="shrink-0 text-xs text-muted-foreground">{$_('phones.added', { values: { date: date(phone.createdAt) } })}</span>
          <Button size="sm" variant="ghost" class="h-7 text-destructive hover:bg-destructive/10 hover:text-destructive" aria-label={$_('phones.removeNamed', { values: { name: phone.name } })} onclick={() => { removing = phone; confirming = true }}>{$_('common.remove')}</Button>
        </li>
      {/each}
    </ul>
  {/if}

  <div class="mt-4 flex flex-col items-center gap-3 text-center" aria-live="polite">
    {#if link}
      <p class="text-sm font-medium">{$_('phones.scan')}</p>
      <!-- Always dark on white, with the empty edge a camera needs. -->
      <svg data-phone-qr role="img" aria-label={$_('phones.qr')} viewBox="-4 -4 {link.qr.length + 8} {link.qr.length + 8}" class="h-56 w-56 rounded-lg" shape-rendering="crispEdges">
        <rect x="-4" y="-4" width={link.qr.length + 8} height={link.qr.length + 8} fill="#fff" />
        <path d={squares(link.qr)} fill="#000" />
      </svg>
      <p class="settings-help max-w-sm">{$_('phones.scanHelp', { values: { time: time(link.expiresAt), host: link.host } })}</p>
      <Button size="sm" variant="ghost" onclick={copy}>{copied ? $_('phones.copied') : $_('phones.copy')}</Button>
    {:else}
      {#if connected}
        <p class="flex items-center gap-2 text-sm font-medium" data-phone-connected><Icon icon="lucide:circle-check" class="h-5 w-5 text-green-500" />{$_('phones.connected', { values: { name: connected } })}</p>
      {:else if expired}
        <p class="text-sm">{$_('phones.expired')}</p>
      {:else if failed}
        <p class="text-sm text-destructive" role="alert">{problem ? $_(`phones.${problem}`) : $_('phones.failed')}</p>
      {/if}
      {#if expired || failed || connected || phones?.length}
        <Button size="sm" variant="outline" onclick={newLink}>{expired || failed ? $_('phones.newCode') : $_('phones.addAnother')}</Button>
      {:else}
        <Icon icon="lucide:loader-circle" class="h-5 w-5 animate-spin text-muted-foreground" />
      {/if}
    {/if}
  </div>
</SettingsSheet>

<ConfirmDialog
  bind:open={confirming}
  title={$_('phones.removeTitle', { values: { name: removing?.name ?? '' } })}
  description={$_('phones.removeText')}
  confirmLabel={$_('common.remove')}
  variant="destructive"
  onConfirm={remove}
/>
