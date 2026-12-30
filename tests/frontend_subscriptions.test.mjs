import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {loadFrontend} from './frontendLoader.mjs';

const load = () => loadFrontend("export * from './src/lib/plans';export * from './src/lib/invitedPlans';export * from './src/lib/subscriptionSettings';export * from './src/lib/planMembers';export * from './src/lib/ownSubscription';export * from './src/lib/stripeSettings';export {invitationPayload} from './src/lib/invitations';export {setAccessToken} from './src/store/authStore';");
const source = path => readFile(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const limits = (extra = {}) => ({movie_limit: null, movie_days: 7, season_limit: null, season_days: 7, album_limit: null, album_days: 7, ...extra});
const given = (extra = {}) => ({server_id: 1, all_libraries: false, library_ids: ['1', '2'], allow_downloads: true, allow_4k_transcode: true, allow_live_tv: false, ...extra});
const saved = (extra = {}) => ({id: 3, revision: 2, name: 'VIP', description: '', shown: true, price: {amount: 500, currency: 'USD', every: 'month'}, year_amount: null, length_days: null, trial_days: 7, max_members: null,
  servers: [given()], request_permissions: ['request_movies'], request_limits: limits(), plex_terms_accepted_at: null, created_at: '2026-12-25T10:00:00Z', updated_at: '2026-12-25T10:00:00Z', archived_at: null, ...extra});
const servers = [{id: 1, server_nickname: 'Home', service_type: 'jellyfin', effective_active: true}, {id: 2, server_nickname: 'Plex++', service_type: 'plex', effective_active: true}];

test('plans', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('answers are checked', () => {
    assert.deepEqual(a.parsePlan({...saved(), extra: 1}), saved());
    for (const bad of [{name: ''}, {revision: 0}, {price: {amount: 5.5, currency: 'USD', every: 'month'}}, {price: {amount: 500, currency: 'USD', every: 'week'}}, {year_amount: 0}, {price: null, year_amount: 500}, {price: {amount: 500, currency: 'USD', every: 'year'}, year_amount: 500}, {servers: null}, {servers: [{server_id: 'x'}]}, {request_limits: limits({movie_days: 0})}, {request_permissions: ['administrator']}])
      assert.throws(() => a.parsePlan(saved(bad)), undefined, JSON.stringify(bad));
  });

  await t.test('prices are typed in whole money and sent in the smallest unit', () => {
    assert.equal(a.amountOf('5', 'USD'), 500);
    assert.equal(a.amountOf('4.99', 'USD'), 499);
    assert.equal(a.amountOf('19,90', 'EUR'), 1990);
    assert.equal(a.amountOf('1.10', 'USD'), 110);
    assert.equal(a.amountOf('500', 'JPY'), 500);
    for (const [text, currency] of [['', 'USD'], ['0', 'USD'], ['-5', 'USD'], ['4.999', 'USD'], ['5.5', 'JPY'], ['1e3', 'USD'], ['1,000.00', 'USD'], ['1000000', 'USD']]) assert.equal(a.amountOf(text, currency), null, text);
    assert.equal(a.amountText(500, 'USD'), '5');
    assert.equal(a.amountText(499, 'USD'), '4.99');
    assert.equal(a.amountText(500, 'JPY'), '500');
    assert.equal(a.formatPrice({amount: 500, currency: 'USD', every: 'month'}, 'en-US'), '$5');
    assert.equal(a.formatPrice({amount: 499, currency: 'USD', every: 'month'}, 'en-US'), '$4.99');
  });

  await t.test('a saved plan goes through the form unchanged', () => {
    for (const plan of [saved(), saved({year_amount: 4999}), saved({price: null, trial_days: null, length_days: 7, max_members: 20, request_limits: limits({movie_limit: 5})})]) {
      const {id, revision, plex_terms_accepted_at, created_at, updated_at, archived_at, ...values} = plan;
      assert.deepEqual(a.planValues(a.planForm(plan)), {...values, accept_plex_terms: false});
      assert.equal(a.planChanged(a.planForm(plan), a.planForm(plan)), false);
      assert.equal(a.planProblem(a.planForm(plan), servers, false), null);
    }
  });

  await t.test('what does not fit the price is not sent', () => {
    const form = {...a.planForm(saved()), paid: false, lengthDays: 30};
    assert.deepEqual([a.planValues(form).price, a.planValues(form).trial_days, a.planValues(form).length_days], [null, null, 30]);
    assert.deepEqual([a.planValues({...form, paid: true}).length_days, a.planValues({...form, paid: true}).trial_days], [null, 7]);
    assert.deepEqual(a.planValues({...form, unlimited: true, limits: limits({movie_limit: 3})}).request_limits, limits());
  });

  await t.test('the form says what is missing', () => {
    const form = a.planForm(saved());
    const problem = (extra, accepted = false) => a.planProblem({...form, ...extra}, servers, accepted);
    assert.match(problem({name: ' '}), /name/);
    assert.match(problem({price: 'abc'}), /price/i);
    assert.match(problem({trialDays: Number.NaN}), /trial/);
    assert.match(problem({yearPrice: 'abc'}), /yearly/);
    assert.equal(problem({yearPrice: 'abc', every: 'year'}), null, 'a yearly plan has no second price');
    assert.equal(a.planValues({...form, yearPrice: '50', every: 'year'}).year_amount, null);
    assert.match(problem({maxMembers: 0}), /places/);
    assert.match(problem({paid: false, lengthDays: 0}), /3,650 days/);
    assert.match(problem({servers: []}), /server/);
    assert.match(problem({servers: [given({library_ids: []})]}), /Home/);
    assert.match(problem({unlimited: false, limits: limits({movie_limit: Number.NaN})}), /1 to 1,000/);
    const plex = {servers: [given({server_id: 2})]};
    assert.match(problem(plex), /Plex/);
    assert.equal(problem({...plex, acceptPlexTerms: true}), null);
    assert.equal(problem(plex, true), null, 'accepted before');
    assert.equal(problem({...plex, paid: false}), null, 'free plans do not ask');
  });

  await t.test('emptying a number counts as a change', () => {
    const form = a.planForm(saved());
    assert.equal(a.planChanged({...form, trialDays: Number.NaN}, {...form, trialDays: null}), true);
  });

  await t.test('approval goes with the permission to request', () => {
    assert.deepEqual(a.toggleRequestType([], 'movies', 'auto', true), ['auto_approve_movies', 'request_movies']);
    assert.deepEqual(a.toggleRequestType(['auto_approve_movies', 'request_movies', 'request_music'], 'movies', 'request', false), ['request_music']);
    assert.deepEqual(a.toggleRequestType(['auto_approve_4k_movies', 'request_4k_movies'], '4k_movies', 'auto', false), ['request_4k_movies']);
  });

  await t.test('what members see', () => {
    const lines = extra => a.planHighlights(a.parsePlan(saved(extra)), servers);
    assert.deepEqual(lines(), ['2 libraries', 'Downloads', '4K transcoding', 'Unlimited movie requests', '7 days free first']);
    assert.deepEqual(lines({price: null, trial_days: null, length_days: 7, request_permissions: [], servers: [given({all_libraries: true, library_ids: [], allow_downloads: false, allow_4k_transcode: false})]}), ['All libraries']);
    assert.deepEqual(lines({trial_days: null, servers: [given({all_libraries: true, library_ids: [], allow_live_tv: true}), given({server_id: 2, library_ids: ['9'], allow_downloads: false})]}),
      ['All libraries on Home, 1 on Plex++', 'Downloads on Home', 'Live TV on Home', '4K transcoding', 'Unlimited movie requests']);
    assert.deepEqual(lines({trial_days: null, request_permissions: ['request_movies', 'request_series', 'request_music', 'request_4k_movies', 'auto_approve_movies', 'auto_approve_series', 'auto_approve_music', 'auto_approve_4k_movies'], request_limits: limits({movie_limit: 5, season_limit: 1, season_days: 30})}).slice(3),
      ['5 movie requests every 7 days', '1 season request every 30 days', 'Unlimited album requests', 'Movies in 4K', 'Requests approved automatically']);
    assert.equal(a.planTerm(a.parsePlan(saved())), 'per month');
    assert.equal(a.planTerm(a.parsePlan(saved({price: null, trial_days: null}))), 'for life');
    assert.equal(a.planTerm(a.parsePlan(saved({price: null, trial_days: null, length_days: 1}))), 'for 1 day');
  });

  await t.test('saving sends the values, and the revision for a saved plan', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname, await r.json()]); return Response.json({data: saved()}); };
    const form = a.planForm(saved());
    await a.savePlan(form);
    await a.savePlan(form, {id: 3, revision: 2});
    await a.setPlanArchived({id: 3, revision: 2}, true);
    await a.setPlanArchived({id: 3, revision: 3}, false);
    assert.deepEqual(sent.map(s => s.slice(0, 2)), [['POST', '/api/plans'], ['PUT', '/api/plans/3'], ['POST', '/api/plans/3/archive'], ['POST', '/api/plans/3/restore']]);
    assert.equal('revision' in sent[0][2], false);
    assert.equal(sent[1][2].revision, 2);
    assert.deepEqual(sent[2][2], {revision: 2});
  });

  await t.test('the settings are read and saved with their revision', async () => {
    assert.deepEqual(a.parseSubscriptionSettings({enabled: false, grace_days: 3, remove_from_plex: true, revision: 1, extra: 1}), {enabled: false, grace_days: 3, remove_from_plex: true, revision: 1});
    for (const bad of [{enabled: 'no'}, {grace_days: 31}, {grace_days: 1.5}, {remove_from_plex: undefined}]) assert.throws(() => a.parseSubscriptionSettings({enabled: true, grace_days: 3, remove_from_plex: true, revision: 1, ...bad}), undefined, JSON.stringify(bad));
    let body;
    globalThis.fetch = async r => { body = await r.json(); return Response.json({data: {saved: true}}); };
    await a.saveSubscriptionSettings({enabled: true, grace_days: 0, remove_from_plex: false}, 4);
    assert.deepEqual(body, {revision: 4, enabled: true, grace_days: 0, remove_from_plex: false});
  });
});

