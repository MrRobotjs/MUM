import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';
import {loadFrontend} from './frontendLoader.mjs';

const read = path => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8');
const topic = {id: 'request_approved', group: 'yours', in_mum: true, on_devices: false, always_in_mum: false};
const device = {id: 4, user_agent: 'Chrome', this_device: true, created_at: '2026-12-01T00:00:00Z', last_used_at: '2026-12-02T00:00:00Z'};
const answer = {topics: [topic], hide_details: false, devices: [device], device_key: 'AQID'};
const ENTRY = "export * from './src/lib/notificationSettings';export * from './src/lib/deviceNotifications';";

test('notification settings are read strictly and every topic MUM sends has a name', async () => {
  const m = await loadFrontend(ENTRY);
  const settings = m.parseNotificationSettings(answer);
  assert.deepEqual(settings.topics, [{id: 'request_approved', group: 'yours', inMum: true, onDevices: false, alwaysInMum: false}]);
  assert.equal(settings.devices[0].thisDevice, true);
  assert.equal(settings.deviceKey, 'AQID');
  for (const bad of [null, {...answer, device_key: ''}, {...answer, hide_details: 1}, {...answer, topics: [{...topic, group: 'x'}]}, {...answer, topics: [null]}, {...answer, devices: [{...device, last_used_at: 'soon'}]}]) {
    assert.throws(() => m.parseNotificationSettings(bad));
  }
  const source = read('server/notification_settings.go');
  const ids = [...source.matchAll(/\{ID: "([a-z_]+)", Group:/g)].map(x => x[1]);
  assert.deepEqual(ids.sort(), Object.keys(m.TOPIC_TEXT).sort());
  const changed = m.withNotificationChange(settings, {topic: {...settings.topics[0], onDevices: true}});
  assert.equal(changed.topics[0].onDevices, true);
  assert.equal(changed.hideDetails, false);
  assert.equal(m.withNotificationChange(settings, {hideDetails: true}).hideDetails, true);
});

const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)';
const windowWith = ({secure = true, agent = 'Mozilla/5.0 (Linux; Android 15)', touch = 5, standalone = false, permission = 'default', push = true} = {}) => ({
  isSecureContext: secure,
  matchMedia: () => ({matches: standalone}),
  navigator: {userAgent: agent, maxTouchPoints: touch, ...(push ? {serviceWorker: {}} : {})},
  ...(push ? {PushManager: class {}, Notification: {permission}} : {}),
});

test('each device is told what it needs before notifications can be on', async () => {
  const {deviceSupport} = await loadFrontend(ENTRY);
  assert.equal(deviceSupport(windowWith()), 'ready');
  assert.equal(deviceSupport(windowWith({permission: 'denied'})), 'blocked');
  assert.equal(deviceSupport(windowWith({push: false})), 'unsupported');
  assert.equal(deviceSupport(windowWith({secure: false, push: false})), 'insecure');
  assert.equal(deviceSupport(windowWith({agent: IPHONE, push: false})), 'install');
  assert.equal(deviceSupport(windowWith({agent: IPHONE, standalone: true})), 'ready');
  const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)';
  assert.equal(deviceSupport(windowWith({agent: mac, push: false})), 'install', 'an iPad');
  assert.equal(deviceSupport(windowWith({agent: mac, touch: 0})), 'ready', 'a Mac');
});

