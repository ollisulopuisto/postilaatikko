import { isImageAllowedSync } from '$lib/stores/imageAllowlist.svelte'
import { getAlwaysLoadImages } from '$lib/stores/settings.svelte'
import type { ComposerBody } from './composerBody.svelte'
import { holdImages, signatureImages } from './heldImages'

interface Mail {
  /** A saved draft has the real addresses of the quoted mail's pictures. */
  isSavedDraft: () => boolean
  /** The reader already showed these pictures before the answer was opened. */
  shownInReader: () => boolean
  /** The user's own signatures: their pictures show at once. */
  signatures: () => (string | undefined)[]
}

/**
 * The pictures of the quoted mail wait until the user asks for them, because
 * loading one tells the sender that the mail was read. See heldImages.ts.
 */
export class QuotedPictures {
  /** Some pictures wait: offer to load them. */
  waiting = $state(false)
  private shown = false

  constructor(private body: ComposerBody, private mail: Mail) {}

  /** The text with its outside pictures held back, unless they may load. */
  hold(html: string): string {
    if (!this.mail.isSavedDraft() || this.shown || this.mail.shownInReader() || getAlwaysLoadImages()) return html
    return holdImages(html, signatureImages(this.mail.signatures()))
  }

  /** After new text: offer to load its pictures, or load them if the user has
   * already chosen that. */
  offer(senderEmail = ''): void {
    if (!this.body.html.includes('data-original-src')) {
      this.waiting = false
      return
    }
    this.waiting = true
    if (this.shown || getAlwaysLoadImages() || this.mail.shownInReader() || (senderEmail && isImageAllowedSync(senderEmail))) {
      // Use setTimeout to ensure editor has rendered the content first
      setTimeout(() => this.load(), 0)
    }
  }

  /** Load the pictures that wait. */
  load(): void {
    if (!this.body.editor) return
    this.show(() => true)
    this.waiting = false
    this.shown = true
  }

  /** The user's senders are known only now: the pictures in their own
   * signatures do not wait. */
  sendersKnown(): void {
    if (!this.waiting) return
    const own = signatureImages(this.mail.signatures())
    this.waiting = this.show(original => own.has(original)) > 0
  }

  /** Load those of the waiting pictures; answers how many still wait. */
  private show(which: (original: string) => boolean): number {
    const waiting = [...this.body.editor?.view.dom.querySelectorAll('img[data-original-src]') ?? []]
    const shown = waiting.filter(img => {
      const original = img.getAttribute('data-original-src')
      if (!original || !which(original)) return false
      img.setAttribute('src', original)
      img.removeAttribute('data-original-src')
      return true
    })
    return waiting.length - shown.length
  }
}
