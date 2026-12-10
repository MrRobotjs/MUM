import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/notificationAgents';export {setAccessToken} from './src/store/authStore';");
const hook = 'https://discord.com/api/webhooks/123456789012345678/Fixture_webhook-token_0123456789abcdefABCDEF';
const saved = {enabled: true, has_webhook: true, username: 'MUM', events: ['REQUEST_DECLINED', 'REQUEST_PENDING', 'SOMETHING_ELSE'], revision: 3,
  last_delivery_at: '2026-12-01T10:00:00Z', last_delivery_code: 'WEBHOOK_INVALID', queued: 2};

test('Notification agents', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('reads the Discord agent in the screen’s order', async () => {
    globalThis.fetch = async () => Response.json({data: {discord: saved, events: [], public_address: true}});
    const agents = await a.fetchNotificationAgents(a.NOTIFICATION_AGENTS_PATH);
    assert.deepEqual(agents.discord.events, ['REQUEST_PENDING', 'REQUEST_DECLINED']);
    assert.deepEqual(agents.discord.lastDelivery, {code: 'WEBHOOK_INVALID', text: 'Discord doesn’t recognise this webhook; it may have been deleted', ok: false});
    assert.equal(agents.publicAddress, true);
    for (const discord of [null, {...saved, revision: 0}, {...saved, enabled: 'yes'}, {...saved, events: 'all'}]) {
      globalThis.fetch = async () => Response.json({data: {discord}});
      await assert.rejects(a.fetchNotificationAgents(a.NOTIFICATION_AGENTS_PATH));
    }
  });

  await t.test('changes are measured against what is saved', () => {
    const agent = a.parseNotificationAgents({discord: saved}).discord;
    const form = a.discordAgentForm(agent);
    assert.equal(form.webhookUrl, '');
    assert.equal(a.discordAgentChanged(form, agent), false);
    assert.equal(a.discordAgentChanged({...form, events: ['REQUEST_DECLINED', 'REQUEST_PENDING']}, agent), false);
    assert.equal(a.discordAgentChanged({...form, events: ['REQUEST_PENDING']}, agent), true);
    assert.equal(a.discordAgentChanged({...form, username: ' MUM '}, agent), false);
    assert.equal(a.discordAgentChanged({...form, webhookUrl: hook}, agent), true);
  });

  await t.test('only Discord webhook addresses are accepted', () => {
    assert.equal(a.validWebhook(hook), true);
    assert.equal(a.validWebhook(hook.replace('discord.com', 'discord.com.example')), false);
    assert.equal(a.validWebhook(hook.replace('https', 'http')), false);
    assert.equal(a.validWebhook('https://discord.com/api/webhooks/1/x'), false);
  });

  await t.test('saves and tests send what the server expects', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: {saved: true}}); };
    const form = {enabled: true, webhookUrl: ` ${hook} `, username: ' MUM ', events: ['REQUEST_AVAILABLE', 'REQUEST_PENDING']};
    await a.saveDiscordAgent(form, 3);
    await a.testDiscordAgent(form);
    assert.deepEqual(sent, [
      ['PUT', '/api/settings/notifications/discord', {revision: 3, enabled: true, webhook_url: hook, username: 'MUM', events: ['REQUEST_PENDING', 'REQUEST_AVAILABLE']}],
      ['POST', '/api/settings/notifications/discord/test', {webhook_url: hook, username: 'MUM'}],
    ]);
  });
});

test('Settings → Notifications is reachable', async () => {
  const [router, nav, settings] = await Promise.all(['src/router/AppRouter.tsx', 'src/components/layout/NavSettings.tsx', 'src/pages/AdminSettingsPage.tsx']
    .map(path => readFile(new URL(`../frontend/${path}`, import.meta.url), 'utf8')));
  assert.match(router, /path: 'settings\/notifications', component: AdminSettingsNotificationsPage/);
  assert.match(nav, /title: 'Notifications',\s+url: '\/admin\/settings\/notifications'/);
  assert.match(settings, /href="\/admin\/settings\/notifications"/);
});
