/**
 * Where the boxes of a drawing of rows stand (ADR 0045, 0046): each row in columns, a box or
 * nothing in each, so that its lines cross as few others and pass through as few boxes as can be
 * found. Lines are straight, from where they leave the side of a box to where they reach the side of
 * another, as the drawing draws them; the search weighs exactly what is drawn. It is the same every
 * time it runs on the same drawing: its random numbers come from a fixed seed.
 */

export type Point = readonly [number, number];

/** What is arranged. */
export interface RowsToArrange {
  /** Each row, its boxes in the order to start from. */
  readonly rows: readonly (readonly string[])[];
  /** The lines between boxes. */
  readonly lines: readonly { readonly from: string; readonly to: string }[];
  /** Columns of each row. */
  readonly columns: number;
  /** A box that must stand next to one of these of its row (a system outside beside its user). */
  readonly besideOf: ReadonlyMap<string, readonly string[]>;
  readonly box: { readonly width: number; readonly height: number };
  readonly gap: { readonly x: number; readonly y: number };
  /** Where the first column and the first row begin. */
  readonly left: number;
  readonly top: number;
  /** Searches for the order that crosses least; 0 keeps the order given (ADR 0091). */
  readonly searches?: number;
}

/** Whether two straight lines cross between their ends. */
export function segmentsCross(p: Point, q: Point, r: Point, t: Point): boolean {
  const side = (a: Point, b: Point, c: Point): number =>
    (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]);
  return side(r, t, p) * side(r, t, q) < 0 && side(p, q, r) * side(p, q, t) < 0;
}

/** The top left of each box when the rows stand in these columns. */
export function standingOf(
  input: RowsToArrange,
  slots: readonly (readonly (string | undefined)[])[],
): Map<string, Point> {
  const out = new Map<string, Point>();
  let top = input.top;
  for (const row of slots) {
    const lines = Math.max(1, Math.ceil(row.length / input.columns));
    row.forEach((id, column) => {
      if (id === undefined) return;
      const line = Math.floor(column / input.columns);
      out.set(id, [
        input.left + (column % input.columns) * (input.box.width + input.gap.x),
        top + line * (input.box.height + input.gap.y),
      ]);
    });
    top += lines * (input.box.height + input.gap.y);
  }
  return out;
}

/** Where two straight lines cross, if they do. */
export function crossingPoint(p: Point, q: Point, r: Point, t: Point): Point | undefined {
  if (!segmentsCross(p, q, r, t)) return undefined;
  const d = (q[0] - p[0]) * (t[1] - r[1]) - (q[1] - p[1]) * (t[0] - r[0]);
  const u = ((r[0] - p[0]) * (t[1] - r[1]) - (r[1] - p[1]) * (t[0] - r[0])) / d;
  return [p[0] + u * (q[0] - p[0]), p[1] + u * (q[1] - p[1])];
}

/**
 * The way each line goes when the boxes stand so (ADR 0045, 0046). Between boxes of a row, side to
 * side. Else from the bottom or the top of a box to the top or the bottom of another; the lines a box
 * sends to boxes of one other row go together, one trunk from the box to a fork short of that row,
 * then each to its box (線のまとめ方): a line crossing the trunk crosses them once. The ends on one
 * side of a box are spread along it in the order of where their other ends stand.
 */
