import { PART_OF, type EntityRecord } from './data.ts';
import type { Lookup } from './lookup.ts';
import { foldWidth } from './width.ts';

export interface SearchRequest {
  readonly query: string;
  /** 1 to 100; 10 when absent. */
  readonly limit?: number;
  /** Only entities of these types. */
  readonly types?: readonly string[];
}

export type SearchField = 'id' | 'name' | 'configPath' | 'description' | 'claim' | 'part';

/** How a word of the index answered a term: the same word, a word it begins, a word that answers it, its stem. */
export type MatchKind = 'same' | 'prefix' | 'related' | 'stem';

/** Where a term of the query was found best. */
export interface SearchWhy {
  readonly term: string;
  readonly field: SearchField;
  readonly word: string;
  readonly match: MatchKind;
}

export interface SearchHit {
  readonly entity: EntityRecord;
  /** Comparable within one search only. */
  readonly score: number;
  /** Where the terms were found, so that a reader can judge the hit. */
  readonly matched: readonly SearchField[];
  /** Claims about the entity whose statement matched, at most three. */
  readonly claimIds: readonly string[];
  /** Claims about the parts of the entity whose statement matched, at most three. */
  readonly partClaimIds: readonly string[];
  /** For each term that was found, where it was found best. */
  readonly why: readonly SearchWhy[];
}

/** What `atlas search --json` reports, with whole entities in place of its summaries. */
export interface SearchOutcome {
  readonly query: string;
  /** The words searched for, after removing those that carry no meaning. */
  readonly terms: readonly string[];
  readonly hits: readonly SearchHit[];
  /** Entities that matched, before the limit. */
  readonly total: number;
}

// How much a match in each field says about what the entity is. What a part of an entity says
// says less about the whole than what is said of the whole.
const FIELD_WEIGHT: Readonly<Record<SearchField, number>> = {
  name: 5,
  id: 4,
  configPath: 4,
  description: 2,
  claim: 1.5,
  part: 0.5,
};
const FIELD_ORDER: readonly SearchField[] = [
  'id',
  'name',
  'configPath',
  'description',
  'claim',
  'part',
];

/**
 * Words that answer each other, in groups; every word of a group answers every other. The
 * groups are those `atlas search` spells out (ADR 0023).
 */
const RELATED_GROUPS: readonly (readonly string[])[] = [
  ['enable', 'disable', '有効', '無効'],
  ['enabled', 'disabled'],
  ['allow', 'deny', '許可', '拒否'],
  ['prod', 'production', '本番'],
  ['stg', 'staging'],
  ['dev', 'development', '開発'],
];
/** How a word of a group is written as a word of the index: a phrase is one word without its spaces. */
const conceptWord = (word: string): string => word.replaceAll(' ', '');

interface Phrase {
  /** The words it is written in: one, for a script without spaces. */
  readonly words: readonly string[];
  /** The word it stands for. */
  readonly concept: string;
}

/**
 * The words search reads with: the groups above and those of the data document
 * (`searchVocabulary`, ADR 0074), which name the words of the field that answer each other across
 * two languages and the names a service goes by. The explorer knows none of them itself.
 */
interface Vocabulary {
  readonly related: ReadonlyMap<string, ReadonlySet<string>>;
  /** Longest first, so that サービスバス is found before サービス. */
  readonly phrases: readonly Phrase[];
  readonly isPhrase: ReadonlySet<string>;
}

const vocabularies = new WeakMap<object, Vocabulary>();

function vocabularyOf(groups: readonly (readonly string[])[]): Vocabulary {
  const known = vocabularies.get(groups);
  if (known) return known;
  const related = new Map<string, Set<string>>();
  for (const group of [...RELATED_GROUPS, ...groups]) {
    for (const written of group) {
      const word = conceptWord(written);
      const others = related.get(word) ?? new Set<string>();
      for (const other of group) if (conceptWord(other) !== word) others.add(conceptWord(other));
      related.set(word, others);
    }
  }
  const seen = new Set<string>();
  const found: Phrase[] = [];
  for (const group of groups) {
    for (const word of group) {
      const parts = word.split(' ').filter((part) => part !== '');
      const characters = Array.from(word);
      const long = unspaced(characters[0] ?? '') && characters.length > 2;
      if (seen.has(word) || (parts.length < 2 && !long)) continue;
      seen.add(word);
      found.push({ words: parts, concept: conceptWord(word) });
    }
  }
  const phrases = found
    .map((phrase, position) => ({ phrase, position }))
    .sort(
      (a, b) =>
        b.phrase.words.join(' ').length - a.phrase.words.join(' ').length ||
        (a.phrase.concept < b.phrase.concept ? -1 : a.phrase.concept > b.phrase.concept ? 1 : 0) ||
        a.position - b.position,
    )
    .map(({ phrase }) => phrase);
  const vocabulary = {
    related,
    phrases,
    isPhrase: new Set(phrases.map((phrase) => phrase.concept)),
  };
  vocabularies.set(groups, vocabulary);
  return vocabulary;
}

