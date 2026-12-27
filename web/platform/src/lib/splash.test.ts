import { beforeEach, describe, expect, it } from "vitest"
import { holdSplash, rememberPageBackground } from "./splash"

const settle = () => Promise.resolve()
const splash = () => document.getElementById("splash")!

describe("the loading screen (UIX-332)", () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="splash"></div>'
    document.documentElement.removeAttribute("style")
    localStorage.clear()
  })

  it("goes when the last wait ends", async () => {
    const boot = holdSplash()
    const page = holdSplash()
    boot()
    await settle()
    expect(splash()).toBeVisible()
    page()
    page()
    await settle()
    expect(splash()).not.toBeVisible()
  })

  it("stays up, untouched, when one wait hands over to the next", async () => {
    const element = splash()
    const first = holdSplash()
    first()
    const second = holdSplash()
    await settle()
    expect(splash()).toBe(element)
    expect(element).toBeVisible()
    second()
    await settle()
    expect(element).not.toBeVisible()
  })

  it("remembers the themed page colour, never one that would load a picture", () => {
    document.documentElement.style.setProperty("--md-auth-page-bg", "#101418")
    rememberPageBackground()
    expect(localStorage.getItem("m9d_page_bg")).toBe("#101418")
    document.documentElement.style.setProperty("--md-auth-page-bg", "url(https://x.test/a.png)")
    rememberPageBackground()
    expect(localStorage.getItem("m9d_page_bg")).toBeNull()
  })
})
