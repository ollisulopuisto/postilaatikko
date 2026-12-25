// Control characters, and the marks that turn the text after them around: with
// them "report…fdp.command" is shown as "reportdnammoc.pdf".
// eslint-disable-next-line no-control-regex -- these are the ones to remove
const MISLEADING = /[\u0000-\u001f\u007f-\u009f\u2028\u2029\u202a-\u202e\u2066-\u2069]/g

/** A name from a mail, such as a file's, the way it really reads. */
export function shownName(name: string): string {
  return (name ?? '').replace(MISLEADING, '')
}
