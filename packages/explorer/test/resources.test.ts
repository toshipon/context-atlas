import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { createLookup, elementsOf, pageView, textOf, type ExplorerData } from '../src/index.ts';

/**
 * Resources when the parts are few (ADR 0077, decision 5), on the data document of the index the
 * AWS fixture's files give: two parts, three resources. The drawing of the Overview and of the
 * page of the architecture draws each resource, the security group among them.
 */
const load = (name: string): ExplorerData =>
  JSON.parse(
    readFileSync(fileURLToPath(new URL(`./golden/${name}.data.json`, import.meta.url)), 'utf8'),
  ) as ExplorerData;
const built = load('aws-built');
const RESOURCES = [
  'resource:infra/aws_db_instance.orders',
  'resource:infra/aws_ecs_service.api',
  'resource:infra/aws_security_group.db',
];

const drawnRecords = (data: ExplorerData, page: string): string[] => {
  const tree = pageView(createLookup(data), { page: 'wiki', id: page });
  return elementsOf(tree)
    .filter((element) => typeof element.attrs['data-box'] === 'string')
    .map((element) => String(element.attrs['data-box']).replace(/^box:/, ''));
};

describe('a system of few parts', () => {
  it('is drawn by resource in the data document', () => {
    const architecture = built.wiki?.architecture;
    expect(architecture?.level).toBe('resources');
    const records = (architecture?.boxes ?? []).flatMap((box) => box.records);
    for (const id of RESOURCES.slice(0, 2)) expect(records).toContain(id);
  });

  it('shows the service and the instance on the Overview and on the page of the architecture, and says the rule on the line between them (ADR 0125)', () => {
    for (const page of ['overview', 'architecture']) {
      const records = drawnRecords(built, page);
      expect(records, page).toEqual(RESOURCES.slice(0, 2).reverse());
    }
  });

  it('says that it is drawn by resource', () => {
    const text = textOf(pageView(createLookup(built), { page: 'wiki', id: 'architecture' }));
    expect(text).toContain('Drawn by resource');
    // Nothing is listed apart: the supporting resources are in the drawing.
    expect(text).not.toContain('are listed below');
    const ja = textOf(pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'architecture' }));
    expect(ja).toContain('リソース単位');
  });
});

describe('a system of many parts', () => {
  it('offers its drawing by resource on the page of each environment', () => {
    const data = load('instances');
    const environment = data.architecture?.environments[0];
    if (environment === undefined) throw new Error('no environment');
    const tree = pageView(createLookup(data), {
      page: 'architecture',
      environment: environment.id,
    });
    const offer = elementsOf(tree).find((element) => element.attrs['data-level'] === 'resources');
    expect(offer, 'a drawing by resource to open').toBeDefined();
    expect(offer?.tag).toBe('details');
    expect(textOf(offer ?? tree)).toContain('By resource');
    expect(elementsOf(offer ?? tree).some((element) => element.tag === 'svg')).toBe(true);
  });
});

/**
 * The lines of a drawing by resource are the relationships recorded (ADR 0079). The security
 * group lets in the ECS service the name of its variable says and is attached to the instance:
 * the 2026-11-30 interview (V5) could not read from `api → db ← orders` that the API talks to the
 * database. The drawing says the rule on one line from the service to the instance, the way the
 * traffic goes (ADR 0119), with what it lets through, drawn and said as an inference (ADR 0125),
 * and no sentence says a path the lines do not draw.
 */
describe('the lines of a drawing by resource', () => {
  const DB = 'box:resource:infra/aws_db_instance.orders';
  const ECS = 'box:resource:infra/aws_ecs_service.api';

  it('draw the rule on the line it lets through, with what it lets through', () => {
    for (const [language, onLine, title] of [
      // The words on the line are those of the wiki, not a part of them (the seventh interviews).
      [
        'en',
        'TCP 5432, allowed by aws_security_group.db (inference)',
        'TCP 5432, allowed by aws_security_group.db (inference)',
      ],
      [
        'ja',
        'TCP 5432・aws_security_group.db が許可（推測）',
        'TCP 5432・aws_security_group.db が許可（推測）',
      ],
    ] as const) {
      for (const page of ['overview', 'architecture']) {
        const tree = pageView(createLookup(built, language), { page: 'wiki', id: page });
        const arrows = elementsOf(tree).filter(
          (element) => typeof element.attrs['data-arrow'] === 'string',
        );
        expect(
          arrows.map((element) => element.attrs['data-arrow']),
          `${language} ${page}`,
        ).toEqual([`${ECS} ${DB}`]);
        expect(arrows.map((element) => element.attrs['data-inferred'] ?? 'false')).toEqual([
          'true',
        ]);
        const words = elementsOf(tree).find(
          (element) => element.attrs['data-words'] === `${ECS} ${DB}`,
        );
        expect(textOf(words ?? tree), `${language} ${page}: the words on the line`).toBe(onLine);
        const named = elementsOf(arrows[0] ?? tree).find((element) => element.tag === 'title');
        expect(textOf(named ?? tree)).toContain(title);
      }
    }
  });

  it('say only what the lines join, on the Overview, and which of them is an inference', () => {
    const en = textOf(pageView(createLookup(built), { page: 'wiki', id: 'overview' }));
    expect(en).not.toContain('Requests');
    expect(en).toContain(
      'aws_ecs_service.api can connect to aws_db_instance.orders on TCP 5432, by the rule of aws_security_group.db: an inference; no source says so.',
    );
    expect(en).not.toContain('The records join');
    expect(en).not.toContain('to no other box of the drawing');
    const ja = textOf(pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'overview' }));
    expect(ja).not.toContain('利用者の要求は');
    expect(ja).toContain(
      'aws_ecs_service.api は aws_db_instance.orders に TCP 5432 で接続できます（aws_security_group.db の規則から。推測で、ソースにそう書かれてはいません）。',
    );
    expect(ja).not.toContain('から受けます');
  });
});

