import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { sentencePatternOf, type SentenceOf } from '../src/i18n/sentences.ts';

/**
 * The command line says the sentences of a record in Japanese by its own copy of the patterns
 * (`internal/terms/sentences.go`, ADR 0106). What it says of every sentence of the golden data
 * documents is in `internal/terms/testdata/sentences.json`, written by
 * `go test ./internal/terms -update`; the explorer's patterns are held to the same file, so a
 * pattern changed on one side fails until the other says it too.
 */
interface SentenceCase {
  readonly record: 'entity' | 'claim';
  readonly id?: string;
  readonly type: string;
  readonly coreType?: string;
  readonly english: string;
  readonly pattern?: string;
  readonly japanese: string;
}

const file = fileURLToPath(
  new URL('../../../internal/terms/testdata/sentences.json', import.meta.url),
);

describe('the sentences of a record in Japanese', () => {
  it('are said by the explorer as the command line says them', async () => {
    const cases = JSON.parse(await readFile(file, 'utf8')) as SentenceCase[];
    expect(cases.length).toBeGreaterThan(1000);
    const differ: string[] = [];
    for (const item of cases) {
      const record: SentenceOf = {
        record: item.record,
        id: item.id ?? '',
        type: item.type,
        coreType: item.coreType,
      };
      const found = sentencePatternOf(record, item.english);
      const said = found?.said ?? item.english;
      if (said !== item.japanese || (found?.id ?? '') !== (item.pattern ?? ''))
        differ.push(
          `${item.english}\n  go: ${item.pattern ?? '-'} ${item.japanese}\n  ts: ${found?.id ?? '-'} ${said}`,
        );
    }
    expect(differ.slice(0, 10).join('\n')).toBe('');
  });
});
