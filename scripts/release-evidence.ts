/**
 * What a reviewer asks of a build before it is allowed (ADR 0072): the SBOM of the Go modules
 * of each binary, the SBOM of the pnpm packages of the repository, and the SHA-256 of every
 * file, in CycloneDX 1.5 JSON and the format of `sha256sum`.
 *
 *   go build -trimpath -o dist/atlas ./cmd/atlas
 *   node scripts/release-evidence.ts --out dist/evidence dist/atlas
 *
 * It reads the binaries (`go version -m`) and the installed packages (`pnpm list`), and writes
 * into --out. It reaches no network, signs nothing and publishes nothing.
 */
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const REPOSITORY = fileURLToPath(new URL('../', import.meta.url));

interface Component {
  type: 'library' | 'application' | 'framework';
  name: string;
  version: string;
  purl: string;
  scope?: 'required' | 'excluded';
}

function bom(name: string, components: Component[]): string {
  const sorted = [...components].sort(
    (a, b) => a.purl.localeCompare(b.purl) || (a.scope ?? '').localeCompare(b.scope ?? ''),
  );
  const document = {
    bomFormat: 'CycloneDX',
    specVersion: '1.5',
    version: 1,
    metadata: { component: { type: 'application', name, version: '0.0.0' } },
    components: sorted,
  };
  return `${JSON.stringify(document, null, 2)}\n`;
}

/** The modules a Go binary was built from, as `go version -m` says, and its toolchain. */
function goComponents(binary: string): Component[] {
  const printed = execFileSync('go', ['version', '-m', binary], { encoding: 'utf8' });
  const components: Component[] = [];
  const toolchain = /:\s+go(\S+)/.exec(printed.split('\n')[0] ?? '')?.[1];
  if (toolchain) {
    components.push({
      type: 'framework',
      name: 'stdlib',
      version: toolchain,
      purl: `pkg:golang/stdlib@${toolchain}`,
    });
  }
  for (const line of printed.split('\n')) {
    const [kind, path, version] = line.trim().split('\t');
    if ((kind === 'mod' || kind === 'dep') && path && version) {
      components.push({
        type: 'library',
        name: path,
        version,
        purl: `pkg:golang/${path}@${encodeURIComponent(version)}`,
      });
    }
  }
  return components;
}

interface Listed {
  version?: string;
  dependencies?: Record<string, Listed>;
}
interface Workspace {
  dependencies?: Record<string, Listed>;
  devDependencies?: Record<string, Listed>;
}

/**
 * The packages pnpm installed for every workspace. What only a developer needs is `excluded`:
 * it is not part of what is built for a user. A package reached both ways is `required`.
 */
function pnpmComponents(): Component[] {
  const printed = execFileSync('pnpm', ['list', '-r', '--json', '--depth', 'Infinity'], {
    cwd: REPOSITORY,
    encoding: 'utf8',
    maxBuffer: 64 << 20,
  });
  const scopes = new Map<string, Component>();
  const walk = (tree: Record<string, Listed> | undefined, scope: 'required' | 'excluded') => {
    for (const [name, listed] of Object.entries(tree ?? {})) {
      if (!listed.version || listed.version.startsWith('link:')) {
        walk(listed.dependencies, scope);
        continue;
      }
      const purl = `pkg:npm/${name.replace('@', '%40')}@${listed.version}`;
      const known = scopes.get(purl);
      if (known && (known.scope === 'required' || scope === 'excluded')) {
        continue;
      }
      scopes.set(purl, { type: 'library', name, version: listed.version, purl, scope });
      walk(listed.dependencies, scope);
    }
  };
  for (const workspace of JSON.parse(printed) as Workspace[]) {
    walk(workspace.dependencies, 'required');
  }
  for (const workspace of JSON.parse(printed) as Workspace[]) {
    walk(workspace.devDependencies, 'excluded');
  }
  return [...scopes.values()];
}

async function sha256(file: string): Promise<string> {
  return createHash('sha256')
    .update(await readFile(file))
    .digest('hex');
}

async function main(argv: string[]): Promise<void> {
  const at = argv.indexOf('--out');
  if (at < 0 || !argv[at + 1]) {
    throw new Error('usage: node scripts/release-evidence.ts --out <directory> <binary>...');
  }
  const out = resolve(argv[at + 1] ?? '');
  const binaries = argv.filter((_, i) => i !== at && i !== at + 1).map((file) => resolve(file));
  if (binaries.length === 0) {
    throw new Error('name at least one binary built with go build -trimpath');
  }
  await mkdir(out, { recursive: true });
  const files: string[] = [];
  const goModules = new Map<string, Component>();
  for (const binary of binaries) {
    for (const component of goComponents(binary)) {
      goModules.set(component.purl, component);
    }
    const copy = join(out, basename(binary));
    if (copy !== binary) {
      await copyFile(binary, copy);
    }
    files.push(copy);
  }
  await writeFile(join(out, 'sbom-go.cdx.json'), bom('context-atlas', [...goModules.values()]));
  await writeFile(join(out, 'sbom-pnpm.cdx.json'), bom('context-atlas', pnpmComponents()));
  files.push(join(out, 'sbom-go.cdx.json'), join(out, 'sbom-pnpm.cdx.json'));
  const sums: string[] = [];
  for (const file of files) {
    sums.push(`${await sha256(file)}  ${basename(file)}`);
  }
  await writeFile(join(out, 'SHA256SUMS'), `${sums.join('\n')}\n`);
}

await main(process.argv.slice(2));
