/** Makes a long table as high as the whole rows that fit in `limit` pixels, so
 *  that no row is cut in half; the rest is reached by scrolling (scroll-snap). */
export function wholeRows(table: HTMLElement, limit = 148) {
  const fit = () => {
    const top = table.getBoundingClientRect().top + table.clientTop - table.scrollTop
    let height = 0
    for (const row of table.children) {
      const bottom = row.getBoundingClientRect().bottom - top
      if (height && bottom > limit) break
      height = bottom
    }
    const borders = table.offsetHeight - table.clientHeight
    table.style.maxHeight = height ? `${height + borders}px` : ''
  }
  const sizes = new ResizeObserver(fit)
  const watch = () => { sizes.disconnect(); for (const row of table.children) sizes.observe(row); fit() }
  const rows = new MutationObserver(watch)
  rows.observe(table, { childList: true })
  watch()
  return { destroy() { sizes.disconnect(); rows.disconnect() } }
}
