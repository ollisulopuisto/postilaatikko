export interface Person {
  email: string
  name: string
}

interface Row {
  participants?: { name: string; email: string }[]
  sentLast: boolean
  /** Shown in place of the participants' names. */
  peopleLabel?: string
}

/**
 * The conversations with a person as list rows. The person leads each row, so
 * its name and picture are theirs; mail you sent last says so.
 */
export function personRows<T extends Row>(rows: T[], person: Person, sentTo: (name: string) => string): T[] {
  const same = (email: string) => email.toLowerCase() === person.email.toLowerCase()
  return rows.map(row => {
    const others = (row.participants ?? []).filter(item => !same(item.email))
    const written = (row.participants ?? []).find(item => same(item.email))
    const name = person.name || written?.name || person.email
    return { ...row, peopleLabel: row.sentLast ? sentTo(name) : undefined, participants: [{ name: written?.name || name, email: person.email }, ...others] }
  })
}
