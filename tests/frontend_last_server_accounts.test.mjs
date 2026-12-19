import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Before server accounts are deleted, MUM asks what happens to each person who
// would be left with none: keep their MUM account or delete it too.
const load = () => loadFrontend("export * from './src/lib/lastServerAccounts';");
const account = (uuid, owner, others = [], extra = {}) => ({uuid, owner, ownerName: owner ? `name-${owner}` : '', others, othersComplete: true, ...extra});

test('people losing their last server account', async t => {
  const m = await load();

  await t.test('lists a person whose every server account is deleted', () => {
    const accounts = [account('a1', 'alex', ['a2']), account('a2', 'alex', ['a1']), account('b1', 'bo', ['b2'])];
    assert.deepEqual(m.peopleLosingLastServerAccount(accounts, new Set(['a1', 'a2', 'b1']), new Set()), [{uuid: 'alex', name: 'name-alex'}]);
  });

  await t.test('leaves out people kept on another server or deleted anyway', () => {
    const accounts = [account('a1', 'alex', ['a2']), account('c1', 'cy')];
    assert.deepEqual(m.peopleLosingLastServerAccount(accounts, new Set(['a1']), new Set()), []);
    assert.deepEqual(m.peopleLosingLastServerAccount(accounts, new Set(['c1']), new Set(['cy'])), []);
  });

  await t.test('never guesses when the other accounts are not all known', () => {
    const accounts = [account('d1', 'di', ['d2'], {othersComplete: false}), account('d2', 'di', ['d1'], {othersComplete: false})];
    assert.deepEqual(m.peopleLosingLastServerAccount(accounts, new Set(['d1', 'd2']), new Set()), []);
  });

  await t.test('ignores accounts nobody owns and lists each person once', () => {
    const accounts = [account('e1', null), account('f1', 'fi', ['f2']), account('f2', 'fi', ['f1'])];
    assert.deepEqual(m.peopleLosingLastServerAccount(accounts, new Set(['e1', 'f1', 'f2']), new Set()), [{uuid: 'fi', name: 'name-fi'}]);
  });
});
