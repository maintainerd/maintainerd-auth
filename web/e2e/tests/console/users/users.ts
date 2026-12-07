import { expect, type Locator, type Page } from '@playwright/test'

// Page helpers owned by the console Users lane (docs/qa/README.md: an area's
// helpers live in its folder, so lanes never edit shared files).

export const STRONG_PASSWORD = 'Qa-Strong-Passw0rd!-z7'

/**
 * The top bar's ⌘K hint fails colour contrast on every console page (UIX-215,
 * its own case C-USR-75). Other scans leave it out so they still catch
 * anything else on the page.
 */
export const HEADER_KBD = { exclude: ['header kbd'], reason: 'UIX-215' }

/** HEADER_KBD plus the phone field's unnamed country picker (UIX-214, case C-USR-16). */
export const KNOWN_FORM_A11Y = { exclude: ['header kbd', 'button.rounded-r-none'], reason: 'UIX-214, UIX-215' }

/** The create/edit form at /users/create and /users/:id/edit. */
export class UserForm {
  constructor(private readonly page: Page) {}

  get username() { return this.page.getByRole('textbox', { name: 'Username' }) }
  get email() { return this.page.getByRole('textbox', { name: 'Email' }) }
  get phone() { return this.page.getByRole('textbox', { name: 'Phone' }) }
  get password() { return this.page.getByRole('textbox', { name: 'Password' }) }
  get status() { return this.page.getByRole('combobox', { name: 'Status' }) }
  get create() { return this.page.getByRole('button', { name: 'Create User' }) }
  get update() { return this.page.getByRole('button', { name: 'Update User' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention/ }) }

  /** The inline error under the field whose textbox is `field`. */
  error(field: 'Username' | 'Email' | 'Phone' | 'Password') {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openCreate(): Promise<void> {
    await this.page.goto('/users/create')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(userId: string): Promise<void> {
    await this.page.goto(`/users/${userId}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.username).not.toHaveValue('')
  }

  async fill(values: { username?: string; email?: string; phone?: string; password?: string }): Promise<void> {
    if (values.username !== undefined) await this.username.fill(values.username)
    if (values.email !== undefined) await this.email.fill(values.email)
    if (values.phone !== undefined) await this.phone.fill(values.phone)
    if (values.password !== undefined) await this.password.fill(values.password)
  }

  async chooseStatus(label: 'Active' | 'Inactive' | 'Pending' | 'Suspended'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  async addMetadata(key: string, value: string): Promise<void> {
    await this.page.getByRole('button', { name: 'Add Field' }).click()
    await this.page.getByRole('textbox', { name: 'Metadata key' }).last().fill(key)
    await this.page.getByRole('textbox', { name: 'Metadata value' }).last().fill(value)
  }
}

/** The Users listing at /users, narrowed to one user by search. */
export async function openListingFor(page: Page, username: string) {
  await page.goto('/users')
  await page.getByRole('textbox', { name: /Search users/ }).fill(username)
  const row = page.getByRole('row').filter({ hasText: username })
  await expect(row).toHaveCount(1)
  return row
}

/** Opens the row's ⋯ menu and picks `item`. */
export async function rowAction(page: Page, username: string, item: string): Promise<void> {
  const row = await openListingFor(page, username)
  await row.getByRole('button', { name: 'Open menu' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  // Until the menu has gone, its typeahead takes the keys meant for the dialog.
  await expect(page.getByRole('menu')).toBeHidden()
}

/** Opens the details header's ⋮ menu and picks `item`. */
export async function headerAction(page: Page, item: string): Promise<void> {
  await page.getByRole('button', { name: 'Open actions' }).click()
  await page.getByRole('menuitem', { name: item }).click()
  await expect(page.getByRole('menu')).toBeHidden()
}

/** The name a type-to-confirm dialog asks for ("Type <name> to confirm"). */
export async function confirmName(dialog: Locator): Promise<string> {
  const prompt = (await dialog.getByRole('textbox').evaluate((el: HTMLInputElement) => el.labels?.[0]?.textContent ?? '')).trim()
  const name = /^Type (.+) to confirm$/.exec(prompt)?.[1]
  if (!name) throw new Error(`unexpected confirm prompt: ${prompt}`)
  return name
}

/** Types the name the type-to-confirm dialog asks for. */
export async function typeConfirmName(dialog: Locator): Promise<void> {
  await dialog.getByRole('textbox').fill(await confirmName(dialog))
}

/** The details page of a user, once loaded. */
export async function openDetails(page: Page, user: { id: string; username: string }, tab?: string): Promise<void> {
  await page.goto(`/users/${user.id}${tab ? `?tab=${tab}` : ''}`)
  await expect(page.getByText(`@${user.username}`)).toBeVisible()
}
