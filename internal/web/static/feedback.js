// Fetch does not expose upload progress. Retain the final URL and response
// headers so HTMX still handles redirects, history, validation and swaps.
export function upload(url, request, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(request.method, url);
    for (const [name, value] of new Headers(request.headers)) xhr.setRequestHeader(name, value);
    xhr.upload.onprogress = event => {
      if (event.lengthComputable && event.total) onProgress(Math.floor(event.loaded * 100 / event.total));
    };
    xhr.onload = () => {
      const headers = new Headers();
      for (const line of xhr.getAllResponseHeaders().split('\r\n')) {
        const colon = line.indexOf(':');
        if (colon > 0) headers.append(line.slice(0, colon), line.slice(colon + 1));
      }
      resolve({ status: xhr.status, headers, url: xhr.responseURL, text: async () => xhr.responseText });
    };
    xhr.onerror = () => reject(new TypeError('Upload failed'));
    xhr.onabort = () => reject(new DOMException('Upload aborted', 'AbortError'));
    request.signal?.throwIfAborted();
    request.signal?.addEventListener('abort', () => xhr.abort(), { once: true });
    xhr.send(request.body);
  });
}

function trackSave(form, ctx) {
  const button = form.querySelector('button[type="submit"]');
  const status = form.querySelector('.save-status');
  const progress = form.querySelector('.save-progress');
  const sending = ctx.request.body.get('image')?.size > 0;
  button.disabled = true;
  status.textContent = sending ? 'Laddar upp bilden …' : 'Sparar …';
  if (sending) {
    progress.hidden = false;
    progress.value = 0;
    ctx.fetch = (url, request) => upload(url, request, percent => {
      progress.value = percent;
      status.textContent = percent < 100 ? 'Laddar upp bilden · ' + percent + ' %' : 'Sparar …';
    });
  }
  form.addEventListener('htmx:finally:request', () => {
    button.disabled = false;
    progress.hidden = true;
    if (form.isConnected) status.textContent = 'Kunde inte spara. Försök igen.';
  }, { once: true });
}

export function installFeedback(doc) {
  let returning;
  doc.addEventListener('htmx:before:request', event => {
    const link = event.target.closest('a[href$="/edit"]');
    const card = link?.closest('[data-wish-id]');
    if (card) returning = { id: card.dataset.wishId, top: card.getBoundingClientRect().top };
    if (event.target.matches('[data-wish-save]')) trackSave(event.target, event.detail.ctx);
  });
  doc.addEventListener('htmx:after:swap', () => {
    if (!returning || doc.querySelector('[data-screen="edit"]')) return;
    const card = doc.querySelector('[data-wish-id="' + CSS.escape(returning.id) + '"]');
    const top = returning.top;
    returning = null;
    if (!card) return;
    card.querySelector('summary')?.focus({ preventScroll: true });
    window.scrollBy(0, card.getBoundingClientRect().top - top);
  });
}
if (globalThis.document) installFeedback(globalThis.document);
