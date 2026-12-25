import type { ComposerApi } from '$lib/composerApi'
import type { ComposerAttachment } from './composeMessage'

/** How a history step names a file: its key here, and the hash of its stored
 * copy once there is one. */
export type HistoryFile = { h?: string | null; k?: string; name: string; type: string }

/** The stored copies a history step needs, so that they are kept with it. */
export function storedCopiesOf(payload: string): string[] {
  try {
    const files: HistoryFile[] = JSON.parse(payload).atts || []
    return files.map(file => file.h).filter((hash): hash is string => !!hash)
  } catch {
    return []
  }
}

/** The files attached to the mail. Undo can bring back any of them. */
export class ComposerAttachments {
  files = $state<ComposerAttachment[]>([])
  /** Goes up with every change. This keeps the draft fingerprint small while
   * distinguishing replacement files with the same name. */
  revision = 0

  /** Every file this composer has held, by key, and the hash of its stored copy
   * once there is one. Undo takes a file from here, or else from that copy, so
   * no step loses a file whose copy was late or failed. */
  private held = new Map<string, ComposerAttachment>()
  private stored = new Map<string, string>()

  constructor(private api: Pick<ComposerApi, 'putDraftAttachmentBlob' | 'getDraftAttachmentBlob'>) {}

  add(...files: ComposerAttachment[]): void {
    this.set([...this.files, ...files])
  }

  remove(index: number): void {
    this.set(this.files.filter((_, i) => i !== index))
  }

  /** The files as a history step names them. */
  get snapshot(): HistoryFile[] {
    return this.files.map(file => ({ h: this.stored.get(file.key!) || null, k: file.key, name: file.filename, type: file.contentType }))
  }

  /** The files of a history step. Answers how many could not be brought back. */
  async restore(step: HistoryFile[]): Promise<number> {
    const files = await Promise.all(step.map(file => this.find(file)))
    const restored = files.filter(file => file !== null)
    this.files = restored
    this.revision += 1
    return files.length - restored.length
  }

  private set(files: ComposerAttachment[]): void {
    // Store each new attachment's content as a content-addressed blob so
    // undo history can reference it by hash. The hash is noted only after the
    // backend ack, which keeps the commit path race-free: a snapshot can only
    // carry hashes whose blobs are already stored.
    for (const file of files) {
      const key = file.key ??= crypto.randomUUID()
      this.held.set(key, file)
      if (this.stored.has(key) || !file.data) continue
      this.api.putDraftAttachmentBlob(file.filename, file.contentType, file.data)
        .then((hash) => { this.stored.set(key, hash) })
        .catch((err) => console.error('Failed to store attachment blob:', err))
    }
    this.files = files
    this.revision += 1
  }

  private async find(step: HistoryFile): Promise<ComposerAttachment | null> {
    const held = step.k && this.held.get(step.k)
    if (held) return held
    if (!step.h) return null
    try {
      const blob = await this.api.getDraftAttachmentBlob(step.h)
      const file = { filename: blob.name || step.name, contentType: blob.mime || step.type, size: blob.size, data: blob.content, key: step.k || crypto.randomUUID() }
      this.held.set(file.key, file)
      this.stored.set(file.key, step.h)
      return file
    } catch {
      return null
    }
  }
}
