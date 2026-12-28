import { expect, it, vi } from "vitest"
import { focusFirstError, keepSubmitClicks } from "./submitClicks"

it("leaves the focus in the field while its form's submit button is pressed (UIX-338)", () => {
  keepSubmitClicks()
  document.body.innerHTML = '<form><input id="name"><button type="submit"><b>Save</b></button><button type="button">Cancel</button></form><input id="other">'
  const press = (selector: string) => !document.querySelector(selector)!.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true }))

  document.getElementById("name")!.focus()
  expect(press("b")).toBe(true)
  expect(press('button[type="button"]')).toBe(false)
  document.getElementById("other")!.focus()
  expect(press("b")).toBe(false)
})

it("puts the focus on the first field with an error after a submit (UIX-348)", () => {
  vi.useFakeTimers()
  focusFirstError()
  const submit = (html: string) => {
    document.body.innerHTML = `<form>${html}</form>`
    document.getElementById("last")!.focus()
    document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }))
    vi.advanceTimersByTime(300)
    return document.activeElement!.id
  }

  expect(submit('<input id="a"><input id="b" aria-invalid="true"><input id="last" aria-invalid="true">')).toBe("b")
  expect(submit('<div aria-invalid="true"><button id="combo"></button></div><input id="last">')).toBe("combo")
  expect(submit('<input id="a"><input id="last" aria-invalid="true">')).toBe("last")
  expect(submit('<input id="a"><input id="last">')).toBe("last")

  // Errors that arrive a moment later are found as well.
  document.body.innerHTML = '<form><input id="a"><input id="last"></form>'
  const submitted = () => document.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true }))
  submitted()
  vi.advanceTimersByTime(50)
  document.getElementById("a")!.setAttribute("aria-invalid", "true")
  vi.advanceTimersByTime(50)
  expect(document.activeElement!.id).toBe("a")

  // Somebody who has already gone on is left alone.
  for (const type of ["input", "keydown", "mousedown"]) {
    submitted()
    const last = document.getElementById("last")!
    last.focus()
    last.dispatchEvent(new Event(type, { bubbles: true }))
    vi.advanceTimersByTime(300)
    expect(document.activeElement!.id).toBe("last")
  }
  vi.useRealTimers()
})
