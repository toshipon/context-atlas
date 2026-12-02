import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  hrefOf,
  pageView,
  parseRoute,
  textOf,
  type ExplorerData,
  type Lookup,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { loadInstances, loadMultiCloud } from './golden.ts';
import { LATIN_NAMES } from './names.ts';

/**
 * The components, the explanations and the reasons (ADR 0027), on the multi-cloud fixture: what
 * a reader opens first must be what the records hold, and every generated sentence must say
 * that it is generated and where it comes from.
 */
let data: ExplorerData;
let lookup: Lookup;
beforeAll(async () => {
  data = await loadMultiCloud();
  lookup = createLookup(data);
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};
const sectionNames = (tree: VNode): string[] =>
  withAttr(tree, 'data-section').map((element) => String(element.attrs['data-section']));

describe('the Overview of a project with components', () => {
  it('opens with what the system is, then its components, what each does, and why', () => {
    const names = sectionNames(pageView(lookup, { page: 'overview' }));
    const order = [
      'generated-summary',
      'architecture',
      'component-explanations',
      'why',
      'environments',
      'decisions',
      'gaps',
    ];
    const positions = order.map((name) => names.indexOf(name));
    expect(positions.every((position) => position >= 0)).toBe(true);
    expect([...positions].sort((a, b) => a - b)).toEqual(positions);
  });

  it('draws the largest environment with at most 30 boxes, each a link to its component', () => {
    const drawing = section(pageView(lookup, { page: 'overview' }), 'architecture');
    const boxes = withAttr(drawing, 'data-box');
    expect(boxes.length).toBe(8);
    expect(boxes.length).toBeLessThanOrEqual(data.architecture?.maxBoxes ?? 0);
    for (const box of boxes) {
      const route = parseRoute(String(box.attrs['href']));
      expect(route.page).toBe('component');
      // A box of a module call says whose name it is.
      const ref = box.attrs['data-ref'];
      if (typeof ref === 'string') {
        expect(box.attrs['data-status']).toBe(lookup.entity(ref)?.status);
      }
    }
    // Every line is a flow of the document, and leads to the component it leaves.
    const lines = withAttr(drawing, 'data-flow').filter((element) => element.tag === 'a');
    expect(lines.length).toBe(16);
    expect(textOf(drawing)).toContain('revision');
  });

  it('lists why: the decisions, the comments, and what differs with no reason recorded', () => {
    const why = section(pageView(lookup, { page: 'overview' }), 'why');
    expect(withAttr(why, 'data-why-decision').length).toBe(2);
    expect(withAttr(why, 'data-why-comment').length).toBeGreaterThan(0);
    const unexplained = withAttr(why, 'data-why-unexplained');
    expect(unexplained.length).toBeGreaterThan(0);
    for (const item of unexplained) {
      expect(withAttr(item, 'data-badge').map((badge) => badge.attrs['data-badge'])).toContain(
        'unknown',
      );
    }
  });
});

describe('a component', () => {
  it('lists the resources it was made of, each a statement with its evidence', () => {
    const environment = data.architecture?.environments.find(
      (candidate) => candidate.path === 'infra/azure/env/prod',
    );
    const component = environment?.components.find((candidate) => candidate.key === 'app');
    if (!component) throw new Error('no app in prod');
    const tree = pageView(lookup, { page: 'component', id: component.id });
    const resources = section(tree, 'resources');
    const listed = withAttr(resources, 'data-record').map(
      (element) => element.attrs['data-record'],
    );
    expect(listed).toEqual(expect.arrayContaining([...component.resources]));
    expect(withAttr(resources, 'data-locator').length).toBeGreaterThanOrEqual(
      component.resources.length,
    );
    // What it uses, with the relationships each flow stands for.
    const uses = section(tree, 'uses');
    expect(withAttr(uses, 'data-flow').length).toBe(
      environment?.flows.filter((flow) => flow.from === component.id).length,
    );
    expect(withAttr(uses, 'data-record').length).toBeGreaterThan(0);
    // Its explanation, generated.
    expect(
      withAttr(tree, 'data-explanation').map((element) => element.attrs['data-explanation']),
    ).toEqual(['component:app']);
    expect(hrefOf({ page: 'component', id: component.id })).toBe(
      `#/component/${encodeURIComponent(component.id)}`,
    );
  });

  it('says so when it is not there', () => {
    expect(textOf(pageView(lookup, { page: 'component', id: 'nothing' }))).toContain(
      'no such component',
    );
  });
});

describe('generated text', () => {
  it('marks every sentence as an inference and cites the lines it rests on', () => {
    const pages = [
      pageView(lookup, { page: 'overview' }),
      ...(data.architecture?.environments ?? []).flatMap((environment) =>
        environment.components.map((component) =>
          pageView(lookup, { page: 'component', id: component.id }),
        ),
      ),
    ];
    let sentences = 0;
    for (const tree of pages) {
      for (const sentence of withAttr(tree, 'data-sentence')) {
        sentences += 1;
        expect(sentence.attrs['data-status']).toBe('inference');
        expect(withAttr(sentence, 'data-badge').map((badge) => badge.attrs['data-badge'])).toEqual([
          'inference',
        ]);
        const citations = withAttr(sentence, 'data-citation');
        expect(citations.length).toBeGreaterThan(0);
        for (const citation of citations) {
          expect(lookup.evidence(String(citation.attrs['data-citation']))).toBeDefined();
        }
        // What the check dropped is never shown.
        expect(textOf(sentence)).not.toContain('made-up-term');
      }
      for (const explanation of withAttr(tree, 'data-explanation')) {
        expect(textOf(explanation)).toContain('Generated summary');
        expect(textOf(explanation)).toContain(
          lookup.data.explanations?.items[0]?.generatedBy.id ?? '?',
        );
      }
    }
    expect(sentences).toBeGreaterThan(20);
  });

  it('is shown in the language of the page', () => {
    const ja = createLookup(data, 'ja');
    const summary = section(pageView(ja, { page: 'overview' }), 'generated-summary');
    const explanation = withAttr(summary, 'data-explanation')[0];
    expect(explanation?.attrs['lang']).toBe('ja');
    expect(textOf(summary)).toContain('生成された要約');
    expect(textOf(summary)).toContain('についてここに記述がある');
  });

  it('says when an explanation no longer stands for the index', () => {
    const items = (data.explanations?.items ?? []).map((item) =>
      item.kind === 'project' ? { ...item, stale: 'changed' as const } : item,
    );
    const stale = createLookup({
      ...data,
      explanations: { notice: data.explanations?.notice ?? '', items },
    });
    const summary = section(pageView(stale, { page: 'overview' }), 'generated-summary');
    expect(withAttr(summary, 'data-explanation-stale').length).toBe(1);
  });

  it('says how to have one written when there is none', () => {
    const plain = createLookup(
      Object.fromEntries(
        Object.entries(data).filter(([key]) => key !== 'explanations'),
      ) as unknown as ExplorerData,
    );
    const summary = section(pageView(plain, { page: 'overview' }), 'generated-summary');
    expect(withAttr(summary, 'data-no-summary').length).toBe(1);
    expect(withAttr(summary, 'data-sentence').length).toBe(0);
  });
});

describe('the pages of components in Japanese', () => {
  it('say nothing in English but what the document holds', () => {
    const ja = createLookup(data, 'ja');
    const known = [...new Set(JSON.stringify(data).match(/[A-Za-z]+/g))];
    const routes = [
      { page: 'overview' as const },
      ...(data.architecture?.environments ?? []).flatMap((environment) => [
        { page: 'architecture' as const, environment: environment.id },
        ...environment.components.map((component) => ({
          page: 'component' as const,
          id: component.id,
        })),
      ]),
    ];
    const english = new Set<string>();
    for (const route of routes) {
      const walk = (node: VNode): void => {
        if (typeof node === 'string') {
          for (const word of node.match(/[A-Za-z]{2,}/g) ?? []) {
            if (!known.some((value) => value.startsWith(word)) && !LATIN_NAMES.has(word))
              english.add(word);
          }
          return;
        }
        node.children.forEach(walk);
      };
      walk(pageView(ja, route));
    }
    expect([...english]).toEqual([]);
  });
});

/**
 * Components made of several module calls (ADR 0028), on the module-instances fixture: the
 * calls of one module and the calls whose names say they are one thing are one box, and the
 * page of the box lists every call it was made of.
 */
describe('a component made of several module calls', () => {
  let instances: Lookup;
  beforeAll(async () => {
    instances = createLookup(await loadInstances());
  });

  it('draws every environment with at most 30 boxes, a box per component', () => {
    for (const environment of instances.data.architecture?.environments ?? []) {
      expect(environment.byFamily).toBe(false);
      expect(environment.components.length).toBeLessThanOrEqual(30);
    }
  });

  it('lists the calls a component was made of, each a link to the lines of its call', () => {
    const prod = (instances.data.architecture?.environments ?? []).find(
      (environment) => environment.name === 'prod',
    );
    const storage = prod?.components.find((component) => component.key === 'storage_account');
    expect(storage?.instances.map((instance) => instance.name)).toEqual([
      'storage_account',
      'storage_account_admin_spa',
      'storage_account_flowlogs',
    ]);
    const view = pageView(instances, { page: 'component', id: storage?.id ?? '' });
    const declared = section(view, 'declared');
    expect(textOf(declared)).toContain(instances.words.architecture.instances(3));
    for (const instance of storage?.instances ?? []) {
      expect(withAttr(declared, 'href').map((link) => String(link.attrs.href))).toContain(
        hrefOf({ page: 'entity', id: instance.id }),
      );
    }
  });
});
