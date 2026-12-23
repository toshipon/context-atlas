import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  hrefOf,
  pageView,
  parseRoute,
  textOf,
  type ExplorerData,
  type VElement,
} from '../src/index.ts';
import type { RevisitJson } from '../src/data.ts';

/**
 * Where to pick up, and what is open (ADR 0077): the counts the Overview opens with, and the page
 * that lists every conflict, proposal and unknown with what bears on it. Measured on the data
 * document of the index the AWS fixture's files give (`aws-built`) and of its ground truth.
 */
const load = (name: string): ExplorerData =>
  JSON.parse(
    readFileSync(fileURLToPath(new URL(`./golden/${name}.data.json`, import.meta.url)), 'utf8'),
  ) as ExplorerData;
const built = load('aws-built');
const truth = load('aws');

const cards = (tree: VElement): Record<string, { count: string; href: string }> =>
  Object.fromEntries(
    elementsOf(tree)
      .filter((element) => element.attrs['data-status-card'] !== undefined)
      .map((element) => [
        String(element.attrs['data-status-card']),
        {
          count: textOf(
            elementsOf(element).find((child) => child.attrs['class'] === 'status-card__count') ??
              element,
          ),
          href: String(element.attrs['href']),
        },
      ]),
  );

describe('the address of what is open', () => {
  it('is #/gaps, and #/audit with a section', () => {
    expect(parseRoute('#/gaps')).toEqual({ page: 'audit' });
    expect(parseRoute('#/audit')).toEqual({ page: 'audit' });
    expect(parseRoute('#/audit/proposals')).toEqual({ page: 'audit', section: 'proposals' });
    expect(parseRoute('#/audit/nothing')).toEqual({ page: 'audit' });
    expect(hrefOf({ page: 'audit', section: 'unknowns' })).toBe('#/audit/unknowns');
    expect(parseRoute(hrefOf({ page: 'audit', section: 'changes' }))).toEqual({
      page: 'audit',
      section: 'changes',
    });
    // The pages of one kind of gap stay where they were.
    expect(parseRoute('#/gaps/conflict/0')).toEqual({ page: 'gaps', kind: 'conflict', from: 0 });
  });
});

