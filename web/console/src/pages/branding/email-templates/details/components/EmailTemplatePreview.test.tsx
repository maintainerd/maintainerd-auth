import { describe, it, expect } from "vitest"
import { render, screen } from "@testing-library/react"
import { EmailTemplatePreview } from "./EmailTemplatePreview"
import type { EmailTemplate } from "@/services/api/email-templates/types"

describe("EmailTemplatePreview (UIX-020)", () => {
  it("renders the template in a fully sandboxed frame, not in the console DOM", () => {
    const html = '<style>body{display:none}</style><p>Hello</p><img src=x onerror="alert(1)"><script>alert(2)</script>'
    const { container } = render(<EmailTemplatePreview template={{ bodyHtml: html } as EmailTemplate} />)

    const frame = screen.getByTitle("Email template preview") as HTMLIFrameElement
    expect(frame.getAttribute("sandbox")).toBe("")
    const doc = frame.getAttribute("srcdoc") ?? ""
    expect(doc).toContain("<p>Hello</p>")
    expect(doc).not.toContain("<script")
    expect(doc).not.toContain("onerror")
    // Nothing from the template lands in the console's own document.
    expect(container.querySelector("style")).toBeNull()
  })
})
