/**
 * The JSON document the explorer reads (`docs/explorer-contract.md`). These types are the
 * explorer's own description of its input: it imports nothing from the packages that build an
 * index, because it must keep working when something else writes this document.
 */
import type { LearningData } from './learning.ts';

export const CLAIM_STATUSES = [
  'confirmed_fact',
  'confirmed_decision',
  'proposal',
  'inference',
  'conflict',
  'unknown',
] as const;
export type ClaimStatus = (typeof CLAIM_STATUSES)[number];

/** The types every index may use. A domain type says which of these it extends, if any. */
export const CORE_ENTITY_TYPES = [
  'project',
  'requirement',
  'component',
  'resource',
  'configuration',
  'decision',
  'constraint',
  'risk',
  'issue',
  'capability',
] as const;
export type CoreEntityType = (typeof CORE_ENTITY_TYPES)[number];

/** The relationship type that says one entity is contained in another. */
export const PART_OF = 'part_of';

export interface Locator {
  readonly sourceId: string;
  /** Relative to the source. Never absolute. */
  readonly path: string;
  readonly lines?: { readonly start: number; readonly end: number };
}

export type Availability = 'available' | 'stale' | 'inaccessible';

export interface SourceRecord {
  readonly id: string;
  readonly adapter: string;
  readonly description: string;
  readonly availability: 'available' | 'inaccessible';
}

/** An evidence record as the document holds it: without the content hash. */
export interface EvidenceRecord {
  readonly id: string;
  readonly locator: Locator;
  readonly revision: string;
  readonly capturedAt: string;
  readonly summary?: string;
  readonly availability: Availability;
  /** The index holds no hash of the lines: a secret was detected in them (ADR 0189). */
  readonly unverifiable?: true;
}

interface AssertionFields {
  readonly id: string;
  readonly status: ClaimStatus;
  readonly evidenceIds: readonly string[];
  readonly confidence: number;
  readonly assertedBy: { readonly kind: 'human' | 'extractor' | 'agent'; readonly id: string };
  readonly createdAt: string;
  readonly updatedAt: string;
}

export interface EntityRecord extends AssertionFields {
  readonly type: string;
  readonly name: string;
  readonly description: string;
  readonly configPath?: string;
}

export interface RelationshipRecord extends AssertionFields {
  readonly type: string;
  readonly from: string;
  readonly to: string;
}

export interface ClaimRecord extends AssertionFields {
  readonly subjectIds: readonly string[];
  readonly statement: string;
}

export type AssertionRecord = EntityRecord | RelationshipRecord | ClaimRecord;

export interface IndexJson {
  readonly schemaVersion: 1;
  readonly sources: readonly SourceRecord[];
  readonly evidence: readonly EvidenceRecord[];
  readonly entities: readonly EntityRecord[];
  readonly relationships: readonly RelationshipRecord[];
  readonly claims: readonly ClaimRecord[];
}

export interface DomainJson {
  readonly id: string;
  readonly version: string;
  readonly description: string;
  readonly entityTypes: readonly {
    readonly name: string;
    readonly extends?: CoreEntityType;
    readonly description: string;
    /** Hints for drawing. The colour is `#` and six lower-case hex digits. */
    readonly visualization?: {
      readonly group?: string;
      readonly shape?: string;
      readonly color?: string;
    };
  }[];
  readonly relationshipTypes: readonly { readonly name: string; readonly description: string }[];
}

export type GapKind =
  'unknown' | 'conflict' | 'insufficient_evidence' | 'stale_evidence' | 'inaccessible_evidence';

/** Something a reader must know is missing, disputed or uncheckable. */
export interface Gap {
  readonly kind: GapKind;
  /** A record for the first three kinds; an evidence record for the last two. */
  readonly recordId: string;
}

export type QuotedEvidence =
  | {
      readonly evidenceId: string;
      readonly outcome: 'fetched' | 'stale';
      readonly untrustedText: string;
    }
  | {
      readonly evidenceId: string;
      readonly outcome: 'withheld' | 'inaccessible' | 'skipped';
      readonly reason: string;
    };

export interface EvidenceText {
  readonly notice: string;
  readonly items: readonly QuotedEvidence[];
}

