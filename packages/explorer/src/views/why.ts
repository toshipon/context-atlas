import { settingsOfFamily } from '../compare.ts';
import type { ClaimRecord, EntityRecord } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { placesOf } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { h, type VElement } from '../vnode.ts';
import { badge, claimLine, entityLine, entityRef, sectionView } from './common.ts';

/**
 * Why things are as they are (ADR 0027): the reasons the sources give, with their sources, and
 * the settings that differ between environments with no reason recorded, said as such. Nothing
 * here supplies a reason: a decision is shown as the record it is, a comment as an inference.
 */

/** The words the readers of configuration report a comment in (ADR 0024). */
const COMMENT = /^A comment on .+ says: /;
/** Relationships that tie something to the reason for it. */
const REASONED = new Set(['decided_by', 'justified_by', 'constrained_by']);

/** Decisions shown, with their reasons: what a newcomer reads of why, not every record. */
const REASONS_SHOWN = 6;
const UNEXPLAINED_SHOWN = 6;

/**
 * Words of how the documents of a repository are written and kept (ADR 0037): a decision whose
 * name or decision says one is the repository's upkeep, not a decision about the service. They
 * are matched where they stand; an ASCII word as a word.
 */
const UPKEEP =
  /書き方|文体|表記|執筆|文章|段落|見出し|書式|体裁|記述ルール|文書|ドキュメント|(?:^|[^a-z])(?:markdown|pandoc|textlint|lint|style ?guide|writing|wording|prose|docs?)(?:$|[^a-z])/i;

/** Whether a decision is about how the documents are written and kept, by its name or what it decided. */
export const isUpkeepDecision = (decision: EntityRecord): boolean =>
  UPKEEP.test(decision.name.normalize('NFKC')) ||
  UPKEEP.test(decision.description.normalize('NFKC'));

/** The claim of a decision that gives its reason: the context of a record, the paragraph of a section. */
export function reasonOf(
  lookup: Lookup,
  decision: EntityRecord,
): { claim: ClaimRecord; text: string } | undefined {
  const claims = lookup.claimsAbout(decision.id);
  const context = claims.find((claim) => claim.id === `claim:${decision.id}/context`);
  if (context !== undefined) {
    const text = context.statement.replace(/^Context: /, '');
    return { claim: context, text };
  }
  const paragraph = claims.find((claim) => claim.id === `claim:${decision.id}/text`);
  if (paragraph === undefined) return undefined;
  // The first sentence is what was decided; the rest of the paragraph says why.
  const rest = paragraph.statement.slice(decision.description.length).trim();
  return rest === '' ? undefined : { claim: paragraph, text: rest };
}

/** The decisions about the service, those a record confirms first, then what a section says. */
export function serviceDecisions(lookup: Lookup): EntityRecord[] {
  const rank = (decision: EntityRecord): number =>
    decision.status === 'confirmed_decision' ? 0 : decision.status === 'proposal' ? 2 : 1;
  return lookup
    .entitiesOfCoreType('decision')
    .filter((decision) => !isUpkeepDecision(decision))
    .sort((a, b) => rank(a) - rank(b) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

/** A decision on one line: what it is, what was decided, and why, with where it says so. */
function decisionLine(lookup: Lookup, decision: EntityRecord): VElement {
  const reason = reasonOf(lookup, decision);
  return h(
    'li',
    { 'data-why-decision': decision.id },
    entityLine(
      lookup,
      decision,
      h(
        'span',
        { class: 'description' },
        decision.description,
        reason !== undefined && [
          ' ',
          reason.claim.status === 'unknown'
            ? h(
                'span',
                { class: 'reason', 'data-why-reason': reason.claim.id },
                badge(lookup.words, 'unknown'),
                ' ',
                lookup.words.why.noReason,
              )
            : h(
                'span',
                { class: 'reason', 'data-why-reason': reason.claim.id },
                lookup.words.why.reason(reason.text),
              ),
        ],
      ),
    ),
  );
}

export const isComment = (claim: ClaimRecord): boolean =>
  claim.status === 'inference' &&
  COMMENT.test(claim.statement) &&
  !claim.statement.includes('is not repeated here');

function hasReason(lookup: Lookup, entityId: string): boolean {
  return (
    lookup.claimsAbout(entityId).some(isComment) ||
    lookup
      .relationshipsOf(entityId)
      .some((edge) => edge.from === entityId && REASONED.has(edge.type))
  );
}

export function whySection(lookup: Lookup): VElement {
  const { words } = lookup;
  const decisions = serviceDecisions(lookup);
  const upkeep = lookup.entitiesOfCoreType('decision').length - decisions.length;
  const comments = lookup.data.index.claims.filter(isComment);
  const reasons = decisions.length + comments.length;
  const places = placesOf(lookup);
  const unexplained = places.families.flatMap((family) =>
    settingsOfFamily(lookup, family)
      .filter((comparison) => comparison.rows[0]?.differs === true)
      .filter(
        (comparison) =>
          !(comparison.rows[0]?.cells ?? []).some(
            (cell) =>
              (cell.entity !== undefined && hasReason(lookup, cell.entity.id)) ||
              cell.settings.some((setting) => hasReason(lookup, setting.entity.id)),
          ),
      )
      .map((comparison) => ({ comparison, family })),
  );
  return sectionView(
    'why',
    words.why.title,
    h('p', { class: 'meaning' }, words.why.meaning),
    h('h3', {}, words.why.reasons),
    reasons === 0 && h('p', { class: 'notice' }, words.why.noReasons),
    h(
      'ul',
      { class: 'list' },
      decisions.slice(0, REASONS_SHOWN).map((decision) => decisionLine(lookup, decision)),
      comments
        .slice(0, Math.max(0, REASONS_SHOWN - decisions.length))
        .map((claim) => h('li', { 'data-why-comment': claim.id }, claimLine(lookup, claim))),
    ),
    reasons > REASONS_SHOWN &&
      h(
        'p',
        { class: 'more-link' },
        h(
          'a',
          { href: hrefOf({ page: 'decisions', from: 0 }) },
          words.why.moreReasons(reasons - REASONS_SHOWN),
        ),
      ),
    comments.length > 0 && h('p', { class: 'notice' }, words.why.comment),
    upkeep > 0 &&
      h(
        'p',
        { class: 'notice', 'data-why-upkeep': upkeep },
        h(
          'button',
          { type: 'button', 'data-action': 'jump', 'data-target': 'project' },
          words.why.upkeepElsewhere(upkeep),
        ),
      ),
    h('h3', {}, words.why.unexplained),
    h('p', { class: 'meaning' }, words.why.unexplainedMeaning),
    unexplained.length === 0 && h('p', { class: 'notice' }, words.why.noUnexplained),
    h(
      'ul',
      { class: 'list' },
      unexplained
        .slice(0, UNEXPLAINED_SHOWN)
        .map(({ comparison, family }) =>
          h(
            'li',
            { 'data-why-unexplained': comparison.entity.id },
            entityRef(words, comparison.entity, lookup),
            ' ',
            h('code', {}, family.path),
            ' ',
            badge(words, 'unknown'),
            ' ',
            h('span', { class: 'type' }, words.why.noReason),
            ' ',
            h(
              'a',
              { class: 'action-link', href: hrefOf({ page: 'compare', id: comparison.entity.id }) },
              words.overview.compareFamily,
            ),
          ),
        ),
    ),
  );
}
