import { describe, expect, it } from "vitest"

import { brandDetail, brandLabel } from "./brandNames"

describe("brandLabel", () => {
  it.each([
    ["Maintainerd", "Maintainerd", "Maintainerd"],
    ["Maintainerd", "Acme", "Acme"],
    ["Maintainerd-Auth", "Acme", "Acme"],
    ["Acme Login", "Acme", "Acme Login"],
    ["", "Acme", "Acme"],
    [null, null, "Maintainerd"],
    ["Maintainerd-Auth", "Maintainerd", "Maintainerd-Auth"],
  ])("label %s with company %s reads %s", (label, company, expected) => {
    expect(brandLabel(label, company)).toBe(expected)
  })

  it("uses the fallback of the app when nothing is set", () => {
    expect(brandLabel(undefined, "", "Maintainerd-Auth")).toBe("Maintainerd-Auth")
  })
})

describe("brandDetail", () => {
  it("drops the product line only for a company of its own", () => {
    expect(brandDetail("Open-source Cloud Platform", "Acme")).toBe("")
    expect(brandDetail("Open-source Cloud Platform", "Maintainerd")).toBe("Open-source Cloud Platform")
    expect(brandDetail(" Staff only ", "Acme")).toBe("Staff only")
    expect(brandDetail(undefined, "Acme")).toBe("")
  })
})