export interface SourceLink {
  /** A relative URL of the source's root, ending in `/`. */
  readonly base: string;
  /** Path prefixes of locators that do not name a file, and so get no link. */
  readonly notFiles: readonly string[];
}

/** One element of an icon: a shape, a group or a gradient, with what draws it. */
export interface IconElement {
  readonly tag: string;
  readonly attrs: Readonly<Record<string, string>>;
  readonly children: readonly IconElement[];
}

export interface IconShape {
  readonly viewBox: string;
  readonly elements: readonly IconElement[];
}

/** The icons of a pack on the machine that wrote the page (ADR 0020). */
export interface IconsData {
  /** By the type the pack gives the icon for. */
  readonly shapes: Readonly<Record<string, IconShape>>;
  /** Entity ID to the key of its icon in `shapes`. */
  readonly entities: Readonly<Record<string, string>>;
}

/** A name and how many. */
export interface CountJson {
  readonly name: string;
  readonly count: number;
}

/** The relationships from one component, or one family, to another (ADR 0027). */
export interface FlowJson {
  readonly from: string;
  readonly to: string;
  readonly count: number;
  /** By relationship type, and by status, most first. */
  readonly types: readonly CountJson[];
  readonly statuses: readonly CountJson[];
  /** The first relationships, for a reader to follow. */
  readonly relationshipIds: readonly string[];
}

/** The resources of the module calls or stacks that are one thing, in one environment. */
export interface ComponentJson {
  readonly id: string;
  /** The same component in another environment has the same key. */
  readonly key: string;
  /** The module calls or stacks it was made of; none for what an environment declares itself. */
  readonly instances: readonly { readonly name: string; readonly id: string }[];
  readonly family: string;
  readonly resources: readonly string[];
  readonly resourceTypes: readonly CountJson[];
}

export interface ArchitectureEnvironment {
  readonly id: string;
  readonly sourceId: string;
  readonly path: string;
  readonly name: string;
  /** The revision most of its evidence was read at. */
  readonly revision: string;
  readonly resources: number;
  /** True when it has more components than `maxBoxes`: it is drawn by family. */
  readonly byFamily: boolean;
  readonly components: readonly ComponentJson[];
  readonly flows: readonly FlowJson[];
  readonly groups: readonly {
    readonly family: string;
    readonly components: readonly string[];
    readonly resources: number;
  }[];
  /** Flows between families, by the family names. */
  readonly groupFlows: readonly FlowJson[];
  /** The shared places its components are declared in. */
  readonly shared: readonly string[];
}

/** The components of every environment, worked out from the index by a rule (ADR 0027). */
export interface ArchitectureData {
  readonly notice: string;
  readonly maxBoxes: number;
  /** The families, in the order they are drawn. */
  readonly families: readonly string[];
  readonly environments: readonly ArchitectureEnvironment[];
}

export interface CitationJson {
  readonly evidenceId: string;
  readonly sourceId: string;
  readonly path: string;
  readonly lines: { readonly start: number; readonly end: number };
  /** What the sentence rests on, copied from those lines (ADR 0029). */
  readonly quote?: string;
}

export type ExplanationKind =
  | 'project'
  | 'component'
  | 'architecture'
  | 'environments'
  | 'pointers'
  | 'feature'
  | 'wiki-page'
  | 'wiki-section'
  | 'role'
  | 'decision-title'
  | 'decision-line';

/** A sentence a model wrote, with the lines it cites. */
export interface SentenceJson {
  readonly text: string;
  readonly citations: readonly CitationJson[];
  /** Of a page of the wiki: the heading of its section and its paragraph, from 1 (ADR 0039). */
  readonly heading?: string;
  readonly paragraph?: number;
}

