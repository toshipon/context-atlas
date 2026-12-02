import type { VNode } from '../src/vnode.ts';

const SVG = 'http://www.w3.org/2000/svg';

/**
 * Turns a view tree into nodes of the page. Text becomes a text node and nothing else; no
 * string is ever parsed as markup here.
 */
export function mount(node: VNode, inSvg = false): Node {
  if (typeof node === 'string') return document.createTextNode(node);
  const svg = inSvg || node.tag === 'svg';
  const element = svg ? document.createElementNS(SVG, node.tag) : document.createElement(node.tag);
  for (const [name, value] of Object.entries(node.attrs)) element.setAttribute(name, value);
  for (const child of node.children) element.append(mount(child, svg));
  return element;
}
