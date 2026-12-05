// Punakynä underlines in the composer: spelling (red), grammar (blue) and style
// tips (dotted). Each paragraph is checked as a whole, debounced while typing,
// cached by its text; quoted text (blockquotes) is never checked. Right-click
// opens the shared suggestion menu with Punakynä's replacements and message.
// Paragraphs that Punakynä treats as Finnish are marked, so the built-in
// checker does not underline the same words with a non-Finnish dictionary.
import { Extension } from '@tiptap/core'
import { Plugin, PluginKey, TextSelection } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import type { EditorView } from '@tiptap/pm/view'
import type { Node as PMNode } from '@tiptap/pm/model'
import { proofreader } from './client'
import { codePointToUtf16, isFinnishParagraph, spacesToAbsorb, usableSuggestions, type ProofSuggestion } from './logic'
import { spellMenu } from '$lib/spellcheck/menu.svelte'
import { addCustomWord } from '$lib/spellcheck/settings'
import { getSpellcheckCustomWords } from '$lib/stores/settings.svelte'

export const proofreadKey = new PluginKey<DecorationSet>('proofread')

const ignored = new WeakMap<EditorView, Set<string>>()
function ignoredFor(view: EditorView): Set<string> {
  let set = ignored.get(view)
  if (!set) ignored.set(view, (set = new Set()))
  return set
}

type Block = { text: string; positions: number[]; from: number; to: number }

// Text of each checkable paragraph, with the document position of every UTF-16
// unit. Inline leaves (hard breaks, images) become a space so offsets line up.
function collectBlocks(doc: PMNode): Block[] {
  const blocks: Block[] = []
  doc.descendants((node, pos) => {
    if (node.type.name === 'blockquote') return false
    if (!node.isTextblock) return true
    let text = ''
    const positions: number[] = []
    node.forEach((child, offset) => {
      const at = pos + 1 + offset
      if (child.isText && child.text) {
        for (let i = 0; i < child.text.length; i++) positions.push(at + i)
        text += child.text
      } else {
        positions.push(at)
        text += ' '
      }
    })
    if (/\p{L}/u.test(text)) blocks.push({ text, positions, from: pos, to: pos + node.nodeSize })
    return false
  })
  return blocks
}

const CLASS: Record<string, string> = { spelling: 'proofread-spelling', grammar: 'proofread-grammar', style: 'proofread-style' }

function decorationsFor(view: EditorView, block: Block, suggestions: ProofSuggestion[]): Decoration[] {
  const skip = new Set([...getSpellcheckCustomWords(), ...ignoredFor(view)])
  const toUnits = codePointToUtf16(block.text)
  const decorations: Decoration[] = []
  const usable = usableSuggestions(block.text, suggestions, skip)
  // Mark Finnish paragraphs so the built-in checker leaves them to Punakynä.
  if (isFinnishParagraph(block.text, suggestions)) decorations.push(Decoration.node(block.from, block.to, {}, { proofreadFinnish: true }))
  for (const s of usable) {
    const start = toUnits(s.start)
    const end = toUnits(s.end)
    if (end <= start || end > block.positions.length) continue
    const from = block.positions[start]
    const to = block.positions[end - 1] + 1
    decorations.push(Decoration.inline(from, to, { class: CLASS[s.category] ?? CLASS.style, title: s.message }, { suggestion: s }))
  }
  return decorations
}

function render(view: EditorView): void {
  const decorations = collectBlocks(view.state.doc).flatMap(block => {
    const cached = proofreader.cached(block.text)
    return cached ? decorationsFor(view, block, cached) : []
  })
  view.dispatch(view.state.tr.setMeta(proofreadKey, DecorationSet.create(view.state.doc, decorations)))
}

async function runCheck(view: EditorView): Promise<void> {
  if (!(await proofreader.available())) return
  const texts = [...new Set(collectBlocks(view.state.doc).map(block => block.text))]
  for (const text of texts) {
    if (proofreader.cached(text)) continue
    await proofreader.check(text)
    if (view.isDestroyed) return
  }
  if (!view.isDestroyed) render(view)
}

// Whether a document position lies in a paragraph Punakynä treats as Finnish.
export function inFinnishParagraph(view: EditorView, pos: number): boolean {
  return (proofreadKey.getState(view.state)?.find(pos, pos) ?? []).some(d => d.spec.proofreadFinnish)
}

function suggestionAt(view: EditorView, pos: number): { from: number; to: number; suggestion: ProofSuggestion } | null {
  const found = (proofreadKey.getState(view.state)?.find(pos, pos) ?? []).find(d => d.spec.suggestion)
  return found ? { from: found.from, to: found.to, suggestion: found.spec.suggestion as ProofSuggestion } : null
}

function openMenu(view: EditorView, hit: { from: number; to: number; suggestion: ProofSuggestion }, x: number, y: number): void {
  const word = view.state.doc.textBetween(hit.from, hit.to)
  const returnPos = view.state.selection.head
  const restore = () => {
    view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, Math.min(returnPos, view.state.doc.content.size))))
    view.focus()
    render(view)
  }
  spellMenu.open({
    keyboard: false,
    x,
    y,
    word,
    message: hit.suggestion.message,
    canAdd: hit.suggestion.category === 'spelling',
    suggestions: hit.suggestion.replacements ?? [],
    onReplace: replacement => {
      const lineStart = view.state.doc.resolve(hit.from).start()
      const from = hit.from - spacesToAbsorb(view.state.doc.textBetween(lineStart, hit.from, '\n'), replacement)
      const tr = view.state.tr.insertText(replacement, from, hit.to)
      tr.setSelection(TextSelection.create(tr.doc, tr.mapping.map(returnPos)))
      view.dispatch(tr)
      view.focus()
    },
    onAdd: () => { addCustomWord(word); restore() },
    onIgnore: () => { ignoredFor(view).add(word); restore() },
  })
}

const DEBOUNCE_MS = 700

export const Proofread = Extension.create({
  name: 'proofread',
  addProseMirrorPlugins() {
    return [
      new Plugin<DecorationSet>({
        key: proofreadKey,
        state: {
          init: () => DecorationSet.empty,
          apply(tr, old) {
            const meta = tr.getMeta(proofreadKey) as DecorationSet | undefined
            return meta ?? old.map(tr.mapping, tr.doc)
          },
        },
        props: {
          decorations(state) {
            return proofreadKey.getState(state)
          },
          handleDOMEvents: {
            contextmenu(view, event) {
              const at = view.posAtCoords({ left: event.clientX, top: event.clientY })
              const hit = at ? suggestionAt(view, at.pos) : null
              if (!hit) return false
              event.preventDefault()
              openMenu(view, hit, event.clientX, event.clientY)
              return true
            },
          },
        },
        view(editorView) {
          let timer: ReturnType<typeof setTimeout> | null = null
          const schedule = () => {
            if (timer) clearTimeout(timer)
            timer = setTimeout(() => void runCheck(editorView), DEBOUNCE_MS)
          }
          schedule()
          return {
            update(view, prev) {
              if (!view.state.doc.eq(prev.doc)) schedule()
            },
            destroy() {
              if (timer) clearTimeout(timer)
            },
          }
        },
      }),
    ]
  },
})
