import { describe, expect, it } from 'vitest';
import {
  CHAT_WIDTH_DEFAULT,
  CHAT_WIDTH_MIN,
  chatWidthBounds,
  clampChatWidth,
  keyedChatWidth,
  readChatWidth,
} from '../src/chatwidth.ts';

/** The width of the panel of questions (ADR 0052): dragged, or set with the keys, within bounds. */
describe('the width of the panel of questions', () => {
  it('leaves the page at least its own width on any screen the panel stands beside', () => {
    const { min, max } = chatWidthBounds(1280);
    expect(min).toBe(CHAT_WIDTH_MIN);
    expect(max).toBe(1280 - 640);
    expect(chatWidthBounds(3000).max).toBe(960);
    // A screen too narrow for both: the panel keeps its least width.
    expect(chatWidthBounds(800).max).toBe(CHAT_WIDTH_MIN);
  });

  it('is held between the bounds, in whole pixels', () => {
    expect(clampChatWidth(100, 1440)).toBe(CHAT_WIDTH_MIN);
    expect(clampChatWidth(5000, 1440)).toBe(800);
    expect(clampChatWidth(500.6, 1440)).toBe(501);
    expect(clampChatWidth(Number.NaN, 1440)).toBe(CHAT_WIDTH_DEFAULT);
  });

  it('reads what the browser kept, and the default for anything else', () => {
    expect(readChatWidth('480', 1440)).toBe(480);
    expect(readChatWidth('9000', 1440)).toBe(800);
    expect(readChatWidth(null, 1440)).toBe(CHAT_WIDTH_DEFAULT);
    expect(readChatWidth('wide', 1440)).toBe(CHAT_WIDTH_DEFAULT);
    expect(readChatWidth('', 1440)).toBe(CHAT_WIDTH_DEFAULT);
  });

  it('widens with the left arrow and narrows with the right one, the panel being on the right', () => {
    expect(keyedChatWidth(400, 'ArrowLeft', false, 1440)).toBe(416);
    expect(keyedChatWidth(400, 'ArrowRight', false, 1440)).toBe(384);
    expect(keyedChatWidth(400, 'ArrowLeft', true, 1440)).toBe(464);
    expect(keyedChatWidth(400, 'Home', false, 1440)).toBe(CHAT_WIDTH_MIN);
    expect(keyedChatWidth(400, 'End', false, 1440)).toBe(800);
    expect(keyedChatWidth(CHAT_WIDTH_MIN, 'ArrowRight', false, 1440)).toBe(CHAT_WIDTH_MIN);
    expect(keyedChatWidth(400, 'a', false, 1440)).toBeUndefined();
  });
});
