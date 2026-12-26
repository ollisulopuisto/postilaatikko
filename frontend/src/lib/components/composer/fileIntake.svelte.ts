import { get } from 'svelte/store'
import type { ComposerApi } from '$lib/composerApi'
import { _ } from '$lib/i18n'
import { addToast } from '$lib/stores/toast'
import type { ComposerAttachments } from './composerAttachments.svelte'
import type { ComposerBody } from './composerBody.svelte'
import type { ComposerAttachment } from './composeMessage'
import { parseFileUris, readFileAsBase64, readFileAsDataUrl } from './composerUtils'
import { pictureFrom, type InlineImages } from './inlineImages'

// Max inline image size (10 MB) — larger files should be added as regular attachments
const MAX_INLINE_IMAGE_SIZE = 10 * 1024 * 1024

// Max attachment size (100 MB) — server enforces its own limits for smaller caps
const MAX_ATTACHMENT_SIZE = 100 * 1024 * 1024

const refuse = (reason: string) => addToast({ type: 'error', message: get(_)(reason) })

function isTooLarge(file: { size: number }): boolean {
  if (file.size <= MAX_ATTACHMENT_SIZE) return false
  refuse('composer.attachmentTooLarge')
  return true
}

/** Let the user pick files. Uses an HTML file input so WebKitGTK routes through
 * the FileChooser portal (required for Flatpak sandbox file access). */
function pick(options: { multiple?: boolean; accept?: string }, picked: (files: File[]) => void): void {
  const input = Object.assign(document.createElement('input'), { type: 'file', ...options })
  input.style.display = 'none'
  // Append to DOM before clicking (required for WebKitGTK to reliably
  // open the file chooser dialog on the first click)
  document.body.appendChild(input)
  input.onchange = () => {
    input.remove()
    picked(Array.from(input.files ?? []))
  }
  input.click()
}

interface Mail {
  body: ComposerBody
  attachments: ComposerAttachments
  images: InlineImages
  /** Something was added. */
  changed: () => void
}

/** How files get into the mail: picked, pasted or dropped. */
export class FileIntake {
  /** The Flatpak sandbox kept a dropped file from being read: explain it. */
  refusedByFlatpak = $state(false)

  constructor(private api: Pick<ComposerApi, 'readFileAsAttachment' | 'isFlatpak'>, private mail: Mail) {}

  pickFiles(): void {
    pick({ multiple: true }, async files => {
      try {
        const added: ComposerAttachment[] = []
        for (const file of files) {
          if (isTooLarge(file)) continue
          const read = pictureFrom(await readFileAsDataUrl(file))
          if (read) added.push({ filename: file.name, contentType: read.contentType, size: file.size, data: read.data })
        }
        this.attach(added)
      } catch (err) {
        console.error('Failed to attach files:', err)
        refuse('composer.failedToAttachFiles')
      }
    })
  }

  pickPicture(): void {
    pick({ accept: 'image/*' }, ([file]) => { if (file) void this.insertPicture(file) })
  }

  /** Put a picture into the text at the cursor. */
  insertPicture = async (file: File): Promise<void> => {
    if (file.size > MAX_INLINE_IMAGE_SIZE) {
      refuse('composer.imageTooLarge')
      return
    }
    try {
      const picture = pictureFrom(await readFileAsDataUrl(file))
      if (!picture) {
        console.error('Invalid data URL format')
        return
      }
      this.show(this.mail.images.add(picture, file.name))
      this.mail.changed()
    } catch (err) {
      console.error('Failed to process inline image:', err)
      refuse('composer.failedToInsertImage')
    }
  }

  /** Attach files that were dropped as such. */
  attachDropped = async (...files: File[]): Promise<void> => {
    const added: ComposerAttachment[] = []
    for (const file of files) {
      if (isTooLarge(file)) continue
      try {
        added.push({ filename: file.name, contentType: file.type || 'application/octet-stream', size: file.size, data: await readFileAsBase64(file) })
      } catch (err) {
        console.error('Failed to read dropped file:', err)
      }
    }
    this.attach(added)
  }

  /** Paths dropped on the text: pictures go into it, other files are attached. */
  dropPathsOnText = (paths: string[]): Promise<void> => this.readPaths(paths, true)

  /** A drop anywhere in the composer that no editor has taken. */
  async drop(data: DataTransfer | null): Promise<void> {
    if (data?.files.length) {
      await this.attachDropped(...Array.from(data.files))
      return
    }
    const paths = parseFileUris(data?.getData('text/uri-list') || data?.getData('text/plain') || '')
    if (paths.length > 0) await this.readPaths(paths, false)
  }

  private async readPaths(paths: string[], onText: boolean): Promise<void> {
    const { attachments, images } = this.mail
    for (const path of paths) {
      try {
        const file = await this.api.readFileAsAttachment(path)
        if (!file) continue
        const { filename, contentType, size, data } = file
        if (onText && contentType.startsWith('image/')) {
          // Estimate the decoded size from base64
          if (Math.ceil((data.length * 3) / 4) > MAX_INLINE_IMAGE_SIZE) refuse('composer.imageTooLarge')
          else this.show(images.add({ dataUrl: `data:${contentType};base64,${data}`, contentType, data }, filename))
        } else if (!isTooLarge(file)) {
          attachments.add({ filename, contentType, size, data })
        }
      } catch {
        // Direct read failed — if Flatpak, show permission info dialog
        if (await this.api.isFlatpak()) this.refusedByFlatpak = true
        return
      }
    }
    this.mail.changed()
  }

  private attach(files: ComposerAttachment[]): void {
    if (files.length === 0) return
    this.mail.attachments.add(...files)
    this.mail.changed()
  }

  private show(image: { dataUrl: string; filename: string }): void {
    this.mail.body.insertImage(image.dataUrl, image.filename)
  }
}
