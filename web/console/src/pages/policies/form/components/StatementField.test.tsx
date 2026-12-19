import { describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useForm } from "react-hook-form"
import { seriousA11yViolations } from "@maintainerd/auth-platform/test/axe"
import { renderWithProviders } from "@/test/utils"
import type { PolicyFormData } from "@/lib/validations"
import { StatementField } from "./StatementField"

function Harness({ errors = {}, onRemove = vi.fn(), resources = ["auth:*", "auth:users"], actions = ["users:read", "users:write"] }: {
  errors?: Record<string, unknown>
  onRemove?: () => void
  resources?: string[]
  actions?: string[]
}) {
  const { control } = useForm<PolicyFormData>({
    defaultValues: { document: { statement: [{ effect: "allow", resource: resources, action: actions }] } } as PolicyFormData,
  })
  return (
    <StatementField
      statementIndex={0}
      control={control}
      errors={errors as never}
      isLoading={false}
      canRemove
      onRemove={onRemove}
    />
  )
}

describe("StatementField", () => {
  it("names the Effect select and every entry remove button (UIX-241)", async () => {
    const { container } = renderWithProviders(<Harness />)
    expect(screen.getByRole("combobox", { name: /effect/i })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Remove resource 1" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Remove resource 2" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Remove action 1" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Remove action 2" })).toBeInTheDocument()
    expect(await seriousA11yViolations(container)).toEqual([])
  })

  it("removes the entry its button names", async () => {
    renderWithProviders(<Harness />)
    await userEvent.setup().click(screen.getByRole("button", { name: "Remove resource 2" }))
    expect(screen.queryByRole("button", { name: /remove resource/i })).not.toBeInTheDocument()
    expect(screen.queryByDisplayValue("auth:users")).not.toBeInTheDocument()
  })

  it("shows an empty entry's message and marks only that input invalid (UIX-242)", () => {
    const errors = {
      document: {
        statement: [
          {
            resource: [undefined, { type: "required", message: "Resource cannot be empty" }],
            action: [{ type: "required", message: "Action cannot be empty" }],
          },
        ],
      },
    }
    renderWithProviders(<Harness errors={errors} />)
    expect(screen.getByText("Resource cannot be empty")).toBeInTheDocument()
    expect(screen.getByText("Action cannot be empty")).toBeInTheDocument()
    expect(screen.getByDisplayValue("auth:*")).not.toHaveAttribute("aria-invalid")
    expect(screen.getByDisplayValue("auth:users")).toHaveAttribute("aria-invalid", "true")
    expect(screen.getByDisplayValue("users:read")).toHaveAttribute("aria-invalid", "true")
  })

  it("still shows the list-level message", () => {
    const errors = { document: { statement: [{ resource: { type: "min", message: "At least one resource is required" } }] } }
    renderWithProviders(<Harness errors={errors} />)
    expect(screen.getByText("At least one resource is required")).toBeInTheDocument()
  })
})
