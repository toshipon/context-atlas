import { writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { buildExplorerTemplate } from './template.ts';

/**
 * Where the command line keeps the explorer page it carries. The command line is written in Go
 * and embeds this file, so the file is kept in Git: the Go module then builds without Node.
 */
export const CARRIED_PAGE = fileURLToPath(
  new URL('../../../internal/explorerpage/explorer.template.html', import.meta.url),
);

// Run as a program (`pnpm explorer:build`), this writes the page. A test holds the file to what
// the sources build, so a change to the explorer is not finished until this has been run.
if (process.argv[1] === fileURLToPath(import.meta.url)) {
  await writeFile(CARRIED_PAGE, await buildExplorerTemplate());
  process.stdout.write('Wrote internal/explorerpage/explorer.template.html\n');
}
