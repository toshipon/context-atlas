import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { build } from 'rolldown';
import { DATA_PLACEHOLDER } from '../src/document.ts';

const CLIENT = fileURLToPath(new URL('../client/main.ts', import.meta.url));
const STYLE = fileURLToPath(new URL('../client/style.css', import.meta.url));

const sha256 = (text: string): string =>
  `'sha256-${createHash('sha256').update(text, 'utf8').digest('base64')}'`;

/** Text that can stand inside its element: it must not hold the element's own end tag. */
function inline(text: string, tag: 'script' | 'style'): string {
  if (text.toLowerCase().includes(`</${tag}`) || text.includes('<!--')) {
    throw new Error(`The ${tag} of the explorer holds text that would end its element`);
  }
  return text;
}

/**
 * The explorer as one HTML page without data: the client bundled into one script, the style
 * sheet, and a content security policy that allows exactly those two and nothing else. No
 * request can leave the page: there is no source it may load from and none it may connect to.
 *
 * The data document goes where `DATA_PLACEHOLDER` stands (`injectData`). The block that holds it
 * is JSON, not a script, so the policy needs no hash for it and the page is built once for any
 * data.
 */
export async function buildExplorerTemplate(): Promise<string> {
  const bundle = await build({
    input: CLIENT,
    write: false,
    logLevel: 'silent',
    output: { format: 'iife', minify: false, comments: false },
  });
  const [chunk, ...others] = bundle.output;
  if (others.length > 0) throw new Error('The explorer client did not bundle into one file');
  const script = inline(chunk.code, 'script');
  const style = inline(await readFile(STYLE, 'utf8'), 'style');
  const policy = [
    "default-src 'none'",
    `script-src ${sha256(script)}`,
    `style-src ${sha256(style)}`,
    "base-uri 'none'",
    "form-action 'none'",
  ].join('; ');

  const page = [
    '<!doctype html>',
    '<html lang="en">',
    '<head>',
    '<meta charset="utf-8">',
    `<meta http-equiv="Content-Security-Policy" content="${policy}">`,
    '<meta name="referrer" content="no-referrer">',
    '<meta name="viewport" content="width=device-width, initial-scale=1">',
    '<title>Context Atlas</title>',
    `<style>${style}</style>`,
    '</head>',
    '<body>',
    '<div id="app"><p>This page shows an index with a script that is part of this file. It loads nothing from the network.</p></div>',
    `<script type="application/json" id="atlas-data">${DATA_PLACEHOLDER}</script>`,
    `<script>${script}</script>`,
    '</body>',
    '</html>',
    '',
  ].join('\n');
  if (page.split(DATA_PLACEHOLDER).length !== 2) {
    throw new Error('The explorer page must hold the data placeholder exactly once');
  }
  return page;
}
