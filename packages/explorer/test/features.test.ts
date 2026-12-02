import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  textOf,
  type ExplorerData,
  type Lookup,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { loadBigPicture } from './golden.ts';

/**
 * The Overview of a project whose documents are named for its features (ADR 0029): what the
 * system is, then the map of what it does, then how it is built, and only then the
 * repositories and what their READMEs list. The fixture's features are in
 * examples/synthetic-big-picture-project/ground-truth/features.json, written by hand.
 */
let lookup: Lookup;
beforeAll(async () => {
  lookup = inLanguage(createLookup(await loadBigPicture()), 'ja');
});

const sections = (tree: VNode): string[] =>
  elementsOf(tree).flatMap((element) =>
    typeof element.attrs['data-section'] === 'string' ? [element.attrs['data-section']] : [],
  );
const card = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find(
    (element) =>
      element.attrs.class === 'feature-card' &&
      textOf(elementsOf(element).find((inner) => inner.tag === 'h4') ?? element).startsWith(name),
  );
  if (!found) throw new Error(`no card ${name}`);
  return found;
};
const h4 = (element: VElement): VElement =>
  elementsOf(element).find((inner) => inner.tag === 'h4') ?? element;
const row = (element: VElement, name: string): VElement => {
  const found = elementsOf(element).find((inner) => inner.attrs['data-row'] === name);
  if (!found) throw new Error(`no row ${name}`);
  return found;
};

