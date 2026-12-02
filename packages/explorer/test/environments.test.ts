import { LATIN_NAMES } from './names.ts';
import { beforeAll, describe, expect, it } from 'vitest';
import {
  CLAIM_STATUSES,
  createLookup,
  elementsOf,
  h,
  hrefOf,
  pageView,
  parseRoute,
  textOf,
  type Lookup,
  type Route,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { lazyView } from '../src/views/lists.ts';
import { loadEnvironments } from './golden.ts';

/**
 * The pages of a project in several environments (the Azure fixture): where each entity is,
 * the environments and what they share, the comparison of one entity across them, and the
 * lists that are drawn a part at a time.
 */
let lookup: Lookup;
beforeAll(async () => {
  lookup = createLookup(await loadEnvironments());
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};

/** Every statement of a tree is a record, with its status and a locator or a note of none. */
function statementsAreRecords(tree: VNode): number {
  const statements = withAttr(tree, 'data-record');
  for (const statement of statements) {
    expect(CLAIM_STATUSES).toContain(statement.attrs['data-status']);
    const located = withAttr(statement, 'data-locator').length > 0;
    const without = withAttr(statement, 'data-no-evidence').length > 0;
    expect(located || without).toBe(true);
  }
  return statements.length;
}

describe('the Overview of a project in several environments', () => {
  it('lists the environments of a family with a way to compare them', () => {
    const overview = pageView(lookup, { page: 'overview' });
    const environments = section(overview, 'environments');
    expect(
      withAttr(environments, 'data-environment').map((row) => row.attrs['data-environment']),
    ).toEqual(['env/dev', 'env/prod']);
    expect(withAttr(environments, 'href').map((link) => link.attrs['href'])).toContain(
      hrefOf({ page: 'environments', family: 'env' }),
    );
  });

  it('lists the shared parts and the environments that use them', () => {
    const components = section(pageView(lookup, { page: 'overview' }), 'components');
    // Most used first, then the largest.
    expect(withAttr(components, 'data-shared').map((row) => row.attrs['data-shared'])).toEqual([
      'modules/network',
      'modules/app',
      'modules/monitoring',
    ]);
    expect(textOf(components)).toContain('dev, prod');
  });

  it('shows the start of the structure, and the way to all of it', () => {
    const structure = section(pageView(lookup, { page: 'overview' }), 'structure');
    expect(withAttr(structure, 'data-root')).toHaveLength(8);
    expect(withAttr(structure, 'data-more')[0]?.attrs['href']).toBe(hrefOf({ page: 'structure' }));
  });
});

describe('where an entity is', () => {
  it('is said beside every entity whose name is not unique', () => {
    const page = pageView(lookup, { page: 'type', type: 'azure:resource_group' });
    // Two resource groups of one name: each says its environment.
    const places = withAttr(page, 'data-place').map((element) => element.attrs['data-place']);
    expect(places).toEqual(expect.arrayContaining(['env/dev', 'env/prod']));
  });

  it('is a fact of the page of an entity, with its environment', () => {
    const page = pageView(lookup, { page: 'entity', id: 'config:env/prod/var.log_retention_days' });
    const facts = textOf(section(page, 'entity'));
    expect(facts).toContain('Where');
    expect(facts).toContain('environment prod of env');
  });

  it('tells two statements about entities of the same name apart', () => {
    const page = pageView(lookup, {
      page: 'entity',
      id: 'config:modules/monitoring/var.log_retention_days',
    });
    const ids = [
      'config:env/dev/module.monitoring/log_retention_days',
      'config:env/prod/module.monitoring/log_retention_days',
    ];
    const statements = withAttr(page, 'data-record').filter((statement) =>
      withAttr(statement, 'data-ref').some((link) => ids.includes(link.attrs['data-ref'] ?? '')),
    );
    expect(statements.length).toBeGreaterThan(1);
    for (const statement of statements) {
      const id =
        withAttr(statement, 'data-ref').find((link) => ids.includes(link.attrs['data-ref'] ?? ''))
          ?.attrs['data-ref'] ?? '';
      expect(textOf(statement)).toContain(`env/${id.split('/')[1] ?? ''}`);
    }
  });
});

describe('the page of an entity in an environment', () => {
  it('names the same entity in the other environment and leads to the comparison', () => {
    const page = pageView(lookup, { page: 'entity', id: 'config:env/prod/var.log_retention_days' });
    const others = section(page, 'environments');
    expect(withAttr(others, 'data-ref').map((link) => link.attrs['data-ref'])).toEqual([
      'config:env/dev/var.log_retention_days',
      'config:env/prod/var.log_retention_days',
    ]);
    expect(withAttr(others, 'href').map((link) => link.attrs['href'])).toContain(
      hrefOf({ page: 'compare', id: 'config:env/prod/var.log_retention_days' }),
    );
  });

  it('has no such section where there is nothing to compare', () => {
    const page = pageView(lookup, { page: 'entity', id: 'decision:adr-0001' });
    expect(
      elementsOf(page).some((element) => element.attrs['data-section'] === 'environments'),
    ).toBe(false);
  });
});

describe('the comparison of an entity', () => {
  it('sets the environments side by side, each value a statement with its evidence', () => {
    const route = parseRoute(
      hrefOf({
        page: 'compare',
        id: 'resource:modules/monitoring/azurerm_log_analytics_workspace.main',
      }),
    );
    expect(route).toEqual({
      page: 'compare',
      id: 'resource:modules/monitoring/azurerm_log_analytics_workspace.main',
    });
    const page = pageView(lookup, route);
    const rows = withAttr(page, 'data-row');
    const retention = rows.find((row) => row.attrs['data-row'] === 'retention_in_days');
    expect(retention?.attrs['data-differs']).toBe('true');
    const cells = withAttr(retention ?? page, 'data-environment').filter(
      (cell) => cell.tag === 'td',
    );
    expect(cells.map((cell) => cell.attrs['data-environment'])).toEqual(['env/dev', 'env/prod']);
    // The value, beside the file and the lines that set it (2026-11-30 interview).
    expect(textOf(cells[0] ?? page)).toMatch(/30\s*env\/dev\/terraform\.tfvars:/);
    expect(textOf(cells[1] ?? page)).toMatch(/365\s*env\/prod\/terraform\.tfvars:/);
    expect(statementsAreRecords(page)).toBeGreaterThan(10);
  });

  it('says so when an entity has nothing to be compared with', () => {
    const page = pageView(lookup, { page: 'compare', id: 'decision:adr-0001' });
    expect(textOf(page)).toContain('nothing to compare it with');
  });
});

describe('the settings of a family', () => {
  it('lists each setting once, those that differ first, with the value of each environment', () => {
    const page = pageView(lookup, { page: 'environments', family: 'env' });
    const rows = withAttr(page, 'data-row');
    const differs = rows.map((row) => row.attrs['data-differs']);
    expect(differs.indexOf('false')).toBeGreaterThan(0);
    expect(differs.slice(differs.indexOf('false'))).not.toContain('true');
    const retention = rows.find((row) => row.attrs['data-row'] === 'var.log_retention_days');
    expect(textOf(retention ?? page)).toContain('365');
    expect(statementsAreRecords(page)).toBeGreaterThan(10);
  });
});

describe('lists drawn a part at a time', () => {
  it('lists the structure by place, each place closed until it is opened', () => {
    const page = pageView(lookup, { page: 'structure' });
    const closed = withAttr(page, 'data-lazy');
    expect(closed.length).toBeGreaterThan(3);
    expect(withAttr(page, 'data-root')).toEqual([]);
    const opened = closed.flatMap((part) =>
      withAttr(
        lazyView(lookup, part.attrs['data-lazy'] ?? '', part.attrs['data-key'] ?? '') as VNode,
        'data-root',
      ),
    );
    // Opening every place shows every root once.
    const roots = opened.map((root) => root.attrs['data-root']);
    expect(new Set(roots).size).toBe(roots.length);
    expect(roots.length).toBeGreaterThan(20);
  });

  it('lists the entities of a large type by place', () => {
    const page = pageView(lookup, { page: 'type', type: 'configuration' });
    const closed = withAttr(page, 'data-lazy');
    expect(closed.map((part) => part.attrs['data-key']?.split('\n').pop())).toEqual(
      expect.arrayContaining(['env/dev', 'env/prod', 'modules/monitoring']),
    );
    const count = closed
      .map(
        (part) =>
          withAttr(lazyView(lookup, 'type', part.attrs['data-key'] ?? '') as VNode, 'data-record')
            .length,
      )
      .reduce((a, b) => a + b, 0);
    expect(count).toBeGreaterThanOrEqual(
      lookup.data.index.entities.filter((entity) => entity.type === 'configuration').length,
    );
  });

  it('pages the gaps of a kind', () => {
    const route: Route = { page: 'gaps', kind: 'unknown', from: 0 };
    expect(parseRoute(hrefOf(route))).toEqual(route);
    const page = pageView(lookup, route);
    expect(withAttr(page, 'data-gap').length).toBe(
      lookup.data.gaps.filter((gap) => gap.kind === 'unknown').length,
    );
  });
});

describe('search in a project in several environments', () => {
  it('finds a switch by the opposite of its name, and says so', () => {
    const page = pageView(lookup, { page: 'search', query: 'disable vault diagnostics' });
    const first = withAttr(page, 'data-hit')[0];
    expect(first?.attrs['data-hit']).toMatch(/enable_vault_diagnostics$/);
    const why = withAttr(first ?? page, 'data-why')[0];
    expect(why?.attrs['data-why']?.split(' ')).toContain('related');
    expect(textOf(why ?? page)).toContain('“disable”');
    expect(textOf(why ?? page)).toContain('“enable”');
  });

  it('shows the same declaration in several environments once, with the others named', () => {
    const page = pageView(lookup, { page: 'search', query: 'log_retention_days' });
    const hits = withAttr(page, 'data-hit').map((hit) => hit.attrs['data-hit'] ?? '');
    const variables = hits.filter(
      (id) => id.endsWith('/var.log_retention_days') && id.startsWith('config:env/'),
    );
    expect(variables).toHaveLength(1);
    const elsewhere = withAttr(page, 'data-elsewhere');
    expect(elsewhere.length).toBeGreaterThan(0);
  });
});

describe('the pages of environments in Japanese', () => {
  it('say nothing in English but what the document holds', () => {
    const ja = createLookup(lookup.data, 'ja');
    const known = [...new Set(JSON.stringify(lookup.data).match(/[A-Za-z]+/g))];
    // As the test of the catalogue allows: the product, two of its parts, the limits.
    const names = LATIN_NAMES;
    const routes: Route[] = [
      { page: 'overview' },
      { page: 'structure' },
      { page: 'decisions', from: 0 },
      { page: 'gaps', kind: 'unknown', from: 0 },
      { page: 'type', type: 'configuration' },
      { page: 'compare', id: 'config:env/prod/var.log_retention_days' },
      {
        page: 'compare',
        id: 'resource:modules/monitoring/azurerm_monitor_diagnostic_setting.vault',
      },
      { page: 'compare', id: 'decision:adr-0001' },
      { page: 'environments', family: 'env' },
      { page: 'environments', family: 'ないもの' },
      { page: 'entity', id: 'config:env/prod/var.log_retention_days' },
      { page: 'entity', id: 'config:modules/monitoring/var.log_retention_days' },
      { page: 'search', query: 'log_retention_days' },
    ];
    const trees: VNode[] = routes.map((route) => pageView(ja, route));
    for (const part of withAttr(pageView(ja, { page: 'structure' }), 'data-lazy')) {
      trees.push(
        h('div', {}, lazyView(ja, part.attrs['data-lazy'] ?? '', part.attrs['data-key'] ?? '')),
      );
    }
    trees.push(h('div', {}, lazyView(ja, 'nothing', '')));
    const english = new Set<string>();
    const walk = (node: VNode): void => {
      const texts =
        typeof node === 'string'
          ? [node]
          : ['aria-label', 'title', 'placeholder'].flatMap((name) => node.attrs[name] ?? []);
      for (const text of texts) {
        for (const word of text.match(/[A-Za-z]{2,}/g) ?? []) {
          if (!names.has(word) && !known.some((item) => item.startsWith(word))) english.add(word);
        }
      }
      if (typeof node !== 'string') node.children.forEach(walk);
    };
    trees.forEach(walk);
    expect([...english]).toEqual([]);
  });
});
