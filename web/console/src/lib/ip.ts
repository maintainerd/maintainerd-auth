const IPV4 = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/

function isIpv6(value: string): boolean {
  // The URL parser is a full IPv6 grammar; zone ids and brackets are refused
  // like Go's net.ParseIP does.
  if (!value.includes(":") || /[[\]%/]/.test(value)) return false
  try {
    new URL(`http://[${value}]/`)
    return true
  } catch {
    return false
  }
}

/**
 * Mirrors the backend's ipOrCIDR rule (TEN-021, `net.ParseIP` / `net.ParseCIDR`):
 * an IPv4 or IPv6 address, or a CIDR range (/0-32 or /0-128).
 */
export function isIpOrCidr(value: string): boolean {
  const [addr, prefix, extra] = value.trim().split("/")
  if (extra !== undefined || !addr) return false
  const v4 = IPV4.test(addr)
  if (!v4 && !isIpv6(addr)) return false
  if (prefix === undefined) return true
  if (!/^\d{1,3}$/.test(prefix)) return false
  return Number(prefix) <= (v4 ? 32 : 128)
}
