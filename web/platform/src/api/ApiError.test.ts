import { describe, expect, it } from "vitest"
import { ApiError } from "./ApiError"

const message = (text: string) => new ApiError({ message: text, status: 400 }).message

describe("ApiError (UIX-334)", () => {
  it("starts the server's words like a sentence and leaves field names alone", () => {
    expect(message("account is not active")).toBe("Account is not active")
    expect(message("display_name is required")).toBe("display_name is required")
    expect(message("SMS code expired")).toBe("SMS code expired")
    expect(message("")).toBe("")
  })
})
