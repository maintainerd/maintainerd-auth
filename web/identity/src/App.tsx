import { useEffect } from 'react'
import { createBrowserRouter, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import { toast, ToastContainer } from 'react-toastify'
import { queryClient } from '@/lib/queryClient'
import { routes } from '@/app/routes'
import { holdSplash } from '@maintainerd/auth-platform/lib/splash'
import { useDismissErrorsOnEdit } from '@maintainerd/auth-platform/hooks/useDismissErrorsOnEdit'
import { toasterProps, useColorMode } from '@maintainerd/maintainerd-ui'

const router = createBrowserRouter(routes)

/**
 * The composition root (UIX-110): every provider, in one place and one order,
 * the same as the console's. Server state (tenant, session and every page's
 * data) is the query cache's; the data router owns navigation, the boot gate
 * (the root layout route), route access and the error element (app/routes.tsx).
 */
function App() {
  const colorMode = useColorMode()
  useDismissErrorsOnEdit(toast)
  // The splash is up since index.html; it goes unless something is waiting.
  useEffect(() => holdSplash()(), [])
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      {/* At the left: at the right a message covers the button that saves or goes on (UIX-389). */}
      <ToastContainer {...toasterProps} position="bottom-left" theme={colorMode} />
    </QueryClientProvider>
  )
}

export default App
