import { useQuery } from '@tanstack/react-query'
import { fetchDashboardSummary } from '@/services/api/dashboard'

export const dashboardKeys = {
  all: ['dashboard'] as const,
  summary: () => [...dashboardKeys.all, 'summary'] as const,
}

export function useDashboardSummary(enabled = true) {
  return useQuery({
    enabled,
    meta: { silent: true }, // the page renders its own error state (UIX-012)
    queryKey: dashboardKeys.summary(),
    queryFn: fetchDashboardSummary,
  })
}
