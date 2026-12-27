import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

// The axe scan of case K (docs/qa/README.md): WCAG 2.1 A and AA rules on what
// is on screen now. Run it after the state under test is visible (a dialog
// open, errors shown), since axe only sees the rendered DOM.

export const WCAG_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']

export interface A11yOptions {
  /** Limit the scan to this selector (e.g. '[role="dialog"]'). */
  include?: string
  /** Leave these selectors out (third-party widgets the product does not own). */
  exclude?: string[]
  /** Rule ids to skip; each needs a ticket id in `reason`. */
  disableRules?: string[]
  reason?: string
}

/**
 * Resolves once every finite CSS/Web animation on the page has finished: a
 * dialog's enter and a menu's exit transition, and the focus hand-offs that
 * run when they end. Spinners (infinite) are ignored.
 */
export async function settleAnimations(page: Page): Promise<void> {
  // A toast starts its enter transition a frame after it mounts, so settle across a frame until none is left.
  await page.evaluate(async () => {
    for (let i = 0; i < 10; i++) {
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
      const running = document
        .getAnimations()
        .filter((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity)
      if (running.length === 0) return
      await Promise.all(running.map((a) => a.finished.catch(() => undefined)))
    }
  })
}

/** Scans the page and fails with one line per violation; the full axe result is attached. */
export async function expectAccessible(page: Page, label: string, opts: A11yOptions = {}): Promise<void> {
  if (opts.disableRules?.length && !opts.reason) throw new Error('disableRules needs a reason naming the ticket')
  // A dialog or menu fading in has partial opacity, which axe reads as low
  // contrast: scan once every finite animation has finished.
  await settleAnimations(page)
  let builder = new AxeBuilder({ page }).withTags(WCAG_TAGS)
  if (opts.include) builder = builder.include(opts.include)
  for (const selector of opts.exclude ?? []) builder = builder.exclude(selector)
  if (opts.disableRules?.length) builder = builder.disableRules(opts.disableRules)
  const result = await builder.analyze()
  await test.info().attach(`axe: ${label}`, { body: JSON.stringify(result.violations, null, 2), contentType: 'application/json' })
  const lines = result.violations.map(
    (v) => `${v.id} (${v.impact}): ${v.help} — ${v.nodes.length} node(s): ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ')}`,
  )
  // Text in exactly the colour of its background: axe files it as "incomplete",
  // so a scan passed on buttons nobody could read (UIX-328).
  for (const node of result.incomplete.filter((v) => v.id === 'color-contrast').flatMap((v) => v.nodes)) {
    if (node.any.some((c) => (c.data as { messageKey?: string } | null)?.messageKey === 'equalRatio')) {
      lines.push(`color-contrast: text in the colour of its background: ${node.target.join(' ')}`)
    }
  }
  expect(lines, `axe violations on ${label}`).toEqual([])
}
