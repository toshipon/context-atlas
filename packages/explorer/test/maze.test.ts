import { describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  type ExplorerData,
  type VElement,
} from '../src/index.ts';
import {
  loadBigPicture,
  loadInstances,
  loadMultiCloud,
  loadMultiEnvironment,
  loadWorkspace,
} from './golden.ts';

/**
 * The drawings of the system are no maze (ADR 0045): the context of the overview has no line that
 * crosses another and few boxes; the containers of the page of the architecture keep their
 * crossings and the lines that meet a box under a limit, and draw no part of operations.
 */

/** The context: no crossing, a dozen boxes at most. */
const CONTEXT_BOXES = 14;
/**
 * The width a figure of the wiki has at most (the page's column less the frame of the figure): a
 * drawing no wider is drawn at its size, so the names of its boxes read at 100% (ADR 0046).
 */
const READABLE_WIDTH = 704;
/** Systems outside the context draws one by one, at most (ADR 0047). */
const OUTSIDE_ONE_BY_ONE = 16;
/** Room words keep from other words and from boxes, at least (ADR 0049). */
const CLEAR = 4;
/** The containers: crossings of lines, and lines that meet one box, at most. */
const CONTAINER_CROSSINGS = 4;
const LINES_A_BOX = 7;
/** Lines through a box that is neither of their ends, at most. */
const THROUGH_BOXES = 1;

type Point = readonly [number, number];

/** The points along a line as drawn: its corners, or a cubic curve in 24 steps. */
function pointsOf(d: string): Point[] {
  const numbers = (d.match(/-?\d+(?:\.\d+)?/g) ?? []).map(Number);
  const at = (n: number): Point => [numbers[n * 2] ?? 0, numbers[n * 2 + 1] ?? 0];
  if (!d.includes('C')) return Array.from({ length: numbers.length / 2 }, (_, n) => at(n));
  const [a, b, c, e] = [at(0), at(1), at(2), at(3)];
  return Array.from({ length: 25 }, (_, step) => {
    const t = step / 24;
    const u = 1 - t;
    return [
      u * u * u * a[0] + 3 * u * u * t * b[0] + 3 * u * t * t * c[0] + t * t * t * e[0],
      u * u * u * a[1] + 3 * u * u * t * b[1] + 3 * u * t * t * c[1] + t * t * t * e[1],
    ] as const;
  });
}

function segmentsCross(p: Point, q: Point, r: Point, s: Point): boolean {
  const side = (a: Point, b: Point, c: Point): number =>
    (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]);
  const d1 = side(r, s, p);
  const d2 = side(r, s, q);
  const d3 = side(p, q, r);
  const d4 = side(p, q, s);
  return d1 * d2 < 0 && d3 * d4 < 0;
}

interface Measured {
  readonly boxes: number;
  readonly crossings: number;
  /** Lines that pass through a box that is neither of their ends. */
  readonly through: number;
  /** Words of lines over other words or over a box (ADR 0047). */
  readonly overlaps: number;
  /** Lines without words. */
  readonly silent: number;
  readonly linesAtMost: number;
  readonly roles: readonly string[];
}

