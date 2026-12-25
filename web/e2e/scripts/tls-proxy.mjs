// TLS edge for the Playwright stack, the role nginx plays in examples/quickstart:
// the backend builds every frontend URL as https://<host>, so the browser must
// reach the SPAs over HTTPS. Terminates TLS on each listen port and forwards to
// the binary's plain-HTTP SPA port, keeping the Host header (tenant routing).
// A target of `rp` instead answers every path with a static page: the stand-in
// relying party the specs redirect to (page.route cannot catch a server-side
// redirect, so its origin has to exist). Node built-ins only.
import { readFileSync } from 'node:fs'
import { request } from 'node:http'
import { createServer } from 'node:https'

const [cert, key, ...pairs] = process.argv.slice(2)
if (!cert || !key || pairs.length === 0) {
  console.error('usage: tls-proxy.mjs <cert.pem> <key.pem> <listen>:<target|rp>...')
  process.exit(2)
}
const tls = { cert: readFileSync(cert), key: readFileSync(key) }

for (const pair of pairs) {
  const [listen, target] = pair.split(':')
  const server = createServer(tls, (req, res) => {
    if (target === 'rp') {
      res.writeHead(200, { 'content-type': 'text/html' })
      res.end('<!doctype html><title>Relying party</title><h1>Relying party</h1>')
      return
    }
    const upstream = request(
      {
        host: '127.0.0.1',
        port: Number(target),
        method: req.method,
        path: req.url,
        // Appends the peer like nginx's $proxy_add_x_forwarded_for, so a spec can
        // act as its own client IP (the per-IP login budget), as tests/e2e does.
        headers: {
          ...req.headers,
          'x-forwarded-proto': 'https',
          'x-forwarded-for': [req.headers['x-forwarded-for'], req.socket.remoteAddress].filter(Boolean).join(', '),
        },
      },
      (up) => {
        res.writeHead(up.statusCode ?? 502, up.headers)
        up.pipe(res)
      },
    )
    upstream.on('error', () => {
      if (!res.headersSent) res.writeHead(502)
      res.end()
    })
    req.pipe(upstream)
  })
  // Node closes an idle connection after 5 s. A client that reuses it at that
  // moment gets "socket hang up", so outlast every pause within a spec.
  server.keepAliveTimeout = 120_000
  server.listen(Number(listen), '127.0.0.1', () => console.log(`tls-proxy https://localhost:${listen} -> ${target}`))
}