/** What a model wrote for one subject, kept only where every sentence cites (ADR 0027). */
export interface ExplanationJson {
  readonly kind: ExplanationKind;
  /** The component's key for a component; empty for the others. */
  readonly subject: string;
  readonly title: string;
  readonly language: string;
  /** Always an inference: generated text is never a fact and never evidence. */
  readonly status: 'inference';
  readonly generatedBy: { readonly kind: 'agent'; readonly id: string };
  readonly generatedAt: string;
  readonly sentences: readonly SentenceJson[];
  /** Sentences the model proposed, and how many of them the check dropped. */
  readonly proposed: number;
  readonly dropped: number;
  /** Present when what it was written from changed, or can no longer be read. */
  readonly stale?: 'changed' | 'unreadable' | 'missing';
  /**
   * When it is stale: the documents it was written from whose lines changed, can no longer be
   * read or are gone, each once. Absent in a document written before.
   */
  readonly changedSources?: readonly { readonly sourceId: string; readonly path: string }[];
  /**
   * Of a feature the rules could not decide: what the model said its documents are, kept only
   * with a reason that passed the check (ADR 0031). An inference.
   */
  readonly verdict?: 'feature' | 'operator' | 'mechanism' | 'rule' | 'procedure' | 'technical';
  /** Of a mechanism: the feature the model said it works for, named in a line it cites. */
  readonly partOf?: string;
}

export interface ExplanationsData {
  readonly notice: string;
  readonly items: readonly ExplanationJson[];
  /** What the last run could not explain (ADR 0029). Absent in a document written before. */
  readonly gaps?: readonly ExplanationGap[];
}

/** An explanation a run planned and could not write: left out by a limit, or failed. */
export interface ExplanationGap {
  readonly kind: ExplanationKind;
  readonly subject: string;
  readonly language: 'en' | 'ja';
  readonly reason:
    | 'max_tokens'
    | 'max_requests'
    | 'max_files'
    | 'nothing_readable'
    | 'provider_error'
    | 'invalid_response';
  readonly detail?: 'empty' | 'too_long' | 'not_json' | 'schema' | 'timeout' | 'failed';
}

/** The kinds of page of the wiki (ADR 0039). */
export type WikiPageKind =
  | 'overview'
  | 'architecture'
  | 'flows'
  | 'flow'
  | 'features'
  | 'feature'
  | 'data'
  | 'operations'
  | 'glossary';

/** A page of the wiki, as the command line plans it from the records. */
export interface WikiPageJson {
  readonly id: string;
  readonly number: string;
  readonly kind: WikiPageKind;
  /** The name of the record a page of a flow or a feature is about. */
  readonly title?: string;
  readonly subject?: string;
  readonly parent?: string;
  /** Of a page of a feature: who uses it (ADR 0041). */
  readonly audience?: 'user' | 'operator';
  readonly children: readonly string[];
  readonly related: readonly string[];
  readonly records: readonly string[];
  readonly evidence: readonly string[];
  /** Of a page of a command of the README: its packages, files, tests and decision records (ADR 0115). */
  readonly command?: {
    readonly packages: readonly string[];
    readonly files: readonly string[];
    readonly tests: readonly string[];
    readonly decisions: readonly string[];
  };
}

/** The layers of the drawing of the system, in the order they are drawn. */
/** What a layer of a drawing of the code is, in the words of the page (ADR 0055). */
export type WikiLayerNamed =
  'commands' | 'processing' | 'core' | 'storage' | 'shared' | 'environments' | 'modules';

export type WikiRole =
  'users' | 'edge' | 'gateway' | 'apps' | 'messaging' | 'data' | 'external' | 'other' | 'support';

