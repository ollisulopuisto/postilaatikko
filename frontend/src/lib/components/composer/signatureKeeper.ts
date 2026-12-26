import type { ComposerBody } from './composerBody.svelte'
import {
  addMarkdownSignature,
  buildSignatureHtml,
  hasOwnSignature,
  hasSignatureMarker,
  htmlSignatureIsUntouched,
  insertSignatureIntoContent,
  markdownSignature,
  markdownSignatureIsUntouched,
  removeMarkdownSignature,
  removeSignatureFromContent,
  shouldAppendSignature,
  signatureFor,
  signatureText,
  type ComposeMode,
  type Identity,
} from './composerSignature'
import type { SignatureRecipient } from './contextualSignature'

/** What decides which signature a mail gets, besides its sender. */
interface Mail {
  mode: ComposeMode
  recipients: Exclude<SignatureRecipient, string>[]
}

/**
 * Keeps the signature in the text the right one while the sender and the
 * recipients change. It only ever replaces a signature it put there itself: one
 * that came with a draft, or that the writer edited or removed, is the writer's.
 */
export class SignatureKeeper {
  /** What the present signature was chosen for. */
  private chosenFor = ''
  /** The text of the signature we put in; empty for none. */
  private inserted = ''
  /** The signature is the writer's now: no change adds or replaces one. */
  private byHand = false

  constructor(private body: ComposerBody, private mail: () => Mail) {}

  /** The writer decided on the signature, and there is none that we put in. */
  get isRemoved(): boolean {
    return (this.byHand || this.inserted !== '') && !hasSignatureMarker(this.body.source)
  }

  /** Once the text is there: sign it, unless it is signed already or its writer
   * settled that when the draft was saved. */
  start(identity: Identity, isSavedDraft: boolean, isSettled = false): void {
    // The sender was picked during start-up, and has signed it already.
    if (!isSavedDraft && this.isUntouched()) return
    this.byHand = isSettled || hasOwnSignature(this.body.source, isSavedDraft)
    if (!this.byHand) this.add(identity)
  }

  /** The recipients, the sender or the kind of mail may have changed. */
  update(identity: Identity): void {
    if (!this.body.isReady || this.choiceFor(identity) === this.chosenFor) return
    if (!this.byHand && !this.body.isMarkdown && hasSignatureMarker(this.body.html) && !this.isUntouched()) {
      // Edited: it stays for these recipients.
      this.chosenFor = this.choiceFor(identity)
      return
    }
    this.changeSender(identity)
  }

  /** Another sender was picked. */
  changeSender(identity: Identity): void {
    if (this.takeOut()) this.add(identity)
    else this.chosenFor = this.choiceFor(identity)
  }

  private choiceFor(identity: Identity): string {
    const { mode, recipients } = this.mail()
    const addresses = recipients.map(item => (item.address || '').trim().toLowerCase()).filter(Boolean).sort()
    return JSON.stringify([identity.id, signatureFor(identity, mode, recipients).ruleId, mode, addresses])
  }

  private isUntouched(): boolean {
    const { source, isMarkdown } = this.body
    return isMarkdown ? markdownSignatureIsUntouched(source, this.inserted) : htmlSignatureIsUntouched(source, this.inserted)
  }

  /** Take our own signature out again. False when it is the writer's by now. */
  private takeOut(): boolean {
    if (this.byHand) return false
    const { body } = this
    if (this.isUntouched()) {
      if (body.isMarkdown) body.markdown = removeMarkdownSignature(body.markdown, this.inserted)
      else body.replaceHtml(removeSignatureFromContent(body.html))
    } else if (this.inserted || (!body.isMarkdown && hasSignatureMarker(body.html))) {
      this.byHand = true
    }
    this.inserted = ''
    return !this.byHand
  }

  private add(identity: Identity): void {
    const { body } = this
    const { mode, recipients } = this.mail()
    const { profile } = signatureFor(identity, mode, recipients)
    this.chosenFor = this.choiceFor(identity)
    this.inserted = ''
    if (!shouldAppendSignature(profile, mode)) return

    if (body.isMarkdown) {
      const text = markdownSignature(profile)
      if (!text) return
      body.markdown = addMarkdownSignature(body.markdown, text, profile.signaturePlacement)
      this.inserted = text
      return
    }
    const html = buildSignatureHtml(profile)
    if (!html || !body.editor) return
    body.replaceHtml(insertSignatureIntoContent(body.html, html, mode, profile.signaturePlacement || 'above'))
    this.inserted = signatureText(profile.signatureHtml || '')
  }
}
