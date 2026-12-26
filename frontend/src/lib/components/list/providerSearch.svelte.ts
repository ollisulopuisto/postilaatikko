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

export class ProviderSearch {
  /** What the providers said about the answer on the screen, one text for all accounts. */
  warnings = $state('')
  issues = $state('')
  readonly #session = crypto.randomUUID()

  /** `cursor` is the previous page's, or '' for the first page. */
  page({ query = '', accountIds = [], virtualFolderId = '', filter, limit }: ProviderQuery, cursor = ''): Promise<mailservice.MailSearchPage> {
    return SearchMail(new mailservice.MailSearchRequest({ sessionId: this.#session, query, accountIds, virtualFolderId, filter, cursor, limit }))
  }

  /** Call for an answer that is shown, not for one that came too late. */
  report(response: mailservice.MailSearchPage) {
    const text = (warning: boolean) => (response.issues || []).filter(item => !!item.warning === warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
    this.warnings = text(true)
    this.issues = text(false)
  }

  cancel() {
    void CancelMailSearch(this.#session)
  }
}