describe('the Overview of a project with a map of features', () => {
  it('says what the system is, roughly how it is built and what it does, before the repositories', () => {
    const order = sections(pageView(lookup, { page: 'overview' }));
    const at = (name: string): number => order.indexOf(name);
    expect(at('generated-summary')).toBeGreaterThanOrEqual(0);
    expect(at('generated-summary')).toBeLessThan(at('purpose'));
    expect(at('purpose')).toBeLessThan(at('architecture-brief'));
    expect(at('architecture-brief')).toBeLessThan(at('feature-map'));
    // The components in full and the repositories are among the records, folded at the end
    // (ADR 0037), after how the records of the index stand.
    expect(at('about-index')).toBeGreaterThan(at('feature-map'));
    expect(at('records')).toBeGreaterThan(at('about-index'));
    expect(at('architecture')).toBeGreaterThan(at('records'));
    expect(at('architecture')).toBeLessThan(at('project'));
  });

  it('opens with nothing but its title before the summary', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const head = elementsOf(tree).find((element) => element.attrs['data-section'] === 'summary');
    if (!head) throw new Error('no head');
    expect(elementsOf(head).filter((element) => 'data-count-status' in element.attrs)).toEqual([]);
    expect(elementsOf(head).filter((element) => 'data-stat' in element.attrs)).toEqual([]);
  });

  it('says roughly how it is built with a small drawing of its parts', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const brief = elementsOf(tree).find(
      (element) => element.attrs['data-section'] === 'architecture-brief',
    );
    if (!brief) throw new Error('no brief');
    // The system by its parts (ADR 0039, 0040): no line of the families of resources beside it.
    expect(elementsOf(brief).filter((element) => 'data-brief-line' in element.attrs)).toEqual([]);
    const text = textOf(brief);
    for (const part of ['Front Door', 'API Management', 'Service Bus', 'PostgreSQL']) {
      expect(text).toContain(part);
    }
    expect(text).toContain('入口');
    expect(elementsOf(brief).filter((element) => element.tag === 'svg')).toHaveLength(1);
    expect(
      elementsOf(brief).filter((element) => element.attrs['data-diagram'] === 'architecture'),
    ).toHaveLength(1);
    expect(
      elementsOf(brief).some((element) => String(element.attrs.href).startsWith('#/architecture')),
    ).toBe(true);
    // The drawing's marker is its own: two drawings on one page share no ID.
    const ids = elementsOf(tree).flatMap((element) =>
      typeof element.attrs.id === 'string' ? [element.attrs.id] : [],
    );
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('shows only the features a user reaches, and folds what is not one by its kind', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const map = elementsOf(tree).find((element) => element.attrs['data-section'] === 'feature-map');
    if (!map) throw new Error('no map');
    const folded = elementsOf(map).find((element) => 'data-not-user-facing' in element.attrs);
    if (!folded) throw new Error('no folded part');
    expect(folded.tag).toBe('details');
    expect(folded.attrs.open).toBeUndefined();
    const inFolded = new Set(elementsOf(folded));
    const operatorPart = elementsOf(map).find((element) => 'data-operators' in element.attrs);
    if (!operatorPart) throw new Error('no features of operators');
    const ofOperators = new Set(elementsOf(operatorPart));
    const names = (keep: (element: VElement) => boolean): string[] =>
      elementsOf(map)
        .filter((element) => element.attrs.class === 'feature-card' && keep(element))
        .map((element) => textOf(h4(element)))
        .sort();
    // The features a user reaches and those of operators, by ground-truth/features.json; every
    // card was confirmed by the fake's verdict, and 損益計算, which the rules could not decide,
    // is among the mechanisms.
    expect(names((element) => !inFolded.has(element) && !ofOperators.has(element))).toEqual(
      [
        'アカウント削除',
        'ギフト券発行フロー',
        'ホーム画面',
        'プレミアムプラン課金',
        'ポートフォリオ登録',
        'ログイン',
        '価格アラート',
        '口座開設フロー',
        '取引銘柄の制限設定',
        '模擬売買',
        '評価額表示',
        '配当カレンダー',
      ].sort(),
    );
    expect(names((element) => ofOperators.has(element))).toEqual(
      ['問い合わせ対応', '運営画面', '運営画面_お知らせ一斉送信', '重複口座検知'].sort(),
    );
    const marks = elementsOf(map)
      .filter((element) => element.attrs.class === 'feature-card')
      .map(
        (element) =>
          elementsOf(element).find((inner) => 'data-confirmation' in inner.attrs)?.attrs[
            'data-confirmation'
          ],
      );
    expect(new Set(marks)).toEqual(new Set(['confirmed']));
    const kinds = Object.fromEntries(
      elementsOf(folded)
        .filter((element) => 'data-kind' in element.attrs)
        .map((group) => [
          String(group.attrs['data-kind']),
          elementsOf(group)
            .filter((element) => element.tag === 'li' && 'data-feature' in element.attrs)
            .map((item) => textOf(elementsOf(item).find((inner) => inner.tag === 'a') ?? item)),
        ]),
    );
    // 損益計算 is a mechanism by the fake's verdict, under 評価額表示 (by the model's cited word).
    expect([...(kinds['mechanism'] ?? [])].sort()).toEqual(['Zカード連携', '取引突合'].sort());
    expect([...(kinds['rule'] ?? [])].sort()).toEqual(
      [
        '会員情報の保管期間',
        '延滞解約者の再加入防止',
        '役割ごとの操作権限',
        '滞納者の再登録制限',
      ].sort(),
    );
    expect([...(kinds['procedure'] ?? [])].sort()).toEqual(
      ['ストア審査対応', 'コンテナ配備フロー', '監視運用'].sort(),
    );
    expect(kinds['technical']).toHaveLength(13);
    expect(kinds['technical']).toContain('モジュールの命名規約');
    expect(kinds['technical']).toContain('スマホアプリ_技術');
    expect(kinds['technical']).toContain('Yペイ_API_認可フロー');
  });

  it('puts a mechanism under the feature it works for', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const judged = elementsOf(row(card(tree, '評価額表示'), 'parts')).filter(
      (element) => element.attrs['data-part-kind'] === 'mechanism',
    );
    expect(judged.map((part) => textOf(part))).toEqual(['内部の仕組み 損益計算']);
    const parts = elementsOf(row(card(tree, '模擬売買'), 'parts')).filter(
      (element) => element.attrs['data-part-kind'] === 'mechanism',
    );
    expect(parts.map((part) => textOf(part))).toEqual(['内部の仕組み 為替取込']);
  });

  it('says on one line what a card has, and leaves out what it has none of', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const line = (name: string): string =>
      textOf(
        elementsOf(card(tree, name)).find(
          (element) => element.attrs.class === 'feature-card__line',
        ) ?? h4(card(tree, name)),
      );
    expect(line('ポートフォリオ登録')).toContain('画面 2 件');
    expect(line('ポートフォリオ登録')).toContain('API 4 件');
    expect(line('ポートフォリオ登録')).toContain('部分 3 件');
    expect(line('配当カレンダー')).toContain('画面 1 件');
    for (const name of [
      'ポートフォリオ登録',
      '配当カレンダー',
      'アカウント削除',
      '問い合わせ対応',
    ]) {
      expect(textOf(card(tree, name))).not.toMatch(/ 0 件/);
    }
    // What the card holds beyond its line is folded.
    const details = elementsOf(card(tree, 'ポートフォリオ登録')).find(
      (element) => element.tag === 'details',
    );
    expect(details?.attrs.open).toBeUndefined();
  });

  it('says where a user reaches a feature, its parts, its documents and the components named', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const portfolio = card(tree, 'ポートフォリオ登録');
    const entries = elementsOf(row(portfolio, 'entries')).filter(
      (element) => 'data-entry' in element.attrs,
    );
    expect(entries.map((entry) => entry.attrs['data-entry']).sort()).toEqual([
      'api',
      'api',
      'api',
      'api',
      'screen',
      'screen',
    ]);
    expect(textOf(row(portfolio, 'parts'))).toContain('銘柄の検索');
    expect(textOf(row(portfolio, 'documents'))).toContain('要件');
    expect(textOf(row(portfolio, 'documents'))).toContain('設計');
    const keys = elementsOf(row(portfolio, 'components')).flatMap((element) =>
      typeof element.attrs['data-component-key'] === 'string'
        ? [element.attrs['data-component-key']]
        : [],
    );
    expect(keys).toEqual(['api_management', 'container_apps', 'postgresql', 'redis']);
    expect(textOf(row(portfolio, 'components'))).toContain('推測');
  });

  it('says what is not recorded, and what the documents leave open', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const calendar = card(tree, '配当カレンダー');
    expect(textOf(row(calendar, 'components'))).toContain('記録なし');
    expect(textOf(row(calendar, 'parts'))).toContain('記録なし');
    const caveats = textOf(row(calendar, 'caveats'));
    // What the linker wrote in its own voice, in the language of the page (ADR 0037).
    expect(caveats).toContain('配当カレンダー の設計書は記録されていません');
    expect(caveats).toContain('未決事項');
    expect(textOf(row(card(tree, 'アカウント削除'), 'components'))).toContain('記録なし');
  });

  it('puts what the READMEs list under the repositories, not under what the service does', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const map = elementsOf(tree).find((element) => element.attrs['data-section'] === 'feature-map');
    const project = elementsOf(tree).find((element) => element.attrs['data-section'] === 'project');
    if (!map || !project) throw new Error('no section');
    expect(textOf(map)).not.toContain('make all');
    expect(textOf(project)).toContain('リポジトリの中身と使い方');
  });
});

