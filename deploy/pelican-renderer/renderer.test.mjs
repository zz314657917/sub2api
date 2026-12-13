import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import { access } from 'node:fs/promises';
import { once } from 'node:events';
import { visualDocument } from './document.mjs';
import { render, MAX_HTML, MAX_PNG } from './browser.mjs';
import { createServer } from './server.mjs';

async function listen(t, server) {
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => new Promise(resolve => { server.close(resolve); server.closeAllConnections(); }));
  return `http://127.0.0.1:${server.address().port}`;
}
const post = (root, data) => fetch(root + '/render', { method: 'POST',
  headers: { 'content-type': 'application/json' }, body: JSON.stringify(data) });
const artwork = '<style>body{margin:0;background:white}</style><svg viewBox="0 0 960 540"><defs><rect id="box" width="120" height="120" fill="blue"/></defs><use href="#box"/></svg>';

test('retains visual SVG and CSS; drops active markup and local navigation', () => {
  const cleaned = visualDocument(artwork + '<meta http-equiv="refresh" content="0;url=about:blank"><iframe srcdoc="fixture"></iframe><base href="file:///fixture/"><script>void 0</script><div onclick="void 0"></div>');
  assert.match(cleaned, /viewBox="0 0 960 540"/);
  assert.match(cleaned, /href="#box"/);
  assert.doesNotMatch(cleaned, /meta|iframe|base href|script|onclick/);
  assert.throws(() => visualDocument('<div>'.repeat(110)), /too deep/);
});

test('HTTP rejects other input types, excessive size, concurrency and oversized output', async t => {
  let started, resume;
  const entered = new Promise(resolve => { started = resolve; });
  const blocked = new Promise(resolve => { resume = resolve; });
  const root = await listen(t, createServer(async html => {
    if (html === 'delay') { started(); await blocked; }
    return Buffer.alloc(html === 'big' ? MAX_PNG + 1 : 10);
  }));
  assert.equal((await fetch(root + '/')).status, 404);
  assert.equal((await fetch(root + '/render')).status, 405);
  assert.equal((await fetch(root + '/render', { method: 'POST', body: 'data' })).status, 415);
  for (const input of [null, {html: ''}, {html: 'x', url: 'not accepted'}]) assert.equal((await post(root, input)).status, 400);
  assert.equal((await post(root, { html: '文'.repeat(MAX_HTML / 3 + 2) })).status, 413);
  assert.equal((await post(root, { html: 'x'.repeat(6 * MAX_HTML + 65) })).status, 413);
  assert.equal((await post(root, { html: 'big' })).status, 422);
  const first = post(root, { html: 'delay' });
  await entered;
  try { assert.equal((await post(root, { html: 'next' })).status, 429); }
  finally { resume(); }
  assert.equal((await first).status, 200);
  assert.equal((await post(root, { html: 'x' })).status, 200);
});

test('deadline cancels parser, returns 504 and releases admission', async t => {
  const root = await listen(t, createServer(html => render(html, { timeoutMs: 1 })));
  for (let attempt = 0; attempt < 2; attempt++) {
    assert.equal((await post(root, { html: artwork })).status, 504);
  }
});

test('local PNG matches the static control; no network request, shared profile or background browser', async t => {
  const events = [];
  let hits = 0;
  const sink = await listen(t, http.createServer((req, res) => { hits++; res.end('fixture'); }));
  const root = await listen(t, createServer(html => render(html, {
    channel: process.env.PELICAN_TEST_BROWSER_CHANNEL || 'chromium',
    log: row => { events.push(JSON.parse(row)); t.diagnostic(row); },
  })));
  const grab = async html => {
    const r = await post(root, {html});
    if (r.status !== 200) assert.fail(`${r.status}: ${await r.text()}`);
    assert.equal(r.headers.get('content-type'), 'image/png');
    const image = Buffer.from(await r.arrayBuffer());
    assert.equal(image.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
    assert.deepEqual([image.readUInt32BE(16), image.readUInt32BE(20)], [960, 540]);
    return image;
  };
  const control = await grab(artwork);
  const red = await grab(artwork.replace('fill="blue"', 'fill="red"'));
  assert.notDeepEqual(red, control, 'the artwork actually affects pixels');
  const fixture = artwork + `<style>@import url('${sink}/style');body{background-image:url('${sink}/fixture')}</style><script>document.body.style.background='red'</script><meta http-equiv="refresh" content="0;url=about:blank"><iframe src="file:///unused-local-fixture.html"></iframe>`;
  assert.deepEqual(await grab(fixture), control);
  assert.equal(hits, 0);
  const starts = events.filter(row => row.event === 'browser-start');
  assert.equal(new Set(starts.map(row => row.profile)).size, 3);
  for (const row of starts) {
    assert.ok(events.some(e => e.event === 'browser-stop' && e.session === row.session && e.pid === row.pid && e.exited));
    await assert.rejects(access(row.profile), { code: 'ENOENT' });
  }
});
