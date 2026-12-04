// All folders scope presets (#448). The helper reads the folder type
// `triage[@account][:quiet]`: one account or all, optionally without the
// folders the user marked as notifications.

export interface TriageScope {
  accountId: string // '' = all accounts
  quiet: boolean // true = without notification folders
}

const STORAGE_KEY = 'postilaatikko:triage-scope'
const DEFAULT_SCOPE: TriageScope = { accountId: '', quiet: false }

export function triageScopeId(scope: TriageScope): string {
  return `triage${scope.accountId ? `@${scope.accountId}` : ''}${scope.quiet ? ':quiet' : ''}`
}

// The id to send: a saved account that no longer exists falls back to all
// accounts, but only once the accounts are known (they load after startup).
export function effectiveTriageScopeId(scope: TriageScope, accountIds: string[]): string {
  if (scope.accountId && accountIds.length > 0 && !accountIds.includes(scope.accountId)) {
    return triageScopeId({ ...scope, accountId: '' })
  }
  return triageScopeId(scope)
}

export function isTriageScopeId(id: string | null | undefined): boolean {
  return id === 'triage' || !!id?.startsWith('triage@') || !!id?.startsWith('triage:')
}

export function parseTriageScopeId(id: string): TriageScope {
  if (!isTriageScopeId(id)) return { ...DEFAULT_SCOPE }
  let rest = id.slice('triage'.length)
  const quiet = rest.endsWith(':quiet')
  if (quiet) rest = rest.slice(0, -':quiet'.length)
  return { accountId: rest.startsWith('@') ? rest.slice(1) : '', quiet }
}

type ScopeStorage = Pick<Storage, 'getItem' | 'setItem'>

export function loadTriageScope(accountIds: string[], storage: ScopeStorage | undefined = globalThis.localStorage): TriageScope {
  try {
    const raw = storage?.getItem(STORAGE_KEY)
    if (!raw) return { ...DEFAULT_SCOPE }
    const value = JSON.parse(raw) as Partial<TriageScope>
    const known = accountIds.length === 0 || accountIds.includes(value.accountId as string)
    const accountId = typeof value.accountId === 'string' && known ? value.accountId : ''
    return { accountId, quiet: value.quiet === true }
  } catch {
    return { ...DEFAULT_SCOPE }
  }
}

export function saveTriageScope(scope: TriageScope, storage: ScopeStorage | undefined = globalThis.localStorage): void {
  try {
    storage?.setItem(STORAGE_KEY, JSON.stringify(scope))
  } catch {
    // Storage full or unavailable: the scope still applies for this session.
  }
}