/** The drawing of the system by its parts (ADR 0039). */
export interface WikiArchitectureJson {
  /** A flowchart the documents draw, or worked out from the records; empty when none. */
  readonly source: 'document' | 'records' | 'code' | '';
  /** Every resource its own box, because the parts are few (ADR 0077). */
  readonly level?: 'resources';
  readonly diagram?: string;
  readonly layers: readonly {
    readonly id: string;
    readonly role: WikiRole;
    readonly title?: string;
    /** Of a drawing of the code: what the layer is (ADR 0055). */
    readonly named?: WikiLayerNamed;
  }[];
  readonly boxes: readonly {
    readonly id: string;
    readonly label: string;
    readonly detail?: string;
    readonly layer: string;
    readonly records: readonly string[];
    readonly evidence: readonly string[];
    readonly component?: string;
    /** Of a box that stands for several of the drawing: how many (ADR 0040). */
    readonly members?: number;
    /** Of such a box no name of the document says: the kind they are of (ADR 0042). */
    readonly kind?: string;
    /** Of a box that stands for a whole layer: the kinds of what it holds (ADR 0043). */
    readonly kinds?: readonly string[];
    /** Of a part of a drawing of the code: the claim of what it is for (ADR 0081). */
    readonly role?: string;
    /**
     * Whether the sources contradict the record the box stands for or a part of it (a claim or a
     * relationship of status conflict); the Mermaid of the wiki and draw.io mark the same.
     */
    readonly contradicted?: boolean;
  }[];
  readonly arrows: readonly {
    readonly from: string;
    readonly to: string;
    readonly label?: string;
    /** Of an arrow worked out from the records: what it carries, by what it reaches. */
    readonly carries?:
      'request' | 'message' | 'data' | 'cache' | 'file' | 'https' | 'webhook' | 'command';
    /** Of an arrow of a drawing by resource: the types of the relationships recorded between its ends (ADR 0079). */
    readonly relations?: readonly string[];
    /** Something goes the other way along it too (ADR 0045). */
    readonly both?: boolean;
    /** Of an arrow of a drawing by resource: every relationship it stands for is an inference (ADR 0091). */
    readonly inferred?: boolean;
    /** Of an arrow of a rule that lets in (a type ending in `allows`): the ports its settings state (ADR 0119). */
    readonly ports?: readonly string[];
    /** Of the same: the protocols its settings state (ADR 0125). */
    readonly protocols?: readonly string[];
    /**
     * Of an arrow a rule is said on rather than drawn as a box (ADR 0125): the record of the rule.
     * The arrow goes from what the rule lets in to what it is attached to.
     */
    readonly rule?: string;
    readonly records: readonly string[];
    readonly evidence: readonly string[];
  }[];
}

/** A flow as its page draws it: messages between participants, or steps. */
export interface WikiFlowJson {
  readonly page: string;
  readonly flow: string;
  readonly kind: 'sequence' | 'steps';
  readonly feature?: string;
  readonly participants: readonly string[];
  readonly steps: readonly {
    readonly text: string;
    readonly evidenceId: string;
    readonly from?: number;
    readonly to?: number;
  }[];
}

/** The wiki of the project (ADR 0039). */
export interface WikiJson {
  readonly notice: string;
  readonly pages: readonly WikiPageJson[];
  /** The containers of the system (C4 level 2, ADR 0045). */
  readonly architecture: WikiArchitectureJson;
  /** The parts of operations, apart from the containers: support, layers of no role (ADR 0045). */
  readonly operations?: WikiArchitectureJson;
  /**
   * The system in its context (C4 level 1, ADR 0045): those who use it and the systems outside;
   * an arrow to or from `system` is to or from the system.
   */
  readonly context?: WikiArchitectureJson;
  /** The drawing as the document draws it, when the one shown stands for it with fewer boxes. */
  readonly architectureDetail?: WikiArchitectureJson;
  readonly flows: readonly WikiFlowJson[];
  /** The flows that are procedures of operations. */
  readonly procedures: readonly string[];
  /** What page 6 says of the environments (ADR 0091); absent when there is no root. */
  readonly environments?: WikiEnvironmentsJson;
}

/** A state of a cell of a comparison, as `compare.ts` names them. */
export type WikiCellState = 'set' | 'default' | 'unset' | 'unknown' | 'absent' | 'records';

/** Why a root is not an environment (ADR 0091). */
export type WikiApartReason = 'named' | 'standalone' | 'source-root' | 'alone' | 'no-sign';

/**
 * The environments as the command line plans them (ADR 0091): each family, the settings whose
 * values differ between its environments, with the claims of each cell and the records that say
 * why; the roots that are not environments and why; the environments and the modules they call.
 */
export interface WikiEnvironmentsJson {
  readonly families: readonly {
    readonly path: string;
    readonly environments: readonly {
      readonly sourceId: string;
      readonly path: string;
      readonly name: string;
    }[];
    readonly rows: readonly {
      readonly entity: string;
      readonly label: string;
      readonly cells: readonly {
        readonly state: WikiCellState;
        readonly claims: readonly string[];
        /**
         * Of an environment that calls the module and passes it nothing: the default of the
         * module's declaration applies, which `claims` say (ADR 0183).
         */
        readonly fromModule?: true;
      }[];
      readonly reasons: readonly {
        readonly entity: string;
        readonly status: ClaimRecord['status'];
        readonly records: readonly string[];
      }[];
    }[];
  }[];
  readonly apart: readonly {
    readonly sourceId: string;
    readonly path: string;
    readonly reason: WikiApartReason;
  }[];
  readonly drawing?: WikiArchitectureJson;
}

