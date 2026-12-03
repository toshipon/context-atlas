import { LATIN_NAMES } from './names.ts';
import { beforeAll, describe, expect, it } from 'vitest';
import { compareOf, settingsOfFamily } from '../src/compare.ts';
import {
  createLookup,
  elementsOf,
  h,
  hrefOf,
  pageView,
  parseRoute,
  textOf,
  type Lookup,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { placesOf } from '../src/places.ts';
import {
  loadBuiltAws,
  loadEnvironmentTruth,
  loadMultiEnvironment,
  type EnvironmentTruth,
} from './golden.ts';

/**
 * The pages of the fixture of environment roots beside modules and an unrelated root
 * (`examples/synthetic-multi-environment-project`): what is taken for an environment, and what a
 * comparison says of a setting that an environment does not set.
 */
let lookup: Lookup;
let truth: EnvironmentTruth;
beforeAll(async () => {
  lookup = createLookup(await loadMultiEnvironment());
  truth = await loadEnvironmentTruth();
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};

describe('the Overview of environment roots beside modules and an unrelated root', () => {
  it('lists one family, of the three environments', () => {
    const environments = section(pageView(lookup, { page: 'overview' }), 'environments');
    expect(withAttr(environments, 'data-family').map((row) => row.attrs['data-family'])).toEqual([
      'infra/envs',
    ]);
    expect(
      withAttr(environments, 'data-environment').map((row) => row.attrs['data-environment']),
    ).toEqual(['infra/envs/dev', 'infra/envs/prod', 'infra/envs/stg']);
  });

  it('names the root beside them that is applied on its own, and why it is not compared', () => {
    const environments = section(pageView(lookup, { page: 'overview' }), 'environments');
    const standalone = withAttr(environments, 'data-standalone');
    expect(standalone.map((element) => element.attrs['data-standalone'])).toEqual([
      'infra/envs/edge',
    ]);
    expect(textOf(environments)).toContain('shares too little');
  });
});

describe('what sets a setting in each environment', () => {
  it('says for each cell whether the environment sets it, leaves the default, or lacks it', () => {
    for (const setting of truth.settings) {
      const row = compareOf(lookup, setting.entity)?.rows[0];
      if (!row) throw new Error(`no comparison of ${setting.entity}`);
      for (const cell of row.cells) {
        const expected = setting.cells[cell.environment.place.path];
        if (!expected) throw new Error(`${setting.entity}: no truth for ${cell.environment.name}`);
        const where = `${setting.entity} in ${cell.environment.name}`;
        expect(cell.state, where).toBe(expected.state);
        if (expected.by !== undefined) {
          expect(
            cell.setBy.map((found) => found.entity.id),
            where,
          ).toContain(expected.by);
        }
        if (expected.declaration !== undefined) {
          expect(cell.declaration?.entity.id, where).toBe(expected.declaration);
        }
        expect(cell.unused, where).toBe(expected.unused === true);
      }
    }
  });

  it('marks as differing only what the environments that declare it set differently', () => {
    const family = placesOf(lookup).families[0];
    if (!family) throw new Error('no family');
    const settings = settingsOfFamily(lookup, family);
    const named = (
      keep: (row: NonNullable<(typeof settings)[number]['rows'][number]>) => boolean,
    ) =>
      settings
        .filter((comparison) => {
          const row = comparison.rows[0];
          return row !== undefined && keep(row);
        })
        .map((comparison) => comparison.entity.name)
        .sort();
    expect(named((row) => row.absentIn.length === 0 && row.differs)).toEqual(
      [...truth.familySettings.differ].sort(),
    );
    expect(named((row) => row.absentIn.length === 0 && !row.differs)).toEqual(
      [...truth.familySettings.same].sort(),
    );
    const partial = settings.filter((comparison) => (comparison.rows[0]?.absentIn.length ?? 0) > 0);
    expect(
      Object.fromEntries(
        partial.map((comparison) => [
          comparison.entity.name,
          (comparison.rows[0]?.cells ?? [])
            .filter((cell) => cell.entity !== undefined)
            .map((cell) => cell.environment.place.path),
        ]),
      ),
    ).toEqual(truth.familySettings.onlyInSome);
  });
});

describe('the comparison page of a setting an environment does not set', () => {
  const cellOf = (tree: VNode, environment: string): VElement => {
    const found = withAttr(tree, 'data-environment').find(
      (element) => element.tag === 'td' && element.attrs['data-environment'] === environment,
    );
    if (!found) throw new Error(`no cell of ${environment}`);
    return found;
  };
  const page = (id: string, japanese = false): VNode => {
    const route = parseRoute(hrefOf({ page: 'compare', id }));
    return pageView(japanese ? createLookup(lookup.data, 'ja') : lookup, route);
  };

  it('says that nothing of the environment sets it, then what the declaration says, with its source', () => {
    const tree = page('config:infra/modules/monitoring/var.enable_overseer');
    const dev = cellOf(tree, 'infra/envs/dev');
    expect(dev.attrs['data-state']).toBe('default');
    expect(textOf(dev)).toContain('Not set in this environment');
    // The value, with where it is set (2026-11-30 interview).
    expect(textOf(dev)).toMatch(/false\s*infra\/modules\/monitoring\/variables\.tf:17/);
    expect(withAttr(dev, 'data-locator').length).toBeGreaterThan(0);
    const prod = cellOf(tree, 'infra/envs/prod');
    expect(prod.attrs['data-state']).toBe('set');
    expect(textOf(prod)).toMatch(/true\s*infra\/envs\/prod\/terraform\.tfvars:6/);
  });

  it('says where a declaration is not used', () => {
    const tree = page('config:infra/envs/prod/var.enable_overseer');
    expect(textOf(cellOf(tree, 'infra/envs/dev'))).toContain(
      'Nothing in this environment refers to it',
    );
    expect(textOf(cellOf(tree, 'infra/envs/stg'))).not.toContain('refers to it');
  });

  it('lists the settings declared in only some environments apart from those that differ', () => {
    const route = parseRoute(hrefOf({ page: 'environments', family: 'infra/envs' }));
    const tree = pageView(lookup, route);
    const partial = section(tree, 'only-in-some');
    expect(withAttr(partial, 'data-row').map((row) => row.attrs['data-row'])).toEqual([
      'var.log_retention_days',
    ]);
    expect(textOf(partial)).toContain('only in prod, stg');
    const main = section(tree, 'in-every');
    expect(withAttr(main, 'data-row').map((row) => row.attrs['data-row'])).not.toContain(
      'var.log_retention_days',
    );
  });

  it('says it in Japanese with nothing in English but what the records hold', () => {
    const tree = page('config:infra/modules/monitoring/var.enable_overseer', true);
    expect(textOf(cellOf(tree, 'infra/envs/dev'))).toContain('この環境では設定されていません');
    const ja = createLookup(lookup.data, 'ja');
    const known = [...new Set(JSON.stringify(lookup.data).match(/[A-Za-z]+/g))];
    // As the test of the catalogue allows: the product, and the name of the other language.
    const names = LATIN_NAMES;
    const trees = [
      pageView(ja, { page: 'overview' }),
      pageView(ja, { page: 'environments', family: 'infra/envs' }),
      ...truth.settings.map((setting) => page(setting.entity, true)),
    ];
    const english = new Set<string>();
    const walk = (node: VNode): void => {
      if (typeof node === 'string') {
        for (const word of node.match(/[A-Za-z]{2,}/g) ?? []) {
          if (!names.has(word) && !known.some((item) => item.startsWith(word))) english.add(word);
        }
        return;
      }
      node.children.forEach(walk);
    };
    trees.forEach(walk);
    expect([...english]).toEqual([]);
  });
});

/** What the interviews of 2026-11-29 found on this fixture, and what it says now (ADR 0084). */
describe('environments, said as they are', () => {
  const unread = async (): Promise<Lookup> => {
    const data = await loadMultiEnvironment();
    return createLookup(
      {
        ...data,
        unreadValueFiles: ['dev', 'prod', 'stg', 'edge'].map((name) => ({
          sourceId: 'src:kumo',
          path: `infra/envs/${name}/terraform.tfvars`,
        })),
      },
      'ja',
    );
  };

  it('says above the comparison of a family which of its files of values are not read', async () => {
    const tree = pageView(await unread(), { page: 'environments', family: 'infra/envs' });
    const warning = withAttr(tree, 'data-unread-value-files')[0];
    expect(String(warning?.attrs['data-unread-value-files'])).toBe('3');
    expect(textOf(warning ?? '')).toContain('読んでいない値ファイルが 3 件あります');
    expect(textOf(warning ?? '')).toContain('infra/envs/prod/terraform.tfvars');
    // The root applied on its own is not of the family.
    expect(textOf(warning ?? '')).not.toContain('edge');
  });

  it('says it above the comparison of one entity too, and nothing when every file is read', async () => {
    const id = 'config:infra/modules/app/var.replicas';
    expect(
      withAttr(pageView(await unread(), { page: 'compare', id }), 'data-unread-value-files'),
    ).toHaveLength(1);
    expect(withAttr(pageView(lookup, { page: 'compare', id }), 'data-unread-value-files')).toEqual(
      [],
    );
  });

  it('opens the comparison of the one family at #/environments', () => {
    expect(parseRoute('#/environments')).toEqual({ page: 'environments', family: '' });
    expect(hrefOf({ page: 'environments', family: '' })).toBe('#/environments');
    const tree = pageView(lookup, parseRoute('#/environments'));
    expect(textOf(tree)).toContain(
      textOf(pageView(lookup, { page: 'environments', family: 'infra/envs' })).slice(0, 40),
    );
    expect(withAttr(tree, 'data-differing').length).toBeGreaterThan(0);
  });

  it('lists the environments the explorer recognizes on page 6 of the wiki, and the roots alone apart', () => {
    const tree = pageView(lookup, { page: 'wiki', id: 'operations' });
    expect(
      withAttr(tree, 'data-wiki-environment').map((link) => link.attrs['data-wiki-environment']),
    ).toEqual(['infra/envs/dev', 'infra/envs/prod', 'infra/envs/stg']);
    expect(withAttr(tree, 'data-wiki-root').map((link) => link.attrs['data-wiki-root'])).toEqual([
      'bootstrap',
      'infra/envs/edge',
    ]);
    expect(textOf(tree)).toContain('The infrastructure declares 3 environments');
    // The modules are drawn as what the environments call, never listed as environments.
    expect(textOf(section(tree, 'environments'))).not.toContain('infra/modules/');
    expect(elementsOf(tree).some((element) => element.attrs['href'] === '#/environments')).toBe(
      true,
    );
  });

  it('draws an environment named by its path', () => {
    const tree = pageView(lookup, parseRoute('#/architecture/infra%2Fenvs%2Fprod'));
    expect(textOf(tree)).toContain('infra/envs/prod');
    expect(textOf(tree)).not.toContain('nothing to draw');
    const nowhere = pageView(lookup, parseRoute('#/architecture/nowhere'));
    expect(withAttr(nowhere, 'data-architecture-link').length).toBe(5);
  });

  it('says the order of the wiki from the pages there are', async () => {
    const reading = (tree: VElement): string =>
      textOf(
        elementsOf(tree).find((element) => element.attrs['data-section'] === 'reading') ?? tree,
      );
    expect(reading(pageView(lookup, { page: 'wiki', id: 'overview' }))).toContain(
      'Environments and operations',
    );
    // The guide says the pages there are. Since ADR 0095 the AWS fixture has a page of
    // operations (what its decision record says of backups); without it, neither the contents
    // nor the guide name one.
    const built = await loadBuiltAws();
    const home = pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'overview' });
    expect(reading(home)).toContain(
      '概要、システム構成、主な処理の流れ、機能、データと外部連携、環境と運用、用語集の順です。',
    );
    const wiki = built.wiki;
    if (wiki === undefined) throw new Error('the built AWS fixture has a wiki');
    const without = createLookup(
      {
        ...built,
        wiki: { ...wiki, pages: wiki.pages.filter((page) => page.kind !== 'operations') },
      },
      'ja',
    );
    const bare = pageView(without, { page: 'wiki', id: 'overview' });
    expect(reading(bare)).toContain(
      '概要、システム構成、主な処理の流れ、機能、データと外部連携、用語集の順です。',
    );
    expect(textOf(bare)).not.toContain('環境と運用');
  });
});

