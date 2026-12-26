import { get } from 'svelte/store'
// @ts-ignore - Wails generated imports
import type { account, app, smtp } from '../../../../wailsjs/go/models'
import { pickSuggestedIdentity, senderFollowsRecipients } from '$lib/composer/senderSuggestion'
import type { ComposerApi } from '$lib/composerApi'
import { _ } from '$lib/i18n'
import { addToast } from '$lib/stores/toast'
import { openedFrom } from './composeMessage'

type Identity = account.Identity

/** The mail that is being written, as it was opened. */
interface Mail {
  accountId: () => string
  opened: () => smtp.ComposeMessage | null
}

/** Who the mail can come from, and who it comes from. */
export class ComposerSenders {
  /** All accounts with their senders; empty in a detached window, which has one. */
  groups = $state<app.AccountIdentityGroup[]>([])
  /** Every sender of every account. */
  all = $state<Identity[]>([])
  selectedId = $state('')
  /** Why past mail decided the sender; empty when it did not. */
  note = $state('')

  /** The user picked the sender: past mail no longer decides it. */
  private byHand = $state(false)
  private suggestion = 0
  /** When replying or forwarding on a no-outgoing account, honor that
   * account's configured Reply/Forward-with identity (if any). */
  private replyForward: Identity | null = null
  private retry: Promise<void> | null = null

  constructor(private api: ComposerApi, private mail: Mail) {}

  get selected(): Identity | undefined {
    return this.all.find(identity => identity.id === this.selectedId)
  }

  /** The account of the sender; that of the composer until there is one. */
  get accountId(): string {
    return this.selected?.accountId || this.mail.accountId()
  }

  async fetch(): Promise<void> {
    const accountId = this.mail.accountId()
    this.replyForward = null

    if (!this.api.getAllAccountIdentities) {
      // Detached window — single account only
      this.all = await this.api.getIdentities(accountId)
      return
    }
    const groups = await this.api.getAllAccountIdentities() || []
    // Exclude receive-only accounts: their identities can't actually
    // be used as a From address, so they don't belong in the picker.
    this.groups = groups.filter(group => !group.account?.noOutgoingServer)
    this.all = this.groups.flatMap(group => group.identities || [])

    const source = groups.find(group => group.account?.id === accountId)?.account
    if (source?.noOutgoingServer && source.replyForwardIdentityId) {
      this.replyForward = this.all.find(identity => identity.id === source.replyForwardIdentityId) || null
    }
  }

  /**
   * Select the sender: explicit recipient match wins; then the source account's
   * Reply/Forward-with preference (no-outgoing accounts only); then this
   * account's default identity; then the first available identity as the
   * ultimate fallback.
   */
  choose(): void {
    const own = this.all.filter(identity => identity.accountId === this.mail.accountId())
    const sender = this.senderOfMail() || this.replyForward || own.find(identity => identity.isDefault) || own[0] || this.all[0]
    if (sender) this.selectedId = sender.id
  }

  /** The sender that the mail itself names: by the canonical draft identity, or
   * else, for replies/forwards and legacy drafts, by its From address. */
  private senderOfMail(): Identity | undefined {
    const mail = this.mail.opened()
    if (!mail) return undefined
    const stored = mail.identity_id
      && this.all.find(identity => identity.id === mail.identity_id && identity.accountId === this.mail.accountId())
    if (stored) return stored
    // PrepareReply already determines the correct From based on the account
    // that owns the message. Match it to a local identity.
    const from = openedFrom(mail)
    return from ? this.all.find(identity => identity.email.toLowerCase() === from) : undefined
  }

  /**
   * Senders that failed to load at open (for example a slow or briefly
   * unreachable remote helper) leave no sender, so Send and draft save would
   * both fail. Try the load again at the point of use, and report the real error.
   */
  async ensure(loaded: () => Promise<void>): Promise<void> {
    if (this.selected) return
    this.retry ??= (async () => {
      try {
        await this.fetch()
        this.choose()
        await loaded()
      } catch (err) {
        addToast({ type: 'error', message: String(err) })
      }
    })().finally(() => { this.retry = null })
    return this.retry
  }

  /** The user picks the sender. */
  pickByHand(): void {
    this.byHand = true
    this.note = ''
  }

  /**
   * A new message's sender follows its recipients, by past mail with them, until
   * the user picks one. Answers how to stop asking.
   */
  suggestFor(recipients: string[], pick: (id: string) => void): (() => void) | undefined {
    const { suggestSender } = this.api
    if (this.byHand || !suggestSender || !senderFollowsRecipients(this.mail.opened()) || recipients.length === 0) return undefined
    const asked = ++this.suggestion
    const timer = setTimeout(async () => {
      try {
        const suggestion = await suggestSender(recipients)
        if (asked !== this.suggestion || this.byHand) return
        const identity = pickSuggestedIdentity(this.all, suggestion)
        if (!identity || !suggestion) return
        if (identity.id !== this.selectedId) pick(identity.id)
        this.note = get(_)(suggestion.reason === 'sent' ? 'composer.senderFromHistory.sent' : 'composer.senderFromHistory.received', { values: { recipient: suggestion.email } })
      } catch (err) {
        console.warn('Sender suggestion unavailable', err)
      }
    }, 300)
    return () => clearTimeout(timer)
  }
}
