import { createReadStream, existsSync, statSync } from 'node:fs'
import { createServer, request as httpRequest } from 'node:http'
import { request as httpsRequest } from 'node:https'
import { extname, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const argumentsList = process.argv.slice(2)
const argument = (name, fallback) => {
  const index = argumentsList.indexOf(name)
  return index >= 0 ? argumentsList[index + 1] : fallback
}

const port = Number(argument('--port', '4174'))
const host = argument('--host', '0.0.0.0')
const gatewayValue = argument('--gateway', '')
const staticRoot = resolve(fileURLToPath(new URL('../dist', import.meta.url)))

if (!gatewayValue) throw new Error('--gateway is required, for example --gateway http://10.0.0.6')
const gateway = new URL(gatewayValue)
if (!['http:', 'https:'].includes(gateway.protocol)) throw new Error('Gateway must use HTTP or HTTPS.')
if (['localhost', '127.0.0.1', '::1'].includes(gateway.hostname)) {
  throw new Error('A loopback gateway can bypass service JWT checks. Use the machine LAN address.')
}
if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new Error('Preview port must be between 1024 and 65535.')

const mimeTypes = {
  '.css': 'text/css; charset=utf-8',
  '.html': 'text/html; charset=utf-8',
  '.jpg': 'image/jpeg',
  '.js': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.webmanifest': 'application/manifest+json',
}

const hopByHopHeaders = new Set(['connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization', 'te', 'trailer', 'transfer-encoding', 'upgrade'])

function proxyRequest(clientRequest, clientResponse) {
  const target = new URL(clientRequest.url, gateway)
  const headers = Object.fromEntries(Object.entries(clientRequest.headers).filter(([name]) => !hopByHopHeaders.has(name.toLowerCase())))
  headers.host = gateway.host
  headers['x-forwarded-for'] = clientRequest.socket.remoteAddress ?? ''

  const upstreamRequest = (gateway.protocol === 'https:' ? httpsRequest : httpRequest)(target, {
    method: clientRequest.method,
    headers,
    timeout: 30_000,
  }, (upstreamResponse) => {
    const responseHeaders = Object.fromEntries(Object.entries(upstreamResponse.headers).filter(([name]) => !hopByHopHeaders.has(name.toLowerCase())))
    clientResponse.writeHead(upstreamResponse.statusCode ?? 502, responseHeaders)
    upstreamResponse.pipe(clientResponse)
  })

  upstreamRequest.on('timeout', () => upstreamRequest.destroy(new Error('Gateway timeout')))
  upstreamRequest.on('error', () => {
    if (!clientResponse.headersSent) clientResponse.writeHead(502, { 'Content-Type': 'application/json' })
    clientResponse.end(JSON.stringify({ message: 'Gateway unavailable' }))
  })
  clientRequest.pipe(upstreamRequest)
}

function staticRequest(clientRequest, clientResponse) {
  const requestUrl = new URL(clientRequest.url, 'http://preview.local')
  let relativePath = decodeURIComponent(requestUrl.pathname)
  if (relativePath === '/ui-v2' || relativePath === '/ui-v2/') relativePath = '/ui-v2/index.html'
  if (!relativePath.startsWith('/ui-v2/')) {
    clientResponse.writeHead(302, { Location: '/ui-v2/' })
    clientResponse.end()
    return
  }

  const filePath = resolve(staticRoot, relativePath.slice('/ui-v2/'.length))
  if (filePath !== staticRoot && !filePath.startsWith(`${staticRoot}${sep}`)) {
    clientResponse.writeHead(400)
    clientResponse.end('Bad request')
    return
  }
  if (!existsSync(filePath) || !statSync(filePath).isFile()) {
    clientResponse.writeHead(404)
    clientResponse.end('Not found')
    return
  }

  const extension = extname(filePath)
  clientResponse.writeHead(200, {
    'Content-Type': mimeTypes[extension] ?? 'application/octet-stream',
    'Cache-Control': extension === '.html' ? 'no-store' : 'public, max-age=31536000, immutable',
    'X-Content-Type-Options': 'nosniff',
    'Referrer-Policy': 'same-origin',
  })
  if (clientRequest.method === 'HEAD') clientResponse.end()
  else createReadStream(filePath).pipe(clientResponse)
}

const server = createServer((clientRequest, clientResponse) => {
  const pathname = new URL(clientRequest.url, 'http://preview.local').pathname
  if (pathname === '/__preview/health') {
    clientResponse.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' })
    clientResponse.end(JSON.stringify({ status: 'ok', gateway: gateway.origin }))
    return
  }
  if (pathname.startsWith('/v1/') || pathname.startsWith('/v2/')) proxyRequest(clientRequest, clientResponse)
  else staticRequest(clientRequest, clientResponse)
})

server.listen(port, host, () => {
  process.stdout.write(`UI v2 sandbox preview listening on http://${host}:${port}/ui-v2/ -> ${gateway.origin}\n`)
})

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => server.close(() => process.exit(0)))
}
