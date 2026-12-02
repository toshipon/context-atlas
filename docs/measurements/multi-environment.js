/* global process, console */
// Measures which directories the explorer takes for environments, and what the pages of a
// family and of a comparison say, on the multi-environment fixture, against its hand-written
// ground truth (docs/measurements/multi-environment.md).
//
//   node docs/measurements/multi-environment.js <tree>
//
// <tree> holds packages/explorer/src, packages/explorer/test/golden/multienv.data.json and
// examples/synthetic-multi-environment-project/ground-truth/environments.json: this repository,
// or a copy with the explorer of another commit (git archive <commit> packages/explorer/src).
import { readFileSync } from 'node:fs';
const repo = process.argv[2];
const ex = await import(`${repo}/packages/explorer/src/index.ts`);
const { placesOf } = await import(`${repo}/packages/explorer/src/places.ts`);
const compare = await import(`${repo}/packages/explorer/src/compare.ts`);
const data = JSON.parse(
  readFileSync(`${repo}/packages/explorer/test/golden/multienv.data.json`, 'utf8'),
);
const truth = JSON.parse(
  readFileSync(
    `${repo}/examples/synthetic-multi-environment-project/ground-truth/environments.json`,
    'utf8',
  ),
);
const lookup = ex.createLookup(data);
const places = placesOf(lookup);
const found = new Set(places.environments.map((e) => e.place.path));
const expected = new Set(
  Object.entries(truth.directories)
    .filter(([, k]) => k === 'environment')
    .map(([p]) => p),
);
const tp = [...found].filter((p) => expected.has(p)).length;
console.log('environments found:', [...found].join(', '));
console.log(
  'families:',
  places.families
    .map((f) => `${f.path}=[${f.environments.map((e) => e.name).join(',')}]`)
    .join(' '),
);
console.log(
  `precision ${tp}/${found.size} = ${(tp / Math.max(found.size, 1)).toFixed(2)}, recall ${tp}/${expected.size} = ${(tp / expected.size).toFixed(2)}`,
);
// Every row of every family page. A "differs" is false when the ground truth says the setting is
// the same in every environment that declares it, or when it is no setting of the environments
// (a row of a family that is not one, or a setting only the unrelated root declares).
const trulyDiffer = new Set([
  ...truth.familySettings.differ,
  ...Object.keys(truth.familySettings.onlyInSome),
]);
let rows = 0,
  differs = 0,
  falseDiffers = 0,
  apart = 0;
const flagged = [];
for (const family of places.families) {
  const isFamily = family.environments.some((e) => expected.has(e.place.path));
  for (const c of compare.settingsOfFamily(lookup, family)) {
    const row = c.rows[0];
    if (!row) continue;
    rows++;
    if (row.absentIn && row.absentIn.length > 0) apart++;
    if (!row.differs) continue;
    differs++;
    const real = isFamily && trulyDiffer.has(c.entity.name);
    if (!real) {
      falseDiffers++;
      flagged.push(`${family.path}: ${c.entity.name}`);
    }
  }
}
console.log(
  `family rows ${rows}; marked differs ${differs}; false "differs" ${falseDiffers}${flagged.length ? ' (' + flagged.join('; ') + ')' : ''}; rows listed apart as declared in only some environments ${apart}`,
);
// What the comparison says, per environment, for each setting of the truth.
const td = (tree, env) =>
  ex.elementsOf(tree).find((e) => e.tag === 'td' && e.attrs['data-environment'] === env);
for (const s of truth.settings) {
  const tree = ex.pageView(lookup, { page: 'compare', id: s.entity });
  console.log(`\n${s.entity}`);
  for (const env of Object.keys(s.cells)) {
    const cell = td(tree, env);
    const want = s.cells[env];
    const row = compare.compareOf(lookup, s.entity)?.rows[0];
    const got = row?.cells.find((c) => c.environment.place.path === env);
    const state = got?.state ?? (got ? (got.entity ? 'records' : 'absent') : 'no column');
    // The first 200 characters the page shows in the cell.
    const text = cell ? ex.textOf(cell).replace(/\s+/g, ' ').slice(0, 220) : '(no cell)';
    console.log(`  ${env}: truth=${want.state} got=${state}\n    "${text}"`);
  }
}

// The cells of var.enable_overseer on the page of the family, as brief as the page shows them.
const family = places.families.find((candidate) => candidate.path === 'infra/envs');
if (family) {
  const tree = ex.pageView(lookup, { page: 'environments', family: family.path });
  const row = ex
    .elementsOf(tree)
    .find((element) => element.tag === 'tr' && element.attrs['data-row'] === 'var.enable_overseer');
  console.log('\nThe page of the family infra/envs, row var.enable_overseer:');
  for (const cell of row ? ex.elementsOf(row).filter((element) => element.tag === 'td') : []) {
    const text = ex.textOf(cell).replace(/\s+/g, ' ');
    console.log(`  ${cell.attrs['data-environment']}: "${text}"`);
  }
}
