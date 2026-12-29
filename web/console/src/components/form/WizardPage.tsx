import { useEffect, useRef, type FormEvent, type ReactNode } from "react"
import { ArrowLeft, ArrowRight, TriangleAlert } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button, Wizard } from "@maintainerd/maintainerd-ui"
import { DetailsContainer } from "@/components/container"
import { ConfirmationDialog } from "@/components/dialog"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import FormSubmitButton from "@maintainerd/auth-platform/components/form/FormSubmitButton"

interface WizardPageProps {
  backLabel: string
  /** Leaves the wizard for the page it was opened from. */
  onLeave: () => void
  title: string
  steps: readonly string[]
  /** The step being filled in, from 0. */
  current: number
  heading: string
  description?: string
  children: ReactNode
  /** Goes one step back; the first step has a Cancel button instead. */
  onPrevious?: () => void
  /** Checks this step and goes on, or saves on the last one. */
  onNext: () => Promise<void>
  /** The button of a step that does more than go on, such as "Create application". */
  nextLabel?: string
  isBusy?: boolean
  isNextDisabled?: boolean
  /** Asks before leaving when there is something to lose. */
  isDirty: boolean
  /** Everything is saved: the ticks are on and this replaces the buttons. */
  doneFooter?: ReactNode
}

/**
 * A step-by-step form (UIX-389). The frame is the package's; this adds what
 * every one of them needs here: the way back, the question before losing work,
 * Enter for the next step, and the focus on the heading of a new step, so a
 * screen reader says where one is.
 */
export function WizardPage({
  backLabel, onLeave, title, steps, current, heading, description, children, onPrevious, onNext, nextLabel, isBusy, isNextDisabled, isDirty, doneFooter,
}: WizardPageProps) {
  const { t } = useTranslation()
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const place = doneFooter ? steps.length : current
  const lastPlace = useRef(place)

  useEffect(() => {
    if (lastPlace.current === place) return
    lastPlace.current = place
    headingRef.current?.focus({ preventScroll: true })
    window.scrollTo?.({ top: 0 })
  }, [place])

  // The checks of a step take a moment before anything is pending, so a second
  // click in that moment would save twice.
  const isGoingOn = useRef(false)
  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (isBusy || isNextDisabled || doneFooter || isGoingOn.current) return
    isGoingOn.current = true
    try {
      await onNext()
    } finally {
      isGoingOn.current = false
    }
  }

  return (
    <DetailsContainer>
      <form onSubmit={(event) => void onSubmit(event)} noValidate className="mx-auto flex w-full max-w-[920px] flex-col gap-6">
        <Button data-md-back-button type="button" variant="ghost" size="sm" onClick={() => guard(onLeave)} className="-ml-2 w-fit gap-2 text-muted-foreground">
          <ArrowLeft className="size-4" />
          {backLabel}
        </Button>
        <Wizard
          title={title}
          steps={steps}
          stepsLabel={t("components.wizard.steps")}
          current={current}
          isDone={Boolean(doneFooter)}
          heading={heading}
          description={description}
          headingRef={headingRef}
          footer={doneFooter ?? (
            <>
              {onPrevious ? (
                <Button key="previous" type="button" variant="outline" onClick={onPrevious} disabled={isBusy} className="gap-2">
                  <ArrowLeft className="size-4" />
                  {t("components.wizard.back")}
                </Button>
              ) : (
                <Button key="cancel" type="button" variant="outline" onClick={() => guard(onLeave)} disabled={isBusy}>{t("common.actions.cancel")}</Button>
              )}
              {nextLabel ? (
                <FormSubmitButton isSubmitting={Boolean(isBusy)} disabled={isNextDisabled} submitText={nextLabel} submittingText={t("components.wizard.saving")} />
              ) : (
                <Button type="submit" disabled={isBusy || isNextDisabled} className="gap-2">
                  {t("components.wizard.next")}
                  <ArrowRight className="size-4" />
                </Button>
              )}
            </>
          )}
        >
          {children}
        </Wizard>
      </form>
      <ConfirmationDialog
        open={isPromptOpen}
        onOpenChange={(open) => { if (!open) cancelLeave() }}
        onConfirm={confirmLeave}
        icon={TriangleAlert}
        tone="warning"
        title={t("components.wizard.discard.title")}
        description={t("components.wizard.discard.description")}
        confirmText={t("components.wizard.discard.confirm")}
        cancelText={t("components.wizard.discard.cancel")}
        variant="destructive"
      />
    </DetailsContainer>
  )
}

/** The lines of the last step: what was filled in, each with a way back to it. */
export function WizardSummary({ rows, onChange }: {
  rows: readonly { label: string; value: ReactNode; step?: number }[]
  onChange: (step: number) => void
}) {
  const { t } = useTranslation()
  return (
    <dl className="divide-y rounded-lg border">
      {rows.map(({ label, value, step }) => (
        <div key={label} className="grid gap-x-4 px-5 py-3 text-sm sm:grid-cols-[11rem_1fr]">
          <dt className="text-muted-foreground">{label}</dt>
          <dd className="flex items-center justify-between gap-x-4 font-medium">
            <div className="min-w-0 [overflow-wrap:anywhere]">{value}</div>
            {step !== undefined && (
              <Button type="button" variant="link" size="sm" className="h-auto shrink-0 p-0 text-[13px]" onClick={() => onChange(step)} aria-label={t("components.wizard.changeLabel", { name: label })}>
                {t("components.wizard.change")}
              </Button>
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}
