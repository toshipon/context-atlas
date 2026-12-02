import type { CitationJson } from './data.ts';

/**
 * The questions of a page served by `atlas serve` (ADR 0048). What the server answers is read
 * here, once, and refused whole when it does not have the shape it must: nothing of it is
 * shown otherwise. An answer is an inference a model wrote from the lines each sentence cites;
 * the server shows only the sentences its check found in those lines.
 */

/** Where a question is asked: the origin the page was served from. */
export const ASK_PATH = '/api/ask';
/** Where the threads the server keeps are listed, and where one is forgotten (ADR 0052). */
export const THREADS_PATH = '/api/threads';
export const FORGET_PATH = '/api/forget';
/** The header that carries the key of the run. */
export const KEY_HEADER = 'X-Atlas-Key';
/** The longest question the server takes. */
export const MAX_QUESTION = 1000;

/** What the document of a citation is, as its folders, its name and its headings say (ADR 0050). */
export const DOCUMENT_KINDS = ['research', 'requirement', 'design', 'operation'] as const;
export type DocumentKind = (typeof DOCUMENT_KINDS)[number];

/**
 * An example of a question the field shows: what a part does, why a decision was made (its title
 * without its number; `own` when the title is in the words of the page's language) or where a
 * setting is set.
 */
export type ChatExample =
  | { readonly kind: 'does'; readonly name: string }
  | { readonly kind: 'why'; readonly title: string; readonly japanese: boolean }
  | { readonly kind: 'setting'; readonly name: string };

/** A citation of an answer: the lines, and what their document is when it is known. */
export interface AnswerCitation extends CitationJson {
  readonly kind?: DocumentKind;
}

/** A sentence of an answer, with the lines it cites. */
export interface AnswerSentence {
  /** The sentence as it was checked: whole, standing on its own. */
  readonly text: string;
  /** The sentence as a reader is shown it after the one before, its subject said once (ADR 0051). */
  readonly shown?: string;
  readonly citations: readonly AnswerCitation[];
}

/** What the server is doing for a question, step by step, while the reader waits (ADR 0076). */
export const ANSWER_STEPS = ['searching', 'reading', 'asking'] as const;
export type AnswerStep = (typeof ANSWER_STEPS)[number];

/** What an answer that found nothing offers instead: other questions, and documents near it. */
export interface AnswerSuggestions {
  /** False when nothing matched the question, and these are records to start from instead. */
  readonly near: boolean;
  readonly rephrasings: readonly string[];
  readonly documents: readonly { readonly sourceId: string; readonly path: string }[];
  /** For a question of why: where its reason would be written, as the Deep Dive says (ADR 0098). */
  readonly writeIn?: WriteIn;
}

/** The folder of the decision records, and the lines that set what the question names. */
export interface WriteIn {
  readonly decisions?: string;
  readonly lines: readonly string[];
}

/** A kind of source none of which is connected, as the server names it. */
export interface NotConnected {
  readonly name: string;
  readonly holds: string;
  /** The adapter a source of this kind names in the configuration (ADR 0087). */
  readonly adapter: string;
}

/** How many records of a kind the index holds, of a question that asks for every one of them. */
export interface WholeCount {
  readonly kind: WholeKind;
  readonly count: number;
}

export const WHOLE_KINDS = ['proposal', 'conflict', 'unknown', 'decision'] as const;
export type WholeKind = (typeof WHOLE_KINDS)[number];

/** An answer, as the page is given it. */
export interface AnswerJson {
  readonly conversation: string;
  readonly question: string;
  /** False when no record answers the question. */
  readonly found: boolean;
  readonly generatedBy: string;
  readonly sentences: readonly AnswerSentence[];
  /** Sentences the check did not find in the lines they cite. */
  readonly dropped: number;
  /** True when sentences were dropped even after the answer was written again (ADR 0050). */
  readonly partial: boolean;
  /** True when excerpts were sent and no sentence written from them passed (ADR 0051). */
  readonly unverified: boolean;
  /** Why the model gave no answer that could be read, when it did not. */
  readonly failed?: string;
  /** When nothing was found: what else to ask, and where to read (ADR 0076). */
  readonly suggestions?: AnswerSuggestions;
  /** What the question names that nothing the answer cited named, when it was not shown (ADR 0098). */
  readonly offSubject?: readonly string[];
  /** The kinds of source the answer could not consult, as none is connected. */
  readonly notConnected: readonly NotConnected[];
  /** Of a question that asks for every one of a kind of record: how many the records hold. */
  readonly whole?: readonly WholeCount[];
}

/** A question of the conversation, and what became of it. */
export interface ChatTurn {
  readonly question: string;
  /** Absent while it is being answered. */
  readonly answer?: AnswerJson;
  /** While it is being answered: the sentences checked so far, in order (ADR 0052). */
  readonly written?: readonly AnswerSentence[];
  /** True when the server could not be asked or answered with something that is not an answer. */
  readonly unreachable?: boolean;
  /** While it is being answered: what the server said it is doing. */
  readonly step?: AnswerStep;
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);
const isText = (value: unknown, most = 10_000): value is string =>
  typeof value === 'string' && value.length <= most;
