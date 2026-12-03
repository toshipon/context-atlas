import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  createLookup,
  decisiveClaims,
  placesOf,
  settingsOfFamily,
  type Cell,
  type ExplorerData,
} from '@context-atlas/explorer';

/**
 * Page 6 of the wiki is planned by the command line (`internal/wiki/environments.go`, ADR 0091):
 * the families of environments, the settings whose values differ between them, the records that
 * say why, and the roots that are not environments with the rule that left each out. The explorer
 * works the same out for its comparison (`places.ts`, `compare.ts`). On every document the read
 * path writes for a fixture, the two agree; when a rule changes on one side, this fails until the
 * other agrees again.
 */
const GOLDEN = fileURLToPath(new URL('../../packages/explorer/test/golden/', import.meta.url));

interface PlannedEnvironments {
  readonly families: readonly {
    readonly path: string;
    readonly environments: readonly { sourceId: string; path: string; name: string }[];
    readonly rows: readonly {
      readonly entity: string;
      readonly label: string;
      readonly cells: readonly { state: string; claims: readonly string[]; fromModule?: true }[];
      readonly reasons: readonly { entity: string; status: string; records: readonly string[] }[];
    }[];
  }[];
  readonly apart: readonly { sourceId: string; path: string; reason: string }[];
}

/** The claims a cell is read and shown by, as the plan lists them. */
const shown = (cell: Cell): string[] =>
  cell.entity === undefined && cell.fromModule !== true
    ? []
    : cell.state === 'records'
      ? cell.settings.flatMap((setting) =>
          setting.claims.filter((claim) => claim.status.startsWith('confirmed_')).map((c) => c.id),
        )
      : decisiveClaims(cell).map(({ claim }) => claim.id);

const documents = readdirSync(GOLDEN).filter((name) => name.endsWith('.data.json'));

describe('the environments of the wiki and of the explorer', () => {
  it('are read from documents of fixtures with environments', () => {
    const planned = documents.filter((name) => {
      const data = JSON.parse(readFileSync(GOLDEN + name, 'utf8')) as ExplorerData;
      return (data.wiki?.environments?.families.length ?? 0) > 0;
    });
    expect(planned.length).toBeGreaterThanOrEqual(3);
  });

  for (const name of documents) {
    it(`agree on ${name}`, () => {
      const data = JSON.parse(readFileSync(GOLDEN + name, 'utf8')) as ExplorerData;
      const lookup = createLookup(data);
      const places = placesOf(lookup);
      const planned = (data.wiki?.environments ?? {
        families: [],
        apart: [],
      }) as PlannedEnvironments;
      const worked = places.families.map((family) => ({
        path: family.path,
        environments: family.environments.map((environment) => ({
          sourceId: environment.place.sourceId,
          path: environment.place.path,
          name: environment.name,
        })),
        rows: settingsOfFamily(lookup, family)
          .flatMap((comparison) => comparison.rows.slice(0, 1))
          // A row that differs, or a setting with a value some environment does not declare
          // (the ninth interviews).
          .filter(
            (row) =>
              row.differs ||
              (row.cells.some((cell) => cell.state === 'absent') &&
                row.cells.some((cell) => cell.state !== 'absent' && cell.state !== 'records')),
          )
          .map((row) => ({
            entity: row.entityId,
            label: row.label,
            cells: row.cells.map((cell) => ({
              state: cell.state,
              claims: shown(cell),
              ...(cell.fromModule === true ? { fromModule: true } : {}),
            })),
            reasons: row.reasons.map((reason) => ({
              entity: reason.entity.id,
              status: reason.status,
              records: reason.records.map((record) => record.id),
            })),
          })),
      }));
      expect(planned.families).toEqual(worked);
      // What is left out is said beside what is compared: with no family, nothing is.
      const roots = places.families.length === 0 ? [] : (data.architecture?.environments ?? []);
      const apart = roots.flatMap((root) => {
        const reason = places.apartReason(root.sourceId, root.path);
        return reason === undefined ? [] : [{ sourceId: root.sourceId, path: root.path, reason }];
      });
      expect(planned.apart).toEqual(apart);
    });
  }
});
