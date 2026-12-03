import { useEffect, useRef, useState } from "react"
import { registerStepUpHandler, StepUpCancelledError, type StepUpCredential } from "@/services/api/stepUp"
import { StepUpDialog } from "./StepUpDialog"

/**
 * Mounts the global step-up dialog and wires it to the axios step-up bridge.
 *
 * When any request is answered with 403 `step_up_required`, the interceptor
 * calls the registered handler, which opens this dialog. On success the elevated
 * (acr=2) credential resolves the handler promise; the interceptor then retries
 * the original request and reuses the credential while it is fresh. Cancelling
 * rejects with StepUpCancelledError so the gated request fails quietly. Mount
 * once, near the app root, inside the query + auth providers.
 */
export function StepUpProvider({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false)
  // The promise callbacks for the in-flight ceremony. Held in a ref so the
  // dialog handlers can settle exactly one request without re-renders racing.
  const resolverRef = useRef<{ resolve: (cred: StepUpCredential) => void; reject: (err: Error) => void } | null>(null)

  useEffect(() => {
    return registerStepUpHandler(
      () =>
        new Promise<StepUpCredential>((resolve, reject) => {
          resolverRef.current = { resolve, reject }
          setOpen(true)
        }),
    )
  }, [])

  const handleVerified = (cred: StepUpCredential) => {
    resolverRef.current?.resolve(cred)
    resolverRef.current = null
  }

  const handleCancel = () => {
    resolverRef.current?.reject(new StepUpCancelledError())
    resolverRef.current = null
  }

  return (
    <>
      {children}
      <StepUpDialog
        open={open}
        onOpenChange={setOpen}
        onVerified={handleVerified}
        onCancel={handleCancel}
      />
    </>
  )
}
