// The parts of the app that are brought in after the first list. A static
// import of any of these from the main window puts it back in front of the
// list; the build fails when that happens (scripts/late-files.mjs).
import { latePart } from './latePart.svelte'

export const composerPart = latePart(() => import('../components/composer/Composer.svelte'), 'late-files:components/composer/Composer.svelte')
export const settingsPart = latePart(() => import('../components/settings/SettingsDialog.svelte'), 'late-files:components/settings/SettingsDialog.svelte')
export const accountPart = latePart(() => import('../components/settings/AccountDialog.svelte'), 'late-files:components/settings/AccountDialog.svelte')
export const extensionSettingsPart = latePart(() => import('../components/settings/ExtensionSettingsDialog.svelte'), 'late-files:components/settings/ExtensionSettingsDialog.svelte')
export const scheduledPart = latePart(() => import('../components/scheduled/ScheduledPane.svelte'), 'late-files:components/scheduled/ScheduledPane.svelte')
export const whatsNewPart = latePart(() => import('../components/WhatsNewDialog.svelte'), 'late-files:components/WhatsNewDialog.svelte')
export const calendarPart = latePart(() => import('$extensions/calendar/frontend/components/CalendarPane.svelte'), 'late-files:calendar/frontend/components/CalendarPane.svelte')
export const contactsPart = latePart(() => import('$extensions/contacts/frontend/components/ContactsPane.svelte'), 'late-files:contacts/frontend/components/ContactsPane.svelte')
