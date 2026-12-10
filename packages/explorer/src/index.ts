export { CLAIM_STATUSES, CORE_ENTITY_TYPES, PART_OF } from './data.ts';
export type {
  AssertionRecord,
  Availability,
  ClaimRecord,
  ClaimStatus,
  CoreEntityType,
  DomainJson,
  EntityRecord,
  EvidenceRecord,
  EvidenceText,
  ExplorerData,
  Gap,
  GapKind,
  IndexJson,
  Locator,
  QuotedEvidence,
  RelationshipRecord,
  SourceLink,
  SourceRecord,
} from './data.ts';
export { byId, createLookup, inLanguage } from './lookup.ts';
export { chooseLanguage, LANGUAGES, languageOfTag, wordsOf } from './i18n/index.ts';
export { JAPANESE_PATTERNS, JAPANESE_SENTENCES } from './i18n/sentences.ts';
export type { Language, LanguageRequest, Words } from './i18n/index.ts';
export type { EntityTypeInfo, EvidenceRef, Lookup } from './lookup.ts';
export { contextFor, DEFAULT_LIMITS } from './context.ts';
export { decisionFacts, newestFirst, REPLACED_RULE, replacedIn } from './decisions.ts';
export type { DecisionFacts } from './decisions.ts';
export type {
  AtlasContext,
  ContextRequest,
  LimitName,
  WalkDirection,
  WalkLimits,
} from './context.ts';
export { searchEntities } from './search.ts';
export { foldWidth } from './width.ts';
export type {
  MatchKind,
  SearchField,
  SearchHit,
  SearchOutcome,
  SearchRequest,
  SearchWhy,
} from './search.ts';
export { buildBridgePrompt, DATA_CLOSE, DATA_OPEN, dataOfPrompt } from './prompt.ts';
export { elementsOf, h, isSafeHref, SVG_TAGS, textOf } from './vnode.ts';
export type { Attrs, Child, VElement, VNode } from './vnode.ts';
export {
  claimsByStanding,
  containersOf,
  containmentRoots,
  kindOf,
  linksOf,
  partsOf,
  STANDINGS,
  statementOf,
} from './model.ts';
export type { Connection, RecordKind, Standing, StandingId, Statement } from './model.ts';
export { diagramOf, LINE_BY_STATUS, overviewSeeds } from './diagram.ts';
export type { Diagram, DiagramEdge, DiagramNode, DiagramRequest, EdgeLine } from './diagram.ts';
export { hrefOf, parseRoute } from './routes.ts';
export type { Route } from './routes.ts';
export { pageView, titleOf } from './views/page.ts';
export { feedbackView, learnView, questionView } from './views/learn.ts';
export type { Learner } from './views/learn.ts';
export {
  CONFIDENCES,
  EMPTY_PROGRESS,
  LEARNING_GAP_KINDS,
  LEVELS,
  MAX_ATTEMPTS,
  nextQuestions,
  parseProgress,
  recordAnswer,
  reviewOf,
  staleOf,
  stateOf,
} from './learning.ts';
export type {
  AnswerGiven,
  AnswerOutcome,
  AskReason,
  Attempt,
  Confidence,
  LearnerState,
  LearningData,
  LearningGap,
  LearningGapKind,
  Level,
  LevelSummary,
  NextQuestions,
  NextRequest,
  Progress,
  ProgressEntry,
  Question,
  QuestionOption,
  Review,
} from './learning.ts';
export { bridgeContext, bridgePrompt, promptOutput } from './views/bridge.ts';
export { DATA_PLACEHOLDER, injectData } from './document.ts';
export { decisiveClaims, reasonsOfSetting, settingsOfFamily } from './compare.ts';
export type { Cell, Comparison, Row } from './compare.ts';
export { placesOf } from './places.ts';
export type { ApartReason, Family, Places } from './places.ts';
