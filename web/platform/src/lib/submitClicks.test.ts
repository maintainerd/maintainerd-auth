import { expect, it } from "vitest"
import { keepSubmitClicks } from "./submitClicks"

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