describe('the counts the Overview opens with', () => {
  it('are of the records, each a link to where they are listed', () => {
    for (const route of [{ page: 'home' }, { page: 'overview' }] as const) {
      const found = cards(pageView(createLookup(built), route));
      expect(found).toEqual({
        decisions: { count: '2', href: '#/decisions/0' },
        // A disagreement and a proposal said by a claim and drawn by a relationship are one each
        // (ADR 0084).
        proposals: { count: '1', href: '#/audit/proposals' },
        conflicts: { count: '1', href: '#/audit/conflicts' },
        // The first index made every record: the card says so instead of a count.
        changes: { count: 'First', href: '#/audit/changes' },
        unknowns: { count: '0', href: '#/audit/unknowns' },
      });
    }
  });

  it('count an unknown a document could answer, and not one about what the tool did not read', () => {
    expect(cards(pageView(createLookup(truth), { page: 'home' }))['unknowns']?.count).toBe('1');
    const text = textOf(pageView(createLookup(built), { page: 'home' }));
    expect(text).toContain('of 10 unknowns; 10 are about what the tool does not read');
  });

  it('say that a first index is the first, and not that it changed every record', () => {
    const text = textOf(pageView(createLookup(built), { page: 'home' }));
    expect(text).toContain('This is the first index');
    expect(textOf(pageView(createLookup(built, 'ja'), { page: 'home' }))).toContain(
      '初回の index です',
    );
    expect(text).not.toContain('177');
    // Only that it is the first (Y4).
    const note = elementsOf(pageView(createLookup(built, 'ja'), { page: 'home' })).find(
      (e) => e.attrs['data-status-card'] === 'changes',
    );
    expect(textOf(note ?? '')).toBe('初回前回の index から新しく・変わった記録初回の index です。');
  });

  it('count what is new and what changed since the index before', () => {
    const at = built.audit?.lastRun?.at ?? '';
    const before = '2026-11-20T00:00:00Z';
    // Two records made before the run and changed by it, one made before and not changed.
    const [made, changed, kept, ...rest] = built.index.claims;
    if (made === undefined || changed === undefined || kept === undefined) throw new Error();
    const data: ExplorerData = {
      ...built,
      index: {
        ...built.index,
        claims: [
          made,
          { ...changed, createdAt: before },
          { ...kept, createdAt: before, updatedAt: before },
          ...rest,
        ],
      },
    };
    const found = cards(pageView(createLookup(data), { page: 'home' }));
    expect(found['changes']?.count).toBe(String(countChanged(data)));
    const text = textOf(pageView(createLookup(data), { page: 'home' }));
    expect(text).toContain(`${String(countChanged(data) - 1)} new, 1 changed; last run ${at}`);
    // A full run over an index before is a rebuild, not "all" of the records (Y4).
    expect(textOf(pageView(createLookup(data, 'ja'), { page: 'home' }))).toContain(
      `新規 ${String(countChanged(data) - 1)} 件・変更 1 件（前回の実行 ${at}、全件を作り直した実行）`,
    );
  });

  it('say what each disagreement and proposal says, a line each, under the cards', () => {
    const lines = elementsOf(pageView(createLookup(built), { page: 'home' })).filter(
      (element) => element.attrs['data-status-line'] !== undefined,
    );
    expect(lines.map((line) => line.attrs['data-status-line'])).toEqual(['conflict', 'proposal']);
    expect(textOf(lines[0] ?? '')).toContain(
      'docs/runbook.md says 7 days at line 5; the configuration sets 14.',
    );
    expect(textOf(lines[1] ?? '')).toContain(
      'ORD-57 asks for 35 days and is not closed; the configuration sets 14.',
    );
    // On the Overview each is the record, with its status and its lines; in the wiki, a sentence
    // with the marks of its lines and no card.
    const statementsOf = (route: { page: 'overview' } | { page: 'home' }) =>
      elementsOf(pageView(createLookup(built), route))
        .filter((element) => element.attrs['data-status-line'] !== undefined)
        .map((line) => elementsOf(line).some((e) => e.attrs['data-record'] !== undefined));
    expect(statementsOf({ page: 'overview' })).toEqual([true, true]);
    expect(statementsOf({ page: 'home' })).toEqual([false, false]);
    expect(
      lines.every((line) => elementsOf(line).some((e) => e.attrs['data-cite'] !== undefined)),
    ).toBe(true);
    const japanese = textOf(pageView(createLookup(built, 'ja'), { page: 'home' }));
    expect(japanese).toContain('ORD-57 は 35 days を求めていて、閉じていません。');
  });

  it('are in Japanese in the Japanese page', () => {
    const text = textOf(pageView(createLookup(built, 'ja'), { page: 'home' }));
    expect(text).toContain('決定');
    expect(text).toContain('未決の提案');
    expect(text).toContain('矛盾');
  });
});

