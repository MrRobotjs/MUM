import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/destinations';export {setAccessToken} from './src/store/authStore';");
const hook = 'https://discord.com/api/webhooks/123456789012345678/Fixture_webhook-token_0123456789abcdefABCDEF';
const triggers = [
  {id: 'PLAYBACK_START', group: 'Playback', label: 'Playback Start', parameters: ['user', 'title', 'datetime'], fields: ['user'], servers: 'playback', default_title: '{user} started playing', default_message: '{title}'},
  {id: 'PLAYBACK_STOP', group: 'Playback', label: 'Playback Stop', parameters: ['user', 'title', 'datetime'], fields: ['user'], servers: 'playback', default_title: '{user} stopped playing', default_message: '{title}'},
  {id: 'REQUEST_PENDING', group: 'Requests', label: 'Request Pending', parameters: ['requester', 'title'], fields: ['user'], default_title: 'New request', default_message: '{requester} asked for {title}.'},
];
const parameters = [{name: 'server', group: 'General', description: 'The media server’s name.'}, {name: 'datetime', group: 'General', description: 'When it happened.', note: '2026-12-22 19:15 UTC'}, {name: 'user', group: 'General', description: 'The person’s name.'}, {name: 'title', group: 'Title', description: 'The name of what’s playing.'}, {name: 'requester', group: 'Request', description: 'Who asked for it.'}];
const fields = [
  {id: 'user', label: 'User'},
  {id: 'media_type', label: 'Media type', options: [{value: 'movie', label: 'Movie'}]},
  {id: 'library', label: 'Library', text: true},
];
const destination = {id: 4, type: 'discord', name: 'Playback', enabled: true, match_all: false, all_servers: false, service_types: ['kavita'], servers: [2], has_webhook: true, username: 'MUM', avatar_url: null, colour: 0x00ff00, poster: 'large', summary: true, title_link: 'none', revision: 3,
  last_delivery_at: '2026-12-01T10:00:00Z', last_delivery_code: 'WEBHOOK_INVALID', queued: 2,
  triggers: [{trigger: 'PLAYBACK_START', title: null, message: 'Now: {title}'}, {trigger: 'SOMETHING_NEW', title: null, message: null}],
  conditions: [{field: 'user', operator: 'is', value: 'u1', label: 'sam'}]};
const servers = [{id: 1, name: 'Home Plex', service_type: 'plex', color: '#FF0000', playback: true}, {id: 2, name: 'Books', service_type: 'kavita', playback: false}];
const settings = {destinations: [destination], triggers, parameters, servers, condition_fields: fields};

