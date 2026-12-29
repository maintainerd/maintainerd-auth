import { expect, type Locator, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers and seeding of the console Branding lane (docs/qa/README.md).

export { HEADER_KBD, pickHeaderAction, SERVER_ERROR, SERVER_ERROR_TEXT, slug, typeConfirmName } from '../../../lib/qa/authSeed'

export interface BrandingApi {
  branding_id: string
  name: string
  is_system: boolean
  is_active: boolean
  layout: string
  company_name: string
  logo_label: string
  logo_detail: string
  show_logo_label: boolean
  identity_logo_label: string
  identity_show_logo_label: boolean
  logo_url: string
  favicon_url: string
  support_url: string
  privacy_policy_url: string
  terms_of_service_url: string
  metadata: Record<string, unknown>
}

export const CREATE = { method: 'POST', path: '/api/v1/branding' } as const
export const update = (id: string) => ({ method: 'PUT', path: `/api/v1/branding/${id}` }) as const
export const activate = (id: string) => ({ method: 'PATCH', path: `/api/v1/branding/${id}/activate` }) as const
export const restore = (id: string) => ({ method: 'PATCH', path: `/api/v1/branding/${id}/restore` }) as const
export const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/branding/${id}` }) as const

/** The API has no GET by id: the template is found in the list. */
export async function listBrandings(operator: Operator): Promise<BrandingApi[]> {
  return operator.api<BrandingApi[]>('GET', '/api/v1/branding')
}

export async function getBranding(operator: Operator, id: string): Promise<BrandingApi> {
  const found = (await listBrandings(operator)).find((b) => b.branding_id === id)
  if (!found) throw new Error(`no branding ${id}`)
  return found
}

export async function brandingByName(operator: Operator, name: string): Promise<BrandingApi | undefined> {
  return (await listBrandings(operator)).find((b) => b.name === name)
}

export interface SeededBranding {
  id: string
  name: string
}

/** An inactive custom template of its own. */
export async function seedBranding(operator: Operator, opts: { name?: string } & Record<string, unknown> = {}): Promise<SeededBranding> {
  const name = opts.name ?? `qa-brand-${Math.random().toString(16).slice(2, 10)}`
  const created = await operator.api<{ branding_id: string }>('POST', '/api/v1/branding', { company_name: 'QA Co', ...opts, name })
  return { id: created.branding_id, name }
}

type ImageName = 'Logo' | 'Logo on dark backgrounds' | 'Browser tab icon' | 'Sign-in picture' | 'User card picture'
type SectionTitle = 'Basic information' | 'Images' | 'Console app' | 'Identity app' | 'Links' | 'Login template' | 'Buttons'

/** The create/edit form at /branding/templates/create and /branding/templates/:id/edit. */
export class BrandingForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: /^Name \*$/ }) }
  get company() { return this.page.getByRole('textbox', { name: 'Company name' }) }
  get logoUrl() { return this.link('Logo') }
  get favicon() { return this.link('Browser tab icon') }
  get support() { return this.page.getByRole('textbox', { name: 'Support URL' }) }
  get privacy() { return this.page.getByRole('textbox', { name: 'Privacy policy URL' }) }
  get terms() { return this.page.getByRole('textbox', { name: 'Terms of service URL' }) }
  /** In the Console app section. */
  get consoleLabel() { return this.page.getByRole('textbox', { name: /^Logo label/ }).first() }
  get consoleDetail() { return this.page.getByRole('textbox', { name: /^Logo detail/ }).first() }
  get create() { return this.page.getByRole('button', { name: 'Create Template' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Template' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  /** The inline error under the control `control`, a field or the address of a picture. */
  errorOf(control: Locator) {
    return this.page.locator('[role="group"], [data-slot="image-field"]').filter({ has: control }).getByRole('alert')
  }

  /** The address field of a picture, once `useLink` opened it. */
  link(image: ImageName) { return this.page.getByRole('textbox', { name: `${image}, link to the picture`, exact: true }) }
  image(image: ImageName) { return this.page.locator('[data-slot="image-field"]').filter({ has: this.page.getByText(image, { exact: true }) }) }
  section(title: SectionTitle) { return this.page.getByRole('button', { name: new RegExp(`^${title}`) }) }

  /** Opens a section of the panel; the one that was open closes. */
  async open(title: SectionTitle): Promise<void> {
    if ((await this.section(title).getAttribute('aria-expanded')) !== 'true') await this.section(title).click()
    await expect(this.section(title)).toHaveAttribute('aria-expanded', 'true')
  }

  /** Opens the address field of pictures in the Images section. */
  async useLink(...images: ImageName[]): Promise<void> {
    await this.open('Images')
    for (const name of images) {
      await this.image(name).getByRole('button', { name: 'Change' }).click()
      await this.image(name).getByRole('button', { name: 'Use a link' }).click()
      await expect(this.link(name)).toBeVisible()
    }
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/branding/templates/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(id: string): Promise<void> {
    await this.page.goto(`/branding/templates/${id}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }
}

/** The Themes tab narrowed to templates by search; returns the card of `name`. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/branding?search=${encodeURIComponent(name)}`)
  const card = cardOf(page, name)
  await expect(card).toHaveCount(1)
  return card
}

export function cardOf(page: Page, name: string): Locator {
  // The card is one link (its name, stretched over the card) and a sibling menu button (UIX-302);
  // the card is the nearest block around both.
  return page.getByRole('link', { name: new RegExp(`^${name}\\b`) }).locator('xpath=ancestor::div[.//button][1]')
}

/** Opens the card's ⋯ menu and picks `item`. */
export async function pickCardAction(page: Page, card: Locator, item: string): Promise<void> {
  await card.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

export async function openDetails(page: Page, branding: { id: string; name: string }, tab?: 'Theme' | 'Clients'): Promise<void> {
  await page.goto(`/branding/templates/${branding.id}`)
  await expect(page.getByRole('heading', { name: branding.name })).toBeVisible()
  if (tab) await page.getByRole('tab', { name: tab }).click()
}

export function dialogOf(page: Page, name: string | RegExp): Locator {
  return page.getByRole('dialog', { name })
}

/** A 1×1 PNG. */
export const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==',
  'base64',
)
