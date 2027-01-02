<script lang="ts">
  // The Markdown composer (owner 2026-12-05): CodeMirror 6 with an
  // Obsidian-style live preview. mode 'live' renders Markdown and shows a
  // construct's markers only at the cursor; 'source' shows the plain Markdown.
  import { onDestroy, onMount } from 'svelte'
  import { Compartment, EditorState } from '@codemirror/state'
  import { EditorView, keymap, placeholder as placeholderExt } from '@codemirror/view'
  import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
  import { livePreview, markdownSupport } from './livePreview'
  import { markdownCheckers } from './checkers'

  interface Props {
    value: string
    mode?: 'live' | 'source'
    placeholder?: string
    onInput?: () => void
  }

  let { value = $bindable(''), mode = 'live', placeholder = '', onInput }: Props = $props()

  let host: HTMLDivElement
  let view: EditorView | null = null
  const preview = new Compartment()

  // ⌘B / ⌘I wrap the selection in Markdown markers (or remove them), as in
  // Obsidian; with no selection they insert a pair and put the cursor inside.
  function wrap(marker: string) {
    return (target: EditorView) => {
      const { from, to } = target.state.selection.main
      const doc = target.state.doc
      const before = doc.sliceString(Math.max(0, from - marker.length), from)
      const after = doc.sliceString(to, to + marker.length)
      if (before === marker && after === marker) {
        target.dispatch({ changes: [{ from: from - marker.length, to: from }, { from: to, to: to + marker.length }], selection: { anchor: from - marker.length, head: to - marker.length } })
        return true
      }
      target.dispatch({ changes: [{ from, insert: marker }, { from: to, insert: marker }], selection: { anchor: from + marker.length, head: to + marker.length } })
      return true
    }
  }
  const previewFor = (m: 'live' | 'source') => (m === 'live' ? livePreview : [])

  onMount(() => {
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: value,
        extensions: [
          markdownSupport(),
          preview.of(previewFor(mode)),
          markdownCheckers,
          history(),
          // ⌘Enter sends the mail (the composer does that); the default is a blank line.
          keymap.of([{ key: 'Mod-Enter', run: () => true }, { key: 'Mod-b', run: wrap('**') }, { key: 'Mod-i', run: wrap('*') }, ...defaultKeymap, ...historyKeymap]),
          EditorView.lineWrapping,
          placeholderExt(placeholder),
          EditorView.contentAttributes.of({ 'aria-label': placeholder, spellcheck: 'false' }),
          EditorView.updateListener.of(update => {
            if (!update.docChanged) return
            value = update.state.doc.toString()
            onInput?.()
          }),
        ],
      }),
    })
  })

  onDestroy(() => view?.destroy())

  // The composer sets the body (signatures, templates, quotes) by assigning
  // value; mirror that into the editor without disturbing user edits. Only the
  // part that differs is replaced, so that the cursor stays where it was.
  $effect(() => {
    const next = value
    const old = view?.state.doc.toString()
    if (!view || old === undefined || old === next) return
    const shorter = Math.min(old.length, next.length)
    let from = 0, same = 0
    while (from < shorter && old[from] === next[from]) from++
    while (same < shorter - from && old[old.length - 1 - same] === next[next.length - 1 - same]) same++
    view.dispatch({ changes: { from, to: old.length - same, insert: next.slice(from, next.length - same) } })
  })

  $effect(() => {
    const m = mode
    view?.dispatch({ effects: preview.reconfigure(previewFor(m)) })
  })

  export function focus() {
    view?.focus()
  }

  export function insertText(text: string) {
    if (!view) return
    const { from, to } = view.state.selection.main
    view.dispatch({ changes: { from, to, insert: text }, selection: { anchor: from + text.length } })
    view.focus()
  }
</script>

<div bind:this={host} class="markdown-editor h-full" data-markdown-editor data-mode={mode}></div>

<style>
  .markdown-editor :global(.cm-editor) {
    height: 100%;
    font-size: 14px;
    background: transparent;
  }
  .markdown-editor :global(.cm-editor.cm-focused) {
    outline: none;
  }
  .markdown-editor :global(.cm-content) {
    padding: 12px 16px;
    font-family: inherit;
    caret-color: currentColor;
  }
  .markdown-editor :global(.cm-scroller) {
    font-family: inherit;
    line-height: 1.6;
  }
  .markdown-editor :global(.cm-md-h1) { font-size: 1.6em; font-weight: 700; }
  .markdown-editor :global(.cm-md-h2) { font-size: 1.35em; font-weight: 700; }
  .markdown-editor :global(.cm-md-h3) { font-size: 1.15em; font-weight: 600; }
  .markdown-editor :global(.cm-md-h4),
  .markdown-editor :global(.cm-md-h5),
  .markdown-editor :global(.cm-md-h6) { font-weight: 600; }
  .markdown-editor :global(.cm-md-strong) { font-weight: 700; }
  .markdown-editor :global(.cm-md-em) { font-style: italic; }
  .markdown-editor :global(.cm-md-strike) { text-decoration: line-through; }
  .markdown-editor :global(.cm-md-code) {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.92em;
    background: var(--muted);
    border-radius: 4px;
    padding: 0 3px;
  }
  .markdown-editor :global(.cm-md-link) { color: var(--accent-text); text-decoration: underline; }
  .markdown-editor :global(.cm-md-quote) {
    border-left: 3px solid var(--border);
    padding-left: 10px;
    color: var(--muted-foreground);
  }
  .markdown-editor :global(.cm-md-list-mark) { color: var(--muted-foreground); }
  .markdown-editor[data-mode='source'] :global(.cm-content) {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 13px;
  }
</style>
