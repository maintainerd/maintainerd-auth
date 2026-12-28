import type { ReactNode } from "react"
import { expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import * as mfa from "@/services/api/mfa"
import type { MFAStatusResponse } from "@/services/api/mfa"
import BackupCodesPage from "./BackupCodesPage"

vi.mock("@/components/layout/AccountLayout", () => ({ default: ({ children }: { children: ReactNode }) => <div>{children}</div> }))
vi.mock("@/services/api/mfa", { spy: true })

// AUN-038
it("makes the first set for somebody who never had one, hidden until asked for", async () => {
  vi.mocked(mfa.fetchMFAStatus).mockResolvedValue({ backup_codes_count: 0 } as MFAStatusResponse)
  vi.mocked(mfa.regenerateBackupCodes).mockResolvedValue({ codes: ["abcde-fghjk"] })
  const user = userEvent.setup({ pointerEventsCheck: 0 })
  renderWithProviders(<BackupCodesPage />)

  await user.click(await screen.findByRole("button", { name: "Generate codes" }))
  await user.click(await screen.findByRole("button", { name: /reveal/i }))
  expect(screen.getByText("abcde-fghjk")).toBeInTheDocument()
  await user.click(screen.getByRole("button", { name: "Done" }))
  expect(screen.queryByText("abcde-fghjk")).not.toBeInTheDocument()
})