const isLine = (value: unknown): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= 1;

const isKind = (value: unknown): value is DocumentKind =>
  DOCUMENT_KINDS.some((kind) => kind === value);

function readCitation(value: unknown): AnswerCitation | undefined {
  if (!isObject(value) || !isObject(value['lines'])) return undefined;
  const { evidenceId, sourceId, path, quote, kind } = value;
  const { start, end } = value['lines'];
  if (!isText(evidenceId, 500) || !isText(sourceId, 500) || !isText(path, 2000)) return undefined;
  if (!isLine(start) || !isLine(end) || end < start) return undefined;
  if (quote !== undefined && !isText(quote, 500)) return undefined;
  if (kind !== undefined && !isKind(kind)) return undefined;
  return {
    evidenceId,
    sourceId,
    path,
    lines: { start, end },
    ...(quote === undefined ? {} : { quote }),
    ...(kind === undefined ? {} : { kind }),
  };
}

function readSentence(value: unknown): AnswerSentence | undefined {
  if (!isObject(value) || !isText(value['text'], 1000) || !Array.isArray(value['citations'])) {
    return undefined;
  }
  const citations = value['citations'].map(readCitation);
  if (citations.length === 0 || citations.some((citation) => citation === undefined)) {
    return undefined;
  }
  const shown = value['shown'];
  if (shown !== undefined && !isText(shown, 1000)) return undefined;
  return {
    text: value['text'],
    ...(shown === undefined ? {} : { shown }),
    citations: citations.filter((c) => c !== undefined),
  };
}

function readSuggestions(value: unknown): AnswerSuggestions | undefined {
  if (!isObject(value)) return undefined;
  const { rephrasings, documents, near } = value;
  if (!Array.isArray(rephrasings) || !Array.isArray(documents)) return undefined;
  if (near !== undefined && typeof near !== 'boolean') return undefined;
  if (rephrasings.length > 10 || !rephrasings.every((text) => isText(text, 1000))) return undefined;
  const read = documents.map((document) =>
    isObject(document) && isText(document['sourceId'], 500) && isText(document['path'], 2000)
      ? { sourceId: document['sourceId'], path: document['path'] }
      : undefined,
  );
  if (read.length > 10 || read.some((document) => document === undefined)) return undefined;
  const writeIn = value['writeIn'] === undefined ? undefined : readWriteIn(value['writeIn']);
  if (value['writeIn'] !== undefined && writeIn === undefined) return undefined;
  return {
    near: near !== false,
    rephrasings,
    documents: read.filter((document) => document !== undefined),
    ...(writeIn === undefined ? {} : { writeIn }),
  };
}

function readWriteIn(value: unknown): WriteIn | undefined {
  if (!isObject(value) || !Array.isArray(value['lines'])) return undefined;
  const { decisions, lines } = value;
  if (decisions !== null && decisions !== undefined && !isText(decisions, 2000)) return undefined;
  if (lines.length > 10 || !lines.every((line) => isText(line, 2000))) return undefined;
  return { ...(typeof decisions === 'string' ? { decisions } : {}), lines };
}

function readNotConnected(value: unknown): readonly NotConnected[] | undefined {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > 10) return undefined;
  const read = value.map((kind) =>
    isObject(kind) &&
    isText(kind['name'], 100) &&
    isText(kind['holds'], 200) &&
    isText(kind['adapter'], 40) &&
    /^[a-z]+$/.test(kind['adapter'])
      ? { name: kind['name'], holds: kind['holds'], adapter: kind['adapter'] }
      : undefined,
  );
  return read.some((kind) => kind === undefined)
    ? undefined
    : read.filter((kind) => kind !== undefined);
}

