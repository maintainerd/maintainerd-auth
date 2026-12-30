import { expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { DASHBOARD_ROUTE } from "@/utils/postAuthRoute"
import NotFoundPage from "./NotFoundPage"

const navigate = vi.hoisted(() => vi.fn())
vi.mock("react-router-dom", async (original) => ({ ...(await original<typeof import("react-router-dom")>()), useNavigate: () => navigate }))

it("says that the page does not exist and leads back to the dashboard", async () => {
  renderWithProviders(<NotFoundPage />)
  expect(screen.getByRole("heading", { name: "Page not found" })).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button"))
  expect(navigate).toHaveBeenCalledWith(DASHBOARD_ROUTE, { replace: true })
})
