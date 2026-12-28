/**
 * Focus the page's main heading and title the document after it (UIX-112).
 * Used on route changes and on in-page step changes (password → MFA →
 * new password). `focus` is false on the first page, which only gets its title.
 * Returns false when no heading is rendered yet.
 */
export function focusPageHeading(siteName?: string, focus = true): boolean {
  const heading = document.querySelector<HTMLElement>('main h1, h1')
  if (!heading) return false
  const text = heading.textContent?.trim()
  if (text) document.title = siteName ? `${text} – ${siteName}` : text
  if (!focus) return true
  if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1')
  // Focus is moved for whoever hears the page; a heading is no control, so it
  // shows no focus ring (UIX-332).
  heading.style.outline = 'none'
  heading.focus()
  return true
}
