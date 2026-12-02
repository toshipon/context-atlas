import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { ATLAS } from '../go-programs.ts';

/**
 * `scripts/release-evidence.ts` writes what a reviewer asks of a binary before it is allowed
 * (ADR 0072): the SBOM of its Go modules and of the pnpm packages of the repository, and the
 * SHA-256 of each file. It signs nothing and publishes nothing.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
let out: string;
let ran: ReturnType<typeof spawnSync>;

beforeAll(async () => {
  out = await mkdtemp(join(tmpdir(), 'atlas-evidence-'));
  ran = spawnSync(process.execPath, ['scripts/release-evidence.ts', '--out', out, ATLAS], {
    cwd: REPOSITORY,
    encoding: 'utf8',
  });
});

afterAll(async () => {
  await rm(out, { recursive: true, force: true });
});

interface Component {
  name: string;
  version: string;
  purl: string;
  scope?: string;
}
interface Bom {
  bomFormat: string;
  specVersion: string;
  components: Component[];
}

async function bom(name: string): Promise<Bom> {
  return JSON.parse(await readFile(join(out, name), 'utf8')) as Bom;
}

describe('the evidence of a release', () => {
  it('runs', () => {
    expect(ran.stderr).toBe('');
    expect(ran.status).toBe(0);
  });

  it('lists the Go modules and the toolchain of the binary', async () => {
    const go = await bom('sbom-go.cdx.json');
    expect(go.bomFormat).toBe('CycloneDX');
    const names = go.components.map((component) => component.name);
    expect(names).toContain('github.com/toshipon/context-atlas');
    expect(names).toContain('stdlib');
  });

  it('lists the pnpm packages, those only for development apart', async () => {
    const npm = await bom('sbom-pnpm.cdx.json');
    const vitest = npm.components.find((component) => component.name === 'vitest');
    expect(vitest?.purl).toMatch(/^pkg:npm\/vitest@\d/);
    expect(vitest?.scope).toBe('excluded');
    expect(npm.components.find((component) => component.name === 'rolldown')?.scope).toBe(
      'required',
    );
    expect(npm.components.length).toBeGreaterThan(20);
  });

  it('holds the SHA-256 of every file it names', async () => {
    const sums = (await readFile(join(out, 'SHA256SUMS'), 'utf8')).trim().split('\n');
    const binary = createHash('sha256')
      .update(await readFile(ATLAS))
      .digest('hex');
    expect(sums).toContain(`${binary}  atlas`);
    for (const name of ['sbom-go.cdx.json', 'sbom-pnpm.cdx.json']) {
      const hash = createHash('sha256')
        .update(await readFile(join(out, name)))
        .digest('hex');
      expect(sums).toContain(`${hash}  ${name}`);
    }
  });
});
