import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  pageView,
  textOf,
  type Lookup,
  type VElement,
  type VNode,
} from '../src/index.ts';
import {
  loadBuiltAws,
  loadMultiEnvironment,
  loadVariableFiles,
  loadVariableFilesTruth,
  type VariableFilesTruth,
} from './golden.ts';

/**
 * One root applied with a variable file per environment
 * (`examples/synthetic-variable-files-project`, ADR 0060): the family the files make, what sets
 * each variable in each environment, the records that say why a value differs, and what the page
 * says when there is nothing to compare.
 */
let lookup: Lookup;
let truth: VariableFilesTruth;
beforeAll(async () => {
  lookup = createLookup(await loadVariableFiles());
  truth = await loadVariableFilesTruth();
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const rowOf = (tree: VNode, entityId: string): VElement => {
  const found = withAttr(tree, 'data-row-entity').find(
    (row) => row.attrs['data-row-entity'] === entityId,
  );
  if (!found) throw new Error(`no row of ${entityId}`);
  return found;
};
const reasonsOf = (row: VElement): string[] =>
  withAttr(row, 'data-reason')
    .map(
      (reason) => `${String(reason.attrs['data-reason'])} ${String(reason.attrs['data-status'])}`,
    )
    .sort();

describe('a root with a variable file per environment', () => {
  it('is a family of the environments its files name, listed on the Overview', () => {
    const page = pageView(lookup, { page: 'environments', family: truth.family });
    const headers = withAttr(page, 'data-environment').filter((element) => element.tag === 'th');
    const files = Object.values(truth.environments).sort();
    expect([...new Set(headers.map((header) => header.attrs['data-environment']))]).toEqual(files);
    expect(headers.map((header) => textOf(header).split(' ')[0])).toEqual(
      Object.entries(truth.environments)
        .sort((a, b) => (a[1] < b[1] ? -1 : 1))
        .map(([name]) => name),
    );
    const overview = pageView(lookup, { page: 'overview' });
    expect(
      withAttr(overview, 'data-variable-family').map((item) => item.attrs['data-variable-family']),
    ).toEqual([truth.family]);
  });

  it('says what sets each variable in each environment, as the ground truth does', () => {
    const page = pageView(lookup, { page: 'environments', family: truth.family });
    const rows = withAttr(page, 'data-row-entity').map((row) => row.attrs['data-row-entity']);
    expect([...rows].sort()).toEqual(truth.settings.map((setting) => setting.entity).sort());
    for (const setting of truth.settings) {
      const row = rowOf(page, setting.entity);
      expect(row.attrs['data-differs'], setting.entity).toBe(String(setting.differs));
      for (const [name, cell] of Object.entries(setting.cells)) {
        const file = truth.environments[name] ?? '';
        const td = withAttr(row, 'data-state').find(
          (element) => element.attrs['data-environment'] === file,
        );
        expect(td?.attrs['data-state'], `${setting.entity} in ${name}`).toBe(cell.state);
        const shown = withAttr(td ?? '', 'data-ref').map((ref) => ref.attrs['data-ref']);
        if (cell.by)
          // The value, beside the file that sets it (2026-11-30 interview).
          expect(textOf(td ?? ''), `${setting.entity} in ${name}`).toContain(`${file}:`);
        if (cell.declaration)
          expect(shown, `${setting.entity} in ${name}`).toContain(cell.declaration);
      }
    }
  });

  it('lists with a row that differs the records that say why, each with its status', () => {
    const page = pageView(lookup, { page: 'environments', family: truth.family });
    for (const setting of truth.settings) {
      const row = rowOf(page, setting.entity);
      const want = setting.reasons.map((reason) => `${reason.entity} ${reason.status}`).sort();
      expect(reasonsOf(row), setting.entity).toEqual(want);
      if (setting.differs && want.length === 0) {
        expect(withAttr(row, 'data-no-reason')).toHaveLength(1);
      }
    }
  });
});

describe('a family of directories', () => {
  it('shows the comment next to the value of prod as the one record of a reason', async () => {
    const multi = createLookup(await loadMultiEnvironment());
    const page = pageView(multi, { page: 'environments', family: 'infra/envs' });
    const row = rowOf(page, 'config:infra/envs/dev/var.enable_overseer');
    expect(reasonsOf(row)).toEqual([
      'config:infra/envs/prod/terraform.tfvars/enable_overseer inference',
    ]);
    expect(textOf(row)).toContain('WI #9001');
  });
});

describe('when there is nothing to compare', () => {
  it('says how to lay out the files, and lists the families there are', () => {
    const page = pageView(lookup, { page: 'environments', family: 'nothing-of-this-name' });
    expect(withAttr(page, 'data-guidance')).toHaveLength(1);
    expect(textOf(page)).toContain('env/dev.tfvars');
    expect(textOf(page)).toContain('"tfvars": false');
    const listed = withAttr(page, 'data-family-link').map((link) => link.attrs['data-family-link']);
    expect(listed).toEqual([truth.family]);
  });

  it('on a project of one root, says so and how to get a comparison', async () => {
    const aws = createLookup(await loadBuiltAws());
    for (const family of ['infra', '']) {
      const page = pageView(aws, { page: 'environments', family });
      expect(withAttr(page, 'data-guidance'), family).toHaveLength(1);
      expect(withAttr(page, 'data-family-link'), family).toHaveLength(0);
      expect(textOf(page)).toContain('environments');
    }
  });
});
