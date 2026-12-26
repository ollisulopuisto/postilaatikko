import { get } from 'svelte/store'
import type { ComposerApi } from '$lib/composerApi'
import { _ } from '$lib/i18n'
import { addToast } from '$lib/stores/toast'
import type { smtp } from '../../../../wailsjs/go/models'
import type { ComposerFields } from './composeMessage'

export type SecurityKind = 'pgp' | 'smime'
type Choice = 'sign' | 'encrypt'

/** What PGP and S/MIME each do in their own way. */
interface Calls {
  /** The sender's own key or certificate. */
  ownKey: (accountId: string, email: string) => Promise<{ isExpired: boolean; fingerprint: string } | null>
  /** The part of its fingerprint that people know it by. */
  keyName: (fingerprint: string) => string
  signPolicy: (accountId: string) => Promise<string>
  encryptPolicy: (accountId: string) => Promise<string>
  /** Which recipients we have a key or a certificate for. */
  check: (emails: string[]) => Promise<Record<string, boolean>>
  /** Find a key that we do not have; '' for none. */
  lookup?: (email: string) => Promise<string>
  pickFile: () => Promise<string>
  importFile: (email: string, path: string) => Promise<void>
  texts: { missing: string; imported: string; importFailed: string }
}

const callsOf = (api: ComposerApi): Record<SecurityKind, Calls> => ({
  pgp: {
    ownKey: api.getPGPKeyForEmail,
    keyName: fingerprint => fingerprint.slice(-8).toUpperCase(),
    signPolicy: api.getPGPSignPolicy,
    encryptPolicy: api.getPGPEncryptPolicy,
    check: api.checkRecipientPGPKeys,
    lookup: api.lookupPGPKey,
    pickFile: api.pickRecipientPGPKeyFile,
    importFile: api.importRecipientPGPKey,
    texts: { missing: 'composer.cannotEncryptMissingPGPKey', imported: 'composer.pgpKeyImported', importFailed: 'composer.failedToImportPGPKey' },
  },
  smime: {
    ownKey: api.getSMIMECertificateForEmail,
    keyName: fingerprint => fingerprint.substring(0, 8).toUpperCase(),
    signPolicy: api.getSMIMESignPolicy,
    encryptPolicy: api.getSMIMEEncryptPolicy,
    check: api.checkRecipientCerts,
    pickFile: api.pickRecipientCertFile,
    importFile: api.importRecipientCert,
    texts: { missing: 'composer.cannotEncryptMissingCert', imported: 'composer.certImported', importFailed: 'composer.failedToImportCert' },
  },
})

/** One way to sign and encrypt this mail: PGP or S/MIME. */
class SecurityMethod {
  /** The sender has a key or a certificate for it. */
  available = $state(false)
  keyName = $state('')
  sign = $state(false)
  encrypt = $state(false)
  /** What the account does for every mail. */
  rules = $state<Record<Choice, boolean>>({ sign: false, encrypt: false })
  /** Which recipients have a key or a certificate, as far as is known. */
  private known = $state<Record<string, boolean>>({})
  private checkTimer: ReturnType<typeof setTimeout> | null = null

  constructor(private calls: Calls, private recipients: () => string[]) {}

  /** The recipients that this mail cannot be encrypted for. */
  get missing(): string[] {
    return this.encrypt ? this.recipients().filter(email => this.known[email] === false) : []
  }

  /** Why the mail cannot go; '' when it can. */
  get problem(): string {
    const { missing } = this
    return missing.length > 0 ? get(_)(this.calls.texts.missing, { values: { emails: missing.join(', ') } }) : ''
  }

  reset(): void {
    this.available = this.sign = this.encrypt = false
    this.rules = { sign: false, encrypt: false }
    this.keyName = ''
  }

  /** The sender's key, and what the account's policy says; null without a key. */
  async load(accountId: string, email: string, isCurrent: () => boolean): Promise<Record<Choice, boolean> | null> {
    const key = await this.calls.ownKey(accountId, email)
    if (!key || key.isExpired || !isCurrent()) return null
    this.available = true
    this.keyName = key.fingerprint ? this.calls.keyName(key.fingerprint) : ''
    const [sign, encrypt] = await Promise.all([this.calls.signPolicy(accountId), this.calls.encryptPolicy(accountId)])
    if (!isCurrent()) return null
    return this.rules = { sign: sign === 'always', encrypt: encrypt === 'always' }
  }

  /** While encryption is on: find out, a moment after the last change of
   * recipients, who can read the mail. */
  checkRecipients(): void {
    if (!this.encrypt) return
    const emails = this.recipients()
    if (emails.length === 0) return
    if (this.checkTimer) clearTimeout(this.checkTimer)
    this.checkTimer = setTimeout(async () => {
      try {
        this.known = await this.calls.check(emails)
        if (this.calls.lookup) await this.lookUp(emails.filter(email => !this.known[email]), this.calls.lookup)
      } catch (err) {
        console.error('Failed to check the keys of the recipients:', err)
      }
    }, 300)
  }

