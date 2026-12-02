import type { ExplorerData } from '../src/data.ts';
import { DATA_PATH, EVENTS_PATH, readServerEvent, type LiveState } from '../src/live.ts';
import type { Lookup } from '../src/lookup.ts';
import { liveView } from '../src/views/freshness.ts';
import { serverOf } from './chat.ts';
import { mount } from './mount.ts';

/** How long the page waits before it listens again to a server it lost. */
const AGAIN_MS = 5000;

/**
 * The word of a new page (ADR 0073): a page served by `atlas serve` listens to what the server
 * does, says it in a band while it indexes or when it failed, and, when a new page was built,
 * reads its data and has it drawn in place. A page that is a file listens to nothing.
 */
export function startLive(
  root: HTMLElement,
  current: () => Lookup,
  updated: (data: ExplorerData) => void,
): () => void {
  const toServer = serverOf(current);
  let live: LiveState = { state: 'watching' };
  // True after the server was lost: a new page may have been built meanwhile.
  let lost = false;
  const render = (): void => {
    const view = liveView(current().words, live);
    root.replaceChildren(...(view === false ? [] : [mount(view)]));
  };
  const show = (next: LiveState): void => {
    live = next;
    render();
  };

  const read = (): void => {
    toServer(DATA_PATH, { method: 'GET' })
      ?.then((response) => (response.ok ? response.json() : undefined))
      .then((value: unknown) => {
        const data = value as { format?: unknown } | undefined;
        if (data?.format === 1) updated(data as ExplorerData);
      })
      .catch(() => undefined);
  };

  const listen = (): void => {
    const heard = toServer(EVENTS_PATH, { method: 'GET' });
    if (heard === undefined) return;
    const line = (text: string): void => {
      if (text.trim() === '') return;
      let value: unknown;
      try {
        value = JSON.parse(text);
      } catch {
        return;
      }
      const event = readServerEvent(value);
      if (event?.kind === 'status') {
        show(event.live);
        if (lost) read();
        lost = false;
      }
      if (event?.kind === 'updated') read();
    };
    heard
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
      })
      .catch(() => undefined)
      .finally(() => {
        // A server that said it does not look ends the stream at once: nothing to wait for.
        if (live.state === 'off') return;
        lost = true;
        show({ state: 'unreachable' });
        setTimeout(listen, AGAIN_MS);
      });
  };

  render();
  listen();
  return render;
}
