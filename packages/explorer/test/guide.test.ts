import { readFile } from 'node:fs/promises';
import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  textOf,
  type Lookup,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { loadBigPicture } from './golden.ts';

/**
 * What a newcomer still lacked on the Overview (ADR 0037): how a request or money moves, the
 * decisions about the service before the rules of how its documents are written, the words of
 * the service, and less of the records themselves. The truth is
 * examples/synthetic-big-picture-project/ground-truth/guide.json, written by hand.
 */
interface GuideTruth {
  readonly flows: readonly {
    document: string;
    name: string;
    kind: string;
    feature?: string;
    steps: readonly string[];
  }[];
  readonly terms: readonly { term: string; definition: string }[];
  readonly decisions: readonly { name?: string; heading?: string; about: string }[];
}

let lookup: Lookup;
let truth: GuideTruth;
/** The features a user reaches, by the truth of the features (ground-truth/features.json). */
let userFeatures: string[];
beforeAll(async () => {
  const features = JSON.parse(
    await readFile(
      new URL(
        '../../../examples/synthetic-big-picture-project/ground-truth/features.json',
        import.meta.url,
      ),
      'utf8',
    ),
  ) as { features: { name: string; kind: string }[] };
  userFeatures = features.features.filter((f) => f.kind === 'feature').map((f) => f.name);
  lookup = inLanguage(createLookup(await loadBigPicture()), 'ja');
  truth = JSON.parse(
    await readFile(
      new URL(
        '../../../examples/synthetic-big-picture-project/ground-truth/guide.json',
        import.meta.url,
      ),
      'utf8',
    ),
  ) as GuideTruth;
});

const overview = (): VNode => pageView(lookup, { page: 'overview' });
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};
const sections = (tree: VNode): string[] =>
  elementsOf(tree).flatMap((element) =>
    typeof element.attrs['data-section'] === 'string' ? [element.attrs['data-section']] : [],
  );

const visibleElements = (node: VNode): VElement[] => {
  if (typeof node === 'string') return [];
  if (node.tag === 'details' && node.attrs.open === undefined) {
    return node.children.flatMap((child) =>
      typeof child !== 'string' && child.tag === 'summary' ? visibleElements(child) : [],
    );
  }
  return [node, ...node.children.flatMap(visibleElements)];
};
const visibleText = (node: VNode): string => {
  if (typeof node === 'string') return node;
  // Code, and a drawing, whose labels are the names the documents give their parts (ADR 0042).
  if (node.tag === 'code' || node.tag === 'svg') return '';
  if (node.tag === 'details' && node.attrs.open === undefined) {
    return node.children
      .filter((child) => typeof child !== 'string' && child.tag === 'summary')
      .map(visibleText)
      .join('');
  }
  return node.children.map(visibleText).join(node.tag === 'li' || node.tag === 'p' ? '\n' : '');
};

