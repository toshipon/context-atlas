/**
 * What a view returns: a tree of elements and text. A view never returns markup. Text from a
 * source can only become a text node or the value of an attribute on the lists below, so a name
 * that reads `<script>` is shown as those eight characters, here and in the browser.
 */
export interface VElement {
  readonly tag: string;
  readonly attrs: Readonly<Record<string, string>>;
  readonly children: readonly VNode[];
}
export type VNode = VElement | string;

export type Child = VNode | number | false | null | undefined | readonly Child[];
export type Attrs = Readonly<Record<string, string | number | boolean | undefined>>;

const HTML_TAGS = new Set(
  'a article aside button code dd details div dl dt em figcaption figure footer form h1 h2 h3 h4 header input label li main nav p pre section small span strong summary sup table tbody td textarea th thead tr ul ol'.split(
    ' ',
  ),
);
/**
 * Drawn in the SVG namespace. `a`, `title` and `text` belong to it when inside an `svg`. The
 * shapes and gradients after `circle` are for the icons of a local pack (ADR 0020).
 */
export const SVG_TAGS = new Set(
  'svg g rect path text title defs marker line circle ellipse polyline polygon linearGradient radialGradient stop'.split(
    ' ',
  ),
);

const ATTRIBUTES = new Set(
  'class id href title lang role type name value placeholder rows maxlength readonly disabled checked required for open colspan tabindex autocomplete spellcheck x y x1 y1 x2 y2 cx cy r rx ry width height viewBox d fill stroke stroke-width stroke-dasharray marker-end marker-start text-anchor font-size transform markerWidth markerHeight refX refY orient points fx fy offset stop-color opacity fill-opacity stroke-opacity stop-opacity stroke-miterlimit stroke-linecap stroke-linejoin fill-rule clip-rule gradientUnits spreadMethod gradientTransform'.split(
    ' ',
  ),
);

function isAllowedAttribute(name: string): boolean {
  return ATTRIBUTES.has(name) || /^(?:data|aria)-[a-z][a-z0-9-]*$/.test(name);
}

/**
 * A link may lead to a page of the explorer (`#/...`) or to a file next to it, by a relative
 * path. It may not name a scheme or a host: no colon, no backslash, no leading slash.
 */
export function isSafeHref(href: string): boolean {
  if (href.startsWith('#/')) return !/[\p{Cc}\s]/u.test(href);
  return href !== '' && !/[:\\\p{Cc}\s]/u.test(href) && !href.startsWith('/');
}

function flatten(children: readonly Child[], into: VNode[]): VNode[] {
  for (const child of children) {
    if (child === false || child === null || child === undefined) continue;
    if (typeof child === 'number') into.push(String(child));
    else if (typeof child === 'string') {
      if (child !== '') into.push(child);
    } else if ('tag' in child) into.push(child);
    else flatten(child, into);
  }
  return into;
}

/** Builds an element. Tag and attribute names are the view's own words, and are checked. */
export function h(tag: string, attrs: Attrs = {}, ...children: Child[]): VElement {
  if (!HTML_TAGS.has(tag) && !SVG_TAGS.has(tag)) throw new Error(`Element <${tag}> is not allowed`);
  const kept: Record<string, string> = {};
  for (const [name, value] of Object.entries(attrs)) {
    if (value === undefined || value === false) continue;
    if (!isAllowedAttribute(name)) throw new Error(`Attribute ${name} is not allowed`);
    const text = value === true ? '' : String(value);
    // A link that is not safe is shown as text without a target, never followed.
    if (name === 'href' && !isSafeHref(text)) continue;
    kept[name] = text;
  }
  return { tag, attrs: kept, children: flatten(children, []) };
}

/** Every element of a tree, the root first. */
export function elementsOf(node: VNode): VElement[] {
  if (typeof node === 'string') return [];
  return [node, ...node.children.flatMap(elementsOf)];
}

/** The text of a tree, as a reader would see it run together. */
export function textOf(node: VNode): string {
  return typeof node === 'string' ? node : node.children.map(textOf).join('');
}
