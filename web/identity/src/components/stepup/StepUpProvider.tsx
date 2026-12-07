import { useStepUpBridge } from "@/hooks/useStepUp"
import { StepUpDialog } from "./StepUpDialog"

/**
 * Mounts the global step-up dialog and wires it to the API client's step-up
 * bridge (useStepUpBridge).
 *
 * When any request is answered with 403 `step_up_required`, the bridge opens
 * this dialog. Once verified the session cookie is elevated (acr=2) and the
 * client retries the original request; cancelling fails the gated request.
 * Mounted once per app: by the console's signed-in shell (PrivateLayout), and
 * by identity's root route, inside the query and auth providers.
 */
export function StepUpProvider({ children }: { children: React.ReactNode }) {
  const { open, setOpen, verified, cancel } = useStepUpBridge()

  return (
    <>
      {children}
      <StepUpDialog open={open} onOpenChange={setOpen} onVerified={verified} onCancel={cancel} />
    </>
  )
}
