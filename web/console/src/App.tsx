import { useEffect } from 'react'
import { createBrowserRouter, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import { toast, ToastContainer } from 'react-toastify'
import { queryClient } from '@/lib/queryClient'
import { routes } from '@/app/routes'
import { holdSplash } from '@maintainerd/auth-platform/lib/splash'
import { useDismissErrorsOnEdit } from '@maintainerd/auth-platform/hooks/useDismissErrorsOnEdit'
import { ConsoleBrandingProvider } from './components/theme/ConsoleBrandingProvider'
import { toasterProps, useColorMode } from '@maintainerd/maintainerd-ui'

const router = createBrowserRouter(routes)

/**
 * The composition root (UIX-011): every provider, in one place and one order.
 * Server state (tenant, session and every page's data) is the query cache's;
 * the data router owns navigation, boot gating (the root layout route) and the
 * error elements (app/routes.tsx). The step-up dialog is mounted by the
 * signed-in shell (PrivateLayout) only.
 */
function App() {
  const colorMode = useColorMode()
  useDismissErrorsOnEdit(toast)
  // The splash is up since index.html; it goes unless something is waiting.
  useEffect(() => holdSplash()(), [])

  return (
    <QueryClientProvider client={queryClient}>
      <ConsoleBrandingProvider>
        <RouterProvider router={router} />
      </ConsoleBrandingProvider>
      {/* At the left: at the right a message covers the button that saves or goes on (UIX-389). */}
      <ToastContainer {...toasterProps} position="bottom-left" theme={colorMode} />
    </QueryClientProvider>
  )
}

export default App
