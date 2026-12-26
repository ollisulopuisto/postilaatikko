import type { smtp } from '../../wailsjs/go/models'
import type { RepeatRule } from './scheduledRepeat'

export interface SendLaterConfig {
  accountId: string
  endpoint: string
  helperKey: string
  helperAccountId: string
}

export interface SendLaterSetup {
  config: SendLaterConfig
  clientKey: string
  keyAvailable: boolean
  viaMailboxService?: boolean
  needsPairing?: boolean
}

export interface ScheduledJob {
  id: string
  accountId: string
  draftId: string
  revision: number
  state: string
  dueAt: string
  code: string
  updatedAt: string
  subject?: string
  from?: string
  to?: string
  toCount?: number
  repeat?: string
  previewAvailable: boolean
  draftCleanup: string
}

export interface ScheduledPage {
  jobs: ScheduledJob[]
  total: number
  keyAvailable: boolean
}

export interface ScheduleResult {
  job: ScheduledJob
  error?: string
  /** A cancel was held back: the message could not be kept as a draft. */
  textAtRisk?: boolean
}

/** A scheduled reply as it shows in the thread it answers. */
export interface ScheduledThreadMessage {
  job: ScheduledJob
  contentAvailable: boolean
  fromName: string
  fromEmail: string
  bodyHtml: string
  bodyText: string
  attachmentCount: number
}

interface Backend {
  GetScheduledInThread(accountId: string, messageIds: string[]): Promise<ScheduledThreadMessage[]>
  EditScheduledMessage(id: string): Promise<string>
  GetSendLaterSetup(accountId: string): Promise<SendLaterSetup>
  InitializeSendLaterClient(): Promise<string>
  SaveSendLaterConfig(config: SendLaterConfig): Promise<void>
  ScheduleMessage(accountId: string, message: smtp.ComposeMessage, draftId: string, due: string, repeat: RepeatRule): Promise<ScheduleResult>
  ListScheduledMessages(accountId: string): Promise<ScheduledJob[]>
  UpdateScheduledMessage(id: string, action: string): Promise<ScheduleResult>
  RescheduleMessage(id: string, due: string): Promise<ScheduleResult>
  GetScheduledPage(accountId: string, history: boolean, limit: number, offset: number): Promise<ScheduledPage>
  SendMessageWithDraftGuard(accountId: string, message: smtp.ComposeMessage, draftId: string): Promise<boolean>
}

// Both Wails entry points export the same methods. Keep this narrow adapter
// independent of generated files so the integrator can regenerate bindings once.
export function sendLaterBackend(detached = false): Backend {
  const bindings = window as unknown as { go: { app: { App: Backend; ComposerApp: Backend } } }
  return detached ? bindings.go.app.ComposerApp : bindings.go.app.App
}
