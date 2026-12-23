import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// The notification destination editor's sections and the destinations list, rendered
// with the settings the server sends.
async function load() {
  return loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';
import * as editor from './src/components/notifications/DestinationEditor';
import {DestinationList} from './src/components/notifications/DestinationList';
import {parseDestinationSettings,destinationDraft,newDestinationDraft,draftProblems} from './src/lib/destinations';
export {parseDestinationSettings,destinationDraft,newDestinationDraft,draftProblems};
export {toggleType,toggleServer,typeReach,typeReportsPlayback} from './src/components/notifications/DestinationServersPicker';
import {DestinationServersPicker} from './src/components/notifications/DestinationServersPicker';
import {ParameterList} from './src/components/notifications/ParametersDialog';
export const renderParameters=props=>clean(renderToString(React.createElement(ParameterList,props)));
export const renderPicker=props=>clean(renderToString(React.createElement(DestinationServersPicker,props)));
const clean=html=>html.replace(/<!-- -->/g,'');
export const render=(name,props)=>clean(renderToString(React.createElement(editor[name],props)));
export const renderList=props=>clean(renderToString(React.createElement(DestinationList,props)));
`, {mock: {
    filter: s => /contexts$|hooks\/useDiscoverFeature$|hooks\/useAccountDisplay$/.test(s),
    module: s => /contexts$/.test(s) ? 'export const useAlerts=()=>({success(){},error(){}});'
      : /useDiscoverFeature$/.test(s) ? 'export const useDiscoverFeature=()=>({requests:globalThis.requestsOn!==false});'
      : "export const useAccountDisplay=()=>({formatRelative:v=>'AGO:'+v});",
  }});
}

const triggers = [
  {id: 'PLAYBACK_START', group: 'Playback', label: 'Playback Start', parameters: ['user', 'title', 'datetime'], fields: ['user', 'media_type'], servers: 'playback', default_title: '{user} started playing', default_message: '{title}'},
  {id: 'PLAYBACK_PAUSE', group: 'Playback', label: 'Playback Pause', note: 'Seen when MUM next reads the server’s activity.', parameters: ['user', 'title'], fields: ['user'], servers: 'playback', default_title: '{user} paused', default_message: '{title}'},
  {id: 'SERVER_DOWN', group: 'Media server', label: 'Server Down', parameters: ['server', 'datetime'], fields: [], servers: 'any', default_title: '{server} is down', default_message: 'MUM can’t reach {server}.'},
  {id: 'REQUEST_PENDING', group: 'Requests', label: 'Request Pending', parameters: ['requester', 'title'], fields: ['user', 'media_type'], default_title: 'New request', default_message: '{requester} asked for {title}.'},
];
const parameters = [{name: 'server', group: 'General', description: 'The media server’s name.'}, {name: 'datetime', group: 'General', description: 'When it happened.', note: '2026-12-22 19:15 UTC'}, {name: 'user', group: 'General', description: 'The person’s name.'}, {name: 'title', group: 'Title', description: 'The name of what’s playing.'}, {name: 'requester', group: 'Request', description: 'Who asked for it.'}];
const fields = [{id: 'user', label: 'User'}, {id: 'media_type', label: 'Media type', options: [{value: 'movie', label: 'Movie'}]}, {id: 'library', label: 'Library', text: true}];
const destination = {id: 4, type: 'discord', name: 'Now playing', enabled: true, match_all: true, has_webhook: true, username: 'MUM', avatar_url: null, colour: 0x3b82f6, poster: 'small', summary: false, title_link: 'info', revision: 2,
  last_delivery_at: '2026-12-01T10:00:00Z', last_delivery_code: 'SENT', queued: 1,
  triggers: [{trigger: 'PLAYBACK_START', title: null, message: null}, {trigger: 'PLAYBACK_PAUSE', title: null, message: null}],
  conditions: [{field: 'user', operator: 'is', value: 'u1', label: 'sam'}, {field: 'media_type', operator: 'is_not', value: 'movie', label: null}]};
const servers = [{id: 1, name: 'Home Plex', service_type: 'plex', color: '#FF0000', playback: true}, {id: 2, name: 'Cabin Plex', service_type: 'plex', playback: true}, {id: 3, name: 'Books', service_type: 'kavita', playback: false}];

test('notification destination editor', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } delete globalThis.requestsOn; });
  const m = await load();
  const settings = m.parseDestinationSettings({destinations: [destination, {...destination, id: 5, name: 'Broken', has_webhook: false, enabled: false, triggers: []}], triggers, parameters, servers, condition_fields: fields});
  const draft = m.destinationDraft(settings.destinations[0], settings.triggers);
  const noop = () => {};

  await t.test('the list shows each destination’s triggers, last message and switch', () => {
    const html = m.renderList({settings, onOpen: noop, onDuplicate: noop, onAdd: noop, onChanged: async () => {}});
    assert.match(html, /Now playing/);
    assert.match(html, /Playback ×2/);
    assert.match(html, /Last message: Sent · AGO:2026-12-01T10:00:00Z · 1 waiting/);
    assert.match(html, /No webhook saved/);
    assert.match(html, /aria-label="Edit Broken"/);
    assert.match(html, /aria-label="More for Now playing"/, 'each row has a menu to edit, duplicate or delete');
    const empty = m.renderList({settings: {...settings, destinations: []}, onOpen: noop, onDuplicate: noop, onAdd: noop, onChanged: async () => {}});
    assert.match(empty, /No destinations yet/);
  });

  await t.test('configuration keeps the saved webhook hidden', () => {
    const html = m.render('ConfigurationSection', {draft, update: noop, problems: m.draftProblems(draft, settings.triggers, settings.conditionFields, true), hasWebhook: true});
    assert.match(html, /A webhook is saved; paste a new URL to replace it/);
    assert.match(html, /value="#3B82F6"/);
    assert.match(html, /Info card/);
    for (const label of ['Poster', 'Title link', 'Summary']) assert.match(html, new RegExp(`<label[^>]*>${label}</label>`));
    assert.doesNotMatch(html, /Link to MUM|public address/);
    const fresh = m.newDestinationDraft(settings.triggers);
    const problems = m.draftProblems(fresh, settings.triggers, settings.conditionFields, false);
    assert.match(m.render('ConfigurationSection', {draft: fresh, update: noop, problems, hasWebhook: false}), /Add a webhook URL to turn this destination on/);
    const copy = m.render('ConfigurationSection', {draft, update: noop, problems: {text: {}}, hasWebhook: true, webhookFrom: 'Now playing'});
    assert.match(copy, /Uses the webhook saved on Now playing/);
    assert.doesNotMatch(m.render('ConfigurationSection', {draft: {...draft, webhookUrl: 'x'}, update: noop, problems: {text: {}}, hasWebhook: true, webhookFrom: 'Now playing'}), /Uses the webhook saved/);
  });

  await t.test('server types show their servers; choices in every type are kept', () => {
    const render = (patch, list = settings.servers) => m.render('TriggersSection', {draft: {...draft, ...patch}, update: noop, triggers: settings.triggers, servers: list});
    const every = render({allServers: true, serviceTypes: [], servers: []});
    assert.match(every, /aria-pressed="true"[^>]*>All servers</);
    assert.match(every, /aria-label="Server type"/);
    assert.doesNotMatch(every, /aria-label="Servers"/, 'no type is open until one is clicked');
    assert.match(every, /Every server, including ones you add later/);
    assert.match(every, /All servers that report playback/);
    assert.match(every, /Not tied to a server/);
    const mixed = render({allServers: false, serviceTypes: ['kavita'], servers: [2]});
    assert.doesNotMatch(mixed, /aria-expanded="true"/, 'the editor opens on the overview, with no type open');
    assert.match(mixed, /aria-label="Plex, 1 chosen"/);
    assert.match(mixed, /aria-label="Kavita, all chosen"/);
    assert.match(mixed, /Only events from All Kavita servers, Cabin Plex\. Click a chosen one again to remove it/);
    assert.match(mixed, /title="Cabin Plex"/, 'playback comes only from the Plex server');
    assert.match(mixed, /title="All Kavita servers · Cabin Plex"/, 'server events come from both');
    const coloured = render({allServers: false, serviceTypes: [], servers: [1]});
    assert.match(coloured, /--color-plex:#FF0000/, 'a server’s tag takes its own colour');
    const books = render({allServers: false, serviceTypes: ['kavita'], servers: [], triggers: []});
    assert.doesNotMatch(books, /Playback Start/, 'nothing chosen reports playback, so no playback triggers');
    assert.match(books, /there are no playback triggers/);
    assert.match(books, />Server Down</);
    const many = Array.from({length: 21}, (_, i) => ({id: i + 1, name: `Server ${i + 1}`, serviceType: 'jellyfin', color: null, playback: true}));
    const picker = (value, viewing, list = settings.servers) => m.renderPicker({servers: list, value, onChange: noop, viewing, onView: noop});
    const open = picker({allServers: false, serviceTypes: ['kavita'], servers: [2]}, 'plex');
    assert.match(open, /aria-pressed="true"[^>]*>.*Cabin Plex</);
    assert.doesNotMatch(open, />Books</, 'only the open type’s servers are listed');
    assert.match(picker({allServers: false, serviceTypes: [], servers: [1, 2, 3]}, 'jellyfin', many), /aria-label="Servers"[^>]*>.*3 servers/, 'only a very long list of one type turns into a dropdown');
    assert.match(render({}, []), /No media servers yet/);
  });

  await t.test('an open type shows only what it can send, from its own servers', () => {
    const all = settings.servers;
    const chosen = {allServers: false, serviceTypes: [], servers: [2]};
    assert.deepEqual(m.typeReach('playback', all, chosen, 'plex').sources.map(x => x.label), ['Cabin Plex']);
    assert.deepEqual(m.typeReach('any', all, chosen, 'kavita'), {text: 'No Kavita server chosen', sources: [], off: true}, 'nothing chosen in the open type');
    assert.deepEqual(m.typeReach('any', all, {allServers: false, serviceTypes: ['kavita'], servers: [2]}, 'kavita').sources.map(x => x.label), ['All Kavita servers']);
    assert.deepEqual(m.typeReach('any', all, {allServers: true, serviceTypes: [], servers: []}, 'kavita').sources.map(x => x.label), ['All Kavita servers'], 'every server includes the open type');
    assert.equal(m.typeReach('', all, chosen, 'kavita').text, 'Not tied to a server');
    assert.equal(m.typeReportsPlayback(all, 'kavita'), false, 'its playback triggers are hidden');
    assert.equal(m.typeReportsPlayback(all, 'plex'), true);
  });

  await t.test('choosing and unchoosing keeps the other types', () => {
    const [home, cabin, books] = settings.servers;
    const every = {allServers: true, serviceTypes: [], servers: []};
    const jelly = m.toggleServer(every, books);
    assert.deepEqual(jelly, {allServers: false, serviceTypes: [], servers: [3]}, 'the first choice replaces every server');
    const both = m.toggleServer(jelly, cabin);
    assert.deepEqual(both, {allServers: false, serviceTypes: [], servers: [3, 2]}, 'a server of another type is added, not swapped');
    const allPlex = m.toggleType(both, 'plex', settings.servers);
    assert.deepEqual(allPlex, {allServers: false, serviceTypes: ['plex'], servers: [3]}, 'a whole type replaces its single servers');
    assert.deepEqual(m.toggleServer(allPlex, home), {allServers: false, serviceTypes: [], servers: [3, 1]}, 'picking one server narrows the type');
    assert.deepEqual(m.toggleType(allPlex, 'plex', settings.servers), jelly);
    assert.deepEqual(m.toggleServer(jelly, books), every, 'unchoosing the last one goes back to every server');
  });

  await t.test('triggers are grouped with their notes', () => {
    globalThis.requestsOn = false;
    const html = m.render('TriggersSection', {draft, update: noop, triggers: settings.triggers, servers: settings.servers});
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
    assert.doesNotMatch(html, />Server</, 'servers are chosen in Triggers, not as a condition');
    const one = m.render('ConditionsSection', {draft: {...draft, conditions: [draft.conditions[0]]}, update: noop, fields: settings.conditionFields, triggers: settings.triggers});
    assert.doesNotMatch(one, /Post when/);
    const gone = m.render('ConditionsSection', {draft: {...draft, conditions: [{...draft.conditions[0], label: null}]}, update: noop, fields: settings.conditionFields, triggers: settings.triggers});
    assert.match(gone, /An account that no longer exists/);
  });

  await t.test('text lists the triggers that are on, closed until clicked', () => {
    const text = (extra = {}) => m.render('TextSection', {draft, update: noop, triggers: settings.triggers, parameters: settings.parameters, problems: {}, ...extra});
    const html = text();
    assert.match(html, /Playback Start/);
    assert.match(html, /Playback Pause/);
    assert.doesNotMatch(html, /Server Down|Request Pending/);
    assert.equal(html.match(/aria-expanded="false"/g).length, 2);
    assert.doesNotMatch(html, /<textarea/);
    assert.match(html, /<label[^>]*>Show all triggers<\/label>/);
    assert.match(text({draft: {...draft, triggers: []}}), /No triggers are on/);
    const wrong = text({problems: {SERVER_DOWN: 'x'}});
    assert.match(wrong, /Server Down/, 'a trigger that is off is listed while its text stops saving');
    assert.match(wrong, /Needs attention/);
    assert.match(wrong, />Off</);
  });

  await t.test('an open trigger has its text, then Default, Preview and Parameters', () => {
    const fields = (extra = {}) => m.render('TriggerTextFields', {trigger: settings.triggers[0], parameters: settings.parameters, text: draft.text.PLAYBACK_START, onChange: noop, onPreview: noop, ...extra});
    const html = fields();
    assert.match(html, /value="\{user\} started playing"/);
    assert.doesNotMatch(html, />\{user\}</, 'the list is in its own dialog');
    assert.ok(html.indexOf('<textarea') < html.indexOf('Default</button>') && html.indexOf('Default</button>') < html.indexOf('Preview</button>') && html.indexOf('Preview</button>') < html.indexOf('Parameters</button>'));
    assert.match(html, /disabled=""/, 'nothing to go back to');
    assert.doesNotMatch(fields({text: {title: 'Mine', message: '{title}'}}), /disabled=""/);
    assert.match(fields({problem: '{usr} isn’t a parameter for Playback Start.'}), /\{usr\} isn’t a parameter/);
  });

  await t.test('the parameter list shows names, descriptions and categories with a search', () => {
    const html = m.renderParameters({parameters: settings.parameters, trigger: settings.triggers[0], onPick: noop});
    assert.match(html, /aria-label="Search parameters"/);
    assert.match(html, /<h4[^>]*>General<\/h4>[\s\S]*\{datetime\}[\s\S]*When it happened\.[\s\S]*\(2026-12-22 19:15 UTC\)[\s\S]*<h4[^>]*>Title<\/h4>/);
    assert.doesNotMatch(html, /\{requester\}|\{server\}/);
    assert.match(html, /background-color:var\(--badge-color\);border-color:var\(--badge-color\);color:oklch\(from var\(--badge-color\)[^>]*>(<[^>]*>)*\{user\}/, 'names are solid badges with black or white text to suit the colour');
  });

  await t.test('test needs a webhook and a valid configuration', () => {
    assert.doesNotMatch(m.render('TestSection', {draft, triggers: settings.triggers, destination: settings.destinations[0], blocked: false}), /disabled=""/);
    assert.match(m.render('TestSection', {draft, triggers: settings.triggers, destination: settings.destinations[1], blocked: false}), /Add a webhook URL in Configuration/);
    assert.match(m.render('TestSection', {draft, triggers: settings.triggers, destination: settings.destinations[0], blocked: true}), /Fix the problems in Configuration/);
  });
});

test('the preview shows the info card', async t => {
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const c of channels) { c.port1.close(); c.port2.close(); } });
  const m = await loadFrontend(`
import React from 'react';import {renderToString} from 'react-dom/server';
import {DiscordPreview} from './src/components/notifications/DiscordPreview';
export const render=preview=>renderToString(React.createElement(DiscordPreview,{preview})).replace(/<!-- -->/g,'');`);
  const plain = {username: 'MUM', avatarUrl: null, title: 'Sample User started playing', description: 'Big Buck Bunny', colour: 1, timestamp: '2026-12-22T19:15:00Z', url: null, thumbnail: null, image: null, fields: []};
  assert.doesNotMatch(m.render(plain), /<img/);
  const html = m.render({...plain, url: 'https://www.themoviedb.org/movie/10378', thumbnail: 'https://image.tmdb.org/t/p/w342/bunny.jpg', fields: [{name: 'View Details', value: '[The Movie Database](https://www.themoviedb.org/movie/10378)'}]});
  assert.match(html, /<img[^>]*src="https:\/\/image\.tmdb\.org\/t\/p\/w342\/bunny\.jpg"/);
  assert.match(html, /title="https:\/\/www\.themoviedb\.org\/movie\/10378"/, 'the title shows where it links');
  assert.match(html, />The Movie Database</);
  assert.match(m.render({...plain, image: 'https://image.tmdb.org/t/p/w342/bunny.jpg'}), /<img/);
});

test('Preview opens the Discord message in its own dialog', async () => {
  const {readFile} = await import('node:fs/promises');
  const read = path => readFile(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
  const [editor, dialog, preview] = await Promise.all(['DestinationEditor', 'TextPreviewDialog', 'DiscordPreview'].map(name => read(`components/notifications/${name}.tsx`)));
  assert.match(editor, /<TextPreviewDialog /);
  assert.doesNotMatch(editor, /<DiscordPreview|previewDestination/, 'the Test tab only sends');
  assert.match(dialog, /previewDestination\(draft, trigger, \{ showParameters: !actual, signal: controller\.signal \}\)/);
  assert.match(dialog, /controller\.abort\(\)/);
  // It opens on the text people will read; the switch shows the parameters behind it.
  assert.match(dialog, /useState\(true\)/);
  // It looks like a Discord message: who posts it, the embed with its colour bar, and Discord formatting.
  assert.match(preview, /discordMarkdown\(/);
  assert.match(preview, /borderLeftColor/);
  assert.match(preview, />APP</);
  assert.match(preview, /Discord uses the webhook’s own/);
});
