import { beforeAll, describe, expect, it } from 'vitest';
import { compareOf, isComparable, settingsOfFamily, type Cell } from '../src/compare.ts';
import { createLookup, type Lookup } from '../src/index.ts';
import { placesOf } from '../src/places.ts';
import { loadEnvironments } from './golden.ts';

let lookup: Lookup;
beforeAll(async () => {
  lookup = createLookup(await loadEnvironments());
});

const statements = (cell: Cell | undefined): string[] =>
  (cell?.settings ?? []).flatMap((setting) => setting.claims.map((claim) => claim.statement));

describe('an entity set beside itself in the other environments', () => {
  it('shows what the variable file of each environment sets for a variable', () => {
    const comparison = compareOf(lookup, 'config:env/prod/var.log_retention_days');
    expect(comparison?.family.path).toBe('env');
    const row = comparison?.rows[0];
    expect(row?.cells.map((cell) => cell.environment.name)).toEqual(['dev', 'prod']);
    expect(row?.cells.map((cell) => cell.entity?.id)).toEqual([
      'config:env/dev/var.log_retention_days',
      'config:env/prod/var.log_retention_days',
    ]);
    expect(statements(row?.cells[0])).toContain(
      'log_retention_days is 30 in env/dev/terraform.tfvars.',
    );
    expect(statements(row?.cells[1])).toContain(
      'log_retention_days is 365 in env/prod/terraform.tfvars.',
    );
    expect(row?.differs).toBe(true);
  });

  it('follows a variable of a shared module into each environment that calls it', () => {
    const comparison = compareOf(lookup, 'config:modules/monitoring/var.log_retention_days');
    expect(comparison?.shared).toBe(true);
    const row = comparison?.rows[0];
    expect(statements(row?.cells[0])).toEqual(
      expect.arrayContaining([
        'var.log_retention_days defaults to 30.',
        'log_retention_days is 30 in env/dev/terraform.tfvars.',
      ]),
    );
    expect(statements(row?.cells[1])).toContain(
      'log_retention_days is 365 in env/prod/terraform.tfvars.',
    );
    // Nothing of one environment is shown under the other.
    expect(statements(row?.cells[0]).join('\n')).not.toContain('env/prod');
    expect(row?.differs).toBe(true);
  });

  it('shows what switches a resource of a shared module on, per environment', () => {
    const comparison = compareOf(
      lookup,
      'resource:modules/monitoring/azurerm_monitor_diagnostic_setting.vault',
    );
    const count = comparison?.rows.find((row) => row.label === 'count');
    expect(count?.differs).toBe(true);
    expect(statements(count?.cells[1])).toContain('enable_vault_diagnostics is true.');
  });

  it('says where an entity is not declared', () => {
    const comparison = compareOf(lookup, 'resource:env/prod/azurerm_role_assignment.deployer');
    expect(comparison?.rows[0]?.cells.map((cell) => cell.entity?.id)).toEqual([
      undefined,
      'resource:env/prod/azurerm_role_assignment.deployer',
    ]);
    // That dev lacks it is said, and is not a difference of value.
    expect(comparison?.rows[0]?.cells[0]?.state).toBe('absent');
    expect(comparison?.rows[0]?.absentIn.map((environment) => environment.name)).toEqual(['dev']);
    expect(comparison?.rows[0]?.differs).toBe(false);
  });

  it('reads the same where the records of both environments say the same', () => {
    const comparison = compareOf(lookup, 'config:env/prod/var.location');
    expect(comparison?.rows[0]?.differs).toBe(false);
  });

  it('compares nothing outside the environments', () => {
    expect(isComparable(lookup, 'decision:adr-0001')).toBe(false);
    expect(compareOf(lookup, 'file:README.md')).toBeUndefined();
  });

  it('lists the settings of a family, those that differ first, each once', () => {
    const family = placesOf(lookup).families[0];
    if (!family) throw new Error('no family');
    const settings = settingsOfFamily(lookup, family);
    const names = settings.map((comparison) => comparison.entity.name);
    expect(names).toContain('var.log_retention_days');
    // Declared in both environments, listed once.
    expect(names.filter((name) => name === 'var.location')).toHaveLength(1);
    const firstSame = settings.findIndex((comparison) => comparison.rows[0]?.differs !== true);
    expect(
      settings.slice(firstSame).every((comparison) => comparison.rows[0]?.differs !== true),
    ).toBe(true);
    // A line of a variable file is shown in the row of the variable it sets.
    expect(
      settings.some((comparison) =>
        comparison.entity.id.includes('terraform.tfvars/log_retention_days'),
      ),
    ).toBe(false);
  });
});
