import type { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { plainTextToHtml } from './composerUtils'
import { plainTextOf } from './heldImages'

const FORWARD_SEPARATOR = '---------- Forwarded message ----------'

/** The text before the first of these places, or all of it when there is none. */
function before(text: string, ...places: number[]): string {
  const found = places.filter(place => place > -1)
  return found.length > 0 ? text.substring(0, Math.min(...found)) : text
}

/**
 * The text being written, whichever editor shows it: the Markdown composer keeps
 * its source here, the HTML composer keeps it in its editor.
 */
export class ComposerBody {
  /** The Markdown source; empty in the HTML composer. */
  markdown = $state('')
  /** The Markdown editor on screen. */
  markdownRef = $state<{ focus: () => void; insertText: (text: string) => void } | null>(null)
  /** The HTML editor. The Markdown composer has one too, out of sight. */
  editor = $state<Editor | null>(null)

  constructor(readonly isMarkdown: boolean) {}

  /** Whether there is an editor to put text into. */
  get isReady(): boolean {
    return this.isMarkdown || !!this.editor
  }

  get html(): string {
    return this.editor?.getHTML() || ''
  }

  /** The text in the form it is edited in: Markdown or HTML. */
  get source(): string {
    return this.isMarkdown ? this.markdown : this.html
  }

  /** The text as the text part of the mail has it. */
  get text(): string {
    return this.isMarkdown ? this.markdown : (this.editor?.getText() || '')
  }

  /** Only the user's own text, without the quoted or forwarded mail. */
  get writtenText(): string {
    const { source } = this
    if (this.isMarkdown) {
      // Reply: citation line ending in "wrote:". Forward: separator line.
      return before(source, source.search(/^.*wrote:\s*$/m), source.indexOf(FORWARD_SEPARATOR))
    }
    return plainTextOf(before(source, source.indexOf('<blockquote'), source.indexOf(FORWARD_SEPARATOR)))
  }

  /** The state undo comes back to. */
  get snapshot(): { html: unknown; plain: string | null } {
    return this.isMarkdown ? { html: null, plain: this.markdown } : { html: this.editor?.getJSON() ?? null, plain: null }
  }

  /** Put another version of the text in the HTML editor. The cursor stays where the writer had it. */
  replaceHtml(html: string): void {
    const { editor } = this
    if (!editor) return
    const { doc: old, selection } = editor.state
    editor.chain().setContent(html).command(({ tr }) => {
      const start = old.content.findDiffStart(tr.doc.content)
      const end = old.content.findDiffEnd(tr.doc.content)
      let move = (at: number) => at
      if (start !== null && end) {
        // Text that is the same on both sides of the change is counted once.
        const overlap = Math.max(0, start - Math.min(end.a, end.b))
        move = at => at <= start ? at : at >= end.a + overlap ? at + end.b - end.a : start
      }
      tr.setSelection(TextSelection.between(tr.doc.resolve(move(selection.anchor)), tr.doc.resolve(move(selection.head))))
      return true
    }).run()
  }

  /** Insert text at the cursor. */
  insertText(text: string): void {
    if (this.isMarkdown) {
      this.markdownRef?.insertText(text)
      return
    }
    this.editor?.chain().focus().insertContent(plainTextToHtml(text)).run()
  }

  insertImage(src: string, alt: string): void {
    this.editor?.chain().focus().setImage({ src, alt }).run()
  }

  /** The cursor at the top, above the quoted mail. */
  focusStart(): void {
    if (this.isMarkdown) {
      this.markdownRef?.focus()
      return
    }
    this.editor?.commands.focus('start')
  }
}