export function pathsOfLines(
  where: ReadonlyMap<string, Point>,
  lines: readonly { readonly from: string; readonly to: string }[],
  box: { readonly width: number; readonly height: number },
): Point[][] {
  // The lines of one box to one other row, by the box and the row's top.
  const bundles = new Map<string, number[]>();
  lines.forEach((line, n) => {
    const a = where.get(line.from);
    const b = where.get(line.to);
    if (a === undefined || b === undefined || a[1] === b[1]) return;
    const key = `${line.from}\n${String(b[1])}`;
    bundles.set(key, [...(bundles.get(key) ?? []), n]);
  });
  const bundleOf = new Map<number, number[]>();
  for (const members of bundles.values()) {
    if (members.length > 1) for (const n of members) bundleOf.set(n, members);
  }
  // The lines boxes of one row send to one box, the others: they join short of their row.
  const joining = new Map<string, number[]>();
  lines.forEach((line, n) => {
    const a = where.get(line.from);
    const b = where.get(line.to);
    if (a === undefined || b === undefined || a[1] === b[1] || bundleOf.has(n)) return;
    const key = `${line.to}\n${String(a[1])}`;
    joining.set(key, [...(joining.get(key) ?? []), n]);
  });
  const joinOf = new Map<number, number[]>();
  for (const members of joining.values()) {
    if (members.length > 1) for (const n of members) joinOf.set(n, members);
  }
  const centre = (p: Point): number => p[0] + box.width / 2;
  // Where each bundle forks: over the middle of where its lines end, short of their row.
  const forkOf = (members: number[]): Point => {
    const origin: Point = [0, 0];
    const a = where.get(lines[members[0] as number]?.from ?? '') ?? origin;
    const ends = members.map((n): Point => where.get(lines[n]?.to ?? '') ?? origin);
    const x = ends.reduce((sum, end) => sum + centre(end), 0) / ends.length;
    const row = ends[0] as Point;
    return [x, a[1] < row[1] ? row[1] - FORK : row[1] + box.height + FORK];
  };
  // Where lines join: under the middle of where they start, short of the row they leave.
  const joinPointOf = (members: number[]): Point => {
    const origin: Point = [0, 0];
    const b = where.get(lines[members[0] as number]?.to ?? '') ?? origin;
    const starts = members.map((n): Point => where.get(lines[n]?.from ?? '') ?? origin);
    const x = starts.reduce((sum, start) => sum + centre(start), 0) / starts.length;
    const row = starts[0] as Point;
    return [x, row[1] < b[1] ? row[1] + box.height + FORK : row[1] - FORK];
  };
  // Each side of a box: what reaches it and where from, to spread the ends in order.
  const sides = new Map<string, { key: string; towards: number }[]>();
  const enter = (id: string, side: string, key: string, towards: number): void => {
    const list = sides.get(`${id}\n${side}`) ?? [];
    if (!list.some((item) => item.key === key)) list.push({ key, towards });
    sides.set(`${id}\n${side}`, list);
  };
  lines.forEach((line, n) => {
    const a = where.get(line.from);
    const b = where.get(line.to);
    if (a === undefined || b === undefined || a[1] === b[1]) return;
    const down = a[1] < b[1];
    const members = bundleOf.get(n);
    const fork = members === undefined ? undefined : forkOf(members);
    enter(
      line.from,
      down ? 'bottom' : 'top',
      members === undefined ? `${String(n)}:0` : `b:${line.from}:${String(b[1])}`,
      fork?.[0] ?? centre(b),
    );
    const joined = joinOf.get(n);
    const join = joined === undefined ? undefined : joinPointOf(joined);
    enter(
      line.to,
      down ? 'top' : 'bottom',
      joined === undefined ? `${String(n)}:1` : `j:${line.to}:${String(a[1])}`,
      join?.[0] ?? fork?.[0] ?? centre(a),
    );
  });
  const offset = new Map<string, number>();
  for (const list of sides.values()) {
    list.sort((p, q) => p.towards - q.towards || (p.key < q.key ? -1 : 1));
    const step = list.length > 1 ? Math.min(16, (box.width - 28) / (list.length - 1)) : 0;
    list.forEach((item, k) => offset.set(item.key, (k - (list.length - 1) / 2) * step));
  }
  return lines.map((line, n) => {
    const a = where.get(line.from) ?? [0, 0];
    const b = where.get(line.to) ?? [0, 0];
    if (a[1] === b[1]) {
      const right = b[0] > a[0];
      return [
        [right ? a[0] + box.width : a[0], a[1] + box.height / 2],
        [right ? b[0] : b[0] + box.width, b[1] + box.height / 2],
      ];
    }
    const down = a[1] < b[1];
    const members = bundleOf.get(n);
    const startKey = members === undefined ? `${String(n)}:0` : `b:${line.from}:${String(b[1])}`;
    const start: Point = [centre(a) + (offset.get(startKey) ?? 0), down ? a[1] + box.height : a[1]];
    const joined = joinOf.get(n);
    const endKey = joined === undefined ? `${String(n)}:1` : `j:${line.to}:${String(a[1])}`;
    const end: Point = [centre(b) + (offset.get(endKey) ?? 0), down ? b[1] : b[1] + box.height];
    if (joined !== undefined) return [start, joinPointOf(joined), end];
    return members === undefined ? [start, end] : [start, forkOf(members), end];
  });
}

