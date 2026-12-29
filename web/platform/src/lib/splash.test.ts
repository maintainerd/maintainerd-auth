import { beforeEach, describe, expect, it, vi } from "vitest"
import { holdSplash, markThemeReady, rememberPageBackground } from "./splash"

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

  it("remembers the page colour of the apps when a theme has none for the sign-in page", () => {
    document.documentElement.style.setProperty("--background", "#f6f8fb")
    rememberPageBackground()
    expect(localStorage.getItem("m9d_page_bg")).toBe("#f6f8fb")
  })

  it("takes the colour of the theme once it is known", () => {
    markThemeReady()
    expect(document.documentElement).toHaveAttribute("data-theme-ready")
  })

  it("carries on when storage is off or the page has no loading screen", async () => {
    const off = vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => { throw new Error("denied") })
    expect(rememberPageBackground).not.toThrow()
    off.mockRestore()
    document.body.innerHTML = ""
    holdSplash()()
    await settle()
    expect(document.getElementById("splash")).toBeNull()
  })
})
