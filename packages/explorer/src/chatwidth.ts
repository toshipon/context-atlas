/**
 * The width of the panel of questions beside the page (ADR 0052), in CSS pixels. A viewer sets
 * it by dragging the edge between the page and the panel, or with the keys while the edge has
 * the focus; the browser keeps it. It counts only where the panel stands beside the page (a
 * screen of 80rem or more); below that the panel is under the page, as wide as it.
 */

/** The narrowest the panel is: a question and a citation still fit on a line. */
export const CHAT_WIDTH_MIN = 288;
/** The width before a viewer chose one: 24rem. */
export const CHAT_WIDTH_DEFAULT = 384;
/** The widest the panel is, on any screen. */
const CHAT_WIDTH_MOST = 960;
/** What the page keeps beside the panel, at least: 40rem. */
const PAGE_WIDTH_MIN = 640;
/** One press of an arrow, and one with Shift. */
const STEP = 16;
const LARGE_STEP = 64;

/** The bounds of the width on a screen of this width. */
export function chatWidthBounds(viewport: number): { readonly min: number; readonly max: number } {
  return {
    min: CHAT_WIDTH_MIN,
    max: Math.max(CHAT_WIDTH_MIN, Math.min(CHAT_WIDTH_MOST, viewport - PAGE_WIDTH_MIN)),
  };
}

/** A width held to the bounds, in whole pixels; the default for what is not a number. */
export function clampChatWidth(width: number, viewport: number): number {
  if (!Number.isFinite(width)) return Math.min(CHAT_WIDTH_DEFAULT, chatWidthBounds(viewport).max);
  const { min, max } = chatWidthBounds(viewport);
  return Math.round(Math.min(max, Math.max(min, width)));
}

/** The width the browser kept, read: the default when there is none or it is not a number. */
export function readChatWidth(kept: string | null, viewport: number): number {
  const width = kept === null || kept.trim() === '' ? Number.NaN : Number(kept);
  return clampChatWidth(width, viewport);
}

/**
 * The width after a key, or nothing for a key that does not change it. The panel is on the
 * right: the left arrow moves the edge left, which widens it.
 */
export function keyedChatWidth(
  width: number,
  key: string,
  shift: boolean,
  viewport: number,
): number | undefined {
  const step = shift ? LARGE_STEP : STEP;
  const { min, max } = chatWidthBounds(viewport);
  switch (key) {
    case 'ArrowLeft':
      return clampChatWidth(width + step, viewport);
    case 'ArrowRight':
      return clampChatWidth(width - step, viewport);
    case 'Home':
      return min;
    case 'End':
      return max;
    default:
      return undefined;
  }
}
