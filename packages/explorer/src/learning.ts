/**
 * Learning in the browser: what a learner's answers come to.
 *
 * The questions are not written here. They come in the data document, written by the command
 * line with the rules of the index (`docs/explorer-contract.md`). What a reader does after the
 * file is written has to be worked out here: grading an answer, when a question is due again,
 * what to ask next, and what the learner does not know yet. Each function is the counterpart of
 * one in `internal/learning`, and `tests/integration/learning-conformance.test.ts` holds the two
 * to the same answers.
 */

export const LEVELS = ['recognition', 'relationships', 'rationale', 'impact'] as const;
export type Level = (typeof LEVELS)[number];

export const CONFIDENCES = ['low', 'medium', 'high'] as const;
export type Confidence = (typeof CONFIDENCES)[number];

export interface Given {
  /** The writer's word for what this is. */
  readonly label: string;
  /** Text of a record: data from a source, never the writer's words. */
  readonly text: string;
  readonly entityId?: string;
}

export interface QuestionOption {
  readonly id: string;
  readonly text: string;
  readonly entityId?: string;
}

/** One question, with its answer and what the answer rests on. */
export interface Question {
  readonly id: string;
  readonly level: Level;
  readonly kind: 'multiple_choice' | 'true_false';
  readonly objective: string;
  readonly prompt: string;
  readonly given: readonly Given[];
  readonly options: readonly QuestionOption[];
  readonly difficulty: number;
  readonly template: string;
  /** The directories of the documents its evidence is in, `.` for the root (ADR 0064). */
  readonly areas: readonly string[];
  /** The ID of the right option. */
  readonly answer: string;
  readonly explanation: string;
  /** Why answering it matters to someone new to the project, said after the answer (ADR 0086). */
  readonly matters: string;
  /** How much what it asks about matters to a newcomer: the most important is asked first. */
  readonly importance: number;
  /** The entities the answer is about, the one asked about first. */
  readonly entityIds: readonly string[];
  /** The confirmed records the answer rests on. */
  readonly recordIds: readonly string[];
  readonly evidenceIds: readonly string[];
  readonly sourceRevisions: readonly { readonly sourceId: string; readonly revision: string }[];
  /** Records that say something is unknown or disputed about the entities. */
  readonly caveats: readonly { readonly kind: string; readonly recordId: string }[];
  /** Changes when a record the answer rests on changes, or the text behind its evidence. */
  readonly fingerprint: string;
}

/** The `learning` field of the data document. */
export interface LearningData {
  /** Names the place a learner's progress on these questions is kept. */
  readonly storeId: string;
  /** How many questions the index gives. The document may hold fewer. */
  readonly total: number;
  readonly questions: readonly Question[];
  readonly notAsked: {
    readonly unknown: number;
    readonly conflict: number;
    readonly inference: number;
    readonly proposal: number;
    readonly insufficientEvidence: number;
    readonly unconfirmedEntity: number;
  };
}

export interface Attempt {
  readonly at: string;
  readonly answer: string;
  readonly correct: boolean;
  readonly confidence: Confidence;
  readonly elapsedMs?: number;
  /** The fingerprint of the question as it was answered. */
  readonly fingerprint: string;
}

export interface ProgressEntry {
  readonly questionId: string;
  /** The fingerprint of the question when it was last answered. */
  readonly fingerprint: string;
  readonly evidenceIds: readonly string[];
  readonly box: number;
  readonly dueAt: string;
  readonly attempts: readonly Attempt[];
}

/** A learner's answers, ordered by question ID. Never part of a data document. */
export interface Progress {
  readonly format: 1;
  readonly questions: readonly ProgressEntry[];
}

export const EMPTY_PROGRESS: Progress = { format: 1, questions: [] };

/** Answers to one question that are kept. Older ones are dropped. */
export const MAX_ATTEMPTS = 50;
const MASTERED_BOX = 3;
const LAST_BOX = 5;
const DAY_MS = 24 * 60 * 60 * 1000;
/** Days until a question is due again, by its box. */
const INTERVAL_DAYS = [0, 1, 3, 7, 14, 30] as const;

