import type { InlineImage } from './composeMessage'

type Picture = Pick<InlineImage, 'dataUrl' | 'contentType' | 'data'>

/** The picture in a base64 data URL, or null for anything else. */
export function pictureFrom(dataUrl: string): Picture | null {
  const match = dataUrl.match(/^data:([^;]+);base64,(.+)$/)
  return match && { dataUrl, contentType: match[1], data: match[2] }
}

/** A picture on screen as PNG, or null while it is not there to be read. */
function drawn(img: HTMLImageElement): Picture | null {
  if (!img.complete || img.naturalWidth === 0) return null
  try {
    const canvas = document.createElement('canvas')
    canvas.width = img.naturalWidth
    canvas.height = img.naturalHeight
    const ctx = canvas.getContext('2d')
    if (!ctx) return null
    ctx.drawImage(img, 0, 0)
    return pictureFrom(canvas.toDataURL('image/png'))
  } catch {
    return null
  }
}

/**
 * The pictures inside the text. The editor shows them as data URLs; in the mail
 * each is one attachment that the text refers to by its Content-ID.
 */
export class InlineImages {
  list: InlineImage[] = []
  /** For unique Content-IDs, and names for pictures without one. */
  private count = 0

  /** The pictures of a mail that is opened. */
  open(images: InlineImage[]): void {
    this.list = [...this.list, ...images]
    this.count = Math.max(this.count, this.list.length)
  }

  /** The same picture twice is one attachment: answers the one that is there. */
  add(picture: Picture, filename = '', unnamed = 'image'): InlineImage {
    const existing = this.list.find(image => image.dataUrl === picture.dataUrl)
    if (existing) return existing
    this.count++
    const image = {
      cid: `image${this.count}-${Date.now()}@aerion`,
      ...picture,
      filename: filename || `${unnamed}${this.count}.${picture.contentType.split('/')[1] || 'png'}`,
    }
    this.list = [...this.list, image]
    return image
  }

  /**
   * Take in the pictures the editor shows but nobody added, such as those that
   * came with pasted text. WebKitGTK doesn't expose pasted screenshots via
   * clipboardData, so the editor has them with a webkit-fake-url:// src; those
   * are read off the screen. Answers the text with data URLs in their place.
   */
  collect(html: string, shown: Iterable<HTMLImageElement>): string {
    let result = html
    for (const img of shown) {
      const src = img.getAttribute('src') || ''
      // Skip cid:, http(s):, and blocked remote images
      if (src.startsWith('cid:') || src.startsWith('http://') || src.startsWith('https://')) continue
      if (img.hasAttribute('data-original-src')) continue

      const picture = src.startsWith('data:') ? pictureFrom(src) : drawn(img)
      if (!picture) continue
      this.add(picture, '', 'pasted-image')
      if (picture.dataUrl !== src) result = result.replaceAll(src, picture.dataUrl)
    }
    return result
  }

  /** The text as it is sent: each data URL replaced by the picture's Content-ID. */
  toContentIds(html: string): string {
    return this.list.reduce((result, image) => result.replaceAll(image.dataUrl, `cid:${image.cid}`), html)
  }
}