describe('the page of what is open', () => {
  const rowsOf = (tree: VElement) =>
    elementsOf(tree).filter((element) => element.attrs['data-audit-record'] !== undefined);

  it('lists every conflict, proposal and unknown with its decisions, open tickets and lines', () => {
    const tree = pageView(createLookup(truth), { page: 'audit' });
    const rows = rowsOf(tree);
    expect(rows.map((row) => row.attrs['data-audit-record'])).toEqual([
      'claim:backup-retention-conflict',
      'claim:backup-retention-35-proposal',
      'claim:deletion-protection-rationale',
    ]);
    // The disagreement and the proposal share their decision and ticket: one card says them.
    const conflict = elementsOf(tree).find((e) => e.attrs['data-audit-shared'] !== undefined);
    if (conflict === undefined) throw new Error('no card');
    const links = elementsOf(conflict).map((element) => element.attrs['href']);
    expect(links).toContain(hrefOf({ page: 'entity', id: 'decision:adr-0003' }));
    expect(links).toContain(hrefOf({ page: 'entity', id: 'issue:ORD-57' }));
    expect(
      elementsOf(conflict).some((element) => element.attrs['data-evidence'] !== undefined),
    ).toBe(true);
    expect(textOf(conflict)).not.toContain('No decision is recorded about it.');
  });

  it('says when nothing bears on a row', () => {
    const tree = pageView(createLookup(truth), { page: 'audit' });
    const unknown = rowsOf(tree).at(-1);
    if (unknown === undefined) throw new Error('no row');
    expect(textOf(unknown)).toContain('No decision is recorded');
    expect(textOf(unknown)).toContain('No open ticket');
  });

  it('lists a disagreement said by a claim and drawn by a relationship once', () => {
    const rows = rowsOf(pageView(createLookup(built), { page: 'audit' }));
    const ids = rows.map((row) => String(row.attrs['data-audit-record']));
    expect(ids.filter((id) => id.startsWith('rel:'))).toEqual([]);
    expect(rows.filter((row) => row.attrs['data-audit-kind'] === 'conflict')).toHaveLength(1);
    expect(rows.filter((row) => row.attrs['data-audit-kind'] === 'proposal')).toHaveLength(1);
    const text = textOf(pageView(createLookup(built, 'ja'), { page: 'audit' }));
    expect(text).toContain('矛盾（1）');
    expect(text).toContain('未決の提案（1）');
  });

  it('says what the unknowns are, who can fill them and how', () => {
    const text = textOf(pageView(createLookup(built, 'ja'), { page: 'audit' }));
    expect(text).toContain(
      '分からないこととして記録されたものが 10 件あります。そのうち 0 件は、知っている人がプロジェクトの文書に答えを書けば、次の index で埋まります。',
    );
    expect(text).not.toContain('文書で埋められる不明点');
  });

  it('keeps one section when the address names it', () => {
    const tree = pageView(createLookup(built), { page: 'audit', section: 'unknowns' });
    const kinds = new Set(rowsOf(tree).map((row) => row.attrs['data-audit-kind']));
    expect([...kinds]).toEqual(['unknown']);
    // The unknowns about what the tool did not read are said apart.
    expect(rowsOf(tree).every((row) => row.attrs['data-fillable'] === 'false')).toBe(true);
  });

  it('lists what changed since the index before, and nothing as changed on a first index', () => {
    const changedIn = (data: ExplorerData) =>
      elementsOf(pageView(createLookup(data), { page: 'audit', section: 'changes' })).filter(
        (element) => element.attrs['data-changed'] !== undefined,
      );
    expect(changedIn(built)).toEqual([]);
    expect(textOf(pageView(createLookup(built), { page: 'audit' }))).toContain(
      'this is the first index',
    );
    const [first, ...rest] = built.index.claims;
    if (first === undefined) throw new Error();
    const before = '2026-11-20T00:00:00Z';
    const later: ExplorerData = {
      ...built,
      index: {
        ...built.index,
        entities: built.index.entities.map((e) => ({ ...e, createdAt: before, updatedAt: before })),
        relationships: built.index.relationships.map((r) => ({
          ...r,
          createdAt: before,
          updatedAt: before,
        })),
        claims: [
          { ...first, createdAt: before },
          ...rest.map((c) => ({ ...c, createdAt: before, updatedAt: before })),
        ],
      },
    };
    expect(changedIn(later).map((element) => element.attrs['data-changed'])).toEqual([first.id]);
  });

  it('says a value a run changed with what it was and is, and a withheld one only as changed (ADR 0172)', () => {
    const before = '2026-11-20T00:00:00Z';
    const at = built.audit?.lastRun?.at ?? '';
    const value = built.index.claims.find((claim) => claim.id.endsWith('/desired_count/value'));
    const secret = built.index.claims.find((claim) => claim.id.endsWith('/instance_class/value'));
    if (value === undefined || secret === undefined || built.audit === undefined) throw new Error();
    const changed = new Set([value.id, secret.id]);
    const later: ExplorerData = {
      ...built,
      index: {
        ...built.index,
        entities: built.index.entities.map((e) => ({ ...e, createdAt: before, updatedAt: before })),
        relationships: built.index.relationships.map((r) => ({
          ...r,
          createdAt: before,
          updatedAt: before,
        })),
        claims: built.index.claims.map((c) => ({
          ...c,
          createdAt: before,
          updatedAt: changed.has(c.id) ? at : before,
        })),
      },
      audit: {
        ...built.audit,
        lastRun: {
          at,
          mode: 'update',
          values: [
            {
              claimId: value.id,
              at: 'infra/main.tf:32',
              setting: 'desired_count',
              from: '2',
              to: '5',
            },
            {
              claimId: secret.id,
              at: 'infra/main.tf:19',
              setting: 'instance_class',
              withheld: true,
            },
          ],
        },
      },
    };
    const said = elementsOf(
      pageView(createLookup(later, 'ja'), { page: 'audit', section: 'changes' }),
    )
      .filter((element) => element.attrs['data-value-change'] !== undefined)
      .map(textOf);
    expect([...said].sort()).toEqual([
      'infra/main.tf:19 instance_class の値は非公開で変わりました',
      'infra/main.tf:32 desired_count 2 → 5',
    ]);
  });

  it('says each disagreement and proposal once: the cards above count and link, the rows say (Y4)', () => {
    const tree = pageView(createLookup(built, 'ja'), { page: 'audit' });
    expect(elementsOf(tree).filter((e) => e.attrs['data-status-line'] !== undefined)).toEqual([]);
    expect(Object.keys(cards(tree))).toHaveLength(5);
    const text = textOf(tree);
    const once = (said: string) => text.split(said).length - 1;
    expect(once('ORD-57 は 35 days を求めていて、閉じていません。')).toBe(1);
    expect(once('docs/runbook.md の 5 行目は 7 days としていますが')).toBe(1);
  });

  it('heads the unknowns with how many can be filled, the others apart (Y4)', () => {
    expect(textOf(pageView(createLookup(built, 'ja'), { page: 'audit' }))).toContain(
      '不明点：埋められる 0 件（ツールが読まない部分 10 件は別）',
    );
    expect(textOf(pageView(createLookup(built), { page: 'audit' }))).toContain(
      'Unknowns: 0 fillable (10 about what the tool does not read, apart)',
    );
  });

  it('is titled in the tab', () => {
    const tree = pageView(createLookup(built), { page: 'audit' });
    expect(textOf(elementsOf(tree).find((element) => element.tag === 'h1') ?? tree)).toBe(
      'What is open',
    );
  });
});

