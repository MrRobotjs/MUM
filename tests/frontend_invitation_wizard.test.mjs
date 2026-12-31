import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import {loadFrontend} from './frontendLoader.mjs';

const directory = fileURLToPath(new URL('../frontend/', import.meta.url));
async function loadModule() {
  
  return loadFrontend("export * from './src/lib/invitationWizard'");
}
const invitation = () => ({
  id: 1, revision: 1, expires_at: '2026-12-01T00:00:00Z', max_uses: 2, current_uses: 0, reserved_uses: 0,
  servers: [
    { id: 11, name: 'First', provider: 'jellyfin', access_url: 'https://media.example.invalid', libraries: [{ id: 'movies', name: 'Movies' }] },
    { id: 12, name: 'Second', provider: 'jellyfin', access_url: '', libraries: [{ id: 'books', name: 'Books' }] },
  ],
  grants: [
    { server_id: 11, all_libraries: false, library_ids: ['movies'], allow_downloads: false },
    { server_id: 12, all_libraries: true, library_ids: [], allow_downloads: true },
  ],
  discord: { required: false, requires_guild: false, available: false, invite_url: null },
});
const account = (overrides = {}) => ({ username: 'Local User', email: 'recipient@example.invalid', password: 'private-profile-password', confirm_password: 'private-profile-password', use_same_username: true, use_same_email: true, use_same_password: true, ...overrides });
const storagePort = () => {
  const values = new Map();
  return { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), values };
};
const receipt = (status = 'completed') => ({ id: 'job-reference', status, requires_review: status === 'failed', steps: [11, 12].map(server_id => ({ server_id, status: status === 'completed' ? 'completed' : 'failed', stage: 'finished' })) });

test('saved invitation attempt recovers without credentials or repeating provisioning', async t => {
  const previousFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = previousFetch; });
  const { InvitationDraft } = await loadModule();
  const draft = new InvitationDraft('token', invitation(), storagePort(), '01234567-89ab-4cde-8fab-0123456789ab', true);
  let submitted;
  globalThis.fetch = async (_url, options) => { submitted = JSON.parse(options.body); return Response.json({ data: receipt() }); };
  assert.equal((await draft.redeem()).status, 'completed');
  assert.deepEqual(submitted, { request_id: '01234567-89ab-4cde-8fab-0123456789ab', recover: true });
});

test('Plex-only invitations do not ask for a MUM password', async () => {
  const { InvitationDraft } = await loadModule();
  const invite = invitation();
  invite.servers = [{ ...invite.servers[0], provider: 'plex' }];
  invite.grants = [invite.grants[0]];
  const draft = new InvitationDraft('token', invite, storagePort());
  assert.equal(draft.view().account.allowed, false);
  assert.deepEqual(draft.view().steps.map(step => step.id), ['plex']);
});

test('a completed Plex invitation accepts its Plex progress receipt', async t => {
  const previousFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = previousFetch; });
  const { InvitationDraft } = await loadModule();
  const invite = invitation();
  invite.servers = [{ ...invite.servers[0], provider: 'plex' }];
  invite.grants = [invite.grants[0]];
  const draft = new InvitationDraft('token', invite, storagePort(), '01234567-89ab-4cde-8fab-0123456789ab', true);
  globalThis.fetch = async () => Response.json({ data: { id: 'job-reference', status: 'completed', requires_review: false, plex_progress: { phase: 'completed', requires_review: false }, steps: [{ server_id: 11, status: 'completed', stage: 'completed', plex: { state: 'access_observed', completion_recorded: true } }] } });
  assert.equal((await draft.redeem()).status, 'completed');
});

test('Tofa-only invitations need an email but no password', async t => {
  const previousFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = previousFetch; });
  const { InvitationDraft } = await loadModule();
  const invite = invitation();
  invite.servers = [{ ...invite.servers[0], provider: 'tofa' }];
  invite.grants = [invite.grants[0]];
  const draft = new InvitationDraft('token', invite, storagePort());
  assert.deepEqual(draft.view().steps.map(step => step.id), ['server_access_11'], 'the email is asked in the Tofa step');
  assert.equal(draft.view().account.allowed, false);
  assert.throws(() => draft.saveTofaEmail('not-an-email'), /valid email/);
  draft.saveTofaEmail(' recipient@example.invalid ');
  assert.equal(draft.view().tofa_email, 'recipient@example.invalid');
  assert.ok(draft.view().steps.every(step => step.completed));
  let submitted;
  globalThis.fetch = async (_url, options) => {
    submitted = JSON.parse(options.body);
    return Response.json({ data: { id: 'job-reference', status: 'completed', requires_review: false, steps: [{ server_id: 11, status: 'completed', stage: 'completed' }] } });
  };
  assert.equal((await draft.redeem()).status, 'completed');
  assert.equal(submitted.email, 'recipient@example.invalid');
  assert.equal(submitted.password, '');
  assert.deepEqual(submitted.server_credentials, []);
});

test('generic invitation completion refuses Plex progress or checkpoint metadata',async t=>{
 const before=globalThis.fetch;t.after(()=>globalThis.fetch=before);
 const {InvitationDraft}=await loadModule();
 for(const mode of ['job','step']){
  const draft=new InvitationDraft('token',invitation(),storagePort());draft.saveAccount(account());
  const value=receipt();if(mode==='job')value.plex_progress={phase:'completed'};else value.steps[0].plex={completion_recorded:true};
  globalThis.fetch=async()=>Response.json({data:value});
  await assert.rejects(draft.redeem(),/dedicated pending flow/);
 }
});

