import type { Lookup } from '../src/lookup.ts';
import { keptCards, seenKey, sinceSeen } from '../src/seen.ts';
import { seenView } from '../src/views/projects.ts';
import { mount } from './mount.ts';

/**
 * What changed since this browser last showed the project (ADR 0083), said once when the page of
 * a project served among several opens, and what it shows now kept for the next time. What is
 * kept is in this browser only; a browser that keeps nothing is shown a first look.
 */
export function startSeen(root: HTMLElement, current: () => Lookup): () => void {
  const projects = current().data.projects;
  if (projects === undefined) return () => undefined;
  const key = seenKey(projects.current);
  let kept: string | null;
  try {
    kept = window.localStorage.getItem(key);
    window.localStorage.setItem(key, keptCards(projects.cards));
  } catch {
    kept = null;
  }
  const change = sinceSeen(kept, projects.cards);
  // The name the project is shown by, when it was given one (ADR 0083, decision 11).
  const shown =
    projects.list.find((project) => project.name === projects.current)?.title ?? projects.current;
  let open = true;
  const render = (): void => {
    root.replaceChildren(...(open ? [mount(seenView(current().words, shown, change))] : []));
  };
  root.addEventListener('click', (event) => {
    if (event.target instanceof Element && event.target.closest('[data-action="seen-close"]')) {
      open = false;
      render();
    }
  });
  render();
  return render;
}
