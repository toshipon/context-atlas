import type { ExplorerData } from '../src/data.ts';
import { chooseLanguage, languageOfTag, wordsOf, type Language } from '../src/i18n/index.ts';
import { nextQuestions, recordAnswer } from '../src/learning.ts';
import { createLookup, inLanguage, type Lookup } from '../src/lookup.ts';
import { hrefOf, parseRoute } from '../src/routes.ts';
import { bridgePrompt, promptOutput } from '../src/views/bridge.ts';
import { feedbackView, type Learner } from '../src/views/learn.ts';
import { lazyView } from '../src/views/lists.ts';
import { pageView, titleOf } from '../src/views/page.ts';
import { h } from '../src/vnode.ts';
import { startChat } from './chat.ts';
import { startChatWidth } from './chatwidth.ts';
import { startLive } from './live.ts';
import { keptLanguage, keepLanguage } from './language.ts';
import { openLearnerStore } from './learner.ts';
import { startSeen } from './seen.ts';
import { mount } from './mount.ts';

/** The one format this page reads. A document of another format is not guessed at. */
const FORMAT = 1;

function readData(): ExplorerData | undefined {
  try {
    const text = document.getElementById('atlas-data')?.textContent ?? '';
    const data = JSON.parse(text) as { format?: unknown };
    return data.format === FORMAT ? (data as ExplorerData) : undefined;
  } catch {
    return undefined;
  }
}