test('current invitation wizard adapters', async t => {
  const previousFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = previousFetch; });

  await t.test('draft steps stay local and mixed grants remain explicit', async () => {
    const { InvitationDraft } = await loadModule();
    globalThis.fetch = () => { throw new Error('Draft preparation must not contact the server'); };
    const storage = storagePort();
    const draft = new InvitationDraft('token', invitation(), storage);
    assert.equal(draft.view().steps[0].completed, false);
    draft.saveAccount(account());
    assert.ok(draft.view().steps.every(step => step.completed));
    assert.equal(draft.view().servers[0].all_libraries, false);
    assert.equal(draft.view().servers[1].all_libraries, true);
    assert.equal(draft.view().servers[0].features.allow_downloads, false);
    assert.ok(!JSON.stringify(draft.view()).includes('private-profile-password'));
    assert.equal(storage.values.size, 0);
  });

  await t.test('per-server forms retain separate credentials across step changes', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', invitation(), storagePort());
    draft.saveAccount(account({ use_same_username: false, use_same_password: false }));
    assert.equal(draft.view().servers[0].completed, false);
    draft.saveServer(11, { username: 'First Remote', email: '', password: 'first-private-password', password_confirm: 'first-private-password' });
    assert.equal(draft.view().servers[0].completed, true);
    assert.equal(draft.formFor(11).password, 'first-private-password');
    assert.equal(draft.view().servers[1].completed, false);
    draft.saveServer(12, { username: 'Second Remote', email: '', password: 'second-private-password', password_confirm: 'second-private-password' });
    let payload;
    globalThis.fetch = async (path, options) => { payload = JSON.parse(options.body); return Response.json({ data: receipt() }); };
    await draft.redeem();
    assert.equal(payload.username, 'Local User');
    assert.equal(payload.password, 'private-profile-password');
    assert.deepEqual(payload.server_credentials.map(c => c.username), ['First Remote', 'Second Remote']);
    assert.deepEqual(payload.server_credentials.map(c => c.password), ['first-private-password', 'second-private-password']);
  });

  await t.test('concurrent finish clicks share one call and explicit retry only checks the saved attempt', async () => {
    const { InvitationDraft } = await loadModule();
    const storage = storagePort();
    const draft = new InvitationDraft('token /?secret', invitation(), storage);
    draft.saveAccount(account());
    const requests = [];
    let complete;
    globalThis.fetch = (path, options) => {
      requests.push({ path, options });
      return new Promise(resolve => { complete = resolve; });
    };
    const first = draft.redeem();
    assert.equal(draft.redeem(), first);
    assert.equal(requests.length, 1);
    assert.equal(requests[0].path, '/api/public/invitations/token%20%2F%3Fsecret/redeem');
    assert.equal(requests[0].options.credentials, 'omit');
    assert.match(JSON.parse(requests[0].options.body).request_id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    complete(Response.json({ data: receipt('failed') }));
    assert.equal((await first).status, 'failed');
    assert.throws(() => draft.saveAccount(account({ username: 'Changed' })), /already been submitted/);
    const retry = draft.redeem();
    assert.deepEqual(JSON.parse(requests[1].options.body), { request_id: JSON.parse(requests[0].options.body).request_id, recover: true });
    complete(Response.json({ data: receipt('failed') }));
    await retry;
    const stored = [...storage.values.values()].join('');
    for (const secret of ['private-profile-password', 'recipient@example.invalid', 'Local User', 'job-reference']) assert.ok(!stored.includes(secret));
  });

  await t.test('response loss is not automatically replayed', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', invitation(), storagePort());
    draft.saveAccount(account());
    const bodies = [];
    globalThis.fetch = async (_path, options) => { bodies.push(options.body); throw new Error('connection lost'); };
    await assert.rejects(draft.redeem(), /connection lost/);
    assert.equal(bodies.length, 1);
    await assert.rejects(draft.redeem(), /connection lost/);
    assert.equal(bodies.length, 2);
    assert.deepEqual(JSON.parse(bodies[1]), { request_id: JSON.parse(bodies[0]).request_id, recover: true });
  });

  await t.test('reload can recover a consumed invite without re-entering credentials', async () => {
    const { InvitationDraft, loadPublicInvitation } = await loadModule();
    const storage = storagePort();
    const first = new InvitationDraft('token', invitation(), storage);
    first.saveAccount(account());
    let originalBody;
    globalThis.fetch = async (_path, options) => { originalBody = JSON.parse(options.body); throw new Error('lost response'); };
    await assert.rejects(first.redeem());
    globalThis.fetch = async () => Response.json({ error: { message: 'Consumed' } }, { status: 410 });
    const recovered = await loadPublicInvitation('token', storage);
    assert.equal(recovered.recovering, true);
    assert.equal(recovered.view().account.completed, false);
    assert.equal(recovered.formFor(11).password, '');
    globalThis.fetch = async (_path, options) => {
      assert.deepEqual(JSON.parse(options.body), { request_id: originalBody.request_id, recover: true });
      return Response.json({ data: receipt() });
    };
    assert.equal((await recovered.redeem()).status, 'completed');
  });

  await t.test('invalid snapshots and false success receipts are rejected', async () => {
    const { InvitationDraft, loadPublicInvitation } = await loadModule();
    assert.throws(() => new InvitationDraft('token', { ...invitation(), grants: [] }, storagePort()), /Invalid invitation/);
    const storage = storagePort();
    storage.setItem('mum.invitation.attempt.token', JSON.stringify({ version: 1, requestID: 'bad', invitation: invitation() }));
    globalThis.fetch = async () => Response.json({ error: { message: 'Gone' } }, { status: 410 });
    await assert.rejects(loadPublicInvitation('token', storage), /Gone/);
    const draft = new InvitationDraft('token', invitation(), storagePort());
    draft.saveAccount(account());
    for (const invalid of [
      { ...receipt(), requires_review: true },
      { ...receipt(), steps: [{ server_id: 11, status: 'completed' }, { server_id: 11, status: 'completed' }] },
      { ...receipt(), steps: [{ server_id: 11, status: 'completed' }, { server_id: 999, status: 'completed' }] },
      { ...receipt(), steps: [{ server_id: 11, status: 'completed' }, { server_id: 12, status: 'failed' }] },
    ]) {
      globalThis.fetch = async () => Response.json({ data: invalid });
      await assert.rejects(draft.redeem(), /Invalid provisioning receipt/);
    }
  });

  await t.test('receipt recovery retains the original server scope and invitation revision after editing', async () => {
    const { InvitationDraft, loadPublicInvitation } = await loadModule();
    const storage = storagePort();
    const first = new InvitationDraft('token', invitation(), storage);
    first.saveAccount(account());
    globalThis.fetch = async () => { throw new Error('lost response'); };
    await assert.rejects(first.redeem());
    globalThis.fetch = async () => Response.json({ data: { ...invitation(), revision: 2, servers: [invitation().servers[0]], grants: [invitation().grants[0]] } });
    const recovered = await loadPublicInvitation('token', storage);
    assert.equal(recovered.view().servers.length, 2);
    globalThis.fetch = async (_path, options) => {
      assert.equal(JSON.parse(options.body).recover, true);
      return Response.json({ data: receipt() });
    };
    assert.equal((await recovered.redeem()).status, 'completed');
  });

  await t.test('validation counts password characters like Go and unavailable storage does not stop in-tab retries', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', invitation(), { getItem() { throw new Error('disabled'); }, setItem() { throw new Error('disabled'); } });
    assert.throws(() => draft.saveAccount(account({ password: 'short', confirm_password: 'short' })), /12/);
    assert.throws(() => draft.saveAccount(account({ password: 'x'.repeat(1025), confirm_password: 'x'.repeat(1025) })), /1024/);
    assert.throws(() => draft.saveAccount(account({ password: '界'.repeat(4), confirm_password: '界'.repeat(4) })), /12 to 1024 characters/);
    draft.saveAccount(account({ password: '界'.repeat(12), confirm_password: '界'.repeat(12) }));
    globalThis.fetch = async () => Response.json({ data: receipt() });
    assert.equal((await draft.redeem()).status, 'completed');
  });

  await t.test('a definite fresh input rejection allows correction without retaining an attempted draft', async () => {
    const { InvitationDraft } = await loadModule();
    const storage = storagePort();
    const draft = new InvitationDraft('token', invitation(), storage);
    draft.saveAccount(account());
    globalThis.fetch = async () => Response.json({ error: { code: 'USERNAME_UNAVAILABLE', message: 'Choose another username' } }, { status: 409 });
    await assert.rejects(draft.redeem(), /another username/);
    draft.saveAccount(account({ username: 'Available User' }));
    assert.equal(draft.view().account.data.username, 'Available User');
    assert.equal([...storage.values.values()][0], 'null');
  });

  await t.test('a later input error cannot unlock an uncertain request for different credentials', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', invitation(), storagePort());
    draft.saveAccount(account());
    globalThis.fetch = async () => { throw new Error('lost response'); };
    await assert.rejects(draft.redeem());
    globalThis.fetch = async () => Response.json({ error: { code: 'USERNAME_UNAVAILABLE', message: 'Unavailable' } }, { status: 409 });
    await assert.rejects(draft.redeem());
    assert.throws(() => draft.saveAccount(account({ username: 'Another' })), /already been submitted/);
  });

  await t.test('cancelled receipts remain cancelled and never become completed invitations', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', invitation(), storagePort());
    draft.saveAccount(account());
    globalThis.fetch = async () => Response.json({ data: { ...receipt('failed'), status: 'cancelled', requires_review: false } });
    const result = await draft.redeem();
    assert.equal(result.status, 'cancelled');
    assert.equal(result.requires_review, false);
    assert.throws(() => draft.saveAccount(account({ username: 'Another' })), /already been submitted/);
  });
  const mixedInvitation = () => {
    const value = invitation();
    value.servers[0].provider = 'emby';
    value.servers[1] = { ...value.servers[1], provider: 'kavita', libraries: [{ id: '2', name: 'Books' }] };
    value.grants[1] = { ...value.grants[1], all_libraries: false, library_ids: ['2'] };
    return value;
  };

  await t.test('Emby and Kavita metadata reach the current credential payload without remote email', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', mixedInvitation(), storagePort());
    draft.saveAccount(account());
    assert.deepEqual(draft.view().servers.map(server => server.service_type), ['EMBY', 'KAVITA']);
    assert.equal(draft.view().servers[1].credentials.email, '');
    assert.equal(draft.view().account.data.email, 'recipient@example.invalid');
    globalThis.fetch = async (_path, options) => {
      const body = JSON.parse(options.body);
      assert.equal(body.email, 'recipient@example.invalid');
      assert.deepEqual(body.server_credentials.map(entry => Object.keys(entry).sort()), [['password','server_id','username'], ['password','server_id','username']]);
      return Response.json({ data: receipt() });
    };
    assert.equal((await draft.redeem()).status, 'completed');
  });

  await t.test('invalid shared Kavita passwords require an override before any network mutation', async () => {
    const { InvitationDraft } = await loadModule();
    const storage = storagePort();
    const draft = new InvitationDraft('token', mixedInvitation(), storage);
    const localPassword = 'é'.repeat(129);
    draft.saveAccount(account({ password: localPassword, confirm_password: localPassword }));
    assert.equal(draft.view().servers[0].completed, true);
    assert.equal(draft.view().servers[1].completed, false);
    globalThis.fetch = () => { throw new Error('Invalid credentials must never submit'); };
    await assert.rejects(draft.redeem(), /every server/);
    assert.throws(() => draft.saveServer(12, { username: 'Reader', email: '', password: localPassword, password_confirm: localPassword }), /256/);
    const remotePassword = 'é'.repeat(128);
    draft.saveServer(12, { username: 'Reader', email: '', password: remotePassword, password_confirm: remotePassword });
    globalThis.fetch = async (_path, options) => {
      const body = JSON.parse(options.body);
      assert.equal(body.password, localPassword);
      assert.equal(body.server_credentials[1].password, remotePassword);
      return Response.json({ data: receipt() });
    };
    await draft.redeem();
    assert.ok(![...storage.values.values()].join('').includes(remotePassword));
    assert.ok(![...storage.values.values()].join('').includes('recipient@example.invalid'));
  });

  await t.test('a local email-style username can use a separate username-only Kavita identity', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', mixedInvitation(), storagePort());
    draft.saveAccount(account({ username: 'local@example.invalid' }));
    assert.equal(draft.view().servers[1].completed, false);
    assert.throws(() => draft.saveServer(12, { username: 'remote@example.invalid', email: '', password: account().password, password_confirm: account().password }), /without @/);
    draft.saveServer(12, { username: 'RemoteReader', email: '', password: account().password, password_confirm: account().password });
    globalThis.fetch = async (_path, options) => {
      const body = JSON.parse(options.body);
      assert.equal(body.username, 'local@example.invalid');
      assert.equal(body.server_credentials[1].username, 'RemoteReader');
      return Response.json({ data: receipt() });
    };
    await draft.redeem();
  });

  await t.test('unsupported providers and invalid Kavita grant snapshots fail closed', async () => {
    const { InvitationDraft } = await loadModule();
    // Plex is supported since 2026-11-07; an unknown provider still fails closed.
    const unknown = mixedInvitation(); unknown.servers[1].provider = 'not-a-provider';
    assert.throws(() => new InvitationDraft('token', unknown, storagePort()), /Unsupported/);
    for (const library_ids of [[], ['0'], ['02'], ['2147483648'], ['2','2']]) {
      const invalid = mixedInvitation(); invalid.grants[1].library_ids = library_ids;
      assert.throws(() => new InvitationDraft('token', invalid, storagePort()), /grant|libraries/);
    }
    const all = mixedInvitation(); all.grants[1] = { ...all.grants[1], all_libraries: true, library_ids: [] };
    assert.throws(() => new InvitationDraft('token', all, storagePort()), /selected libraries/);
  });

  await t.test('fresh Kavita credential rejection permits correction but cannot unlock uncertain work', async () => {
    const { InvitationDraft } = await loadModule();
    const draft = new InvitationDraft('token', mixedInvitation(), storagePort());
    draft.saveAccount(account());
    globalThis.fetch = async () => Response.json({ error: { code: 'INVALID_KAVITA_CREDENTIALS', message: 'Kavita limits changed' } }, { status: 400 });
    await assert.rejects(draft.redeem(), /limits/);
    draft.saveAccount(account({ username: 'Corrected' }));
    globalThis.fetch = async () => { throw new Error('response lost'); };
    await assert.rejects(draft.redeem());
    globalThis.fetch = async () => Response.json({ error: { code: 'INVALID_KAVITA_CREDENTIALS', message: 'Invalid credentials' } }, { status: 400 });
    await assert.rejects(draft.redeem());
    assert.throws(() => draft.saveAccount(account()), /already been submitted/);
  });

  await t.test('Audiobookshelf uses a separate 72-byte password while local credentials keep their limit', async () => {
    const { InvitationDraft } = await loadModule();
    const value = invitation(); value.servers[1].provider = 'audiobookshelf';
    const draft = new InvitationDraft('token', value, storagePort());
    const password = 'x'.repeat(1024);
    draft.saveAccount(account({ password, confirm_password: password }));
    assert.equal(draft.view().servers[1].service_type, 'AUDIOBOOKSHELF');
    assert.equal(draft.view().servers[1].completed, false);
    assert.throws(() => draft.saveServer(12, { username: 'Reader', email: '', password: 'é'.repeat(37), password_confirm: 'é'.repeat(37) }), /72/);
    draft.saveServer(12, { username: 'Reader', email: '', password: 'é'.repeat(36), password_confirm: 'é'.repeat(36) });
    assert.equal(draft.view().servers[1].all_libraries, true);
    assert.equal(draft.view().servers[1].credentials.email, '');
    globalThis.fetch = async (_path, options) => {
      assert.equal(JSON.parse(options.body).password.length, 1024);
      assert.equal(new TextEncoder().encode(JSON.parse(options.body).server_credentials[1].password).length, 72);
      return Response.json({ data: receipt() });
    };
    assert.equal((await draft.redeem()).status, 'completed');
  });

  await t.test('Komga shares the local email identity independently of the local username', async () => {
    const { InvitationDraft } = await loadModule();
    const value = invitation(); value.servers[1].provider = 'komga';
    const draft = new InvitationDraft('token', value, storagePort()); draft.saveAccount(account());
    assert.equal(draft.formFor(12).username, account().email);
    assert.equal(draft.view().servers[1].completed, true);
    globalThis.fetch = async (_path, options) => {
      const body = JSON.parse(options.body);
      assert.equal(body.username, 'Local User');
      assert.equal(body.server_credentials[1].username, 'recipient@example.invalid');
      return Response.json({ data: receipt() });
    };
    assert.equal((await draft.redeem()).status, 'completed');
  });

  await t.test('Komga accepts a separate remote email and enforces UTF-8 password limits before submission', async () => {
    const { InvitationDraft } = await loadModule();
    const value = invitation(); value.servers[1].provider = 'komga';
    const storage = storagePort(); const draft = new InvitationDraft('token', value, storage);
    draft.saveAccount(account({ email: '', use_same_email: false }));
    assert.equal(draft.view().servers[1].completed, false);
    globalThis.fetch = () => { throw new Error('Invalid details must not post'); };
    await assert.rejects(draft.redeem(), /every server/);
    const details = { username: 'Ignored local name', email: 'remote@example.invalid', password: 'é'.repeat(36), password_confirm: 'é'.repeat(36) };
    assert.throws(() => draft.saveServer(12, { ...details, email: 'not-an-email' }), /email identity/);
    assert.throws(() => draft.saveServer(12, { ...details, password: 'é'.repeat(37), password_confirm: 'é'.repeat(37) }), /72/);
    draft.saveServer(12, details);
    assert.equal(draft.formFor(12).username, 'remote@example.invalid');
    globalThis.fetch = async (_path, options) => {
      assert.equal(JSON.parse(options.body).server_credentials[1].username, 'remote@example.invalid');
      return Response.json({ data: receipt() });
    };
    await draft.redeem();
    assert.ok(![...storage.values.values()].join('').includes('remote@example.invalid'));
  });

});


