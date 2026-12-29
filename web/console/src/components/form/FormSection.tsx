import { createContext, useContext, useId, useState, type ReactNode } from "react"
import { Card, CardContent, CardHeader, SettingsSection, SettingsSections } from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"

const FoldedContext = createContext<{ opensAll: boolean } | null>(null)

interface FormSectionProps {
  title: string
  description?: ReactNode
  /** A button at the right of the heading. */
  action?: ReactNode
  /** What is set now, in a few words. Shown on the closed line. */
  summary?: string
  children: ReactNode
  contentClassName?: string
}

/**
 * One part of a form. On a page of its own it is a card; inside
 * `FoldedFormSections` the same part is a line that opens (UIX-389), so a
 * step-by-step form and the edit page share their fields.
 */
export function FormSection({ title, description, action, summary, children, contentClassName }: FormSectionProps) {
  const id = useId()
  const folded = useContext(FoldedContext)
  const [isOpen, setIsOpen] = useState(false)

  if (folded) {
    return (
      <SettingsSection id={id} title={title} meta={summary} open={isOpen || folded.opensAll} onOpenChange={setIsOpen} keepMounted>
        {(description || action) && (
          <div className="mb-5 flex items-start justify-between gap-4">
            <p className="text-sm text-muted-foreground">{description}</p>
            {action}
          </div>
        )}
        <div className={contentClassName}>{children}</div>
      </SettingsSection>
    )
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-start justify-between gap-4">
          <div>
            <CardTitle className="text-base">{title}</CardTitle>
            {description && <p className="mt-1.5 text-sm text-muted-foreground">{description}</p>}
          </div>
          {action}
        </div>
      </CardHeader>
      <CardContent className={contentClassName}>{children}</CardContent>
    </Card>
  )
}

/** Shows the form sections inside it as lines that open one by one. */
export function FoldedFormSections({ opensAll = false, children }: { opensAll?: boolean; children: ReactNode }) {
  return (
    <FoldedContext value={{ opensAll }}>
      <SettingsSections>{children}</SettingsSections>
    </FoldedContext>
  )
}