/**
 * Which environment calls which module, how the values of the environments differ, and why a
 * root is not an environment (ADR 0091), as the command line plans them for the wiki.
 */
describe('the environments and what sets them apart', () => {
  const arrowsOf = (tree: VNode, id: string): string[] => {
    const svg = elementsOf(tree).find((element) => element.attrs['id'] === id);
    return elementsOf(svg ?? h('g', {}))
      .filter((element) => typeof element.attrs['data-arrow'] === 'string')
      .map((element) => String(element.attrs['data-arrow']));
  };
  const DEV = 'env:src:kumo:infra/envs/dev';
  const PROD = 'env:src:kumo:infra/envs/prod';
  const STG = 'env:src:kumo:infra/envs/stg';
  const WAF = 'module:waf:infra/modules/waf';

  it('draws on the Overview and on page 6 a line from each environment to each module it calls', () => {
    for (const id of ['overview', 'operations']) {
      const tree = pageView(lookup, { page: 'wiki', id });
      const arrows = arrowsOf(tree, `wiki-environments-${id}`);
      expect(arrows, id).toHaveLength(16);
      expect(arrows.filter((arrow) => arrow.endsWith(WAF))).toEqual([`${PROD} ${WAF}`]);
      for (const environment of [DEV, PROD, STG])
        expect(arrows.filter((arrow) => arrow.startsWith(`${environment} `)).length).toBe(
          environment === PROD ? 6 : 5,
        );
      expect(textOf(tree)).toContain('A line is the record of a module call of an environment.');
      const waf = elementsOf(tree).find(
        (element) =>
          element.attrs['data-module'] === 'waf' &&
          elementsOf(tree).some(
            (table) =>
              table.attrs['data-modules-table'] === id && elementsOf(table).includes(element),
          ),
      );
      expect(
        elementsOf(waf ?? h('g', {}))
          .filter((cell) => cell.attrs['data-calls'] !== undefined)
          .map((cell) => cell.attrs['data-calls']),
      ).toEqual(['false', 'true', 'false']);
    }
  });

  it('holds on page 6 the table of the values that differ, with whether a record says why', () => {
    for (const [language, why, none] of [
      ['en', 'A record of why', 'none'],
      ['ja', '理由の記録', 'なし'],
    ] as const) {
      const tree = pageView(createLookup(lookup.data, language), {
        page: 'wiki',
        id: 'operations',
      });
      const table = withAttr(tree, 'data-wiki-differences')[0];
      expect(table?.attrs['data-wiki-differences']).toBe('infra/envs');
      const rows = withAttr(table ?? h('g', {}), 'data-setting');
      expect(rows.map((row) => row.attrs['data-setting'])).toEqual([
        'config:infra/envs/dev/var.address_space',
        'config:infra/envs/dev/var.app_replicas',
        'config:infra/envs/dev/var.enable_overseer',
        'config:infra/envs/prod/var.log_retention_days',
      ]);
      expect(textOf(table ?? '')).toContain(why);
      expect(textOf(rows[1] ?? '')).toContain(
        'app_replicas is 4 in infra/envs/prod/terraform.tfvars.',
      );
      expect(textOf(rows[1] ?? '')).toContain(none);
      expect(withAttr(rows[2] ?? h('g', {}), 'data-reasons')[0]?.attrs['data-reasons']).toBe(
        'inference',
      );
      expect(
        elementsOf(tree).some((element) => element.attrs['href'] === '#/environments/infra%2Fenvs'),
      ).toBe(true);
    }
  });

  it('says under the comparison and on page 6 why a root is not an environment', () => {
    for (const tree of [
      pageView(createLookup(lookup.data, 'ja'), { page: 'environments', family: 'infra/envs' }),
      pageView(createLookup(lookup.data, 'ja'), { page: 'wiki', id: 'operations' }),
    ]) {
      const apart = withAttr(tree, 'data-apart');
      expect(
        apart.map(
          (root) => `${String(root.attrs['data-apart'])} ${String(root.attrs['data-reason'])}`,
        ),
      ).toEqual(['bootstrap no-sign', 'infra/envs/edge standalone']);
      expect(textOf(tree)).toContain('環境として扱わなかったもの');
      expect(textOf(apart[1] ?? '')).toContain('単独で適用するルートです');
    }
  });
});