/** No groups of a data document: one written before there were any. */
const NO_GROUPS: readonly (readonly string[])[] = [];

// Words of a question that say nothing about its subject.
const STOPWORDS = new Set(
  'a an the is are was were be been of in on to for and or what why how does do did which who when where it its this that by with as at from about into has have had not i we you they our there can should would will if than then so'.split(
    ' ',
  ),
);

/**
 * Words of Japanese a query says of anything it asks about, taken out before it is read
 * (ADR 0152), as `atlas search` takes them out.
 */
const GENERIC_WORDS = ['の扱い', 'の扱', '扱い', 'について', 'の方法', 'の仕組み', 'とは'];

/** A query without its generic words of Japanese; a query of nothing else as it is. */
function withoutGenericWords(query: string): string {
  const out = GENERIC_WORDS.reduce((text, word) => text.split(word).join(' '), query);
  return out.trim() === '' ? query : out;
}

/**
 * How much a hit counts that is a part of a document, a test, a script or a log, below a
 * decision, a setting and a document (ADR 0152).
 */
const LESSER_KIND = 0.1;
const LESSER_PATH =
  /(_test\.go|\.(test|spec|e2e)\.[cm]?[jt]sx?|_test\.py|\.(sh|bash|ps1|log))$|(^|\/)(test|tests|__tests__|testdata|scripts|([^/]*-)?evidence)\//i;

/** How much a hit of an entity counts for its kind, for a reader choosing from them. */
function kindWeight(entity: { readonly id: string; readonly type: string }): number {
  if (entity.type === 'sections:section') return LESSER_KIND;
  if (entity.id.startsWith('file:') && LESSER_PATH.test(entity.id.slice('file:'.length))) {
    return LESSER_KIND;
  }
  return 1;
}

const MAX_QUERY_LENGTH = 200;
const DEFAULT_LIMIT = 10;
const MAX_LIMIT = 100;
const MAX_CLAIMS_PER_HIT = 3;
/** A term shorter than this is matched whole, not as the start of a longer word. */
const MIN_PREFIX_LENGTH = 3;
/** A word shorter than this is not taken as the stem of a longer term. */
const MIN_STEM_LENGTH = 4;
/** A hit whose score is below this share of the best score of its search is left out. */
const WEAK_HIT = 0.1;

/**
 * Whether a character belongs to a script that is written without spaces between its words:
 * kana, and the ideographs of Chinese and Japanese. The ranges are those `atlas search` spells
 * out.
 */
function unspaced(character: string): boolean {
  const point = character.codePointAt(0) ?? 0;
  return (
    (point >= 0x3005 && point <= 0x3007) ||
    (point >= 0x3040 && point <= 0x30ff) ||
    (point >= 0x31f0 && point <= 0x31ff) ||
    (point >= 0x3400 && point <= 0x4dbf) ||
    (point >= 0x4e00 && point <= 0x9fff) ||
    (point >= 0xf900 && point <= 0xfaff) ||
    (point >= 0xff66 && point <= 0xff9f) ||
    (point >= 0x20000 && point <= 0x2fa1f)
  );
}

/** A stretch of a run of letters and digits: written with spaces between its words, or without. */
interface Piece {
  readonly text: string;
  readonly unspaced: boolean;
}

function piecesOf(lower: string): Piece[] {
  const out: Piece[] = [];
  for (const run of lower.match(/[\p{L}\p{N}]+/gu) ?? []) {
    const characters = Array.from(run);
    for (let start = 0; start < characters.length;) {
      const first = characters[start] ?? '';
      let end = start + 1;
      while (end < characters.length && unspaced(characters[end] ?? '') === unspaced(first)) end++;
      out.push({ text: characters.slice(start, end).join(''), unspaced: unspaced(first) });
      start = end;
    }
  }
  return out;
}

/** The words of one piece: itself, or every pair of neighbouring characters. */
function wordsOf(piece: Piece): string[] {
  const characters = Array.from(piece.text);
  if (!piece.unspaced || characters.length === 1) return [piece.text];
  const words: string[] = [];
  for (let at = 0; at + 1 < characters.length; at++)
    words.push(characters.slice(at, at + 2).join(''));
  return words;
}

