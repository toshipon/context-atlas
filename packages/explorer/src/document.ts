/**
 * Where the data document goes in the built page. The page is built once; whoever has a data
 * document puts it here, and that is all there is to writing an explorer file.
 */
export const DATA_PLACEHOLDER = '"__CONTEXT_ATLAS_DATA__"';

/**
 * JSON that can stand inside a `script` element: `<`, `>`, `&` and the two Unicode line
 * separators are written as `\u` escapes, so the text can neither end the element nor start a
 * comment in it. A JSON reader turns the escapes back into the same characters.
 */
export function jsonForHtml(value: unknown): string {
  return JSON.stringify(value).replaceAll(
    /[<>&\u2028\u2029]/g,
    (character) => `\\u${character.charCodeAt(0).toString(16).padStart(4, '0')}`,
  );
}

/**
 * Puts a data document into the built page. The page must hold the placeholder exactly once.
 * The document is whatever `ExplorerData` describes; it is only serialized here.
 */
export function injectData(template: string, data: object): string {
  const parts = template.split(DATA_PLACEHOLDER);
  if (parts.length !== 2)
    throw new Error('The explorer page does not hold the data placeholder once');
  return parts.join(jsonForHtml(data));
}
