import { contextFor, type AtlasContext } from '../context.ts';
import type { Words } from '../i18n/index.ts';
import type { Lookup } from '../lookup.ts';
import { buildBridgePrompt } from '../prompt.ts';
import { h, type VElement } from '../vnode.ts';
import { icon } from './icons.ts';

/**
 * The context of the prompt for one entity: the bounded walk the page of the entity shows, with
 * the quoted text of its evidence when the document carries any.
 */
export function bridgeContext(
  lookup: Lookup,
  entityId: string,
  question: string,
): AtlasContext | undefined {
  const context = contextFor(lookup, { question, seedIds: [entityId] });
  const quoted = lookup.data.evidenceText;
  if (!context || !quoted) return context;
  return {
    ...context,
    evidenceText: {
      notice: quoted.notice,
      items: context.evidence.flatMap((item) => lookup.quoted(item.id) ?? []),
    },
  };
}

/** The Context Bridge prompt for a question about one entity. */
export function bridgePrompt(
  lookup: Lookup,
  entityId: string,
  question: string,
): string | undefined {
  const context = bridgeContext(lookup, entityId, question);
  return context && buildBridgePrompt(context, lookup.words);
}

/** Where a reader types a question about an entity and takes the prompt away. */
export function bridgePanel(lookup: Lookup, entityId: string): VElement {
  const quoted = lookup.data.evidenceText !== undefined;
  const { bridge } = lookup.words;
  return h(
    'form',
    { class: 'bridge', 'data-action': 'build-prompt', 'data-entity': entityId },
    h('p', {}, bridge.intro),
    h(
      'p',
      { class: 'callout', 'data-bridge-content': quoted ? 'evidence-text' : 'locators' },
      icon('note'),
      h('span', {}, quoted ? bridge.quoted : bridge.locators),
    ),
    h('label', { for: 'bridge-question' }, bridge.question),
    h('textarea', {
      id: 'bridge-question',
      name: 'question',
      rows: 2,
      placeholder: bridge.placeholder,
    }),
    h('button', { class: 'button--primary', type: 'submit' }, bridge.build),
    h('div', { 'data-region': 'prompt' }),
  );
}

/** The prompt, ready to copy. Shown as text in a field, never as a page. */
export function promptOutput(words: Words, prompt: string): VElement {
  const { bridge } = words;
  return h(
    'div',
    { class: 'prompt' },
    h(
      'p',
      { class: 'prompt__bar' },
      h('button', { type: 'button', 'data-action': 'copy-prompt' }, icon('copy'), bridge.copy),
      h('span', { 'data-region': 'copy-state', role: 'status' }),
      h('span', { class: 'notice' }, bridge.size(prompt.length, Math.ceil(prompt.length / 4))),
    ),
    h(
      'textarea',
      {
        'data-region': 'prompt-text',
        'aria-label': bridge.prompt,
        rows: 18,
        readonly: true,
        spellcheck: 'false',
      },
      prompt,
    ),
  );
}