/** How far short of a row lines of a trunk fork or join: room for their words after it. */
const FORK = 36;

/** What a crossing, a line through a box and a length cost when boxes stand so. */
const CROSSING = 10;
const THROUGH_BOX = 25;
const LENGTH = 1 / 200;
/** Steps of the search, and the temperature it starts and ends at. */
const STEPS = 1500;
/** Searches, each from where the last best stood, its rows shuffled but for the first. */
const SEARCHES = 6;
const HOT = 25;
const COLD = 0.05;

/**
 * What the last searches found, by what they arranged. A search takes about a second on a large
 * drawing and finds the same every time, and a page drawn again (another language, a return to it)
 * asks for the same drawing.
 */
const arranged = new Map<string, readonly (readonly (string | undefined)[])[]>();
const KEEP = 16;

/**
 * The columns of each row: a box ID or nothing in each. A row of more boxes than columns keeps its
 * order and goes on to further lines.
 */
export function arrangeRows(input: RowsToArrange): (string | undefined)[][] {
  const key = JSON.stringify([
    input.rows,
    input.lines.map((line) => [line.from, line.to]),
    input.columns,
    [...input.besideOf],
    input.box,
    input.gap,
    input.left,
    input.top,
    input.searches,
  ]);
  let found = arranged.get(key);
  if (found === undefined) {
    found = search(input);
    if (arranged.size >= KEEP) arranged.delete(arranged.keys().next().value as string);
    arranged.set(key, found);
  }
  return found.map((row) => [...row]);
}

