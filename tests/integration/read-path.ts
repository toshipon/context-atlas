import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import type {
  AnswerGiven,
  AtlasContext,
  ContextRequest,
  ExplorerData,
  NextQuestions,
  NextRequest,
  Progress,
  Review,
  SearchOutcome,
  SearchRequest,
  WalkLimits,
} from '@context-atlas/explorer';
import { READ_PATH } from '../go-programs.ts';

const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));

export const GENERATED_AT = '2026-11-27T00:00:00Z';

/** The fixtures: the name tests use, and the directory under `examples/`. */
export const FIXTURES = [
  ['aws', 'synthetic-aws-project'],
  ['research', 'synthetic-research-project'],
  ['code', 'synthetic-code-project'],
] as const;

/** What to ask about: the ground-truth index of a fixture, or files to index. */
export type Subject =
  { readonly fixture: string } | { readonly project: Readonly<Record<string, string>> };

/** The key the questions of tests are written with. A real one is random. */
export const LEARNING_KEY = '00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff';

/** One thing a learner, or a page for one, does. */
export type LearningStep =
  | { readonly answer: AnswerGiven & { readonly questionId: string } }
  | { readonly next: NextRequest }
  | { readonly review: { readonly now: string; readonly maxGaps: number } }
  | { readonly stale: Record<string, never> };

/** What a step came to, in the shape the explorer's own functions answer in. */
export type LearningStepAnswer =
  | Refused
  | {
      readonly ok: true;
      readonly correct: boolean;
      readonly box: number;
      readonly dueAt: string;
      readonly state: string;
    }
  | NextQuestions
  | Review
  | { readonly changed: readonly string[]; readonly withdrawn: readonly string[] };

interface Refused {
  readonly ok: false;
  readonly error: { readonly code: string; readonly message: string };
}

export interface ReadPathAnswer {
  /** The explorer data document of the index. */
  readonly document: ExplorerData;
  /** The limits of a walk when a request gives none. */
  readonly defaultLimits: WalkLimits;
  /** One answer per context asked for, in order. */
  readonly contexts: readonly ({ readonly ok: true; readonly context: AtlasContext } | Refused)[];
  /** One answer per search asked for, in order. */
  readonly searches: readonly (({ readonly ok: true } & SearchOutcome) | Refused)[];
  /** With `learning`: what each step came to, and the progress after the last. */
  readonly learning?: {
    readonly steps: readonly LearningStepAnswer[];
    readonly progress: Progress;
  };
}

/**
 * What the read path of the command line answers (`internal/tools/readpath`): the data
 * document of an index, and grounded contexts and searches over it.
 */
export function readPath(
  subject: Subject,
  asked: {
    readonly contexts?: readonly ContextRequest[];
    readonly searches?: readonly SearchRequest[];
    /** Writes the questions into the document, and takes a learner through some steps. */
    readonly learning?: {
      readonly key: string;
      readonly progress?: Progress;
      readonly steps?: readonly LearningStep[];
    };
  } = {},
): ReadPathAnswer {
  const request =
    'fixture' in subject
      ? { fixture: `examples/${subject.fixture}`, generatedAt: GENERATED_AT, ...asked }
      : { project: subject.project, generatedAt: GENERATED_AT, ...asked };
  const answer = execFileSync(READ_PATH, {
    cwd: REPOSITORY,
    input: JSON.stringify(request),
    encoding: 'utf8',
    maxBuffer: 1024 * 1024 * 1024,
  });
  return JSON.parse(answer) as ReadPathAnswer;
}
