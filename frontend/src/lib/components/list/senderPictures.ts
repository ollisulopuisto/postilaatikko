// Asks for the pictures of the senders on screen in one batch. Contact photos
// are optional, but the brand-logo lookup must not depend on that preference.
import { contactPhotos } from '$lib/stores/contactPhotos.svelte'
import { domainFromEmail, senderLogos } from '$lib/stores/senderLogos.svelte'
import { getShowMessageListProfilePics } from '$lib/stores/settings.svelte'

const normalized = (email: string) => email.trim().toLowerCase()

/** The user's own addresses, which have a photo but never a company logo. */
export function ownAddresses(accounts: readonly { account: { email: string } }[]): ReadonlySet<string> {
  return new Set(accounts.map(item => normalized(item.account.email)).filter(Boolean))
}

function ensureLogos(emails: string[]) {
  const domains = emails.map(domainFromEmail).filter(Boolean)
  if (!domains.length) return
  void senderLogos.ensure(domains)
}

export function ensureSenderPictures(rows: readonly { participants?: { email?: string }[] }[], own: ReadonlySet<string>) {
  const emails = rows.map(row => row?.participants?.[0]?.email).filter((email): email is string => !!email)
  const others = emails.filter(email => !own.has(normalized(email)))
  if (!getShowMessageListProfilePics()) {
    void contactPhotos.ensure(emails.filter(email => own.has(normalized(email))))
    ensureLogos(others)
    return
  }
  void contactPhotos.ensure(emails).then(() => {
    ensureLogos(others.filter(email => !contactPhotos.get(email)))
  }).catch(() => {
    // A contact lookup must never suppress the independent logo fallback.
    ensureLogos(others)
  })
}
