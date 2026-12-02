import type { AnswerJson, AnswerSentence, AnswerStep, ChatTurn } from './chat.ts';

/**
 * The threads of questions of a page served by `atlas serve` (ADR 0052). Each thread is a
 * conversation of the server: its questions are asked with the ones before it, and the server
 * keeps it in its memory, from which a page that opens again lists it. The page holds what it
 * shows here, and every change to it is one of the events below, so that an answer always goes
 * to the thread it was asked in, whichever thread is shown when it arrives.
 */

/** A thread, and the questions asked in it. */
export interface ChatThread {
  /** What the page calls it. */
  readonly key: string;
  /** What the server calls it, once it has answered in it. */
  readonly conversation?: string;
  readonly turns: readonly ChatTurn[];
}

export interface ChatState {
  /** The threads, the one asked last first. */
  readonly threads: readonly ChatThread[];
  /** The key of the thread shown; empty for a new thread nothing has been asked in yet. */
  readonly shown: string;
  /** How many threads this page has made, which names the next. */
  readonly made: number;
}

/** A thread as the server keeps it. */
export interface KeptThread {
  readonly conversation: string;
  readonly answers: readonly AnswerJson[];
}

export type ChatEvent =
  | { readonly kind: 'new' }
  | { readonly kind: 'show'; readonly key: string }
  | { readonly kind: 'remove'; readonly key: string }
  /** A question asked in the thread shown; it makes the thread when that is a new one. */
  | { readonly kind: 'ask'; readonly question: string }
  | { readonly kind: 'started'; readonly key: string; readonly conversation: string }
  | { readonly kind: 'written'; readonly key: string; readonly sentence: AnswerSentence }
  /** What the server is doing for the question waiting (ADR 0076). */
  | { readonly kind: 'progress'; readonly key: string; readonly step: AnswerStep }
  | { readonly kind: 'answered'; readonly key: string; readonly answer: AnswerJson }
  | { readonly kind: 'unreachable'; readonly key: string }
  | { readonly kind: 'kept'; readonly threads: readonly KeptThread[] };

export const NO_THREADS: ChatState = { threads: [], shown: '', made: 0 };

/** The thread shown, or nothing for a new one. */
export function shownThread(state: ChatState): ChatThread | undefined {
  return state.threads.find((thread) => thread.key === state.shown);
}

/** Whether a question of the thread is waiting for its answer. */
export function isWaiting(thread: ChatThread | undefined): boolean {
  const last = thread?.turns.at(-1);
  return last !== undefined && last.answer === undefined && last.unreachable !== true;
}

/** What a thread is called in the list: its first question. */
export function threadTitle(thread: ChatThread): string | undefined {
  return thread.turns[0]?.question;
}

/** The last turn of a thread, changed; nothing changes when it is not waiting. */
function settleLast(thread: ChatThread, change: (turn: ChatTurn) => ChatTurn): ChatThread {
  if (!isWaiting(thread)) return thread;
  return {
    ...thread,
    turns: [...thread.turns.slice(0, -1), change(thread.turns.at(-1) as ChatTurn)],
  };
}

function changed(
  state: ChatState,
  key: string,
  change: (thread: ChatThread) => ChatThread,
): ChatState {
  return {
    ...state,
    threads: state.threads.map((thread) => (thread.key === key ? change(thread) : thread)),
  };
}

export function chatReducer(state: ChatState, event: ChatEvent): ChatState {
  switch (event.kind) {
    case 'new':
      return { ...state, shown: '' };
    case 'show':
      return state.threads.some((thread) => thread.key === event.key)
        ? { ...state, shown: event.key }
        : state;
    case 'remove': {
      const threads = state.threads.filter((thread) => thread.key !== event.key);
      return { ...state, threads, shown: state.shown === event.key ? '' : state.shown };
    }
    case 'ask': {
      const shown = shownThread(state);
      if (isWaiting(shown)) return state;
      if (shown === undefined) {
        const key = `t${String(state.made + 1)}`;
        return {
          threads: [{ key, turns: [{ question: event.question }] }, ...state.threads],
          shown: key,
          made: state.made + 1,
        };
      }
      const asked = { ...shown, turns: [...shown.turns, { question: event.question }] };
      return { ...state, threads: [asked, ...state.threads.filter((thread) => thread !== shown)] };
    }
    case 'started':
      return changed(state, event.key, (thread) => ({
        ...thread,
        conversation: event.conversation,
      }));
    case 'written':
      return changed(state, event.key, (thread) =>
        settleLast(thread, (turn) => ({
          ...turn,
          written: [...(turn.written ?? []), event.sentence],
        })),
      );
    case 'progress':
      return changed(state, event.key, (thread) =>
        settleLast(thread, (turn) => ({ ...turn, step: event.step })),
      );
    case 'answered':
      return changed(state, event.key, (thread) => ({
        ...settleLast(thread, (turn) => ({ question: turn.question, answer: event.answer })),
        conversation: event.answer.conversation,
      }));
    case 'unreachable':
      return changed(state, event.key, (thread) =>
        settleLast(thread, (turn) => ({ question: turn.question, unreachable: true })),
      );
    case 'kept': {
      // What the server keeps that the page does not show yet, after what it shows.
      const known = new Set(state.threads.map((thread) => thread.conversation));
      let made = state.made;
      const added: ChatThread[] = [];
      for (const kept of event.threads) {
        if (known.has(kept.conversation) || kept.answers.length === 0) continue;
        made += 1;
        added.push({
          key: `t${String(made)}`,
          conversation: kept.conversation,
          turns: kept.answers.map((answer) => ({ question: answer.question, answer })),
        });
      }
      const threads = [...state.threads, ...added];
      // A page opened again shows the thread asked last.
      const shown =
        state.shown === '' && state.threads.length === 0 ? (added[0]?.key ?? '') : state.shown;
      return { threads, shown, made };
    }
  }
}
