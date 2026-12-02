import {
  MAX_QUESTION,
  numberCitations,
  type AnswerJson,
  type AnswerSentence,
  type ChatExample,
  type ChatTurn,
} from '../chat.ts';
import type { CitationJson } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import { isWaiting, shownThread, threadTitle, type ChatState } from '../threads.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { badge, withCode } from './common.ts';

/**
 * The panel where a question is asked (ADR 0048, 0052). In a page served by `atlas serve` it
 * holds the threads of questions, the one shown, and a field for the next question; a press on
 * the form (`data-action="ask"`) asks it in the thread shown, one on `data-action="chat-new"`
 * starts a new thread, `chat-show` shows a thread and `chat-remove` deletes one. In the page of
 * a file there is no server to ask, and the panel says how to get one. Every answer is marked an
 * inference, and each of its citations leads to the record of the lines it cites.
 */
export function chatView(lookup: Lookup, state: ChatState): VElement {
  const { words } = lookup;
  if (lookup.data.chat === undefined) {
    return h(
      'aside',
      { class: 'chat chat--file', 'data-chat': 'file', 'aria-label': words.chat.title },
      h(
        'details',
        {},
        h('summary', {}, words.chat.open),
        h('p', { class: 'notice' }, words.chat.fileOnly),
      ),
    );
  }
  // A project among several whose text may not go to a model: the panel says why and how to
  // allow it, and asks nothing (ADR 0083).
  const off = lookup.data.projects?.questionsOff;
  if (off !== undefined) {
    const network = off === 'network_not_allowed';
    return h(
      'aside',
      { class: 'chat', 'data-chat': 'off', 'aria-label': words.chat.title },
      h('h2', { class: 'chat__title' }, words.chat.title),
      h('p', { class: 'notice' }, network ? words.chat.offNetwork : words.chat.off),
      h('p', {}, withCode(network ? words.chat.offNetworkHow : words.chat.offHow)),
    );
  }
  const shown = shownThread(state);
  const turns = shown?.turns ?? [];
  const pending = isWaiting(shown);
  return h(
    'aside',
    { class: 'chat', 'data-chat': 'served', 'aria-label': words.chat.title },
    h('h2', { class: 'chat__title' }, words.chat.title),
    h('p', { class: 'chat__lead' }, words.chat.lead),
    threadsView(lookup, state),
    turns.length > 0 &&
      h(
        'ol',
        { class: 'chat__turns', 'aria-live': 'polite', 'data-thread': shown?.key },
        turns.map((turn, at) =>
          h(
            'li',
            { class: 'chat__turn', 'data-turn': at + 1 },
            h(
              'p',
              { class: 'chat__question' },
              h('span', { class: 'label' }, words.chat.you),
              ' ',
              turn.question,
            ),
            answerView(lookup, turn),
          ),
        ),
      ),
    h(
      'form',
      { class: 'chat__form', 'data-action': 'ask' },
      h('label', { for: 'chat-question', class: 'label' }, words.chat.label),
      h('textarea', {
        id: 'chat-question',
        name: 'question',
        rows: 3,
        maxlength: MAX_QUESTION,
        required: '',
        placeholder: placeholderOf(lookup),
        disabled: pending,
      }),
      h(
        'div',
        { class: 'chat__actions' },
        h(
          'button',
          { type: 'submit', class: 'button--primary', disabled: pending },
          words.chat.send,
        ),
      ),
    ),
  );
}

/** A name longer than this, or cut short, makes no example of a question. */
const EXAMPLE_NAME = 40;
const JAPANESE = /[\u3040-\u30ff\u4e00-\u9fff]/;
/** The number a decision record's title starts with: "ADR 0003: ", "ADR-0001：". */
const RECORD_NUMBER = /^[A-Z]{2,5}[\s-]?\d+\s*[:：]\s*/;

/**
 * What the field shows before a question is written: questions about records of this project
 * (ADR 0076, 0077): what a part or a feature does, why its most connected decision was made, and
 * where a setting is set, two at most. A decision is named by its title without its number; a
 * title not in the words of the page is quoted.
 */
