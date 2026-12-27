import { LoadFailed } from "@/components/LoadFailed"
import { useMfaStatus } from "@/hooks/useMfa"
import { BackupCodesCard } from "./BackupCodes"
import { MFASetupShell, MfaSetupSkeleton } from "./MfaShell"

export default function BackupCodesPage() {
  const { data, isLoading, isError, refetch } = useMfaStatus({ retry: false })
  return (
    <MFASetupShell>
      {isLoading ? <MfaSetupSkeleton /> : isError ? <LoadFailed onRetry={() => void refetch()} /> : <BackupCodesCard count={data?.backup_codes_count ?? 0} />}
    </MFASetupShell>
  )
}
