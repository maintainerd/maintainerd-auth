import { expect, type Locator, type Page } from '@playwright/test'
import { expectExactlyOneWrite, type WriteMatch } from './writes'

/**
 * The keyboard-only type-to-confirm delete, written so that no key is sent
 * before the state it depends on exists. Radix hands focus from the closing
 * menu to the opening dialog as the transitions end, and keys typed earlier
 * land nowhere; Enter on a Delete that is still disabled submits nothing.
 *
 * Waits for the confirm input to hold focus, types the name and asserts the
 * value, waits for Delete to be enabled, Tabs until Delete holds focus, presses
 * Enter, and waits for the single DELETE response and for `settled` (the toast).
 */
export async function keyboardConfirmDelete(
  page: Page,
  dialog: Locator,
  name: string,
  write: WriteMatch,
  settled: () => Promise<unknown>,
): Promise<void> {
  const input = dialog.getByRole('textbox')
  await expect(input).toBeFocused()
  await page.keyboard.type(name)
  await expect(input).toHaveValue(name)
  const confirm = dialog.getByRole('button', { name: 'Delete', exact: true })
  await expect(confirm).toBeEnabled()
  // Cancel sits between the input and Delete; Tab until focus lands on Delete.
  for (let i = 0; i < 4 && !(await confirm.evaluate((el) => el === document.activeElement)); i++) {
    await page.keyboard.press('Tab')
  }
  await expect(confirm).toBeFocused()
  await expect(confirm).toBeEnabled()
  await expectExactlyOneWrite(page, write, () => page.keyboard.press('Enter'), settled)
}
