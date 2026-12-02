import { languageOfTag, type Language } from '../src/i18n/index.ts';

/**
 * Where the language a viewer chose is kept: the storage of this browser, under one name for
 * every explorer file and, on a server of several projects, under a name of the project too, so
 * that each project opens in the language it was last read in (the interviews of 2026-11-30:
 * `/p/<id>/` without `?lang=ja` opened in English). A language asked for in the address is kept
 * as a choice made with the switch is. It holds two letters. A browser that refuses storage keeps
 * the choice for as long as the page is open, and the next page follows the browser's language
 * again.
 */
const KEY = 'context-atlas:language';

/** The storage the choice is kept in: the browser's, or another in a test. */
interface Kept {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

function storage(): Kept {
  const store = (globalThis as { localStorage?: Kept }).localStorage;
  if (store === undefined) throw new Error('no storage');
  return store;
}

const keyOf = (project: string): string => `${KEY}:${project}`;

/** The language kept for a project, else the one kept for every explorer file. */
export function keptLanguage(project?: string, kept: () => Kept = storage): Language | undefined {
  try {
    const store = kept();
    return (
      (project === undefined ? undefined : languageOfTag(store.getItem(keyOf(project)))) ??
      languageOfTag(store.getItem(KEY))
    );
  } catch {
    return undefined;
  }
}

/** Keeps a language for a project and for every explorer file. */
export function keepLanguage(
  language: Language,
  project?: string,
  kept: () => Kept = storage,
): void {
  try {
    const store = kept();
    store.setItem(KEY, language);
    if (project !== undefined) store.setItem(keyOf(project), language);
  } catch {
    // Refused or full: the choice lasts as long as the page.
  }
}
