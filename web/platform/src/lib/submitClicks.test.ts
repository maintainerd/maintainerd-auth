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
    vi.advanceTimersByTime(100)
    return document.activeElement!.id
  }

  expect(submit('<input id="a"><input id="b" aria-invalid="true"><input id="last" aria-invalid="true">')).toBe("b")
  expect(submit('<div aria-invalid="true"><button id="combo"></button></div><input id="last">')).toBe("combo")
  expect(submit('<input id="a"><input id="last" aria-invalid="true">')).toBe("last")
  expect(submit('<input id="a"><input id="last">')).toBe("last")
  vi.useRealTimers()
})
