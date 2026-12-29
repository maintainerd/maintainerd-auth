// The one loading screen of both apps (UIX-332): the #splash element of
// index.html. It is on screen before any script runs and React never re-creates
// it, so waits that follow each other look like one: the page colour, then,
// only when it takes long enough to notice, a spinner.

const PAGE_BACKGROUND_KEY = "m9d_page_bg"

let holds = 0

/** Keeps the loading screen up until the returned function is called. */
export function holdSplash(): () => void {
  let held = true
  holds += 1
  document.getElementById("splash")?.removeAttribute("hidden")
  return () => {
    if (!held) return
    held = false
    holds -= 1
    // After the commit: the next waiting step takes over without a gap.
    queueMicrotask(() => {
      if (holds === 0) document.getElementById("splash")?.setAttribute("hidden", "")
    })
  }
}

/** The theme is known: from here the page and the loading screen have its colour. */
export function markThemeReady(): void {
  document.documentElement.setAttribute("data-theme-ready", "")
}

/**
 * Remembers the themed page colour, which public/boot.js paints on the next page
 * load, before the tenant's theme is known. A sign-in is several page loads, and
 * a dark theme flashed white on each.
 */
export function rememberPageBackground(): void {
  const style = getComputedStyle(document.documentElement)
  const background = (style.getPropertyValue("--md-auth-page-bg") || style.getPropertyValue("--background")).trim()
  try {
    if (background && !background.includes("url(")) localStorage.setItem(PAGE_BACKGROUND_KEY, background)
    else localStorage.removeItem(PAGE_BACKGROUND_KEY)
  } catch {
    // Storage is off: the next page load starts on the default colour.
  }
}
