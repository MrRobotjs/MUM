import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/everyonePermissions';");

test('@everyone permission adapters', async t => {
  const a = await load();

  await t.test('only Request and Issues permissions, sorted', () => {
    assert.deepEqual(a.parseEveryonePermissions({permission_ids: ['request_series', 'request_movies'], snapshot_revision: 4, extra: 1}),
      {permission_ids: ['request_movies', 'request_series'], snapshot_revision: 4});
    assert.deepEqual(a.parseEveryonePermissions({permission_ids: ['view_issues', 'report_issues'], snapshot_revision: 4}).permission_ids, ['report_issues', 'view_issues']);
    for (const bad of [{permission_ids: ['administrator'], snapshot_revision: 1}, {permission_ids: ['request_movies', 'request_movies'], snapshot_revision: 1},
      {permission_ids: [], snapshot_revision: 0}, {permission_ids: 'request_movies', snapshot_revision: 1}])
      assert.throws(() => a.parseEveryonePermissions(bad));
  });

  await t.test('changes ignore order', () => {
    assert.equal(a.everyoneChanged(['request_movies', 'request_series'], ['request_series', 'request_movies']), false);
    assert.equal(a.everyoneChanged(['request_movies'], []), true);
    assert.equal(a.everyoneChanged([], ['request_series']), true);
  });
});
