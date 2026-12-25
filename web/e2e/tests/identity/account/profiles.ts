import { expect, type Page } from '@playwright/test'
import { pageFetch } from '../../../lib/qa/fixtures'

// Page helpers for the identity profile pages (/account/profile…), owned by the
// account QA lane (docs/qa/README.md: an area's helpers live in its folder).

export interface ApiProfile {
  profile_id: string
  first_name: string
  middle_name?: string
  last_name?: string
  display_name?: string
  gender?: string
  birthdate?: string
  profile_url?: string
  is_default: boolean
}

export const CREATE_PROFILE = { method: 'POST', path: '/api/v1/profiles' } as const

/** The signed-in user's profiles as the API holds them. */
export async function profilesOf(page: Page): Promise<ApiProfile[]> {
  const res = await pageFetch(page, 'GET', '/api/v1/profiles')
  expect(res.status).toBe(200)
  return (res.body as { data: ApiProfile[] }).data
}

/** The new/edit profile form at /account/profile/new and /account/profile/:id/edit. */
export class ProfileForm {
  constructor(private readonly page: Page) {}

  get firstName() { return this.page.getByRole('textbox', { name: 'First name' }) }
  get middleName() { return this.page.getByRole('textbox', { name: 'Middle name' }) }
  get lastName() { return this.page.getByRole('textbox', { name: 'Last name' }) }
  get displayName() { return this.page.getByRole('textbox', { name: 'Display name' }) }
  get gender() { return this.page.getByRole('combobox', { name: 'Gender' }) }
  get birthdate() { return this.page.getByRole('textbox', { name: 'Birthdate' }) }
  get avatarUrl() { return this.page.getByRole('textbox', { name: 'Avatar URL' }) }
  get create() { return this.page.getByRole('button', { name: 'Create profile' }) }
  get save() { return this.page.getByRole('button', { name: 'Save changes' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }

  /** The inline error under the field whose control is named `field`. */
  error(field: string) {
    return this.page.getByRole('group').filter({ has: this.page.getByRole('textbox', { name: field }) }).getByRole('alert')
  }

  async openNew(): Promise<void> {
    await this.page.goto('/account/profile/new')
    await expect(this.create).toBeEnabled()
  }

  async openEdit(profileId: string): Promise<void> {
    await this.page.goto(`/account/profile/${profileId}/edit`)
    await expect(this.save).toBeEnabled()
    await expect(this.firstName).not.toHaveValue('')
  }

  async chooseGender(label: string): Promise<void> {
    await this.gender.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.gender).toHaveText(label)
  }
}

/** A 1x1 transparent PNG, for the avatar upload. */
export const TINY_PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==',
  'base64',
)
