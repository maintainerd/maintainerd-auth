import { describe, expect, it } from "vitest"
import i18n from "@/i18n"
import { data, translateNavSections } from "./constants"

const navSections = translateNavSections(data.navSections, i18n.t)
const allItemTitles = () => navSections.flatMap((section) => section.items.map((item) => item.title))

describe("sidebar navigation data", () => {
  it("keeps monitoring as one sidenav item with page-level tabs", () => {
    const operations = navSections.find((section) => section.label === "Operations")
    const monitoring = operations?.items.find((item) => item.title === "Monitoring")

    expect(monitoring).toMatchObject({
      title: "Monitoring",
      href: "/monitoring",
    })

    const itemTitles = allItemTitles()

    expect(itemTitles).not.toContain("Sign-in Logs")
    expect(itemTitles).not.toContain("Audit Log")
  })

  it("keeps user management as one sidenav item with page-level tabs", () => {
    const identity = navSections.find((section) => section.label === "Identity & Access")
    const userManagement = identity?.items.find((item) => item.title === "User Management")

    expect(userManagement).toMatchObject({
      title: "User Management",
      href: "/user-management",
      alsoActiveOn: ["/users", "/roles", "/invites"],
    })

    const itemTitles = allItemTitles()

    expect(itemTitles).not.toContain("Users")
    expect(itemTitles).not.toContain("Roles")
    expect(itemTitles).not.toContain("Invitations")
  })

  it("keeps authentication as one sidenav item with page-level tabs", () => {
    const identity = navSections.find((section) => section.label === "Identity & Access")
    const authentication = identity?.items.find((item) => item.title === "Authentication")

    expect(authentication).toMatchObject({
      title: "Authentication",
      href: "/authentication",
      alsoActiveOn: ["/providers/identity", "/registration-flows"],
    })

    const itemTitles = allItemTitles()

    expect(itemTitles).not.toContain("Identity Providers")
    expect(itemTitles).not.toContain("Registration")
  })

  it("keeps applications as one sidenav item with page-level tabs", () => {
    const applicationsSection = navSections.find((section) => section.label === "Applications & APIs")
    const applications = applicationsSection?.items.find((item) => item.title === "Applications")

    expect(applications).toMatchObject({
      title: "Applications",
      href: "/applications",
      alsoActiveOn: ["/clients", "/workload-identity"],
    })

    const itemTitles = allItemTitles()

    expect(itemTitles).not.toContain("Clients")
    expect(itemTitles).not.toContain("Workload Identity")
  })

  it("keeps APIs and resources as one sidenav item with page-level tabs", () => {
    const applicationsSection = navSections.find((section) => section.label === "Applications & APIs")
    const apisResources = applicationsSection?.items.find((item) => item.title === "APIs & Resources")

    expect(apisResources).toMatchObject({
      title: "APIs & Resources",
      href: "/apis-resources",
      alsoActiveOn: ["/services", "/apis", "/policies"],
    })

    const itemTitles = allItemTitles()

    expect(itemTitles).not.toContain("Services")
    expect(itemTitles).not.toContain("APIs")
    expect(itemTitles).not.toContain("Policies")
  })
})