function countChanged(data: ExplorerData): number {
  const at = data.audit?.lastRun?.at;
  const { entities, relationships, claims } = data.index;
  return [...entities, ...relationships, ...claims].filter((record) => record.updatedAt === at)
    .length;
}

describe('what is open, counted and said once (ADR 0112)', () => {
  it('names no kind it counts none of, in the title of a card of what shares its decisions', () => {
    const words = createLookup(built, 'ja').words.audit;
    expect(words.shared(0, 2)).toBe('未決の提案 2 件');
    expect(words.shared(1, 1)).toBe('矛盾と未決の提案');
    expect(createLookup(built).words.audit.shared(0, 2)).toBe('2 proposals not decided');
    expect(createLookup(built).words.audit.shared(1, 1)).toBe(
      'Disagreement and proposal not decided',
    );
  });

  const cardOf = (tree: VElement, name: string): string =>
    textOf(elementsOf(tree).find((e) => e.attrs['data-status-card'] === name) ?? '');

  it('says the unit of each card: the decisions that bear on what is open, an item each', () => {
    const tree = pageView(createLookup(built), { page: 'home' });
    expect(cardOf(tree, 'decisions')).toContain('1 of them bear on what is open');
    expect(cardOf(tree, 'conflicts')).toContain('an item each, however many records say it');
    const japanese = pageView(createLookup(built, 'ja'), { page: 'home' });
    expect(cardOf(japanese, 'decisions')).toContain('うち未解決の論点に関わるもの 1 件');
    expect(cardOf(japanese, 'proposals')).toContain('論点ごとに 1 件');
  });

  it('says a disagreement and a proposal about the same decisions and tickets in one card', () => {
    for (const data of [built, truth]) {
      const tree = pageView(createLookup(data, 'ja'), { page: 'audit' });
      const shared = elementsOf(tree).filter((e) => e.attrs['data-audit-shared'] !== undefined);
      expect(shared).toHaveLength(1);
      const card = shared[0];
      if (card === undefined) throw new Error('no card');
      expect(textOf(card)).toContain('矛盾と未決の提案');
      // What the card is to the counts above, in one line (the interviews of 2026-12-03).
      expect(textOf(card)).toContain(
        '上のカードに数えた論点のうち、同じ決定とチケットに関わる 2 件です。',
      );
      const kinds = elementsOf(card)
        .filter((e) => e.attrs['data-audit-record'] !== undefined)
        .map((e) => e.attrs['data-audit-kind']);
      expect(kinds).toEqual(['conflict', 'proposal']);
      // The decision and the ticket are said once on the page, in that card.
      const text = ['audit-conflicts', 'audit-proposals']
        .map((name) => textOf(elementsOf(tree).find((e) => e.attrs['data-section'] === name) ?? ''))
        .join('');
      const once = (said: string) => text.split(said).length - 1;
      expect(once('Set the backup retention period to 14 days.')).toBe(1);
      expect(once('Raise database backup retention to 35 days')).toBe(1);
      expect(textOf(card)).toContain('Set the backup retention period to 14 days.');
      // The section of the proposals says where it is.
      expect(text).toContain('上の「矛盾と未決の提案」に示しました');
    }
    // A section on its own holds the whole card.
    const proposals = pageView(createLookup(built), { page: 'audit', section: 'proposals' });
    expect(
      elementsOf(proposals).filter((e) => e.attrs['data-audit-shared'] !== undefined),
    ).toHaveLength(1);
  });
});

