import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  fetchSigningKeys,
  markSigningKeyCompromised,
  retireSigningKey,
  rotateSigningKey,
} from "@/services/api/signing-keys"

const KEY = ["signing-keys"] as const

export function useSigningKeys(enabled = true) {
  // The panel renders its own error state, so no toast as well (UIX-012).
  return useQuery({ queryKey: KEY, queryFn: fetchSigningKeys, enabled, meta: { silent: true } })
}

/** Every key-set write refetches the list so the new state shows at once. */
function useKeyMutation<T>(fn: (arg: T) => Promise<void>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (arg: T) => fn(arg),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: KEY }),
  })
}

export const useRotateSigningKey = () => useKeyMutation<void>(() => rotateSigningKey())
export const useRetireSigningKey = () => useKeyMutation<string>((kid) => retireSigningKey(kid))
export const useMarkSigningKeyCompromised = () => useKeyMutation<string>((kid) => markSigningKeyCompromised(kid))