  /** Let the user pick a file with the key of the first recipient without one. */
  async importKey(): Promise<void> {
    const { calls } = this
    try {
      const path = await calls.pickFile()
      const [email] = this.missing
      if (!path || !email) return
      await calls.importFile(email, path)
      addToast({ type: 'success', message: get(_)(calls.texts.imported, { values: { email } }) })
      this.known = await calls.check(this.recipients())
    } catch (err) {
      console.error('Failed to import the key of a recipient:', err)
      addToast({ type: 'error', message: get(_)(calls.texts.importFailed) })
    }
  }

  private async lookUp(emails: string[], lookup: NonNullable<Calls['lookup']>): Promise<void> {
    for (const email of emails) {
      try {
        if (await lookup(email)) this.known = { ...this.known, [email]: true }
      } catch { /* silent — lookup failure is not an error for the user */ }
    }
  }
}

/** Whether and how this mail is signed and encrypted. */
export class MailSecurity {
  readonly pgp: SecurityMethod
  readonly smime: SecurityMethod
  /** The next key signs or encrypts with this method (Alt+P, Alt+S). */
  keyMode = $state<SecurityKind | null>(null)
  /** The last sender's keys and policies, while they are being asked for. */
  private loading: Promise<void> | null = null

  constructor(api: ComposerApi, private accountId: () => string, recipients: () => string[]) {
    const calls = callsOf(api)
    this.pgp = new SecurityMethod(calls.pgp, recipients)
    this.smime = new SecurityMethod(calls.smime, recipients)
  }

  /** Drafts of this mail are stored encrypted. */
  get encrypts(): boolean {
    return this.pgp.encrypt || this.smime.encrypt
  }

  /** The choices as the mail carries them. */
  get choices(): Pick<ComposerFields, 'signMessage' | 'encryptMessage' | 'pgpSignMessage' | 'pgpEncryptMessage' | 'signRuleOff' | 'encryptRuleOff'> {
    return {
      signMessage: this.smime.sign, encryptMessage: this.smime.encrypt, pgpSignMessage: this.pgp.sign, pgpEncryptMessage: this.pgp.encrypt,
      signRuleOff: this.turnedOff('sign'), encryptRuleOff: this.turnedOff('encrypt'),
    }
  }

  /** The account does this for every mail, and not for this one. */
  private turnedOff(choice: Choice): boolean {
    const { pgp, smime } = this
    return (pgp.rules[choice] || smime.rules[choice]) && !pgp[choice] && !smime[choice]
  }

  /** What an opened mail was left with, whatever the account's rules say. */
  restore(mail: Partial<smtp.ComposeMessage>): void {
    if (mail.sign_rule_off) this.pgp.sign = this.smime.sign = false
    if (mail.encrypt_rule_off) this.pgp.encrypt = this.smime.encrypt = false
    if (mail.pgp_sign_message) this.set('pgp', 'sign', true)
    if (mail.pgp_encrypt_message) this.set('pgp', 'encrypt', true)
    if (mail.sign_message) this.set('smime', 'sign', true)
    if (mail.encrypt_message) this.set('smime', 'encrypt', true)
  }

  /** Why the mail cannot go encrypted; '' when nothing is in the way. */
  get problem(): string {
    return this.smime.problem || this.pgp.problem
  }

  /** Another sender: start from what that account's policies say. */
  load(email: string): Promise<void> {
    const current: Promise<void> = this.readPolicies(email, () => this.loading === current)
      .finally(() => { if (this.loading === current) this.loading = null })
    this.loading = current
    return current
  }

  /** Once the choices are those of the present sender. */
  async settled(): Promise<void> {
    while (this.loading) await this.loading
  }

  private async readPolicies(email: string, isCurrent: () => boolean): Promise<void> {
    this.pgp.reset()
    this.smime.reset()
    if (!email) return
    const accountId = this.accountId()

    try {
      const policy = await this.smime.load(accountId, email, isCurrent)
      if (!isCurrent()) return
      this.smime.sign = !!policy?.sign
      this.smime.encrypt = !!policy?.encrypt
    } catch (err) {
      console.error('Failed to load S/MIME settings:', err)
    }
    try {
      // PGP by default only where S/MIME is not already used.
      const policy = await this.pgp.load(accountId, email, isCurrent)
      if (!isCurrent()) return
      this.pgp.sign = !!policy?.sign && !this.smime.sign
      this.pgp.encrypt = !!policy?.encrypt && !this.smime.encrypt
    } catch (err) {
      console.error('Failed to load PGP settings:', err)
    }
  }

  /** Turn signing or encrypting on or off. One mail uses one method for each. */
  set(kind: SecurityKind, choice: Choice, on: boolean): void {
    this[kind][choice] = on
    if (on) this[kind === 'pgp' ? 'smime' : 'pgp'][choice] = false
  }

  toggle(kind: SecurityKind, choice: Choice): void {
    this.set(kind, choice, !this[kind][choice])
  }
}
