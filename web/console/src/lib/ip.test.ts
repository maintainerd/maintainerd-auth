import { describe, it, expect } from "vitest"
import { isIpOrCidr } from "./ip"

describe("isIpOrCidr (UIX-010, TEN-021)", () => {
  it.each(["192.168.1.1", "10.0.0.0/8", "0.0.0.0/0", "2001:db8::/32", "::1", "2001:db8::1", "fe80::/10", "::/0"])(
    "accepts %s",
    (v) => expect(isIpOrCidr(v)).toBe(true),
  )
  it.each(["256.1.1.1", "10.0.0.0/33", "2001:db8::/129", "2001:db8:::1", "1.2.3", "abc", "", "10.0.0.0/8/8", "[::1]", "fe80::1%eth0"])(
    "refuses %s",
    (v) => expect(isIpOrCidr(v)).toBe(false),
  )
})