describe('a candidate no model has confirmed', () => {
  it('stays on the map, marked, until a model judges it', async () => {
    const data = await loadBigPicture();
    const unjudged: ExplorerData = Object.fromEntries(
      Object.entries(data).filter(([key]) => key !== 'explanations'),
    ) as unknown as ExplorerData;
    const tree = pageView(inLanguage(createLookup(unjudged), 'ja'), { page: 'overview' });
    const mark = (name: string): VElement | undefined =>
      elementsOf(card(tree, name)).find((element) => 'data-confirmation' in element.attrs);
    expect(mark('損益計算')?.attrs['data-confirmation']).toBe('undecided');
    expect(textOf(mark('損益計算') ?? card(tree, '損益計算'))).toContain(
      '文書の種類は記録されていません',
    );
    expect(mark('ギフト券発行フロー')?.attrs['data-confirmation']).toBe('undecided');
    expect(mark('アカウント削除')?.attrs['data-confirmation']).toBe('unconfirmed');
    // A few words on the card, and what they mean on hovering (ADR 0037).
    expect(textOf(mark('アカウント削除') ?? card(tree, 'アカウント削除'))).toContain(
      'model の確認待ち',
    );
    expect(mark('アカウント削除')?.attrs.title).toContain('まだ model が確認していません');
  });
});