const memberServer = (extra = {}) => ({server_id: 1, server_name: 'Home', service_type: 'jellyfin', state: 'given', code: null, turned_off: false, removed: false, updated_at: '2026-12-25T10:00:00Z',
  given: {all_libraries: false, library_ids: ['1', '2'], allow_downloads: true, allow_4k_transcode: false, allow_live_tv: false}, ...extra});
const nothing = {all_libraries: false, library_ids: [], allow_downloads: false, allow_4k_transcode: false, allow_live_tv: false};
const member = (extra = {}) => ({id: 7, revision: 3, user_uuid: 'u-1', name: 'Kim', plan_id: 3, plan_name: 'VIP', status: 'active', started_at: '2026-12-25T10:00:00Z', ends_at: '2027-01-25T10:00:00Z', access_ends_at: '2027-01-25T10:00:00Z', price: {amount: 500, currency: 'USD', every: 'month'}, next_plan_name: null, ends_all_access: false, held: false, by_stripe: false, cancels_at: null, stripe_url: null, stripe_missing: false, working: false, can_change: true, servers: [memberServer()], ...extra});

test('plan members', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');

  await t.test('answers are checked', () => {
    assert.deepEqual(a.parsePlanMember({...member(), extra: 1}), member());
    assert.equal(a.parsePlanMember(member({status: 'lifetime', ends_at: null})).ends_at, null);
    for (const bad of [{status: 'gone'}, {price: {amount: 0, currency: 'USD', every: 'month'}}, {next_plan_name: 5}, {revision: 0}, {user_uuid: ''}, {working: 1}, {can_change: null}, {held: null}, {by_stripe: null}, {cancels_at: 5}, {stripe_url: 'https://evil.example'}, {ends_all_access: 'no'}, {access_ends_at: 5}, {servers: null}, {servers: [memberServer({turned_off: null})]}, {servers: [memberServer({state: 'attention'})]}, {servers: [memberServer({state: 'attention', code: 'other'})]}, {servers: [memberServer({code: 'busy'})]}, {servers: [memberServer({given: null})]}])
      assert.throws(() => a.parsePlanMember(member(bad)), undefined, JSON.stringify(bad));
  });

  await t.test('waiting for acceptance only needs attention when the plan has ended', () => {
    const pending = memberServer({state:'attention', code:'invited', service_type:'plex'});
    const issue = memberServer({state:'attention', code:'server_unavailable', server_id:2});
    const waiting = member({status:'lifetime', servers:[pending]});
    assert.equal(a.awaitingAcceptance(waiting,pending), true);
    assert.match(a.serverText(waiting,pending), /accept the invitation/);
    assert.deepEqual(a.memberNeeds(waiting), []);
    assert.deepEqual(a.memberNeeds({...waiting, servers:[pending,issue]}).map(n=>n.server.server_id), [2]);
    assert.equal(a.memberNeeds({...waiting, status:'ended'}).length,1);
    assert.equal(a.awaitingAcceptance(waiting,memberServer()),false);
  });

  await t.test('every reason names the server and what was added is listed', () => {
    for (const code of a.MEMBER_ACCESS_CODES) {
      const [need, ...others] = a.memberNeeds(a.parsePlanMember(member({status: code === 'invited' ? 'ended' : 'active', servers: [memberServer({state: 'attention', code}), memberServer({server_id: 2})]})));
      assert.match(need.text, /Home/, code);
      assert.equal(others.length, 0);
    }
    assert.equal(a.givenText(memberServer()), 'Added 2 libraries, downloads');
    assert.equal(a.givenText(memberServer({given: {...nothing, all_libraries: true, allow_live_tv: true, allow_4k_transcode: true}})), 'Added all libraries, Live TV, 4K transcoding');
    assert.equal(a.givenText(memberServer({given: nothing})), 'They already had everything');
    assert.equal(a.givenText(memberServer({given: nothing, state: 'working'})), '');
  });

  await t.test('an ended plan says what was taken and what is still there', () => {
    const on = (server, extra = {}) => a.serverText(member({status: 'ended', ...extra}), memberServer(server));
    assert.equal(on({state: 'ended'}), 'What the plan added was taken back');
    assert.equal(on({state: 'ended', turned_off: true}), 'Access turned off');
    assert.equal(on({state: 'ended', turned_off: true, removed: true}), 'Access turned off and removed from Plex');
    assert.equal(on({}), 'Still has access');
    assert.equal(on({state: 'pending'}, {working: true}), 'Ending access…');
    assert.match(on({}, {held: true}), /until you decide/);
    assert.equal(a.serverText(member(), memberServer()), a.givenText(memberServer()));
    const needs = (status) => a.memberNeeds(member({status, servers: [memberServer({state: 'attention', code: 'server_unavailable'})]}))[0].text;
    assert.match(needs('ended'), /still have access/);
    assert.doesNotMatch(needs('active'), /still have access/);
  });

  await t.test('the totals count people on a plan and the money that keeps coming in', () => {
    const pays = (amount, every, extra) => member({price: {amount, currency: 'USD', every}, ...extra});
    const totals = a.memberTotals([pays(500, 'month'), pays(5000, 'year'), pays(300, 'month', {cancels_at: '2027-01-25T10:00:00Z', by_stripe: true}), pays(500, 'month', {status: 'payment_due'}),
      member({status: 'trial', price: null}), member({status: 'lifetime', price: null}), pays(500, 'month', {status: 'ended'}), member({price: {amount: 700, currency: 'EUR', every: 'month'}})]);
    assert.deepEqual(totals, {members: 7, trial: 1, due: 1, income: [{amount: 917, currency: 'USD', every: 'month'}, {amount: 700, currency: 'EUR', every: 'month'}]});
    assert.deepEqual(a.memberTotals([]), {members: 0, trial: 0, due: 0, income: []});
  });

  await t.test('the next plan shows once this one is going to end', () => {
    const then = extra => a.thenPlan(member({next_plan_name: 'Free', ...extra}));
    assert.deepEqual([then(), then({by_stripe: true}), then({by_stripe: true, cancels_at: '2027-01-25T10:00:00Z'}), then({by_stripe: true, status: 'payment_due'}), then({status: 'ended'}), then({next_plan_name: null})],
      ['Free', null, 'Free', 'Free', null, null]);
  });

  await t.test('changes name the revision they are based on', async () => {
    const sent = [];
    globalThis.fetch = async r => { sent.push([r.method, new URL(r.url).pathname + new URL(r.url).search, r.method === 'GET' ? null : await r.json()]); return Response.json({data: r.method === 'GET' ? {members: [member()]} : member()}); };
    assert.equal((await a.fetchPlanMembers(a.planMembersPath('u-1'))).length, 1);
    await a.addPlanMember('u-1', {id: 3, revision: 2}, {forLife: true});
    await a.addPlanMember('u-1', {id: 3, revision: 2}, {trial: true, endsAll: true});
    await a.giveMemberAccess(member());
    await a.removePlanMember(member());
    await a.renewPlanMember(member());
    await a.endPlanMember(member());
    await a.renewPlanMember(member(), 'year');
    await a.changeMemberPlan(member(), {id: 4, revision: 1}, {every: 'year'});
    await a.endHeldMembers([member(), member({id: 8, revision: 1})]);
    assert.deepEqual(sent, [['GET', '/api/plan-members?user=u-1', null], ['POST', '/api/plan-members', {user_uuid: 'u-1', plan_id: 3, plan_revision: 2, for_life: true, trial: false, ends_all_access: false}],
      ['POST', '/api/plan-members', {user_uuid: 'u-1', plan_id: 3, plan_revision: 2, for_life: false, trial: true, ends_all_access: true}],
      ['POST', '/api/plan-members/7/access', {revision: 3}], ['POST', '/api/plan-members/7/remove', {revision: 3}],
      ['POST', '/api/plan-members/7/renew', {revision: 3}], ['POST', '/api/plan-members/7/end', {revision: 3}],
      ['POST', '/api/plan-members/7/renew', {revision: 3, every: 'year'}], ['POST', '/api/plan-members/7/change', {revision: 3, plan_id: 4, plan_revision: 1, for_life: false, trial: false, every: 'year'}], ['POST', '/api/plan-members/end-held', {members: [{id: 7, revision: 3}, {id: 8, revision: 1}]}]]);
  });
});

