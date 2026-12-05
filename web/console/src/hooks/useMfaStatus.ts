import { useQuery } from "@tanstack/react-query"
import { fetchMFAStatus } from "@/services/api/mfa"

/** The signed-in account's own second factors. */
export function useMfaStatus(options?: { enabled?: boolean; staleTime?: number }) {
  return useQuery({ queryKey: ["mfa", "status"], queryFn: fetchMFAStatus, retry: false, ...options })
}