/** What a drawing of the system comes to, from the SVG the page holds. */
function measure(svg: VElement): Measured {
  const lines = elementsOf(svg).flatMap((element) => {
    const from = element.attrs['data-from'];
    const to = element.attrs['data-to'];
    if (from === undefined || to === undefined) return [];
    const path = elementsOf(element).find((child) => child.tag === 'path');
    return path === undefined
      ? []
      : [{ ends: [from, to], points: pointsOf(path.attrs['d'] ?? '') }];
  });
  // Where lines cross, each point once: lines that go together in one trunk cross another there
  // once, as a reader sees it (ADR 0046).
  const points = new Set<string>();
  lines.forEach((one, i) => {
    for (const other of lines.slice(i + 1)) {
      // Lines that meet at a box meet there; that is no crossing.
      if (one.ends.some((end) => other.ends.includes(end))) continue;
      for (let a = 1; a < one.points.length; a++) {
        for (let b = 1; b < other.points.length; b++) {
          const [p, q] = [one.points[a - 1] as Point, one.points[a] as Point];
          const [r, t] = [other.points[b - 1] as Point, other.points[b] as Point];
          if (!segmentsCross(p, q, r, t)) continue;
          const d = (q[0] - p[0]) * (t[1] - r[1]) - (q[1] - p[1]) * (t[0] - r[0]);
          const u = ((r[0] - p[0]) * (t[1] - r[1]) - (r[1] - p[1]) * (t[0] - r[0])) / d;
          points.add(
            `${String(Math.round(p[0] + u * (q[0] - p[0])))},${String(Math.round(p[1] + u * (q[1] - p[1])))}`,
          );
        }
      }
    }
  });
  const crossings = points.size;
  // Where lines meet a box, each point once: lines that leave in one trunk leave it once.
  const meetingAt = new Map<string, Set<string>>();
  for (const line of lines) {
    const ends = [line.points[0], line.points[line.points.length - 1]];
    line.ends.forEach((end, k) => {
      const point = ends[k] as Point;
      const at = meetingAt.get(end) ?? new Set<string>();
      at.add(`${String(Math.round(point[0]))},${String(Math.round(point[1]))}`);
      meetingAt.set(end, at);
    });
  }
  const meeting = new Map([...meetingAt].map(([id, at]) => [id, at.size]));
  const parts = elementsOf(svg).filter((element) => element.attrs['data-box'] !== undefined);
  const rects = parts.flatMap((part) => {
    const rect = elementsOf(part).find((child) => child.tag === 'rect');
    if (rect === undefined) return [];
    const [x, y, w, h] = ['x', 'y', 'width', 'height'].map((key) => Number(rect.attrs[key]));
    return [{ id: part.attrs['data-box'] ?? '', x: x ?? 0, y: y ?? 0, w: w ?? 0, h: h ?? 0 }];
  });
  let through = 0;
  for (const line of lines) {
    const passes = rects.some((rect) => {
      if (line.ends.includes(rect.id)) return false;
      const corners: Point[] = [
        [rect.x + 4, rect.y + 4],
        [rect.x + rect.w - 4, rect.y + 4],
        [rect.x + rect.w - 4, rect.y + rect.h - 4],
        [rect.x + 4, rect.y + rect.h - 4],
      ];
      for (let a = 1; a < line.points.length; a++) {
        for (let k = 0; k < 4; k++) {
          if (
            segmentsCross(
              line.points[a - 1] as Point,
              line.points[a] as Point,
              corners[k] as Point,
              corners[(k + 1) % 4] as Point,
            )
          )
            return true;
        }
      }
      return false;
    });
    if (passes) through++;
  }
  // The words of the lines, where they are drawn, against each other and against the boxes.
  const words = elementsOf(svg).flatMap((element) => {
    if (element.attrs['data-words'] === undefined) return [];
    const back = elementsOf(element).find((child) => child.tag === 'rect');
    if (back === undefined) return [];
    const [x, y, w, h] = ['x', 'y', 'width', 'height'].map((key) => Number(back.attrs[key]));
    return [{ x: x ?? 0, y: y ?? 0, w: w ?? 0, h: h ?? 0 }];
  });
  const overlap = (
    a: { x: number; y: number; w: number; h: number },
    b: { x: number; y: number; w: number; h: number },
  ): boolean =>
    // Words closer than CLEAR read as one with what they touch (ADR 0049).
    a.x < b.x + b.w + CLEAR &&
    b.x < a.x + a.w + CLEAR &&
    a.y < b.y + b.h + CLEAR &&
    b.y < a.y + a.h + CLEAR;
  let overlaps = 0;
  words.forEach((one, i) => {
    for (const other of words.slice(i + 1)) if (overlap(one, other)) overlaps++;
    for (const rect of rects) if (overlap(one, rect)) overlaps++;
  });
  const silent = lines.length - words.length;
  return {
    boxes: parts.length,
    crossings,
    through,
    overlaps,
    silent,
    linesAtMost: Math.max(0, ...meeting.values()),
    roles: [...new Set(parts.map((part) => part.attrs['data-role'] ?? ''))],
  };
}

