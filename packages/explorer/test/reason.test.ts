import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  textOf,
  type Lookup,
  type VElement,
} from '../src/index.ts';
import { FIXTURE_NAMES, loadBuiltAws, loadData, loadMultiEnvironment } from './golden.ts';

/**
 * The Deep Dive of a setting or a resource says first whether a reason is recorded, as a context
 * says for a question of why, and where one would be written (ADR 0081).
 */
let lookup: Lookup;
beforeAll(async () => {
  lookup = inLanguage(createLookup(await loadBuiltAws()), 'ja');
});

const reasonOf = (id: string): VElement | undefined =>
  elementsOf(pageView(lookup, { page: 'entity', id })).find(
    (element) => element.attrs['data-reason'] !== undefined,
  );

describe('the reason of a setting or a resource', () => {
  it('is recorded where a confirmed decision is about it', () => {
    const reason = reasonOf('config:infra/aws_db_instance.orders/backup_retention_period');
    expect(reason?.attrs['data-reason']).toBe('recorded');
    expect(textOf(reason as VElement)).toContain('理由の記録：あり');
    const cited = elementsOf(reason as VElement).map((element) => element.attrs['data-ref']);
    expect(cited).toContain('decision:adr-0003');
  });

  it('is said to be missing otherwise, with where to write one', () => {
    const reason = reasonOf('config:infra/aws_db_instance.orders/deletion_protection');
    expect(reason?.attrs['data-reason']).toBe('none');
    const text = textOf(reason as VElement);
    expect(text).toContain('理由の記録：なし');
    // The directory where the project keeps its decision records, and the line that sets it.
    expect(text).toContain('docs/adr');
    expect(text).toMatch(/infra\/main\.tf:\d+/);
  });

  it('is said of a resource too, and of nothing else', () => {
    expect(reasonOf('resource:infra/aws_db_instance.orders')).toBeDefined();
    expect(reasonOf('decision:adr-0003')).toBeUndefined();
  });
});

describe('the value of a setting', () => {
  // A value is said apart from its reason, as a context says it for a question of why: the line
  // its value comes through to, then whether a reason is recorded (ADR 0105).
  it('is said first, from the line that sets it', async () => {
    const multienv = inLanguage(createLookup(await loadMultiEnvironment()), 'ja');
    const page = pageView(multienv, {
      page: 'entity',
      id: 'config:infra/envs/prod/module.monitoring/log_retention_days',
    });
    const elements = elementsOf(page);
    const value = elements.find((element) => element.attrs['data-value'] !== undefined);
    expect(value?.attrs['data-value']).toBe('found');
    const text = textOf(value as VElement);
    expect(text).toContain('値（事実）：');
    expect(text).toContain('365');
    expect(text).not.toContain('30');
    const reason = elements.find((element) => element.attrs['data-reason'] !== undefined);
    expect(reason?.attrs['data-reason']).toBe('none');
    expect(elements.indexOf(value as VElement)).toBeLessThan(elements.indexOf(reason as VElement));
  });

  it('is said of a setting only', () => {
    const value = (id: string): VElement | undefined =>
      elementsOf(pageView(lookup, { page: 'entity', id })).find(
        (element) => element.attrs['data-value'] !== undefined,
      );
    expect(value('resource:infra/aws_db_instance.orders')).toBeUndefined();
    expect(value('config:infra/aws_db_instance.orders/deletion_protection')).toBeDefined();
  });
});

describe('a place of "."', () => {
  it('is said nowhere: the top folder is where everything is', async () => {
    for (const name of FIXTURE_NAMES) {
      const data = await loadData(name);
      const fixture = createLookup(data);
      for (const entity of data.index.entities) {
        const page = pageView(fixture, { page: 'entity', id: entity.id });
        const dots = elementsOf(page).filter(
          (element) =>
            element.attrs['data-place'] === '.' ||
            (element.attrs['class'] === 'place' && textOf(element) === '.'),
        );
        expect(dots.length, `${name} ${entity.id}`).toBe(0);
      }
    }
  });
});
