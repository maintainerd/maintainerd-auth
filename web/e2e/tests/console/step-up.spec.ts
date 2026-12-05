import { CONSOLE, IDENTITY } from '../../lib/stack'
import { authenticatorFor, expect, submitPassword, test } from '../../lib/test'

// UIX-019 / UIX-002: a save behind RequireStepUp from an acr=1 session asks for
// a second factor in place, then retries the save and keeps the edit.
test('a step-up-protected save prompts for a second factor, then saves', async ({ page, seed }) => {
  const user = seed.users.consoleStepUp
  const authenticator = authenticatorFor(user)

  // First sign-in with TOTP on a trusted device, so the next one is password
  // only (acr=1): the realistic way to hold a session that needs a step-up.
  await page.goto('/')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await submitPassword(page, user)
  await page.getByRole('textbox', { name: 'Authenticator app code' }).fill(await authenticator.code())
  await page.getByRole('checkbox', { name: /Trust this device/ }).check()
  await page.getByRole('button', { name: 'Verify' }).click()
  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)

  await page.getByRole('button', { name: /console-stepup E2E/ }).click()
  await page.getByRole('menuitem', { name: 'Log out' }).click()
  await expect(page).toHaveURL(`${CONSOLE}/login`)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(new RegExp(`^${IDENTITY}/login\\?`))
  await submitPassword(page, user)
  await expect(page).toHaveURL(`${CONSOLE}/dashboard`)

  await page.goto('/security/session/configure')
  const maxSessions = page.getByRole('spinbutton', { name: 'Max Concurrent Sessions' })
  await expect(maxSessions).not.toHaveValue('')
  const next = String(Number(await maxSessions.inputValue()) + 1)
  await maxSessions.fill(next)
  await page.getByRole('button', { name: 'Save Changes' }).click()

  const dialog = page.getByRole('dialog', { name: "Confirm it's you" })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('textbox').fill(await authenticator.code())
  await dialog.getByRole('button', { name: 'Verify' }).click()

  await expect(dialog).toBeHidden()
  await expect(page.getByText('Session settings saved successfully')).toBeVisible()
  await expect(page).toHaveURL(`${CONSOLE}/security?tab=sessions`)
  await expect(page.getByRole('tabpanel', { name: 'Sessions' })).toContainText(new RegExp(`Max Concurrent\\s*${next}(?!\\d)`))
})