function drawing(data: ExplorerData, page: string, kind: string): VElement | undefined {
  const view = pageView(inLanguage(createLookup(data), 'ja'), { page: 'wiki', id: page });
  return elementsOf(view).find(
    (element) => element.tag === 'svg' && element.attrs['data-diagram'] === kind,
  );
}

const fixtures: readonly [string, () => Promise<ExplorerData>][] = [
  ['big picture', loadBigPicture],
  ['multicloud', loadMultiCloud],
  ['module instances', loadInstances],
  ['workspace', loadWorkspace],
  ['multi-environment', loadMultiEnvironment],
];

describe('the drawings of the system are no maze', () => {
  for (const [name, load] of fixtures) {
    it(`draws the context of ${name} on the overview, no line across another`, async () => {
      const data = await load();
      if ((data.wiki?.architecture.boxes.length ?? 0) === 0) return;
      if ((data.wiki?.context?.boxes.length ?? 0) === 0) {
        // Nobody who uses it and nothing outside is drawn: the overview draws its containers.
        const containers = drawing(data, 'overview', 'architecture');
        expect(containers, 'a drawing of the containers').toBeDefined();
        expect(measure(containers as VElement).crossings).toBeLessThanOrEqual(CONTAINER_CROSSINGS);
        return;
      }
      const context = drawing(data, 'overview', 'context');
      expect(context, 'a drawing of the context').toBeDefined();
      const measured = measure(context as VElement);
      expect(measured.crossings).toBe(0);
      expect(measured.boxes).toBeLessThanOrEqual(CONTEXT_BOXES);
      expect(Number(context?.attrs['width'])).toBeLessThanOrEqual(READABLE_WIDTH);
      // Each system outside a box of its own, up to OUTSIDE_ONE_BY_ONE; every line with its words,
      // none over another or over a box (ADR 0047).
      const drawn = data.wiki?.architectureDetail ?? data.wiki?.architecture;
      const outside = (drawn?.boxes ?? []).filter(
        (box) => drawn?.layers.find((layer) => layer.id === box.layer)?.role === 'external',
      ).length;
      if (outside <= OUTSIDE_ONE_BY_ONE) {
        expect(
          elementsOf(context as VElement).filter(
            (element) => element.attrs['data-role'] === 'external',
          ).length,
        ).toBe(outside);
      }
      expect(measured.silent).toBe(0);
      expect(measured.overlaps).toBe(0);
    });

    it(`draws the containers of ${name} with few crossings and no part of operations`, async () => {
      const data = await load();
      if ((data.wiki?.architecture.boxes.length ?? 0) === 0) return;
      const containers = drawing(data, 'architecture', 'architecture');
      expect(containers, 'a drawing of the containers').toBeDefined();
      const measured = measure(containers as VElement);
      expect({ name, ...measured }).toMatchObject({ name });
      expect(measured.crossings, name).toBeLessThanOrEqual(CONTAINER_CROSSINGS);
      expect(measured.linesAtMost, name).toBeLessThanOrEqual(LINES_A_BOX);
      expect(measured.through, name).toBeLessThanOrEqual(THROUGH_BOXES);
      expect(measured.overlaps, name).toBe(0);
      expect(measured.silent, name).toBe(0);
      // Drawn at its size, so that its names and words read at 100% (ADR 0049).
      expect(Number(containers?.attrs['width']), name).toBeLessThanOrEqual(READABLE_WIDTH);
      // A drawing by resource draws every resource, those that support the rest too (ADR 0077).
      if (data.wiki?.architecture.level !== 'resources')
        expect(measured.roles.filter((role) => role === 'support' || role === 'other')).toEqual([]);
    });
  }
});
