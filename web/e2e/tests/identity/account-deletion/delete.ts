import { expect, type Page } from '@playwright/test'
import { IDENTITY } from '../../../lib/stack'

// Page helpers of the Account deletion lane (I-DEL).

export const DELETE = { method: 'DELETE', path: '/api/v1/account' } as const

export function deleteForm(page: Page) {
  return {
    password: page.getByLabel('Current password'),
    arm: page.getByRole('button', { name: 'Delete my account' }),
    confirm: page.getByRole('button', { name: 'Yes, delete my account' }),
    cancel: page.getByRole('button', { name: 'Cancel' }),
    armed: page.getByText(/Are you sure\? Your account will be disabled now/),
  }
}

export async function openDelete(page: Page): Promise<void> {
  await page.goto('/account/delete')
  await expect(deleteForm(page).arm).toBeEnabled()
}

export async function scheduled(page: Page): Promise<void> {
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/account/deletion/scheduled\\?on=`))
  await expect(page.getByText('Your account is scheduled for deletion')).toBeVisible()
}

/** The DELETE succeeded and the browser left the form (see I-DEL-18 for where it should end up). */
export async function deleted(page: Page): Promise<void> {
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/(login|account/deletion/scheduled\\?on=)`))
}
