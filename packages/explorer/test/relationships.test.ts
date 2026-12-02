import { describe, expect, it } from 'vitest';
import { createLookup } from '../src/lookup.ts';
import { recordLine } from '../src/views/common.ts';
import { textOf } from '../src/vnode.ts';
import { en } from '../src/i18n/en.ts';
import { ja } from '../src/i18n/ja.ts';
import { loadData } from './golden.ts';

describe('the types of relationship', () => {
  it('are said in the words of the page, with the type after them (ADR 0087)', () => {
    expect(ja.relationship('contradicts')).toBe('矛盾（contradicts）');
    expect(ja.relationship('part_of')).toBe('一部（part_of）');
    // A type a domain adds is shown as it is.
    expect(ja.relationship('aws:attached_to')).toBe('aws:attached_to');
    expect(en.relationship('contradicts')).toBe('contradicts');
  });

  it('are said so where a gap or a record names one', async () => {
    const data = await loadData('aws');
    const edge = data.index.relationships.find((record) => record.type === 'decided_by');
    expect(edge).toBeDefined();
    if (edge === undefined) return;
    expect(textOf(recordLine(createLookup(data, 'ja'), edge))).toContain('決定（decided_by） →');
    expect(textOf(recordLine(createLookup(data, 'en'), edge))).toContain('decided_by →');
  });
});
