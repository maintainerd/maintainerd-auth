import { useState } from "react"
import { expect, it } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { PageTitle } from "./PageTitle"

function Pages() {
  const [name, setName] = useState("")
  return (
    <>
      <PageTitle />
      <main>{name && <h1>{name}</h1>}</main>
      <button onClick={() => setName("Users")}>users</button>
      <button onClick={() => setName("Roles")}>roles</button>
    </>
  )
}

it("names the tab after the heading and announces the next page (UIX-341)", async () => {
  const user = userEvent.setup()
  const { container } = renderWithProviders(<Pages />)
  await waitFor(() => expect(document.title).toBe("Maintainerd"))
  const announcer = container.querySelector("[aria-live]")

  await user.click(screen.getByRole("button", { name: "users" }))
  await waitFor(() => expect(document.title).toBe("Users – Maintainerd"))
  expect(announcer).toBeEmptyDOMElement()

  await user.click(screen.getByRole("button", { name: "roles" }))
  await waitFor(() => expect(document.title).toBe("Roles – Maintainerd"))
  expect(announcer).toHaveTextContent("Roles")
})
