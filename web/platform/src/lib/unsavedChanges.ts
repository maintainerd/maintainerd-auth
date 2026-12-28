/**
 * The forms on screen that hold unsaved text. A form registers how to ask its
 * question; the app's one navigation blocker (a router supports only one) asks
 * the newest of them before it lets the person leave.
 */
type Ask = (leave: () => void, stay: () => void) => void

interface Hold {
  path: string
  ask: Ask
}

const holding: Hold[] = []
let letting = false

/**
 * `path` is the page the form belongs to. A form that was left can stay on
 * screen for a moment, until the next page's code has loaded, and holds nothing
 * then: Back right after a save was held for text that was saved, by a form
 * that closed before it could ask.
 */
export function holdNavigation(path: string, ask: Ask): () => void {
  const hold = { path, ask }
  holding.push(hold)
  return () => {
    holding.splice(holding.indexOf(hold), 1)
  }
}

/** Runs a navigation the person has already confirmed. */
export function letNavigate(leave: () => void) {
  letting = true
  try {
    leave()
  } finally {
    letting = false
  }
}

/** Whether a form of the page the person is on has unsaved text. */
export function navigationIsHeld(path: string): boolean {
  return !letting && holding.some((hold) => hold.path === path)
}

/** Asks the form; without one (it closed meanwhile) the person may leave. */
export function askToLeave(path: string, leave: () => void, stay: () => void) {
  const hold = holding.filter((h) => h.path === path).at(-1)
  if (hold) hold.ask(leave, stay)
  else leave()
}