const offer = (extra = {}) => ({id: 3, revision: 2, name: 'VIP', description: '', price: {amount: 500, currency: 'USD', every: 'month'}, year_amount: null, length_days: null, trial_days: 7,
  servers: [{server_id: 1, server_name: 'Home', service_type: 'jellyfin', all_libraries: false, libraries: ['Movies', 'Shows'], allow_downloads: true, allow_4k_transcode: true, allow_live_tv: false}], request_permissions: ['request_movies'], request_limits: limits(), ...extra});
const mine = (extra = {}) => ({plan: offer(), status: 'trial', started_at: '2026-12-25T10:00:00Z', ends_at: '2027-01-01T10:00:00Z', access_ends_at: '2027-01-01T10:00:00Z', working: false, access: [{server_id: 1, state: 'given', code: null, url: 'https://watch.example.com'}], price: null, pay_every: [], next_plan_name: null, by_stripe: false, cancels_at: null, ...extra});

test('own subscription', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');
  const read = (member, plans = []) => a.parseOwnSubscription({enabled: true, member, payment: null, plans});

  await t.test('answers are checked, and only web addresses open', () => {
    const own = read(mine(), [{...offer({id: 4}), start: null, blocked: 'on_plan', starts_at: null}]);
    assert.equal(own.member.access[0].url, 'https://watch.example.com/');
    assert.equal(own.plans[0].blocked, 'on_plan');
    assert.deepEqual(own.plans[0].servers[0].libraries, ['Movies', 'Shows']);
    assert.ok(a.planHighlights(own.plans[0].values, own.plans[0].servers).includes('2 libraries'));
    assert.equal(read(mine({access: [{server_id: 1, state: 'given', code: null, url: 'javascript:alert(1)'}]})).member.access[0].url, null);
    assert.equal(read(null).member, null);
    for (const bad of [{start: 'trial', blocked: 'full'}, {start: null, blocked: null}, {start: 'paid', blocked: null}, {start: 'free', blocked: null, servers: null}, {start: 'free', blocked: null, starts_at: 5}]) assert.throws(() => read(null, [{...offer(), starts_at: null, ...bad}]), undefined, JSON.stringify(bad));
    for (const bad of [{status: 'gone'}, {working: 1}, {pay_every: ['week']}, {next_plan_name: ''}, {price: {amount: 5}}, {access: [{server_id: 1, state: 'attention', code: null, url: null}]}]) assert.throws(() => read(mine(bad)), undefined, JSON.stringify(bad));
  });

  await t.test('each server says what they have or what is in the way', () => {
    const say = (access, extra = {}) => { const {member} = read(mine({access: [{server_id: 1, state: 'given', code: null, url: null, ...access}], ...extra})); return {...a.ownAccessText(member, member.access[0]), retry: a.canRetry(member)}; };
    assert.deepEqual(say({}), {text: 'Movies, Shows', problem: false, retry: false});
    assert.deepEqual(say({state: 'ended'}, {status: 'ended'}), {text: 'Ended with your plan. Your history is kept.', problem: false, retry: false});
    for (const code of a.MEMBER_ACCESS_CODES) assert.ok(say({state: 'attention', code}).problem, code);
    assert.equal(say({state: 'attention', code: 'busy'}).retry, true);
    assert.equal(say({state: 'attention', code: 'invited'}).retry, false);
    assert.equal(say({state: 'attention', code: 'busy'}, {status: 'ended'}).retry, false);
  });

  await t.test('starting names the plan and its revision', async () => {
    const sent = [];
    globalThis.fetch = async r => { const body = await r.text(); sent.push([r.method, new URL(r.url).pathname, body ? JSON.parse(body) : null]); return Response.json({data: {enabled: true, member: mine(), payment: null, plans: []}}); };
    await a.startPlan(a.parsePlanOffer(offer()));
    await a.retryOwnAccess();
    assert.deepEqual(sent, [['POST', '/api/account/subscription', {plan_id: 3, plan_revision: 2}], ['POST', '/api/account/subscription/access', null]]);
  });
});

