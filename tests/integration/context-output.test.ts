import { spawnSync } from 'node:child_process';
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { buildBridgePrompt, type AtlasContext } from '@context-atlas/explorer';
import { ATLAS } from '../go-programs.ts';

/**
 * M5, the command line's half. `atlas context --json` on the AWS fixture prints the context
 * that is kept as a file for the explorer's tests, so the prompt kept next to it is the prompt
 * for what the command line prints. The command line is the program built from `cmd/atlas`.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-aws-project');
const GOLDEN = join(REPOSITORY, 'packages/explorer/test/golden');
const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';
const QUESTION = 'Why is backup retention 14 days, and what would raising it touch?';

let project: string;

function atlas(...argv: string[]): { exitCode: number | null; stdout: string } {
  const ran = spawnSync(ATLAS, [...argv, '--dir', project], { cwd: project, encoding: 'utf8' });
  return { exitCode: ran.status, stdout: ran.stdout };
}

beforeAll(async () => {
  project = await mkdtemp(join(tmpdir(), 'atlas-context-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  await mkdir(join(project, '.atlas'));
  await cp(
    join(FIXTURE, 'ground-truth/atlas-index.json'),
    join(project, '.atlas/atlas-index.json'),
  );
});

afterAll(async () => {
  await rm(project, { recursive: true, force: true });
});

const configure = (agentAccess: boolean) =>
  writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        { id: 'src:orders-repo', adapter: 'filesystem', description: 'Orders', agentAccess },
      ],
      domains: ['aws'],
    }),
  );

describe('atlas context --json on the AWS fixture (M5)', () => {
  it('prints the context the stored prompt was written from', async () => {
    await configure(false);
    const { exitCode, stdout } = atlas('context', QUESTION, '--seed', BACKUP_RETENTION, '--json');
    expect(exitCode).toBe(0);
    // What the command line puts before the context (ADR 0075): what it comes to, and what the
    // sources cost to read whole. The context is the rest.
    const { ok, summary, wholeSources, ...context } = JSON.parse(stdout) as AtlasContext & {
      ok: boolean;
      summary: unknown;
      wholeSources?: unknown;
    };
    expect(ok).toBe(true);
    expect(summary).toMatchObject({ answer: 'found' });
    expect(wholeSources).toBeUndefined();
    const stored = await readFile(join(GOLDEN, 'aws-backup-retention.context.json'), 'utf8');
    expect(`${JSON.stringify(context, null, 2)}\n`).toBe(stored);
    expect(buildBridgePrompt(context)).toBe(
      await readFile(join(GOLDEN, 'aws-backup-retention.prompt.txt'), 'utf8'),
    );
  });

  it('holds no text of a document, also when asked, unless the source is authorized', async () => {
    await configure(false);
    const plain = atlas('context', QUESTION, '--seed', BACKUP_RETENTION, '--json');
    expect(plain.stdout).not.toContain('untrustedText');
    expect(plain.stdout).not.toContain('Backup storage roughly doubles.');

    const refused = atlas(
      'context',
      QUESTION,
      '--seed',
      BACKUP_RETENTION,
      '--json',
      '--evidence-text',
    );
    expect(refused.stdout).toContain('source_not_authorized');
    expect(refused.stdout).not.toContain('untrustedText');
    expect(refused.stdout).not.toContain('Backup storage roughly doubles.');
  });

  it('quotes the text for an authorized source, and the prompt fences it', async () => {
    await configure(true);
    const { stdout } = atlas(
      'context',
      QUESTION,
      '--seed',
      BACKUP_RETENTION,
      '--json',
      '--evidence-text',
    );
    const context = JSON.parse(stdout) as AtlasContext;
    const quoted = context.evidenceText?.items.filter((item) => item.outcome === 'fetched') ?? [];
    expect(quoted).toHaveLength(20);
    expect(stdout).toContain('Backup storage roughly doubles.');

    const lines = buildBridgePrompt(context).split('\n');
    const open = lines.indexOf('<<<ATLAS-DATA');
    const close = lines.indexOf('ATLAS-DATA>>>');
    const holding = lines.flatMap((line, at) =>
      line.includes('Backup storage roughly doubles.') ? [at] : [],
    );
    expect(holding).toHaveLength(1);
    expect(holding.every((at) => at > open && at < close)).toBe(true);
  });
});