test('RomM requires explicit all-platform downloads and a valid remote override', async () => {
 const { InvitationDraft } = await loadModule();
 const data = invitation(); data.servers = [ {...data.servers[0], provider:'romm'} ];
 data.grants = [{server_id:11,all_libraries:true,library_ids:[],allow_downloads:true}];
 for (const grant of [{...data.grants[0],allow_downloads:false},{...data.grants[0],all_libraries:false,library_ids:['7']}]) {
  assert.throws(() => new InvitationDraft('token',{...data,grants:[grant]},storagePort()), /RomM/);
 }
 const draft = new InvitationDraft('token',data,storagePort());
 draft.saveAccount(account());
 for (const value of [{username:'Reader',password:'recipient-password'},{username:'reader',password:'non-ascii-password-é'},{username:'reader',password:'a'.repeat(73)}]) {
  assert.throws(() => draft.saveServer(11,{...draft.formFor(11),...value,password_confirm:value.password}),/RomM/);
 }
 draft.saveServer(11,{...draft.formFor(11),username:'reader',password:'a'.repeat(72),password_confirm:'a'.repeat(72)});
 assert.equal(draft.view().servers[0].credentials.username,'reader');
});

// Flask custom paths: /invite/<custom path> resolves to the link code, then
// loads normally; a never-expiring, unlimited invitation is accepted.
test('custom invite paths resolve to the link code and unlimited invites load',async t=>{
 const before=globalThis.fetch;t.after(()=>globalThis.fetch=before);
 const {loadPublicInvitation}=await loadModule();
 const code='A'.repeat(43);const calls=[];
 globalThis.fetch=async url=>{const path=String(url);calls.push(path);
  if(path==='/api/public/invitations/besties')return Response.json({error:{message:'Not found'}},{status:404});
  if(path==='/api/public/invitation-paths/besties')return Response.json({data:{token:code}});
  if(path===`/api/public/invitations/${code}`)return Response.json({data:{...invitation(),expires_at:null,max_uses:null}});
  throw Error('unexpected '+path);};
 const draft=await loadPublicInvitation('besties',storagePort());
 assert.deepEqual(calls,['/api/public/invitations/besties','/api/public/invitation-paths/besties',`/api/public/invitations/${code}`]);
 const view=draft.view();assert.equal(view.invite.token,code);assert.equal(view.invite.expires_at,null);assert.equal(view.invite.max_uses,null);
});

