import { describe, expect, it } from 'vitest';
import { elementsOf, h, isSafeHref, textOf } from '../src/index.ts';

describe('view trees', () => {
  it('keeps text as text, whatever it says', () => {
    const hostile = '<script>alert(1)</script><img src=x onerror=alert(1)>';
    const tree = h('p', { title: hostile, 'data-record': hostile }, hostile, ['a', 1, null, false]);
    expect(tree).toEqual({
      tag: 'p',
      attrs: { title: hostile, 'data-record': hostile },
      children: [hostile, 'a', '1'],
    });
    expect(elementsOf(tree).map((element) => element.tag)).toEqual(['p']);
    expect(textOf(tree)).toBe(`${hostile}a1`);
  });

  it('refuses an element or an attribute that is not on its lists', () => {
    expect(() => h('script')).toThrow('not allowed');
    expect(() => h('iframe')).toThrow('not allowed');
    expect(() => h('img')).toThrow('not allowed');
    expect(() => h('style')).toThrow('not allowed');
    expect(() => h('div', { onclick: 'x()' })).toThrow('not allowed');
    expect(() => h('div', { style: 'color:red' })).toThrow('not allowed');
    expect(() => h('a', { src: 'x' })).toThrow('not allowed');
    expect(() => h('div', { 'data-': 'x' })).toThrow('not allowed');
  });

  it('drops attributes that are absent or false and writes true as present', () => {
    expect(
      h('input', { disabled: true, readonly: false, value: undefined, rows: 3 }).attrs,
    ).toEqual({
      disabled: '',
      rows: '3',
    });
  });

  it.each([
    ['#/', true],
    ['#/entity/config%3Ainfra%2Fx', true],
    ['../infra/main.tf', true],
    ['../docs/a%20b.md', true],
    ['docs/readme.md', true],
    ['javascript:alert(1)', false],
    ['JaVaScRiPt:alert(1)', false],
    ['data:text/html,x', false],
    ['https://example.com/', false],
    ['//example.com/x', false],
    ['/etc/passwd', false],
    ['file:///etc/passwd', false],
    ['..\\..\\x', false],
    ['#/entity/x y', false],
    ['java\tscript:alert(1)', false],
    ['', false],
    ['#fragment', true],
  ])('a link to %j is safe: %s', (href, safe) => {
    expect(isSafeHref(href)).toBe(safe);
    expect('href' in h('a', { href }).attrs).toBe(safe);
  });
});
