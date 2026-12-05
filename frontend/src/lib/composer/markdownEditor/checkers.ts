// Spellcheck and Punakynä in the Markdown composer (phase 2). Paragraphs are
// checked with Markdown syntax masked (masking.ts), debounced while typing.
// Punakynä underlines Finnish paragraphs (spelling red, grammar blue, style
// dotted); the built-in checker takes the rest. Right-click opens the shared
// suggestion menu; "Add to dictionary" and "Ignore" are shared with the rich
// editor.
import { StateEffect, StateField, type Range } from '@codemirror/state'
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate } from '@codemirror/view'
import { maskedParagraphs } from './masking'
import { proofreader } from '$lib/proofread/client'
import { codePointToUtf16, isFinnishParagraph, spacesToAbsorb, usableSuggestions, type ProofSuggestion } from '$lib/proofread/logic'
import { spellcheck } from '$lib/spellcheck/client'
import { spellMenu } from '$lib/spellcheck/menu.svelte'
import { addCustomWord } from '$lib/spellcheck/settings'
import { getSpellcheckCustomWords } from '$lib/stores/settings.svelte'

type Spec = { suggestion?: ProofSuggestion; spell?: string }

const setChecks = StateEffect.define<DecorationSet>()

const checks = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(value, tr) {
    for (const effect of tr.effects) if (effect.is(setChecks)) return effect.value
    return value.map(tr.changes)
  },
  provide: field => EditorView.decorations.from(field),
})

const ignored = new WeakMap<EditorView, Set<string>>()
function ignoredFor(view: EditorView): Set<string> {
  let set = ignored.get(view)
  if (!set) ignored.set(view, (set = new Set()))
  return set
}

// Latin-script words, as the built-in checker's dictionaries are Latin.
const WORD_RE = /[\p{Script=Latin}][\p{Script=Latin}\p{M}'’]*/gu
const CLASS: Record<string, string> = { spelling: 'proofread-spelling', grammar: 'proofread-grammar', style: 'proofread-style' }

async function run(view: EditorView): Promise<void> {
  const doc = view.state.doc
  const text = doc.toString()
  const paragraphs = maskedParagraphs(text).filter(p => /\p{L}/u.test(p.text))
  const skip = new Set([...getSpellcheckCustomWords(), ...ignoredFor(view)])
  const ranges: Range<Decoration>[] = []
  const notFinnish: typeof paragraphs = []

  const punakyna = await proofreader.available()
  for (const p of paragraphs) {
    if (!punakyna) {
      notFinnish.push(p)
      continue
    }
    const suggestions = await proofreader.check(p.text)
    if (!isFinnishParagraph(p.text, suggestions)) {
      notFinnish.push(p)
      // Grammar and style hits still apply; spelling goes to the built-in checker.
    }
    const toUnits = codePointToUtf16(p.text)
    for (const s of usableSuggestions(p.text, suggestions, skip)) {
      const from = p.from + toUnits(s.start)
      const to = p.from + toUnits(s.end)
      if (to > from) ranges.push(Decoration.mark({ class: CLASS[s.category] ?? CLASS.style, attributes: { title: s.message }, suggestion: s }).range(from, to))
    }
  }

  if (spellcheck.isActive && notFinnish.length) {
    const hits: { word: string; from: number; to: number }[] = []
    for (const p of notFinnish) {
      for (const m of p.text.matchAll(WORD_RE)) {
        const word = m[0]
        if (word.length < 2 || /\d/.test(word) || skip.has(word)) continue
        hits.push({ word, from: p.from + (m.index ?? 0), to: p.from + (m.index ?? 0) + word.length })
      }
    }
    const bad = await spellcheck.check([...new Set(hits.map(h => h.word))])
    for (const h of hits) {
      if (bad.has(h.word)) ranges.push(Decoration.mark({ class: 'spellcheck-error', spell: h.word }).range(h.from, h.to))
    }
  }

  // Drop the result if the text changed meanwhile; the next run replaces it.
  if (view.state.doc !== doc) return
  view.dispatch({ effects: setChecks.of(Decoration.set(ranges, true)) })
}

function hitAt(view: EditorView, pos: number): { from: number; to: number; spec: Spec } | null {
  let found: { from: number; to: number; spec: Spec } | null = null
  view.state.field(checks).between(pos, pos, (from, to, deco) => {
    const spec = deco.spec as Spec
    if (spec.suggestion || spec.spell) found = { from, to, spec }
  })
  return found
}

function openMenu(view: EditorView, hit: { from: number; to: number; spec: Spec }, x: number, y: number, rerun: () => void): void {
  const word = view.state.sliceDoc(hit.from, hit.to)
  const replace = (replacement: string) => {
    const line = view.state.doc.lineAt(hit.from)
    const from = hit.from - spacesToAbsorb(view.state.sliceDoc(line.from, hit.from), replacement)
    view.dispatch({ changes: { from, to: hit.to, insert: replacement } })
    view.focus()
  }
  const common = {
    keyboard: false,
    x,
    y,
    word,
    onReplace: replace,
    onAdd: () => { addCustomWord(word); view.focus(); rerun() },
    onIgnore: () => { ignoredFor(view).add(word); view.focus(); rerun() },
  }
  if (hit.spec.suggestion) {
    const s = hit.spec.suggestion
    spellMenu.open({ ...common, message: s.message, canAdd: s.category === 'spelling', suggestions: s.replacements ?? [] })
    return
  }
  void spellcheck.suggest(word).then(suggestions => spellMenu.open({ ...common, suggestions }))
}

const DEBOUNCE_MS = 600

const runner = ViewPlugin.fromClass(
  class {
    timer: ReturnType<typeof setTimeout> | null = null
    offReady: () => void
    constructor(readonly view: EditorView) {
      this.offReady = spellcheck.onReady(() => this.schedule())
      this.schedule()
    }
    schedule() {
      if (this.timer) clearTimeout(this.timer)
      this.timer = setTimeout(() => void run(this.view), DEBOUNCE_MS)
    }
    update(update: ViewUpdate) {
      if (update.docChanged) this.schedule()
    }
    destroy() {
      if (this.timer) clearTimeout(this.timer)
      this.offReady()
    }
  },
  {
    eventHandlers: {
      contextmenu(event, view) {
        const pos = view.posAtCoords({ x: event.clientX, y: event.clientY })
        const hit = pos == null ? null : hitAt(view, pos)
        if (!hit) return false
        event.preventDefault()
        openMenu(view, hit, event.clientX, event.clientY, () => this.schedule())
        return true
      },
    },
  },
)

export const markdownCheckers = [checks, runner]