test('paying through Stripe', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');
  let answer; const sent = [];
  globalThis.fetch = async r => { const body = await r.text(); sent.push([r.method, new URL(r.url).pathname, body ? JSON.parse(body) : null]); return Response.json({data: answer}); };

  await t.test('only a secure page opens', async () => {
    answer = {url: 'https://checkout.stripe.com/c/pay/1'};
    assert.equal(await a.openPayPage({id: 3, revision: 2}, 'year'), answer.url);
    assert.equal(await a.openPaymentsPage(), answer.url);
    for (const url of ['http://checkout.stripe.com/1', 'javascript:alert(1)', null]) { answer = {url}; await assert.rejects(a.openPaymentsPage()); }
    assert.deepEqual(sent.slice(0, 2), [['POST', '/api/account/subscription/checkout', {plan_id: 3, plan_revision: 2, every: 'year'}], ['POST', '/api/account/subscription/portal', {}]]);
  });

  await t.test('coming back shows the payment being looked for', async () => {
    answer = {enabled: true, member: null, payment: {plan_id: 3, plan_name: 'VIP', returned: true}, plans: [{...offer(), start: 'pay', blocked: null, starts_at: null}]};
    const own = await a.checkPayment();
    assert.deepEqual([own.payment.returned, own.plans[0].start], [true, 'pay']);
    answer = {...answer, payment: {plan_id: 3}};
    await assert.rejects(a.checkPayment());
    sent.length = 0; answer = {...answer, payment: null};
    assert.equal((await a.checkPaymentChanges()).payment, null);
    assert.deepEqual(sent, [['POST', '/api/account/subscription/portal/check', {}]]);
  });

  await t.test('the date says what happens then', () => {
    const say = extra => a.untilLabel(member(extra));
    assert.deepEqual([say(), say({by_stripe: true}), say({by_stripe: true, status: 'trial'}), say({by_stripe: true, cancels_at: '2027-01-25T10:00:00Z'}), say({status: 'trial'}), say({by_stripe: true, status: 'payment_due'}), say({status: 'ended'})],
      ['Until', 'Renews', 'First payment', 'Cancelled, ends', 'Free until', 'Access ends', 'Ended']);
  });

  await t.test('a key is checked before it is sent and left out when it stays', async () => {
    assert.equal(a.stripeKeyProblem(' rk_live_0123456789ab '), null);
    assert.match(a.stripeKeyProblem('pk_live_0123456789ab'), /publishable/);
    assert.match(a.stripeKeyProblem('hello'), /rk_live_/);
    assert.deepEqual([a.isTestKey('rk_test_0123456789ab'), a.isTestKey('rk_live_0123456789ab')], [true, false]);
    answer = {connected: true, live: false, test_payments: true, problem: null, paying: 2, revision: 4, service_sign_in: true, api_key: 'x'};
    sent.length = 0;
    const settings = await a.saveStripeSettings({revision: 3}, {key: ' rk_test_0123456789ab ', testPayments: false});
    assert.equal('api_key' in settings, false);
    await a.saveStripeSettings(settings, {testPayments: true});
    await a.disconnectStripe(settings);
    assert.deepEqual(sent, [['PUT', a.STRIPE_SETTINGS_PATH, {revision: 3, api_key: 'rk_test_0123456789ab', test_payments: false}], ['PUT', a.STRIPE_SETTINGS_PATH, {revision: 4, test_payments: true}], ['POST', `${a.STRIPE_SETTINGS_PATH}/disconnect`, {revision: 4}]]);
    answer = {...answer, problem: 'other'};
    await assert.rejects(a.fetchStripeSettings(a.STRIPE_SETTINGS_PATH));
  });
});

