/** Names every new theme starts with. They stand for the product, not for the organization. */
const PRODUCT_NAMES = new Set(["Maintainerd", "Maintainerd-Auth"])
const PRODUCT_DETAILS = new Set(["Open-source Cloud Platform"])

/** The company name when it is the organization's own, else an empty text. */
function ownName(companyName: string | null | undefined): string {
  const name = companyName?.trim() ?? ""
  return PRODUCT_NAMES.has(name) ? "" : name
}

/**
 * The name shown beside the logo. A name the organization typed wins. The
 * product name a theme starts with gives way to the company name, so filling in
 * the company name is enough to make the pages read as the organization's own.
 */
export function brandLabel(
  label: string | null | undefined,
  companyName: string | null | undefined,
  fallback = "Maintainerd",
): string {
  const typed = label?.trim()
  if (typed && !PRODUCT_NAMES.has(typed)) return typed
  return ownName(companyName) || typed || companyName?.trim() || fallback
}

/** The small line under the name. The product's own line is dropped for a company of its own. */
export function brandDetail(
  detail: string | null | undefined,
  companyName: string | null | undefined,
): string {
  const typed = detail?.trim() ?? ""
  return ownName(companyName) && PRODUCT_DETAILS.has(typed) ? "" : typed
}
