import {
  ASK_PATH,
  FORGET_PATH,
  KEY_HEADER,
  readAnswerEvent,
  readKeptThreads,
  THREADS_PATH,
} from '../src/chat.ts';
import type { Lookup } from '../src/lookup.ts';
import { chatReducer, NO_THREADS, shownThread, type ChatEvent } from '../src/threads.ts';
import { chatView } from '../src/views/chat.ts';
import { mount } from './mount.ts';

/**
 * The one way the page asks anything: of the origin it was served from, with the key of the run.
 * A page that is a file has no key and asks nothing. A page of one of several projects asks its
 * own project only. The panel of questions and the word of a new
 * page (`live.ts`, ADR 0073) ask through it.
 */
export function serverOf(
  current: () => Lookup,
): (path: string, init: RequestInit) => Promise<Response> | undefined {
  return (path, init) => {
    const { chat, projects } = current().data;
    if (chat === undefined) return undefined;
    const key = chat.key;
    // A page served among several projects asks under the path of its own (ADR 0083).
    return fetch((projects?.base ?? '') + path, {
      ...init,
      headers: {
        ...(init.body === undefined ? {} : { 'Content-Type': 'application/json' }),
        [KEY_HEADER]: key,
      },
      credentials: 'omit',
      cache: 'no-store',
    });
  };
}

/**
 * The panel of questions beside the page (ADR 0048, 0052). It stays as the page changes. Its
 * threads are in the memory of this page and of the server, and nowhere else: a page opened
 * again lists the ones the server keeps. A page that is a file asks nothing: its policy forbids
 * a connection, and its panel says so.
 *
 * These are the requests of the explorer, all to the origin the page was served from: a
 * question, whose answer comes a line at a time; the list of the threads; and the word to
 * forget one.
 */
export function startChat(root: HTMLElement, current: () => Lookup): () => void {
  let state = NO_THREADS;
  const toServer = serverOf(current);

  const render = (): void => {
    const focused = document.activeElement;
    const wasField = focused instanceof HTMLTextAreaElement && root.contains(focused);
    const draft = root.querySelector('textarea')?.value ?? '';
    root.replaceChildren(mount(chatView(current(), state)));
    const field = root.querySelector('textarea');
    if (field && draft !== '' && !field.disabled) field.value = draft;
    if (wasField) field?.focus();
  };
  const dispatch = (event: ChatEvent): void => {
    state = chatReducer(state, event);
    render();
  };
  const ask = (question: string): void => {
    const before = shownThread(state);
    dispatch({ kind: 'ask', question });
    // The thread the question was asked in: what comes back goes to it, whichever is shown.
    const key = state.shown;
    const conversation = before?.conversation;
    const asked = toServer(ASK_PATH, {
      method: 'POST',
      body: JSON.stringify(conversation === undefined ? { question } : { question, conversation }),
    });
    if (asked === undefined) return;
    let answered = false;
    const line = (text: string): void => {
      if (text.trim() === '') return;
      let value: unknown;
      try {
        value = JSON.parse(text);
      } catch {
        return;
      }
      const event = readAnswerEvent(value);
      if (event?.kind === 'started')
        dispatch({ kind: 'started', key, conversation: event.conversation });
      if (event?.kind === 'progress') dispatch({ kind: 'progress', key, step: event.step });
      if (event?.kind === 'written') dispatch({ kind: 'written', key, sentence: event.sentence });
      if (event?.kind === 'answered') {
        answered = true;
        dispatch({ kind: 'answered', key, answer: event.answer });
      }
    };
    asked
      .then(async (response) => {
        if (!response.ok || response.body === null) return;
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let pending = '';
        for (;;) {
          const { done, value } = await reader.read();
          pending += decoder.decode(value, { stream: !done });
          const lines = pending.split('\n');
          pending = lines.pop() ?? '';
          lines.forEach(line);
          if (done) break;
        }
        line(pending);
      })
      .catch(() => undefined)
      .finally(() => {
        if (!answered) dispatch({ kind: 'unreachable', key });
      });
  };

  root.addEventListener('submit', (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement) || form.dataset['action'] !== 'ask') return;
    event.preventDefault();
    event.stopPropagation();
    const question = new FormData(form).get('question');
    if (typeof question !== 'string' || question.trim() === '') return;
    const field = root.querySelector('textarea');
    if (field) field.value = '';
    ask(question.trim());
  });
  root.addEventListener('click', (event) => {
    const button = event.target instanceof Element ? event.target.closest('button') : null;
    if (!(button instanceof HTMLButtonElement) || !root.contains(button)) return;
    const action = button.dataset['action'];
    const key = button.dataset['thread'] ?? '';
    if (action === 'chat-suggest') {
      // A question offered instead of one that found nothing goes into the field, to be asked.
      const field = root.querySelector('textarea');
      if (field && !field.disabled) field.value = button.dataset['question'] ?? '';
      field?.focus();
      return;
    }
    if (action === 'chat-new') dispatch({ kind: 'new' });
    else if (action === 'chat-show') dispatch({ kind: 'show', key });
    else if (action === 'chat-remove') {
      const conversation = state.threads.find((thread) => thread.key === key)?.conversation;
      dispatch({ kind: 'remove', key });
      if (conversation !== undefined) {
        toServer(FORGET_PATH, { method: 'POST', body: JSON.stringify({ conversation }) })?.catch(
          () => undefined,
        );
      }
    } else return;
    root.querySelector('textarea')?.focus();
  });
  // Enter asks; Shift+Enter is a new line.
  root.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return;
    const target = event.target;
    if (!(target instanceof HTMLTextAreaElement)) return;
    event.preventDefault();
    target.form?.requestSubmit();
  });

  render();
  // The threads the server kept, for a page opened again.
  toServer(THREADS_PATH, { method: 'GET' })
    ?.then((response) => (response.ok ? response.json() : undefined))
    .then((value: unknown) => {
      const threads = readKeptThreads(value);
      if (threads !== undefined && threads.length > 0) dispatch({ kind: 'kept', threads });
    })
    .catch(() => undefined);
  return render;
}
