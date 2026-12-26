import { readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect } from '@playwright/test'
import type { Operator } from './operator'

// The stack's test transport for email (scripts/smtp-sink.mjs): the backend's
// SMTP provider is pointed at a local sink that keeps each message as a file.
// A spec reads what a user's mailbox would hold; no provider is ever called.

export const MAIL_SINK_PORT = 4025
const MAIL_DIR = fileURLToPath(new URL('../../.stack/mail', import.meta.url))

export interface Mail {
  file: string
  to: string[]
  subject: string
  /** The decoded text and HTML parts joined (quoted-printable resolved). */
  body: string
  /** Every http(s) link in the body, the plain-text part first. HTML entities are resolved in the HTML part only, as a mail client does (PLT-024). */
  links: string[]
}

let configured = false

/** Points the system tenant's email delivery at the sink; idempotent, safe from parallel workers. */
export async function useMailSink(operator: Operator): Promise<void> {
  if (configured) return
  await operator.api('PUT', '/api/v1/email-config', {
    provider: 'smtp',
    host: '127.0.0.1',
    port: MAIL_SINK_PORT,
    username: '',
    password: '',
    from_address: 'noreply@e2e.test',
    from_name: 'E2E',
    encryption: 'none',
  })
  configured = true
}

function decodeQuotedPrintable(text: string): string {
  const joined = text.replace(/=\r?\n/g, '')
  const bytes: number[] = []
  for (let i = 0; i < joined.length; i++) {
    if (joined[i] === '=' && /^[0-9A-F]{2}$/i.test(joined.slice(i + 1, i + 3))) {
      bytes.push(parseInt(joined.slice(i + 1, i + 3), 16))
      i += 2
    } else bytes.push(...Buffer.from(joined[i]))
  }
  return Buffer.from(bytes).toString('utf8')
}

function parse(file: string): Mail {
  const stored = JSON.parse(readFileSync(`${MAIL_DIR}/${file}`, 'utf8')) as { to: string[]; raw: string }
  const raw = stored.raw
  const subjectRaw = /^Subject: (.*)$/im.exec(raw)?.[1] ?? ''
  const subject = /^=\?UTF-8\?q\?(.*)\?=$/i.test(subjectRaw)
    ? decodeQuotedPrintable(subjectRaw.replace(/^=\?UTF-8\?q\?/i, '').replace(/\?=$/, '').replace(/_/g, ' '))
    : subjectRaw
  // Each MIME part is "headers, blank line, body"; decode the body by its transfer encoding.
  const parts = raw.split(/\r?\n--[^\r\n]+\r?\n/).slice(1)
  const decoded = (parts.length ? parts : [raw]).map((part) => {
    const [head, ...rest] = part.split(/\r?\n\r?\n/)
    const body = rest.join('\n\n')
    const text = /quoted-printable/i.test(head) ? decodeQuotedPrintable(body) : /base64/i.test(head) ? Buffer.from(body, 'base64').toString('utf8') : body
    return { text, html: /text\/html/i.test(head) }
  })
  const body = decoded.map((part) => part.text).join('\n')
  const links = decoded.flatMap(({ text, html }) =>
    [...text.matchAll(/https?:\/\/[^\s"'<>)]+/g)].map((m) => (html ? m[0].replace(/&amp;/g, '&') : m[0]).replace(/[.,;]+$/, '')),
  )
  return { file, to: stored.to.map((t) => t.toLowerCase()), subject, body, links }
}

const parsed = new Map<string, Mail>()

/** Every message the sink holds, oldest first (parsed once per file). */
export function allMails(): Mail[] {
  let files: string[] = []
  try {
    files = readdirSync(MAIL_DIR).filter((f) => f.endsWith('.json')).sort()
  } catch {
    return []
  }
  return files.map((f) => {
    let mail = parsed.get(f)
    if (!mail) parsed.set(f, (mail = parse(f)))
    return mail
  })
}

/** Every message the sink holds for `address`, oldest first. */
export function mailsFor(address: string): Mail[] {
  let files: string[] = []
  try {
    files = readdirSync(MAIL_DIR).filter((f) => f.endsWith('.json')).sort()
  } catch {
    return []
  }
  return files.map(parse).filter((m) => m.to.includes(address.toLowerCase()))
}

export interface Mailbox {
  /** Waits for a message that arrived after the mailbox was opened and satisfies `match`; returns the newest. */
  next(match?: (mail: Mail) => boolean): Promise<Mail>
  /** Messages that arrived after the mailbox was opened. */
  fresh(): Mail[]
}

/**
 * Opens `address`'s mailbox at this moment: only mail that arrives afterwards
 * counts. (Seeding a user also sends it a "password changed" notice, so a spec
 * must not take whatever message is newest.)
 */
export function mailbox(address: string): Mailbox {
  const known = new Set(mailsFor(address).map((m) => m.file))
  const fresh = () => mailsFor(address).filter((m) => !known.has(m.file))
  return {
    fresh,
    async next(match = () => true) {
      let found: Mail | undefined
      await expect
        .poll(
          () => {
            found = fresh().filter(match).pop()
            return Boolean(found)
          },
          { message: `no matching email for ${address} in the test mailbox`, timeout: 15_000 },
        )
        .toBe(true)
      return found!
    },
  }
}

/** The mail carrying a link whose URL contains `part` (a reset, magic or invite link). */
export const hasLink = (part: string) => (mail: Mail) => mail.links.some((l) => l.includes(part))

/** The mail carrying a 6-digit code (verification and sign-in codes). */
export const hasCode = (mail: Mail) => /\b\d{6}\b/.test(mail.body.replace(/<[^>]+>/g, ' ').replace(/#[0-9a-f]{3,8}\b/gi, ''))

/** The first link in `mail` whose path contains `part`. */
export function linkIn(mail: Mail, part: string): string {
  const link = mail.links.find((l) => l.includes(part))
  if (!link) throw new Error(`no ${part} link in the mail "${mail.subject}"`)
  return link
}

/** The 6-digit code in a verification email. */
export function codeIn(mail: Mail): string {
  const m = /\b(\d{6})\b/.exec(mail.body.replace(/<[^>]+>/g, ' ').replace(/#[0-9a-f]{3,8}\b/gi, ''))
  if (!m) throw new Error(`no code in the mail "${mail.subject}"`)
  return m[1]
}
