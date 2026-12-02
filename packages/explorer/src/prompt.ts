import type { AtlasContext } from './context.ts';
import type { GapKind } from './data.ts';
import { en, type Words } from './i18n/en.ts';

/**
 * The two lines that enclose everything a prompt takes from indexed sources. Neither can occur
 * between them: the data is JSON in which `<` and `>` are written as escapes.
 */
export const DATA_OPEN = '<<<ATLAS-DATA';
export const DATA_CLOSE = 'ATLAS-DATA>>>';

const GAP_KINDS: readonly GapKind[] = [
  'conflict',
  'unknown',
  'insufficient_evidence',
  'stale_evidence',
  'inaccessible_evidence',
];

/**
 * JSON for the data block. `<`, `>`, the two Unicode line separators and every format character
 * (zero-width, direction overrides, tags) are written as `\u` escapes, which a JSON reader turns
 * back into the same characters. So nothing in the block can look like a marker, start a line
 * of its own or hide from a person who reads the prompt.
 */
function fenced(value: unknown): string {
  return JSON.stringify(value).replaceAll(/[<>\u2028\u2029\p{Cf}]/gu, (character) =>
    Array.from(
      { length: character.length },
      (_, unit) => `\\u${character.charCodeAt(unit).toString(16).padStart(4, '0')}`,
    ).join(''),
  );
}

/** One record per line, so that the block stays readable and no record spans lines. */
function dataBlock(data: Readonly<Record<string, unknown>>): string[] {
  const entries = Object.entries(data);
  const lines = ['{'];
  entries.forEach(([key, value], position) => {
    const comma = position === entries.length - 1 ? '' : ',';
    if (Array.isArray(value) && value.length > 0) {
      lines.push(` ${fenced(key)}: [`);
      value.forEach((item, at) => {
        lines.push(`  ${fenced(item)}${at === value.length - 1 ? '' : ','}`);
      });
      lines.push(` ]${comma}`);
    } else {
      lines.push(` ${fenced(key)}: ${fenced(value)}${comma}`);
    }
  });
  lines.push('}');
  return lines;
}

/**
 * Text that stands outside the data, as one line. It must not be able to pass for a marker, a
 * heading or another line of the prompt, whoever wrote it.
 */
function oneLine(text: string): string {
  return text
    .replaceAll(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\s]+/gu, ' ')
    .replaceAll(/<{3,}/g, '<<')
    .replaceAll(/>{3,}/g, '>>')
    .trim();
}

function gapSummary(words: Words, context: AtlasContext): string {
  const said = words.prompt;
  const total = context.gaps.length;
  if (total === 0) return said.noGap;
  const counts = GAP_KINDS.map((kind) => ({
    kind,
    count: context.gaps.filter((gap) => gap.kind === kind).length,
  })).filter((entry) => entry.count > 0);
  return said.someGaps(
    total,
    counts.map((entry) => said.gapCount(entry.count, entry.kind)),
  );
}

function truncationSummary(words: Words, context: AtlasContext): string {
  const { limitsHit, frontier, omittedEvidenceIds } = context.truncation;
  if (limitsHit.length === 0) return words.prompt.complete;
  return words.prompt.partial(limitsHit, frontier.length, omittedEvidenceIds.length);
}

function evidenceSummary(words: Words, context: AtlasContext): string {
  const quoted = context.evidenceText?.items.filter(
    (item) => item.outcome === 'fetched' || item.outcome === 'stale',
  ).length;
  return quoted === undefined ? words.prompt.notQuoted : words.prompt.quoted(quoted);
}

/**
 * The Context Bridge prompt: a question and its bounded context, as text to hand to an agent.
 * A pure function of the context JSON (`docs/explorer-contract.md`) and of the words of a
 * language, English when none is given.
 *
 * Everything that comes from an indexed source, down to the IDs, goes between the two markers,
 * as it was written, whatever the language. Outside them stand only this function's own words,
 * numbers, the answering rules that came with the context (in the words of the language when it
 * has them), and the question; the last two each on a line of their own.
 */
export function buildBridgePrompt(context: AtlasContext, words: Words = en): string {
  const { question, answeringRules, ...data } = context;
  const said = words.prompt;
  return [
    said.title,
    '',
    said.intro,
    '',
    said.question,
    '',
    `> ${oneLine(question) || said.noQuestion}`,
    '',
    said.howToRead,
    '',
    said.dataIs(DATA_OPEN, DATA_CLOSE),
    '',
    ...said.fields,
    '',
    evidenceSummary(words, context),
    '',
    said.rules,
    '',
    ...answeringRules.map(
      (rule, position) => `${String(position + 1)}. ${oneLine(words.sentence(rule))}`,
    ),
    '',
    said.gaps,
    '',
    gapSummary(words, context),
    '',
    truncationSummary(words, context),
    '',
    said.more,
    '',
    said.commands,
    '',
    said.command.context,
    said.command.inspect,
    said.command.impact,
    said.command.search,
    '',
    said.original,
    '',
    said.data,
    '',
    DATA_OPEN,
    ...dataBlock(data),
    DATA_CLOSE,
    '',
    said.end,
    '',
  ].join('\n');
}

/** The data of a prompt, read back. For tests, and for anyone who wants to check a prompt. */
export function dataOfPrompt(prompt: string): unknown {
  const lines = prompt.split('\n');
  const open = lines.indexOf(DATA_OPEN);
  const close = lines.indexOf(DATA_CLOSE);
  if (open === -1 || close <= open) throw new Error('The prompt has no data block');
  return JSON.parse(lines.slice(open + 1, close).join('\n'));
}
