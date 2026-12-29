import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const bot = () => ({ revision: 3, enabled: true, token_set: true, bot_name: 'Home bot', invite_url: 'https://discord.com/oauth2/authorize?client_id=1', state: 'connected', problem: null,
  live_message: { enabled: true, channel: { id: '9', name: 'media-status', discord_server_id: '8', discord_server_name: 'Movie Night' }, show_people: false,
    shows: { status: true, streams: true, transcoding: false, bandwidth: false, library_totals: true, downloads: false, statistics: true }, updated_at: null, problem: null },
  statistics_channels: { enabled: true, discord_server: { id: '8', name: 'Movie Night' }, layout: 'one_category', shows: { status: true, streams: true, transcoding: false, bandwidth: false, library_totals: true }, servers: [2, 1], libraries: [20], problem: null },
  requests: { enabled: true, discord_server: { id: '8', name: 'Movie Night' }, channel: null, review_channel: { id: '7', name: 'request-review' }, issues: true, linking_ready: true, problem: null },
  maintenance: { enabled: false, servers: [2], reason: 'New disk', ends_at: null },
  servers: [
    { id: 2, server_nickname: 'Home', service_type: 'plex', chosen: true, libraries: [{ id: 21, name: 'Movies', library_type: 'movie', chosen: true }, { id: 20, name: 'Shows', library_type: 'show', chosen: false }] },
    { id: 1, server_nickname: 'Attic', service_type: 'jellyfin', chosen: false, libraries: [] }] });
const load = () => loadFrontend("export * from './src/lib/discordBot';");

test('the Bot tab saves exactly what is chosen', async () => {
  const m = await load();
  const form = m.discordBotForm(bot());
  assert.deepEqual(m.discordBotPayload(form, 3), { revision: 3, enabled: true, servers: [2], libraries: [21],
    live_message: { enabled: true, channel_id: '9', show_people: false, shows: { status: true, streams: true, transcoding: false, bandwidth: false, library_totals: true, downloads: false, statistics: true } },
    statistics_channels: { enabled: true, discord_server_id: '8', layout: 'one_category', shows: { status: true, streams: true, transcoding: false, bandwidth: false, library_totals: true }, servers: [1, 2], libraries: [20] },
    requests: { enabled: true, discord_server_id: '8', channel_id: '', review_channel_id: '7', issues: true },
    maintenance: { enabled: false, servers: [2], reason: 'New disk', ends_at: null } });
  const more = { ...form, servers: m.withChoice(form.servers, 1, true), libraries: m.withChoice(form.libraries, 20, true) };
  assert.deepEqual(m.discordBotPayload(more, 3).servers, [1, 2]);
  assert.deepEqual(m.discordBotPayload(more, 3).libraries, [20, 21]);
});

test('choosing something and taking it back leaves nothing to save', async () => {
  const m = await load();
  const form = m.discordBotForm(bot());
  assert.equal(m.discordBotChanged(form, bot()), false);
  const without = { ...form, servers: m.withChoice(m.withChoice(form.servers, 1, true), 2, false) };
  assert.equal(m.discordBotChanged(without, bot()), true);
  assert.equal(m.discordBotChanged({ ...form, servers: m.withChoice(m.withChoice(without.servers, 2, true), 1, false) }, bot()), false);
  assert.equal(m.discordBotChanged({ ...form, showPeople: true }, bot()), true);
});

test('every reason the server gives has its own words', async () => {
  const m = await load();
  assert.equal(m.discordBotProblem(null), null);
  assert.equal(m.liveMessageProblem(null), null);
  const words = ['token_refused', 'key_lost', 'connection_refused'].map(m.discordBotProblem);
  const live = ['no_access', 'channel_gone', 'unreachable', 'refused'].map(m.liveMessageProblem);
  assert.equal(new Set([...words, ...live]).size, 7);
});

test('who may set up the bot follows its own permission', async () => {
  const m = await loadFrontend("export * from './src/router/routePaths'; export * from './src/lib/rolePermissions';");
  const only = permission => name => name === permission;
  assert.equal(m.canOpenPage('/admin/settings/integrations/discord/bot', only('discord_bot')), true);
  assert.equal(m.canOpenPage('/admin/settings/integrations/discord/bot', only('integrations_destinations')), false);
  assert.equal(m.canOpenPage('/admin/settings/integrations/discord', only('discord_bot')), false);
  assert.equal(m.canOpenPage('/admin/settings/integrations', only('discord_bot')), true);
  assert.ok(m.SETTINGS_PERMISSIONS.some(p => p.id === 'discord_bot' && p.parent === 'manage_settings'));
});