/**
 * On this repository each of 99 proposals was said with the same list of decisions (the eighth
 * interviews). A decision that bears on every record of a section is said once, at its head, and
 * each record says only the others.
 */
describe('the decisions every record of a section shares', () => {
  it('are said once at the head of the section', () => {
    const records = built.index.entities
      .filter((entity) => entity.id.startsWith('resource:'))
      .slice(0, 3)
      .map((entity) => entity.id);
    const shared: ExplorerData = {
      ...built,
      audit: {
        ...(built.audit ?? { items: [] }),
        items: records.map((recordId, at) => ({
          recordId,
          kind: 'proposal' as const,
          decisions: at === 0 ? ['decision:adr-0003', 'decision:adr-0005'] : ['decision:adr-0003'],
          openIssues: [],
          evidence: [],
        })),
      },
    };
    const tree = pageView(createLookup(shared, 'ja'), { page: 'audit', section: 'proposals' });
    const head = elementsOf(tree).filter(
      (element) => element.attrs['data-common-decisions'] !== undefined,
    );
    expect(head.length).toBe(1);
    expect(textOf(head[0] ?? tree)).toContain('ADR 0003');
    const rows = elementsOf(tree).filter(
      (element) => typeof element.attrs['data-audit-record'] === 'string',
    );
    expect(rows.length).toBe(3);
    for (const one of rows) expect(textOf(one)).not.toContain('ADR 0003');
    expect(textOf(rows[0] ?? tree)).toContain('ADR 0005');
  });
});

/**
 * A reason that may be out of date was said on the page of its setting and in the wiki, not in
 * the list of what is open; a comment that says the other of its value was said nowhere (the
 * eighth interviews). Both are listed in one section, the second to be checked.
 */