function start(app: HTMLElement, arranged: Lookup): void {
  let lookup = arranged;
  const store = openLearnerStore(lookup.data.learning?.storeId);
  const learner = (): Learner => ({
    progress: store.read(),
    now: new Date().toISOString(),
    kept: store.kept,
  });
  // When the page shown was put up: an answer is timed from then.
  let shownAt = performance.now();

  const render = (): void => {
    const route = parseRoute(location.hash);
    app.replaceChildren(mount(pageView(lookup, route, learner())));
    document.documentElement.lang = lookup.language;
    document.title = titleOf(lookup, route);
    window.scrollTo({ top: 0, behavior: 'instant' });
    shownAt = performance.now();
  };

  /** Grades the answer of a question form, keeps it, and shows what the answer rests on. */
  const answer = (form: HTMLFormElement, fields: FormData): void => {
    const question = lookup.data.learning?.questions.find(
      (candidate) => candidate.id === form.dataset['question'],
    );
    const option = fields.get('option');
    const confidence = fields.get('confidence');
    if (!question || typeof option !== 'string') return;
    const { now } = learner();
    const outcome = recordAnswer(store.read(), question, {
      option,
      confidence: typeof confidence === 'string' ? confidence : 'medium',
      at: now,
      elapsedMs: Math.min(
        Math.max(Math.round(performance.now() - shownAt), 0),
        24 * 60 * 60 * 1000,
      ),
    });
    if (!outcome.ok) return;
    store.write(outcome.progress);
    const next = nextQuestions(lookup.data.learning?.questions ?? [], outcome.progress, {
      now,
      limit: 2,
    }).picks.find((pick) => pick.id !== question.id);
    // One answer to a showing of a question: what was chosen stays to be read, the form takes
    // no other, and where the action was stands what the answer came to.
    for (const control of form.querySelectorAll('input')) control.setAttribute('disabled', '');
    form.querySelector('button[type="submit"]')?.remove();
    const feedback = form.querySelector<HTMLElement>('[data-region="feedback"]');
    feedback?.replaceChildren(mount(feedbackView(lookup, question, outcome, next?.id)));
    // The keyboard was on the action, which is gone: it goes to the way on.
    feedback?.querySelector<HTMLElement>('.actions a')?.focus({ preventScroll: true });
  };

  // A closed part of a page is drawn the first time it is opened. A toggle does not bubble, so
  // it is heard on the way down.
  document.addEventListener(
    'toggle',
    (event) => {
      const details = event.target;
      if (!(details instanceof HTMLDetailsElement) || !details.open) return;
      const kind = details.dataset['lazy'];
      if (kind === undefined || details.dataset['drawn'] !== undefined) return;
      details.dataset['drawn'] = '';
      const summary = details.querySelector(':scope > summary');
      const drawn = mount(
        h('div', { class: 'lazy__content' }, lazyView(lookup, kind, details.dataset['key'] ?? '')),
      );
      details.replaceChildren(...(summary ? [summary] : []), drawn);
    },
    true,
  );

  // The panel of questions, beside the page and kept as it changes (ADR 0048).
  const chatRoot = document.createElement('div');
  chatRoot.className = 'chat-root';
  app.after(chatRoot);
  const chatPanel = document.createElement('div');
  chatPanel.className = 'chat-panel';
  chatRoot.append(chatPanel);
  let renderEdge = (): void => undefined;
  if (lookup.data.chat !== undefined) {
    document.body.classList.add('has-chat');
    // The edge between the page and the panel, which sets the width of the panel (ADR 0052).
    const edge = document.createElement('div');
    edge.className = 'chat-edge';
    chatRoot.prepend(edge);
    renderEdge = startChatWidth(edge, () => lookup.words.chat.width);
  }
  const renderChat = startChat(chatPanel, () => lookup);

  // Word of a new page from the server (ADR 0073): the band of what it is doing, above the page,
  // and the page drawn again with the new data where the reader is, in the reader's language.
  const liveRoot = document.createElement('div');
  liveRoot.className = 'live-root';
  liveRoot.setAttribute('role', 'status');
  app.before(liveRoot);
  // What changed since this browser last showed the project, among several (ADR 0083).
  const seenRoot = document.createElement('div');
  seenRoot.className = 'seen-root';
  seenRoot.setAttribute('role', 'status');
  app.before(seenRoot);
  const renderSeen = startSeen(seenRoot, () => lookup);
  const renderLive = startLive(
    liveRoot,
    () => lookup,
    (next) => {
      lookup = createLookup(next, lookup.language);
      const { scrollY } = window;
      render();
      renderChat();
      window.scrollTo({ top: scrollY, behavior: 'instant' });
    },
  );

  window.addEventListener('hashchange', () => {
    render();
    // The link that was followed is gone with the old page: the keyboard, and a screen reader
    // with it, goes to the name of the new one.
    app.querySelector<HTMLElement>('h1')?.focus({ preventScroll: true });
  });

  // The switch of languages: the same page in the other words, and the choice kept.
  document.addEventListener('click', (event) => {
    const button =
      event.target instanceof Element ? event.target.closest('[data-action="language"]') : null;
    if (!(button instanceof HTMLElement)) return;
    const language = languageOfTag(button.dataset['language']);
    if (language === undefined || language === lookup.language) return;
    lookup = inLanguage(lookup, language);
    keepLanguage(language, lookup.data.projects?.current);
    const { scrollY } = window;
    render();
    renderChat();
    renderEdge();
    renderLive();
    renderSeen();
    window.scrollTo({ top: scrollY, behavior: 'instant' });
    app
      .querySelector<HTMLElement>(`[data-action="language"][data-language="${language}"]`)
      ?.focus({ preventScroll: true });
  });

  // A jump: to the section it names, or to the text of the page when it names none.
  document.addEventListener('click', (event) => {
    const jump =
      event.target instanceof Element ? event.target.closest('[data-action="jump"]') : null;
    if (!(jump instanceof HTMLElement)) return;
    const name = jump.dataset['target'] ?? '';
    const target =
      name === ''
        ? app.querySelector<HTMLElement>('main')
        : [...app.querySelectorAll<HTMLElement>('main [data-section]')].find(
            (section) => section.dataset['section'] === name,
          );
    if (!target) return;
    // A section among the records folded at the end of the Overview is opened first.
    for (
      let folded = target.closest('details');
      folded;
      folded = folded.parentElement?.closest('details') ?? null
    ) {
      folded.open = true;
    }
    target.scrollIntoView();
    (name === '' ? target : target.querySelector<HTMLElement>('h2'))?.focus({
      preventScroll: true,
    });
  });

  document.addEventListener('submit', (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    event.preventDefault();
    const fields = new FormData(form);
    if (form.dataset['action'] === 'search') {
      const query = fields.get('q');
      location.hash = hrefOf({ page: 'search', query: typeof query === 'string' ? query : '' });
    }
    if (form.dataset['action'] === 'answer') answer(form, fields);
    if (form.dataset['action'] === 'build-prompt') {
      const question = fields.get('question');
      const prompt = bridgePrompt(
        lookup,
        form.dataset['entity'] ?? '',
        typeof question === 'string' ? question : '',
      );
      form
        .querySelector('[data-region="prompt"]')
        ?.replaceChildren(
          ...(prompt === undefined ? [] : [mount(promptOutput(lookup.words, prompt))]),
        );
    }
  });

  document.addEventListener('click', (event) => {
    const button =
      event.target instanceof Element ? event.target.closest('[data-action="copy-prompt"]') : null;
    const panel = button?.closest('.prompt');
    const field = panel?.querySelector('textarea');
    const state = panel?.querySelector('[data-region="copy-state"]');
    if (!field || !state) return;
    const say = (text: string): void => {
      state.textContent = text;
    };
    field.select();
    navigator.clipboard.writeText(field.value).then(
      () => {
        say(lookup.words.bridge.copied);
      },
      () => {
        say(lookup.words.bridge.notCopied);
      },
    );
  });

  render();
}

/**
 * The language of the page: `?lang=` in its address, else the one chosen with the switch, else
 * the one its server was started with, else the browser's.
 */
function languageOfPage(project: string | undefined, served: string | undefined): Language {
  const requested = languageOfTag(new URLSearchParams(location.search).get('lang'));
  // Asked for in the address, it is kept like a choice of the switch.
  if (requested !== undefined) keepLanguage(requested, project);
  return chooseLanguage({
    requested,
    kept: keptLanguage(project),
    served,
    preferred: navigator.languages,
  });
}

const app = document.getElementById('app');
const data = readData();
const language = languageOfPage(data?.projects?.current, data?.language);
document.documentElement.lang = language;
if (app && data) start(app, createLookup(data, language));
else {
  app?.replaceChildren(mount(h('p', { class: 'notice' }, wordsOf(language).page.noData)));
}
