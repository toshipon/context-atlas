import type { ClaimStatus } from '../data.ts';
import { h, type Attrs, type VElement } from '../vnode.ts';

/**
 * The drawings of the explorer. All are part of the page's own markup: nothing is loaded, and a
 * screen reader skips them, because the word beside a drawing says the same.
 */

const filled = (d: string): VElement => h('path', { class: 'glyph__fill', d });
const ring = h('circle', { class: 'glyph__line', cx: 6, cy: 6, r: 4 });

/**
 * A shape for each status, on a 12 by 12 grid, told apart without colour: filled is confirmed,
 * open is not; a disc states, a diamond decides.
 */
const SHAPES: Readonly<Record<ClaimStatus, readonly VElement[]>> = {
  confirmed_fact: [h('circle', { class: 'glyph__fill', cx: 6, cy: 6, r: 4.5 })],
  confirmed_decision: [filled('M6 .5 11.5 6 6 11.5 .5 6Z')],
  proposal: [ring],
  inference: [ring, filled('M6 2a4 4 0 0 0 0 8Z')],
  conflict: [filled('M.75 2 5.5 6 .75 10ZM11.25 2 6.5 6l4.75 4Z')],
  unknown: [
    h('path', { class: 'glyph__line', d: 'M3.9 4.2a2.1 2.1 0 1 1 3.3 1.7C6.4 6.5 6 6.9 6 7.8' }),
    h('circle', { class: 'glyph__fill', cx: 6, cy: 10.4, r: 0.95 }),
  ],
};

/** The shape of a status. `at` places it inside another drawing. */
export function statusGlyph(status: ClaimStatus, at: Attrs = {}): VElement {
  return h(
    'svg',
    {
      class: 'glyph',
      'data-glyph': status,
      viewBox: '0 0 12 12',
      width: 12,
      height: 12,
      'aria-hidden': 'true',
      ...at,
    },
    SHAPES[status],
  );
}

const line = (d: string): VElement => h('path', { d });

/** On a 24 by 24 grid, drawn as lines in the colour of the text beside them. */
const ICONS = {
  /**
   * The mark of the atlas: a globe drawn as a graticule (its outline, a meridian, the equator and
   * two parallels) with the needle of a compass pointing north through it.
   */
  atlas: [
    h('circle', { cx: 12, cy: 12, r: 9.25 }),
    line('M12 2.75c-2.75 2.5-4.1 5.6-4.1 9.25s1.35 6.75 4.1 9.25'),
    line('M12 2.75c2.75 2.5 4.1 5.6 4.1 9.25s-1.35 6.75-4.1 9.25'),
    line('M2.75 12h18.5'),
    line('M4.3 7.25h15.4M4.3 16.75h15.4'),
    h('path', { class: 'icon__fill', d: 'M12 .75 14.1 6.5H9.9Z' }),
  ],
  /** The arrow that points north on a map: its east half filled, as a chart draws it. */
  north: [
    line('M12 2.5 17 20.5 12 16.5 7 20.5Z'),
    h('path', { class: 'icon__fill', d: 'M12 2.5 17 20.5 12 16.5Z' }),
  ],
  search: [h('circle', { cx: 11, cy: 11, r: 6.5 }), line('M16 16l4.5 4.5')],
  copy: [
    h('rect', { x: 9, y: 9, width: 11, height: 11, rx: 2 }),
    line('M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3'),
  ],
  note: [h('circle', { cx: 12, cy: 12, r: 9.25 }), line('M12 11v5.5'), line('M12 7.5v.25')],
  next: [line('M9 6l6 6-6 6')],
} as const;

export function icon(name: keyof typeof ICONS): VElement {
  return h(
    'svg',
    { class: 'icon', viewBox: '0 0 24 24', width: 16, height: 16, 'aria-hidden': 'true' },
    ICONS[name],
  );
}
