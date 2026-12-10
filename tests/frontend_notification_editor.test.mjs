import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The notification agent editor's sections and the agents list, rendered
// with the settings the server sends.
async function load() {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';
import * as editor from './src/components/notifications/NotificationAgentEditor';
import {NotificationAgentList} from './src/components/notifications/NotificationAgentList';
import {parseNotificationSettings,agentDraft,newAgentDraft,draftProblems} from './src/lib/notificationAgents';
export {parseNotificationSettings,agentDraft,newAgentDraft,draftProblems};
const clean=html=>html.replace(/<!-- -->/g,'');
export const render=(name,props)=>clean(renderToString(React.createElement(editor[name],props)));
export const renderList=props=>clean(renderToString(React.createElement(NotificationAgentList,props)));
`, {mock: {
    filter: s => /contexts$|hooks\/useDiscoverFeature$|hooks\/useServerOptions$|hooks\/useAccountDisplay$/.test(s),
    module: s => /contexts$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /useDiscoverFeature$/.test(s) ? 'export const useDiscoverFeature=()=>({requests:globalThis.requestsOn!==false});'
      : /useServerOptions$/.test(s) ? "export const useServerOptions=()=>({servers:[{id:2,server_nickname:'Living Room'}],loading:false});"
      : "export const useAccountDisplay=()=>({formatRelative:v=>'AGO:'+v});",
  }});
}

const triggers = [
  {id: 'PLAYBACK_START', group: 'Playback', label: 'Playback Start', placeholders: ['user', 'title', 'datetime'], fields: ['user', 'server', 'media_type'], default_title: '{user} started playing', default_message: '{title}'},
  {id: 'PLAYBACK_PAUSE', group: 'Playback', label: 'Playback Pause', note: 'Seen when MUM next reads the server’s activity.', placeholders: ['user', 'title'], fields: ['user'], default_title: '{user} paused', default_message: '{title}'},
  {id: 'SERVER_DOWN', group: 'Media server', label: 'Server Down', placeholders: ['server', 'datetime'], fields: ['server'], default_title: '{server} is down', default_message: 'MUM can’t reach {server}.'},
  {id: 'REQUEST_PENDING', group: 'Requests', label: 'Request Pending', placeholders: ['requester', 'title'], fields: ['user', 'media_type'], default_title: 'New request', default_message: '{requester} asked for {title}.'},
];
const fields = [{id: 'user', label: 'User'}, {id: 'server', label: 'Server'}, {id: 'media_type', label: 'Media type', options: [{value: 'movie', label: 'Movie'}]}, {id: 'library', label: 'Library', text: true}];
const agent = {id: 4, type: 'discord', name: 'Now playing', enabled: true, match_all: true, has_webhook: true, username: 'MUM', avatar_url: null, colour: 0x3b82f6, revision: 2,
  last_delivery_at: '2026-12-01T10:00:00Z', last_delivery_code: 'SENT', queued: 1,
  triggers: [{trigger: 'PLAYBACK_START', title: null, message: null}, {trigger: 'PLAYBACK_PAUSE', title: null, message: null}],
  conditions: [{field: 'user', operator: 'is', value: 'u1', label: 'sam'}, {field: 'server', operator: 'is_not', value: '2', label: 'Living Room'}]};

test('notification agent editor', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.requestsOn; });
  const m = await load();
  const settings = m.parseNotificationSettings({agents: [agent, {...agent, id: 5, name: 'Broken', has_webhook: false, enabled: false, triggers: []}], triggers, condition_fields: fields, public_address: false});
  const draft = m.agentDraft(settings.agents[0], settings.triggers);
  const noop = () => {};

  await t.test('the list shows each agent’s triggers, last message and switch', () => {
    const html = m.renderList({settings, onOpen: noop, onAdd: noop, onChanged: async () => {}});
    assert.match(html, /Now playing/);
    assert.match(html, /Playback ×2/);
    assert.match(html, /Last message: Sent · AGO:2026-12-01T10:00:00Z · 1 waiting/);
    assert.match(html, /No webhook saved/);
    assert.match(html, /aria-label="Edit Broken"/);
    const empty = m.renderList({settings: {...settings, agents: []}, onOpen: noop, onAdd: noop, onChanged: async () => {}});
    assert.match(empty, /No notification agents yet/);
  });

  await t.test('configuration keeps the saved webhook hidden', () => {
    const html = m.render('ConfigurationSection', {draft, update: noop, problems: m.draftProblems(draft, settings.triggers, settings.conditionFields, true), hasWebhook: true, publicAddress: false});
    assert.match(html, /A webhook is saved; paste a new URL to replace it/);
    assert.match(html, /value="#3B82F6"/);
    assert.match(html, /Set MUM’s public address/);
    const fresh = m.newAgentDraft(settings.triggers);
    const problems = m.draftProblems(fresh, settings.triggers, settings.conditionFields, false);
    assert.match(m.render('ConfigurationSection', {draft: fresh, update: noop, problems, hasWebhook: false, publicAddress: true}), /Add a webhook URL to turn this agent on/);
  });

  await t.test('triggers are grouped with their notes', () => {
    globalThis.requestsOn = false;
    const html = m.render('TriggersSection', {draft, update: noop, triggers: settings.triggers});
    for (const group of ['Playback', 'Media server', 'Requests']) assert.match(html, new RegExp(`<legend[^>]*>${group}</legend>`));
    assert.match(html, /Seen when MUM next reads the server’s activity/);
    assert.match(html, /Turn on requests in Settings → Discover to get these/);
    assert.equal((html.match(/role="checkbox" aria-checked="true"/g) ?? []).length, 2);
    globalThis.requestsOn = true;
  });

  await t.test('conditions show saved names and the all/any choice', () => {
    const html = m.render('ConditionsSection', {draft, update: noop, fields: settings.conditionFields, triggers: settings.triggers});
    assert.match(html, />sam</);
    assert.match(html, /Post when/);
    assert.match(html, /Applies to Playback, Requests/);
    const one = m.render('ConditionsSection', {draft: {...draft, conditions: [draft.conditions[0]]}, update: noop, fields: settings.conditionFields, triggers: settings.triggers});
    assert.doesNotMatch(one, /Post when/);
    const gone = m.render('ConditionsSection', {draft: {...draft, conditions: [{...draft.conditions[0], label: null}]}, update: noop, fields: settings.conditionFields, triggers: settings.triggers});
    assert.match(gone, /An account that no longer exists/);
  });

  await t.test('text lists the chosen trigger’s placeholders', () => {
    const html = m.render('TextSection', {draft, update: noop, triggers: settings.triggers, problems: {}});
    assert.match(html, /value="\{user\} started playing"/);
    for (const name of ['user', 'title', 'datetime']) assert.match(html, new RegExp(`>\\{${name}\\}</button>`));
    assert.doesNotMatch(html, />\{requester\}</);
    assert.match(m.render('TextSection', {draft: {...draft, triggers: []}, update: noop, triggers: settings.triggers, problems: {}}), /Choose triggers first/);
    assert.match(m.render('TextSection', {draft, update: noop, triggers: settings.triggers, problems: {PLAYBACK_START: '{usr} isn’t a placeholder for Playback Start.'}}), /\{usr\} isn’t a placeholder/);
  });

  await t.test('test needs a webhook and a valid configuration', () => {
    assert.doesNotMatch(m.render('TestSection', {draft, triggers: settings.triggers, agent: settings.agents[0], blocked: false}), /disabled=""/);
    assert.match(m.render('TestSection', {draft, triggers: settings.triggers, agent: settings.agents[1], blocked: false}), /Add a webhook URL in Configuration/);
    assert.match(m.render('TestSection', {draft, triggers: settings.triggers, agent: settings.agents[0], blocked: true}), /Fix the problems in Configuration/);
  });
});