function placeholderOf(lookup: Lookup): string {
  const { entities, relationships } = lookup.data.index;
  const short = (name: string) => name.length <= EXAMPLE_NAME && !name.endsWith('…');
  const examples: ChatExample[] = [];
  const part = entities.find(
    (entity) =>
      (lookup.coreTypeOf(entity.type) === 'capability' ||
        lookup.coreTypeOf(entity.type) === 'component' ||
        entity.type.startsWith('features:')) &&
      short(entity.name),
  );
  if (part !== undefined) examples.push({ kind: 'does', name: part.name });
  const degree = new Map<string, number>();
  for (const relationship of relationships) {
    for (const end of [relationship.from, relationship.to]) {
      degree.set(end, (degree.get(end) ?? 0) + 1);
    }
  }
  const japanesePage = lookup.language === 'ja';
  const decisions = entities
    .filter((entity) => lookup.coreTypeOf(entity.type) === 'decision')
    .map((entity) => ({ entity, title: entity.name.replace(RECORD_NUMBER, '') }))
    // A title of one or two words in Latin letters ("Japanese") says too little to ask about.
    .filter(
      ({ title }) =>
        short(title) && (JAPANESE.test(title) || title.split(/\s+/).filter(Boolean).length >= 3),
    )
    // A title in the words of the page first, then the most connected.
    .sort(
      (a, b) =>
        Number(japanesePage && JAPANESE.test(b.title)) -
          Number(japanesePage && JAPANESE.test(a.title)) ||
        (degree.get(b.entity.id) ?? 0) - (degree.get(a.entity.id) ?? 0),
    );
  const decision = decisions[0];
  if (decision !== undefined) {
    examples.push({ kind: 'why', title: decision.title, japanese: JAPANESE.test(decision.title) });
  }
  const setting = entities.find((entity) => entity.type === 'configuration' && short(entity.name));
  if (examples.length < 2 && setting !== undefined) {
    examples.push({ kind: 'setting', name: setting.name });
  }
  if (examples.length > 0) return lookup.words.chat.examples(examples);
  // Else anything the project names that is not a file or a folder.
  const named = entities.find(
    (entity) => entity.type !== 'project' && !entity.type.startsWith('code:'),
  )?.name;
  return named === undefined
    ? lookup.words.chat.placeholder
    : lookup.words.chat.aboutExample(named);
}

/** What an answer that found nothing offers instead, and what no answer could consult. */
function afterAnswer(lookup: Lookup, answer: AnswerJson): Child[] {
  const { words } = lookup;
  const { suggestions } = answer;
  const writeIn = suggestions?.writeIn;
  return [
    answer.offSubject !== undefined &&
      h('p', { class: 'notice', 'data-off-subject': '' }, words.chat.offSubject(answer.offSubject)),
    writeIn !== undefined &&
      h(
        'p',
        { class: 'notice reason', 'data-write-in': '' },
        words.chat.writeIn(writeIn.decisions, writeIn.lines),
      ),
    // Nothing is near: where to write is all that is said (ADR 0173).
    suggestions !== undefined &&
      !suggestions.near &&
      writeIn === undefined &&
      h('p', { class: 'notice' }, words.chat.notNear),
    suggestions !== undefined &&
      suggestions.rephrasings.length > 0 &&
      h(
        'div',
        { class: 'chat__suggestions', 'data-suggestions': '' },
        h('p', { class: 'label' }, words.chat.youCouldAsk),
        h(
          'ul',
          {},
          suggestions.rephrasings.map((question) =>
            h(
              'li',
              {},
              h(
                'button',
                { type: 'button', 'data-action': 'chat-suggest', 'data-question': question },
                question,
              ),
            ),
          ),
        ),
      ),
    suggestions !== undefined &&
      suggestions.documents.length > 0 &&
      h(
        'div',
        { class: 'chat__near', 'data-near': '' },
        h('p', { class: 'label' }, words.chat.nearDocuments),
        h(
          'ul',
          {},
          suggestions.documents.map((document) =>
            h('li', {}, h('span', { class: 'locator', title: document.sourceId }, document.path)),
          ),
        ),
      ),
    answer.whole !== undefined &&
      h('p', { class: 'notice', 'data-whole': '' }, words.chat.whole(answer.whole)),
    answer.notConnected.length > 0 &&
      h(
        'div',
        { class: 'chat__not-connected', 'data-not-connected': '' },
        answer.notConnected.map((kind) =>
          h('p', { class: 'notice' }, [
            words.chat.notConnected(kind.name, kind.holds),
            ' ',
            withCode(words.chat.connect(kind.name, kind.adapter)),
          ]),
        ),
      ),
  ];
}

/** The threads: a new one, and each by its first question, the one shown marked. */
function threadsView(lookup: Lookup, state: ChatState): VElement {
  const { words } = lookup;
  return h(
    'nav',
    { class: 'chat__threads', 'aria-label': words.chat.threads },
    h(
      'button',
      {
        type: 'button',
        'data-action': 'chat-new',
        'aria-pressed': state.shown === '' ? 'true' : 'false',
      },
      words.chat.newThread,
    ),
    state.threads.length > 0 &&
      h(
        'ul',
        { class: 'chat__thread-list' },
        state.threads.map((thread) => {
          const title = threadTitle(thread) ?? words.chat.untitled;
          const waiting = isWaiting(thread);
          return h(
            'li',
            { class: 'chat__thread', 'data-thread': thread.key },
            h(
              'button',
              {
                type: 'button',
                class: 'chat__thread-name',
                'data-action': 'chat-show',
                'data-thread': thread.key,
                'aria-current': thread.key === state.shown ? 'true' : undefined,
                title,
              },
              title,
              waiting &&
                h('span', { class: 'chat__thread-waiting' }, ` (${words.chat.threadWaiting})`),
            ),
            h(
              'button',
              {
                type: 'button',
                class: 'chat__thread-remove',
                'data-action': 'chat-remove',
                'data-thread': thread.key,
                'aria-label': words.chat.removeThread(title),
                disabled: waiting,
              },
              words.chat.remove,
            ),
          );
        }),
      ),
  );
}

