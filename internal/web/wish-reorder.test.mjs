import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
const source = await readFile(new URL('./static/wish-reorder.js', import.meta.url), 'utf8');
const { installWishReorder = () => {} } = await import('data:text/javascript;base64,' + Buffer.from(source).toString('base64'));
function fixture(ok = true, motion = false) {
 const style = () => ({
   setProperty(name, value) { this[name] = value; },
   removeProperty(name) { delete this[name]; },
 });
 const viewport = { matchMedia: () => ({ matches: motion }) };
 const listeners = new Map(), requests = [];
 const status = { textContent: '' };
 const list = { style: style(), getBoundingClientRect: () => ({top: 0}), dataset: { reorderUrl: '/lists/list/ranked/move' }, children: [], setPointerCapture() {}, insertBefore(card, before) { this.children = this.children.filter(item => item !== card); const i = before ? this.children.indexOf(before) : this.children.length; this.children.splice(i, 0, card); }, append(...cards) { this.children = [...cards]; } };
 const cards = ['a', 'b', 'c'].map(id => ({ dataset: { wishId: id },
 style: style(), offsetHeight: 100, get offsetTop() { return list.children.indexOf(this) * 100; },
 getAnimations() { return []; }, animate(frames) { this.animation = frames; }, parentElement: list, classList: { add() {}, remove() {} }, querySelector() { return this.number; }, number: { textContent: '' }, getBoundingClientRect() { return { top: list.children.indexOf(this) * 100, height: 100 }; } }));
 list.children = [...cards];
 const handle = { setPointerCapture() {}, closest(selector) { return selector === '[data-drag-handle]' ? this : cards[1]; }, setPointerCapture() {}, focus() {} };
 const doc = { defaultView: viewport, addEventListener(type, fn) { listeners.set(type, fn); }, querySelector() { return status; } };
 installWishReorder(doc, async (url, options) => { requests.push({ url, options }); return { ok }; });
 const event = { target: handle, key: 'ArrowDown', button: 0, pointerId: 1, clientX: 5, clientY: 290, preventDefault() {} };
 return { cards, list, status, requests, event, viewport, dispatch(type) { return listeners.get(type)?.(event); } };
}
test('arrow keys move a wish and save its new rank', async () => {
 const view = fixture(); await view.dispatch('keydown');
 assert.deepEqual(view.list.children.map(card => card.dataset.wishId), ['a', 'c', 'b']);
 assert.equal(view.requests[0].url, '/lists/list/ranked/move');
 assert.equal(view.requests[0].options.body.get('wish'), 'b');
 assert.equal(view.requests[0].options.body.get('rank'), '3');
 assert.equal(view.cards[1].number.textContent, '3');
});
test('pointer dragging saves a wish below the pointed card', async () => {
 const view = fixture(); view.dispatch('pointerdown'); view.dispatch('pointermove'); await view.dispatch('pointerup');
 assert.deepEqual(view.list.children.map(card => card.dataset.wishId), ['a', 'c', 'b']);
 assert.equal(view.requests[0].options.body.get('rank'), '3');
});
test('a failed save restores the previous order and reports the failure', async () => {
 const view = fixture(false); await view.dispatch('keydown');
 assert.deepEqual(view.list.children.map(card => card.dataset.wishId), ['a', 'b', 'c']);
 assert.match(view.status.textContent, /inte/);
});
test('cancelled dragging restores the order without saving', () => {
 const view = fixture(); view.dispatch('pointerdown'); view.dispatch('pointermove'); view.dispatch('pointercancel');
 assert.deepEqual(view.list.children.map(card => card.dataset.wishId), ['a', 'b', 'c']);
 assert.equal(view.requests.length, 0);
});
test('dragging near the viewport edge scrolls a long list and stops on release', async () => {
 const view = fixture();
 let frame, scroll = 0, cancelled = false;
 Object.assign(view.viewport, {
   innerHeight: 800,
   requestAnimationFrame(fn) { frame = fn; return 1; },
   cancelAnimationFrame() { cancelled = true; },
   scrollBy(x, y) { scroll += y; },
 });
 view.event.clientY = 795;
 view.dispatch('pointerdown');
 frame();
 assert.ok(scroll > 0);
 await view.dispatch('pointerup');
 assert.equal(cancelled, true);
});

for (const motion of [true, false]) {
 test(`drag follows pointer and moves the drop slot with motion = ${motion}`, () => {
   const view = fixture(true, motion);
   const [, card, neighbor] = view.cards;
   view.event.clientY = 140;
   view.dispatch('pointerdown');
   view.event.clientY = 180;
   view.dispatch('pointermove');
   assert.equal(card.style.transform, 'translateY(40px)');
   assert.equal(view.list.style['--drop-top'], '100px');
   view.event.clientY = 260;
   view.dispatch('pointermove');
   assert.equal(card.style.transform, 'translateY(20px)');
   assert.equal(view.list.style['--drop-top'], '200px');
   assert.equal(Boolean(neighbor.animation), motion);
   view.dispatch('pointercancel');
   assert.equal(view.list.style['--drop-top'], undefined);
   assert.equal(card.style.transform, undefined);
   assert.equal(Boolean(card.animation), motion);
 });
}
