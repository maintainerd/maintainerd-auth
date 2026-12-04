/**
 * Notifier (email/SMS delivery) hooks
 */

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  fetchEmailConfig,
  fetchEmailConfigStatus,
  fetchSMSConfig,
  updateEmailConfig,
  updateSMSConfig,
} from "@/services/api/notifier"

export const notifierKeys = {
  all: ["notifier"] as const,
  emailStatus: () => [...notifierKeys.all, "email", "status"] as const,
}

const EMAIL_CONFIG_KEY = ["email-config"] as const
const SMS_CONFIG_KEY = ["sms-config"] as const

/** The email delivery (SMTP) settings. */
export function useEmailConfig() {
  return useQuery({ queryKey: EMAIL_CONFIG_KEY, queryFn: fetchEmailConfig, retry: false })
}

export function useUpdateEmailConfig() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: updateEmailConfig,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: EMAIL_CONFIG_KEY }),
  })
}

/** The SMS delivery provider settings. */
export function useSMSConfig() {
  return useQuery({ queryKey: SMS_CONFIG_KEY, queryFn: fetchSMSConfig, retry: false })
}

export function useUpdateSMSConfig() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: updateSMSConfig,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: SMS_CONFIG_KEY }),
  })
}

/** Whether email delivery is configured. `retry: false` so a permission/no-config
 *  case resolves fast and callers can treat it as "unknown" without blocking. */
export function useEmailConfigStatus() {
  return useQuery({
    queryKey: notifierKeys.emailStatus(),
    queryFn: fetchEmailConfigStatus,
    retry: false,
  })
}