// The wizard shows each server's saved 4K transcoding choice; an older
// invitation without one allows it, and a malformed value is rejected.
test('invitation wizard shows the 4K transcoding choice', async () => {
 const { InvitationDraft } = await loadModule();
 const data = invitation();
 data.grants = data.grants.map((grant, index) => index === 0 ? {...grant, allow_4k_transcode: false} : grant);
 const view = new InvitationDraft('token', data, storagePort()).view();
 assert.equal(view.servers[0].features.allow_4k_transcode, false);
 assert.equal(view.servers[1].features.allow_4k_transcode, true);
 assert.equal(view.invite.allow_4k_transcode, false);
 assert.throws(() => new InvitationDraft('token', {...data, grants: [{...data.grants[0], allow_4k_transcode: 'no'}, data.grants[1]]}, storagePort()), /grant/);
});


test('Tofa invitations require a valid email and omit per-server credentials', async t => {
 const before = globalThis.fetch; t.after(() => globalThis.fetch = before);
 const { InvitationDraft } = await loadModule();
 const tofaInvite = () => {
  const data = invitation();
  data.servers[1] = { ...data.servers[1], provider: 'tofa', name: 'Tofa Media', libraries: [{ id: '21234567-89ab-4cde-8fab-0123456789ab', name: 'Movies' }] };
  data.grants[1] = { ...data.grants[1], all_libraries: false, library_ids: ['21234567-89ab-4cde-8fab-0123456789ab'], allow_downloads: false };
  return data;
 };
 const withDownloads = tofaInvite();
 withDownloads.grants[1].allow_downloads = true;
 assert.throws(() => new InvitationDraft('token', withDownloads, storagePort()), /download permissions/);

 const draft = new InvitationDraft('token', tofaInvite(), storagePort());
 // The login has no email, because the Tofa step asks for it.
 draft.saveAccount(account({ email: '' }));
 assert.equal(draft.view().account.asks_email, false);
 assert.equal(draft.view().steps.find(s => s.id === 'server_access_12').completed, false);
 await assert.rejects(draft.redeem(), /Complete every/);
 draft.saveTofaEmail('recipient@example.invalid');
 const view = draft.view();
 assert.deepEqual(view.steps.map(s => s.id), ['user_account', 'server_access_11', 'server_access_12']);
 const tofaStep = view.steps.find(s => s.id === 'server_access_12');
 assert.deepEqual([tofaStep.name, tofaStep.server_type, tofaStep.completed], ['Tofa Media', 'TOFA', true]);
 assert.equal(view.servers[1].service_type, 'TOFA');
 assert.equal(view.servers[1].completed, true);
 assert.equal(view.servers[1].credentials, null);

 globalThis.fetch = async (_path, options) => {
  const body = JSON.parse(options.body);
  assert.equal(body.email, 'recipient@example.invalid');
  assert.deepEqual(body.server_credentials.map(entry => entry.server_id), [11]);
  return Response.json({
   data: {
    id: 'job-1', status: 'completed', requires_review: false,
    steps: [
     { server_id: 11, status: 'completed', stage: 'completed' },
     { server_id: 12, status: 'completed', stage: 'completed', tofa: { state: 'queued', requires_review: false } },
    ],
   },
  });
 };
 const result = await draft.redeem();
 assert.equal(result.status, 'completed');
 assert.equal(result.steps[1].tofa.state, 'queued');
});

