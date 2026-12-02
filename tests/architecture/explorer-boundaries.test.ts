import { readdir, readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

// Names of specific domains and source systems. The explorer shows whatever vocabulary the data
// document carries and knows none itself (ADR 0006). `internal/archtest` holds the Go core to
// the same list.
const DOMAIN_VOCABULARY =
  /\b(aws|amazon|terraform|hcl|rds|s3|ec2|git|github|gitlab|jira|confluence)\b/i;

// The explorer runs in a browser from a file. It is the one part written in TypeScript: the
// index, search and the command line are written in Go (ADR 0010). It reads one JSON document
// and takes no code from what builds an index (`docs/explorer-contract.md`).
describe('explorer', () => {
  const EXPLORER = fileURLToPath(new URL('../../packages/explorer/', import.meta.url));

  async function filesOf(directory: string): Promise<string[]> {
    const entries = await readdir(`${EXPLORER}${directory}`, { recursive: true });
    return entries.filter((entry) => entry.endsWith('.ts')).map((entry) => `${directory}/${entry}`);
  }

  it('imports nothing but its own files in what runs in the browser', async () => {
    const files = [...(await filesOf('src')), ...(await filesOf('client'))].sort();
    expect(files.length).toBeGreaterThan(15);
    const offences: string[] = [];
    for (const file of files) {
      const text = await readFile(`${EXPLORER}${file}`, 'utf8');
      for (const match of text.matchAll(/\bfrom\s+'([^']+)'|\bimport\s*\(\s*'([^']+)'/g)) {
        const specifier = match[1] ?? match[2] ?? '';
        if (!specifier.startsWith('./') && !specifier.startsWith('../')) {
          offences.push(`${file}: ${specifier}`);
        }
        if (specifier.includes('/build/')) offences.push(`${file}: ${specifier}`);
      }
    }
    expect(offences).toEqual([]);
  });

  it('depends on no other package of this repository', async () => {
    const manifest = JSON.parse(await readFile(`${EXPLORER}package.json`, 'utf8')) as {
      dependencies?: Record<string, string>;
    };
    expect(Object.keys(manifest.dependencies ?? {})).toEqual(['rolldown']);
  });

  it('mentions no specific domain or source system', async () => {
    const offences: string[] = [];
    for (const file of [...(await filesOf('src')), ...(await filesOf('client'))]) {
      const lines = (await readFile(`${EXPLORER}${file}`, 'utf8')).split('\n');
      lines.forEach((line, index) => {
        if (DOMAIN_VOCABULARY.test(line)) offences.push(`${file}:${String(index + 1)}`);
      });
    }
    expect(offences).toEqual([]);
  });
});
