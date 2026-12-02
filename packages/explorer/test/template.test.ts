import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { beforeAll, describe, expect, it } from 'vitest';
import { buildExplorerTemplate } from '../build/template.ts';
import { CARRIED_PAGE } from '../build/write.ts';
import { DATA_PLACEHOLDER, injectData, type ExplorerData } from '../src/index.ts';
import { loadData } from './golden.ts';

let template: string;
let data: ExplorerData;
beforeAll(async () => {
  template = await buildExplorerTemplate();
  data = await loadData('aws');
});

const between = (text: string, open: string, close: string): string => {
  const start = text.indexOf(open) + open.length;
  return text.slice(start, text.indexOf(close, start));
};
const hashOf = (text: string): string =>
  `'sha256-${createHash('sha256').update(text, 'utf8').digest('base64')}'`;

describe('the explorer page', () => {
  it('is one file with one script, one style sheet and one place for the data', async () => {
    expect(template.startsWith('<!doctype html>')).toBe(true);
    expect(template.match(/<script\b/g)).toHaveLength(2);
    expect(template.match(/<style\b/g)).toHaveLength(1);
    expect(template.split(DATA_PLACEHOLDER)).toHaveLength(2);
    expect(template).not.toMatch(/<link\b|<img\b|<iframe\b|\bsrc=|@import|url\((?!#)/);
    expect(await buildExplorerTemplate()).toBe(template);
  });

  it('is the page the command line carries', async () => {
    // The command line embeds a copy that is kept in Git. Run `pnpm explorer:build` after a
    // change to the explorer, and commit the file it writes.
    expect(await readFile(CARRIED_PAGE, 'utf8')).toBe(template);
  });

  it('allows its own script and style by hash, and nothing else', () => {
    const policy = between(template, 'http-equiv="Content-Security-Policy" content="', '">');
    const script = between(template, '<script>', '</script>');
    const style = between(template, '<style>', '</style>');
    expect(policy.split('; ')).toEqual([
      "default-src 'none'",
      `script-src ${hashOf(script)}`,
      `style-src ${hashOf(style)}`,
      "base-uri 'none'",
      "form-action 'none'",
    ]);
    expect(policy).not.toMatch(/unsafe|https?:|\*|data:|connect-src|img-src/);
  });

  it('has no code that could ask the network for anything but the server it was served from', () => {
    const script = between(template, '<script>', '</script>');
    expect(script.length).toBeGreaterThan(10_000);
    // One place that asks: the origin a page served by `atlas serve` came from, at five paths
    // (ADR 0048, 0052, 0073): a question, the list of the threads, the word to forget one, the
    // stream of what the server does and the data of a new page. The page of a file has no
    // policy for it, so nothing can be sent. A page of one of several projects asks the same
    // paths under the path of its project (ADR 0083), and its policy still allows only its origin.
    expect(script.split('fetch(')).toHaveLength(2);
    expect(script).toContain('return fetch((projects?.base ?? "") + path, {');
    expect(script).toContain('const ASK_PATH = "/api/ask";');
    expect(script).toContain('const THREADS_PATH = "/api/threads";');
    expect(script).toContain('const FORGET_PATH = "/api/forget";');
    expect(script).toContain('const EVENTS_PATH = "/api/events";');
    expect(script).toContain('const DATA_PATH = "/api/data";');
    expect(script.match(/toServer\(\w+/g)?.sort()).toEqual([
      'toServer(ASK_PATH',
      'toServer(DATA_PATH',
      'toServer(EVENTS_PATH',
      'toServer(FORGET_PATH',
      'toServer(THREADS_PATH',
    ]);
    for (const api of [
      'XMLHttpRequest',
      'WebSocket',
      'EventSource',
      'sendBeacon',
      'importScripts',
      'import(',
      'new Image',
      'serviceWorker',
      'innerHTML',
      'outerHTML',
      'insertAdjacentHTML',
      'document.write',
      'eval(',
      'new Function',
    ]) {
      expect(script.includes(api), api).toBe(false);
    }
  });

  it('takes nothing from the packages that build an index', () => {
    const script = between(template, '<script>', '</script>');
    expect(script).not.toMatch(/zod|retrieveContext|runIndexPipeline|buildGraph/);
  });
});

describe('putting a data document into the page', () => {
  it('replaces the placeholder with JSON that reads back as the document', () => {
    const page = injectData(template, data);
    expect(page).not.toContain(DATA_PLACEHOLDER);
    const block = between(page, '<script type="application/json" id="atlas-data">', '</script>');
    expect(JSON.parse(block)).toEqual(data);
    // The policy and the script are those of the page without data.
    expect(between(page, '<script>', '</script>')).toBe(between(template, '<script>', '</script>'));
  });

  it('cannot be ended early or turned into markup by what the document holds', () => {
    const hostile = '</script><script>window.pwned=1</script><!-- & \u2028 $& $1 $`';
    const attacked: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        entities: data.index.entities.map((entity) => ({
          ...entity,
          name: hostile,
          id: entity.id,
        })),
      },
      answeringRules: [hostile, DATA_PLACEHOLDER],
    };
    const page = injectData(template, attacked);
    const block = between(page, '<script type="application/json" id="atlas-data">', '</script>');
    expect(block).not.toMatch(/[<>&\u2028\u2029]/);
    expect(JSON.parse(block)).toEqual(attacked);
    expect(page.match(/<script\b/g)).toHaveLength(2);
    expect(page.match(/<\/script>/g)).toHaveLength(2);
    expect(page).not.toContain('window.pwned=1</script>');
  });

  it('refuses a page without exactly one place for the data', () => {
    expect(() => injectData('<html></html>', data)).toThrow('placeholder');
    expect(() => injectData(`${template}${DATA_PLACEHOLDER}`, data)).toThrow('placeholder');
  });
});
