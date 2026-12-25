import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Mail } from 'lucide-react'
import { SettingsActionRow } from './SettingsActionRow'

describe('SettingsActionRow', () => {
  it('renders no button when the row has neither an action nor a label (UIX-318)', () => {
    render(<SettingsActionRow icon={Mail} title="Privacy policy" description="Withdrawn" />)
    expect(screen.queryAllByRole('button')).toHaveLength(0)
  })

  it('renders a named button for a label and reports its click', async () => {
    const onAction = vi.fn()
    render(<SettingsActionRow icon={Mail} title="Email" description="a@b.c" actionLabel="Change" onAction={onAction} />)
    await userEvent.setup().click(screen.getByRole('button', { name: 'Change' }))
    expect(onAction).toHaveBeenCalledTimes(1)
  })

  it('prefers a given action over the label button', () => {
    render(<SettingsActionRow icon={Mail} title="Email" description="a@b.c" actionLabel="Change" action={<button>Custom</button>} />)
    expect(screen.getByRole('button', { name: 'Custom' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Change/ })).not.toBeInTheDocument()
  })
})