test('an invite carries a plan', async () => {
  const a = await load();
  assert.equal(a.joinTerms(saved()), 'Free for 7 days, then $5 per month');
  assert.equal(a.joinTerms(saved({trial_days: null})), '$5 per month');
  assert.equal(a.joinTerms(saved({year_amount: 5000})), 'Free for 7 days, then $5 per month or $50 per year');
  assert.equal(a.joinTerms(saved({price: null, trial_days: null})), 'Free for life');
  const invited = offer({pay_first: true, full: false});
  const [data] = a.invitedPlansData([{...invited, extra: 1}]);
  assert.equal('extra' in data, false);
  assert.deepEqual(a.invitedPlansData([data]), [data], 'a remembered invite reads the same');
  const plan = a.invitedPlan(data);
  assert.deepEqual([plan.id, plan.values.name, plan.pay_first, plan.full], [3, 'VIP', true, false]);
  assert.deepEqual([a.invitedPlansData(undefined), a.invitedPlansData(null)], [[], []]);
  for (const bad of [[{name: ''}], [offer()], 'x', Array(21).fill(invited)]) assert.throws(() => a.invitedPlansData(bad));
  const sent = a.invitationPayload({plan_ids: [3, 4], membership_expires_at: '2099-01-01', server_ids: [1]});
  assert.deepEqual([sent.plan_ids, sent.show_subscriptions, sent.grants, sent.membership_duration_days], [[3, 4], true, [], null]);
  assert.throws(() => a.invitationPayload({plan_ids: []}), /at least one plan/);
  const friends = a.invitationPayload({server_ids: [1], all_library_server_ids: [1]});
  assert.equal(friends.show_subscriptions, false, 'an invite to servers hides them unless asked');
});

