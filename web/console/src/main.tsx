import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
// Before index.css: the package's toast styles override react-toastify's.
import 'react-toastify/dist/ReactToastify.css'
import './index.css'
// Before App: the first render already reads the catalog.
import './i18n'
import App from './App.tsx'
import { keepSubmitClicks } from '@maintainerd/auth-platform/lib/submitClicks'

keepSubmitClicks()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
