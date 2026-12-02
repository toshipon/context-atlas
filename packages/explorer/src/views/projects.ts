/**
 * The projects of one server (ADR 0083): the switch in the bar of a page served among several, by
 * name, and the band that says what changed since this browser last showed the project. A page
 * of one project holds the names of the others and nothing else of them.
 */
import type { Words } from '../i18n/index.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import type { SeenChange, SeenCount } from '../seen.ts';
import { h, type Child, type VElement } from '../vnode.ts';

/** The links to the projects of the server, or nothing in a page of one project. */
export function projectSwitch(lookup: Lookup): Child {
  const projects = lookup.data.projects;
  if (projects === undefined) return null;
  const { words } = lookup;
  return h(
    'nav',
    { class: 'projects', 'data-projects': true, 'aria-label': words.projects.label },
    projects.list.map((project) =>
      h(
        'a',
        {
          class: 'projects__link',
          href: project.href,
          'aria-current': project.name === projects.current ? 'page' : undefined,
        },
        project.title ?? project.name,
      ),
    ),
  );
}

function label(words: Words, name: SeenCount): string {
  switch (name) {
    case 'decisions':
      return words.audit.decisions;
    case 'proposals':
      return words.audit.proposals;
    case 'conflicts':
      return words.audit.conflicts;
    case 'changed':
      return words.audit.changes;
    case 'fillable':
      return words.audit.unknowns;
  }
}

/** Where the records a count counts are listed, as its card links (Y4). */
function hrefOfCount(name: SeenCount): string {
  switch (name) {
    case 'decisions':
      return hrefOf({ page: 'decisions', from: 0 });
    case 'proposals':
      return hrefOf({ page: 'audit', section: 'proposals' });
    case 'conflicts':
      return hrefOf({ page: 'audit', section: 'conflicts' });
    case 'changed':
      return hrefOf({ page: 'audit', section: 'changes' });
    case 'fillable':
      return hrefOf({ page: 'audit', section: 'unknowns' });
  }
}

/** What changed in a project since this browser last showed it. */
export function seenView(words: Words, project: string, change: SeenChange): VElement {
  const said = words.projects;
  return h(
    'div',
    { class: 'seen', 'data-seen': change.kind },
    h('p', { class: 'seen__lead' }, said.since(project)),
    change.kind === 'first' && h('p', {}, said.first),
    change.kind === 'same' && h('p', {}, said.same),
    change.kind === 'changed' && [
      change.indexedAgain && h('p', {}, said.indexedAgain),
      change.counts.length > 0 &&
        h(
          'ul',
          { class: 'seen__counts' },
          change.counts.map((count) =>
            h(
              'li',
              {},
              h(
                'a',
                { href: hrefOfCount(count.name) },
                `${label(words, count.name)}${said.colon}${String(count.before)} → ${String(count.after)}`,
              ),
            ),
          ),
        ),
    ],
    h('button', { type: 'button', class: 'seen__close', 'data-action': 'seen-close' }, said.close),
  );
}
