import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { JAPANESE_PATTERNS, JAPANESE_SENTENCES, REPLACED_RULE } from '@context-atlas/explorer';

/**
 * The sentences the command line writes in its own voice are said in Japanese on both sides:
 * by the explorer (`packages/explorer/src/i18n/sentences.ts`) and by the command line
 * (`internal/learning/japanese.go`). The two tables are held to each other here, and the
 * explorer's to the rules for answering that `internal/query/context.go` writes, so that a
 * sentence changed on one side fails until the other says it too.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const read = (path: string): Promise<string> => readFile(`${REPOSITORY}${path}`, 'utf8');

/** The Go string literals of a block, in order. */
function literals(block: string): string[] {
  return [...block.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map(
    (found) => JSON.parse(`"${found[1] ?? ''}"`) as string,
  );
}

describe('the sentences of the command line in Japanese', () => {
  it('are the same in the explorer and in the command line', async () => {
    const go = await read('internal/learning/japanese.go');
    const table = go.slice(go.indexOf('map[string]string{'), go.indexOf('\n}\n'));
    const pairs = literals(table);
    expect(pairs.length % 2).toBe(0);
    const fromGo: Record<string, string> = {};
    for (let at = 0; at < pairs.length; at += 2) fromGo[pairs[at] ?? ''] = pairs[at + 1] ?? '';
    expect(Object.keys(fromGo).length).toBe(75);
    for (const [english, japanese] of Object.entries(fromGo)) {
      expect(JAPANESE_SENTENCES[english], english).toBe(japanese);
    }
  });

  it('cover every rule for answering', async () => {
    const go = await read('internal/query/context.go');
    const block = go.slice(go.indexOf('var AnsweringRules = []string{'), go.indexOf('\n}\n'));
    const rules = literals(block);
    expect(rules.length).toBe(7);
    for (const rule of rules) expect(JAPANESE_SENTENCES[rule], rule).toBeDefined();
    // The rule of a context that holds a replaced decision (ADR 0187), the same on both sides.
    const replaced = literals(
      go.slice(
        go.indexOf('const ReplacedRule = '),
        go.indexOf('\n', go.indexOf('const ReplacedRule = ')),
      ),
    );
    expect(replaced).toEqual([REPLACED_RULE]);
    expect(JAPANESE_SENTENCES[REPLACED_RULE], REPLACED_RULE).toBeDefined();
    // Nothing else is in the table: a sentence no side writes any more is taken out.
    expect(Object.keys(JAPANESE_SENTENCES).length).toBe(75 + rules.length + 1);
  });

  it('of a record are said by the Go code that writes them (ADR 0037)', async () => {
    // Each pattern of the explorer, by its ID, with the file of the command line that writes
    // the sentence and a piece of its code the pattern rests on.
    const writers: Record<string, readonly [string, string]> = {
      'module-call': ['internal/terraform/terraform.go', '"Module call declared in "'],
      'input-variable': ['internal/terraform/terraform.go', '"Input variable declared in "'],
      'output-value': ['internal/terraform/terraform.go', '"Output value declared in "'],
      'local-value': ['internal/terraform/terraform.go', '"Local value declared in "'],
      resource: ['internal/terraform/terraform.go', '" resource declared in "'],
      'data-source': ['internal/terraform/terraform.go', '": read, not managed here."'],
      block: ['internal/terraform/terraform.go', '" block declared in "'],
      'setting-of': ['internal/terraform/terraform.go', 'propertyPath+" of "+address+"."'],
      'setting-is': ['internal/terraform/terraform.go', 'name + " is " + value + "."'],
      'sensitive-default': [
        'internal/terraform/terraform.go',
        '" has a default, withheld because the variable is sensitive."',
      ],
      'sensitive-output': [
        'internal/terraform/terraform.go',
        '" has a value, withheld because the output is sensitive."',
      ],
      'no-echo-default': [
        'internal/cloudformation/template.go',
        '" has a default, withheld because the parameter is declared NoEcho."',
      ],
      'set-to-withheld': ['internal/terraform/terraform.go', 'name + " is set to " + value'],
      'set-in-withheld': [
        'internal/terraform/tfvars.go',
        'path + " is set in " + pipeline.SafeText(r.path, 300) + " to " + why',
      ],
      'named-in': [
        'internal/pipeline/referencelinker.go',
        'SafeText(`Named in `+label+`: "`+facts.first+`".`, 1000)',
      ],
      'set-as-in': ['internal/terraform/tfvars.go', 'path+" as set in "+r.path+"."'],
      'set-in-file': [
        'internal/terraform/tfvars.go',
        'path + " is " + value + " in " + pipeline.SafeText(r.path, 300) + "."',
      ],
      removed: [
        'internal/terraform/terraform.go',
        '" is removed from this configuration; lifecycle.destroy is "',
      ],
      imported: [
        'internal/terraform/terraform.go',
        '" is imported from what exists, by the id " + value + "."',
      ],
      'imported-withheld': [
        'internal/terraform/terraform.go',
        '" is imported from what exists, by an id that is set to " + value',
      ],
      moved: ['internal/terraform/terraform.go', '" was moved; from where is not stated."'],
      'root-directory': ['internal/domaincode/structure.go', '"Root directory of the source."'],
      directory: ['internal/domaincode/structure.go', '"Directory "+directory+"."'],
      file: ['internal/domaincode/structure.go', '"File "+path+"."'],
      'directory-said': [
        'internal/domaincode/structure.go',
        'strings.TrimSuffix(description, ".")+". "+sentence',
      ],
      'role-said': ['internal/domaincode/structure.go', '"Its " + found.role.from + " says: "'],
      'file-role-said': ['internal/domaincode/structure.go', '"Its "+kept.about.from+" says: "'],
      'file-in-directory': [
        'internal/domaincode/structure.go',
        '"It is in "+parentOf(path)+", whose "+found.role.from+" says: "',
      ],
      'file-declares': [
        'internal/domaincode/structure.go',
        '"It declares: "+strings.Join(names, ", ")+" ("',
      ],
      imports: ['internal/domaincode/structure.go', '" were not analysed: "'],
      constant: [
        'internal/domaincode/structure.go',
        '"Constant " + name + " (" + words + ") of " + path + "."',
      ],
      'constant-is': [
        'internal/domaincode/structure.go',
        'name+" is "+constant.Value+" in "+path+"."',
      ],
      'module-not-read': [
        'internal/terraform/terraform.go',
        '" is not read from a directory of this source. What it declares, and what its outputs are, is not recorded."',
      ],
      'stack-not-read': [
        'internal/cloudformation/template.go',
        '" is a stack whose template is not read from a file of this source. What it declares, and what its outputs are, is not recorded."',
      ],
      'feature-category': [
        'internal/domainfeatures/features.go',
        '"A category of features, as the names of their documents give it"',
      ],
      'taken-by-name': ['internal/domainfeatures/features.go', '": its name holds 「"+word+"」."'],
      'taken-by-repository': [
        'internal/domainfeatures/features.go',
        '": its documents lie in a repository of infrastructure."',
      ],
      'taken-as-foundation': [
        'internal/domainfeatures/features.go',
        '": its category or its name is of a foundation of the system."',
      ],
      'kind-not-recorded-word': [
        'internal/domainfeatures/features.go',
        '" are is not recorded: its name holds 「"+word+"」 and its headings say a user reaches it."',
      ],
      'kind-not-recorded': [
        'internal/domainfeatures/features.go',
        '" are is not recorded: neither its name nor its headings say whether a user reaches it."',
      ],
      'left-open': ['internal/domainfeatures/features.go', '" leave something open, under "'],
      'no-design': [
        'internal/domainfeatures/features.go',
        'is recorded: no document named for it is a design.',
      ],
      'no-entry': [
        'internal/domainfeatures/features.go',
        'no screen, API endpoint, menu or command is listed in its documents.',
      ],
      'no-parent': [
        'internal/domainfeatures/features.go',
        'none of its headings says it is for one, and no feature lists it.',
      ],
      'decision-context': ['internal/domaindocs/decisions.go', '"Context: "+stated'],
      'decision-status': ['internal/domaindocs/decisions.go', '"Recorded status: "'],
      'decision-date': ['internal/domaindocs/frontmatter.go', '"Recorded date: "'],
      'decision-tags': ['internal/domaindocs/frontmatter.go', '"Tags: "'],
      'decision-relation': [
        'internal/domaindocs/frontmatter.go',
        '"The record says it "+relation.Says',
      ],
      'decision-rule': ['internal/domaindocs/rules.go', '"Rule `" + r.ID + "`: `"'],
      'decision-rule-holds': ['internal/domaindocs/ruleslinker.go', '" holds: the index states `"'],
      'decision-rule-conflict': [
        'internal/domaindocs/ruleslinker.go',
        '" does not hold: the index states `"',
      ],
      'decision-rule-differs': [
        'internal/domaindocs/ruleslinker.go',
        '" asks for what the index does not state: the index states `"',
      ],
      'decision-rule-unchecked': ['internal/domaindocs/ruleslinker.go', '" was not checked: "'],
      'decision-rule-replaced': [
        'internal/domaindocs/ruleslinker.go',
        '" is not held to the index: "',
      ],
      'decision-rule-against': ['internal/domaindocs/ruleslinker.go', '" cannot both hold."'],
      'decision-rule-replaces-nothing': [
        'internal/domaindocs/ruleslinker.go',
        '"`, and no rule of that ID was indexed."',
      ],
      'decision-rule-unread': [
        'internal/domaindocs/rules.go',
        '"A rule of the front matter, on line "',
      ],
      'decision-test': ['internal/domaindocs/heldby.go', '"The record names the test `"+name'],
      'decision-test-there': [
        'internal/domaindocs/heldby.go',
        '"`; what it checks and whether it passes were not read."',
      ],
      'decision-test-not-found': [
        'internal/domaindocs/heldby.go',
        '"` the record names was not found: "',
      ],
      'decision-test-unread': [
        'internal/domaindocs/heldby.go',
        '"An entry of `held_by` in the front matter, on line "',
      ],
      'decision-relation-unresolved': [
        'internal/domaindocs/relations.go',
        '", and no decision record of that ID was indexed."',
      ],
      'command-of': [
        'internal/domaindocs/project.go',
        '"A command of "+strings.TrimSpace(chosen+" "+through)+", as the README shows it."',
      ],
      'project-described-by': [
        'internal/domaindocs/project.go',
        '"Project described by "+path+", which has a title and no paragraph under it."',
      ],
      'purpose-not-recorded': [
        'internal/domaindocs/project.go',
        '"What the project is for is not recorded: "+path+" has no paragraph under its title and no section such as 概要, 目的 or Overview."',
      ],
      'issue-state': ['internal/domaindocs/issues.go', '"Recorded state: "'],
      'issue-type': ['internal/domaindocs/issues.go', '"Recorded type: "'],
      'says-another-value': [
        'internal/domaindocs/settings.go',
        'path+" says "+number+" "+one.unitWord+" at line "+strconv.Itoa(line.line)',
      ],
      'decides-another-value': [
        'internal/domaindocs/settings.go',
        'decision.Name+" decides "+value+" "+one.unitWord',
      ],
      'asks-of-several': ['internal/domaindocs/settings.go', '" settings answer to its words: "'],
      'asks-another-value': [
        'internal/domaindocs/settings.go',
        '" and is not closed; the configuration sets "',
      ],
      decided: ['internal/domaindocs/settings.go', 'decision.Name+" decided: "+section.Statement'],
      'comment-says': ['internal/terraform/terraform.go', '"A comment on " + name + " says: "'],
      'comment-not-repeated': [
        'internal/terraform/terraform.go',
        '" is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source."',
      ],
      'withheld-description': [
        'internal/pipeline/secretscan.go',
        '"The description is not shown: it reads as if it gave a secret."',
      ],
      'withheld-text': [
        'internal/pipeline/secretscan.go',
        '"The text is not shown: it reads as if it gave a secret."',
      ],
      'withheld-sensitive-description': [
        'internal/pipeline/secretscan.go',
        '"The description is not shown: what it describes is declared sensitive."',
      ],
    };
    expect(JAPANESE_PATTERNS.map((pattern) => pattern.id).sort()).toEqual(
      Object.keys(writers).sort(),
    );
    for (const [id, [file, code]] of Object.entries(writers)) {
      expect((await read(file)).includes(code), `${id}: ${file} holds ${code}`).toBe(true);
    }
  });
});