describe('the modules that are not read (ADR 0096)', () => {
  it('are said once, by module, on the overview and among the gaps, in either language', () => {
    const ja = createLookup(lookup.data, 'ja');
    const sentence = 'モジュール dns・keyvault は読んでいないため、宣言と出力は記録されていません';
    // On the overview, in the lines under the counts; on the page of the gaps, in its list.
    const where = [
      [{ page: 'overview' }, 'data-status-lines'],
      [{ page: 'audit', section: 'unknowns' }, 'data-section'],
    ] as const;
    for (const [route, attribute] of where) {
      const part = (tree: VNode): string =>
        textOf(
          elementsOf(tree).find((element) =>
            attribute === 'data-section'
              ? element.attrs['data-section'] === 'audit-unknowns'
              : attribute in element.attrs,
          ) ?? '',
        );
      const text = part(pageView(ja, route));
      expect(text.split(sentence).length - 1, route.page).toBe(1);
      expect(textOf(pageView(ja, route)), route.page).not.toContain('not read from a directory');
      expect(text, route.page).toContain('infra/envs/dev・infra/envs/prod・infra/envs/stg');
      const english = part(pageView(lookup, route));
      expect(english.split('The modules dns and keyvault are not read').length - 1).toBe(1);
    }
    // Each record is still there to inspect, folded under the sentence.
    const rows = elementsOf(pageView(ja, { page: 'audit', section: 'unknowns' })).filter(
      (element) => element.attrs['data-audit-record']?.endsWith('/not-read') === true,
    );
    expect(rows).toHaveLength(6);
  });
});

