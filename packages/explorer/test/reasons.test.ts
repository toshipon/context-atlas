import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  h,
  pageView,
  reasonsOfSetting,
  textOf,
  type ExplorerData,
} from '../src/index.ts';

/**
 * Whether a reason is recorded for a setting is said by one rule (ADR 0171). The command line
 * says it by `core.ReasonsOfSetting` (a context, the tool of the server, inspect, the wiki) and
 * writes what it says of every setting of these documents into `golden/reasons.json`
 * (`go test ./internal/integration -run TestTheReasonsOfEverySetting -update`); the explorer works
 * it out in the browser, and must say the same of every setting.
 */
const GOLDEN = fileURLToPath(new URL('./golden/', import.meta.url));
type Said = Record<string, { entity: string; status: string; records: string[] }[]>;
const kept = JSON.parse(readFileSync(GOLDEN + 'reasons.json', 'utf8')) as Record<string, Said>;
const documents = readdirSync(GOLDEN).filter((name) => name.endsWith('.data.json'));

describe('the reasons of a setting', () => {
  it('are kept for every data document', () => {
    expect(Object.keys(kept).sort()).toEqual(
      documents.map((name) => name.slice(0, -'.data.json'.length)).sort(),
    );
  });

  for (const name of documents) {
    it(`are what the command line says, on ${name}`, () => {
      const data = JSON.parse(readFileSync(GOLDEN + name, 'utf8')) as ExplorerData;
      const lookup = createLookup(data);
      const said: Said = {};
      for (const entity of data.index.entities) {
        if (lookup.coreTypeOf(entity.type) !== 'configuration') continue;
        const reasons = reasonsOfSetting(lookup, entity.id);
        if (reasons.length === 0) continue;
        said[entity.id] = reasons.map((reason) => ({
          entity: reason.entity.id,
          status: reason.status,
          records: reason.records.map((record) => record.id),
        }));
      }
      expect(said).toEqual(kept[name.slice(0, -'.data.json'.length)]);
    });
  }

  it('are said on the page of a setting, a comment as a reason that is inferred', () => {
    const data = JSON.parse(readFileSync(GOLDEN + 'multienv.data.json', 'utf8')) as ExplorerData;
    const lookup = createLookup(data, 'ja');
    const page = pageView(lookup, {
      page: 'entity',
      id: 'config:infra/envs/prod/terraform.tfvars/enable_overseer',
    });
    const reason = elementsOf(page).find((element) => element.attrs['data-reason'] !== undefined);
    expect(reason?.attrs['data-reason']).toBe('inferred');
    const statement = elementsOf(reason ?? h('div')).find(
      (element) => element.attrs['data-record'] !== undefined,
    );
    expect(statement?.attrs['data-record']).toBe(
      'claim:config:infra/envs/prod/terraform.tfvars/enable_overseer/comment',
    );
    expect(statement?.attrs['data-status']).toBe('inference');
    const body = elementsOf(statement ?? h('div')).find(
      (element) => element.attrs.class === 'statement__body',
    );
    expect(body && textOf(body)).toBe(
      '理由（推測）：Audit requirement (WI #9001, invented): production keeps Overseer on.',
    );
    expect(textOf(statement ?? h('div'))).toContain('infra/envs/prod/terraform.tfvars:5');
  });
});

describe('a reason that may be out of date (ADR 0176)', () => {
  const comment = 'claim:config:infra/envs/stg/terraform.tfvars/log_retention_days/comment';
  const golden = JSON.parse(readFileSync(GOLDEN + 'multienv.data.json', 'utf8')) as ExplorerData;
  const data: ExplorerData = {
    ...golden,
    audit: {
      items: golden.audit?.items ?? [],
      lastRun: {
        at: '2026-12-03T00:00:00.000Z',
        mode: 'update',
        values: [],
        staleReasons: [{ claimId: comment, setting: 'log_retention_days', from: '30', to: '60' }],
      },
    },
  };
  const stale = (tree: ReturnType<typeof pageView>): string[] =>
    elementsOf(tree)
      .filter((element) => element.attrs['data-stale'] === comment)
      .map((element) => textOf(element));

  it('is said beside the reason on the page of the setting, in the comparison and on page 6', () => {
    for (const [language, said] of [
      ['en', ' (may be out of date: the value changed 30 → 60)'],
      ['ja', '（理由が古い可能性：値が 30 → 60 に変わった）'],
    ] as const) {
      const lookup = createLookup(data, language);
      const pages = [
        pageView(lookup, {
          page: 'entity',
          id: 'config:infra/envs/stg/terraform.tfvars/log_retention_days',
        }),
        pageView(lookup, { page: 'environments', family: 'infra/envs' }),
        pageView(lookup, { page: 'wiki', id: 'operations' }),
      ];
      for (const page of pages) expect(stale(page)).toContain(said);
    }
  });

  it('is not said when no run says it', () => {
    const lookup = createLookup(golden, 'ja');
    const page = pageView(lookup, {
      page: 'entity',
      id: 'config:infra/envs/stg/terraform.tfvars/log_retention_days',
    });
    expect(stale(page)).toEqual([]);
    expect(textOf(h('div', {}, page))).not.toContain('理由が古い可能性');
  });
});