/** The phrase written in spaced pieces from a position, if one is. */
function phraseAt(
  phrases: readonly Phrase[],
  pieces: readonly Piece[],
  at: number,
): Phrase | undefined {
  return phrases.find(
    (phrase) =>
      phrase.words.length >= 2 &&
      at + phrase.words.length <= pieces.length &&
      phrase.words.every((word, offset) => {
        const piece = pieces[at + offset];
        return piece !== undefined && !piece.unspaced && piece.text === word;
      }),
  );
}

/** The words of the phrases a text holds, in the order they are found. */
function concepts(phrases: readonly Phrase[], pieces: readonly Piece[]): string[] {
  const out: string[] = [];
  pieces.forEach((piece, at) => {
    if (piece.unspaced) {
      for (const phrase of phrases) {
        const [only] = phrase.words;
        if (phrase.words.length === 1 && only !== undefined && piece.text.includes(only))
          out.push(phrase.concept);
      }
    } else {
      const found = phraseAt(phrases, pieces, at);
      if (found) out.push(found.concept);
    }
  });
  return out;
}

const JOINED = /[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)+/gu;

/**
 * The words of a text, in lower case. A run of letters and digits is a word:
 * `backup_retention_period` is three. Where such a run is written in a script without spaces,
 * every pair of neighbouring characters is a word, and a single such character is one by
 * itself. Words joined by hyphens are one more word, after the others, and so is each phrase of
 * the vocabulary the text holds. Full-width letters and half-width kana are read in their usual
 * forms first (`foldWidth`).
 */
function tokenize(text: string, phrases: readonly Phrase[]): string[] {
  const lower = foldWidth(text).toLowerCase();
  const pieces = piecesOf(lower);
  return [...pieces.flatMap(wordsOf), ...(lower.match(JOINED) ?? []), ...concepts(phrases, pieces)];
}

/**
 * The words of a query as `tokenize` reads them, and after them the phrases of the vocabulary it
 * holds, in the order they are written: in a stretch without spaces, the longest that starts
 * first. A word of a phrase belongs to it (`owners`) and counts for an entity only where the
 * phrase does. A word that is also written outside a phrase belongs to none.
 */
function queryTerms(text: string, phrases: readonly Phrase[]): [string[], Map<string, string>] {
  const lower = foldWidth(text).toLowerCase();
  const pieces = piecesOf(lower);
  const words: string[] = [];
  const found: string[] = [];
  const owned = new Map<string, string>();
  const free = new Set<string>();
  for (let at = 0; at < pieces.length;) {
    const piece = pieces[at];
    if (piece === undefined) break;
    if (!piece.unspaced) {
      const matched = phraseAt(phrases, pieces, at);
      if (matched) {
        found.push(matched.concept);
        for (const word of matched.words) {
          words.push(word);
          owned.set(word, matched.concept);
        }
        at += matched.words.length;
        continue;
      }
      words.push(piece.text);
      free.add(piece.text);
      at++;
      continue;
    }
    const characters = Array.from(piece.text);
    const cover: string[] = characters.map(() => '');
    for (let i = 0; i < characters.length;) {
      const matched = phrases.find((phrase) => {
        const [only] = phrase.words;
        if (phrase.words.length !== 1 || only === undefined) return false;
        const length = Array.from(only).length;
        return i + length <= characters.length && characters.slice(i, i + length).join('') === only;
      });
      if (matched) {
        found.push(matched.concept);
        const length = Array.from(matched.words[0] ?? '').length;
        for (let k = i; k < i + length; k++) cover[k] = matched.concept;
        i += length;
      } else {
        i++;
      }
    }
    wordsOf(piece).forEach((word, start) => {
      words.push(word);
      // A pair of characters belongs to a phrase when both are of it.
      const of = cover[start] ?? '';
      if (characters.length > 1 && of !== '' && of === cover[start + 1]) owned.set(word, of);
      else free.add(word);
    });
    at++;
  }
  for (const word of lower.match(JOINED) ?? []) {
    words.push(word);
    free.add(word);
  }
  for (const word of free) owned.delete(word);
  return [[...words, ...found], owned];
}

/**
 * The types an entity is of, as the vocabulary names them: its type when a domain gave it one
 * (`<domain>:<type>`), and the type its name begins with when no domain knows it
 * (`<type>.<label>`).
 */