describe('the wiki of the fixture', () => {
  // 2026-11-30 interview: #/wiki/6 said there was no such page, and the page of the
  // environments said its relevant sources were 0 files.
  it('opens a page by its number as by its id', () => {
    const page = pageView(lookup, parseRoute('#/wiki/6'));
    const article = elementsOf(page).find(
      (element) => element.attrs['data-wiki-page'] !== undefined,
    );
    expect(article?.attrs['data-wiki-page']).toBe('operations');
    expect(textOf(page)).not.toContain(lookup.words.wiki.notFound);
  });
  it('lists no relevant sources on a page that cites none, rather than 0 files', () => {
    for (const id of [
      'overview',
      'architecture',
      'flows',
      'features',
      'data',
      'operations',
      'glossary',
    ]) {
      const page = pageView(lookup, { page: 'wiki', id });
      for (const box of elementsOf(page).filter(
        (element) => element.attrs['data-region'] === 'sources',
      )) {
        expect(textOf(box), id).not.toMatch(/\(0 files\)|（0 ファイル）/);
      }
    }
  });
});

/**
 * The comparison of the environments said by its values (2026-11-30 interview): a cell said
 * "app_replicas is 1 in infra/envs/dev/terraform.tfvars."; it says the value, with the file and
 * the line small, and a row with no reason says where one can be written.
 */
