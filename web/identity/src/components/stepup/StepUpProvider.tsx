import { useStepUpBridge } from "@/hooks/useStepUp"
import { StepUpDialog } from "./StepUpDialog"

/**
 * Mounts the global step-up dialog and wires it to the axios step-up bridge.
 *
 * When any request is answered with 403 `step_up_required`, the interceptor
 * calls the registered handler, which opens this dialog. Once verified the
 * session cookie is elevated (acr=2) and the handler promise resolves; the
 * interceptor then retries the original request. Cancelling rejects the promise
 * so the gated request fails cleanly. Mount once, near the app root, inside the
 * query + auth providers.
 */
export function StepUpProvider({ children }: { children: React.ReactNode }) {
  const { open, setOpen, verified, cancel } = useStepUpBridge()

  return (
    <>
      {children}
      <StepUpDialog
        open={open}
        onOpenChange={setOpen}
        onVerified={verified}
        onCancel={cancel}
      />
    </>
  )
}
