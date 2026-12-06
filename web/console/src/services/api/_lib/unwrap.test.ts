import { describe, it, expect } from "vitest"
import { unwrap, assertSuccess } from "./unwrap"
import { ApiError } from "../client"
import type { ApiResponse } from "../types"

describe("unwrap", () => {
  it("returns data on success", () => {
    const res: ApiResponse<number> = { success: true, data: 42 }
    expect(unwrap(res, "components.services.failed.fetchUsers")).toBe(42)
  })

  it("returns falsy-but-valid payloads (empty array, 0)", () => {
    expect(unwrap({ success: true, data: [] } as ApiResponse<unknown[]>, "components.services.failed.fetchUsers")).toEqual([])
    expect(unwrap({ success: true, data: 0 } as ApiResponse<number>, "components.services.failed.fetchUsers")).toBe(0)
  })

  it("throws ApiError with the response message when not successful", () => {
    const res: ApiResponse<number> = { success: false, message: "boom" }
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow(ApiError)
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow("boom")
  })

  it("throws with a default action message when data is missing", () => {
    const res: ApiResponse<number> = { success: true }
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow("Failed to fetch users")
  })

  it("never turns a success envelope's message into the error", () => {
    const res: ApiResponse<number> = { success: true, message: "Fetched successfully" }
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow("Failed to fetch users")
  })

  it("falls back to a string error field on a failed envelope", () => {
    const res: ApiResponse<number> = { success: false, error: "Unknown domain" }
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow("Unknown domain")
  })

  it("ignores a structured error field", () => {
    const res: ApiResponse<number> = { success: false, error: { field: "x" } }
    expect(() => unwrap(res, "components.services.failed.fetchUsers")).toThrow("Failed to fetch users")
  })
})

describe("assertSuccess", () => {
  it("does not throw on success", () => {
    expect(() => assertSuccess({ success: true }, "components.services.failed.deleteUser")).not.toThrow()
  })

  it("throws ApiError with the message on failure", () => {
    expect(() => assertSuccess({ success: false, message: "nope" }, "components.services.failed.deleteUser")).toThrow("nope")
  })

  it("throws with a default action message when no message is present", () => {
    expect(() => assertSuccess({ success: false }, "components.services.failed.deleteUser")).toThrow("Failed to delete user")
  })
})