/** What a source was read at, as the evidence of the index says (ADR 0073). */
export interface FreshnessSourceJson {
  readonly id: string;
  /** Read over the network: what it holds is as it was fetched at `capturedAt`. */
  readonly remote: boolean;
  /** The version most of its evidence was read at, for a source that has versions. */
  readonly revision?: string;
  /** A file differed from that version when it was read. */
  readonly dirty?: true;
  /** The latest time any of its evidence was read. */
  readonly capturedAt?: string;
  /** When a remote source was last read to the end (ADR 0078). */
  readonly fetchedAt?: string;
  /** A remote source not read to the end for longer than `staleDays`, or never. */
  readonly stale?: true;
}

/** The documents that changed in the sources since the index was written. */
export interface FreshnessChangesJson {
  readonly listed: number;
  readonly unchanged: number;
  readonly changed: number;
  readonly added: number;
  readonly removed: number;
  /** Documents of sources that were not asked: remote ones, without the network. */
  readonly notAsked: number;
}

export interface FreshnessJson {
  readonly indexedAt?: string;
  readonly sources: readonly FreshnessSourceJson[];
  /** Absent when what changed could not be told. */
  readonly changes?: FreshnessChangesJson;
  /** After how many days a remote source is out of date; absent without a remote source. */
  readonly staleDays?: number;
}

/** What a change of a file reaches, as `atlas impact` says it (the ninth interviews). */
export interface FileImpactJson {
  readonly counts: { readonly code: number; readonly test: number; readonly document: number };
  readonly complete: boolean;
  /** Why the counts are a lower bound: `limit`, `gap`, `not_analysed` or another reason. */
  readonly incomplete: readonly string[];
  /** The tests to look at first, at most three, each with why (`uses`, `imports`, …). */
  readonly firstTests: readonly {
    readonly id: string;
    readonly why: string;
    readonly distance: number;
    readonly uses?: string;
    readonly through?: string;
  }[];
}