test('subscriptions can be shown to and hidden from people', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');
  let answer = {members: [], shown: false, can_manage: true}, sent;
  globalThis.fetch = async r => { if (r.method !== 'GET') sent = [r.method, new URL(r.url).pathname, await r.json()]; return Response.json({data: answer}); };
  assert.deepEqual(await a.fetchUserSubscription('u-1'), {member: null, shown: false, can_manage: true});
  answer = {members: [], shown: null, can_manage: null};
  await assert.rejects(a.fetchUserSubscription('u-1'));
  answer = {changed: ['u-1'], kept: [{user_uuid: 'u-2', reason: 'on_plan'}]};
  assert.deepEqual(await a.showSubscriptions(['u-1', 'u-2'], false), answer);
  assert.deepEqual(sent, ['PUT', '/api/users/subscriptions/shown', {user_uuids: ['u-1', 'u-2'], shown: false}]);
  answer = {changed: [], kept: [{user_uuid: 'u-2', reason: 'other'}]};
  await assert.rejects(a.showSubscriptions(['u-2'], false));
  const kept = (...reasons) => reasons.map((reason, i) => ({user_uuid: `u-${i}`, reason}));
  assert.equal(a.shownMessage({changed: ['a', 'b'], kept: []}, false), 'Subscriptions are hidden from 2 people.');
  assert.equal(a.shownMessage({changed: ['a'], kept: kept('on_plan', 'administrator', 'no_mum_account')}, false),
    'Subscriptions are hidden from 1 person. 1 person on a plan still sees them. End the plan first to hide them. 1 administrator always sees them. 1 person without a MUM account was left out.');
  assert.match(a.shownMessage({changed: [], kept: kept('on_plan', 'on_plan')}, false), /^Nothing was changed\. 2 people on a plan still see them\./);
  assert.equal(a.shownMessage({changed: ['a'], kept: kept('ranks_above')}, false), 'Subscriptions are hidden from 1 person. 1 person whose highest role isn’t below yours was left out.');
  assert.equal(a.shownMessage({changed: [], kept: []}, true), 'Subscriptions were already shown.');
});

