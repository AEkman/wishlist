import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('./static/feedback.js', import.meta.url), 'utf8');
const { upload, installFeedback } = await import('data:text/javascript;base64,' + Buffer.from(source).toString('base64'));

test('multipart requests report real progress and preserve the final URL and HTMX headers', t => {
  const xhr = {
    upload: {}, status: 200, responseURL: 'https://wishlist.example/lists/1/ranked',
    responseText: '<main></main>',
    getAllResponseHeaders: () => 'HX-Retarget: #screen\r\n',
    open() {}, setRequestHeader() {}, send(body) { this.body = body; },
  };
  globalThis.XMLHttpRequest = class { constructor() { return xhr; } };
  t.after(() => { delete globalThis.XMLHttpRequest; });
  const updates = [];
  const body = new FormData();
  const response = upload('/edit', { method: 'POST', body }, value => updates.push(value));
  xhr.upload.onprogress({ lengthComputable: false });
  xhr.upload.onprogress({ lengthComputable: true, loaded: 2, total: 5 });
  xhr.onload();
  assert.deepEqual(updates, [40]);
  assert.equal(xhr.body, body);
  return response.then(async result => {
    assert.equal(result.headers.get('HX-Retarget'), '#screen');
    assert.equal(result.url, xhr.responseURL);
    assert.equal(await result.text(), xhr.responseText);
  });
});

test('save feedback is immediate and a failed request enables retry', () => {
  const doc = new EventTarget();
  installFeedback(doc);
  const elements = { 'button[type="submit"]': {}, '.save-status': {}, '.save-progress': {} };
  const form = Object.assign(doc, {
    closest: () => null, matches: () => true, querySelector: key => elements[key], isConnected: true,
  });
  const ctx = { request: { body: new FormData() } };
  form.dispatchEvent(Object.assign(new Event('htmx:before:request'), { detail: { ctx } }));
  assert.equal(elements['button[type="submit"]'].disabled, true);
  assert.equal(elements['.save-status'].textContent, 'Sparar …');
  form.dispatchEvent(new Event('htmx:finally:request'));
  assert.equal(elements['button[type="submit"]'].disabled, false);
  assert.match(elements['.save-status'].textContent, /Försök igen/);
});
