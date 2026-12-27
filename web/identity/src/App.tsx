import { createBrowserRouter, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import { toast, ToastContainer } from 'react-toastify'
import { queryClient } from '@/lib/queryClient'
import { routes } from '@/app/routes'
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
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <ToastContainer {...toasterProps} theme={colorMode} />
    </QueryClientProvider>
  )
}

export default App
