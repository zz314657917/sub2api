import { chromium } from 'playwright-core';
import { randomUUID } from 'node:crypto';
import { Worker } from 'node:worker_threads';

export const MAX_HTML = 256 * 1024;
export const MAX_PNG = 2 * 1024 * 1024;
export const DEADLINE_MS = 12000;
const viewport = { width: 960, height: 540 };
const origin = 'https://thumbnail.invalid/render';
const csp = "sandbox; default-src 'none'; style-src 'unsafe-inline'; script-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'";

export class RenderError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}

async function prepare(html, signal) {
  const worker = new Worker(new URL('./document.mjs', import.meta.url), {
    workerData: html, resourceLimits: { maxOldGenerationSizeMb: 48, stackSizeMb: 2 },
  });
  try {
    return await new Promise((resolve, reject) => {
      worker.once('message', resolve);
      worker.once('error', () => reject(new RenderError(422, 'document not renderable')));
      worker.once('exit', () => reject(new RenderError(422, 'document parser stopped')));
      signal.addEventListener('abort', () => reject(signal.reason), { once: true });
    });
  } finally { await worker.terminate(); }
}

export async function render(html, { channel = 'chromium', log = console.info, timeoutMs = DEADLINE_MS } = {}) {
  const session = randomUUID();
  const budget = Math.min(DEADLINE_MS, timeoutMs);
  const deadline = Date.now() + budget;
  const controller = new AbortController();
  const signal = controller.signal;
  let instance, closing;
  // kill() targets exactly this launch and its process tree and waits for exit.
  const close = () => instance && (closing ??= instance.kill());
  const timer = setTimeout(() => {
    controller.abort(new RenderError(504, 'render deadline exceeded'));
    close()?.catch(() => {});
  }, budget);
  try {
    const body = await prepare(html, signal);
    signal.throwIfAborted();
    instance = await chromium.launchServer({
      channel, chromiumSandbox: true, headless: true, host: '127.0.0.1',
      timeout: Math.max(1, deadline - Date.now()),
      // Deny background name resolution and route browser traffic (including
      // loopback) to a non-listening port. Document-level controls are separate.
      args: ['--host-resolver-rules=MAP * ~NOTFOUND', '--proxy-server=127.0.0.1:0', '--proxy-bypass-list=<-loopback>', '--disable-quic', '--disable-background-networking', '--disable-sync'],
    });
    const proc = instance.process();
    const profile = proc.spawnargs.find(a => a.startsWith('--user-data-dir='))?.slice(16);
    if (!profile || proc.spawnargs.includes('--no-sandbox')) throw new Error('unsafe browser launch');
    log(JSON.stringify({ event: 'browser-start', session, pid: proc.pid, profile }));
    signal.throwIfAborted();
    const browser = await chromium.connect(instance.wsEndpoint(), { timeout: Math.max(1, deadline - Date.now()) });
    const context = await browser.newContext({ viewport, deviceScaleFactor: 1, javaScriptEnabled: false,
      offline: true, serviceWorkers: 'block', bypassCSP: false, acceptDownloads: false, reducedMotion: 'reduce' });
    let served = false;
    const page = await context.newPage();
    await context.route('**/*', route => {
      const req = route.request();
      if (!served && req.url() === origin && req.isNavigationRequest() && req.frame() === page.mainFrame()) {
        served = true;
        return route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8',
          'content-security-policy': csp, 'x-dns-prefetch-control': 'off', 'cache-control': 'no-store' }, body });
      }
      return route.abort('blockedbyclient');
    });
    await page.goto(origin, { waitUntil: 'load' });
    if (!served || page.url() !== origin || page.frames().length !== 1) throw new RenderError(422, 'unexpected document');
    const png = await page.screenshot({ type: 'png', fullPage: false, animations: 'disabled' });
    if (png.length > MAX_PNG) throw new RenderError(422, 'image too large');
    await context.close();
    return png;
  } catch (error) {
    if (signal.aborted || Date.now() >= deadline) throw new RenderError(504, 'render deadline exceeded');
    throw error;
  } finally {
    try { await close(); } finally {
      clearTimeout(timer);
      if (instance) log(JSON.stringify({ event: 'browser-stop', session, pid: instance.process().pid,
        exited: instance.process().exitCode !== null || instance.process().signalCode !== null }));
    }
  }
}
