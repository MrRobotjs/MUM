import assert from 'node:assert/strict';
import test from 'node:test';
import { loadFrontend } from './frontendLoader.mjs';

const m = await loadFrontend("export * from './src/lib/inviteSteps';export * from './src/lib/signInWindow';");
const step = (id, completed = false, name = id) => ({ id, name, icon: '', required: true, completed });
const server = (service_type, name = service_type) => ({ id: 1, name, service_type });
const state = (steps, servers, extra = {}) => ({ steps, servers, plans: [], invite: { plan: null }, account: { allowed: false }, ...extra });

test('the invite says that nothing works until every step is done', () => {
  const plex = [server('PLEX', 'Plex++')];
  assert.deepEqual(m.inviteNotice(state([step('discord'), step('plex')], plex)), { title: 'You don’t have Plex access yet', text: '2 steps left: connect Discord, then connect Plex.' });
  assert.deepEqual(m.inviteNotice(state([step('discord', true), step('plex')], plex)), { title: 'Discord is done. One step left', text: 'You don’t have Plex access until you connect Plex below.' });
  assert.equal(m.inviteNotice(state([step('plan', true), step('plex')], plex)).text, 'One step left: connect Plex.');
  assert.deepEqual(m.inviteNotice(state([step('user_account', true), step('server_access_1', true)], [server('JELLYFIN')])), { title: 'One last press', text: 'You don’t have Jellyfin access until you press the button below.' });
  const both = [server('PLEX'), server('KAVITA', 'Books')];
  assert.deepEqual(m.inviteNotice(state([step('user_account'), step('plex'), step('server_access_2', false, 'Books')], both)), { title: 'You don’t have access yet', text: '3 steps left: choose your login, connect Plex, then set up Books.' });
  const plans = [{ id: 1 }, { id: 2 }];
  assert.match(m.inviteNotice(state([step('plan'), step('discord')], [], { plans })).text, /^Start by choosing a plan/);
});

test('an email for Tofa is never called done', () => {
  const both = [server('PLEX', 'Plex++'), server('TOFA', 'Tofa++')];
  const tofa = (completed = false) => ({ ...step('server_access_2', completed, 'Tofa++'), server_type: 'TOFA' });
  assert.equal(m.stepName(tofa()), 'Tofa++ email');
  assert.equal(m.stepStatus(tofa(), true), 'Do this now');
  assert.equal(m.stepStatus(tofa(true), false), 'Email added');
  assert.equal(m.stepStatus(step('plex', true), false), 'Done');
  assert.equal(m.inviteNotice(state([step('plex'), tofa()], both)).text, '2 steps left: connect Plex, then add your email for Tofa++.');
  assert.deepEqual(m.inviteNotice(state([step('plex', true), tofa()], both)), { title: 'Plex is done. One step left', text: 'You don’t have access until you add your email for Tofa++ below.' });
  assert.deepEqual(m.inviteNotice(state([tofa(true), step('pay')], both)), { title: 'You don’t have access yet', text: 'One step left: pay.' });
});

test('servers are grouped only when the invite has more than four steps', () => {
  const books = step('server_access_2', false, 'Books'), comics = step('server_access_3', false, 'Comics');
  assert.equal(m.groupsServers([step('discord'), step('user_account'), step('plex'), books]), false);
  assert.equal(m.groupsServers([step('discord'), step('user_account'), step('plex'), books, comics]), true);
  assert.equal(m.groupsServers([step('plan'), step('discord'), step('user_account'), books, step('pay')]), false, 'one server has nothing to group');
});

test('only an invite that ends with Plex finishes by itself', () => {
  const plex = [server('PLEX')];
  assert.equal(m.finishesWithPlex(state([step('discord', true), step('plex', true)], plex)), true);
  assert.equal(m.finishesWithPlex(state([step('discord'), step('plex')], plex)), false);
  assert.equal(m.finishesWithPlex(state([step('plex', true), step('pay')], plex)), false, 'paying comes after it');
  assert.equal(m.finishesWithPlex(state([step('plex', true)], [server('PLEX'), server('KAVITA')], { account: { allowed: true } })), false);
});

test('names what the invite gives access to', () => {
  assert.equal(m.inviteTitle([]), 'You’re invited');
  assert.equal(m.inviteTitle([{ name: 'Plex++' }]), 'Get access to Plex++');
  assert.equal(m.inviteTitle([{ name: 'Plex++' }, { name: 'Books' }]), 'Get access to Plex++ and Books');
  assert.equal(m.inviteTitle([{ name: 'A' }, { name: 'B' }, { name: 'C' }]), 'Get access to 3 servers');
  assert.equal(m.afterDiscord(state([step('discord'), step('plex')], [server('PLEX')])), 'connect Plex');
});

test('sign-in windows', async t => {
  const before = { window: globalThis.window, now: Date.now };
  t.after(() => { globalThis.window = before.window; Date.now = before.now; });
  const popup = { closed: false, opener: 'page', location: { href: '' }, close() { this.closed = true; } };
  globalThis.window = { location: { origin: 'https://mum.example' }, open: () => popup };

  const plex = new URL(m.plexWindowAddress('https://app.plex.tv/auth#?clientID=mum&code=abc&context%5Bdevice%5D%5Bproduct%5D=MUM'));
  assert.equal(plex.origin + plex.pathname, 'https://app.plex.tv/auth');
  const choices = new URLSearchParams(plex.hash.slice(2));
  assert.deepEqual([...choices], [['clientID', 'mum'], ['code', 'abc'], ['context[device][product]', 'MUM'], ['forwardUrl', 'https://mum.example/sign-in-window?service=plex']]);

  const opened = m.openSignInWindow('plex');
  opened.go(plex.href);
  assert.equal(popup.opener, null, 'the other site gets no way back to this page');
  assert.equal(popup.location.href, plex.href);
  // It closes itself when it is done, so a closed window gets a moment.
  let now = 1000; Date.now = () => now;
  assert.equal(opened.abandoned(), false);
  popup.closed = true;
  assert.equal(opened.abandoned(), false);
  now += 9000; assert.equal(opened.abandoned(), false);
  now += 2000; assert.equal(opened.abandoned(), true);

  globalThis.window.open = () => null;
  const blocked = m.openSignInWindow('discord');
  assert.equal(blocked.opened, false);
  assert.equal(blocked.abandoned(), false);
});
