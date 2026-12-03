// Busy state keeps the label and adds a spinner; the label changes only when
// submittingText is passed (UIX-207: no derived "-ing" text).
import { Button } from '@/components/ui/button'
import { Loader2 } from 'lucide-react'
import { cn } from '@/lib/utils'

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
    <Button
      type="submit"
      disabled={isSubmitting || disabled}
      aria-busy={isSubmitting || undefined}
      className={cn("gap-2", className)}
    >
      {isSubmitting && <Loader2 className="h-4 w-4 motion-safe:animate-spin" aria-hidden="true" />}
      {isSubmitting && submittingText ? submittingText : submitText}
    </Button>
  )
}
