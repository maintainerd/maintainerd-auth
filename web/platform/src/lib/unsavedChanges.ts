/**
 * The forms on screen that hold unsaved text. A form registers how to ask its
 * question; the app's one navigation blocker (a router supports only one) asks
 * the newest of them before it lets the person leave.
 */
type Ask = (leave: () => void, stay: () => void) => void

const holding: Ask[] = []
let letting = false

export function holdNavigation(ask: Ask): () => void {
  holding.push(ask)
  return () => {
    holding.splice(holding.indexOf(ask), 1)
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

export function navigationIsHeld(): boolean {
  return holding.length > 0 && !letting
}

/** Asks the form; without one (it closed meanwhile) the person may leave. */
export function askToLeave(leave: () => void, stay: () => void) {
  const ask = holding.at(-1)
  if (ask) ask(leave, stay)
  else leave()
}