// ---------------------------------------------------------------------------------------------
// Reading progress that was stored
// ---------------------------------------------------------------------------------------------

const ID = /^[A-Za-z0-9][A-Za-z0-9._:/@#-]{0,199}$/;
const FINGERPRINT = /^[0-9a-f]{32}$/;
const OPTION = /^[a-z]{1,10}$/;
const TIMESTAMP = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z$/;

const isTimestamp = (value: unknown): value is string =>
  typeof value === 'string' && TIMESTAMP.test(value) && !Number.isNaN(Date.parse(value));
const isWhole = (value: unknown, min: number, max: number): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= min && value <= max;
const matches = (value: unknown, pattern: RegExp): value is string =>
  typeof value === 'string' && pattern.test(value);
const hasOnly = (object: object, keys: readonly string[]): boolean =>
  Object.keys(object).every((key) => keys.includes(key));

function parseAttempt(value: unknown): Attempt | undefined {
  if (typeof value !== 'object' || value === null) return undefined;
  const { at, answer, correct, confidence, elapsedMs, fingerprint } = value as Record<
    string,
    unknown
  >;
  if (
    !hasOnly(value, ['at', 'answer', 'correct', 'confidence', 'elapsedMs', 'fingerprint']) ||
    !isTimestamp(at) ||
    !matches(answer, OPTION) ||
    typeof correct !== 'boolean' ||
    !CONFIDENCES.some((known) => known === confidence) ||
    !(elapsedMs === undefined || isWhole(elapsedMs, 0, DAY_MS)) ||
    !matches(fingerprint, FINGERPRINT)
  ) {
    return undefined;
  }
  return {
    at,
    answer,
    correct,
    confidence: confidence as Confidence,
    ...(elapsedMs === undefined ? {} : { elapsedMs }),
    fingerprint,
  };
}

function parseEntry(value: unknown): ProgressEntry | undefined {
  if (typeof value !== 'object' || value === null) return undefined;
  const { questionId, fingerprint, evidenceIds, box, dueAt, attempts } = value as Record<
    string,
    unknown
  >;
  if (
    !hasOnly(value, ['questionId', 'fingerprint', 'evidenceIds', 'box', 'dueAt', 'attempts']) ||
    !matches(questionId, ID) ||
    !matches(fingerprint, FINGERPRINT) ||
    !Array.isArray(evidenceIds) ||
    !evidenceIds.every((id) => matches(id, ID)) ||
    !isWhole(box, 0, LAST_BOX) ||
    !isTimestamp(dueAt) ||
    !Array.isArray(attempts) ||
    attempts.length < 1 ||
    attempts.length > MAX_ATTEMPTS
  ) {
    return undefined;
  }
  const parsed = attempts.map(parseAttempt);
  if (parsed.some((attempt) => attempt === undefined)) return undefined;
  return {
    questionId,
    fingerprint,
    evidenceIds,
    box,
    dueAt,
    attempts: parsed as Attempt[],
  };
}

const byQuestionId = (a: ProgressEntry, b: ProgressEntry): number =>
  a.questionId < b.questionId ? -1 : a.questionId > b.questionId ? 1 : 0;

/**
 * Reads a learner's progress from a value that was stored. Where a browser keeps it, other
 * pages opened from files can write, so it is input: what does not fit is refused whole, not
 * repaired.
 */
export function parseProgress(value: unknown): Progress | undefined {
  if (typeof value !== 'object' || value === null) return undefined;
  const { format, questions } = value as Record<string, unknown>;
  if (!hasOnly(value, ['format', 'questions']) || format !== 1 || !Array.isArray(questions)) {
    return undefined;
  }
  const entries = questions.map(parseEntry);
  if (entries.some((entry) => entry === undefined)) return undefined;
  const sorted = (entries as ProgressEntry[]).sort(byQuestionId);
  if (
    sorted.some((entry, index) => index > 0 && sorted[index - 1]?.questionId === entry.questionId)
  ) {
    return undefined;
  }
  return { format: 1, questions: sorted };
}

// ---------------------------------------------------------------------------------------------
// Answering
// ---------------------------------------------------------------------------------------------

/** Where a learner stands with one question. It follows from the answers; none of it is stored. */
export type LearnerState = 'new' | 'changed' | 'withdrawn' | 'missed' | 'learning' | 'mastered';

export function stateOf(
  question: Question | undefined,
  entry: ProgressEntry | undefined,
): LearnerState {
  if (!entry) return 'new';
  if (!question) return 'withdrawn';
  if (entry.fingerprint !== question.fingerprint) return 'changed';
  if (entry.attempts.at(-1)?.correct !== true) return 'missed';
  return entry.box >= MASTERED_BOX ? 'mastered' : 'learning';
}

const entryOf = (progress: Progress, questionId: string): ProgressEntry | undefined =>
  progress.questions.find((entry) => entry.questionId === questionId);

export interface AnswerGiven {
  /** The ID of the option chosen. */
  readonly option: string;
  readonly confidence: string;
  /** When the answer was given, as an ISO 8601 timestamp in UTC. */
  readonly at: string;
  readonly elapsedMs?: number;
}

export type AnswerOutcome =
  | {
      readonly ok: true;
      readonly correct: boolean;
      readonly box: number;
      readonly dueAt: string;
      readonly state: LearnerState;
      /** The progress with the answer added. The progress given is left as it was. */
      readonly progress: Progress;
    }
  | { readonly ok: false; readonly error: { readonly code: 'invalid_answer' } };

const REFUSED: AnswerOutcome = { ok: false, error: { code: 'invalid_answer' } };

/** Grades an answer and returns the progress with it added. */
export function recordAnswer(
  progress: Progress,
  question: Question,
  given: AnswerGiven,
): AnswerOutcome {
  const confidence = CONFIDENCES.find((known) => known === given.confidence);
  if (
    !question.options.some((option) => option.id === given.option) ||
    confidence === undefined ||
    !isTimestamp(given.at) ||
    !(given.elapsedMs === undefined || isWhole(given.elapsedMs, 0, DAY_MS))
  ) {
    return REFUSED;
  }
  const before = entryOf(progress, question.id);
  // Answers to the question as it was say nothing about the question as it is.
  let box = before && before.fingerprint === question.fingerprint ? before.box : 0;
  const correct = given.option === question.answer;
  if (!correct) box = 0;
  else if (confidence === 'low') box = Math.max(box, 1);
  else box = Math.min(box + 1, LAST_BOX);

  const dueAt = new Date(Date.parse(given.at) + (INTERVAL_DAYS[box] ?? 0) * DAY_MS).toISOString();
  const attempt: Attempt = {
    at: given.at,
    answer: given.option,
    correct,
    confidence,
    ...(given.elapsedMs === undefined ? {} : { elapsedMs: given.elapsedMs }),
    fingerprint: question.fingerprint,
  };
  const entry: ProgressEntry = {
    questionId: question.id,
    fingerprint: question.fingerprint,
    evidenceIds: [...question.evidenceIds],
    box,
    dueAt,
    attempts: [...(before?.attempts ?? []), attempt].slice(-MAX_ATTEMPTS),
  };
  const questions = [
    ...progress.questions.filter((other) => other.questionId !== question.id),
    entry,
  ].sort(byQuestionId);
  return {
    ok: true,
    correct,
    box,
    dueAt,
    state: stateOf(question, entry),
    progress: { format: 1, questions },
  };
}

/** What of a learner's progress no longer stands, given the questions as they are now. */
export function staleOf(
  questions: readonly Question[],
  progress: Progress,
): { readonly changed: readonly string[]; readonly withdrawn: readonly string[] } {
  const byId = new Map(questions.map((question) => [question.id, question]));
  const changed: string[] = [];
  const withdrawn: string[] = [];
  for (const entry of progress.questions) {
    const state = stateOf(byId.get(entry.questionId), entry);
    if (state === 'changed') changed.push(entry.questionId);
    if (state === 'withdrawn') withdrawn.push(entry.questionId);
  }
  return { changed, withdrawn };
}

// ---------------------------------------------------------------------------------------------
// What to ask next
// ---------------------------------------------------------------------------------------------

export type AskReason = 'changed' | 'due' | 'new';

export interface NextRequest {
  /** The time of asking, as an ISO 8601 timestamp in UTC. */
  readonly now: string;
  /** Levels to ask at. All when empty or absent. */
  readonly levels?: readonly string[];
  /** Ask only about this entity. */
  readonly entityId?: string;
  /** Ask only what has evidence in this directory or under it; `.` or absent is every one. */
  readonly area?: string;
  /** A set of questions: `intro`, or absent for every question. */
  readonly set?: 'intro';
  readonly limit: number;
}

/** How many questions the set to start with holds at most. */
export const INTRO_QUESTIONS = 10;
/**
 * The order the templates take turns in when new questions are asked (ADR 0090, ADR 0153): the
 * map first, then why things are as they are, then how the parts connect (interactions), then
 * what a change reaches (troubleshooting). A template not listed comes last, by its name.
 * `AskOrder` of `internal/learning` is the same.
 */
export const ASK_ORDER: readonly string[] = [
  'command-does',
  'part-role',
  'flow-step',
  'term-meaning',
  'role-part',
  'decision-context',
  'proposal-reason',
  'decision-why',
  'comment-reason',
  'setting-source',
  'conflict-subject',
  'proposal-change',
  'connection',
  'change-reaches',
];

/** Where a template stands in ASK_ORDER. */
function orderOf(template: string): number {
  const position = ASK_ORDER.indexOf(template);
  return position < 0 ? ASK_ORDER.length : position;
}

/** Whether a question has evidence in a directory or under it. */
export function inArea(question: Pick<Question, 'areas'>, area: string | undefined): boolean {
  if (area === undefined || area === '' || area === '.') return true;
  return question.areas.some((at) => at === area || at.startsWith(`${area}/`));
}

export interface NextQuestions {
  readonly picks: readonly { readonly id: string; readonly reason: AskReason }[];
  /** Counts of what the request covers, before its limit. */
  readonly counts: {
    readonly changed: number;
    readonly due: number;
    readonly new: number;
    readonly later: number;
  };
}

const byImportanceThenDifficultyThenId = (a: Question, b: Question): number =>
  a.importance !== b.importance
    ? b.importance - a.importance
    : a.difficulty !== b.difficulty
      ? a.difficulty - b.difficulty
      : a.id < b.id
        ? -1
        : a.id > b.id
          ? 1
          : 0;

/**
 * The educational topic a question is about: the flow of a step, the part a connection starts
 * from, or otherwise the first entity. Questions of one template take turns across topics when
 * their importance is equal (ADR 0153).
 */
export function topicOf(question: Pick<Question, 'template' | 'entityIds' | 'id'>): string {
  if (question.template === 'flow-step') {
    const flow = question.entityIds.find((id) => id.startsWith('flow:') && !id.includes('/step-'));
    if (flow !== undefined) return flow;
  }
  return question.entityIds[0] ?? question.id;
}

/** Orders new questions of one template: importance first, topics interleaved when it ties. */
function orderNewByImportanceAndTopic(questions: Question[]): Question[] {
  if (questions.length < 2) return questions;
  const sorted = [...questions].sort(byImportanceThenDifficultyThenId);
  const bands: { importance: number; items: Question[] }[] = [];
  for (const question of sorted) {
    const last = bands[bands.length - 1];
    if (last === undefined || last.importance !== question.importance) {
      bands.push({ importance: question.importance, items: [question] });
    } else {
      last.items.push(question);
    }
  }
  const out: Question[] = [];
  for (const band of bands) out.push(...interleaveTopics(band.items));
  return out;
}

/** Topics take turns within one importance: best of each first, then a second of each. */
function interleaveTopics(questions: Question[]): Question[] {
  const byTopic = new Map<string, Question[]>();
  for (const question of questions) {
    const topic = topicOf(question);
    byTopic.set(topic, [...(byTopic.get(topic) ?? []), question]);
  }
  const topics = [...byTopic.keys()].sort((a, b) => {
    const left = byTopic.get(a)?.[0];
    const right = byTopic.get(b)?.[0];
    if (left === undefined || right === undefined) return a < b ? -1 : a > b ? 1 : 0;
    if (left.difficulty !== right.difficulty) return left.difficulty - right.difficulty;
    if (a !== b) return a < b ? -1 : a > b ? 1 : 0;
    return left.id < right.id ? -1 : left.id > right.id ? 1 : 0;
  });
  for (const topic of topics) {
    const list = byTopic.get(topic);
    if (list !== undefined) list.sort(byImportanceThenDifficultyThenId);
  }
  const out: Question[] = [];
  for (let round = 0; ; round += 1) {
    let any = false;
    for (const topic of topics) {
      const question = byTopic.get(topic)?.[round];
      if (!question) continue;
      any = true;
      out.push(question);
    }
    if (!any) break;
  }
  return out;
}

/**
 * Chooses what to ask: first what changed since the learner answered it, then what is due, the
 * longest overdue first, then what is new: the templates in turn in ASK_ORDER, the map first,
 * the most important of each first and distinct topics when importance ties, then the easiest
 * (ADR 0086, ADR 0090, ADR 0153).
 */
export function nextQuestions(
  questions: readonly Question[],
  progress: Progress,
  request: NextRequest,
): NextQuestions {
  const now = Date.parse(request.now);
  const entries = new Map(progress.questions.map((entry) => [entry.questionId, entry]));
  const levels = request.levels ?? [];
  const changed: Question[] = [];
  const overdue: { question: Question; at: number }[] = [];
  const fresh = new Map<string, Question[]>();
  let later = 0;
  let unseen = 0;
  for (const question of questions) {
    if (levels.length > 0 && !levels.includes(question.level)) continue;
    if (!inArea(question, request.area)) continue;
    if (
      request.entityId !== undefined &&
      request.entityId !== '' &&
      !question.entityIds.includes(request.entityId)
    ) {
      continue;
    }
    const entry = entries.get(question.id);
    const state = stateOf(question, entry);
    if (!entry || state === 'new') {
      unseen += 1;
      fresh.set(question.template, [...(fresh.get(question.template) ?? []), question]);
    } else if (state === 'changed') changed.push(question);
    else {
      const at = Date.parse(entry.dueAt);
      // Asked at a time that is no time, nothing is due: as the command line has it.
      if (at <= now) overdue.push({ question, at });
      else later += 1;
    }
  }
  changed.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  overdue.sort((a, b) =>
    a.at !== b.at
      ? a.at - b.at
      : a.question.id < b.question.id
        ? -1
        : a.question.id > b.question.id
          ? 1
          : 0,
  );
  for (const [template, list] of fresh) fresh.set(template, orderNewByImportanceAndTopic(list));
  const limit = request.set === 'intro' ? Math.min(request.limit, INTRO_QUESTIONS) : request.limit;

  const picks: { id: string; reason: AskReason }[] = [];
  const add = (question: Question, reason: AskReason): boolean => {
    if (picks.length >= limit) return false;
    picks.push({ id: question.id, reason });
    return true;
  };
  for (const question of changed) add(question, 'changed');
  for (const item of overdue) add(item.question, 'due');
  // The templates take turns, in ASK_ORDER, so that a session is not all of one kind (ADR 0090).
  const names = [...fresh.keys()].sort((a, b) =>
    orderOf(a) !== orderOf(b) ? orderOf(a) - orderOf(b) : a < b ? -1 : a > b ? 1 : 0,
  );
  fill: for (let round = 0; ; round += 1) {
    let any = false;
    for (const name of names) {
      const question = fresh.get(name)?.[round];
      if (!question) continue;
      any = true;
      if (!add(question, 'new')) break fill;
    }
    if (!any) break;
  }
  return {
    picks,
    counts: { changed: changed.length, due: overdue.length, new: unseen, later },
  };
}

// ---------------------------------------------------------------------------------------------
// What a learner does not know yet
// ---------------------------------------------------------------------------------------------

/** The kinds of gap in what a learner knows, the worst first. */
export const LEARNING_GAP_KINDS = [
  'misconception',
  'missed',
  'changed',
  'shaky',
  'unseen',
] as const;
export type LearningGapKind = (typeof LEARNING_GAP_KINDS)[number];

export interface LearningGap {
  readonly kind: LearningGapKind;
  readonly level: Level;
  /** The entity the questions ask about. */
  readonly entityId: string;
  readonly questionIds: readonly string[];
}

export interface LevelSummary {
  readonly level: Level;
  readonly total: number;
  readonly mastered: number;
  readonly learning: number;
  readonly missed: number;
  readonly changed: number;
  readonly new: number;
}

/** Where a learner stands with the questions of a project. */
export interface Review {
  readonly levels: readonly LevelSummary[];
  readonly attempts: number;
  readonly correct: number;
  /** Answered questions that can be asked again now: changed, or due. */
  readonly due: number;
  /** Answered questions that are not asked any more. */
  readonly withdrawn: number;
  /** The worst first, then by level, then by entity. */
  readonly gaps: readonly LearningGap[];
  readonly gapsTotal: number;
}

function gapOf(state: LearnerState, entry: ProgressEntry | undefined): LearningGapKind | undefined {
  if (state === 'new') return 'unseen';
  if (state === 'changed') return 'changed';
  const last = entry?.attempts.at(-1);
  if (state === 'missed') return last?.confidence === 'high' ? 'misconception' : 'missed';
  return last?.confidence === 'low' ? 'shaky' : undefined;
}

/** How much of each level is mastered, and what the learner does not know yet, by entity. */
export function reviewOf(
  questions: readonly Question[],
  progress: Progress,
  request: { readonly now: string; readonly maxGaps: number },
): Review {
  const now = Date.parse(request.now);
  const entries = new Map(progress.questions.map((entry) => [entry.questionId, entry]));
  const levels = LEVELS.map((level) => ({
    level,
    total: 0,
    mastered: 0,
    learning: 0,
    missed: 0,
    changed: 0,
    new: 0,
  }));
  const gaps = new Map<
    string,
    { kind: LearningGapKind; level: Level; entityId: string; questionIds: string[] }
  >();
  let due = 0;
  for (const question of questions) {
    const entry = entries.get(question.id);
    const state = stateOf(question, entry);
    const summary = levels[LEVELS.indexOf(question.level)];
    if (!summary) continue;
    summary.total += 1;
    if (state !== 'withdrawn') summary[state] += 1;
    if (state === 'changed') due += 1;
    else if (entry && Date.parse(entry.dueAt) <= now) due += 1;

    const kind = gapOf(state, entry);
    const entityId = question.entityIds[0];
    if (kind === undefined || entityId === undefined) continue;
    const key = `${kind}\n${question.level}\n${entityId}`;
    const gap = gaps.get(key);
    if (gap) gap.questionIds.push(question.id);
    else gaps.set(key, { kind, level: question.level, entityId, questionIds: [question.id] });
  }
  const known = new Set(questions.map((question) => question.id));
  let withdrawn = 0;
  let attempts = 0;
  let correct = 0;
  for (const entry of progress.questions) {
    if (!known.has(entry.questionId)) withdrawn += 1;
    attempts += entry.attempts.length;
    correct += entry.attempts.filter((attempt) => attempt.correct).length;
  }
  const ordered = [...gaps.values()].sort((a, b) => {
    if (a.kind !== b.kind)
      return LEARNING_GAP_KINDS.indexOf(a.kind) - LEARNING_GAP_KINDS.indexOf(b.kind);
    if (a.level !== b.level) return LEVELS.indexOf(a.level) - LEVELS.indexOf(b.level);
    return a.entityId < b.entityId ? -1 : a.entityId > b.entityId ? 1 : 0;
  });
  return {
    levels,
    attempts,
    correct,
    due,
    withdrawn,
    gaps: ordered.slice(0, Math.max(request.maxGaps, 0)),
    gapsTotal: ordered.length,
  };
}