describe('the comparison of the environments, by its values', () => {
  it('says the value of a cell beside its file and line, and where a reason can be written', () => {
    const ja = createLookup(lookup.data, 'ja');
    const tree = pageView(ja, { page: 'environments', family: 'infra/envs' });
    const row = withAttr(tree, 'data-row').find(
      (element) => element.attrs['data-row'] === 'var.app_replicas',
    );
    if (row === undefined) throw new Error('no row var.app_replicas');
    const dev = elementsOf(row).find(
      (element) => element.attrs['data-environment'] === 'infra/envs/dev',
    );
    if (dev === undefined) throw new Error('no cell of dev');
    expect(
      elementsOf(dev)
        .filter((element) => element.attrs['data-value'] !== undefined)
        .map(textOf),
    ).toContain('1');
    expect(textOf(dev)).toMatch(/1\s*infra\/envs\/dev\/terraform\.tfvars:4/);
    expect(textOf(dev)).not.toContain('app_replicas is 1 in');
    expect(textOf(row)).toContain(
      '値の行の直前にコメントを書くと（例：# 理由: …）、次の atlas index で理由（推測）として出ます。',
    );
  });
});

describe('the page of a family of environments, as a reader opens it', () => {
  // A paragraph of 400 characters stood above the table (the interviews of 2026-11-30).
  it('folds how to read the cells, in short paragraphs', () => {
    const page = pageView(createLookup(lookup.data, 'ja'), {
      page: 'environments',
      family: 'infra/envs',
    });
    const explained = withAttr(page, 'data-explained');
    expect(explained.map((element) => element.tag)).toEqual(['details']);
    const paragraphs = elementsOf(explained[0] ?? page).filter((element) => element.tag === 'p');
    expect(paragraphs.length).toBeGreaterThan(1);
    for (const paragraph of paragraphs) expect(textOf(paragraph).length).toBeLessThan(200);
    expect(
      elementsOf(page).some(
        (element) =>
          element.tag === 'p' &&
          element.attrs['class'] === 'meaning' &&
          textOf(element).length > 300,
      ),
    ).toBe(false);
  });
});

