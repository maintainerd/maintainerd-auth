/** Backend keys as a person reads them: `issuer_url` → `issuer URL`. */
export function fieldWords(key: string): string {
  return key.replace(/[_.]+/g, " ").trim().replace(/\b(url|uri|id|api|ttl|mfa|html)(s?)\b/gi, (_, word: string, plural: string) => word.toUpperCase() + plural.toLowerCase())
}

const upperFirst = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

export const fieldLabel = (key: string) => upperFirst(fieldWords(key))

/** A server message without the raw key it is about: "issuer_url must be…" → "Issuer URL must be…". */
export function spellField(message: string, key: string): string {
  if (!key.includes("_")) return message
  const spelled = message.replace(new RegExp(`\\b${key.replace(/[^\w]/g, "\\$&")}\\b`, "g"), fieldWords(key))
  return message.startsWith(key) ? upperFirst(spelled) : spelled
}

/** The same for a message that comes without field details and opens with a key. */
export function spellLeadingField(message: string): string {
  const key = /^[a-z]+(?:_[a-z]+)+(?= )/.exec(message)?.[0]
  return key ? spellField(message, key) : message
}
