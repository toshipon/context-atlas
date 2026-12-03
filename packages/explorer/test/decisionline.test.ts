import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { createLookup, elementsOf, pageView, textOf, type ExplorerData } from '../src/index.ts';
import { claimLine, entityLine } from '../src/views/common.ts';

/**
 * What a decision record decides was shown as the English of its source, and on a setting as
 * 原文（英語）「…」の決定：原文（英語）「…」, the title and the decision both marked (the interviews of
 * 2026-12-03). With a line of `atlas summarize --kind decision-line` in the language of the page
 * it is said first, as an inference, the source folded under it; without one, the source once.
 */
const data = JSON.parse(
  readFileSync(fileURLToPath(new URL('./golden/aws-built.data.json', import.meta.url)), 'utf8'),
) as ExplorerData;
const DECISION = 'decision:adr-0003';
const DECIDED =
  'claim:config:infra/aws_db_instance.orders/backup_retention_period/decided/decision:adr-0003';
const SUMMARY = 'ADR 0003 はバックアップの保持期間を 14 日にすると決めています。';

const summarized: ExplorerData = {
  ...data,
  explanations: {
    notice: '',
    items: [
      {
        kind: 'decision-line',
        subject: DECISION,
        title: 'ADR 0003: Database backup retention',
        language: 'ja',
        status: 'inference',
        generatedBy: { kind: 'agent', id: 'fake:explainer' },
        generatedAt: '2026-12-03T00:00:00Z',
        sentences: [
          {
            text: SUMMARY,
            citations: [
              {
                evidenceId: 'ev:docs/adr/0003-rds-backup-retention.md#L12-12',
                sourceId: 'src:project',
                path: 'docs/adr/0003-rds-backup-retention.md',
                lines: { start: 12, end: 12 },
                quote: 'Set the backup retention period to 14 days.',
              },
            ],
          },
        ],
        proposed: 1,
        dropped: 0,
      },
    ],
  },
};

function decided(view: ExplorerData) {
  const lookup = createLookup(view, 'ja');
  const claim = lookup.claim(DECIDED);
  if (claim === undefined) throw new Error('the fixture has the claim');
  return claimLine(lookup, claim);
}

function decision(view: ExplorerData) {
  const lookup = createLookup(view, 'ja');
  const entity = lookup.entity(DECISION);
  if (entity === undefined) throw new Error('the fixture has the decision');
  return entityLine(lookup, entity);
}

describe('what a decision record decides', () => {
  // Without a summary it was 「… の決定：原文（英語）「…」」 (the eighth interviews): what the
  // heading and the recorded state give is said first in Japanese, the source folded under it.
  it('is said first by its heading and its state without a summary, the source folded', () => {
    for (const line of [decided(data), decision(data)]) {
      const text = textOf(line);
      expect(text).toContain('ADR 0003: Database backup retention');
      expect(text).toContain('承認済み（accepted）の決定');
      expect(text).not.toContain('原文（英語）「ADR 0003');
      const folded = elementsOf(line).find((element) => element.tag === 'details');
      expect(textOf(folded ?? line)).toContain('Set the backup retention period to 14 days.');
      expect(text.indexOf('承認済み')).toBeLessThan(text.indexOf('Set the backup retention'));
    }
  });

  // A state said with a reason ("proposed. It is implemented, …") is said by its first word.
  it('says the state by the first word of its line', () => {
    const reasoned: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        claims: data.index.claims.map((claim) =>
          claim.subjectIds[0] === DECISION && claim.statement.startsWith('Recorded status: ')
            ? {
                ...claim,
                statement: 'Recorded status: proposed. It is implemented, as phase 2 needed it.',
              }
            : claim,
        ),
      },
    };
    expect(textOf(decision(reasoned))).toContain('提案中（proposed）の決定');
  });

  // The page of the decision said it three times: under its name, as its own claim and as the
  // claim of the setting it decides (the eighth interviews). It is said once.
  it('is said once on the page of the decision', () => {
    for (const view of [data, summarized]) {
      const page = pageView(createLookup(view, 'ja'), { page: 'entity', id: DECISION });
      expect(textOf(page).split('Set the backup retention period to 14 days.').length - 1).toBe(1);
    }
  });

  it('is said first by the summary in the language of the page, the source folded', () => {
    for (const line of [decided(summarized), decision(summarized)]) {
      const text = textOf(line);
      expect(text).toContain(SUMMARY);
      expect(text).toContain('生成した要約・推測');
      const folded = elementsOf(line).find((element) => element.tag === 'details');
      expect(folded, 'the source folded').toBeDefined();
      expect(textOf(folded ?? line)).toContain('Set the backup retention period to 14 days.');
      expect(text.indexOf(SUMMARY)).toBeLessThan(text.indexOf('Set the backup retention'));
    }
  });

  it('is the source in a page of another language', () => {
    const lookup = createLookup(summarized, 'en');
    const entity = lookup.entity(DECISION);
    if (entity === undefined) throw new Error('the fixture has the decision');
    expect(textOf(entityLine(lookup, entity))).not.toContain(SUMMARY);
  });
});
