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
import { loadWorkspace, loadWorkspaceTruth, type WorkspaceTruth } from './golden.ts';

/**
 * The Overview of a workspace (ADR 0026): two repositories side by side, an infrastructure
 * repository whose Japanese README says what it is for in 概要 and lists design principles,
 * and a documentation repository whose README says nothing about what it is for. What the
 * Overview shows is measured against the tables of the fixture, written by hand.
 */
let lookup: Lookup;
let truth: WorkspaceTruth;
beforeAll(async () => {
  lookup = createLookup(await loadWorkspace());
  truth = await loadWorkspaceTruth();
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const part = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-part'] === name);
  if (!found) throw new Error(`no part ${name}`);
  return found;
};
const scope = (tree: VNode, id: string): VElement => {
  const found = withAttr(part(tree, 'capabilities'), 'data-scope').find(
    (element) => element.attrs['data-scope'] === id,
  );
  if (!found) throw new Error(`no scope ${id}`);
  return found;
};
const INFRA = 'project:nagare-infrastructure';
const DOCS = 'project:nagare-docs';

describe('the Overview of a workspace (ADR 0026)', () => {
  it('says what each repository is for, and that one does not say it', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const purpose = part(tree, 'purpose');
    expect(withAttr(purpose, 'data-workspace').map((e) => e.attrs['data-workspace'])).toEqual([
      '2',
    ]);
    const projects = withAttr(purpose, 'data-project');
    expect(projects.map((e) => e.attrs['data-project'])).toEqual([DOCS, INFRA]);
    const infra = truth.projects.find((project) => project.purpose !== null);
    expect(textOf(projects[1] ?? purpose)).toContain(infra?.purpose ?? 'no purpose');
    // Only the repository whose README does not say what it is for says that it is not recorded.
    expect(projects.map((project) => withAttr(project, 'data-not-recorded').length)).toEqual([
      1, 0,
    ]);
  });

  it('says in the language of the page that a README has no paragraph, not in English', () => {
    const tree = pageView(inLanguage(lookup, 'ja'), { page: 'overview' });
    const docs = withAttr(part(tree, 'purpose'), 'data-project').find(
      (element) => element.attrs['data-project'] === DOCS,
    );
    if (!docs) throw new Error('no docs');
    expect(textOf(docs)).not.toContain('Project described by');
    expect(textOf(docs)).toContain('記録なし');
  });

  it('lists what each module of the infrastructure declares, by the group of its type', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const provided = withAttr(scope(tree, INFRA), 'data-provided');
    expect(provided.map((e) => e.attrs['data-provided']).sort()).toEqual(
      truth.modules.map((module) => module.path).sort(),
    );
    for (const module of truth.modules) {
      const expected = new Map<string, number>();
      for (const group of Object.values(module.resources)) {
        expected.set(group ?? '', (expected.get(group ?? '') ?? 0) + 1);
      }
      const line = provided.find((e) => e.attrs['data-provided'] === module.path);
      if (!line) throw new Error(module.path);
      const shown = new Map(
        withAttr(line, 'data-group').map((e) => [
          String(e.attrs['data-group']),
          Number(e.attrs['data-count']),
        ]),
      );
      expect(shown, module.path).toEqual(expected);
      // The directory leads to its records, which carry the evidence.
      const ref = withAttr(line, 'data-ref')[0]?.attrs['data-ref'];
      const entity = lookup.entity(String(ref));
      expect(entity?.name, module.path).toBe(module.path);
      expect(entity?.evidenceIds.length ?? 0).toBeGreaterThan(0);
      expect(textOf(line)).toContain('dev, prod');
    }
    // The environments, with the way to compare them.
    const environments = withAttr(scope(tree, INFRA), 'data-environments');
    expect(environments.map((e) => e.attrs['data-environments'])).toEqual(['nagare-infra/env']);
    expect(textOf(environments[0] ?? tree)).toContain('dev, prod');
    // Nothing of the infrastructure is said of the documentation repository.
    expect(withAttr(scope(tree, DOCS), 'data-provided')).toHaveLength(0);
  });

  it('lists the principles and the decision records of each repository under it', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const decided = (id: string): string[] =>
      withAttr(scope(tree, id), 'data-decision').map((e) => String(e.attrs['data-decision']));
    const principles = (readme: string) =>
      truth.principles.filter((principle) => principle.readme === readme).length;
    expect(decided(INFRA)).toHaveLength(principles('nagare-infra/README.md'));
    expect(decided(DOCS)).toHaveLength(
      principles('nagare-docs/README.md') + truth.decisionRecords.length,
    );
    for (const id of [...decided(INFRA), ...decided(DOCS)]) {
      const decision = lookup.entity(id);
      expect(decision?.status === 'inference' || decision?.status === 'confirmed_decision').toBe(
        true,
      );
    }
    // A principle read from a README is an inference, never confirmed.
    expect(decided(INFRA).map((id) => lookup.entity(id)?.status)).toEqual([
      'inference',
      'inference',
      'inference',
    ]);
  });

  it('says in Japanese what is not recorded, with what to add', () => {
    const tree = pageView(inLanguage(lookup, 'ja'), { page: 'overview' });
    const purpose = part(tree, 'purpose');
    expect(textOf(purpose)).toContain('記録なし');
    expect(textOf(purpose)).toContain('## 概要');
    const capabilities = part(tree, 'capabilities');
    expect(textOf(capabilities)).toContain('インフラが提供するもの');
    expect(textOf(scope(tree, DOCS))).toContain('記録なし');
    expect(textOf(scope(tree, INFRA))).toContain('使う環境: dev、prod');
  });
});
