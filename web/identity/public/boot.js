// Runs before the first paint (UIX-332): the page starts on the colour the
// tenant's theme had last time (web/platform/src/lib/splash.ts), not on white.
try {
  var background = localStorage.getItem('m9d_page_bg')
  if (background && CSS.supports('background', background)) document.documentElement.style.setProperty('--page-bg', background)
} catch {
  // Storage is off: the default colour.
}