export interface ExplorerData {
  readonly format: 1;
  readonly generatedAt: string;
  readonly index: IndexJson;
  readonly domains: readonly DomainJson[];
  /** Every gap of the index, worked out by whoever wrote the document. */
  readonly gaps: readonly Gap[];
  readonly answeringRules: readonly string[];
  /** Where a source is on this machine, for sources a local link may be shown for. */
  readonly sourceLinks: Readonly<Record<string, SourceLink>>;
  /**
   * Groups of words search reads as answering each other: the two languages of a project, the
   * names a service goes by (ADR 0074). Absent in a document written before there were any.
   */
  readonly searchVocabulary?: readonly (readonly string[])[];
  /** The questions of the project. Absent in a document written before there were any. */
  readonly learning?: LearningData;
  /** Present only when the document was written with evidence text. */
  readonly evidenceText?: EvidenceText;
  /** Present only in a page written by `atlas explore --icons`. */
  readonly icons?: IconsData;
  /** The components of each environment. Absent in a document written before there were any. */
  readonly architecture?: ArchitectureData;
  /** What a model wrote, after the citation check. Absent when `atlas summarize` was not run. */
  readonly explanations?: ExplanationsData;
  /**
   * The families of environments a configuration names, by source: the name of each family and
   * the directories of its environments (ADR 0025). Present only for sources that name them.
   */
  readonly environments?: Readonly<Record<string, Readonly<Record<string, readonly string[]>>>>;
  /**
   * The files of values a source holds and does not read, because its configuration does not ask
   * for them (ADR 0084). Absent when there is none, or in a document written before.
   */
  readonly unreadValueFiles?: readonly { readonly sourceId: string; readonly path: string }[];
  /**
   * The module calls whose module is fetched from another repository, with that repository, the
   * directory in it and the version it is fixed at (empty when none is). Absent when there is
   * none, or in a document written before.
   */
  readonly remoteModules?: readonly {
    readonly id: string;
    readonly repository: string;
    readonly path: string;
    readonly ref: string;
  }[];
  /**
   * The value of each variable of a directory that an environment calls from a remote
   * repository, in each environment, by the ID of the variable, as `atlas impact` says it (the
   * ninth interviews). Absent when there is none, or in a document written before.
   */
  readonly environmentValues?: Readonly<Record<string, readonly EnvironmentValueJson[]>>;
  /**
   * What a change of each file of code reaches, by the ID of the file, as `atlas impact` says it
   * (the ninth interviews). Absent when no file is of code, or in a document written before.
   */
  readonly impacts?: Readonly<Record<string, FileImpactJson>>;
  /**
   * The categories of features in the order a reader is shown them, with who each is for
   * (ADR 0030). Absent when the index records none, or in a document written before.
   */
  readonly featureCategories?: readonly FeatureCategoryJson[];
  /**
   * The feature each record a model judged to be a mechanism works for, by strong evidence or
   * by the model's cited word (ADR 0033). Absent when there is none.
   */
  /** The wiki: its pages and its diagrams (ADR 0039). Absent in a document written before. */
  readonly wiki?: WikiJson;
  /**
   * How fresh the index is (ADR 0073): when it was written, what each source was read at, and
   * what changed since. Absent in a document written before.
   */
  readonly freshness?: FreshnessJson;
  /**
   * Present only in a page served by `atlas serve`: the key its questions are asked with
   * (ADR 0048). A page that is a file has no server to ask.
   */
  readonly chat?: { readonly key: string };
  /**
   * Present only in a page served by `atlas serve --lang`: the language it opens in when neither
   * its address nor the viewer's switch names one.
   */
  readonly language?: string;
  /**
   * Present only in a page `atlas serve --projects` serves (ADR 0083): which project it is, the
   * path its requests go under, the projects to switch to by name, and its own cards.
   */
  readonly projects?: ProjectsJson;
  /**
   * What is open, with what bears on each, and when the last run was (ADR 0077). Absent in a
   * document written before.
   */
  readonly audit?: AuditJson;
  readonly featureParents?: readonly {
    readonly id: string;
    readonly parentId: string;
    readonly by: 'name' | 'heading' | 'list' | 'model';
    readonly evidenceId?: string;
  }[];
}

/** A category of features, as the command line orders them (ADR 0030). */
export interface FeatureCategoryJson {
  readonly id: string;
  readonly name: string;
  /** Whether a user reaches its features, or it is of how the system is built, or neither. */
  readonly audience: 'user' | 'other' | 'technical';
  readonly features: number;
}

/** What is open in the index, as the command line works it out (ADR 0077). */
export interface AuditJson {
  /** When the run that wrote the index was. Absent when the state of the run is not known. */
  readonly lastRun?: {
    readonly at: string;
    readonly mode: 'full' | 'update';
    /** The values of settings the run changed (ADR 0172); absent in a page written before. */
    readonly values?: readonly ValueChangeJson[];
    /** The reasons that may be out of date (ADR 0176); absent when none is. */
    readonly staleReasons?: readonly StaleReasonJson[];
    /** What changed under the conditions to look at a decision again (ADR 0192); absent when none. */
    readonly revisit?: readonly RevisitJson[];
  };
  /**
   * The comments next to a flag that say it is on where its value is false, or the other way: to
   * be checked (ADR 0183). `from` is what the comment says, `to` the value. Absent when none is.
   */
  readonly atOdds?: readonly StaleReasonJson[];
  /**
   * How many comments next to a flag read as neither on nor off, or as both, and were not checked
   * against its value (the ninth interviews). Absent when none is.
   */
  readonly commentsNotRead?: number;
  readonly items: readonly AuditItemJson[];
}

/**
 * A value of a setting a run changed (ADR 0172): where its line is, the setting, and what it was
 * and is, or, for a value that is withheld, only that it changed.
 */
export interface ValueChangeJson {
  readonly claimId: string;
  readonly at: string;
  readonly setting: string;
  readonly from?: string;
  readonly to?: string;
  readonly withheld?: true;
}