function typeWords(entity: EntityRecord): string[] {
  const out: string[] = [];
  if (entity.type.includes(':')) out.push(entity.type.toLowerCase());
  if (entity.type === 'resource') {
    let name = entity.name.toLowerCase();
    if (name.startsWith('data.')) name = name.slice('data.'.length);
    const at = name.indexOf('.');
    if (at > 0 && name.slice(0, at).includes('_')) out.push(name.slice(0, at));
  }
  return out;
}

/** How well a word of the index answers a term of the query, and how: 1 for the same word. */
function closeness(
  vocabulary: Vocabulary,
  term: string,
  word: string,
): [number, MatchKind | undefined] {
  if (word === term) return [1, 'same'];
  if (term.length >= MIN_PREFIX_LENGTH && word.startsWith(term)) return [0.7, 'prefix'];
  if (vocabulary.related.get(term)?.has(word) === true) return [0.6, 'related'];
  // A phrase has no stem: service is not a stem of servicebus.
  if (word.length >= MIN_STEM_LENGTH && term.startsWith(word) && !vocabulary.isPhrase.has(term)) {
    return [0.5, 'stem'];
  }
  return [0, undefined];
}

/** How well the best word answers the term, the first such word and how. */
function bestIn(
  vocabulary: Vocabulary,
  term: string,
  words: ReadonlySet<string>,
): [number, string, MatchKind] {
  let best: [number, string, MatchKind] = [0, '', 'same'];
  for (const word of words) {
    const [quality, kind] = closeness(vocabulary, term, word);
    if (quality > best[0] && kind !== undefined) {
      best = [quality, word, kind];
      if (quality === 1) break;
    }
  }
  return best;
}

/**
 * Search over what the document holds about entities: IDs, names, descriptions, configuration
 * paths and the statements of claims about them. The ranking is the one `atlas search` uses;
 * `tests/integration/explorer-conformance.test.ts` holds the two together.
 */