describe('the main flows on the Overview', () => {
  const flowsOf = (tree: VNode, list: string): VElement[] => {
    const container = elementsOf(tree).find((element) => element.attrs['data-flow-list'] === list);
    return container === undefined
      ? []
      : elementsOf(container).filter((element) => 'data-flow' in element.attrs);
  };
  const truthOf = (flow: VElement): GuideTruth['flows'][number] | undefined =>
    truth.flows.find(
      (candidate) =>
        String(flow.attrs['data-flow-document']).endsWith(candidate.document) &&
        flow.attrs['data-flow-name'] === candidate.name,
    );
  const stepNames = (flow: VElement): string[] =>
    elementsOf(flow)
      .filter((element) => 'data-step' in element.attrs && !('data-step-hidden' in element.attrs))
      .map((step) =>
        textOf(elementsOf(step).find((e) => e.attrs.class === 'flow-step__name') ?? step),
      );

  it('come right after roughly how it is built, before the map of features', () => {
    const order = sections(overview());
    expect(order.indexOf('flows')).toBeGreaterThan(order.indexOf('architecture-brief'));
    expect(order.indexOf('flows')).toBeLessThan(order.indexOf('feature-map'));
  });

  it('are flows of the service, those of the features a user reaches first, each step cited', () => {
    const shown = flowsOf(section(overview(), 'flows'), 'service');
    expect(shown.length).toBeGreaterThanOrEqual(3);
    expect(shown.length).toBeLessThanOrEqual(6);
    const known = shown.map(truthOf);
    // Every flow shown is how the service works, and the first three are of features a user
    // reaches (the features of ground-truth/features.json whose kind is a feature).
    expect(known.map((flow) => flow?.kind)).toEqual(shown.map(() => 'service'));
    for (const flow of known.slice(0, 3)) expect(userFeatures).toContain(flow?.feature);
    const ranks = known.map((flow) => (userFeatures.includes(flow?.feature ?? '') ? 0 : 1));
    expect(ranks).toEqual([...ranks].sort());
    for (const flow of shown) {
      for (const step of elementsOf(flow).filter((element) => 'data-step' in element.attrs)) {
        expect(elementsOf(step).some((element) => 'data-citation' in element.attrs)).toBe(true);
      }
    }
    // The steps in the order the document lists them.
    const charge = shown.find(
      (flow) =>
        flow.attrs['data-flow-name'] === '決済設計_プレミアムプラン課金_申込フロー_シーケンス図',
    );
    if (!charge) throw new Error('no flow of the charge');
    expect(stepNames(charge)).toEqual(
      truth.flows.find(
        (flow) => flow.name === '決済設計_プレミアムプラン課金_申込フロー_シーケンス図',
      )?.steps,
    );
  });

  it('fold the procedures of operations under a heading of their own', () => {
    const tree = section(overview(), 'flows');
    const operations = elementsOf(tree).find(
      (element) => element.attrs['data-flow-list'] === 'operations',
    );
    expect(operations?.tag).toBe('details');
    expect(operations?.attrs.open).toBeUndefined();
    const listed = flowsOf(tree, 'operations').map(truthOf);
    expect(listed.map((flow) => flow?.kind)).toEqual(listed.map(() => 'operations'));
    expect(listed.length).toBe(truth.flows.filter((flow) => flow.kind === 'operations').length);
  });

  it('show each step without marks, its first clause when it is long, and the rest when opened', () => {
    const shown = flowsOf(section(overview(), 'flows'), 'service');
    const text = shown.map(textOf).join('\n');
    expect(text).not.toContain('**');
    expect(text).not.toContain('<br');
    const portfolio = shown.find((flow) => flow.attrs['data-flow-name'] === '登録の流れ');
    if (!portfolio) throw new Error('no flow of the portfolio');
    const first = elementsOf(portfolio).find((element) => element.attrs['data-step'] === '1');
    const name = elementsOf(first ?? portfolio).find((e) => e.attrs.class === 'flow-step__name');
    expect(textOf(name ?? portfolio)).toBe('個人投資家が、アプリの 銘柄登録画面 で銘柄を検索し…');
    const more = elementsOf(first ?? portfolio).find(
      (element) => 'data-step-more' in element.attrs,
    );
    expect(more?.tag).toBe('details');
    expect(textOf(more ?? portfolio)).toContain('入力は端末で検証する。');
  });

  it('show eight steps of a flow at most, the rest folded', async () => {
    const loaded = await loadBigPicture();
    const flow = loaded.index.entities.find(
      (entity) => entity.name === '決済設計_プレミアムプラン課金_申込フロー_シーケンス図',
    );
    const last = loaded.index.relationships.find(
      (edge) => edge.type === 'part_of' && edge.to === flow?.id,
    );
    const step = loaded.index.entities.find((entity) => entity.id === last?.from);
    if (!flow || !last || !step) throw new Error('no flow of the charge');
    const more = [1, 2, 3].map((n) => `${step.id}-more-${String(n)}`);
    const data = {
      ...loaded,
      index: {
        ...loaded.index,
        entities: [
          ...loaded.index.entities,
          ...more.map((id, n) => ({ ...step, id, name: `追加の手順 ${String(n + 1)}` })),
        ],
        relationships: [
          ...loaded.index.relationships,
          ...more.map((id) => ({ ...last, id: `rel:${id}`, from: id })),
        ],
      },
    };
    const tree = pageView(inLanguage(createLookup(data), 'ja'), { page: 'overview' });
    const charge = flowsOf(section(tree, 'flows'), 'service').find(
      (element) =>
        element.attrs['data-flow-name'] === '決済設計_プレミアムプラン課金_申込フロー_シーケンス図',
    );
    if (!charge) throw new Error('no flow of the charge');
    expect(stepNames(charge)).toHaveLength(8);
    const rest = elementsOf(charge).find((element) => 'data-steps-more' in element.attrs);
    expect(rest?.tag).toBe('details');
    expect(rest?.attrs['data-steps-more']).toBe('3');
  });

  it('are worked out from the components a feature names, as an inference, when the documents list too few', async () => {
    const loaded = await loadBigPicture();
    const guide = new Set(
      loaded.index.entities
        .filter((entity) => entity.type === 'guide:flow' || entity.type === 'guide:step')
        .map((entity) => entity.id),
    );
    const data = {
      ...loaded,
      index: {
        ...loaded.index,
        entities: loaded.index.entities.filter((entity) => !guide.has(entity.id)),
        relationships: loaded.index.relationships.filter(
          (edge) => !guide.has(edge.from) && !guide.has(edge.to),
        ),
      },
    };
    const tree = pageView(inLanguage(createLookup(data), 'ja'), { page: 'overview' });
    const shown = flowsOf(section(tree, 'flows'), 'service');
    expect(shown.length).toBeGreaterThanOrEqual(3);
    for (const flow of shown) {
      expect(flow.attrs['data-status']).toBe('inference');
      expect(userFeatures).toContain(flow.attrs['data-flow-feature']);
      expect(elementsOf(flow).some((element) => element.attrs['data-badge'] === 'inference')).toBe(
        true,
      );
      for (const step of elementsOf(flow).filter((element) => 'data-step' in element.attrs)) {
        expect(elementsOf(step).some((element) => 'data-citation' in element.attrs)).toBe(true);
      }
    }
  });

  it('say which components a flow passes, as an inference from the names its steps use', () => {
    const shown = flowsOf(section(overview(), 'flows'), 'service');
    const batch = shown.find((flow) => flow.attrs['data-flow-name'] === '処理フロー');
    if (!batch) throw new Error('no flow of the batch');
    const passes = elementsOf(batch).find((element) => 'data-flow-components' in element.attrs);
    expect(passes?.attrs['data-flow-components']).toBe('spot_fx_feed postgresql service_bus');
    expect(
      elementsOf(passes ?? batch).some((element) => element.attrs['data-badge'] === 'inference'),
    ).toBe(true);
  });
});

