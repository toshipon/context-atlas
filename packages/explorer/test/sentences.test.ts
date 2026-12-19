import { readdir, readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { createLookup, type ExplorerData } from '../src/index.ts';
import {
  JAPANESE_PATTERNS,
  sentencePatternOf,
  inEnglishQuote,
  recordSentenceInJapanese,
} from '../src/i18n/sentences.ts';
import { shownSentence } from '../src/views/common.ts';

const GOLDEN = fileURLToPath(new URL('./golden/', import.meta.url));

/** Every data document the read path writes for a fixture. */
async function everyDocument(): Promise<[string, ExplorerData][]> {
  const names = (await readdir(GOLDEN)).filter((name) => name.endsWith('.data.json'));
  return Promise.all(
    names.map(async (name): Promise<[string, ExplorerData]> => [
      name,
      JSON.parse(await readFile(`${GOLDEN}${name}`, 'utf8')) as ExplorerData,
    ]),
  );
}

/** Four English words in a row: what a pattern left of the sentence it took (ADR 0096). */
const ENGLISH_RUN = /[A-Za-z]+(?: [A-Za-z]+){3}/;

describe('a sentence an extractor wrote, in Japanese', () => {
  it('is said whole by its pattern: no English of the sentence is left but a quote', async () => {
    const left: string[] = [];
    for (const [name, data] of await everyDocument()) {
      const lookup = createLookup(data, 'ja');
      const records = [...data.index.entities, ...data.index.claims];
      for (const record of records) {
        const text = 'statement' in record ? record.statement : record.description;
        const said = shownSentence(lookup, record, text);
        // A sentence no pattern says is shown as it came, said to be English when it is.
        if (said === text || said === inEnglishQuote(text)) continue;
        const about = 'subjectIds' in record ? lookup.entity(record.subjectIds[0] ?? '') : record;
        const type = about?.type ?? '';
        const found = sentencePatternOf(
          {
            record: 'subjectIds' in record ? 'claim' : 'entity',
            id: record.id,
            type,
            coreType: lookup.coreTypeOf(type),
          },
          text,
        );
        const pattern = JAPANESE_PATTERNS.find((item) => item.id === found?.id);
        // What the page says, but for the words of a source it quotes and the values in quotes.
        let own = said.replaceAll(/"[^"]*"/g, '');
        for (const [at, part] of (found?.parts ?? []).entries()) {
          if (pattern?.quoted?.includes(at) === true) own = own.replaceAll(part, '');
        }
        if (ENGLISH_RUN.test(own)) {
          left.push(`${name} ${found?.id ?? ''}: ${said}`);
        }
      }
    }
    expect([...new Set(left)]).toEqual([]);
  });

  it('says what it quotes of a source in English to be English, and nothing it says itself', () => {
    const decision = {
      record: 'claim',
      id: 'claim:config:a/decided',
      type: 'configuration',
    } as const;
    expect(sentencePatternOf(decision, 'ADR 0003: Backups decided: Keep 14 days.')?.said).toBe(
      // The title is a name and is said as it is; what was decided once, as the original.
      `ADR 0003: Backups の決定：${inEnglishQuote('Keep 14 days.')}`,
    );
    expect(sentencePatternOf(decision, 'ADR 0003: バックアップ decided: 14 日にする。')?.said).toBe(
      'ADR 0003: バックアップ の決定：14 日にする。',
    );
    // A comment next to a value was shown whole as 原文（英語）「A comment on … says: …」 (the
    // interviews of 2026-12-03): what the comment says is the source's, the rest is said.
    const comment = { record: 'claim', id: 'claim:c', type: 'configuration' } as const;
    expect(
      sentencePatternOf(comment, 'A comment on var.enable_overseer says: Keep Overseer on.')?.said,
    ).toBe(`var.enable_overseer のコメント：${inEnglishQuote('Keep Overseer on.')}`);
    expect(
      sentencePatternOf(
        comment,
        'A comment on var.token is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source.',
      )?.said,
    ).toBe(
      'var.token のコメントはここでは繰り返しません。伏せた値の上にあるか、値を示しているように読めるためです。ソースを読んでください。',
    );
    const module = { record: 'claim', id: 'c', type: 'component' } as const;
    expect(
      sentencePatternOf(
        module,
        'module.dns is not read from a directory of this source. What it declares, and what its outputs are, is not recorded.',
      )?.id,
    ).toBe('module-not-read');
  });
});

describe('what a declaration withholds, in Japanese (ADR 0099)', () => {
  it('is said not to be shown, and why', () => {
    const claim = { record: 'claim', id: 'claim:x', type: 'configuration' } as const;
    const said: Record<string, string> = {
      'var.db_password has a default, withheld because the variable is sensitive.':
        'var.db_password の既定値は示しません。変数が sensitive と宣言されているためです。',
      'output.admin_token has a value, withheld because the output is sensitive.':
        'output.admin_token の値は示しません。output が sensitive と宣言されているためです。',
      'Parameters.OpsKey has a default, withheld because the parameter is declared NoEcho.':
        'Parameters.OpsKey の既定値は示しません。パラメータが NoEcho と宣言されているためです。',
      'setup_phrase is set to a value that is withheld because the module declares that variable sensitive.':
        'setup_phrase の値は示しません。モジュールがその変数を sensitive と宣言しているためです。',
      'extra is set to a value that is not repeated here: the module declares no variable of that name, so whether it is sensitive cannot be told.':
        'extra の値は示しません。モジュールにその名前の変数の宣言がなく、sensitive かどうか分からないためです。',
    };
    for (const [english, japanese] of Object.entries(said)) {
      expect(sentencePatternOf(claim, english)?.said).toBe(japanese);
    }
  });
});

describe('the marker of a secret redacted', () => {
  it('is said in Japanese in a sentence of a record (ADR 0099, decision 8)', () => {
    const said = recordSentenceInJapanese(
      { record: 'claim', id: 'claim:x', type: 'claim' },
      'Header Bearer [redacted] is sent.',
    );
    expect(said).toContain('[伏せ字]');
    expect(said).not.toContain('[redacted]');
  });
});

describe('the sentences of the rules of a decision record (ADR 0191)', () => {
  it('are said as the command line says them', async () => {
    const file = fileURLToPath(
      new URL('../../../internal/terms/testdata/rule-sentences.json', import.meta.url),
    );
    const cases = JSON.parse(await readFile(file, 'utf8')) as {
      english: string;
      japanese: string;
    }[];
    expect(cases.length).toBeGreaterThan(10);
    for (const { english, japanese } of cases) {
      const record = {
        record: 'claim' as const,
        id: 'claim:decision:adr-0001/rule/x',
        type: 'decision',
      };
      expect(recordSentenceInJapanese(record, english)).toBe(japanese);
    }
  });
});
