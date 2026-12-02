import {
  chatWidthBounds,
  clampChatWidth,
  keyedChatWidth,
  readChatWidth,
} from '../src/chatwidth.ts';

/**
 * The edge between the page and the panel of questions (ADR 0052): a separator that is dragged
 * with a pointer, or moved with the arrows, Home and End once it has the focus. The width is a
 * property of the style of the body, which the policy of the page allows a script to set, and it
 * is kept in the storage of this browser under one name for every explorer, as the language is.
 * A browser that refuses storage keeps it for as long as the page is open.
 */
const KEY = 'context-atlas:chat-width';

function kept(): string | null {
  try {
    return window.localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

function keep(width: number): void {
  try {
    window.localStorage.setItem(KEY, String(width));
  } catch {
    // Refused or full: the width lasts as long as the page.
  }
}

export function startChatWidth(edge: HTMLElement, label: () => string): () => void {
  let width = readChatWidth(kept(), window.innerWidth);

  const show = (): void => {
    width = clampChatWidth(width, window.innerWidth);
    const { min, max } = chatWidthBounds(window.innerWidth);
    document.body.style.setProperty('--chat-width', `${String(width)}px`);
    edge.setAttribute('aria-valuenow', String(width));
    edge.setAttribute('aria-valuemin', String(min));
    edge.setAttribute('aria-valuemax', String(max));
    edge.setAttribute('aria-label', label());
  };

  edge.setAttribute('role', 'separator');
  edge.setAttribute('aria-orientation', 'vertical');
  edge.tabIndex = 0;
  edge.dataset['action'] = 'chat-width';

  edge.addEventListener('pointerdown', (event) => {
    if (event.button !== 0) return;
    event.preventDefault();
    edge.setPointerCapture(event.pointerId);
    document.body.classList.add('is-resizing');
    const move = (moved: PointerEvent): void => {
      width = clampChatWidth(window.innerWidth - moved.clientX, window.innerWidth);
      show();
    };
    const end = (): void => {
      edge.removeEventListener('pointermove', move);
      edge.removeEventListener('pointerup', end);
      edge.removeEventListener('pointercancel', end);
      document.body.classList.remove('is-resizing');
      keep(width);
    };
    edge.addEventListener('pointermove', move);
    edge.addEventListener('pointerup', end);
    edge.addEventListener('pointercancel', end);
  });
  edge.addEventListener('keydown', (event) => {
    const next = keyedChatWidth(width, event.key, event.shiftKey, window.innerWidth);
    if (next === undefined) return;
    event.preventDefault();
    width = next;
    show();
    keep(width);
  });
  window.addEventListener('resize', show);

  show();
  return show;
}