test('an email that is also a login is asked once and can differ for Tofa', async () => {
 const { InvitationDraft } = await loadModule();
 const data = invitation();
 data.servers[0] = { ...data.servers[0], provider: 'komga' };
 data.servers[1] = { ...data.servers[1], provider: 'tofa' };
 data.grants[1] = { ...data.grants[1], allow_downloads: false };
 const draft = new InvitationDraft('token', data, storagePort());
 assert.equal(draft.view().account.asks_email, true);
 assert.throws(() => draft.saveAccount(account({ email: '' })), /valid email/);
 draft.saveAccount(account());
 assert.equal(draft.view().tofa_email, 'recipient@example.invalid');
 assert.ok(draft.view().steps.every(step => step.completed));
 draft.saveTofaEmail('other@example.invalid');
 assert.equal(draft.view().tofa_email, 'other@example.invalid');
 assert.equal(draft.view().servers[0].credentials.username, 'recipient@example.invalid');
});

// A full or unavailable server is explained and left out only after the
// invitee chooses to continue without it; that choice is sent with the
// redemption, and a change reported by the server asks again.
test('closed servers need the invitee choice before redeeming without them',async t=>{
 const before=globalThis.fetch;t.after(()=>globalThis.fetch=before);
 const {InvitationDraft}=await loadModule();
 const closed=()=>{const v=invitation();v.servers[1]={...v.servers[1],libraries:[],status:'full'};v.servers[0].status='open';v.accepting=true;return v;};
 const draft=new InvitationDraft('token',closed(),storagePort());draft.saveAccount(account());
 let view=draft.view();
 assert.equal(view.meta.needs_skip_choice,true);assert.deepEqual(view.disabled_servers.map(s=>[s.id,s.reason]),[[12,'full']]);
 assert.deepEqual(view.servers.map(s=>s.id),[11]);assert.ok(!view.steps.some(s=>s.server_id===12));
 await assert.rejects(draft.redeem(),/continue without/);
 draft.agreeToSkip();view=draft.view();assert.equal(view.meta.needs_skip_choice,false);assert.equal(view.meta.skip_agreed,true);
 let sent;globalThis.fetch=async(_path,options)=>{sent=JSON.parse(options.body);return Response.json({data:{id:'job',status:'completed',requires_review:false,steps:[{server_id:11,status:'completed',stage:'finished'}],skipped_servers:[{server_id:12,reason:'full'}]}});};
 const done=await draft.redeem();assert.equal(done.status,'completed');assert.deepEqual(sent.skipped_server_ids,[12]);assert.deepEqual(sent.server_credentials.map(c=>c.server_id),[11]);

 const changed=new InvitationDraft('token',closed(),storagePort());changed.saveAccount(account());changed.agreeToSkip();
 globalThis.fetch=async()=>new Response(JSON.stringify({error:{code:'SERVERS_CHANGED',message:'changed'}}),{status:409,headers:{'Content-Type':'application/json'}});
 await assert.rejects(changed.redeem(),e=>e.code==='SERVERS_CHANGED');
 const reopened=invitation();reopened.servers.forEach(s=>s.status='open');reopened.accepting=true;
 globalThis.fetch=async()=>Response.json({data:reopened});
 await changed.refreshServers();view=changed.view();
 assert.equal(view.meta.needs_skip_choice,false);assert.equal(view.meta.skip_agreed,false);assert.deepEqual(view.servers.map(s=>s.id),[11,12]);

 const none=invitation();none.servers.forEach(s=>{s.status='unavailable';s.libraries=[];});none.accepting=false;
 const paused=new InvitationDraft('token',none,storagePort());
 assert.equal(paused.view().invite.is_paused,true);assert.throws(()=>paused.agreeToSkip(),/No server/);
 const lying=closed();lying.accepting=false;assert.throws(()=>new InvitationDraft('token',lying,storagePort()),/server status/);
});