test('the preview lists the channels a choice creates', async () => {
  const m = await load();
  const form = m.discordBotForm(bot());
  const names = (channels) => m.statisticsCategories({ ...form, channels: { ...form.channels, ...channels } }, bot().servers).map((c) => [c.name, ...c.channels.map((one) => one.name)]);
  assert.deepEqual(names({}), [['📊 Media servers', '🟢 Home: Online', '🟢 Attic: Online', '▶️ Streams: 2', '📺 Shows: 1,234']]);
  assert.deepEqual(names({ layout: 'per_server' }), [['📊 Home', '🟢 Status: Online', '▶️ Streams: 2', '📺 Shows: 1,234'], ['📊 Attic', '🟢 Status: Online', '▶️ Streams: 2']]);
  assert.deepEqual(names({ servers: [] }), []);
  assert.deepEqual(names({ servers: [1], shows: { ...form.channels.shows, status: false, streams: false } }), []);
  const many = [{ id: 1, server_nickname: 'Big', service_type: 'plex', chosen: false, libraries: Array.from({ length: 60 }, (_, i) => ({ id: i + 100, name: `L${i}`, library_type: 'movie', chosen: false })) }];
  const [full] = m.statisticsCategories({ ...form, channels: { ...form.channels, servers: [1], libraries: many[0].libraries.map((l) => l.id) } }, many);
  assert.equal(full.channels.length, 50);
  assert.equal(full.left, 12);
});

test('only numbers can be a channel', async () => {
  const m = await load();
  assert.deepEqual(m.LIVE_MESSAGE_STATISTICS.map((s) => s.key).filter(m.isChannelStatistic), ['status', 'streams', 'transcoding', 'bandwidth', 'library_totals']);
  assert.equal(new Set(['token_refused', 'no_access', 'unreachable', 'refused'].map(m.statisticsChannelsProblem)).size, 4);
});

test('requests say why they do not work, and start in the likely Discord server', async () => {
  const m = await load();
  assert.equal(m.discordRequestsProblem(null), null);
  assert.equal(new Set(['token_refused', 'no_access', 'channel_gone', 'unreachable', 'refused', 'requests_off'].map(m.discordRequestsProblem)).size, 6);
  assert.equal(m.likelyDiscordServer(bot(), null), '8');
  const quiet = { ...bot(), live_message: { ...bot().live_message, channel: null } };
  assert.equal(m.likelyDiscordServer(quiet, [{ id: '5', name: 'Only one', channels: [] }]), '5');
  assert.equal(m.likelyDiscordServer(quiet, [{ id: '5', name: 'One', channels: [] }, { id: '6', name: 'Two', channels: [] }]), '');
});

test('maintenance keeps its end to the minute and says what is missing', async () => {
  const m = await load();
  const saved = { ...bot(), maintenance: { enabled: true, servers: [2], reason: '', ends_at: '2027-01-05T21:30:00Z' } };
  const form = m.discordBotForm(saved);
  assert.equal(m.discordBotChanged(form, saved), false);
  assert.equal(Date.parse(m.discordBotPayload(form, 1).maintenance.ends_at), Date.parse('2027-01-05T21:30:00Z'));
  const end = Date.parse('2027-01-05T21:30:00Z');
  const change = (maintenance) => ({ ...form, maintenance: { ...form.maintenance, ...maintenance } });
  assert.equal(m.maintenanceMistake(form, end - 1), null);
  assert.match(m.maintenanceMistake(form, end), /already passed/);
  assert.match(m.maintenanceMistake(change({ servers: [] }), end - 1), /Choose which/);
  assert.equal(m.maintenanceMistake(change({ on: false, servers: [] }), end), null);
  assert.equal(m.discordBotPayload(change({ on: false }), 1).maintenance.ends_at, null);
});

test('maintenance is offered for the servers Discord shows', async () => {
  const m = await load();
  const form = { ...m.discordBotForm(bot()), maintenance: { on: true, servers: [1], reason: '', endsAt: '' } };
  assert.deepEqual(m.serversInDiscord(form).sort(), [1, 2]);
  assert.deepEqual(m.serversInDiscord({ ...form, channels: { ...form.channels, on: false } }), [2]);
  // Server 1 is only in the statistics channels, and only their status shows it.
  assert.equal(m.maintenanceUnseen(form), false);
  assert.equal(m.maintenanceUnseen({ ...form, channels: { ...form.channels, shows: { ...form.channels.shows, status: false } } }), true);
  assert.equal(m.maintenanceUnseen({ ...form, live: true, maintenance: { ...form.maintenance, servers: [2] } }), false);
});
