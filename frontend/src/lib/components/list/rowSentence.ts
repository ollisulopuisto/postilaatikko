// A mail row in one sentence, for those who do not see it and for agents
// (Selkeä, Legible without seeing): what needs the person, who and what, when,
// then the marks. A state in its resting value is not said.
export interface RowSentence {
  /** States that come first: selected, unread. */
  first: (string | false | undefined)[]
  who: string
  subject: string
  when: string
  marks: (string | false | undefined)[]
}

const said = (parts: (string | false | undefined)[]) => parts.filter((part): part is string => !!part)
const stop = (text: string) => /[.!?…]$/.test(text) ? text : `${text}.`

export function rowSentence({ first, who, subject, when, marks }: RowSentence): string {
  const kinds = said(marks).join(', ')
  const sentence = [...said(first), `${who}: ${subject}`, when, kinds && kinds[0].toLocaleUpperCase() + kinds.slice(1)]
  return said(sentence).map(stop).join(' ')
}
