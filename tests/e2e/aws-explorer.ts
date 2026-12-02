import { execFile } from 'node:child_process';
import { cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { ATLAS } from '../go-programs.ts';

const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-aws-project');

const run = promisify(execFile);

export interface WrittenExplorer {
  /** The `file://` address of the explorer page. */
  readonly url: string;
  remove(): Promise<void>;
}

/**
 * The explorer of the synthetic AWS fixture, written by the command line from the fixture's
 * ground-truth index into a directory of its own: how the explorer draws records, among them
 * some the pipeline does not make yet (ADR 0056). What a reader gets is `writeBuiltAwsExplorer`.
 */
export async function writeAwsExplorer(more: readonly string[] = []): Promise<WrittenExplorer> {
  const project = await mkdtemp(join(tmpdir(), 'atlas-e2e-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  await mkdir(join(project, '.atlas'));
  await cp(
    join(FIXTURE, 'ground-truth/atlas-index.json'),
    join(project, '.atlas/atlas-index.json'),
  );
  await writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        { id: 'src:orders-repo', adapter: 'filesystem', description: 'Orders (synthetic)' },
      ],
      domains: ['aws'],
    }),
  );
  await run(ATLAS, ['explore', '--dir', project, ...more]);
  return {
    url: pathToFileURL(join(project, '.atlas/explorer.html')).href,
    remove: () => rm(project, { recursive: true, force: true }),
  };
}

/**
 * The explorer of the synthetic AWS fixture as a reader gets it: the fixture's files, then
 * `atlas init`, `atlas index` and `atlas explore`. Nothing of the ground truth is read.
 */
export async function writeBuiltAwsExplorer(): Promise<WrittenExplorer & { project: string }> {
  const project = await mkdtemp(join(tmpdir(), 'atlas-e2e-built-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  for (const step of [['init'], ['index'], ['explore']]) {
    await run(ATLAS, [...step, '--dir', project]);
  }
  return {
    project,
    url: pathToFileURL(join(project, '.atlas/explorer.html')).href,
    remove: () => rm(project, { recursive: true, force: true }),
  };
}

/**
 * The explorer of the synthetic Azure fixture as a reader gets it, for Learning: its files hold
 * reasons in comments and a decision, and parts that connect, so it gives questions of every
 * kind a newcomer is asked (ADR 0086). The ground truth of the AWS fixture gives one.
 */
export async function writeLearningExplorer(): Promise<WrittenExplorer> {
  const project = await mkdtemp(join(tmpdir(), 'atlas-e2e-learning-'));
  await cp(join(REPOSITORY, 'examples/synthetic-azure-project/source'), project, {
    recursive: true,
  });
  for (const step of [['init'], ['index'], ['explore']]) {
    await run(ATLAS, [...step, '--dir', project]);
  }
  return {
    url: pathToFileURL(join(project, '.atlas/explorer.html')).href,
    remove: () => rm(project, { recursive: true, force: true }),
  };
}