export function searchEntities(lookup: Lookup, request: SearchRequest): SearchOutcome {
  const query = request.query.trim().slice(0, MAX_QUERY_LENGTH);
  const limit = Math.min(Math.max(Math.trunc(request.limit ?? DEFAULT_LIMIT), 1), MAX_LIMIT);
  const { types } = request;
  const vocabulary = vocabularyOf(lookup.data.searchVocabulary ?? NO_GROUPS);
  const { phrases } = vocabulary;
  const [queryWords, owners] = queryTerms(withoutGenericWords(query), phrases);
  const terms = [...new Set(queryWords.filter((word) => !STOPWORDS.has(word)))];

  const indexed = lookup.data.index.entities
    .filter((entity) => !types || types.includes(entity.type))
    .map((entity) => {
      const words = {
        id: new Set(tokenize(entity.id, phrases)),
        name: new Set([...tokenize(entity.name, phrases), ...typeWords(entity)]),
        configPath: new Set(tokenize(entity.configPath ?? '', phrases)),
        description: new Set(tokenize(entity.description, phrases)),
      };
      const claimsOf = (id: string) =>
        lookup.claimsAbout(id).map((claim) => ({
          id: claim.id,
          words: new Set(tokenize(claim.statement, phrases)),
        }));
      const claims = claimsOf(entity.id);
      const parts = lookup
        .relationshipsOf(entity.id)
        .filter((edge) => edge.type === PART_OF && edge.to === entity.id)
        .flatMap((edge) => claimsOf(edge.from));
      return {
        entity,
        words,
        claims,
        parts,
        // What the parts say is not counted for how rare a term is.
        allWords: new Set([
          ...Object.values(words).flatMap((set) => [...set]),
          ...claims.flatMap((claim) => [...claim.words]),
        ]),
      };
    });

  // A term that most entities contain tells them apart less than one that few contain.
  const rarity = new Map(
    terms.map((term) => {
      const containing = indexed.filter(
        (entry) => bestIn(vocabulary, term, entry.allWords)[0] > 0,
      ).length;
      return [term, Math.log(1 + indexed.length / (1 + containing))];
    }),
  );

  const exact = query.toLowerCase();
  const hits: SearchHit[] = [];
  // The score of each hit before an exact name is added to it.
  const bases: number[] = [];
  // The hits of the kind a term names.
  const named = new Set<string>();
  for (const entry of indexed) {
    const matched = new Set<SearchField>();
    const claimIds: string[] = [];
    const partClaimIds: string[] = [];
    const why: SearchWhy[] = [];
    let score = 0;
    let termsFound = 0;

    // The phrases of the query this entity answers: a word of a phrase counts only where the
    // phrase does.
    const answers = new Set<string>();
    for (const term of terms) {
      if (!vocabulary.isPhrase.has(term)) continue;
      const sets = [
        ...Object.values(entry.words),
        ...entry.claims.map((claim) => claim.words),
        ...entry.parts.map((claim) => claim.words),
      ];
      if (sets.some((words) => bestIn(vocabulary, term, words)[0] > 0)) answers.add(term);
    }
    const bests = terms.map(() => 0);
    const reasons: (SearchWhy | undefined)[] = terms.map(() => undefined);
    terms.forEach((term, position) => {
      const owner = owners.get(term);
      if (owner !== undefined && !answers.has(owner)) return;
      let best = 0;
      let reason: SearchWhy | undefined;
      const consider = (field: SearchField, quality: number, word: string, match: MatchKind) => {
        matched.add(field);
        const weighted = quality * FIELD_WEIGHT[field];
        if (weighted > best) {
          best = weighted;
          reason = { term, field, word, match };
        }
      };
      for (const field of ['id', 'name', 'configPath', 'description'] as const) {
        const [quality, word, match] = bestIn(vocabulary, term, entry.words[field]);
        if (quality > 0) consider(field, quality, word, match);
      }
      for (const [field, claims, ids] of [
        ['claim', entry.claims, claimIds],
        ['part', entry.parts, partClaimIds],
      ] as const) {
        for (const claim of claims) {
          const [quality, word, match] = bestIn(vocabulary, term, claim.words);
          if (quality === 0) continue;
          consider(field, quality, word, match);
          if (!ids.includes(claim.id) && ids.length < MAX_CLAIMS_PER_HIT) ids.push(claim.id);
        }
      }
      bests[position] = best;
      reasons[position] = reason;
    });
    const wordsFound = new Set<string>();
    terms.forEach((term, position) => {
      const owner = owners.get(term);
      if (owner !== undefined && (bests[position] ?? 0) > 0) wordsFound.add(owner);
    });
    terms.forEach((term, position) => {
      const best = bests[position] ?? 0;
      const reason = reasons[position];
      if (best > 0 && reason) why.push(reason);
      const owner = owners.get(term);
      if (owner !== undefined) {
        // A word of a phrase is scored with the phrase. It is found when it was, or, when none
        // of the words of the phrase was, when the phrase was.
        if (best > 0 || (answers.has(owner) && !wordsFound.has(owner))) termsFound += 1;
        return;
      }
      let contribution = best * (rarity.get(term) ?? 0);
      if (answers.has(term)) {
        // A phrase counts once: as well as its words answered it, or as well as it did.
        let ofWords = 0;
        terms.forEach((other, at) => {
          if (owners.get(other) === term) ofWords += (bests[at] ?? 0) * (rarity.get(other) ?? 0);
        });
        contribution = Math.max(contribution, ofWords);
      }
      if (best > 0) termsFound += 1;
      score += contribution;
    });
    if (termsFound === 0) continue;

    // An entity that answers every term outranks one that answers a part of the query well.
    score *= termsFound / terms.length;
    score *= kindWeight(entry.entity);
    bases.push(score);
    const { id, name } = entry.entity;
    if (id.toLowerCase() === exact || name.toLowerCase() === exact) score += 1000;
    // Of hits that count the same, what is of the kind a term names comes before what only names
    // it, such as a setting that holds its ID (the seventh interviews).
    const kinds = new Set(typeWords(entry.entity));
    if (terms.some((term) => bestIn(vocabulary, term, kinds)[0] > 0)) named.add(entry.entity.id);
    hits.push({
      entity: entry.entity,
      score: Math.round(score * 1000) / 1000,
      matched: FIELD_ORDER.filter((field) => matched.has(field)),
      claimIds,
      partClaimIds,
      why,
    });
  }

  // A hit far below the best is left out: it matched a word of the query, not what the query
  // asks for (ADR 0074). Compare the printed millesimal scores: Math.log vs jsmath.Log can
  // differ by 1 ULP across architectures (ADR 0010), which otherwise drops a hit that sits
  // exactly on the weak-share boundary.
  const top = bases.reduce((best, base) => Math.max(best, base), 0);
  const threshold = Math.round(top * WEAK_HIT * 1000);
  const kept = hits.filter((_, position) => Math.round((bases[position] ?? 0) * 1000) >= threshold);

  kept.sort(
    (a, b) =>
      b.score - a.score ||
      Number(named.has(b.entity.id)) - Number(named.has(a.entity.id)) ||
      (a.entity.id < b.entity.id ? -1 : 1),
  );
  return { query, terms, hits: kept.slice(0, limit), total: kept.length };
}
