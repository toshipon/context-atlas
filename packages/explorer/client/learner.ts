import { EMPTY_PROGRESS, parseProgress, type Progress } from '../src/learning.ts';

/**
 * Where a learner's answers are kept in a browser: the storage of the page, under a name that
 * the data document gives. It is the one thing the explorer writes anywhere, and it stays on
 * this machine; the content security policy of the page allows no connection at all.
 *
 * A page opened from a file shares this storage with other pages opened from files. So what is
 * read from it is checked like any input, and what is written holds nothing of a source: IDs of
 * questions, fingerprints, and the answers. A browser that refuses storage leaves the answers in
 * memory, for as long as the page is open.
 */
export interface LearnerStore {
  /** False when the browser keeps nothing beyond this page. */
  readonly kept: boolean;
  read(): Progress;
  write(progress: Progress): void;
}

const keyOf = (storeId: string): string => `context-atlas:learning:${storeId}`;

export function openLearnerStore(storeId: string | undefined): LearnerStore {
  let memory: Progress = EMPTY_PROGRESS;
  let storage: Storage | undefined;
  const key = keyOf(storeId ?? '');
  try {
    // Reading the property itself throws where storage is switched off.
    storage = storeId === undefined ? undefined : window.localStorage;
    storage?.getItem(key);
  } catch {
    storage = undefined;
  }
  return {
    kept: storage !== undefined,
    read() {
      if (!storage) return memory;
      try {
        const stored = storage.getItem(key);
        return (stored === null ? undefined : parseProgress(JSON.parse(stored))) ?? memory;
      } catch {
        return memory;
      }
    },
    write(progress) {
      memory = progress;
      try {
        // The evidence a question rested on is named by paths of the sources. The command line
        // keeps it; a place other pages can read does not.
        const questions = progress.questions.map((entry) => ({ ...entry, evidenceIds: [] }));
        storage?.setItem(key, JSON.stringify({ ...EMPTY_PROGRESS, questions }));
      } catch {
        // Full, or refused: the answers stay in memory.
      }
    },
  };
}
