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
import type { ExplanationJson, SentenceJson } from '../src/data.ts';
import { withCode } from '../src/views/common.ts';
import { namedFirst } from '../src/views/wiki.ts';
import { loadBigPicture } from './golden.ts';
import { LATIN_NAMES } from './names.ts';

/**
 * The wiki of the big-picture fixture (ADR 0039), with the pages the fake wrote in Japanese:
 * where the explorer opens, its contents, and on every page prose or a diagram, the numbers of
 * what each sentence cites, and no card of a record.
 */

let data: ExplorerData;
let lookup: Lookup;
beforeAll(async () => {
  data = await loadBigPicture();
  lookup = inLanguage(createLookup(data), 'ja');
});

const has = (element: VElement, name: string): boolean =>
  (element.attrs['class'] ?? '').split(' ').includes(name);

function wikiPage(id: string): VElement {
  return pageView(lookup, { page: 'wiki', id });
}

describe('the wiki', () => {
  it('is where the explorer opens, with its contents of at least six pages on the left', () => {
    const home = pageView(lookup, { page: 'home' });
    expect(home.attrs['data-page']).toBe('wiki');
    const article = elementsOf(home).find(
      (element) => element.attrs['data-wiki-page'] !== undefined,
    );
    expect(article?.attrs['data-wiki-page']).toBe('overview');
    const nav = elementsOf(home).find((element) => has(element, 'wiki-nav'));
    const top = elementsOf(nav as VElement).filter(
      (element) => element.tag === 'li' && !(element.attrs['data-wiki-nav'] ?? ':').includes(':'),
    );
    expect(top.map((item) => textOf(item.children[0] as VNode))).toEqual([
      '1 概要',
      '2 システム構成',
      '3 主な処理の流れ',
      '4 機能',
      '5 データと外部連携',
      '6 環境と運用',
      '7 用語集',
    ]);
  });

  it('has on every page three paragraphs or a diagram, and no card of a record', () => {
    const thin: string[] = [];
    for (const page of data.wiki?.pages ?? []) {
      const elements = elementsOf(wikiPage(page.id));
      const paragraphs = elements.filter(
        (element) =>
          has(element, 'wiki-paragraph') ||
          (element.tag === 'li' && element.attrs['data-connection'] === undefined) ||
          element.tag === 'dd',
      ).length;
      const diagrams = elements.filter(
        (element) => element.tag === 'svg' && element.attrs['data-diagram'] !== undefined,
      ).length;
      if (paragraphs < 3 && diagrams === 0) thin.push(`${page.id}: ${String(paragraphs)}`);
      const cards = elements.filter(
        (element) => has(element, 'statement') || element.attrs['data-badge'] !== undefined,
      );
      expect(cards.length, page.id).toBe(0);
    }
    expect(thin).toEqual([]);
  });

  it('draws the containers by their layers, from the drawing of the documents, and lists operations apart', () => {
    const elements = elementsOf(wikiPage('architecture'));
    const drawing = elements.find((element) => element.attrs['data-diagram'] === 'architecture');
    expect(drawing?.attrs['data-source']).toBe('document');
    const roles = new Set(
      elementsOf(drawing as VElement).flatMap((element) => element.attrs['data-role'] ?? []),
    );
    for (const role of ['users', 'edge', 'gateway', 'apps', 'messaging', 'data', 'external']) {
      expect(roles.has(role), role).toBe(true);
    }
    // What runs the system is listed apart, not drawn on the way of a request (ADR 0045).
    expect(roles.has('support') || roles.has('other')).toBe(false);
    const operations = elementsOf(wikiPage('architecture')).flatMap(
      (element) => element.attrs['data-operations'] ?? [],
    );
    expect(operations).toEqual(['other', 'other', 'support']);
    const boxes = elementsOf(drawing as VElement).filter(
      (element) => element.attrs['data-box'] !== undefined,
    );
    expect(boxes.length).toBe(data.wiki?.architecture.boxes.length);
  });

  it('draws a flow of messages as a sequence, and a flow of steps as its steps', () => {
    for (const flow of data.wiki?.flows ?? []) {
      const diagram = elementsOf(wikiPage(flow.page)).find(
        (element) => element.attrs['data-diagram'] !== undefined,
      );
      expect(diagram?.attrs['data-diagram'], flow.page).toBe(flow.kind);
      const marks = elementsOf(diagram as VElement).filter(
        (element) => element.attrs['data-step'] !== undefined,
      );
      expect(marks.length).toBe(flow.steps.length);
    }
    expect(data.wiki?.flows.filter((flow) => flow.kind === 'sequence').length).toBe(1);
  });

  it('numbers what each generated sentence cites, and says once that its prose is generated', () => {
    const elements = elementsOf(wikiPage('overview'));
    const sentences = elements.filter((element) => has(element, 'wiki-sentence'));
    expect(sentences.length).toBeGreaterThan(3);
    for (const sentence of sentences) {
      expect(sentence.attrs['data-status']).toBe('inference');
      expect(elementsOf(sentence).some((element) => has(element, 'wiki-cite'))).toBe(true);
    }
    expect(
      elements.filter((element) => element.attrs['data-generated-note'] !== undefined).length,
    ).toBe(1);
    const sources = elements.find((element) => element.attrs['data-region'] === 'sources');
    expect(
      elementsOf(sources as VElement).filter(
        (element) => element.attrs['data-source-file'] !== undefined,
      ).length,
    ).toBeGreaterThan(3);
  });

  it('lists the lines of each source in their order, each once (the interviews of 2026-11-30)', () => {
    for (const page of data.wiki?.pages ?? []) {
      const sources = elementsOf(wikiPage(page.id)).find(
        (element) => element.attrs['data-region'] === 'sources',
      );
      if (sources === undefined) continue;
      for (const lines of elementsOf(sources).filter((element) => has(element, 'wiki-lines'))) {
        const starts = (textOf(lines).match(/\d+(?:-\d+)?/g) ?? []).map((at) =>
          Number.parseInt(at, 10),
        );
        expect(starts.length).toBeGreaterThan(0);
        expect(starts).toEqual([...starts].sort((a, b) => a - b));
      }
    }
  });

  it('marks generated prose apart from the records: the note with the shape of an inference, every sentence inside a frame (ADR 0053)', () => {
    for (const page of data.wiki?.pages ?? []) {
      const article = wikiPage(page.id);
      const note = elementsOf(article).find(
        (element) => element.attrs['data-generated-note'] !== undefined,
      );
      const summary = note?.children.find(
        (child): child is VElement => typeof child !== 'string' && child.tag === 'summary',
      );
      if (summary !== undefined) {
        expect(
          elementsOf(summary).some((element) => element.attrs['data-glyph'] === 'inference'),
        ).toBe(true);
      }
      // Every sentence a model wrote is inside something marked as generated.
      const framed = elementsOf(article)
        .filter((element) => element.attrs['data-generated'] === 'true')
        .flatMap((element) => elementsOf(element));
      const sentences = elementsOf(article).filter((element) => has(element, 'wiki-sentence'));
      expect(
        sentences.filter((sentence) => !framed.includes(sentence)),
        page.id,
      ).toEqual([]);
    }
  });

  it('opens the overview with the legend of the map: the project, its counts, the key (ADR 0054)', () => {
    const legend = elementsOf(wikiPage('overview')).find(
      (element) => element.attrs['data-legend'] === 'true',
    );
    expect(legend).toBeDefined();
    const countList = elementsOf(legend as VElement).find((element) =>
      has(element, 'atlas-legend__counts'),
    );
    const counts = elementsOf(countList as VElement)
      .filter((element) => element.tag === 'dd')
      .map((element) => Number(textOf(element)));
    // The features of users, as the text below counts them; those of operators beside them.
    const features = (data.wiki?.pages ?? []).filter((page) => page.kind === 'feature');
    const ofUsers = features.filter((page) => page.audience !== 'operator').length;
    const ofOperators = features.length - ofUsers;
    expect(ofOperators).toBeGreaterThan(0);
    expect(counts[0]).toBe(ofUsers);
    expect(textOf(countList as VElement)).toContain(`（運営 ${String(ofOperators)}）`);
    expect(textOf(wikiPage('overview'))).toContain(`利用者が使う機能は ${String(ofUsers)} 件`);
    // The parts are named by their names alone, with the way to the page of the architecture.
    const parts = elementsOf(legend as VElement).filter((element) => element.tag === 'dd')[2];
    expect(textOf(parts as VElement)).not.toMatch(/[（(]/);
    expect(
      elementsOf(parts as VElement).some(
        (element) => element.attrs['data-wiki-link'] === 'architecture',
      ),
    ).toBe(true);
    expect(counts).toHaveLength(5);
    expect(counts.every((count) => count > 0)).toBe(true);
    const marks = elementsOf(legend as VElement).filter(
      (element) => element.attrs['data-glyph'] !== undefined && element.attrs['data-glyph'] !== '',
    );
    expect(new Set(marks.map((mark) => mark.attrs['data-glyph']))).toEqual(
      new Set([
        'confirmed_fact',
        'confirmed_decision',
        'proposal',
        'inference',
        'conflict',
        'unknown',
      ]),
    );
    // Only the overview has it.
    expect(
      elementsOf(wikiPage('architecture')).some(
        (element) => element.attrs['data-legend'] !== undefined,
      ),
    ).toBe(false);
  });

  it('shows what a sentence quotes in backticks as code, and a lone backquote as written', () => {
    expect(withCode('the queue `billing-events` is read')).toEqual([
      'the queue ',
      { tag: 'code', attrs: {}, children: ['billing-events'] },
      ' is read',
    ]);
    expect(withCode('a ` alone')).toEqual(['a ` alone']);
    expect(withCode('`a` and ` b')).toEqual([
      '',
      { tag: 'code', attrs: {}, children: ['a'] },
      ' and ` b',
    ]);
  });

  it('shows what a sentence marks with double asterisks as strong, and a lone pair as written (ADR 0087)', () => {
    expect(withCode('the value is **set** by `prod.tfvars`')).toEqual([
      'the value is ',
      { tag: 'strong', attrs: {}, children: ['set'] },
      ' by ',
      { tag: 'code', attrs: {}, children: ['prod.tfvars'] },
      '',
    ]);
    expect(withCode('2 ** 3 is eight')).toEqual(['2 ** 3 is eight']);
    expect(withCode('`a**b**c` stays code')).toEqual([
      '',
      { tag: 'code', attrs: {}, children: ['a**b**c'] },
      ' stays code',
    ]);
  });

  it('says nothing in English in Japanese but what the document holds', () => {
    const words = [...new Set(JSON.stringify(data).match(/[A-Za-z]+/g))];
    const english = new Set<string>();
    const walk = (node: VNode): void => {
      if (typeof node === 'string') {
        for (const word of node.match(/[A-Za-z]{2,}/g) ?? []) {
          if (!words.some((known) => known.startsWith(word)) && !LATIN_NAMES.has(word))
            english.add(word);
        }
        return;
      }
      for (const name of ['aria-label', 'title']) {
        for (const word of node.attrs[name]?.match(/[A-Za-z]{2,}/g) ?? []) {
          if (!words.some((known) => known.startsWith(word)) && !LATIN_NAMES.has(word))
            english.add(word);
        }
      }
      node.children.forEach(walk);
    };
    for (const page of data.wiki?.pages ?? []) walk(wikiPage(page.id));
    expect([...english]).toEqual([]);
  });
});

describe('the overview of the wiki', () => {
  it('opens with the summary of the project a model wrote, under its own heading', () => {
    const page = wikiPage('overview');
    const sections = elementsOf(page).filter(
      (element) => element.attrs['data-section'] !== undefined,
    );
    expect(sections[0]?.attrs['data-section']).toBe('service');
    const summary = data.explanations?.items.find(
      (item) => item.kind === 'project' && item.language === 'ja',
    );
    expect(textOf(sections[0] as VElement)).toContain(
      summary?.sentences[0]?.text.replaceAll('`', ''),
    );
  });

  it('never shows what the command line wrote of a project where its source said nothing', () => {
    const projects = data.index.entities.filter((entity) => entity.type === 'project');
    const template =
      'Project described by mirai-docs/README.md, which has a title and no paragraph under it.';
    const without: ExplorerData = {
      ...(Object.fromEntries(
        Object.entries(data).filter(([key]) => key !== 'explanations'),
      ) as unknown as ExplorerData),
      index: {
        ...data.index,
        entities: data.index.entities.map((entity) =>
          entity.id === projects[0]?.id ? { ...entity, description: template } : entity,
        ),
      },
    };
    for (const language of ['ja', 'en'] as const) {
      const text = textOf(
        pageView(inLanguage(createLookup(without), language), { page: 'wiki', id: 'overview' }),
      );
      expect(text, language).not.toContain('Project described by');
      expect(text, language).not.toContain('題名の下に段落はありません');
      // What the other project's README says stays.
      expect(text, language).toContain(projects[1]?.description.slice(0, 20));
    }
  });
});

describe('how the system is built, without a model', () => {
  it('names no group nobody named and strings no words of arrows together', () => {
    const without: ExplorerData = {
      ...data,
      explanations: {
        ...(data.explanations ?? { notice: '', items: [] }),
        items: (data.explanations?.items ?? []).filter((item) => item.subject !== 'layers'),
      },
    };
    const page = pageView(inLanguage(createLookup(without), 'ja'), {
      page: 'wiki',
      id: 'overview',
    });
    const section = elementsOf(page).find((element) => element.attrs['data-section'] === 'built');
    // What the section says in sentences; the drawing beside it names its arrows in its titles.
    const built = elementsOf(section as VElement)
      .filter((element) => (element.attrs['class'] ?? '').split(' ').includes('wiki-paragraph'))
      .map((element) => textOf(element))
      .join('\n');
    const labels = (data.wiki?.architectureDetail?.arrows ?? []).flatMap((arrow) =>
      arrow.label !== undefined && /[A-Za-z]+ [A-Za-z]+/.test(arrow.label) ? [arrow.label] : [],
    );
    expect(labels.length).toBeGreaterThan(3);
    expect(labels.filter((label) => built.includes(label))).toEqual([]);
    // A sentence names what the parts are, never a box by how many it stands for (ADR 0043).
    expect(built.match(/[^\s、。]+\s*（\d+）/g) ?? []).toEqual([]);
    expect(built).toContain(
      'アプリストア、決済・カードの外部サービス、プッシュ通知、Sentry や ZipLookup',
    );
    expect(built).not.toContain('外部システム（');
  });
});

describe('how the system is built, on the overview', () => {
  const builtOf = (page: VElement): string[] => {
    const section = elementsOf(page).find((element) => element.attrs['data-section'] === 'built');
    return elementsOf(section as VElement)
      .filter((element) => has(element, 'wiki-paragraph'))
      .map((element) => textOf(element));
  };

  it('leaves hosts and addresses to the page of the architecture, and says two sentences a layer at most', () => {
    const written = data.explanations?.items.find(
      (item) => item.kind === 'wiki-section' && item.subject === 'layers' && item.language === 'ja',
    );
    const sentences = written?.sentences ?? [];
    const host = 'miraiprodweb.blob.core.windows.net';
    const first = sentences[0];
    expect(first).toBeDefined();
    // One sentence of the first layer that names a host, and three more beside it.
    const planted = [
      { ...first, text: `配信元は ${host} です。` },
      { ...first, text: '二つ目の文です。' },
      { ...first, text: '三つ目の文です。' },
      { ...first, text: '四つ目の文です。' },
    ];
    const withHosts: ExplorerData = {
      ...data,
      explanations: {
        ...(data.explanations ?? { notice: '', items: [] }),
        items: (data.explanations?.items ?? []).map((item) =>
          item === written ? { ...item, sentences: [...planted, ...sentences.slice(1)] } : item,
        ),
      },
    } as ExplorerData;
    const shown = inLanguage(createLookup(withHosts), 'ja');
    const overview = builtOf(pageView(shown, { page: 'wiki', id: 'overview' })).join('\n');
    expect(overview).not.toContain(host);
    expect(overview).toContain('三つ目の文です。');
    expect(overview).not.toContain('四つ目の文です。');
    const architecture = textOf(pageView(shown, { page: 'wiki', id: 'architecture' }));
    expect(architecture).toContain(host);
    expect(architecture).toContain('四つ目の文です。');
  });
});

describe('the first sentence of the overview (ADR 0055)', () => {
  const sentence = (text: string): SentenceJson => ({ text, citations: [] });
  const overview = (texts: readonly string[]): ExplanationJson =>
    ({ sentences: texts.map(sentence) }) as unknown as ExplanationJson;

  it('says what the project is first: its own sentence that names it, moved to the front', () => {
    const { lead, page } = namedFirst(
      ['Kura'],
      [sentence('The first domain is stock.'), sentence('Kura keeps stock.')],
      overview(['Kura is a service.']),
    );
    expect(lead.map((one) => one.text)).toEqual([
      'Kura keeps stock.',
      'The first domain is stock.',
    ]);
    expect(page?.sentences).toHaveLength(1);
  });

  it('borrows the sentence of the overview that names it, which the overview then leaves out', () => {
    const { lead, page } = namedFirst(
      ['Kura'],
      [sentence('The first domain is stock.')],
      overview(['Users count.', 'Kura is a service of stock.']),
    );
    expect(lead.map((one) => one.text)).toEqual([
      'Kura is a service of stock.',
      'The first domain is stock.',
    ]);
    expect(page?.sentences.map((one) => one.text)).toEqual(['Users count.']);
  });

  it('leaves a summary that begins with the name, or that nothing names, as it is', () => {
    const named = [sentence('Kura keeps stock.'), sentence('It counts.')];
    expect(namedFirst(['Kura'], named, undefined).lead).toEqual(named);
    const unnamed = [sentence('It counts.')];
    expect(namedFirst(['Kura'], unnamed, overview(['Users count.'])).lead).toEqual(unnamed);
  });
});

describe('the design decisions on the page of the architecture (ADR 0055)', () => {
  const section = (page: VElement): VElement | undefined =>
    elementsOf(page).find((element) => element.attrs['data-section'] === 'decisions');

  it('are what a model said of the main decisions, in the language of the page, with the rest folded', () => {
    const found = section(wikiPage('architecture'));
    expect(found).toBeDefined();
    const written = data.explanations?.items.find(
      (item) => item.kind === 'wiki-section' && item.subject === 'decisions',
    );
    expect(written?.sentences.length).toBeGreaterThan(0);
    const text = textOf(found as VElement);
    expect(text).toContain(written?.sentences[0]?.text.replaceAll('`', ''));
    expect(text).not.toMatch(/\*\*|`/);
    expect(
      elementsOf(found as VElement).some(
        (element) => element.attrs['data-region'] === 'decisions-all',
      ),
    ).toBe(true);
  });

  it('are their titles alone in Japanese when no model said them: no Markdown, no English of a record', () => {
    const without: ExplorerData = {
      ...(Object.fromEntries(
        Object.entries(data).filter(([key]) => key !== 'explanations'),
      ) as unknown as ExplorerData),
    };
    const japanese = inLanguage(createLookup(without), 'ja');
    const found = section(pageView(japanese, { page: 'wiki', id: 'architecture' }));
    const text = textOf(found as VElement);
    expect(text).not.toMatch(/\*\*|`|This decision record/);
    for (const decision of japanese.entitiesOfCoreType('decision').slice(0, 3))
      expect(text).not.toContain(decision.description.slice(0, 30));
    const english = inLanguage(createLookup(without), 'en');
    const said = textOf(
      section(pageView(english, { page: 'wiki', id: 'architecture' })) as VElement,
    );
    expect(said).not.toMatch(/\*\*|`/);
  });
});

describe('a page written from sources that changed since', () => {
  // The wiki said its sources changed on 19 pages and the overview, and never which (the seventh
  // interviews).
  it('names the sources that changed, and a page whose sources did not says nothing', () => {
    const marked: ExplorerData = {
      ...data,
      explanations: {
        ...(data.explanations ?? { notice: '', items: [] }),
        items: (data.explanations?.items ?? []).map((item) =>
          item.kind === 'wiki-page' && item.subject === 'architecture'
            ? {
                ...item,
                stale: 'changed' as const,
                changedSources: [{ sourceId: 'src:mirai', path: 'docs/構成.md' }],
              }
            : item,
        ),
      },
    };
    const page = (id: string): VElement =>
      pageView(inLanguage(createLookup(marked), 'ja'), { page: 'wiki', id });
    const note = elementsOf(page('architecture')).find(
      (element) => element.attrs['data-changed-sources'] !== undefined,
    );
    expect(textOf(note as VElement)).toContain('出典がその後変わっています：docs/構成.md');
    expect(
      elementsOf(page('data')).some(
        (element) => element.attrs['data-changed-sources'] !== undefined,
      ),
    ).toBe(false);
  });

  // The Markdown and the page said so also where no line the page cites changed (the eighth
  // interviews): a page stale by a line it was given and does not cite says nothing.
  it('says nothing when no line the page cites changed', () => {
    const marked: ExplorerData = {
      ...data,
      explanations: {
        ...(data.explanations ?? { notice: '', items: [] }),
        items: (data.explanations?.items ?? []).map((item) =>
          item.kind === 'wiki-page' && item.subject === 'architecture'
            ? { ...item, stale: 'changed' as const, changedSources: [] }
            : item,
        ),
      },
    };
    const tree = pageView(inLanguage(createLookup(marked), 'ja'), {
      page: 'wiki',
      id: 'architecture',
    });
    expect(textOf(tree)).not.toContain('出典がその後変わっています');
  });
});
