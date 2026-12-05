// Pure helpers for Punakynä in the composer.

export interface ProofSuggestion {
  rule: string
  category: string // spelling | grammar | style
  severity: string
  start: number // Unicode code points (Python indices)
  end: number
  message: string
  replacements: string[]
}

// Punakynä reports code point offsets; the editor works in UTF-16 units.
// Returns a function from a code point offset to a UTF-16 offset.
export function codePointToUtf16(text: string): (codePoint: number) => number {
  const units: number[] = []
  let unit = 0
  for (const char of text) {
    units.push(unit)
    unit += char.length
  }
  units.push(unit)
  return (codePoint: number) => units[Math.max(0, Math.min(codePoint, units.length - 1))]
}

// When most words of a paragraph are "unknown", the paragraph is not Finnish
// (English, code, a name list): its spelling hits would underline everything,
// so they are dropped. Grammar and style hits stay.
const NOT_FINNISH_SHARE = 0.5
const MIN_WORDS = 4

export function isFinnishParagraph(text: string, suggestions: ProofSuggestion[]): boolean {
  const words = text.match(/\p{L}[\p{L}\p{M}'’-]*/gu)?.length ?? 0
  const spelling = suggestions.filter(s => s.category === 'spelling').length
  return !(words >= MIN_WORDS && spelling / words > NOT_FINNISH_SHARE)
}

export function usableSuggestions(text: string, suggestions: ProofSuggestion[], skipWords: Set<string>): ProofSuggestion[] {
  const toUnits = codePointToUtf16(text)
  const notFinnish = !isFinnishParagraph(text, suggestions)
  return suggestions.filter(s => {
    if (s.category !== 'spelling') return true
    if (notFinnish) return false
    return !skipWords.has(text.slice(toUnits(s.start), toUnits(s.end)))
  })
}

/**
 * How many spaces before a flagged range a replacement should take over.
 * Punakynä marks only the word ("koska") but suggests ", koska"; replacing
 * just the word would leave "kanssa , koska". Absorbs spaces and tabs only,
 * never a line break, and only when the fix starts with punctuation.
 */
export function spacesToAbsorb(before: string, replacement: string): number {
  if (!/^[,.;:!?)\]]/.test(replacement)) return 0
  return /[ \t]*$/.exec(before)?.[0].length ?? 0
}
