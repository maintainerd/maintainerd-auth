import { expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import { getCoreRowModel, useReactTable } from "@tanstack/react-table"
import { renderWithProviders } from "@/test/utils"
import { DataTable } from "@/components/data-table"
import type { Invite } from "@/services/api/invites/types"
import { inviteColumns } from "./InviteColumns"

vi.mock("./InviteActions", () => ({ InviteActions: () => null }))

const invite = (values: Partial<Invite>) => ({ invited_email: "", status: "pending", created_at: "2026-01-01T00:00:00Z", ...values }) as Invite

function Invites() {
  const table = useReactTable({
    data: [invite({ invite_id: "1", invited_email: "bill@initech.test" }), invite({ invite_id: "2", invited_email: "ada@acme.test", registration_flow_name: "beta-testers" })],
    columns: inviteColumns,
    getCoreRowModel: getCoreRowModel(),
  })
  return <DataTable table={table} columnCount={inviteColumns.length} />
}

it("shows who is invited, and through which registration flow", () => {
  renderWithProviders(<Invites />)
  expect(screen.getByRole("row", { name: /bill@initech\.test.*Pending.*Default registration/ })).toBeInTheDocument()
  expect(screen.getByRole("row", { name: /ada@acme\.test.*beta-testers/ })).toBeInTheDocument()
})