describe('why, on the Overview', () => {
  it('shows the decisions about the service, each with its reason, and none about how the documents are written', () => {
    const why = section(overview(), 'why');
    const shown = elementsOf(why)
      .filter((element) => 'data-why-decision' in element.attrs)
      .map((element) => textOf(element));
    const service = truth.decisions.filter((decision) => decision.about === 'service');
    const upkeep = truth.decisions.filter((decision) => decision.about === 'upkeep');
    expect(shown.length).toBe(service.length);
    for (const decision of service) {
      expect(
        shown.some((text) => text.includes(decision.name ?? decision.heading ?? '')),
        decision.name ?? decision.heading,
      ).toBe(true);
    }
    for (const decision of upkeep) {
      expect(
        shown.some((text) => text.includes(decision.name ?? '')),
        decision.name,
      ).toBe(false);
    }
    // The confirmed decisions first, then what a section says.
    expect(shown[0]).toContain('ADR 0001');
    expect(shown.at(-1)).toMatch(/方針|選定理由/);
    const reasons = elementsOf(why).filter((element) => 'data-why-reason' in element.attrs);
    expect(reasons.map(textOf)).toContain(
      '理由：ミライ資産ノートは証券会社ではなく、注文を取り次ぐことができない。',
    );
  });

  it('puts how the documents are written among what the repositories hold', () => {
    const project = section(overview(), 'project');
    const text = textOf(project);
    for (const decision of truth.decisions.filter((decision) => decision.about === 'upkeep')) {
      expect(text).toContain(decision.name);
    }
    expect(text).not.toContain('ADR 0005');
  });
});

describe('the terms on the Overview', () => {
  it('are those the summary and the features use, with the definition of the list of terms, cited', () => {
    const glossary = section(overview(), 'glossary');
    const terms = elementsOf(glossary).filter((element) => 'data-term' in element.attrs);
    expect(terms.length).toBeGreaterThanOrEqual(5);
    expect(terms.length).toBeLessThanOrEqual(8);
    const defined = new Map(truth.terms.map((term) => [term.term, term.definition]));
    for (const term of terms) {
      const name = String(term.attrs['data-term']);
      expect(textOf(term)).toContain(defined.get(name));
      expect(elementsOf(term).some((element) => 'data-citation' in element.attrs)).toBe(true);
    }
    const names = terms.map((term) => term.attrs['data-term']);
    for (const name of ['個人投資家', 'ポートフォリオ', '評価額', '模擬売買', '価格アラート']) {
      expect(names).toContain(name);
    }
  });

  it('are linked where a step of a flow uses one', () => {
    const flows = section(overview(), 'flows');
    const linked = elementsOf(flows).filter((element) => element.attrs.class === 'term-link');
    expect(linked.map((element) => textOf(element))).toContain('プレミアムプラン');
  });
});

describe('the Overview keeps to what a newcomer reads', () => {
  it('in the order a newcomer asks, the records themselves folded at the end', () => {
    const order = sections(overview()).filter((name) =>
      [
        'generated-summary',
        'architecture-brief',
        'flows',
        'feature-map',
        'why',
        'environments',
        'glossary',
        'pointers',
        'about-index',
        'records',
      ].includes(name),
    );
    expect(order).toEqual([
      'generated-summary',
      'architecture-brief',
      'flows',
      'feature-map',
      'why',
      'environments',
      'glossary',
      'pointers',
      'about-index',
      'records',
    ]);
    const records = section(overview(), 'records');
    expect(records.tag).toBe('details');
    expect(records.attrs.open).toBeUndefined();
    for (const name of ['project', 'kinds', 'structure', 'gaps', 'architecture']) {
      expect(sections(records)).toContain(name);
    }
  });

  it('shows no line of configuration and no call of a module unfolded', () => {
    const shown = visibleElements(overview()).filter((element) => {
      const type = lookup.entity(element.attrs['data-record'] ?? '')?.type;
      return type === 'configuration' || type === 'component';
    });
    expect(shown).toEqual([]);
  });

  it('says every sentence of its own and of the command line in Japanese', () => {
    const text = visibleText(overview());
    const english = text.split('\n').filter((line) => /[A-Za-z]+(?:[ ,]+[A-Za-z]+){3,}/.test(line));
    expect(english).toEqual([]);
  });
});
