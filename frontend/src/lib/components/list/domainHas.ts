// Compiled once per name: the inbox grouping asks this for every conversation
// on every render, with over a hundred names.
const cache = new Map<string, RegExp>()

/** Whether one of the names stands as a whole part of the domain, between
 * dots or hyphens: "bank" is in "my-bank.example", not in "banknotes.example". */
export function domainHas(domain: string, names: string[]): boolean {
  return names.some((name) => {
    let re = cache.get(name)
    if (!re) {
      re = new RegExp(`(^|[.-])${name}([.-]|$)`)
      cache.set(name, re)
    }
    return re.test(domain)
  })
}
