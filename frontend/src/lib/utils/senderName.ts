const ADDRESS = /[^\s<>()[\]"',;:@]+@[^\s<>()[\]"',;:@]+\.[^\s<>()[\]"',;:@]+/g

/**
 * The name to show for a sender. Anyone can put another address in the name, so
 * then the real address comes first. A row never shows 1000 characters, and the
 * search is slow in very long names. Keep in step with app/sender_name.go.
 */
export function shownSender(name: string | undefined, email: string | undefined): string {
  if (!name || !email) return name ?? ''
  const found = name.slice(0, 1000).normalize('NFKC').match(ADDRESS) ?? []
  return found.some(address => address.toLowerCase() !== email.toLowerCase()) ? `${email} (${name})` : name
}