/** Where a citation leads: the record its lines are evidence of, when the page has one. */
function citationHref(lookup: Lookup, citation: CitationJson): string | undefined {
  const record = lookup.citing(citation.evidenceId).find((item) => lookup.entity(item.id));
  return record && hrefOf({ page: 'entity', id: record.id });
}

function answerView(lookup: Lookup, turn: ChatTurn): Child {
  const { words } = lookup;
  const answer: AnswerJson | undefined = turn.answer;
  if (turn.unreachable === true) return h('p', { class: 'notice' }, words.chat.unreachable);
  if (answer === undefined && turn.written !== undefined && turn.written.length > 0) {
    // The sentences checked so far, while the model writes the rest (ADR 0052).
    return h(
      'div',
      { class: 'chat__answer', 'data-writing': '' },
      citedView(lookup, turn.written),
      h('p', { class: 'notice', 'data-waiting': '' }, words.chat.writing),
    );
  }
  if (answer === undefined) {
    const step = turn.step === undefined ? words.chat.waiting : words.chat.step[turn.step];
    return h('p', { class: 'notice', 'data-waiting': '' }, step);
  }
  const dropped =
    answer.dropped > 0 && h('p', { class: 'chat__dropped' }, words.chat.dropped(answer.dropped));
  if (answer.failed !== undefined) {
    return h(
      'div',
      { class: 'chat__answer' },
      h('p', { class: 'notice' }, words.chat.failed(answer.failed)),
      afterAnswer(lookup, answer),
    );
  }
  if (answer.unverified) {
    return h(
      'div',
      { class: 'chat__answer', 'data-found': 'false', 'data-unverified': '' },
      h(
        'p',
        { class: 'notice' },
        badge(words, 'unknown'),
        ' ',
        words.chat.unverified(answer.dropped),
      ),
      afterAnswer(lookup, answer),
    );
  }
  if (!answer.found) {
    return h(
      'div',
      { class: 'chat__answer', 'data-found': 'false' },
      h('p', { class: 'notice' }, badge(words, 'unknown'), ' ', words.chat.notFound),
      dropped,
      afterAnswer(lookup, answer),
    );
  }
  return h(
    'div',
    { class: 'chat__answer', 'data-found': 'true' },
    h(
      'p',
      { class: 'chat__inferred' },
      badge(words, 'inference'),
      ' ',
      words.chat.inferred(answer.generatedBy),
    ),
    citedView(lookup, answer.sentences),
    dropped,
    answer.partial && h('p', { class: 'notice', 'data-partial': '' }, words.chat.partial),
    afterAnswer(lookup, answer),
  );
}

/** Sentences as one paragraph, each with the numbers of its citations, and the citations. */
function citedView(lookup: Lookup, said: readonly AnswerSentence[]): Child[] {
  const { words } = lookup;
  const { sentences, citations } = numberCitations(said);
  const mark = (number: number): VElement => {
    const cited = citations[number - 1]?.citation;
    const href = cited && citationHref(lookup, cited);
    const attrs = { class: 'chat__mark', title: words.chat.citationTitle(number) };
    return href === undefined
      ? h('span', attrs, `[${String(number)}]`)
      : h('a', { ...attrs, href }, `[${String(number)}]`);
  };
  return [
    // One paragraph, as a person reads it: each sentence as it is shown (ADR 0051).
    h(
      'p',
      { class: 'chat__sentence' },
      // The marks of a sentence end it: the next begins after a space, in either language
      // (ADR 0085).
      sentences.map((sentence, at) => [
        at > 0 && ' ',
        withCode(sentence.text),
        ' ',
        sentence.numbers.map(mark),
      ]),
    ),
    h('p', { class: 'label' }, words.chat.sources),
    h(
      'ol',
      { class: 'chat__sources' },
      citations.map(({ number, citation }) => {
        const lines =
          citation.lines.start === citation.lines.end
            ? String(citation.lines.start)
            : `${String(citation.lines.start)}-${String(citation.lines.end)}`;
        const text = `${citation.path}:${lines}`;
        const href = citationHref(lookup, citation);
        const attrs = {
          class: 'locator',
          'data-citation': citation.evidenceId,
          title:
            citation.quote === undefined
              ? `${citation.sourceId} ${text}`
              : `${citation.sourceId} ${text}: ${citation.quote}`,
        };
        return h(
          'li',
          { 'data-number': number },
          `[${String(number)}] `,
          href === undefined ? h('span', attrs, text) : h('a', { ...attrs, href }, text),
          citation.kind !== undefined && [
            ' ',
            h(
              'span',
              {
                class: 'chip',
                'data-kind': citation.kind,
                title: words.chat.kindMeaning[citation.kind],
              },
              words.chat.kind[citation.kind],
            ),
          ],
        );
      }),
    ),
  ];
}
