function updateImage(image) {
  const frame = image.closest('.wish-image, .preview-frame');
  if (!frame) return;
  frame.classList.toggle('image-loading', !image.complete);
  frame.classList.toggle('image-error', image.complete && !image.naturalWidth);
}

export function installImageLoading(doc) {
  const refresh = () => doc.querySelectorAll('.wish-image img').forEach(updateImage);
  refresh();
  doc.addEventListener('htmx:after:swap', refresh);
  for (const type of ['load', 'error']) {
    doc.addEventListener(type, event => {
      if (event.target.tagName === 'IMG') updateImage(event.target);
    }, true);
  }
}

export function installImagePreview(doc) {
  const dialog = doc.getElementById('wish-image-dialog');
  const image = doc.getElementById('wish-image-large');
  const title = doc.getElementById('wish-image-title');
  const rankAction = doc.getElementById('wish-image-rank');
  const navigation = doc.getElementById('preview-navigation');
  const count = doc.getElementById('preview-count');
  let opener, start;
  let links = [];
  let index = 0;

  function show(position) {
    index = position;
    const trigger = links[index];
    image.alt = trigger.dataset.imageTitle;
    image.src = trigger.href;
    updateImage(image);
    title.textContent = trigger.dataset.imageTitle;
    navigation.hidden = links.length < 2;
    count.textContent = (index + 1) + ' / ' + links.length;
    if (rankAction) {
      rankAction.hidden = !trigger.dataset.rankUrl;
      if (trigger.dataset.rankUrl) rankAction.href = trigger.dataset.rankUrl;
      else rankAction.removeAttribute('href');
    }
  }

  function move(step) {
    if (links.length > 1) show((index + step + links.length) % links.length);
  }

  doc.getElementById('preview-previous')?.addEventListener('click', () => move(-1));
  doc.getElementById('preview-next')?.addEventListener('click', () => move(1));
  dialog?.addEventListener('keydown', event => {
    if (event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || links.length < 2) return;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    move(event.key === 'ArrowLeft' ? -1 : 1);
  });
  dialog?.addEventListener('touchstart', event => {
    start = event.touches.length === 1 ? event.touches[0] : null;
  }, { passive: true });
  dialog?.addEventListener('touchcancel', () => { start = null; });
  dialog?.addEventListener('touchend', event => {
    if (!start) return;
    const dx = event.changedTouches[0].clientX - start.clientX;
    const dy = event.changedTouches[0].clientY - start.clientY;
    start = null;
    if (Math.abs(dx) >= 48 && Math.abs(dx) > 1.5 * Math.abs(dy)) move(dx < 0 ? 1 : -1);
  });
  dialog?.addEventListener('close', () => {
    doc.documentElement.classList.remove('image-preview-open');
    image.removeAttribute('src');
    if (opener?.isConnected) opener.focus();
    opener = start = null;
    links = [];
  });
  dialog?.addEventListener('click', (event) => {
    if (event.target !== dialog) return;
    const bounds = dialog.getBoundingClientRect();
    if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) dialog.close();
  });
  doc.addEventListener('click', (event) => {
    if (event.defaultPrevented || event.button > 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const trigger = event.target?.closest?.('[data-image-preview]');
    if (!trigger || typeof dialog?.showModal !== 'function') return;
    event.preventDefault();
    opener = trigger;
    links = Array.from(doc.querySelectorAll('[data-image-preview]'));
    show(links.indexOf(trigger));
    dialog.showModal();
    dialog.querySelector('[data-image-close]').focus();
    doc.documentElement.classList.add('image-preview-open');
  });
}
if (globalThis.document) {
  installImageLoading(globalThis.document);
  installImagePreview(globalThis.document);
}
