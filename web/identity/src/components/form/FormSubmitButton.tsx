// A submit Button in its busy state (UIX-208 tier 4): label kept, spinner,
// aria-busy; the label changes only when submittingText is passed.
import { Button } from '@/components/ui/button'

interface FormSubmitButtonProps {
  isSubmitting: boolean
  submitText: string
  submittingText?: string
  disabled?: boolean
  className?: string
}

export default function FormSubmitButton({
  isSubmitting,
  submitText,
  submittingText,
  disabled = false,
  className
}: FormSubmitButtonProps) {
  return (
    <Button type="submit" loading={isSubmitting} loadingText={submittingText} disabled={disabled} className={className}>
      {submitText}
    </Button>
  )
}
