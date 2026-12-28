import { useEffect, useState } from "react"

export type PageFailure = "offline" | "reload" | "error"

// A lazy page whose code did not arrive: no connection, or the app was
// redeployed under the open tab.
function isChunkLoadError(error: unknown): boolean {
  const e = error as { name?: string; message?: string } | null
  return e?.name === "ChunkLoadError" || /dynamically imported module|Importing a module script failed/i.test(e?.message ?? "")
}

/**
 * Why a page could not be shown (UIX-365). When the person was offline, the
 * page opens by itself once the connection is back; a reload is what it takes,
 * because the failed import is remembered.
 */
export function usePageFailure(error: unknown, reload: () => void): PageFailure {
  const [offline] = useState(() => !navigator.onLine)
  const failure = isChunkLoadError(error) ? (offline ? "offline" : "reload") : "error"
  useEffect(() => {
    if (failure !== "offline") return
    window.addEventListener("online", reload)
    return () => window.removeEventListener("online", reload)
  }, [failure, reload])
  return failure
}