test('the people to put on a plan come from their own list', async t => {
  const oldFetch = globalThis.fetch, oldWindow = globalThis.window;
  t.after(() => { globalThis.fetch = oldFetch; globalThis.window = oldWindow; });
  globalThis.window = {location: {origin: 'http://mum.test'}};
  const a = await load();
  a.setAccessToken('session');
  let data = [{user_uuid: 'u-1', name: 'Kim', email: null}, {user_uuid: 'u-2', name: '', email: 'sam@example.com'}], path;
  globalThis.fetch = async r => { path = new URL(r.url).pathname; return Response.json({data}); };
  assert.deepEqual((await a.fetchAddablePeople()).map(p => [p.uuid, p.displayName, p.email]), [['u-1', 'Kim', null], ['u-2', 'Unnamed account', 'sam@example.com']]);
  assert.equal(path, '/api/plan-members/people');
  data = [{name: 'Kim'}];
  await assert.rejects(a.fetchAddablePeople());
});

test('Subscriptions has its pages and is hidden while it is off', async () => {
  const [router, sidebar, nav, settings] = await Promise.all(['router/AppRouter.tsx', 'components/layout/AppSidebar.tsx', 'components/layout/NavSettings.tsx', 'pages/AdminSettingsPage.tsx'].map(source));
  for (const path of ['subscriptions', 'subscriptions/plans/new', 'subscriptions/plans/$planId', 'settings/subscriptions']) assert.ok(router.includes(`path: '${path}'`), path);
  assert.match(sidebar, /\(subscriptions \? \[subscriptionsItem\] : \[\]\)/);
  // Without Administrator it also needs the permission.
  assert.match(sidebar, /subscriptions && hasPermission\('view_subscriptions'\) \? \[subscriptionsItem\]/);
  assert.match(sidebar, /hasPermission\('view_invites'\) \? \[invitesItem\]/);
  assert.match(nav, /title: 'Subscriptions',\s+url: appPaths\.subscriptionSettings/);
  assert.match(settings, /href=\{appPaths\.subscriptionSettings\}/);
  const {generateBreadcrumbs: b} = await loadFrontend("export * from './src/components/layout/breadcrumbs';");
  assert.deepEqual(b('/admin/subscriptions/plans/3', {plan: 'VIP'}), [{label: 'Subscriptions', href: '/admin/subscriptions'}, {label: 'VIP', href: '/admin/subscriptions/plans/3'}]);
  assert.deepEqual(b('/admin/subscriptions/plans/3').map(c => c.label), ['Subscriptions', 'Plan']);
  assert.deepEqual(b('/admin/subscriptions/plans/new').map(c => c.label), ['Subscriptions', 'New plan']);
});