// A Plex Home invite shows Home among the features, a full Plex Home is a
// closed reason, and only Plex grants may invite into Home.
test('Plex Home invitations in the wizard',async()=>{
 const {InvitationDraft}=await loadModule();
 const plexHome=()=>{const v=invitation();v.servers=[{id:21,name:'Plex',provider:'plex',access_url:'',libraries:[{id:'1',name:'Movies'}],status:'open'},{id:11,name:'First',provider:'jellyfin',access_url:'',libraries:[],status:'home_full'}];
  v.grants=[{server_id:21,all_libraries:false,library_ids:['1'],allow_downloads:false,invite_to_plex_home:true},{server_id:11,all_libraries:false,library_ids:['movies'],allow_downloads:false}];v.accepting=true;return v;};
 const draft=new InvitationDraft('token',plexHome(),storagePort());const view=draft.view();
 assert.equal(view.servers[0].features.invite_to_plex_home,true);assert.equal(view.invite.invite_to_plex_home,true);
 assert.deepEqual(view.disabled_servers.map(s=>s.reason),['home_full']);
 const wrong=plexHome();wrong.grants[1].invite_to_plex_home=true;assert.throws(()=>new InvitationDraft('token',wrong,storagePort()),/grant/);
});

test('the access step shows counts only for the libraries in the grant', async () => {
  const { InvitationDraft } = await loadModule();
  const data = invitation();
  const first = { id: 'movies', name: 'Movies', library_type: 'movie', item_count: 0 };
  data.servers[0].libraries = [first, { ...first, id: 'other', item_count: 999 }];
  const view = new InvitationDraft('token', data, storagePort()).view();
  assert.deepEqual(view.servers[0].libraries, [first]);
  assert.equal(view.servers[1].libraries[0].item_count, null);
  first.item_count = -1;
  assert.throws(() => new InvitationDraft('token', data, storagePort()), /Invalid invitation library/);
});

