import { createBrowserRouter, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import { ToastContainer } from 'react-toastify'
import { toasterProps, useColorMode } from "@/lib/toaster"
import 'react-toastify/dist/ReactToastify.css'
import '@/styles/toast.css'
import { queryClient } from '@/lib/queryClient'
import { routes } from '@/app/routes'

const router = createBrowserRouter(routes)

/**
 * The composition root (UIX-110): every provider, in one place and one order,
 * the same as the console's. Server state (tenant, session and every page's
 * data) is the query cache's; the data router owns navigation, the boot gate
 * (the root layout route), route access and the error element (app/routes.tsx).
 */
function App() {
  const colorMode = useColorMode()
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <ToastContainer {...toasterProps} theme={colorMode} />
    </QueryClientProvider>
  )
}

export default App
