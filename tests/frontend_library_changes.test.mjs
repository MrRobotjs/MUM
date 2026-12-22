import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/libraryChanges';");
const libraries = [{id: '1', externalId: 'c', name: 'Comics'}, {id: '2', externalId: 'b', name: 'Books'}, {id: '3', externalId: 'm', name: 'Manga'}];

test('a library only some accounts hold starts mixed', async () => {
  const {libraryStates} = await load();
  assert.deepEqual(libraryStates(libraries, [['1', '2'], ['2']]), {'1': 'mixed', '2': 'on', '3': 'off'});
  assert.deepEqual(libraryStates(libraries, []), {'1': 'off', '2': 'off', '3': 'off'});
});

test('only the libraries that were changed are sent, and mixed ones are left alone', async () => {
  const {libraryPlan} = await load();
  const held = [['1', '2'], ['2']];
  // Unticking Books: Comics stays with whoever has it.
  const plan = libraryPlan(libraries, held, {'1': 'mixed', '2': 'on', '3': 'off'}, {'1': 'mixed', '2': 'off', '3': 'off'});
  assert.deepEqual(plan.add, []);
  assert.deepEqual(plan.remove, ['b']);
  assert.deepEqual(plan.chips, [{name: 'Comics', tone: 'kept', count: 1}, {name: 'Books', tone: 'removed'}]);
  assert.equal(plan.notShared, 1);
  assert.equal(plan.losesAll, false, 'the account with Comics keeps it');
});

test('additions count only the accounts that gain the library', async () => {
  const {libraryPlan} = await load();
  const plan = libraryPlan(libraries, [['1', '2'], ['2']], {'1': 'mixed', '2': 'on', '3': 'off'}, {'1': 'on', '2': 'on', '3': 'on'});
  assert.deepEqual(plan.add, ['c', 'm']);
  assert.deepEqual(plan.remove, []);
  assert.deepEqual(plan.chips, [{name: 'Comics', tone: 'added', count: 1}, {name: 'Books', tone: 'kept'}, {name: 'Manga', tone: 'added'}]);
  assert.equal(plan.notShared, 0);
});

test('taking every library away is called out', async () => {
  const {libraryPlan} = await load();
  const plan = libraryPlan(libraries, [['2'], ['2']], {'1': 'off', '2': 'on', '3': 'off'}, {'1': 'off', '2': 'off', '3': 'off'});
  assert.deepEqual(plan.remove, ['b']);
  assert.equal(plan.losesAll, true);
  assert.deepEqual(plan.chips, [{name: 'Books', tone: 'removed'}]);
  assert.equal(plan.notShared, 2);
});