test('plan rows use the server’s vocabulary and leave library totals out of the highlights', async () => {
  const { planHighlights, serverLayout, libraryUnit } = await loadFrontend("export { planHighlights } from './src/lib/plans'; export { serverLayout } from './src/lib/serverLibraryLayout'; export { libraryUnit } from './src/lib/includedLibraries'");
  const plan = { ...invitedPlan(3, 'Games', 11), servers: [{ server_id: 11, library_ids: ['a', 'b'], allow_downloads: true }] };
  const servers = [{ id: 11, service_type: 'romm' }];
  assert.deepEqual(planHighlights(plan, servers, false), ['Downloads']);
  assert.deepEqual(planHighlights(plan, servers), ['2 libraries', 'Downloads']);
  assert.deepEqual(serverLayout('romm').library, ['platform', 'platforms']);
  assert.deepEqual(serverLayout('kavita').library, ['library', 'libraries']);
  assert.deepEqual(libraryUnit('KAVITA', 'book'), ['series', 'series']);
  assert.deepEqual(libraryUnit('romm', null), ['ROM', 'ROMs']);
});

// Two plans over the two servers: one to pay first, one free.
const invitedPlan = (id, name, server, extra = {}) => ({ id, revision: 1, name, description: '', price: { amount: 500, currency: 'USD', every: 'month' }, year_amount: 5000, length_days: null, trial_days: null,
  servers: [{ server_id: server, server_name: 'First', service_type: 'jellyfin', all_libraries: false, libraries: ['Movies'], allow_downloads: false, allow_4k_transcode: true, allow_live_tv: false }],
  request_permissions: [], request_limits: { movie_limit: null, movie_days: 7, season_limit: null, season_days: 7, album_limit: null, album_days: 7 }, pay_first: true, full: false, ...extra });
const plansInvitation = picked => {
  const invite = invitation();
  const keep = picked === 5 ? 1 : 0;
  return { ...invite, plans: [invitedPlan(3, 'VIP', 11), invitedPlan(5, 'Free', 12, { price: null, year_amount: null, pay_first: false })], plan_id: picked ?? null,
    ...(picked ? { servers: [invite.servers[keep]], grants: [invite.grants[keep]] } : {}) };
};
const plansServer = (t, answers = {}) => {
  const previousFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = previousFetch; });
  const sent = [];
  globalThis.fetch = async (url, options) => {
    const [path, query] = url.replace('/api/public/invitations/token', '').split('?');
    sent.push([path || '/', query ?? null, options.body ? JSON.parse(options.body) : null]);
    if (answers[path]) return answers[path]();
    return Response.json({ data: plansInvitation(query ? Number(query.slice(5)) : null) });
  };
  return sent;
};
const planReceipt = (status, extra = {}) => ({ id: 'job-reference', status, requires_review: false, steps: [{ server_id: 11, status: status === 'completed' ? 'completed' : 'pending', stage: 'queued' }], ...extra });