test('Notification destinations', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('reads destinations, triggers and condition details', async () => {
    globalThis.fetch = async () => Response.json({data: settings});
    const s = await a.fetchDestinationSettings(a.DESTINATIONS_PATH);
    assert.deepEqual(s.destinations[0].triggers.map(x => x.trigger), ['PLAYBACK_START'], 'unknown triggers are left out');
    assert.deepEqual(s.destinations[0].lastDelivery, {code: 'WEBHOOK_INVALID', text: 'Discord doesn’t recognise this webhook; it may have been deleted', ok: false});
    assert.equal(s.destinations[0].conditions[0].label, 'sam');
    assert.deepEqual(s.conditionFields.map(f => [f.id, f.text, f.options?.length ?? null]), [['user', false, null], ['media_type', false, 1], ['library', true, null]]);
    assert.equal(s.triggers[0].defaultTitle, '{user} started playing');
    assert.deepEqual(s.triggers.map(x => x.servers), ['playback', 'playback', ''], 'a trigger with no servers kind is not tied to a server');
    assert.deepEqual(s.servers, [{id: 1, name: 'Home Plex', serviceType: 'plex', color: '#FF0000', playback: true}, {id: 2, name: 'Books', serviceType: 'kavita', color: null, playback: false}]);
    assert.deepEqual([s.destinations[0].allServers, s.destinations[0].serviceTypes, s.destinations[0].servers], [false, ['kavita'], [2]]);
    for (const bad of [null, {...settings, destinations: 'x'}, {...settings, destinations: [{...destination, revision: 0}]}, {...settings, destinations: [{...destination, poster: 'huge'}]}, {...settings, destinations: [{...destination, title_link: undefined}]}, {...settings, destinations: [{...destination, type: 'slack'}]}, {...settings, destinations: [{...destination, servers: [0]}]}, {...settings, servers: [{id: 'x'}]},
      {...settings, destinations: [{...destination, conditions: [{field: 'user', operator: 'like', value: 'x'}]}]}, {...settings, triggers: [{id: 'X'}]}]) {
      globalThis.fetch = async () => Response.json({data: bad});
      await assert.rejects(a.fetchDestinationSettings(a.DESTINATIONS_PATH));
    }
  });

  const s = a.parseDestinationSettings(settings);

  await t.test('the form starts from what is saved, with default text filled in', () => {
    const draft = a.destinationDraft(s.destinations[0], s.triggers);
    assert.equal(draft.webhookUrl, '');
    assert.equal(draft.colour, '#00FF00');
    assert.deepEqual([draft.poster, draft.summary, draft.titleLink], ['large', true, 'none']);
    const fresh = a.newDestinationDraft(s.triggers);
    assert.deepEqual([fresh.poster, fresh.summary, fresh.titleLink], ['large', true, 'info']);
    assert.deepEqual(draft.text.PLAYBACK_START, {title: '{user} started playing', message: 'Now: {title}'});
    assert.deepEqual(draft.text.REQUEST_PENDING, {title: 'New request', message: '{requester} asked for {title}.'});
    assert.equal(a.draftChanged(draft, a.destinationDraft(s.destinations[0], s.triggers), s.triggers), false);
  });

  await t.test('changes are measured as the server would see them', () => {
    const saved = a.destinationDraft(s.destinations[0], s.triggers);
    const changed = (patch) => a.draftChanged({...saved, ...patch}, saved, s.triggers);
    assert.equal(changed({name: ' Playback '}), false);
    assert.equal(changed({colour: '#00ff00'}), false);
    assert.equal(changed({triggers: ['PLAYBACK_START', 'PLAYBACK_STOP']}), true);
    assert.equal(changed({text: {...saved.text, PLAYBACK_STOP: {title: 'x', message: 'y'}}}), true, 'text for a trigger that is off is saved too');
    assert.equal(changed({text: {...saved.text, PLAYBACK_START: {title: '{user} started playing', message: '{title}'}}}), true);
    assert.equal(changed({webhookUrl: hook}), true);
    assert.equal(changed({matchAll: true}), true);
    for (const patch of [{poster: 'off'}, {summary: false}, {titleLink: 'info'}]) assert.equal(changed(patch), true, JSON.stringify(patch));
    assert.equal(changed({servers: [2, 2]}), false, 'a server picked twice is sent once');
    assert.equal(changed({servers: [1, 2]}), true);
    assert.equal(changed({allServers: true}), true);
    assert.equal(changed({serviceTypes: ['kavita', 'plex']}), true);
    assert.equal(changed({serviceTypes: ['kavita', 'kavita']}), false, 'a type chosen twice is sent once');
  });

  await t.test('problems are found before saving', () => {
    const base = a.destinationDraft(s.destinations[0], s.triggers);
    const problems = (patch, hasWebhook = true) => a.draftProblems({...base, ...patch}, s.triggers, s.conditionFields, hasWebhook);
    assert.equal(a.hasProblems(problems({})), false);
    assert.ok(problems({name: '  '}).name);
    assert.ok(problems({webhookUrl: 'https://example.com/hook'}).webhook);
    assert.ok(problems({}, false).webhook, 'an destination that is on needs a webhook');
    assert.equal(problems({enabled: false}, false).webhook, undefined);
    assert.ok(problems({username: 'Discord bot'}).username);
    assert.ok(problems({avatarUrl: 'http://example.com/a.png'}).avatar);
    assert.ok(problems({colour: 'green'}).colour);
    assert.ok(problems({servers: [], serviceTypes: []}).servers, 'an destination for chosen servers needs one');
    assert.equal(problems({servers: []}).servers, undefined, 'a whole type is enough');
    assert.equal(problems({allServers: true, servers: []}).servers, undefined);
    assert.ok(problems({conditions: [{field: 'library', operator: 'contains', value: ' '}]}).conditions);
    assert.ok(problems({conditions: [{field: 'media_type', operator: 'contains', value: 'movie'}]}).conditions);
    assert.ok(problems({conditions: [{field: 'media_type', operator: 'is', value: 'opera'}]}).conditions);
    assert.equal(problems({conditions: [{field: 'library', operator: 'contains', value: 'kids'}]}).conditions, undefined);
    const text = problems({text: {...base.text, PLAYBACK_START: {title: '{usr} started', message: '{requester}'}}}).text;
    assert.equal(text.PLAYBACK_START, '{usr}, {requester} isn’t a parameter for Playback Start.');
    assert.ok(problems({triggers: [], text: {...base.text, PLAYBACK_START: {title: '{usr}', message: ''}}}).text.PLAYBACK_START, 'text for a trigger that is off is checked too');
  });

  await t.test('saving sends triggers in order, default text as null', async () => {
    const sent = [];
    globalThis.fetch = async r => {
      sent.push([r.method, new URL(r.url).pathname + new URL(r.url).search, r.method === 'DELETE' ? null : await r.json()]);
      return Response.json({data: {id: 9, saved: true, sent: true}}, {status: r.method === 'POST' ? 201 : 200});
    };
    const draft = {...a.destinationDraft(s.destinations[0], s.triggers), webhookUrl: ` ${hook} `, username: ' MUM ', triggers: ['REQUEST_PENDING', 'PLAYBACK_START']};
    const body = {type: 'discord', name: 'Playback', enabled: true, match_all: false, all_servers: false, service_types: ['kavita'], servers: [2], webhook_url: hook, username: 'MUM', avatar_url: '', colour: 0x00ff00, poster: 'large', summary: true, title_link: 'none',
      triggers: [{trigger: 'PLAYBACK_START', title: null, message: 'Now: {title}'}, {trigger: 'REQUEST_PENDING', title: null, message: null}], saved_texts: [],
      conditions: [{field: 'user', operator: 'is', value: 'u1'}]};
    assert.equal(await a.createDestination(draft, s.triggers), 9);
    await a.saveDestination(4, 3, draft, s.triggers);
    await a.setDestinationEnabled(s.destinations[0], false);
    await a.deleteDestination(s.destinations[0]);
    await a.testDestination(draft, s.triggers[0], 4);
    const copy = a.duplicateDraft(s.destinations[0], s.triggers);
    assert.equal(await a.createDestination(copy, s.triggers, 4), 9);
    assert.equal(await a.createDestination(draft, s.triggers, 4), 9);
    assert.deepEqual(sent, [
      ['POST', '/api/settings/destinations', body],
      ['PUT', '/api/settings/destinations/4', {revision: 3, ...body}],
      ['PUT', '/api/settings/destinations/4/enabled', {revision: 3, enabled: false}],
      ['DELETE', '/api/settings/destinations/4?revision=3', null],
      ['POST', '/api/settings/destinations/test', {destination_id: 4, webhook_url: hook, username: 'MUM', avatar_url: '', colour: 0x00ff00, poster: 'large', summary: true, title_link: 'none', trigger: 'PLAYBACK_START', title: null, message: 'Now: {title}'}],
      ['POST', '/api/settings/destinations', {...body, name: 'Copy of Playback', webhook_url: '', triggers: [body.triggers[0]], webhook_from: 4}],
      ['POST', '/api/settings/destinations', body],
    ], 'a copy with a blank webhook uses the original destination’s; a pasted webhook wins');
  });

  await t.test('a copy starts from the original, named Copy of', () => {
    const copy = a.duplicateDraft({...s.destinations[0], name: 'x'.repeat(80)}, s.triggers);
    assert.equal(copy.name.length, 80);
    assert.equal(copy.webhookUrl, '');
    assert.deepEqual([copy.serviceTypes, copy.allServers, copy.servers, copy.triggers, copy.text.PLAYBACK_START.message], [['kavita'], false, [2], ['PLAYBACK_START'], 'Now: {title}']);
  });

  await t.test('text stays with a trigger that is turned off', () => {
    const parsed = a.parseDestinationSettings({...settings, destinations: [{...settings.destinations[0], saved_texts: [{trigger: 'PLAYBACK_STOP', title: 'Done', message: null}, {trigger: 'NOT_KNOWN', title: 'x', message: null}]}]});
    const draft = a.destinationDraft(parsed.destinations[0], parsed.triggers);
    assert.deepEqual(draft.triggers, ['PLAYBACK_START']);
    assert.equal(draft.text.PLAYBACK_STOP.title, 'Done');
    assert.deepEqual(a.destinationPayload(draft, parsed.triggers).saved_texts, [{trigger: 'PLAYBACK_STOP', title: 'Done', message: null}]);
    const off = a.destinationPayload({...draft, triggers: ['PLAYBACK_STOP']}, parsed.triggers);
    assert.deepEqual([off.triggers, off.saved_texts], [[{trigger: 'PLAYBACK_STOP', title: 'Done', message: null}], [{trigger: 'PLAYBACK_START', title: null, message: 'Now: {title}'}]]);
    assert.deepEqual(a.destinationPayload(a.duplicateDraft(parsed.destinations[0], parsed.triggers), parsed.triggers).saved_texts.length, 1, 'a copy keeps it');
  });

  await t.test('parameters are found by name or description, in their categories', () => {
    const start = s.triggers[0];
    const names = search => a.parameterGroups(s.parameters, start, search).map(g => [g.group, g.parameters.map(p => p.name)]);
    assert.deepEqual(names(''), [['General', ['datetime', 'user']], ['Title', ['title']]], 'only what the trigger has');
    assert.deepEqual(names(' PLAYING '), [['Title', ['title']]]);
    assert.deepEqual(names('{user}'), [['General', ['user']]]);
    assert.deepEqual(names('when happened'), [['General', ['datetime']]], 'words can be apart');
    assert.deepEqual(names('zzz'), []);
  });

  await t.test('a parameter goes in where the cursor was', () => {
    assert.deepEqual(a.insertParameter('Now  on', 'title', 4, 4), {text: 'Now {title} on', caret: 11});
    assert.deepEqual(a.insertParameter('Now this on', 'title', 4, 8), {text: 'Now {title} on', caret: 11}, 'over a selection');
    assert.deepEqual(a.insertParameter('Now ', 'title'), {text: 'Now {title}', caret: 11}, 'at the end when no cursor was placed');
  });

  await t.test('rows sum up triggers by group', () => {
    assert.equal(a.triggerSummary({...s.destinations[0], triggers: []}, s.triggers), 'No triggers');
    assert.equal(a.triggerSummary(s.destinations[0], s.triggers), 'Playback Start');
    const all = {...s.destinations[0], triggers: s.triggers.map(x => ({trigger: x.id, title: null, message: null}))};
    assert.equal(a.triggerSummary(all, s.triggers), 'Playback ×2 · Request Pending');
  });

  await t.test('only Discord webhook addresses are accepted', () => {
    assert.equal(a.validWebhook(hook), true);
    assert.equal(a.validWebhook(hook.replace('discord.com', 'discord.com.example')), false);
    assert.equal(a.validWebhook(hook.replace('https', 'http')), false);
  });
});

