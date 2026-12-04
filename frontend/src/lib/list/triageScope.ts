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
    const accountId = typeof value.accountId === 'string' && accountIds.includes(value.accountId) ? value.accountId : ''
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
