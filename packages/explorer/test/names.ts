/**
 * Latin words the Japanese pages may hold that are not taken from the document: names, and what
 * a reader types. Every test that looks for English left on a Japanese page uses this one list.
 */
export const LATIN_NAMES: ReadonlySet<string> = new Set([
  // The product and the names of two of its parts, which are names in Japanese too.
  'Context',
  'Atlas',
  'Deep',
  'Dive',
  'Bridge',
  'ID',
  // The names of the limits, given with their Japanese words: the command line takes them.
  'maxDepth',
  'maxEntities',
  'maxEvidence',
  'maxTokens',
  // The switch names English in English.
  'English',
  // The command that writes explanations, as a reader types it (ADR 0027).
  'atlas',
  'summarize',
  'provider',
  'command',
  'allow',
  'network',
  // What a reader writes into the configuration to get a comparison of environments (ADR 0060).
  'env',
  'dev',
  'prod',
  'tfvars',
  'json',
  'true',
  'environments',
  'index',
]);
