import { describe, expect, it } from "vitest"
import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { CONTENT_ID, SkipLink } from "./SkipLink"

describe("SkipLink", () => {
  it("is the first Tab stop and moves the focus to the page, not the address", async () => {
    render(<><SkipLink>Skip to content</SkipLink><button>menu</button><main id={CONTENT_ID} tabIndex={-1}><button>page</button></main></>)
    await userEvent.tab()
    expect(screen.getByRole("link", { name: "Skip to content" })).toHaveFocus()
    await userEvent.keyboard("{Enter}")
    expect(screen.getByRole("main")).toHaveFocus()
    expect(window.location.hash).toBe("")
    await userEvent.tab()
    expect(screen.getByRole("button", { name: "page" })).toHaveFocus()
  })

  it("does nothing on a page without content yet", async () => {
    render(<SkipLink>Skip to content</SkipLink>)
    await userEvent.click(screen.getByRole("link"))
    expect(window.location.hash).toBe("")
  })
})
