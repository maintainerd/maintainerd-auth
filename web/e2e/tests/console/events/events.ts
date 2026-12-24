import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers and seeding owned by the console Events lane (docs/qa/README.md:
// an area's helpers live in its folder, so lanes never edit shared files).

/** The top bar's ⌘K hint fails colour contrast on every console page (UIX-215). */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

export const SERVER_ERROR = { status: 500, json: { success: false, error: 'Internal server error' } } as const
export const SERVER_ERROR_TEXT = /Internal server error|went wrong|try again|Failed to/i

export const ROUTES_URL = '/events?tab=routes'
export const TYPES_URL = '/events?tab=types'
export const ROUTES_API = '/api/v1/event-routes'
export const TYPES_API = '/api/v1/event-types'
export const TENANT_TYPES_API = '/api/v1/tenant-event-types'

export interface ApiEventType {
  uuid: string
  key: string
  category: string
  description: string
}

export interface ApiRoute {
  uuid: string
  event_type_id: string
  event_type_key: string
  channel: string
  enabled: boolean
}

export interface TenantEventType {
  event_type_id: string
  event_type_key: string
  enabled: boolean
}

/**
 * The tenant has one route per event type, and specs share the tenant, so each
 * case works on an event type of its own: slot n of the catalog sorted by key.
 * Slots are listed in the case that uses them; no two cases share one, so the
 * cases run in parallel (a route is created by the case that owns the slot, and
 * a slot's leftover from an earlier attempt is removed first).
 *
 *   0-9 routes.spec.ts   10-19 errors.spec.ts   20-29 access.spec.ts   30-39 types.spec.ts
 */
export async function eventTypes(operator: Operator): Promise<ApiEventType[]> {
  const all = await operator.api<ApiEventType[]>('GET', TYPES_API)
  return [...all].sort((a, b) => a.key.localeCompare(b.key))
}

export async function listRoutes(operator: Operator): Promise<ApiRoute[]> {
  return operator.api<ApiRoute[]>('GET', ROUTES_API)
}

export async function routeFor(operator: Operator, key: string): Promise<ApiRoute | undefined> {
  return (await listRoutes(operator)).find((r) => r.event_type_key === key)
}

/** Slot n of the catalog with no route (any left by an earlier attempt is deleted, and tenant toggle reset). */
export async function freeType(operator: Operator, slot: number): Promise<ApiEventType> {
  const type = (await eventTypes(operator))[slot]
  const existing = await routeFor(operator, type.key)
  if (existing) await operator.api('DELETE', `${ROUTES_API}/${existing.uuid}`)
  return type
}

/** Slot n of the catalog with an enabled route on it. */
export async function seedRoute(operator: Operator, slot: number, enabled = true): Promise<ApiRoute> {
  const type = await freeType(operator, slot)
  const route = await operator.api<ApiRoute>('POST', ROUTES_API, { event_type_id: type.uuid })
  return enabled ? route : operator.api<ApiRoute>('PUT', `${ROUTES_API}/${route.uuid}`, { enabled: false })
}

/** The tenant's own on/off override for an event type (absent means enabled). */
export async function tenantType(operator: Operator, typeId: string): Promise<TenantEventType | undefined> {
  return (await operator.api<TenantEventType[]>('GET', TENANT_TYPES_API)).find((t) => t.event_type_id === typeId)
}

/** The Event Routes tab narrowed to one key by the search in the URL. */
export async function openRoutes(page: Page, key?: string): Promise<void> {
  await page.goto(key ? `${ROUTES_URL}&search=${encodeURIComponent(key)}` : ROUTES_URL)
  await expect(page.getByRole('heading', { name: 'Events & Webhooks' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: /Search routes/ })).toBeVisible()
}

export function routeRow(page: Page, key: string): Locator {
  return page.getByRole('row').filter({ hasText: key })
}

/** Opens the route's row on the listing and picks `item` from its ⋯ menu. */
export async function routeAction(page: Page, key: string, item: string): Promise<void> {
  await openRoutes(page, key)
  const row = routeRow(page, key)
  await expect(row).toHaveCount(1)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  // Until the menu has gone, its typeahead takes the keys meant for the dialog.
  await expect(page.getByRole('menu')).toBeHidden()
}

/** The name a type-to-confirm dialog asks for ("Type <name> to confirm"). */
export async function confirmName(dialog: Locator): Promise<string> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  return name
}

export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}

/** The create and edit form at /event-routes/create and /event-routes/:id/edit. */
export class RouteForm {
  constructor(private readonly page: Page) {}

  get type() { return this.page.getByRole('combobox', { name: /Event type/ }) }
  get enabled() { return this.page.getByRole('switch', { name: 'Enabled' }) }
  get create() { return this.page.getByRole('button', { name: 'Create Route' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Route' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }

  async openCreate(): Promise<void> {
    await this.page.goto('/event-routes/create')
    await expect(this.create).toBeEnabled()
    await expect(this.type).toBeEnabled()
  }

  async openEdit(route: ApiRoute): Promise<void> {
    await this.page.goto(`/event-routes/${route.uuid}/edit`)
    await expect(this.page.getByRole('heading', { name: `Edit ${route.event_type_key}` })).toBeVisible()
    await expect(this.update).toBeEnabled()
  }

  async chooseType(key: string): Promise<void> {
    await this.type.click()
    await this.page.getByRole('option', { name: key, exact: true }).click()
    await expect(this.type).toHaveText(key)
  }
}

/**
 * With a select's list open, moves to the option called `label` with Home and
 * ArrowDown only, and returns once that option holds focus, so the Enter that
 * follows picks it.
 *
 * Radix moves DOM focus to the active option, so the focused option is the
 * state read here. Each ArrowDown is followed by a wait until focus has left
 * the option it was sent from, so the next decision never reads the option
 * before the key took effect. Reading `[data-highlighted]` straight after a key
 * once read the previous option, sent one ArrowDown too many and picked the
 * option after `label` (C-EVT-40: user.role_assigned instead of user.deleted).
 */
export async function arrowToOption(page: Page, label: string): Promise<void> {
  const listbox = page.getByRole('listbox')
  const focused = listbox.locator('[role="option"]:focus')
  await expect(focused).toHaveCount(1)
  await page.keyboard.press('Home')
  await expect(focused).toHaveText((await listbox.locator('[role="option"]:not([data-disabled])').first().innerText()).trim())
  for (let i = 0; i < 200; i++) {
    const current = (await focused.innerText()).trim()
    if (current === label) break
    await page.keyboard.press('ArrowDown')
    await expect(focused, `ArrowDown from ${current} did not move on towards ${label}`).not.toHaveText(current)
  }
  await expect(listbox.getByRole('option', { name: label, exact: true })).toBeFocused()
}
