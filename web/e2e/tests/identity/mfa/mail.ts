import { createServer, type Server } from 'node:net'
import { expect } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'

// A minimal SMTP sink: the stack has no mail provider, so the lane points the
// tenant's email delivery at this server and reads the codes it receives, as a
// person reads their inbox. The development build allows a plain loopback relay
// (encryption "none", loopback dial), nothing else.

export interface Mail {
  to: string
  subject: string
  body: string
}

export class MailSink {
  readonly mails: Mail[] = []
  private server?: Server
  port = 0

  async start(): Promise<void> {
    this.server = createServer((socket) => {
      let inData = false
      let to = ''
      let data = ''
      let buffer = ''
      socket.write('220 sink ESMTP\r\n')
      socket.on('data', (chunk) => {
        buffer += chunk.toString('utf8')
        let index: number
        while ((index = buffer.indexOf('\r\n')) >= 0) {
          const line = buffer.slice(0, index)
          buffer = buffer.slice(index + 2)
          if (inData) {
            if (line === '.') {
              inData = false
              const [head, ...rest] = data.split('\r\n\r\n')
              const subject = /^Subject: (.*)$/im.exec(head)?.[1] ?? ''
              this.mails.push({ to, subject, body: rest.join('\r\n\r\n') })
              data = ''
              socket.write('250 OK\r\n')
            } else {
              data += (line.startsWith('..') ? line.slice(1) : line) + '\r\n'
            }
            continue
          }
          const command = line.slice(0, 4).toUpperCase()
          if (command === 'EHLO') socket.write('250-sink\r\n250 8BITMIME\r\n')
          else if (command === 'HELO') socket.write('250 sink\r\n')
          else if (command === 'MAIL') socket.write('250 OK\r\n')
          else if (command === 'RCPT') {
            to = /<([^>]*)>/.exec(line)?.[1] ?? ''
            socket.write('250 OK\r\n')
          } else if (command === 'DATA') {
            inData = true
            data = ''
            socket.write('354 go\r\n')
          } else if (command === 'QUIT') socket.end('221 bye\r\n')
          else socket.write('250 OK\r\n')
        }
      })
      socket.on('error', () => undefined)
    })
    await new Promise<void>((resolve) => this.server!.listen(0, '127.0.0.1', resolve))
    this.port = (this.server.address() as { port: number }).port
  }

  async stop(): Promise<void> {
    await new Promise<void>((resolve) => (this.server ? this.server.close(() => resolve()) : resolve()))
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

  /** Waits for a mail to `to` after `since` mails and returns its 6-digit code. */
  async codeFor(to: string, since: number): Promise<string> {
    let code = ''
    await expect
      .poll(
        () => {
          const mail = this.mails.slice(since).find((m) => m.to.toLowerCase() === to.toLowerCase() && /\b\d{6}\b/.test(decode(m.body)))
          if (!mail) return false
          code = /(?<![#\w])(\d{6})(?!\w)/.exec(decode(mail.body))?.[1] ?? ''
          return code !== ''
        },
        { message: `no code mailed to ${to}`, timeout: 15_000 },
      )
      .toBe(true)
    return code
  }
}

/** Undoes quoted-printable soft breaks and escapes so a code split across lines still reads. */
function decode(body: string): string {
  return body.replace(/=\r\n/g, '').replace(/=([0-9A-F]{2})/g, (_, h: string) => String.fromCharCode(parseInt(h, 16)))
}