describe('the gaps of modules fetched from a repository', () => {
  // The gaps said only that module.dns and module.keyvault are not read, never the version they
  // are fetched at (the seventh interviews).
  it('says the repository, the path and the version of each, in a line', () => {
    const page = pageView(createLookup(lookup.data, 'ja'), { page: 'audit', section: 'unknowns' });
    const lines = withAttr(page, 'data-remote-source').map((element) => textOf(element));
    expect(lines).toEqual([
      'module.dns：リポジトリ https://git.example.invalid/kumo/infra.git、パス infra/modules/dns、固定版 v1.4.0',
      'module.keyvault：リポジトリ https://git.example.invalid/kumo/infra.git、パス infra/modules/keyvault、固定版 v1.4.0',
    ]);
    const english = withAttr(
      pageView(lookup, { page: 'audit', section: 'unknowns' }),
      'data-remote-source',
    );
    expect(textOf(english[0] ?? page)).toBe(
      'module.dns: the repository https://git.example.invalid/kumo/infra.git, path infra/modules/dns, fixed at v1.4.0',
    );
  });
});

/**
 * Page 6 of the wiki said dev "既定値：false" for enable_overseer and the page of the setting in
 * prod said dev "この環境では宣言されていません"; for log_retention_days the wiki said "宣言なし" where
 * the default 30 of the module applies (the eighth interviews). An environment that calls the
 * module and passes it nothing has the module's default, on both, by one rule
 * (`tests/integration/environments-conformance.test.ts` holds the two to each other).
 */
describe('a setting an environment does not pass to the module it calls', () => {
  it('is the default of the module, on the page of the setting', async () => {
    const data = await loadMultiEnvironment();
    const lookup = createLookup(data, 'ja');
    const page = pageView(lookup, {
      page: 'entity',
      id: 'config:infra/envs/prod/module.monitoring/enable_overseer',
    });
    const dev = elementsOf(page).find(
      (element) => element.attrs['data-environment'] === 'infra/envs/dev',
    );
    expect(textOf(dev ?? page)).toContain('モジュールの既定値：');
    expect(textOf(dev ?? page)).toContain('false');
    expect(textOf(dev ?? page)).not.toContain('宣言されていません');
  });
});

describe('the value of a variable of a module fetched from a remote repository', () => {
  it('is said in each environment on the page of the variable, as atlas impact says it', () => {
    const route = {
      page: 'entity',
      id: 'config:infra/modules/dns/var.resource_group_name',
    } as const;
    const values = section(pageView(lookup, route), 'environment-values');
    expect(withAttr(values, 'data-environment').map((item) => textOf(item))).toEqual([
      'dev set azurerm_resource_group.main.name by resource_group_name infra/envs/dev (fetches v1.4.0)',
      'stg set azurerm_resource_group.main.name by resource_group_name infra/envs/stg (fetches v1.4.0)',
      'prod set azurerm_resource_group.main.name by resource_group_name infra/envs/prod (fetches v1.4.0)',
    ]);
    const ja = section(pageView(createLookup(lookup.data, 'ja'), route), 'environment-values');
    expect(textOf(withAttr(ja, 'data-environment')[0] ?? h('li', {}))).toContain('v1.4.0 を取得');
  });
});
