import { describe, it, expect } from "vitest"
import { webhookSchema } from "./webhookSchema"

const valid = { url: "https://hooks.example.com/x", description: "", subscribeAll: true, maxRetries: 3, timeoutSeconds: 10, status: "active" }

describe("webhookSchema url", () => {
  it("accepts https", async () => {
    await expect(webhookSchema.validate(valid)).resolves.toBeTruthy()
  })

  it("refuses http with the https message (UIX-287)", async () => {
    await expect(webhookSchema.validate({ ...valid, url: "http://hooks.example.com/x" })).rejects.toThrow(/https/i)
  })

  it("refuses a non-URL with the URL message", async () => {
    await expect(webhookSchema.validate({ ...valid, url: "not a url" })).rejects.toThrow(/valid URL/i)
  })
})