/**
 * A reason that may be out of date (ADR 0176): the claim of a comment next to a value that changed
 * while the comment did not, the setting, the value it was written next to and the value now.
 */
export interface StaleReasonJson {
  readonly claimId: string;
  readonly setting: string;
  readonly from: string;
  readonly to: string;
}

/**
 * A change to what a condition to look at a decision again hangs on (ADR 0192): the claim of the
 * condition, the name it gives and what changed. It never says that the condition is met.
 */
export interface RevisitJson {
  readonly claimId: string;
  readonly about: string;
  readonly kind: 'value' | 'lines' | 'replaced' | 'gone';
  readonly at?: string;
  readonly setting?: string;
  /** Absent when it was not set before. */
  readonly from?: string;
  /** Absent when it is not set now; of a replaced decision, the record that took its place. */
  readonly to?: string;
  readonly withheld?: boolean;
}

/** A conflict, a proposal or an unknown, with what bears on what it is about. */
export interface AuditItemJson {
  readonly recordId: string;
  readonly kind: 'conflict' | 'proposal' | 'unknown';
  /** Decisions recorded (`confirmed_decision`) about what it is about. */
  readonly decisions: readonly string[];
  /** Tickets about what it is about whose recorded state is not closed. */
  readonly openIssues: readonly string[];
  readonly evidence: readonly string[];
  /** Of an unknown: whether a document could answer it, not a limit of what the tool read. */
  readonly fillable?: boolean;
  /** Of a claim: the relationships that draw what it says, listed in its row (ADR 0084). */
  readonly relationshipIds?: readonly string[];
  /**
   * Of an entity: its claims of the same status about it alone, which are its row, as what a
   * proposed decision would decide is the proposal (the interviews of 2026-12-03).
   */
  readonly claimIds?: readonly string[];
}

/** The five counts of a project (ADR 0077), as the command line works them out (ADR 0083). */
export interface ProjectCardsJson {
  readonly decisions: number;
  /** The decisions that bear on a disagreement or a proposal (ADR 0112). */
  readonly bearing?: number;
  readonly proposals: number;
  readonly conflicts: number;
  readonly unknowns: number;
  readonly fillable: number;
  readonly changed: number;
  readonly indexedAt?: string;
  readonly mode?: 'full' | 'update';
  /** Whether the last run was the first, what it added and what it removed (ADR 0143). */
  readonly first?: boolean;
  readonly added?: number;
  readonly removed?: number;
  readonly records?: {
    readonly entities: number;
    readonly relationships: number;
    readonly claims: number;
  };
}

/** The projects a server serves, as a page of one of them is told (ADR 0083). */
export interface ProjectsJson {
  readonly current: string;
  /** The path the requests of the page go under, as `/p/<name>`. */
  readonly base: string;
  /**
   * Each project by its ID (`name`), with a link relative to the page, and the name it is shown
   * by when it was given one (ADR 0083, decision 11).
   */
  readonly list: readonly {
    readonly name: string;
    readonly href: string;
    readonly title?: string;
    /**
     * The name the documents of the project give it (its record of type project), shown when it
     * was registered without a name of its own.
     */
    readonly described?: string;
  }[];
  readonly cards: ProjectCardsJson;
  /**
   * Why the questions of this project are off, when they are: no source of it may be sent to a
   * model, or its model is off this machine and the server was not allowed the network. The
   * others are asked as before (ADR 0083, decisions 9 and 10).
   */
  readonly questionsOff?: 'no_source_opted_in' | 'network_not_allowed';
}

/** The value of a variable in one environment, as `atlas impact` works it out. */
export interface EnvironmentValueJson {
  readonly environment: string;
  /** Set there, the default taken, or not known. */
  readonly state: 'set' | 'default' | 'unknown';
  /** Empty when it is withheld or not stated. */
  readonly value: string;
  /** What sets it, and the file it is in: the argument of a call, or a line of a file of values. */
  readonly by?: string;
  readonly path?: string;
  /** The default it is set over, when the variable declares another. */
  readonly overrides?: string;
  /** The version of the remote repository the environment fetches the module at. */
  readonly ref?: string;
}