describe('the reasons that may be out of date', () => {
  it('are a section of what is open, with the comments at odds with their value to check', () => {
    const comments = built.index.claims.slice(0, 2).map((claim) => claim.id);
    const [stale = '', odd = ''] = comments;
    const run = built.audit?.lastRun ?? { at: '2026-12-03T00:00:00Z', mode: 'update' as const };
    const listed: ExplorerData = {
      ...built,
      audit: {
        ...(built.audit ?? { items: [] }),
        lastRun: { ...run, staleReasons: [{ claimId: stale, setting: 'a', from: '30', to: '60' }] },
        atOdds: [{ claimId: odd, setting: 'b', from: 'true', to: 'false' }],
      },
    };
    const tree = pageView(createLookup(listed, 'ja'), { page: 'audit' });
    const section = elementsOf(tree).find(
      (element) => element.attrs['data-section'] === 'audit-reasons',
    );
    expect(section).toBeDefined();
    const text = textOf(section ?? tree);
    expect(text).toContain('理由が古い可能性（2 件）');
    expect(text).toContain('30 → 60');
    expect(text).toContain('要確認');
    const rows = elementsOf(section ?? tree).filter(
      (element) => element.attrs['data-reason-record'] !== undefined,
    );
    expect(rows.map((one) => one.attrs['data-reason-record'])).toEqual([stale, odd]);
    // The comments next to a flag that were not read as on or off are counted (the ninth
    // interviews), with no section of their own.
    const unread = pageView(
      createLookup(
        {
          ...listed,
          audit: { ...listed.audit, items: listed.audit?.items ?? [], commentsNotRead: 3 },
        },
        'ja',
      ),
      { page: 'audit' },
    );
    expect(textOf(unread)).toContain(
      'オンともオフとも読めなかったフラグのコメントが 3 件あり、確かめていません。',
    );
    // Nothing to list, no section.
    const none = pageView(createLookup(built, 'ja'), { page: 'audit' });
    expect(
      elementsOf(none).some((element) => element.attrs['data-section'] === 'audit-reasons'),
    ).toBe(false);
  });
});

/** The conditions to look at a decision again whose objects changed (ADR 0192). */
describe('the conditions to look at a decision again', () => {
  const [first = '', second = ''] = built.index.claims.slice(0, 2).map((claim) => claim.id);
  const run = built.audit?.lastRun ?? { at: '2026-12-23T00:00:00Z', mode: 'update' as const };
  const sectionOf = (revisit: readonly RevisitJson[]): VElement | undefined => {
    const data: ExplorerData = {
      ...built,
      audit: { ...(built.audit ?? { items: [] }), lastRun: { ...run, revisit } },
    };
    return elementsOf(pageView(createLookup(data, 'ja'), { page: 'audit' })).find(
      (element) => element.attrs['data-section'] === 'audit-revisit',
    );
  };

  it('are listed once each with what changed, and are not said to be met', () => {
    const section = sectionOf([
      { claimId: first, about: 'db.keep', kind: 'value', setting: 'keep', from: '35', to: '14' },
      { claimId: first, about: 'db.port', kind: 'value', setting: 'port', to: '1' },
      { claimId: first, about: 'db.pass', kind: 'value', setting: 'pass', withheld: true },
      { claimId: second, about: 'adr-0002', kind: 'replaced', to: 'adr-0003' },
      { claimId: second, about: 'runbook.md', kind: 'lines', at: 'runbook.md' },
      { claimId: second, about: 'cache', kind: 'gone' },
    ]);
    if (section === undefined) throw new Error('no section');
    const text = textOf(section);
    for (const said of [
      '決定を見直す条件に触れたかもしれないもの（6 件）',
      '条件を満たしたかどうかは判定していません',
      'keep 35 → 14',
      'port が新しく 1 に設定されました',
      '値は表示しません',
      'adr-0003 に置き換えられました',
      'この名前のものがインデックスになくなりました',
    ]) {
      expect(text).toContain(said);
    }
    const rows = elementsOf(section).filter((one) => 'data-revisit-record' in one.attrs);
    expect(rows.map((one) => one.attrs['data-revisit-record'])).toEqual([first, second]);
  });

  it('are no section when nothing changed', () => {
    expect(sectionOf([])).toBeUndefined();
  });
});
