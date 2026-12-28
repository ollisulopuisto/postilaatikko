// The panes of the Settings window, after Selkeä's Settings page: at most
// seven, named by what the person controls. About is in the app menu.

export const PANES = [
  { id: 'general', icon: 'lucide:settings' },
  { id: 'appearance', icon: 'lucide:sun' },
  { id: 'inbox', icon: 'lucide:inbox' },
  { id: 'writing', icon: 'lucide:square-pen' },
  { id: 'notifications', icon: 'lucide:bell' },
  { id: 'privacy', icon: 'lucide:shield' },
  { id: 'accounts', icon: 'lucide:users' },
] as const

export type PaneID = (typeof PANES)[number]['id']

/** The rows of each pane and the texts that search looks in. */
export const SETTINGS: Record<PaneID, Record<string, string[]>> = {
  general: {
    language: ['settingsGeneral.language'],
    startup: ['settingsPanes.startup', 'settingsPanes.autostart', 'settingsPanes.startHidden', 'settingsPanes.runInBackground'],
    updates: ['settingsPanes.updates', 'updates.automatic', 'updates.checkNow'],
    apps: ['settingsPanes.apps', 'settingsPanes.appsWords'],
  },
  appearance: {
    theme: ['settingsGeneral.theme'],
    dark: ['settingsPanes.darkMode', 'settingsPanes.darkMail', 'settingsPanes.darkComposer'],
    animation: ['settingsPanes.animation', 'settingsPanes.motionFull', 'settingsPanes.motionSubtle', 'settingsPanes.motionOff'],
    list: ['settingsPanes.list', 'settingsGeneral.messageListDensity'],
    listDetails: ['settingsPanes.list', 'settingsPanes.photos', 'settingsPanes.circles', 'settingsPanes.unreadBar'],
    conversation: ['settingsPanes.conversation', 'settingsPanes.circles'],
    sidebar: ['settingsPanes.sidebar', 'settingsGeneral.sidebarSize', 'settingsPanes.arrangeSidebar'],
    titleBar: ['settingsGeneral.titleBar'],
  },
  inbox: {
    view: ['settingsPanes.view', 'listHeader.byDay', 'listHeader.bySender'],
    markAsRead: ['settingsPanes.markAsRead'],
    cards: ['settingsPanes.cards', 'settingsPanes.cardsButton', 'settingsPanes.cardsHelp'],
    filters: ['filters.title', 'filters.newFilter'],
  },
  writing: {
    window: ['settingsPanes.openIn', 'settings.composerModeInline', 'settings.composerModeDetached'],
    mailto: ['settings.mailtoMode'],
    format: ['settings.composerFormat'],
    spelling: ['spellcheck.title', 'settingsPanes.underline', 'proofreader.enable'],
    dictionaries: ['spellcheck.languages'],
    words: ['settingsPanes.words', 'spellcheck.addedWords'],
  },
  notifications: {
    enabled: ['settingsPanes.newMail', 'settingsPanes.notify'],
    exceptions: ['settingsPanes.exceptions', 'settingsGeneral.notificationMute', 'settingsGeneral.notificationAllow'],
  },
  privacy: {
    images: ['settings.images', 'settingsPanes.alwaysLoadImages', 'settingsPanes.imagesHelp'],
    allowedSenders: ['settingsPanes.allowedSendersWords'],
    links: ['settingsPanes.links', 'settingsPanes.stripTracking'],
    readReceipts: ['settingsGeneral.readReceipts'],
  },
  accounts: {
    accounts: ['settingsPanes.email', 'settingsAccounts.emailAccounts'],
    signIn: ['settingsPanes.signIn', 'settingsPanes.signInButton', 'oauthCreds.title'],
    contacts: ['settings.contacts', 'settingsPanes.contactsButton', 'macOSContacts.title'],
    mailService: ['settingsPanes.mailFrom', 'settingsGeneral.mailboxService'],
    phones: ['phones.label', 'phones.words'],
  },
}

export interface Match { pane: PaneID; id: string }

/** The settings with a text that holds every word of the query; the row's
 * label, its first text, counts with each of the others. */
export function findSettings(query: string, text: (key: string) => string): Match[] {
  const words = query.toLocaleLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return []
  return PANES.flatMap(({ id: pane }) => Object.entries(SETTINGS[pane])
    .filter(([, keys]) => {
      const label = text(keys[0])
      return keys.some(key => {
        const all = `${label} ${text(key)}`.toLocaleLowerCase()
        return words.every(word => all.includes(word))
      })
    })
    .map(([id]) => ({ pane, id })))
}

/** The next or previous pane that has a match, round and round. */
export function nextMatch(matches: Match[], current: PaneID, step: 1 | -1): PaneID {
  const panes = PANES.map(pane => pane.id).filter(id => matches.some(match => match.pane === id))
  if (panes.length === 0) return current
  const at = panes.indexOf(current)
  if (at < 0) return panes[0]
  return panes[(at + step + panes.length) % panes.length]
}

const LAST_PANE = 'postilaatikko.settings.pane'

export function lastPane(): PaneID {
  try {
    const saved = localStorage.getItem(LAST_PANE)
    return PANES.find(pane => pane.id === saved)?.id ?? 'general'
  } catch {
    return 'general'
  }
}

export function rememberPane(pane: PaneID) {
  try { localStorage.setItem(LAST_PANE, pane) } catch { /* reopens on General */ }
}