test('each plan lists only its own servers before a guest picks one', async () => {
  const { InvitationDraft } = await loadModule();
  const data = plansInvitation(null);
  const row = { server_id: 11, name: 'Movies', library_type: 'movie', item_count: 47 };
  data.plans[0].included_libraries = [row];
  const view = new InvitationDraft('token', data, storagePort()).view();
  assert.deepEqual(view.plans.map(p => p.includedLibraries), [[row], []]);
  row.server_id = 12;
  assert.throws(() => new InvitationDraft('token', data, storagePort()), /Invalid plan library server/);
});

test('a plan is picked first and decides the servers', async t => {
  plansServer(t);
  const { InvitationDraft } = await loadModule();
  const storage = storagePort();
  const draft = new InvitationDraft('token', plansInvitation(null), storage);
  assert.deepEqual(draft.view().steps.map(step => step.id), ['plan']);
  assert.deepEqual([draft.view().servers.length, draft.view().plans.length, draft.view().account.allowed], [0, 2, false]);
  await draft.pickPlan(3);
  assert.deepEqual(draft.view().steps.map(step => step.id), ['plan', 'user_account', 'server_access_11', 'pay']);
  await draft.pickPlan(5);
  assert.deepEqual(draft.view().steps.map(step => step.id), ['plan', 'user_account', 'server_access_12'], 'a free plan has nothing to pay');
  assert.ok([...storage.values.entries()].some(([key, value]) => key === 'mum.invitation.plan.token' && value === '5'), 'remembered while Discord is open');
  await draft.pickPlan(null);
  assert.equal(draft.view().next_step_id, 'plan');
});

test('the only plan of an invitation is not asked about', async () => {
  const { InvitationDraft } = await loadModule();
  const invite = plansInvitation(3);
  const draft = new InvitationDraft('token', { ...invite, plans: [invite.plans[0]] }, storagePort());
  assert.deepEqual(draft.view().steps.map(step => step.id), ['user_account', 'server_access_11', 'pay']);
});

test('a plan is paid for before anything is set up', async t => {
  let paid = false;
  const answer = data => Response.json({ data });
  const sent = plansServer(t, {
    '/redeem': () => answer(planReceipt('awaiting_payment', { paid: false })),
    '/payment': () => answer({ url: 'https://checkout.stripe.example/pay' }),
    '/payment/check': () => answer(paid ? planReceipt('completed', { paid: true }) : planReceipt('awaiting_payment', { paid: false })),
    '/payment/cancel': () => answer({ cancelled: true }),
  });
  const { InvitationDraft } = await loadModule();
  const storage = storagePort();
  const draft = new InvitationDraft('token', plansInvitation(3), storage, '01234567-89ab-4cde-8fab-0123456789ab');
  draft.saveAccount(account());
  assert.equal(draft.paying, false);
  assert.equal((await draft.redeem('year')).status, 'awaiting_payment');
  assert.deepEqual([sent[0][2].plan_id, sent[0][2].every, draft.paying], [3, 'year', true]);
  assert.equal(await draft.openPayment(), 'https://checkout.stripe.example/pay');
  assert.equal((await draft.checkPayment()).status, 'awaiting_payment');

  // Coming back from Stripe reads the same sign-up again.
  const saved = JSON.parse(storage.values.get('mum.invitation.attempt.token'));
  assert.ok(!JSON.stringify([...storage.values]).includes('private-profile-password'));
  const back = new InvitationDraft('token', saved.invitation, storage, saved.requestID, true, saved.every);
  assert.deepEqual([back.paying, back.period], [true, 'year']);
  paid = true;
  assert.equal((await back.checkPayment()).status, 'completed');

  await draft.cancelPayment();
  assert.equal(storage.values.get('mum.invitation.attempt.token'), 'null', 'a reload starts again');
  assert.ok(sent.slice(1).every(([, , body]) => body.request_id === '01234567-89ab-4cde-8fab-0123456789ab'));
});

test('a page to pay that is not secure is not opened', async t => {
  plansServer(t, { '/payment': () => Response.json({ data: { url: 'http://pay.example' } }) });
  const { InvitationDraft } = await loadModule();
  await assert.rejects(new InvitationDraft('token', plansInvitation(3), storagePort()).openPayment(), /couldn’t be opened/);
});

test('invite traffic counts each page once with a separate browser ID per invite', async t => {
  const previousFetch = globalThis.fetch;
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const local = storagePort();
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: local });
  t.after(() => {
    globalThis.fetch = previousFetch;
    if (storage) Object.defineProperty(globalThis, 'localStorage', storage);
    else delete globalThis.localStorage;
  });
  const { InvitationDraft } = await loadModule();
  const calls = [];
  globalThis.fetch = async (url, options) => {
    assert.equal(options.credentials, 'omit');
    calls.push({ url, body: JSON.parse(options.body) });
    return Response.json({ data: { recorded: true } });
  };
  const first = new InvitationDraft('first', invitation(), storagePort());
  first.recordView();
  first.recordView();
  new InvitationDraft('first', invitation(), storagePort()).recordView();
  new InvitationDraft('second', { ...invitation(), id: 2 }, storagePort()).recordView();
  new InvitationDraft('first', invitation(), storagePort(), '01234567-89ab-4cde-8fab-0123456789ab', true).recordView();
  assert.equal(calls.length, 3);
  assert.equal(calls[0].url, '/api/public/invitations/first/view');
  assert.deepEqual(Object.keys(calls[0].body), ['visitor_id']);
  assert.equal(calls[0].body.visitor_id, calls[1].body.visitor_id);
  assert.notEqual(calls[0].body.visitor_id, calls[2].body.visitor_id);
  assert.equal(local.values.size, 2);
});
