import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, type Page } from '@playwright/test'

// Case L (docs/qa/README.md): a translation key is never shown raw. i18next
// renders the key itself when a message is missing, so the detector looks for
// `<area>.<segment>…` where <area> is one of the catalog files of either app
// (keys are `<area>.<screen>.<element>`, UIX-018 / UIX-117), plus an ICU
// placeholder left unformatted (`{count}`, `{count, plural, …}`).

const LOCALES = ['../../../console/src/i18n/locales/en', '../../../identity/src/i18n/locales/en']

const AREAS = [
  ...new Set(
    LOCALES.flatMap((dir) =>
      readdirSync(fileURLToPath(new URL(dir, import.meta.url)))
        .filter((f) => f.endsWith('.json'))
        .map((f) => f.slice(0, -'.json'.length)),
    ),
  ),
]

const RAW_KEY = new RegExp(`(?<![\\w@/.-])(?:${AREAS.join('|')})(?:\\.[A-Za-z][\\w-]*)+(?![\\w@/-])`, 'g')
const RAW_ICU = /\{[a-z][A-Za-z]*(?:, ?(?:plural|select|selectordinal|number|date|time)[^}]*)?\}/g

/** Every string a person can read or hear on the page right now. */
async function visibleCopy(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = [document.title]
    // User data shown verbatim (JSON metadata, inputs) is not product copy.
    const skip = 'pre, code, textarea, input, [contenteditable="true"]'
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const parent = node.parentElement
      if (!parent || parent.closest(skip)) continue
      const style = getComputedStyle(parent)
      if (style.display === 'none' || style.visibility === 'hidden') continue
      const text = node.textContent?.trim()
      if (text) out.push(text)
    }
    for (const el of Array.from(document.querySelectorAll('[aria-label], [placeholder], [title], [alt], [aria-description]'))) {
      for (const attr of ['aria-label', 'placeholder', 'title', 'alt', 'aria-description']) {
        const value = el.getAttribute(attr)
        if (value) out.push(value)
      }
    }
    return out
  })
}

/** The raw keys and unformatted ICU placeholders in `texts`. */
export function findRawCopy(texts: string[]): string[] {
  const found = new Set<string>()
  for (const text of texts) {
    for (const m of text.matchAll(RAW_KEY)) found.add(m[0])
    for (const m of text.matchAll(RAW_ICU)) found.add(m[0])
  }
  return [...found]
}

/** Fails when the page shows a translation key or an unformatted ICU placeholder. */
export async function expectNoRawTranslationKeys(page: Page, label: string): Promise<void> {
  expect(findRawCopy(await visibleCopy(page)), `raw translation keys on ${label}`).toEqual([])
}
