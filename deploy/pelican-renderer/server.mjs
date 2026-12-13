import http from 'node:http';
import { render, MAX_HTML, MAX_PNG, RenderError } from './browser.mjs';

// JSON escaping (including Go's \u003c) can take 6 wire bytes per input byte.
const MAX_BODY = 6 * MAX_HTML + 64;
async function readHTML(req) {
  if (Number(req.headers['content-length']) > MAX_BODY) throw new RenderError(413, 'request too large');
  const chunks = [];
  let bytes = 0;
  for await (const chunk of req.iterator({ destroyOnReturn: false })) {
    bytes += chunk.length;
    if (bytes > MAX_BODY) throw new RenderError(413, 'request too large');
    chunks.push(chunk);
  }
  let data;
  try { data = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Buffer.concat(chunks))); }
  catch { throw new RenderError(400, 'invalid JSON'); }
  if (!data || typeof data.html !== 'string' || Object.keys(data).length !== 1 || !data.html.trim()) {
    throw new RenderError(400, 'expected a non-empty html string');
  }
  if (Buffer.byteLength(data.html) > MAX_HTML) throw new RenderError(413, 'html too large');
  return data.html;
}

export function createServer(renderHTML = render) {
  let busy = false;
  const server = http.createServer({ headersTimeout: 3000, requestTimeout: 3000,
    connectionsCheckingInterval: 500, maxHeaderSize: 8192, keepAliveTimeout: 1000 }, async (req, res) => {
    res.setHeader('Cache-Control', 'no-store');
    res.setHeader('Connection', 'close');
    let admitted = false;
    try {
      if (req.url !== '/render') throw new RenderError(404, 'not found');
      if (req.method !== 'POST') { res.setHeader('Allow', 'POST'); throw new RenderError(405, 'POST required'); }
      if (req.headers['content-type']?.split(';')[0].trim().toLowerCase() !== 'application/json' || req.headers['content-encoding']) {
        throw new RenderError(415, 'application/json required');
      }
      if (busy) throw new RenderError(429, 'renderer busy');
      admitted = busy = true;
      const png = await renderHTML(await readHTML(req));
      if (!Buffer.isBuffer(png) || png.length > MAX_PNG) throw new RenderError(422, 'invalid image');
      res.writeHead(200, { 'Content-Type': 'image/png', 'Content-Length': png.length, 'X-Content-Type-Options': 'nosniff' });
      res.end(png);
    } catch (error) {
      if (!res.destroyed) {
        const known = error instanceof RenderError;
        res.writeHead(known ? error.status : 503, { 'Content-Type': 'text/plain; charset=utf-8' });
        res.end(known ? error.message : 'renderer unavailable');
      }
    } finally { if (admitted) busy = false; }
  });
  server.maxConnections = 8;
  server.maxHeadersCount = 32;
  return server;
}

if (import.meta.main) {
  if (process.getuid?.() === 0) throw new Error('renderer must run unprivileged');
  createServer().listen(8080, '0.0.0.0');
}
