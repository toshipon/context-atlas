import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { ExplorerData } from '../src/index.ts';

export const FIXTURE_NAMES = ['aws', 'research', 'code'] as const;
export type FixtureName = (typeof FIXTURE_NAMES)[number];

/** The data document of a fixture, as the read path writes it (kept in `golden/`). */
export async function loadData(name: FixtureName): Promise<ExplorerData> {
  const file = fileURLToPath(new URL(`./golden/${name}.data.json`, import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of the AWS fixture as a reader gets it: its files indexed by the command
 * line, not its ground truth (ADR 0056; `internal/integration`, `-update` writes it again).
 */
export async function loadBuiltAws(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/aws-built.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of the Azure fixture: a project in two environments that call three
 * modules, as the command line indexes it (`internal/integration`, `-update` writes it again).
 */
export async function loadEnvironments(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/azure.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of the workspace fixture: two repositories side by side and no README at
 * the top, as the command line indexes it (ADR 0026; `internal/integration`, `-update`).
 */
export async function loadWorkspace(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/workspace.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/** The tables of the workspace fixture, written by hand. */
export interface WorkspaceTruth {
  readonly projects: readonly {
    readonly readme: string;
    readonly name: string;
    readonly purpose: string | null;
  }[];
  readonly principles: readonly {
    readonly readme: string;
    readonly line: number;
    readonly text: string;
  }[];
  readonly decisionRecords: readonly { readonly path: string; readonly status: string }[];
  readonly modules: readonly {
    readonly path: string;
    readonly resources: Readonly<Record<string, string | null>>;
  }[];
  readonly environments: readonly { readonly path: string; readonly calls: readonly string[] }[];
}

export async function loadWorkspaceTruth(): Promise<WorkspaceTruth> {
  const file = fileURLToPath(
    new URL(
      '../../../examples/synthetic-workspace-project/ground-truth/documents.json',
      import.meta.url,
    ),
  );
  return JSON.parse(await readFile(file, 'utf8')) as WorkspaceTruth;
}

/**
 * The data document of the fixture of environment roots beside modules and an unrelated root
 * (`examples/synthetic-multi-environment-project`), written like the Azure fixture's.
 */
export async function loadMultiEnvironment(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/multienv.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/** What `ground-truth/environments.json` of that fixture says, written by hand. */
export interface EnvironmentTruth {
  readonly directories: Readonly<Record<string, 'environment' | 'root' | 'module'>>;
  readonly families: readonly (readonly string[])[];
  readonly settings: readonly {
    readonly entity: string;
    readonly cells: Readonly<
      Record<
        string,
        {
          readonly state: 'set' | 'default' | 'absent';
          readonly by?: string;
          readonly declaration?: string;
          readonly unused?: boolean;
        }
      >
    >;
  }[];
  readonly familySettings: {
    readonly differ: readonly string[];
    readonly same: readonly string[];
    readonly onlyInSome: Readonly<Record<string, readonly string[]>>;
  };
}

export async function loadEnvironmentTruth(): Promise<EnvironmentTruth> {
  const file = fileURLToPath(
    new URL(
      '../../../examples/synthetic-multi-environment-project/ground-truth/environments.json',
      import.meta.url,
    ),
  );
  return JSON.parse(await readFile(file, 'utf8')) as EnvironmentTruth;
}

/**
 * The data document of the multi-cloud fixture, with the components of its five environments and
 * explanations the fake provider wrote in English and Japanese (ADR 0027).
 */
export async function loadMultiCloud(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/multicloud.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of the module-instances fixture: three environments that call 31 modules
 * more than 100 times, as the command line indexes it (ADR 0028; `internal/integration`,
 * `-update`).
 */
export async function loadInstances(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/instances.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of the big-picture fixture (ADR 0029): a workspace whose documents are
 * named for the features of the service, with the explanations the fake writes in Japanese.
 */
export async function loadBigPicture(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/bigpicture.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/**
 * The data document of one root applied with a variable file per environment
 * (`examples/synthetic-variable-files-project`, ADR 0060), written like the Azure fixture's.
 */
export async function loadVariableFiles(): Promise<ExplorerData> {
  const file = fileURLToPath(new URL('./golden/variablefiles.data.json', import.meta.url));
  return JSON.parse(await readFile(file, 'utf8')) as ExplorerData;
}

/** What `ground-truth/environments.json` of that fixture says, written by hand. */
export interface VariableFilesTruth {
  readonly family: string;
  readonly environments: Readonly<Record<string, string>>;
  readonly settings: readonly {
    readonly entity: string;
    readonly differs: boolean;
    readonly cells: Readonly<
      Record<
        string,
        { readonly state: 'set' | 'default'; readonly by?: string; readonly declaration?: string }
      >
    >;
    readonly reasons: readonly { readonly entity: string; readonly status: string }[];
  }[];
}

export async function loadVariableFilesTruth(): Promise<VariableFilesTruth> {
  const file = fileURLToPath(
    new URL(
      '../../../examples/synthetic-variable-files-project/ground-truth/environments.json',
      import.meta.url,
    ),
  );
  return JSON.parse(await readFile(file, 'utf8')) as VariableFilesTruth;
}
