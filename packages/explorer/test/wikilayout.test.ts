import { describe, expect, it } from 'vitest';
import { arrangeRows, type RowsToArrange } from '../src/views/wikilayout.ts';

const input: RowsToArrange = {
  rows: [
    ['a', 'b', 'c'],
    ['d', 'e', 'f'],
  ],
  lines: [
    { from: 'a', to: 'f' },
    { from: 'c', to: 'd' },
    { from: 'b', to: 'e' },
  ],
  columns: 4,
  besideOf: new Map(),
  box: { width: 100, height: 40 },
  gap: { x: 20, y: 40 },
  left: 10,
  top: 10,
};

describe('the arrangement of rows', () => {
  it('is the same every time, and what one caller changes of it is not given to the next', () => {
    const first = arrangeRows(input);
    const again = arrangeRows({ ...input, rows: input.rows.map((row) => [...row]) });
    expect(again).toEqual(first);
    (again[0] as (string | undefined)[])[0] = 'changed';
    expect(arrangeRows(input)).toEqual(first);
  });

  it('keeps the order given when it is told not to search', () => {
    expect(arrangeRows({ ...input, searches: 0 })[0]?.filter((id) => id !== undefined)).toEqual([
      'a',
      'b',
      'c',
    ]);
  });
});
