import { en, type Words } from './en.ts';
import { ja } from './ja.ts';

export type { Words } from './en.ts';

/** The languages the explorer speaks in, in the order the switch lists them. */
export const LANGUAGES = ['en', 'ja'] as const;
export type Language = (typeof LANGUAGES)[number];

const WORDS: Readonly<Record<Language, Words>> = { en, ja };

export function wordsOf(language: Language): Words {
  return WORDS[language];
}

/** The language a tag names (`ja`, `ja-JP`, `en-GB`), if the explorer speaks it. */
export function languageOfTag(tag: string | null | undefined): Language | undefined {
  const primary = (tag ?? '').trim().toLowerCase().split(/[-_]/)[0];
  return LANGUAGES.find((language) => language === primary);
}

/** What the explorer can know about which language a viewer reads. */
export interface LanguageRequest {
  /** Asked for in the address of the page (`?lang=ja`). It wins and is not kept. */
  readonly requested?: string | null | undefined;
  /** Chosen with the switch on an earlier visit, and kept in this browser. */
  readonly kept?: string | null | undefined;
  /** The language the server of the page was started with (`atlas serve --lang`). */
  readonly served?: string | null | undefined;
  /** The browser's languages, most preferred first (`navigator.languages`). */
  readonly preferred?: readonly string[];
}

/**
 * The language to show: the one the address asks for, else the one the viewer chose, else the one
 * the server was started with, else the first of the browser's languages that the explorer speaks,
 * else English.
 */
export function chooseLanguage(request: LanguageRequest): Language {
  return (
    languageOfTag(request.requested) ??
    languageOfTag(request.kept) ??
    languageOfTag(request.served) ??
    (request.preferred ?? []).map(languageOfTag).find((language) => language !== undefined) ??
    'en'
  );
}
