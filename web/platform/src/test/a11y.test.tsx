/**
 * The shared form controls have no serious or critical axe violations (UIX-017,
 * UIX-118), so neither app inherits one from the package.
 */
import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { FormInputField } from '../components/form/FormInputField'
import { FormSelectField } from '../components/form/FormSelectField'
import FormSubmitButton from '../components/form/FormSubmitButton'
import { seriousA11yViolations } from './axe'

describe('shared form controls (axe)', () => {
  it('an input with a label, hint and error', async () => {
    const { container } = render(
      <form>
        <FormInputField label="Email" name="email" description="We never share it." error="Enter an email address." />
        <FormSubmitButton isSubmitting={false} submitText="Save" />
      </form>,
    )
    expect(await seriousA11yViolations(container)).toEqual([])
  })

  it('a select with a label', async () => {
    const { container } = render(
      <FormSelectField label="Role" options={[{ value: 'admin', label: 'Admin' }]} onValueChange={() => {}} />,
    )
    expect(await seriousA11yViolations(container)).toEqual([])
  })
})
