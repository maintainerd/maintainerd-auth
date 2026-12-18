import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { FormPhoneFieldWithCountry } from './FormPhoneFieldWithCountry'

describe('FormPhoneFieldWithCountry', () => {
  it('emits E.164 while the input shows the formatted number', () => {
    const onChange = vi.fn()
    render(<FormPhoneFieldWithCountry label="Phone" onChange={onChange} />)
    fireEvent.change(screen.getByRole('textbox'), { target: { value: '2025550143' } })
    expect(onChange).toHaveBeenLastCalledWith('+12025550143')
    expect(screen.getByRole('textbox')).toHaveValue('(202) 555-0143')
  })

  it('emits an empty value when every digit is removed, not the dial code', () => {
    const onChange = vi.fn()
    render(<FormPhoneFieldWithCountry label="Phone" value="+12025550143" onChange={onChange} />)
    fireEvent.change(screen.getByRole('textbox'), { target: { value: '' } })
    expect(onChange).toHaveBeenLastCalledWith('')
  })

  it('shows a stored E.164 value in the display format', () => {
    render(<FormPhoneFieldWithCountry label="Phone" value="+12025550143" />)
    expect(screen.getByRole('textbox')).toHaveValue('(202) 555-0143')
  })

  // UIX-214: the country trigger is named, and the flag is not read aloud.
  it('names the country picker with the selected country and dial code', () => {
    render(<FormPhoneFieldWithCountry label="Phone" value="+12025550143" />)
    const trigger = screen.getByRole('combobox', { name: /^Country code: .+ \+1$/ })
    expect(trigger.querySelector('[aria-hidden="true"]')).not.toBeNull()
  })
})
