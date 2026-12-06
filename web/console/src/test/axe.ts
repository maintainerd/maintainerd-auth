import axe from 'axe-core'

/**
 * Serious and critical axe violations in a rendered container (UIX-017, UIX-118).
 * jsdom has no layout or canvas, so colour contrast is checked by the
 * design-system contrast tests instead, and page-region rules do not apply to
 * a component rendered on its own.
 */
export async function seriousA11yViolations(container: Element): Promise<string[]> {
  const results = await axe.run(container, {
    resultTypes: ['violations'],
    rules: {
      'color-contrast': { enabled: false },
      region: { enabled: false },
    },
  })
  return results.violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(' ')).join(', ')})`)
}