// A browser whose permission answer and server answers the test chooses.
async function browser(t, {permission = 'granted', saveStatus = 200, key = [1, 2, 3], subscribed = false, unreachable = false} = {}) {
  const calls = [], stored = new Map();
  const bytes = list => Uint8Array.from(list).buffer;
  const made = applicationServerKey => ({endpoint: 'https://push.example/1', options: {applicationServerKey},
    getKey: name => bytes(name === 'auth' ? [251, 255] : [4, 5]), unsubscribe: async () => { calls.push('unsubscribe'); current = null; return true; }});
  let current = subscribed ? made(bytes(key)) : null;
  const pushManager = {getSubscription: async () => current, subscribe: async options => { calls.push(['subscribe', options]); if (unreachable) return new Promise(() => {}); return current = made(bytes([1, 2, 3])); }};
  const old = Object.fromEntries(['window', 'navigator', 'Notification', 'localStorage'].map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
  const set = (name, value) => Object.defineProperty(globalThis, name, {value, configurable: true, writable: true});
  const Notification = {permission, requestPermission: async () => { calls.push('ask'); return permission; }};
  const navigator = {userAgent: 'Android', maxTouchPoints: 5, serviceWorker: {
    register: async path => { calls.push(['register', path]); }, ready: Promise.resolve({pushManager}), getRegistration: async () => ({pushManager})}};
  set('Notification', Notification); set('navigator', navigator);
  set('localStorage', {getItem: k => stored.get(k) ?? null, setItem: (k, v) => stored.set(k, v), removeItem: k => stored.delete(k)});
  set('window', {isSecureContext: true, matchMedia: () => ({matches: false}), navigator, Notification, PushManager: class {}});
  t.after(() => { for (const [name, was] of Object.entries(old)) if (was) Object.defineProperty(globalThis, name, was); else delete globalThis[name]; });
  globalThis.__mumRequest = async (path, init) => {
    calls.push([init?.method ?? 'GET', path, init?.body ? JSON.parse(init.body) : undefined]);
    if (init?.method === 'POST' && saveStatus !== 200 && (saveStatus !== 410 || JSON.parse(init.body).renew)) throw {status: saveStatus};
    return {data: answer};
  };
  const m = await loadFrontend(ENTRY, {mock: {filter: /util\/apiClient$/, module: () =>
    'export class ApiError extends Error{static [Symbol.hasInstance](e){return typeof e?.status==="number"}};export const requestJson=(...a)=>globalThis.__mumRequest(...a);'}});
  return {m, calls, stored};
}
const saved = extra => ['POST', '/api/account/notification-devices', {endpoint: 'https://push.example/1', p256dh: 'BAU', auth: '-_8', ...extra}];

test('turning on asks first, subscribes with this MUM’s key and saves the device', async t => {
  const {m, calls, stored} = await browser(t);
  assert.equal(await m.turnOnDeviceNotifications('ann', 'AQID'), 'on');
  assert.deepEqual(calls, ['ask', ['register', '/notifications-worker.js'], ['subscribe', {userVisibleOnly: true, applicationServerKey: 'AQID'}], saved()]);
  assert.equal(stored.get('mum:device-notifications'), 'ann');
});

test('refusing or closing the popup saves nothing', async t => {
  for (const [permission, result] of [['denied', 'blocked'], ['default', 'dismissed']]) {
    const {m, calls, stored} = await browser(t, {permission});
    assert.equal(await m.turnOnDeviceNotifications('ann', 'AQID'), result);
    assert.deepEqual(calls, ['ask']);
    assert.equal(stored.size, 0);
  }
});

test('a notification service that never answers ends with an error', async t => {
  const {m, stored} = await browser(t, {unreachable: true});
  t.mock.timers.enable({apis: ['setTimeout']});
  const result = assert.rejects(m.turnOnDeviceNotifications('ann', 'AQID'), /couldn’t reach its notification service/);
  for (let i = 0; i < 20; i++) await Promise.resolve();
  t.mock.timers.tick(30_000);
  await result;
  assert.equal(stored.size, 0);
});

test('turning on never reuses an old subscription, which may no longer work', async t => {
  const {m, calls} = await browser(t, {subscribed: true});
  await m.turnOnDeviceNotifications('ann', 'AQID');
  assert.equal(calls[2], 'unsubscribe');
  assert.equal(calls[3][0], 'subscribe');
});

test('renewing replaces a subscription for another key', async t => {
  const {m, calls, stored} = await browser(t, {subscribed: true, key: [9]});
  stored.set('mum:device-notifications', 'ann');
  await m.keepDeviceNotifications('ann');
  assert.deepEqual(calls.slice(2, 4).map(c => Array.isArray(c) ? c[0] : c), ['unsubscribe', 'subscribe']);
  assert.deepEqual(calls.at(-1), saved({renew: true}));
});

test('opening MUM renews the device of the same account without asking', async t => {
  const {m, calls, stored} = await browser(t, {subscribed: true});
  await m.keepDeviceNotifications('ann');
  assert.deepEqual(calls, [], 'never turned on here');
  stored.set('mum:device-notifications', 'ann');
  await m.keepDeviceNotifications('ann');
  assert.deepEqual(calls.at(-1), saved({renew: true}));
  assert.ok(!calls.includes('ask') && !calls.includes('unsubscribe'));
});

test('an address that stopped working is replaced without asking', async t => {
  const {m, calls, stored} = await browser(t, {subscribed: true, saveStatus: 410});
  stored.set('mum:device-notifications', 'ann');
  await m.keepDeviceNotifications('ann');
  assert.deepEqual(calls.slice(-4).map(c => Array.isArray(c) ? c[0] : c), ['register', 'unsubscribe', 'subscribe', 'POST']);
  assert.deepEqual(calls.at(-1), saved());
  assert.equal(stored.get('mum:device-notifications'), 'ann');
});

test('a device removed from the list or used by someone else is turned off', async t => {
  const removed = await browser(t, {subscribed: true, saveStatus: 409});
  removed.stored.set('mum:device-notifications', 'ann');
  await removed.m.keepDeviceNotifications('ann');
  assert.equal(removed.calls.at(-1), 'unsubscribe');
  assert.equal(removed.stored.size, 0);
  const other = await browser(t, {subscribed: true});
  other.stored.set('mum:device-notifications', 'ann');
  await other.m.keepDeviceNotifications('bob');
  assert.deepEqual(other.calls, ['unsubscribe']);
  // A server that can't answer leaves everything as it is.
  const down = await browser(t, {subscribed: true, saveStatus: 503});
  down.stored.set('mum:device-notifications', 'ann');
  await assert.rejects(down.m.keepDeviceNotifications('ann'));
  assert.ok(!down.calls.includes('unsubscribe'));
});

test('the background script shows every message and opens only MUM’s own pages', async () => {
  const handlers = {}, shown = [], opened = [], focused = [];
  let windows = [];
  const self = {location: {origin: 'https://mum.example'}, addEventListener: (name, f) => { handlers[name] = f; }, skipWaiting() {},
    registration: {showNotification: async (title, options) => { shown.push([title, options]); }},
    clients: {claim() {}, matchAll: async () => windows, openWindow: async url => { opened.push(url); }}};
  vm.runInNewContext(read('frontend/public/notifications-worker.js'), {self, URL});
  const push = async data => { let done; handlers.push({data, waitUntil: p => { done = p; }}); await done; };
  await push({json: () => ({title: 'Ready', body: 'Dune is available.', url: '/requests', tag: '7'})});
  assert.deepEqual(JSON.parse(JSON.stringify(shown[0])), ['Ready', {body: 'Dune is available.', tag: '7', icon: '/icons/mum-192.png', data: {url: '/requests'}}]);
  await push(null); await push({json() { throw Error('bad'); }});
  assert.deepEqual(shown.slice(1).map(x => x[0]), ['MUM', 'MUM']);
  const click = async url => { let done; handlers.notificationclick({notification: {close() {}, data: {url}}, waitUntil: p => { done = p; }}); await done; };
  await click('/requests'); await click('https://evil.example/'); await click('//evil.example/x'); await click(undefined);
  assert.deepEqual(opened, ['https://mum.example/requests', ...Array(3).fill('https://mum.example/')]);
  windows = [{url: 'https://mum.example/requests', focus: async () => { focused.push(1); }}];
  await click('/requests');
  assert.equal(focused.length, 1);
  assert.equal(opened.length, 4);
  assert.ok(!handlers.fetch);
});

test('the bell’s list accepts server and invitation notices with their pages', () => {
  const source = read('frontend/src/lib/notifications.ts');
  for (const kind of ['SERVER_DOWN', 'SERVER_UP', 'INVITATION_USED']) assert.ok(source.includes(`'${kind}'`));
  assert.match(source, /admin\\\/\(subscriptions\|invites\|servers\)/);
});
