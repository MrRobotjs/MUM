import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// Server accounts on an unused MUM account whose email belongs to someone
// else: the Users page suggests moving them, and links nothing on its own.
async function load() {
  return loadFrontend("export * from './src/lib/linkSuggestions';export {setAccessToken} from './src/store/authStore';");
}

const suggestion = (extra = {}) => ({
  service_uuid: '11111111-1111-4111-8111-111111111111', server_id: 4, server_nickname: 'Kavita++', service_type: 'kavita',
  username: 'pat', email: 'pat@example.com', from_uuid: '22222222-2222-4222-8222-222222222222',
  user_uuid: '33333333-3333-4333-8333-333333333333', user_name: 'Pat', dismissed: false, ...extra,
});
const viewModel = {
  service: '11111111-1111-4111-8111-111111111111', serverId: 4, server: 'Kavita++', serviceType: 'kavita',
  username: 'pat', email: 'pat@example.com', from: '22222222-2222-4222-8222-222222222222',
  person: '33333333-3333-4333-8333-333333333333', personName: 'Pat', dismissed: false,
};

test('link suggestions adapter', async t => {
  const before = {fetch: globalThis.fetch, window: globalThis.window};
  t.after(() => { globalThis.fetch = before.fetch; globalThis.window = before.window; });
  globalThis.window = {location: {origin: 'http://mum.test'}};

  await t.test('reads the suggestions', async () => {
    const m = await load(); m.setAccessToken('session');
    let seen;
    globalThis.fetch = async req => { seen = new URL(req.url); return Response.json({data: {suggestions: [suggestion()]}}); };
    assert.deepEqual(await m.readLinkSuggestions(), [viewModel]);
    assert.equal(seen.pathname, '/api/users/link-suggestions');
  });

  await t.test('rejects malformed or repeated suggestions', async () => {
    const m = await load(); m.setAccessToken('session');
    for (const suggestions of [[suggestion({service_uuid: 'x'})], [suggestion({user_uuid: null})], [suggestion({server_id: '4'})],
      [suggestion({email: 3})], [suggestion({dismissed: 'no'})], [suggestion(), suggestion()], 'none']) {
      globalThis.fetch = async () => Response.json({data: {suggestions}});
      await assert.rejects(m.readLinkSuggestions());
    }
  });

  await t.test('links or dismisses one suggestion', async () => {
    const m = await load(); m.setAccessToken('session');
    const calls = [];
    globalThis.fetch = async req => { calls.push([new URL(req.url).pathname, req.method, await req.json()]); return Response.json({data: {}}); };
    await m.linkSuggested(viewModel);
    await m.dismissSuggestion(viewModel);
    await m.restoreSuggestion(viewModel);
    const body = {service_uuid: viewModel.service, user_uuid: viewModel.person};
    assert.deepEqual(calls, [['/api/users/link-suggestions/accept', 'POST', body], ['/api/users/link-suggestions/dismiss', 'POST', body], ['/api/users/link-suggestions/restore', 'POST', body]]);
  });
});

test('the People page gathers reviews behind one Review button instead of banners', () => {
  const page = readFileSync(new URL('../frontend/src/pages/PeoplePage.tsx', import.meta.url), 'utf8');
  assert.match(page, /\(canLink \|\| canDelete\) && <PeopleReviewButton /);
  assert.doesNotMatch(page, /<LinkSuggestions|<ServerAccessReview/);
  const review = readFileSync(new URL('../frontend/src/components/users/PeopleReview.tsx', import.meta.url), 'utf8');
  // Your accounts are the owner's alone; dismissed items stay reachable.
  assert.match(review, /isOwner && <TabsTrigger value="yours"/);
  assert.match(review, /<DismissedList/);
  // Settings counts what waits there.
  assert.match(readFileSync(new URL('../frontend/src/components/layout/NavSettings.tsx', import.meta.url), 'utf8'), /const waiting = usePeopleReview\(\)\.total/);
});