/**
 * The flows by layer of the page of the architecture (2026-11-30 interview): the layer of the API
 * said "api は aws_security_group.db から受けます", against the traffic. It says what the API may
 * connect to and on which port (ADR 0119), and by what protocol (ADR 0125).
 */
describe('the layer of a part a rule lets in', () => {
  it('says what it may connect to, on the ports of the rule', () => {
    const ja = textOf(pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'architecture' }));
    expect(ja).toContain(
      'アプリ：aws_ecs_service.api（containers） があります。[1]aws_ecs_service.api は aws_db_instance.orders に TCP 5432 で接続できます',
    );
    expect(ja).not.toContain('から受けます');
  });
});

const textsOfBoxes = (data: ExplorerData, language: 'en' | 'ja'): Map<string, string[]> =>
  new Map(
    elementsOf(pageView(createLookup(data, language), { page: 'wiki', id: 'architecture' }))
      .filter((element) => typeof element.attrs['data-box'] === 'string')
      .map((box) => [
        String(box.attrs['data-box']),
        elementsOf(box)
          .filter((element) => element.tag === 'text')
          .map((element) => textOf(element)),
      ]),
  );

/**
 * The names in the boxes of a drawing by resource (2026-11-30 interviews): A drew
 * "aws_ecs_se / rvice.api", broken in a word; then the box of the security group said only `db`,
 * the name of the database; M drew "web_applicatio… firewall_policy", cut inside a word (V5). A
 * box says the kind of its resource and its own name on two lines, a kind too wide losing its
 * first words and never a part of one; its full name is its title (ADR 0125).
 */
describe('the boxes of a drawing by resource', () => {
  it('say the kind and the name, the full name in their title', () => {
    // In the order of the address of Terraform (the seventh interviews), the detail last.
    expect(
      [...textsOfBoxes(built, 'ja').values()].map((texts) => texts.slice(0, -1).join('')),
    ).toEqual(['aws_ecs_service.api', 'aws_db_instance.orders']);
    const tree = pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'architecture' });
    const titles = elementsOf(tree)
      .filter((element) => typeof element.attrs['data-box'] === 'string')
      .map((box) => textOf(elementsOf(box).find((element) => element.tag === 'title') ?? box));
    expect(titles.join('\n')).toContain('aws_ecs_service.api');
    expect(titles.join('\n')).toContain('aws_db_instance.orders');
  });

  it('cut a kind too wide between its words, not inside one', () => {
    const data = load('multienv');
    const boxes = data.wiki?.architecture.boxes ?? [];
    const said = textsOfBoxes(data, 'ja');
    expect(said.size).toBe(boxes.length);
    for (const box of boxes) {
      const [kind = '', name = ''] = said.get(box.id) ?? [];
      const label = box.label;
      const type = label.slice(0, label.lastIndexOf('.'));
      expect(name, label).toBe(label.slice(label.lastIndexOf('.')));
      const tail = kind.replace(/^…/, '');
      expect(type.endsWith(tail), `${label}: ${kind}`).toBe(true);
      // What is left out is whole words.
      if (tail !== type)
        expect(type.slice(0, type.length - tail.length).endsWith('_'), kind).toBe(true);
    }
    expect([...said.values()].map(([kind]) => kind)).toContain('…firewall_policy');
  });
});

/**
 * A box of a resource whose settings the sources contradict is marked (the seventh interviews):
 * docs/runbook.md says 7 days where the configuration of aws_db_instance.orders sets 14.
 */
describe('a box of a resource whose settings are contradicted', () => {
  it('is marked, and says so in its title', () => {
    const tree = pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'architecture' });
    const boxes = elementsOf(tree).filter(
      (element) => typeof element.attrs['data-box'] === 'string',
    );
    const marked = boxes.filter((box) => box.attrs['data-conflict'] !== undefined);
    expect(marked.map((box) => box.attrs['data-box'])).toEqual([
      'box:resource:infra/aws_db_instance.orders',
    ]);
    const title = elementsOf(marked[0] ?? tree).find((element) => element.tag === 'title');
    expect(textOf(title ?? tree)).toContain('矛盾する記述があります');
  });
});

/**
 * A box named under it by the family of its component said "containers" and "database" in the
 * explorer where the wiki said コンテナ and データベース (the eighth interviews): the family is said in
 * the words of the page, as the Markdown of the wiki says it.
 */
describe('the family under the name of a box', () => {
  it('is said in Japanese on a Japanese page', () => {
    const tree = pageView(createLookup(built, 'ja'), { page: 'wiki', id: 'architecture' });
    const titles = elementsOf(tree)
      .filter((element) => typeof element.attrs['data-box'] === 'string')
      .map((box) => textOf(elementsOf(box).find((element) => element.tag === 'title') ?? box));
    expect(
      titles.some((title) => title.includes('（コンテナ）') || title.includes('(コンテナ)')),
    ).toBe(true);
    expect(titles.filter((title) => /\((?:containers|database)\)/.test(title))).toEqual([]);
  });
});
