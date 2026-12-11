import { describe, expect, it } from 'vitest';
import { createLookup, elementsOf, inLanguage, textOf, type EvidenceRef } from '../src/index.ts';
import { locatorView } from '../src/views/common.ts';
import { loadBuiltAws } from './golden.ts';

/** The index keeps no hash of lines a secret was detected in, and a page says so (ADR 0189). */
describe('evidence with no hash', () => {
  it('is said not to be verifiable, in both languages, and other evidence is not', async () => {
    const data = await loadBuiltAws();
    const [first, second] = data.index.evidence;
    if (!first || !second) throw new Error('the fixture holds no evidence');
    const marked = {
      ...data,
      index: {
        ...data.index,
        evidence: data.index.evidence.map((record) =>
          record.id === first.id ? { ...record, unverifiable: true as const } : record,
        ),
      },
    };
    const lookup = createLookup(marked);
    const shown = (id: string, language: 'en' | 'ja') => {
      const spoken = inLanguage(lookup, language);
      return locatorView(spoken, spoken.evidence(id) as EvidenceRef);
    };
    expect(textOf(shown(first.id, 'en'))).toContain('cannot be verified by hash');
    expect(textOf(shown(first.id, 'ja'))).toContain('ハッシュで確かめられない');
    expect(
      elementsOf(shown(first.id, 'en')).some((e) => e.attrs['data-unverifiable'] !== undefined),
    ).toBe(true);
    expect(textOf(shown(second.id, 'en'))).not.toContain('verified');
  });
});
