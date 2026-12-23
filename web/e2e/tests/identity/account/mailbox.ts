import { createServer, type Server } from 'node:net'
import { expect } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// A throwaway SMTP sink standing in for the tenant's mail server. The stack has
// no mail provider, so a spec that needs an emailed code points the tenant's
// email config at this listener (the development build lets the outbound policy
// reach loopback) and reads the message it receives. Specs that use it run
// serially in one worker, since the email config is one row per tenant.

export interface Mail {
  to: string
  subject: string
  body: string
}

export class Mailbox {
  readonly mails: Mail[] = []
  private server?: Server
  port = 0

  async start(): Promise<void> {
    this.server = createServer((socket) => {
      let data = false
      let buffer = ''
      let to = ''
      socket.write('220 sink ESMTP\r\n')
      socket.on('data', (chunk) => {
        buffer += chunk.toString('utf8')
        for (;;) {
          if (data) {
            const end = buffer.indexOf('\r\n.\r\n')
            if (end < 0) return
            const raw = buffer.slice(0, end)
            buffer = buffer.slice(end + 5)
            data = false
            this.mails.push(parse(to, raw))
            socket.write('250 queued\r\n')
            continue
          }
          const eol = buffer.indexOf('\r\n')
          if (eol < 0) return
          const line = buffer.slice(0, eol)
          buffer = buffer.slice(eol + 2)
          const verb = line.slice(0, 4).toUpperCase()
          if (verb === 'EHLO' || verb === 'HELO') socket.write('250 sink\r\n')
          else if (verb === 'MAIL') socket.write('250 ok\r\n')
          else if (verb === 'RCPT') {
            to = /<([^>]*)>/.exec(line)?.[1] ?? ''
            socket.write('250 ok\r\n')
          } else if (verb === 'DATA') {
            data = true
            socket.write('354 go\r\n')
          } else if (verb === 'QUIT') {
            socket.write('221 bye\r\n')
            socket.end()
          } else socket.write('250 ok\r\n')
        }
      })
      socket.on('error', () => undefined)
    })
    await new Promise<void>((resolve) => this.server!.listen(0, '127.0.0.1', resolve))
    this.port = (this.server!.address() as { port: number }).port
  }

  /** Points the tenant's email delivery at this sink. */
  async configure(operator: Operator): Promise<void> {
    await operator.api('PUT', '/api/v1/email-config', {
      provider: 'smtp',
      host: '127.0.0.1',
      port: this.port,
      encryption: 'none',
      from_address: 'noreply@e2e.test',
      from_name: 'QA',
    })
  }

  async stop(): Promise<void> {
    await new Promise<void>((resolve) => (this.server ? this.server.close(() => resolve()) : resolve()))
  }

  /** How many mails have arrived so far: pass it to `waitFor` to ignore everything before. */
  mark(): number {
    return this.mails.length
  }

  /** The newest mail sent to `to` after `since` (a `mark()`), once it has arrived. */
  async waitFor(to: string, since = 0): Promise<Mail> {
    let found: Mail | undefined
    await expect
      .poll(() => (found = this.mails.slice(since).reverse().find((m) => m.to.toLowerCase() === to.toLowerCase())) !== undefined, {
        message: `no mail for ${to}`,
      })
      .toBe(true)
    return found!
  }

  /** How many mails after `since` went to `to`. */
  countFor(to: string, since = 0): number {
    return this.mails.slice(since).filter((m) => m.to.toLowerCase() === to.toLowerCase()).length
  }
}

function parse(to: string, raw: string): Mail {
  const [head, ...rest] = raw.split('\r\n\r\n')
  const unfolded = head.replace(/\r\n[ \t]+/g, ' ')
  const subject = /^Subject:\s*(.*)$/im.exec(unfolded)?.[1] ?? ''
  return { to, subject, body: decodeQuotedPrintable(rest.join('\r\n\r\n')) }
}

function decodeQuotedPrintable(text: string): string {
  return text.replace(/=\r?\n/g, '').replace(/=([0-9A-F]{2})/gi, (_, h: string) => String.fromCharCode(parseInt(h, 16)))
}

/** The first run of exactly `digits` digits in the mail body. */
export function codeIn(mail: Mail, digits = 6): string {
  // MIME boundaries and part headers are random hex: look at the text of the parts only.
  const text = mail.body
    .split(/\r?\n/)
    .filter((line) => !line.startsWith('--') && !/^Content-/i.test(line))
    .join('\n')
    .replace(/<[^>]+>/g, ' ')
  const match = new RegExp(`(?<!\\d)\\d{${digits}}(?!\\d)`).exec(text)
  if (!match) throw new Error(`no ${digits}-digit code in: ${mail.body.slice(0, 300)}`)
  return match[0]
}
