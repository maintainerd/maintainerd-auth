import { screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"
import { AUTH_UI_TEMPLATES, DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION, SPLIT_SHOWCASE_VISUAL_STYLES } from "@/lib/branding/authUiTemplates"
import { DEFAULT_LOGIN_PAGE_PREVIEWS } from "@/lib/branding/loginPageContent"
import { renderWithProviders } from "@/test/utils"
import { SignInPreview, type SignInPreviewProps } from "./SignInPreview"

const PAGES = Object.values(DEFAULT_LOGIN_PAGE_PREVIEWS)
const splitShowcase = AUTH_UI_TEMPLATES.find(({ previewVariant }) => previewVariant === "split-showcase")!

const show = (props: Partial<SignInPreviewProps> = {}) => {
  const { container } = renderWithProviders(
    <SignInPreview
      theme={{ mode: "light" }}
      brand={{ logoLabel: "Harbor Books", showLogoLabel: true }}
      template={AUTH_UI_TEMPLATES[0]}
      page={PAGES[0]}
      presentation={DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION}
      label="Preview of the sign-in page"
      {...props}
    />,
  )
  return container
}

describe("SignInPreview", () => {
  it.each(PAGES.map((page) => [page.id, page] as const))("draws the page %s with its title, on a desktop and a phone", (_, page) => {
    for (const isPhone of [false, true]) expect(show({ page, isPhone })).toHaveTextContent(page.title)
  })

  it.each(AUTH_UI_TEMPLATES.map((template) => [template.id, template] as const))("draws the layout %s with the name of the company", (_, template) => {
    expect(show({ template })).toHaveTextContent("Harbor Books")
    expect(screen.getByRole("img", { name: "Preview of the sign-in page" })).toBeInTheDocument()
  })

  it("draws every picture panel differently", () => {
    const panels = SPLIT_SHOWCASE_VISUAL_STYLES.map(({ value }) =>
      show({ template: splitShowcase, presentation: { ...DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION, splitShowcaseVisualStyle: value } }).innerHTML)
    expect(new Set(panels).size).toBe(SPLIT_SHOWCASE_VISUAL_STYLES.length)
  })

  it("shows the company's own picture, beside the form and above it on a phone", () => {
    const presentation = { ...DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION, splitShowcaseVisualStyle: "image" as const, splitShowcaseImageUrl: "https://acme.test/shop.png" }
    for (const isPhone of [false, true]) {
      expect(show({ template: splitShowcase, presentation, isPhone }).querySelector('img[src="https://acme.test/shop.png"]')).not.toBeNull()
    }
  })

  it("never puts the Maintainerd shield behind another company's logo", () => {
    const presentation = { ...DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION, splitShowcaseVisualStyle: "layered-shield" as const }
    const own = show({ template: splitShowcase, presentation, brand: { logoLabel: "Harbor Books", showLogoLabel: true, logoUrl: "https://acme.test/logo.png" } })
    const ours = show({ template: splitShowcase, presentation })
    expect(own.querySelectorAll("svg").length).toBeLessThan(ours.querySelectorAll("svg").length)
  })
})
