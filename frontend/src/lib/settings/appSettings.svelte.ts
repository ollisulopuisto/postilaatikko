import { get } from 'svelte/store'
// @ts-ignore - wailsjs path
import { GetReadReceiptResponsePolicy, SetReadReceiptResponsePolicy, GetMessageListDensity, SetMessageListDensity, GetThemeMode, SetThemeMode, GetShowTitleBar, SetShowTitleBar, GetRunBackground, SetRunBackground, GetStartHidden, SetStartHidden, GetAutostart, SetAutostart, GetLanguage, SetLanguage, GetComposerMode, SetComposerMode, GetMailtoMode, SetMailtoMode, GetComposerFormat, SetComposerFormat, GetNativeTitleBar, SetNativeTitleBar, GetAlwaysLoadImages, SetAlwaysLoadImages, GetStripTrackingParams, SetStripTrackingParams, GetDarkMailContent, SetDarkMailContent, GetDarkComposerBody, SetDarkComposerBody, GetAccentBarUnread, SetAccentBarUnread, GetShowMessageListCircles, SetShowMessageListCircles, GetShowMessageListProfilePics, SetShowMessageListProfilePics, GetAlwaysShowMessageCheckbox, SetAlwaysShowMessageCheckbox, GetShowViewerCircles, SetShowViewerCircles, GetSpellcheckEnabled, SetSpellcheckEnabled, GetProofreaderStatus, SetProofreaderEnabled, GetSpellcheckLanguages, SetSpellcheckLanguages, GetMarkAsReadDelay, SetMarkAsReadDelay } from '../../../wailsjs/go/app/App.js'
import * as store from '$lib/stores/settings.svelte'
import { applyThemeFromMode } from '$lib/stores/theme.svelte'
import { addToast } from '$lib/stores/toast'
import { _, setLocale } from '$lib/i18n'
import { effectiveComposerFormat } from '$lib/composer/htmlToMarkdown'
import { proofreader } from '$lib/proofread/client'
import { syncSpellcheckLanguagesIfActive, defaultSpellcheckLanguages } from '$lib/spellcheck/settings'
import { createAppSettings, type AppSettings, type Settings } from './saveAtOnce'

export interface SettingValues {
  language: string
  autostart: boolean
  startHidden: boolean
  runBackground: boolean
  theme: string
  darkMailContent: boolean
  darkComposerBody: boolean
  density: string
  listCircles: boolean
  listPhotos: boolean
  unreadBar: boolean
  alwaysCheckbox: boolean
  viewerCircles: boolean
  showTitleBar: boolean
  nativeTitleBar: boolean
  markAsReadDelay: number
  composerMode: string
  mailtoMode: string
  composerFormat: string
  spellcheck: boolean
  dictionaries: string[]
  proofreader: boolean
  alwaysLoadImages: boolean
  stripTracking: boolean
  readReceipts: string
}

const settings: Settings<SettingValues> = {
  language: {
    get: GetLanguage,
    // An empty language follows the system and is never written.
    set: async value => { if (value) await SetLanguage(value) },
    show: value => { if (value) { setLocale(value); store.setLanguage(value) } },
    fallback: '',
  },
  autostart: { get: GetAutostart, set: SetAutostart, show: store.setAutostart, fallback: false },
  startHidden: { get: GetStartHidden, set: SetStartHidden, show: store.setStartHidden, fallback: false },
  runBackground: { get: GetRunBackground, set: SetRunBackground, show: store.setRunBackground, fallback: false },
  theme: {
    get: GetThemeMode, set: SetThemeMode, fallback: 'system',
    show: value => { store.setThemeMode(value as store.ThemeMode); applyThemeFromMode(value as store.ThemeMode) },
  },
  darkMailContent: { get: GetDarkMailContent, set: SetDarkMailContent, show: store.setDarkMailContent, fallback: false },
  darkComposerBody: { get: GetDarkComposerBody, set: SetDarkComposerBody, show: store.setDarkComposerBody, fallback: false },
  density: { get: GetMessageListDensity, set: SetMessageListDensity, show: value => store.setMessageListDensity(value as store.MessageListDensity), fallback: 'standard' },
  listCircles: { get: GetShowMessageListCircles, set: SetShowMessageListCircles, show: store.setShowMessageListCircles, fallback: true },
  listPhotos: { get: GetShowMessageListProfilePics, set: SetShowMessageListProfilePics, show: store.setShowMessageListProfilePics, fallback: false },
  unreadBar: { get: GetAccentBarUnread, set: SetAccentBarUnread, show: store.setAccentBarUnread, fallback: false },
  alwaysCheckbox: { get: GetAlwaysShowMessageCheckbox, set: SetAlwaysShowMessageCheckbox, show: store.setAlwaysShowMessageCheckbox, fallback: false },
  viewerCircles: { get: GetShowViewerCircles, set: SetShowViewerCircles, show: store.setShowViewerCircles, fallback: true },
  showTitleBar: { get: GetShowTitleBar, set: SetShowTitleBar, show: store.setShowTitleBar, fallback: true },
  nativeTitleBar: { get: GetNativeTitleBar, set: SetNativeTitleBar, show: store.setNativeTitleBar, fallback: false },
  markAsReadDelay: { get: GetMarkAsReadDelay, set: SetMarkAsReadDelay, show: store.updateMarkAsReadDelayStore, fallback: 0 },
  composerMode: { get: async () => (await GetComposerMode()) || 'inline', set: SetComposerMode, show: value => store.setComposerMode(value as store.ComposerMode), fallback: 'inline' },
  mailtoMode: { get: async () => (await GetMailtoMode()) || 'inline', set: SetMailtoMode, show: value => store.setMailtoMode(value as store.ComposerMode), fallback: 'inline' },
  composerFormat: { get: async () => effectiveComposerFormat(await GetComposerFormat()), set: SetComposerFormat, show: value => store.setComposerFormat(value as store.ComposerFormat), fallback: 'markdown' },
  spellcheck: { get: GetSpellcheckEnabled, set: SetSpellcheckEnabled, show: store.setSpellcheckEnabled, fallback: true },
  dictionaries: {
    // An empty saved list means the defaults; show the same set the engine uses.
    get: async () => { const saved = await GetSpellcheckLanguages(); return saved?.length ? saved : defaultSpellcheckLanguages() },
    set: SetSpellcheckLanguages,
    show: value => { store.setSpellcheckLanguages(value); syncSpellcheckLanguagesIfActive() }, // an open composer follows
    fallback: [],
  },
  proofreader: {
    get: async () => (await GetProofreaderStatus()).enabled,
    set: async value => { await SetProofreaderEnabled(value); proofreader.reset() },
    fallback: true,
  },
  alwaysLoadImages: { get: GetAlwaysLoadImages, set: SetAlwaysLoadImages, show: store.setAlwaysLoadImages, fallback: false },
  stripTracking: { get: GetStripTrackingParams, set: SetStripTrackingParams, show: store.setStripTrackingParams, fallback: true },
  readReceipts: { get: GetReadReceiptResponsePolicy, set: SetReadReceiptResponsePolicy, fallback: 'ask' },
}

/** The settings of one open Settings window. */
export function openAppSettings(): AppSettings<SettingValues> {
  const values = $state<Partial<SettingValues>>({})
  return createAppSettings<SettingValues>(values, settings, error => {
    console.error('Failed to save a setting:', error)
    addToast({ type: 'error', message: get(_)('toast.failedToSaveSettings') })
  })
}
