const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export interface FirstOwner {
  kind: "invite" | "existing" | "later"
  email: string
  userId: string
}

export function isOwnerComplete({ kind, email, userId }: FirstOwner): boolean {
  if (kind === "invite") return EMAIL.test(email.trim())
  return kind === "later" || userId !== ""
}