function search(input: RowsToArrange): (string | undefined)[][] {
  const { columns, box } = input;
  // Each row as its lines of columns, a box or nothing in each; a row of more boxes than columns
  // goes on to further lines, and its boxes may move between them (ADR 0049).
  const slotsOf = (ids: readonly string[]): (string | undefined)[] => {
    const lines = Math.max(1, Math.ceil(ids.length / columns));
    const before = lines === 1 ? Math.floor((columns - ids.length) / 2) : 0;
    return Array.from({ length: lines * columns }, (_, n) => ids[n - before]);
  };
  const state: (string | undefined)[][] = input.rows.map(slotsOf);
  const placedIds = new Set(input.rows.flat());
  const lines = input.lines.filter((line) => placedIds.has(line.from) && placedIds.has(line.to));
  const costOf = (slots: (string | undefined)[][]): number => {
    const where = standingOf(input, slots);
    const paths = pathsOfLines(where, lines, box);
    let cost = 0;
    const crossings = new Set<string>();
    paths.forEach((points, i) => {
      const line = lines[i] as (typeof lines)[number];
      for (let k = 1; k < points.length; k++) {
        const [p, q] = [points[k - 1], points[k]] as [Point, Point];
        cost += Math.abs(q[0] - p[0]) * LENGTH;
        const [minX, maxX] = [Math.min(p[0], q[0]), Math.max(p[0], q[0])];
        const [minY, maxY] = [Math.min(p[1], q[1]), Math.max(p[1], q[1])];
        for (const [id, [x, y]] of where) {
          if (id === line.from || id === line.to) continue;
          // Far from the box: it cannot pass through it.
          if (maxX < x || minX > x + box.width || maxY < y || minY > y + box.height) continue;
          const corners: Point[] = [
            [x + 4, y + 4],
            [x + box.width - 4, y + 4],
            [x + box.width - 4, y + box.height - 4],
            [x + 4, y + box.height - 4],
          ];
          if (corners.some((c, m) => segmentsCross(p, q, c, corners[(m + 1) % 4] as Point))) {
            cost += THROUGH_BOX;
          }
        }
        for (let j = i + 1; j < paths.length; j++) {
          const other = lines[j] as (typeof lines)[number];
          if ([line.from, line.to].some((end) => end === other.from || end === other.to)) continue;
          const theirs = paths[j] as Point[];
          for (let m = 1; m < theirs.length; m++) {
            const [r, t] = [theirs[m - 1], theirs[m]] as [Point, Point];
            if (
              Math.max(r[0], t[0]) < minX ||
              Math.min(r[0], t[0]) > maxX ||
              Math.max(r[1], t[1]) < minY ||
              Math.min(r[1], t[1]) > maxY
            )
              continue;
            const at = crossingPoint(p, q, r, t);
            // Where lines of one trunk cross another line, they cross it once.
            if (at !== undefined)
              crossings.add(`${String(Math.round(at[0]))},${String(Math.round(at[1]))}`);
          }
        }
      }
    });
    return cost + crossings.size * CROSSING;
  };
  const besideHolds = (row: (string | undefined)[]): boolean =>
    row.every((id, n) => {
      const partners = id === undefined ? undefined : input.besideOf.get(id);
      if (partners === undefined) return true;
      // A neighbour on the same line.
      const line = Math.floor(n / columns);
      return [n - 1, n + 1].some((k) => {
        const near = row[k];
        return Math.floor(k / columns) === line && near !== undefined && partners.includes(near);
      });
    });
  // A row stands as the beside rule says before the search moves it.
  state.forEach((row, n) => {
    if (besideHolds(row)) return;
    const ids = row.filter((id) => id !== undefined);
    const ordered: string[] = [];
    for (const id of ids) {
      if (input.besideOf.has(id)) continue;
      ordered.push(id);
      for (const other of ids) {
        if (input.besideOf.get(other)?.includes(id) === true && !ordered.includes(other)) {
          ordered.push(other);
        }
      }
    }
    for (const id of ids) if (!ordered.includes(id)) ordered.push(id);
    state[n] = slotsOf(ordered);
  });
  const movable = state.flatMap((row, n) => (row.some((id) => id !== undefined) ? [n] : []));
  let seed = 7;
  const random = (): number => {
    seed = (seed * 48271) % 2147483647;
    return seed / 2147483647;
  };
  let best = state.map((row) => [...row]);
  let least = costOf(best);
  for (
    let search = 0;
    search < (input.searches ?? SEARCHES) && movable.length > 0 && least > 0;
    search++
  ) {
    const current = best.map((row) => [...row]);
    if (search > 0) {
      // A shuffle of each row that keeps the beside rule.
      for (const n of movable) {
        const row = current[n] as (string | undefined)[];
        for (let k = row.length - 1; k > 0; k--) {
          const j = Math.floor(random() * (k + 1));
          [row[k], row[j]] = [row[j], row[k]];
          if (!besideHolds(row)) [row[k], row[j]] = [row[j], row[k]];
        }
      }
    }
    let cost = costOf(current);
    for (let step = 0; step < STEPS && least > 0; step++) {
      const temperature = HOT * Math.pow(COLD / HOT, step / STEPS);
      const n = movable[Math.floor(random() * movable.length)] as number;
      const row = current[n] as (string | undefined)[];
      const i = Math.floor(random() * row.length);
      const j = Math.floor(random() * row.length);
      if (i === j || (row[i] === undefined && row[j] === undefined)) continue;
      [row[i], row[j]] = [row[j], row[i]];
      if (!besideHolds(row)) {
        [row[i], row[j]] = [row[j], row[i]];
        continue;
      }
      const tried = costOf(current);
      if (tried <= cost || random() < Math.exp((cost - tried) / temperature)) {
        cost = tried;
        if (cost < least - 1e-9) {
          least = cost;
          best = current.map((other) => [...other]);
        }
      } else {
        [row[i], row[j]] = [row[j], row[i]];
      }
    }
  }
  return best;
}
