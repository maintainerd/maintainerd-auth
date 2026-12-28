import { useState } from "react"
import { describe, expect, it } from "vitest"
import { act, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { createMemoryRouter, Link, Outlet, RouterProvider, useNavigate } from "react-router-dom"
import { askToLeave, holdNavigation } from "../lib/unsavedChanges"
import { useLeaveBlocker } from "./useLeaveBlocker"
import { useUnsavedChangesGuard } from "./useUnsavedChangesGuard"

function Root() {
  useLeaveBlocker()
  return (
    <>
      <Link to="/menu">menu</Link>
      <Link to="/form?tab=2">tab</Link>
      <Outlet />
    </>
  )
}

function Form() {
  const [text, setText] = useState("")
  const navigate = useNavigate()
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(text !== "")
  return (
    <>
      <input aria-label="text" value={text} onChange={(e) => setText(e.target.value)} />
      <button onClick={() => guard(() => navigate("/list"))}>cancel</button>
      {isPromptOpen && (
        <div role="alertdialog" aria-label="unsaved">
          <button onClick={confirmLeave}>leave</button>
          <button onClick={cancelLeave}>stay</button>
        </div>
      )}
    </>
  )
}

async function openForm(typed = "x") {
  const router = createMemoryRouter(
    [{ element: <Root />, children: [{ path: "/form", element: <Form /> }, { path: "*", element: <p>elsewhere</p> }] }],
    { initialEntries: ["/before", "/form"], initialIndex: 1 },
  )
  render(<RouterProvider router={router} />)
  if (typed) await userEvent.type(screen.getByLabelText("text"), typed)
  return router
}

const click = (name: string) => userEvent.click(screen.getByText(name))
const at = (router: Awaited<ReturnType<typeof openForm>>) => router.state.location.pathname + router.state.location.search

describe("useLeaveBlocker (UIX-365)", () => {
  it("asks before a menu link drops unsaved text: stay keeps it, leave goes on", async () => {
    const router = await openForm()
    await click("menu")
    expect(at(router)).toBe("/form")
    await click("stay")
    expect(screen.getByLabelText("text")).toHaveValue("x")
    expect(screen.queryByRole("alertdialog")).toBeNull()

    await click("menu")
    await click("leave")
    expect(at(router)).toBe("/menu")
  })

  it("asks when the browser goes back", async () => {
    const router = await openForm()
    await act(() => router.navigate(-1))
    expect(screen.getByRole("alertdialog")).toBeInTheDocument()
    await click("leave")
    expect(at(router)).toBe("/before")
  })

  it("asks once when the form's own Cancel is confirmed", async () => {
    const router = await openForm()
    await click("cancel")
    await click("leave")
    expect(at(router)).toBe("/list")
  })

  it("lets a clean form, a change within the page and the app's own move pass", async () => {
    const clean = await openForm("")
    await click("menu")
    expect(at(clean)).toBe("/menu")

    document.body.innerHTML = ""
    const router = await openForm()
    await click("tab")
    expect(at(router)).toBe("/form?tab=2")
    await new Promise((resolve) => setTimeout(resolve, 5))
    await act(() => router.navigate("/after-save"))
    expect(at(router)).toBe("/after-save")
  })

  it("holds nothing for a form that was left but is still on screen", async () => {
    const router = await openForm("")
    const release = holdNavigation("/form", () => {})
    await act(() => router.navigate("/after-save"))
    await act(() => router.navigate(-1))
    expect(at(router)).toBe("/form")
    release()
  })

  it("lets the person go when the form closed meanwhile", () => {
    let left = false
    askToLeave("/form", () => { left = true }, () => {})
    expect(left).toBe(true)
  })
})
