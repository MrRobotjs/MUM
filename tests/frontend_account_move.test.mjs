import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/accountMove';");
const account = (uuid, name, service_type = 'jellyfin') => ({uuid, external_username: name, external_email: '', service_type, server_name: 'Home', server_color: '', avatar_url: null, owner: null, can_move: false});
const tofa = account('s1', 'tofa-alt', 'jellyfin');
const plex = account('s2', 'plex-alt', 'plex');
const from = {uuid: 'a', name: 'tofa-alt', accounts: [tofa]};
const to = {uuid: 'b', name: 'plex-alt', accounts: [plex]};

test('a move names its direction in one sentence', async () => {
  const m = await load();
  const draft = m.startMove(from, to, 's1');
  assert.equal(m.movingAccount(draft).uuid, 's1');
  assert.equal(m.moveSentence(draft), 'Jellyfin account “tofa-alt” moves from MUM account tofa-alt to MUM account plex-alt.');
  assert.deepEqual(m.moveNotes(draft), [
    'Watch history recorded with this server account moves with it.',
    'Requests and issues stay with the MUM account tofa-alt.',
    'Signing in with this server account will sign in as plex-alt from now on.',
    'Nothing on the media server itself changes.',
  ]);
});

test('reversing swaps the sides and moves one of the other side’s accounts', async () => {
  const m = await load();
  const back = m.reverseMove(m.startMove(from, to, 's1'));
  assert.equal(back.from.uuid, 'b');
  assert.equal(back.to.uuid, 'a');
  assert.equal(m.movingAccount(back).uuid, 's2');
  assert.match(m.moveSentence(back), /from MUM account plex-alt to MUM account tofa-alt/);
  assert.equal(m.reverseMove(m.startMove(from, {...to, accounts: []}, 's1')), null);
});

test('only an account of the From side can be chosen', async () => {
  const m = await load();
  const draft = m.startMove({...from, accounts: [tofa, account('s3', 'second')]}, to, 's1');
  assert.equal(m.movingAccount(m.pickMoving(draft, 's3')).uuid, 's3');
  assert.throws(() => m.pickMoving(draft, 's2'));
  assert.throws(() => m.startMove(from, to, 's2'));
  assert.throws(() => m.startMove(from, {...to, uuid: 'a'}, 's1'));
});

test('the delete offer says the requests and issues stay on record', async () => {
  const m = await load();
  assert.equal(m.leftoverOffer({name: 'tofa-alt', owned: 0, requests: 2, issues: 1, canDelete: true}),
    'tofa-alt has no server accounts left. Delete that MUM account? Its 2 requests and 1 issue stay on record.');
  assert.equal(m.leftoverOffer({name: 'tofa-alt', owned: 0, requests: 1, issues: 0, canDelete: true}),
    'tofa-alt has no server accounts left. Delete that MUM account? Its 1 request and 0 issues stay on record.');
  assert.equal(m.leftoverOffer({name: 'tofa-alt', owned: 0, requests: 0, issues: 0, canDelete: true}),
    'tofa-alt has no server accounts left. Delete that MUM account?');
  assert.equal(m.leftoverOffer({name: 'tofa-alt', owned: 1, requests: 0, issues: 0, canDelete: true}), null);
  assert.equal(m.leftoverOffer({name: 'tofa-alt', owned: 0, requests: 0, issues: 0, canDelete: false}), null);
});

test('the MUM account list reads every page of local and owner accounts once each', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const m = await loadFrontend("export * from './src/lib/mumAccounts';export {setAccessToken} from './src/store/authStore';");
  m.setAccessToken('session');
  const seen = [];
  globalThis.fetch = async r => {
    const url = new URL(r.url); seen.push(url.search);
    const kind = url.searchParams.get('user_type'), page = Number(url.searchParams.get('page'));
    const rows = kind === 'owner' ? [{uuid: 'o', username: 'Zed', user_type: 'owner'}]
      : page === 1 ? [{uuid: 'b', display_name: 'beta', user_type: 'local'}] : [{uuid: 'a', username: 'alpha', user_type: 'local'}];
    return Response.json({data: rows, meta: {pagination: {total_pages: kind === 'owner' ? 1 : 2}}});
  };
  const list = await m.fetchMUMAccounts();
  assert.deepEqual(list.map(x => [x.uuid, x.displayName, x.userType]), [['a', 'alpha', 'local'], ['b', 'beta', 'local'], ['o', 'Zed', 'owner']]);
  assert.equal(seen.length, 3);
  globalThis.fetch = async () => Response.json({data: 'x', meta: {}});
  await assert.rejects(m.fetchMUMAccounts());
});

test('the person page offers moves through the preview, never a direct link of an owned account', async () => {
  const {readFile} = await import('node:fs/promises');
  const src = p => readFile(new URL(`../frontend/src/${p}`, import.meta.url), 'utf8');
  const modal = await src('components/users/ServiceAccountLinkModal.tsx');
  assert.match(modal, /choice\?\.owner \? 'Move here…'/);
  assert.match(modal, /disabled=\{submitting \|\| !!account\.owner && !account\.can_move\}/);
  const page = await src('components/users/ProfileAccountLinks.tsx');
  assert.match(page, /if\(action==='link'&&account\.owner\)\{/);
  assert.match(page, /startMove\(await side\(from\.uuid,from\.name\),here,uuid\)/);
  assert.match(page, /controller\.move\(draft\.service,draft\.from\.uuid,/);
  assert.match(page, /leftoverOffer\(leftover\)/);
  // The offer is read before the page refreshes and belongs to the page, so a
  // move that changes whose page this is (a server account's page) keeps it.
  const confirm = page.slice(page.indexOf('const confirmMove'), page.indexOf('const deleteLeftover'));
  assert.ok(confirm.indexOf('fetchAccountLeftover(draft.from.uuid)') > 0 && confirm.indexOf('fetchAccountLeftover(draft.from.uuid)') < confirm.indexOf('refreshUser()'));
  assert.match(page, /offer\?\.page===user\.uuid\?leftoverOffer\(offer\.leftover\)/);
  // The preview refuses when the account changed owner since it was opened.
  assert.match(page, /p\.owner_uuid!==draft\.from\.uuid/);
  const preview = await src('components/users/AccountMovePreview.tsx');
  assert.match(preview, /aria-label="moves to"/);
  assert.match(preview, /Move the other way/);
  // The preview opens below the list, so it brings itself into view and takes
  // focus; otherwise "Preview the move" looks like it did nothing.
  assert.match(preview, /scrollIntoView\(\{behavior: 'smooth', block: 'start'\}\)/);
  assert.match(preview, /heading\.current\?\.focus\(\{preventScroll: true\}\)/);
  assert.match(preview, /<h3 ref=\{heading\} tabIndex=\{-1\}/);
});