test('the Test tab previews the message Discord would show', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');
  const s = a.parseDestinationSettings(settings);

  await t.test('the preview asks for the test message without a webhook', async () => {
    const sent = [];
    const message = {username: 'MUM', embeds: [{title: 'Sample User started playing', description: 'Big Buck Bunny', color: 0x00ff00, timestamp: '2026-12-22T19:15:00Z'}], allowed_mentions: {parse: []}};
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: message}); };
    const draft = {...a.destinationDraft(s.destinations[0], s.triggers), webhookUrl: hook};
    assert.deepEqual(await a.previewDestination(draft, s.triggers[0]),
      {username: 'MUM', avatarUrl: null, title: 'Sample User started playing', description: 'Big Buck Bunny', colour: 0x00ff00, timestamp: '2026-12-22T19:15:00Z', url: null, thumbnail: null, image: null, fields: []});
    assert.deepEqual(sent, [['POST', '/api/settings/destinations/preview', {webhook_url: '', username: 'MUM', avatar_url: '', colour: 0x00ff00, poster: 'large', summary: true, title_link: 'none', trigger: 'PLAYBACK_START', title: null, message: 'Now: {title}'}]],
      'the webhook stays out of a preview');
    await a.previewDestination(draft, s.triggers[0], {showParameters: true});
    assert.equal(sent[1][2].show_parameters, true, 'it can show parameter names in place of the sample details');
    assert.deepEqual(a.discordMarkdown('{play\\_method}'), [{text: '{play_method}'}]);
    for (const bad of [{...message, embeds: []}, {...message, embeds: [{...message.embeds[0], color: 'red'}]}, {...message, username: 4},
      {...message, embeds: [{...message.embeds[0], url: 'javascript:alert(1)'}]}, {...message, embeds: [{...message.embeds[0], image: {url: 'http://plex.local/a.jpg'}}]}, {...message, embeds: [{...message.embeds[0], fields: [{name: 'MUM'}]}]}]) {
      globalThis.fetch = async () => Response.json({data: bad});
      await assert.rejects(a.previewDestination(draft, s.triggers[0]));
    }
    const card = {...message.embeds[0], url: 'https://www.themoviedb.org/movie/10378', image: {url: 'https://image.tmdb.org/t/p/w342/bunny.jpg'}, fields: [{name: 'View Details', value: '[The Movie Database](https://www.themoviedb.org/movie/10378)'}]};
    globalThis.fetch = async () => Response.json({data: {...message, embeds: [card]}});
    const shown = await a.previewDestination(draft, s.triggers[0]);
    assert.deepEqual([shown.url, shown.thumbnail, shown.image, shown.fields], [card.url, null, card.image.url, card.fields]);
  });

  await t.test('Discord formatting is read the way Discord reads it', () => {
    const md = a.discordMarkdown;
    assert.deepEqual(md('Sample \\*User\\* started'), [{text: 'Sample *User* started'}], 'escaped characters show as typed');
    assert.deepEqual(md('**Now** playing'), [{text: 'Now', bold: true}, {text: ' playing'}]);
    assert.deepEqual(md('*a* _b_ __c__ ~~d~~ `e` ||f||'), [{text: 'a', italic: true}, {text: ' '}, {text: 'b', italic: true}, {text: ' '}, {text: 'c', underline: true}, {text: ' '},
      {text: 'd', strike: true}, {text: ' '}, {text: 'e', code: true}, {text: ' '}, {text: 'f', spoiler: true}]);
    assert.deepEqual(md('See [the page](https://example.test/x)'), [{text: 'See '}, {text: 'the page', link: 'https://example.test/x'}]);
    assert.deepEqual(md('**unclosed'), [{text: '**unclosed'}], 'an unclosed mark is plain text');
    assert.deepEqual(md('a\nb'), [{text: 'a\nb'}]);
  });
});
