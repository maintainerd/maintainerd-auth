import { useSyncExternalStore } from "react"

// shortcut: @maintainerd/maintainerd-ui 0.1.0 ships this file but does not export it; import it from the package once a release exports it (UIX-210).

/**
 * The one toast configuration (UIX-209), shared by every app's
 * <ToastContainer {...toasterProps} theme={useColorMode()} />. The library does
 * not depend on react-toastify, so it ships the props and styles/toast.css,
 * and the app renders the container.
 */
export const toasterProps = {
  position: "bottom-right",
  autoClose: 5000,
  hideProgressBar: true,
  newestOnTop: false,
  closeOnClick: true,
  rtl: false,
  pauseOnFocusLoss: true,
  draggable: true,
  pauseOnHover: true,
} as const

function subscribe(onChange: () => void) {
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] })
  return () => observer.disconnect()
}

const currentMode = () => (document.documentElement.classList.contains("dark") ? "dark" : "light")

/** "dark" while <html> carries .dark (UIX-205), else "light"; re-renders when it changes. */
export function useColorMode(): "light" | "dark" {
  return useSyncExternalStore(subscribe, currentMode, () => "light")
}
