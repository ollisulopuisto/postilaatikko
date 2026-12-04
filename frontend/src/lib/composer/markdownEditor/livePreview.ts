// Obsidian-style live preview for the Markdown composer (owner 2026-12-05):
// Markdown renders as you write, and a construct's markers (**, #, [](), >)
// show again only while the cursor or selection touches it. The document
// stays plain Markdown text; only the view changes.
import { EditorSelection, EditorState, type Extension, type Range } from '@codemirror/state'
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate } from '@codemirror/view'
import { ensureSyntaxTree, syntaxTree } from '@codemirror/language'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import type { SyntaxNode } from '@lezer/common'

export interface Preview {
  hidden: [number, number][]
  marks: { from: number; to: number; class: string }[]
  lines: { pos: number; class: string }[]
}

const INLINE: Record<string, { cls: string; mark: string }> = {
  StrongEmphasis: { cls: 'cm-md-strong', mark: 'EmphasisMark' },
  Emphasis: { cls: 'cm-md-em', mark: 'EmphasisMark' },
  Strikethrough: { cls: 'cm-md-strike', mark: 'StrikethroughMark' },
  InlineCode: { cls: 'cm-md-code', mark: 'CodeMark' },
}

export const markdownSupport = (): Extension => markdown({ base: markdownLanguage })

// An editor state with the Markdown parser, for tests and the editor.
export function stateFor(doc: string, anchor = 0, head = anchor): EditorState {
  const state = EditorState.create({ doc, selection: EditorSelection.single(anchor, head), extensions: [markdownSupport()] })
  ensureSyntaxTree(state, state.doc.length, 5000)
  return state
}

function touches(state: EditorState, from: number, to: number): boolean {
  return state.selection.ranges.some(r => r.from <= to && r.to >= from)
}

function lineTouched(state: EditorState, pos: number): boolean {
  const line = state.doc.lineAt(pos)
  return touches(state, line.from, line.to)
}

function children(node: SyntaxNode, name: string): SyntaxNode[] {
  const found: SyntaxNode[] = []
  for (let child = node.firstChild; child; child = child.nextSibling) if (child.name === name) found.push(child)
  return found
}

// Which markers to hide and how to style the rest, for the current selection.
export function previewFor(state: EditorState, from = 0, to = state.doc.length): Preview {
  const preview: Preview = { hidden: [], marks: [], lines: [] }
  const tree = ensureSyntaxTree(state, to, 200) ?? syntaxTree(state)
  tree.iterate({
    from,
    to,
    enter: ref => {
      const node = ref.node
      const inline = INLINE[node.name]
      if (inline) {
        preview.marks.push({ from: node.from, to: node.to, class: inline.cls })
        if (!touches(state, node.from, node.to)) {
          for (const mark of children(node, inline.mark)) preview.hidden.push([mark.from, mark.to])
        }
        return
      }
      const heading = /^ATXHeading(\d)$/.exec(node.name)
      if (heading) {
        preview.lines.push({ pos: state.doc.lineAt(node.from).from, class: `cm-md-h${heading[1]}` })
        const mark = children(node, 'HeaderMark')[0]
        if (mark && !lineTouched(state, node.from)) {
          const end = state.doc.sliceString(mark.to, mark.to + 1) === ' ' ? mark.to + 1 : mark.to
          preview.hidden.push([mark.from, end])
        }
        return
      }
      if (node.name === 'Link') {
        const marks = children(node, 'LinkMark')
        if (marks.length >= 2) {
          preview.marks.push({ from: marks[0].to, to: marks[1].from, class: 'cm-md-link' })
          if (!touches(state, node.from, node.to)) {
            preview.hidden.push([marks[0].from, marks[0].to])
            preview.hidden.push([marks[1].from, node.to])
          }
        }
        return false
      }
      if (node.name === 'Blockquote') {
        for (let pos = node.from; pos <= node.to; ) {
          const line = state.doc.lineAt(pos)
          preview.lines.push({ pos: line.from, class: 'cm-md-quote' })
          pos = line.to + 1
        }
        return
      }
      if (node.name === 'QuoteMark') {
        if (!lineTouched(state, node.from)) {
          const end = state.doc.sliceString(node.to, node.to + 1) === ' ' ? node.to + 1 : node.to
          preview.hidden.push([node.from, end])
        }
        return
      }
      if (node.name === 'ListMark') {
        preview.marks.push({ from: node.from, to: node.to, class: 'cm-md-list-mark' })
      }
    },
  })
  preview.hidden.sort((a, b) => a[0] - b[0])
  preview.marks.sort((a, b) => a.from - b.from || a.to - b.to)
  preview.lines.sort((a, b) => a.pos - b.pos)
  return preview
}

function decorations(view: EditorView): DecorationSet {
  const ranges: Range<Decoration>[] = []
  for (const { from, to } of view.visibleRanges) {
    const preview = previewFor(view.state, from, to)
    for (const line of preview.lines) ranges.push(Decoration.line({ class: line.class }).range(line.pos))
    for (const mark of preview.marks) if (mark.to > mark.from) ranges.push(Decoration.mark({ class: mark.class }).range(mark.from, mark.to))
    for (const [a, b] of preview.hidden) if (b > a) ranges.push(Decoration.replace({}).range(a, b))
  }
  return Decoration.set(ranges, true)
}

// The live preview: on in "rendered" mode, off in "source" mode.
export const livePreview = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet
    constructor(view: EditorView) {
      this.decorations = decorations(view)
    }
    update(update: ViewUpdate) {
      if (update.docChanged || update.selectionSet || update.viewportChanged) this.decorations = decorations(update.view)
    }
  },
  { decorations: v => v.decorations },
)
