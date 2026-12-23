// A throwaway SMTP server for the e2e stack: the test transport for email. The
// backend's SMTP provider is pointed at it (lib/qa/mail.ts), and every message
// is written as JSON to .stack/mail/, where specs read it by recipient. It
// speaks just enough SMTP (no TLS, no AUTH) and delivers nothing anywhere.
//
//   node scripts/smtp-sink.mjs [port]
import { randomBytes } from 'node:crypto'
import { mkdirSync, rmSync, writeFileSync } from 'node:fs'
import net from 'node:net'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const port = Number(process.argv[2] ?? process.env.MAIL_SINK_PORT ?? 4025)
const dir = join(dirname(fileURLToPath(import.meta.url)), '..', '.stack', 'mail')
rmSync(dir, { recursive: true, force: true })
mkdirSync(dir, { recursive: true })

const server = net.createServer((socket) => {
  let buffer = ''
  let data = null
  let from = ''
  let to = []
  socket.write('220 sink.e2e.test ESMTP\r\n')
  socket.on('error', () => {})
  socket.on('data', (chunk) => {
    buffer += chunk.toString('latin1')
    for (;;) {
      if (data !== null) {
        const end = buffer.indexOf('\r\n.\r\n')
        if (end < 0) return
        data += buffer.slice(0, end)
        buffer = buffer.slice(end + 5)
        const name = `${String(Date.now()).padStart(15, '0')}-${randomBytes(3).toString('hex')}.json`
        writeFileSync(join(dir, name), JSON.stringify({ from, to, raw: Buffer.from(data, 'latin1').toString('utf8') }))
        data = null
        socket.write('250 OK queued\r\n')
        continue
      }
      const eol = buffer.indexOf('\r\n')
      if (eol < 0) return
      const line = buffer.slice(0, eol)
      buffer = buffer.slice(eol + 2)
      const verb = line.slice(0, 4).toUpperCase()
      if (verb === 'EHLO' || verb === 'HELO') socket.write('250 sink.e2e.test\r\n')
      else if (verb === 'MAIL') {
        from = /<([^>]*)>/.exec(line)?.[1] ?? ''
        to = []
        socket.write('250 OK\r\n')
      } else if (verb === 'RCPT') {
        const rcpt = /<([^>]*)>/.exec(line)?.[1] ?? ''
        // A recipient that starts with "reject-" is refused, to exercise a delivery failure (C-INV-09).
        if (rcpt.toLowerCase().startsWith('reject-')) socket.write('550 mailbox unavailable\r\n')
        else {
          to.push(rcpt)
          socket.write('250 OK\r\n')
        }
      } else if (verb === 'DATA') {
        data = ''
        socket.write('354 end with <CRLF>.<CRLF>\r\n')
      } else if (verb === 'RSET' || verb === 'NOOP') socket.write('250 OK\r\n')
      else if (verb === 'QUIT') {
        socket.end('221 bye\r\n')
        return
      } else socket.write('502 not implemented\r\n')
    }
  })
})
server.listen(port, '127.0.0.1', () => console.log(`smtp sink on 127.0.0.1:${port}, writing ${dir}`))