/** The answer the server sent, or nothing when it is not one. */
export function readAnswer(value: unknown): AnswerJson | undefined {
  if (!isObject(value)) return undefined;
  const { conversation, question, found, sentences, dropped, failed, status, partial, unverified } =
    value;
  const by = isObject(value['generatedBy']) ? value['generatedBy']['id'] : undefined;
  if (status !== 'inference' || !isText(conversation, 64) || !isText(question, MAX_QUESTION)) {
    return undefined;
  }
  if (typeof found !== 'boolean' || !isText(by, 200) || !Array.isArray(sentences)) return undefined;
  if (failed !== undefined && !isText(failed, 100)) return undefined;
  if (partial !== undefined && typeof partial !== 'boolean') return undefined;
  if (unverified !== undefined && typeof unverified !== 'boolean') return undefined;
  const read = sentences.map(readSentence);
  if (read.some((sentence) => sentence === undefined)) return undefined;
  const counts = isObject(dropped) ? Object.values(dropped) : [];
  if (!counts.every((count) => typeof count === 'number' && count >= 0)) return undefined;
  const suggestions =
    value['suggestions'] === undefined ? undefined : readSuggestions(value['suggestions']);
  if (value['suggestions'] !== undefined && suggestions === undefined) return undefined;
  const notConnected = readNotConnected(value['notConnected']);
  if (notConnected === undefined) return undefined;
  const whole = value['whole'] === undefined ? undefined : readWhole(value['whole']);
  if (value['whole'] !== undefined && whole === undefined) return undefined;
  const offSubject = value['offSubject'];
  if (
    offSubject !== undefined &&
    (!Array.isArray(offSubject) ||
      offSubject.length > 10 ||
      !offSubject.every((name) => isText(name, 200)))
  ) {
    return undefined;
  }
  return {
    conversation,
    question,
    found: found && read.length > 0,
    generatedBy: by,
    sentences: read.filter((sentence) => sentence !== undefined),
    dropped: counts.reduce<number>((sum, count) => sum + (count as number), 0),
    partial: partial === true && read.length > 0,
    unverified: unverified === true && read.length === 0,
    ...(failed === undefined ? {} : { failed }),
    ...(suggestions === undefined ? {} : { suggestions }),
    ...(offSubject === undefined || offSubject.length === 0 ? {} : { offSubject: offSubject }),
    notConnected,
    ...(whole === undefined || whole.length === 0 ? {} : { whole }),
  };
}

function readWhole(value: unknown): readonly WholeCount[] | undefined {
  if (!Array.isArray(value) || value.length > WHOLE_KINDS.length) return undefined;
  const read = value.map((item): WholeCount | undefined => {
    if (!isObject(item)) return undefined;
    const { kind, count } = item;
    return WHOLE_KINDS.some((known) => known === kind) &&
      typeof count === 'number' &&
      Number.isInteger(count) &&
      count >= 0
      ? { kind: kind as WholeKind, count }
      : undefined;
  });
  return read.some((item) => item === undefined)
    ? undefined
    : read.filter((item) => item !== undefined);
}

/** A citation of an answer with the number it is shown with, from 1. */
export interface NumberedCitation {
  readonly number: number;
  readonly citation: AnswerCitation;
}

/**
 * The citations of an answer, numbered in the order its sentences first cite them; the same
 * lines cited twice have one number.
 */
export function numberCitations(said: readonly AnswerSentence[]): {
  readonly sentences: readonly { readonly text: string; readonly numbers: readonly number[] }[];
  readonly citations: readonly NumberedCitation[];
} {
  const citations: NumberedCitation[] = [];
  const sentences = said.map((sentence) => ({
    text: sentence.shown ?? sentence.text,
    numbers: sentence.citations.map((citation) => {
      const known = citations.find(
        ({ citation: other }) =>
          other.evidenceId === citation.evidenceId &&
          other.lines.start === citation.lines.start &&
          other.lines.end === citation.lines.end,
      );
      if (known) return known.number;
      citations.push({ number: citations.length + 1, citation });
      return citations.length;
    }),
  }));
  return { sentences, citations };
}

/** A line of what the server sends while it answers (ADR 0052). */
export type AnswerEvent =
  | { readonly kind: 'started'; readonly conversation: string }
  | { readonly kind: 'progress'; readonly step: AnswerStep }
  | { readonly kind: 'written'; readonly sentence: AnswerSentence }
  | { readonly kind: 'answered'; readonly answer: AnswerJson };

/** A line the server sent, or nothing when it is none of those. */
export function readAnswerEvent(value: unknown): AnswerEvent | undefined {
  if (!isObject(value)) return undefined;
  switch (value['type']) {
    case 'start':
      return isText(value['conversation'], 64) && value['conversation'] !== ''
        ? { kind: 'started', conversation: value['conversation'] }
        : undefined;
    case 'progress': {
      const step = ANSWER_STEPS.find((known) => known === value['step']);
      return step && { kind: 'progress', step };
    }
    case 'sentence': {
      const sentence = readSentence(value['sentence']);
      return sentence && { kind: 'written', sentence };
    }
    case 'answer': {
      const answer = readAnswer(value);
      return answer && { kind: 'answered', answer };
    }
    default:
      return undefined;
  }
}

/** The threads the server keeps, as it lists them; nothing when the list is not one. */
export function readKeptThreads(
  value: unknown,
):
  | readonly { readonly conversation: string; readonly answers: readonly AnswerJson[] }[]
  | undefined {
  if (!isObject(value) || !Array.isArray(value['threads'])) return undefined;
  const threads = [];
  for (const thread of value['threads']) {
    if (
      !isObject(thread) ||
      !isText(thread['conversation'], 64) ||
      !Array.isArray(thread['answers'])
    ) {
      return undefined;
    }
    const answers = thread['answers'].map(readAnswer);
    if (answers.some((answer) => answer === undefined)) return undefined;
    threads.push({
      conversation: thread['conversation'],
      answers: answers.filter((answer) => answer !== undefined),
    });
  }
  return threads;
}
