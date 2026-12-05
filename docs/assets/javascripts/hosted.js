/* The home page's two doors read fine without this script. With it, the divider between them becomes a separator a
   reader can drag or move with the arrow keys, to weigh one door against the other. */
(() => {
  const fork = document.querySelector('[data-fork]');
  const bar = fork && fork.querySelector('.hosted-divider');
  if (!bar) return;
  // Past these the headline no longer fits its door.
  const MIN = 38;
  const MAX = 62;
  const DEFAULT = 46;
  let split = DEFAULT;
  bar.removeAttribute('aria-hidden');
  bar.setAttribute('role', 'separator');
  bar.setAttribute('aria-orientation', 'vertical');
  bar.setAttribute('aria-label', 'Balance between running it yourself and reet cloud. Drag, or use the arrow keys.');
  bar.setAttribute('aria-valuemin', String(MIN));
  bar.setAttribute('aria-valuemax', String(MAX));
  bar.tabIndex = 0;
  fork.classList.add('hosted-live');
  const put = (next) => {
    split = Math.min(MAX, Math.max(MIN, Math.round(next)));
    fork.style.setProperty('--split', String(split));
    bar.setAttribute('aria-valuenow', String(split));
    bar.setAttribute('aria-valuetext', `Run it yourself ${split} percent, reet cloud ${100 - split} percent`);
  };
  const fromPointer = (event) => {
    const box = fork.getBoundingClientRect();
    const style = getComputedStyle(fork);
    const left = box.left + parseFloat(style.borderLeftWidth) + parseFloat(style.paddingLeft);
    const width = fork.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    put(((event.clientX - left) / width) * 100);
  };
  put(DEFAULT);
  bar.addEventListener('keydown', (event) => {
    const step = event.shiftKey ? 5 : 1;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') put(split - step);
    else if (event.key === 'ArrowRight' || event.key === 'ArrowDown') put(split + step);
    else if (event.key === 'Home') put(MIN);
    else if (event.key === 'End') put(MAX);
    else if (event.key === 'Enter') put(DEFAULT);
    else return;
    event.preventDefault();
  });
  bar.addEventListener('pointerdown', (event) => {
    bar.setPointerCapture(event.pointerId);
    fork.classList.add('hosted-dragging');
    bar.focus();
    fromPointer(event);
    event.preventDefault();
  });
  bar.addEventListener('pointermove', (event) => {
    if (bar.hasPointerCapture(event.pointerId)) fromPointer(event);
  });
  const stop = (event) => {
    if (bar.hasPointerCapture(event.pointerId)) bar.releasePointerCapture(event.pointerId);
    fork.classList.remove('hosted-dragging');
  };
  bar.addEventListener('pointerup', stop);
  bar.addEventListener('pointercancel', stop);
  bar.addEventListener('dblclick', () => put(DEFAULT));
})();
