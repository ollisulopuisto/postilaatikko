// Virtual folders and all-mail search ask the mail providers, a page at a
// time. One list has one such session: a new view cancels what the old one is
// still asking.
// @ts-ignore - wailsjs bindings
import { CancelMailSearch, SearchMail } from '../../../../wailsjs/go/app/App'
import { mailservice } from '../../../../wailsjs/go/models'

export interface ProviderQuery {
  /** Empty for everything in a virtual folder. */
  query?: string
  /** None means every account. */
  accountIds?: string[]
  virtualFolderId?: string
  filter: string
  limit: number
}

/** What the providers said about an answer, one text for all accounts. */
interface Said { warnings: string; issues: string }

const saidIn = (page: mailservice.MailSearchPage): Said => {
  const text = (warning: boolean) => (page.issues || []).filter(item => !!item.warning === warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
  return { warnings: text(true), issues: text(false) }
}
const NOTHING: Said = { warnings: '', issues: '' }

export class ProviderSearch {
  // A search in a folder has its own, and the folder's come back after it.
  #folder = $state<Said>(NOTHING)
  #search = $state<Said | null>(null)
  readonly #session = crypto.randomUUID()

  /** `cursor` is the previous page's, or '' for the first page. */
  page({ query = '', accountIds = [], virtualFolderId = '', filter, limit }: ProviderQuery, cursor = ''): Promise<mailservice.MailSearchPage> {
    return SearchMail(new mailservice.MailSearchRequest({ sessionId: this.#session, query, accountIds, virtualFolderId, filter, cursor, limit }))
  }

  /** About the answer on the screen. */
  get warnings() { return (this.#search ?? this.#folder).warnings }
  get issues() { return (this.#search ?? this.#folder).issues }

  /** Call for a folder's page that is shown, not for one that came too late. */
  report(page: mailservice.MailSearchPage) { this.#folder = saidIn(page) }

  /** The same for the page of a search. */
  reportSearch(page: mailservice.MailSearchPage) { this.#search = saidIn(page) }

  /** The folder could not be refreshed, or could again: ''. */
  failed(issues: string) { this.#folder = { ...this.#folder, issues } }

  searchClosed() { this.#search = null }

  clear() {
    this.#folder = NOTHING
    this.#search = null
  }

  cancel() {
    void CancelMailSearch(this.#session)
  }
}
