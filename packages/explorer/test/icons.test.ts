import { describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  pageView,
  type ExplorerData,
  type VElement,
} from '../src/index.ts';
import { loadData } from './golden.ts';

/**
 * ADR 0020. The icons of a pack a person downloaded go into the page `atlas explore` writes as
 * data. The page turns that data back into SVG elements and keeps only shapes, even if the
 * document holds something else.
 */
const nodeOf = (tree: VElement, id: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-node'] === id);
  if (!found) throw new Error(`no node ${id}`);
  return found;
};

async function withIcons(icons: unknown): Promise<ExplorerData> {
  return { ...(await loadData('aws')), icons } as ExplorerData;
}

describe('icons of a local pack', () => {
  it('draws the icon of an entity in its box, and only shapes of it', async () => {
    const data = await withIcons({
      shapes: {
        'aws:db_instance': {
          viewBox: '0 0 24 24',
          elements: [
            {
              tag: 'rect',
              attrs: { width: '24', height: '24', fill: 'url(#icon1-g)' },
              children: [],
            },
            { tag: 'script', attrs: {}, children: [] },
            {
              tag: 'path',
              attrs: {
                d: 'M0 0',
                onload: 'alert(1)',
                href: '#x',
                style: 'fill:red',
                fill: 'url(https://example.invalid/#a)',
              },
              children: [],
            },
            {
              tag: 'foreignObject',
              attrs: {},
              children: [{ tag: 'rect', attrs: {}, children: [] }],
            },
          ],
        },
      },
      entities: { 'component:orders-db': 'aws:db_instance', 'project:orders': 'missing' },
    });
    const tree = pageView(createLookup(data), { page: 'overview' });
    const icon = elementsOf(nodeOf(tree, 'component:orders-db')).find(
      (element) => element.tag === 'svg' && element.attrs['class'] === 'node__icon',
    );
    expect(icon?.attrs['viewBox']).toBe('0 0 24 24');
    expect(icon?.attrs['aria-hidden']).toBe('true');
    const inside = elementsOf(icon as VElement).slice(1);
    expect(inside.map((element) => element.tag)).toEqual(['rect', 'path']);
    expect(inside[0]?.attrs).toEqual({ width: '24', height: '24', fill: 'url(#icon1-g)' });
    expect(inside[1]?.attrs).toEqual({ d: 'M0 0' });
    // An entity whose icon is not in the document has none.
    expect(
      elementsOf(nodeOf(tree, 'project:orders')).some(
        (element) => element.attrs['class'] === 'node__icon',
      ),
    ).toBe(false);
  });

  it('draws every element and attribute an icon may hold', async () => {
    const attrs = Object.fromEntries(
      [
        'd',
        'x',
        'y',
        'x1',
        'y1',
        'x2',
        'y2',
        'cx',
        'cy',
        'r',
        'rx',
        'ry',
        'fx',
        'fy',
        'width',
        'height',
        'points',
        'offset',
        'stroke-width',
        'opacity',
        'fill-opacity',
        'stroke-opacity',
        'stop-opacity',
        'stroke-miterlimit',
      ].map((name) => [name, '1']),
    );
    const words = {
      fill: '#3b48cc',
      stroke: 'red',
      'stop-color': 'rgb(1, 2, 3)',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'fill-rule': 'evenodd',
      'clip-rule': 'evenodd',
      gradientUnits: 'userSpaceOnUse',
      spreadMethod: 'pad',
      transform: 'translate(1 1)',
      gradientTransform: 'rotate(90)',
      id: 'icon1-g',
    };
    const tags = [
      'g',
      'defs',
      'path',
      'rect',
      'circle',
      'ellipse',
      'line',
      'polyline',
      'polygon',
      'linearGradient',
      'radialGradient',
      'stop',
    ];
    const data = await withIcons({
      shapes: {
        all: {
          viewBox: '0 0 1 1',
          elements: tags.map((tag) => ({ tag, attrs: { ...attrs, ...words }, children: [] })),
        },
      },
      entities: { 'component:orders-db': 'all' },
    });
    const tree = pageView(createLookup(data), { page: 'overview' });
    const icon = elementsOf(nodeOf(tree, 'component:orders-db')).find(
      (element) => element.attrs['class'] === 'node__icon',
    ) as VElement;
    const inside = elementsOf(icon).slice(1);
    expect(inside.map((element) => element.tag)).toEqual(tags);
    for (const element of inside) expect(element.attrs).toEqual({ ...attrs, ...words });
  });

  it('changes nothing without a pack', async () => {
    const data = await loadData('aws');
    const tree = pageView(createLookup(data), { page: 'overview' });
    expect(elementsOf(tree).some((element) => element.attrs['class'] === 'node__icon')).toBe(false);
  });
});
