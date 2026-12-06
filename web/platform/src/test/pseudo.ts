/**
 * Pseudo-localisation for smoke tests: every letter of every message becomes an
 * accented look-alike, so any plain ASCII letter left on screen is copy that
 * did not come from the catalog. ICU argument syntax (odd brace depth) is kept.
 */
import i18n from 'i18next'

const PLAIN = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ'
const ACCENTED = [...'áƀċđéƒĝĥíĵķĺɱńóƥɋŕšťúʋŵẋýžÁƁĊĐÉƑĜĤÍĴĶĹṀŃÓƤɊŔŠŤÚṼŴẊÝŽ']

export const PSEUDO_LOCALE = 'en-XA'

function pseudoMessage(message: string): string {
  let depth = 0
  let out = ''
  for (const char of message) {
    if (char === '{') depth += 1
    if (char === '}') depth -= 1
    const index = PLAIN.indexOf(char)
    out += depth % 2 === 0 && index >= 0 ? ACCENTED[index] : char
  }
  return out
}

function pseudoCatalog(value: unknown): unknown {
  if (typeof value === 'string') return pseudoMessage(value)
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, inner]) => [key, pseudoCatalog(inner)]))
  }
  return value
}

/** Serves `catalog` (the app's `en`) pseudo-localised, and switches to it. */
export async function switchToPseudoLocale(catalog: object): Promise<void> {
  i18n.addResourceBundle(PSEUDO_LOCALE, 'translation', pseudoCatalog(catalog), true, true)
  await i18n.changeLanguage(PSEUDO_LOCALE)
}

// The product name is a brand, not copy; it shows where a tenant has none.
const BRAND = /Maintainerd(-Auth)?/g

/** Text and labels on the page that still contain a plain ASCII letter. */
export function untranslatedText(root: HTMLElement = document.body): string[] {
  const found: string[] = []
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = node.textContent?.trim() ?? ''
    if (/[A-Za-z]/.test(text.replace(BRAND, ''))) found.push(text)
  }
  for (const element of root.querySelectorAll('[aria-label], [title], [placeholder], [alt]')) {
    for (const name of ['aria-label', 'title', 'placeholder', 'alt']) {
      const value = element.getAttribute(name)
      if (value && /[A-Za-z]/.test(value.replace(BRAND, ''))) found.push(`${name}="${value}"`)
    }
  }
  return found
}