describe('what the last run could not explain', () => {
  const gapsOf = async (
    gaps: NonNullable<NonNullable<ExplorerData['explanations']>['gaps']>,
  ): Promise<VNode> => {
    const data = await loadBigPicture();
    const explanations = data.explanations;
    if (!explanations) throw new Error('no explanations');
    return pageView(
      inLanguage(createLookup({ ...data, explanations: { ...explanations, gaps } }), 'ja'),
      {
        page: 'overview',
      },
    );
  };
  const section = (tree: VNode, name: string): VElement | undefined =>
    elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  const left = (subject: string) => ({
    kind: 'feature' as const,
    subject,
    language: 'ja' as const,
    reason: 'max_requests' as const,
  });

  it('is one line near the end, the list folded, in the language of the page', async () => {
    const tree = await gapsOf([
      ...['配当カレンダー', '価格アラート', '模擬売買'].map(left),
      {
        kind: 'feature',
        subject: 'ホーム画面',
        language: 'ja',
        reason: 'invalid_response',
        detail: 'not_json',
      },
      { kind: 'component', subject: 'redis', language: 'en', reason: 'max_tokens' },
    ]);
    const summary = section(tree, 'generated-summary');
    expect(
      elementsOf(summary ?? tree).some((element) => 'data-explanation-gaps' in element.attrs),
    ).toBe(false);
    const gaps = section(tree, 'explanation-gaps');
    if (!gaps) throw new Error('no section of what could not be explained');
    const order = elementsOf(tree).flatMap((element) =>
      typeof element.attrs['data-section'] === 'string' ? [element.attrs['data-section']] : [],
    );
    expect(order.indexOf('explanation-gaps')).toBeGreaterThan(order.indexOf('feature-map'));
    expect(Math.abs(order.indexOf('explanation-gaps') - order.indexOf('about-index'))).toBe(1);
    const line = elementsOf(gaps).find((element) => 'data-gaps-summary' in element.attrs);
    expect(textOf(line ?? gaps)).toContain('3 件の説明は上限で見送り');
    expect(textOf(line ?? gaps)).toContain('atlas summarize をもう一度実行すると続きを作ります');
    const folded = elementsOf(gaps).find((element) => element.tag === 'details');
    expect(folded?.attrs.open).toBeUndefined();
    expect(textOf(folded ?? gaps)).toContain('JSON がなかった');
    expect(textOf(gaps)).not.toContain('redis');
  });

  it('is said where the summary is when the summary or the architecture could not be written', async () => {
    const tree = await gapsOf([
      {
        kind: 'project',
        subject: '',
        language: 'ja',
        reason: 'invalid_response',
        detail: 'schema',
      },
      left('配当カレンダー'),
    ]);
    const summary = section(tree, 'generated-summary');
    const head = elementsOf(summary ?? tree).find(
      (element) => 'data-explanation-gaps' in element.attrs,
    );
    expect(head?.attrs['data-explanation-gaps']).toBe('1');
    expect(textOf(head ?? tree)).not.toContain('配当カレンダー');
  });
});
