import { beforeAll, describe, expect, it } from 'vitest';
import { createLookup, type Lookup } from '../src/index.ts';
import { environmentNames, placesOf } from '../src/places.ts';
import {
  loadData,
  loadEnvironments,
  loadEnvironmentTruth,
  loadMultiEnvironment,
  type EnvironmentTruth,
} from './golden.ts';

let lookup: Lookup;
beforeAll(async () => {
  lookup = createLookup(await loadEnvironments());
});

describe('the places of a project in several environments', () => {
  it('finds the environments: the places nothing else calls into', () => {
    const places = placesOf(lookup);
    expect(places.environments.map((environment) => environment.place.path)).toEqual([
      'env/dev',
      'env/prod',
    ]);
    expect(places.families).toEqual([{ path: 'env', environments: places.environments }]);
    expect(places.environments.map((environment) => environment.name)).toEqual(['dev', 'prod']);
  });

  it('finds the shared places and the environments that use them', () => {
    const places = placesOf(lookup);
    expect(
      places.shared.map((shared) => [
        shared.place.path,
        shared.usedBy.map((environment) => environment.name),
      ]),
    ).toEqual([
      ['modules/app', ['dev', 'prod']],
      ['modules/monitoring', ['dev', 'prod']],
      ['modules/network', ['dev', 'prod']],
    ]);
  });

  it('says where an entity is', () => {
    const places = placesOf(lookup);
    expect(places.of('config:env/prod/var.log_retention_days')?.path).toBe('env/prod');
    expect(
      places.of('resource:modules/monitoring/azurerm_log_analytics_workspace.main')?.path,
    ).toBe('modules/monitoring');
    expect(places.of('dir:env/prod')?.path).toBe('env/prod');
  });

  it('pairs an entity with the same entity in the other environment', () => {
    const places = placesOf(lookup);
    expect(
      places.counterparts('config:env/prod/var.log_retention_days').map((entity) => entity.id),
    ).toEqual(['config:env/dev/var.log_retention_days']);
    expect(
      places.counterparts('module:env/dev/module.monitoring').map((entity) => entity.id),
    ).toEqual(['module:env/prod/module.monitoring']);
    // Declared in one environment only.
    expect(places.counterparts('resource:env/prod/azurerm_role_assignment.deployer')).toEqual([]);
    // Not in an environment.
    expect(places.counterparts('config:modules/monitoring/var.log_retention_days')).toEqual([]);
  });

  it('finds no environments where nothing is configuration', async () => {
    const places = placesOf(createLookup(await loadData('research')));
    expect(places.environments).toEqual([]);
    expect(places.shared).toEqual([]);
  });
});

describe('environment roots beside modules and an unrelated root', () => {
  let multi: Lookup;
  let truth: EnvironmentTruth;
  beforeAll(async () => {
    multi = createLookup(await loadMultiEnvironment());
    truth = await loadEnvironmentTruth();
  });
  const kindOf = (kind: string): string[] =>
    Object.entries(truth.directories)
      .filter(([, found]) => found === kind)
      .map(([path]) => path)
      .sort();

  it('takes for environments the roots the ground truth names, and nothing else', () => {
    const places = placesOf(multi);
    expect(places.environments.map((environment) => environment.place.path)).toEqual(
      kindOf('environment'),
    );
  });

  it('takes no directory under modules for an environment, even one nothing calls', () => {
    const places = placesOf(multi);
    for (const path of kindOf('module')) {
      expect(places.environments.map((environment) => environment.place.path)).not.toContain(path);
    }
  });

  it('keeps a root that shares little with the environments beside it out of their family', () => {
    const places = placesOf(multi);
    expect(
      places.families.map((family) =>
        family.environments.map((environment) => environment.place.path),
      ),
    ).toEqual(truth.families);
    expect(places.families.map((family) => family.path)).toEqual(['infra/envs']);
    // It is listed as applied on its own, so that a reader knows why it is not compared.
    expect(places.standalone.map((place) => place.path)).toEqual(['infra/envs/edge']);
  });

  it('still finds every module the environments call as shared', () => {
    const places = placesOf(multi);
    expect(places.shared.map((shared) => shared.place.path)).toEqual([
      'infra/modules/app',
      'infra/modules/monitoring',
      'infra/modules/network',
      'infra/modules/waf',
    ]);
  });
});

describe('the environments a configuration names', () => {
  const named = async (
    environments: Readonly<Record<string, Readonly<Record<string, readonly string[]>>>>,
  ): Promise<Lookup> => createLookup({ ...(await loadMultiEnvironment()), environments });

  it('sets exactly those directories side by side, and works out none of that source', async () => {
    const places = placesOf(
      await named({ 'src:kumo': { everything: ['infra/envs/dev', 'infra/envs/edge'] } }),
    );
    expect(
      places.families.map((family) => [
        family.path,
        family.environments.map((environment) => environment.name),
      ]),
    ).toEqual([['everything', ['dev', 'edge']]]);
    expect(places.standalone).toEqual([]);
    // What dev and edge both declare is a counterpart.
    expect(
      places.counterparts('config:infra/envs/edge/var.location').map((entity) => entity.id),
    ).toEqual(['config:infra/envs/dev/var.location']);
  });

  it('says a source has no environments when it names no family', async () => {
    const places = placesOf(await named({ 'src:kumo': {} }));
    expect(places.environments).toEqual([]);
    expect(places.families).toEqual([]);
  });

  it('leaves out a directory that holds nothing, and a family left with one environment', async () => {
    const places = placesOf(
      await named({
        'src:kumo': { ghost: ['infra/envs/dev', 'nowhere'], real: ['infra/envs/stg', 'bootstrap'] },
      }),
    );
    expect(places.families.map((family) => family.path)).toEqual(['real']);
  });

  it('names an environment by what tells its path from the others of its family', () => {
    expect(environmentNames(['live/dev/app', 'live/prod/app'])).toEqual(['dev', 'prod']);
    expect(environmentNames(['envs/dev', 'envs/prod'])).toEqual(['dev', 'prod']);
    expect(environmentNames(['dev', 'ops/prod'])).toEqual(['dev', 'ops/prod']);
    expect(environmentNames(['a/x/b', 'a/y/z/b'])).toEqual(['x', 'y/z']);
  });
});
