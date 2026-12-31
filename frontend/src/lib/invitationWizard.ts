import { includedLibrary, type IncludedLibrary } from './includedLibraries';
import { invitationCredentialError } from './invitationConstraints';
import { isInvitationCode } from './invitationCode';
import { isServiceType } from '../config/serviceTypes';
import type { WizardState } from './invitationWizardTypes';
import {newPasswordFits} from './textLimits';
import { invitedPlan, invitedPlansData, isPeriod, type InvitedPlan, type InvitedPlanData } from './invitedPlans';
import type { PlanPrice } from './plans';

export type PublicInvitation = {
  id: number;
  revision: number;
  expires_at: string | null;
  max_uses: number | null;
  current_uses: number;
  reserved_uses: number;
  // status says whether the server takes new members: "full" and "unavailable" servers list no libraries.
  servers: { id: number; name: string; provider: string; color?: string; access_url: string; libraries: (IncludedLibrary & { id: string })[]; status: ServerStatus }[];
  // At least one invited server is open.
  accepting: boolean;
  grants: { server_id: number; all_libraries: boolean; library_ids: string[]; allow_downloads: boolean; allow_4k_transcode?: boolean; invite_to_plex_home?: boolean }[];
  discord: { required: boolean; requires_guild: boolean; available: boolean; invite_url: string | null; adds_members?: boolean };
  // Invitees sign in to MUM with their media server login (SERVICE_SIGN_IN).
  service_sign_in?: boolean;
  // The plans to pick from, and the picked or only one. Servers and grants are
  // that plan's, or those of all the plans together until one is picked.
  plans?: InvitedPlanData[];
  plan_id?: number | null;
};
export type DiscordProof = { authorization_id: string; status: 'pending' | 'exchanging' | 'verified' | 'consumed' | 'failed' | 'expired'; error_code: string | null;
  user: { id: string; username: string; avatar: string | null } | null; guild_verified: boolean | null; invite_url: string | null };
export type ServerStatus = 'open' | 'full' | 'home_full' | 'unavailable';
const serverStatuses: readonly ServerStatus[] = ['open', 'full', 'home_full', 'unavailable'];
type StoragePort = Pick<Storage, 'getItem' | 'setItem'>;
type DraftAccount = {
  username: string; email: string; password: string; confirm_password: string;
  use_same_username: boolean; use_same_email: boolean; use_same_password: boolean;
};
type Credentials = { username: string; email: string; password: string; password_confirm: string };
export type RedemptionReceipt = {
  id: string; status: 'awaiting_payment' | 'running' | 'completed' | 'failed' | 'cancelled'; requires_review: boolean;
  paid?: boolean;
  steps: { server_id: number; status: string; stage: string; error_code?: string; tofa?: { state: string; requires_review: boolean } }[];
  skipped_servers?: { server_id: number; reason: string }[];
};
type RedemptionRequest = {
  visitor_id?: string;
  invitation_revision: number;
  request_id: string; username: string; password: string; email: string;
  server_credentials: { server_id: number; username: string; password: string }[];
  discord_authorization_id?: string;
  plex_authorization_id?: string;
  skipped_server_ids?: number[];
  plan_id?: number;
  every?: PlanPrice['every'];
};
// The invitee's Plex sign-in for this invitation (bound to this browser by an
// HttpOnly cookie). MUM shares the invited libraries with this Plex account.
export type PlexProof = { id: string; status: 'pending' | 'verified' | 'confirmed'; account: { id: string; username: string } | null };
type SavedAttempt = { version: 1; requestID: string; invitation: PublicInvitation; every?: PlanPrice['every'] };

function storagePort(): StoragePort | undefined {
  try { return window.sessionStorage; } catch { return undefined; }
}
const storageKey = (token: string) => `mum.invitation.attempt.${token}`;
// The picked plan is remembered because signing in with Discord leaves the page.
const planKey = (token: string) => `mum.invitation.plan.${token}`;
function newRequestID() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  const hex = [...bytes].map(value => value.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0,8)}-${hex.slice(8,12)}-${hex.slice(12,16)}-${hex.slice(16,20)}-${hex.slice(20)}`;
}
const validPassword = (value: string) => newPasswordFits(value);
const validUsername = (value: string) => value.trim().length > 0 && new TextEncoder().encode(value.trim()).length <= 255;
const validInviteEmail = (value: string) => /^[^\s@<>"(),;:]+@[^\s@<>"(),;:]+\.[^\s@<>"(),;:]+$/.test(value) && new TextEncoder().encode(value).length <= 320;

// Cache an explicit public allowlist. Never persist profile/server credentials,
// email addresses, passwords, hashes, receipts or authenticated response bodies.
function publicSnapshot(value: unknown): PublicInvitation {
  const v = value as PublicInvitation;
  if (!v || !Number.isSafeInteger(v.id) || v.id < 1 || !Number.isSafeInteger(v.revision) || v.revision < 1 || (v.expires_at !== null && !Number.isFinite(Date.parse(v.expires_at))) ||
      (v.max_uses !== null && (!Number.isInteger(v.max_uses) || v.max_uses < 1)) || !Number.isInteger(v.current_uses) || !Number.isInteger(v.reserved_uses) ||
      !Array.isArray(v.servers) || !v.servers.length || v.servers.length > 20 || !Array.isArray(v.grants) || v.grants.length !== v.servers.length) {
    throw new Error('Invalid invitation response');
  }
  const seen = new Set<number>();
  const servers = v.servers.map(s => {
    // Snapshots saved before servers reported a status were all open.
    const status = s.status ?? 'open';
    if (!Number.isSafeInteger(s.id) || s.id < 1 || seen.has(s.id) || typeof s.name !== 'string' || !isServiceType(s.provider) || !Array.isArray(s.libraries) || !serverStatuses.includes(status) || (s.color !== undefined && (typeof s.color !== 'string' || !/^(|#[0-9a-f]{6})$/i.test(s.color)))) throw new Error('Unsupported invitation server');
    seen.add(s.id);
    let access_url = '';
    if (s.access_url) {
      const url = new URL(s.access_url);
      if (['http:', 'https:'].includes(url.protocol) && !url.username && !url.password) access_url = url.href;
    }
    const libraries = s.libraries.map(l => {
      if (typeof l.id !== 'string' || !l.id || typeof l.name !== 'string') throw new Error('Invalid invitation library');
      return { id: l.id, ...includedLibrary(l) };
    });
    return { id: s.id, name: s.name, provider: s.provider, color: s.color || '', access_url, libraries, status };
  });
  const granted = new Set<number>();
  const grants = v.grants.map(g => {
    if (!seen.has(g.server_id) || granted.has(g.server_id) || typeof g.all_libraries !== 'boolean' || typeof g.allow_downloads !== 'boolean' || g.allow_4k_transcode !== undefined && typeof g.allow_4k_transcode !== 'boolean' ||
        !Array.isArray(g.library_ids) || g.library_ids.some(id => typeof id !== 'string' || !id) ||
        g.all_libraries && g.library_ids.length > 0 || !g.all_libraries && g.library_ids.length === 0) throw new Error('Invalid invitation grant');
    const provider = servers.find(server => server.id === g.server_id)!.provider;
    if (provider === 'romm' && (!g.all_libraries || g.library_ids.length || !g.allow_downloads)) throw new Error('RomM requires explicit all-platform access including downloads');
    if (provider === 'tofa' && g.allow_downloads) throw new Error('Tofa onboarding invites do not support download permissions');
    if (g.invite_to_plex_home !== undefined && (typeof g.invite_to_plex_home !== 'boolean' || g.invite_to_plex_home && provider !== 'plex')) throw new Error('Invalid invitation grant');
    if (provider === 'kavita' && (g.all_libraries || g.library_ids.some(id => !/^[1-9]\d*$/.test(id) || Number(id) > 2147483647))) throw new Error('Kavita requires selected libraries with valid IDs');
    if (new Set(g.library_ids).size !== g.library_ids.length) throw new Error('Invalid invitation grant');
    granted.add(g.server_id);
    return { server_id: g.server_id, all_libraries: g.all_libraries, library_ids: [...g.library_ids], allow_downloads: g.allow_downloads, allow_4k_transcode: g.allow_4k_transcode !== false, invite_to_plex_home: g.invite_to_plex_home === true };
  });
  const d = (v as { discord?: unknown }).discord as PublicInvitation['discord'] | undefined;
  if (!d || typeof d.required !== 'boolean' || typeof d.requires_guild !== 'boolean' || typeof d.available !== 'boolean' || d.adds_members !== undefined && typeof d.adds_members !== 'boolean' || d.requires_guild && !d.required ||
      d.invite_url !== null && !(typeof d.invite_url === 'string' && /^https:\/\/(discord\.gg\/|discord\.com\/invite\/)[A-Za-z0-9-]+$/.test(d.invite_url))) throw new Error('Invalid invitation Discord requirement');
  const discord = { required: d.required, requires_guild: d.requires_guild, available: d.available, invite_url: d.invite_url, adds_members: d.adds_members === true };
  const serviceSignIn = (v as { service_sign_in?: unknown }).service_sign_in;
  if (serviceSignIn !== undefined && typeof serviceSignIn !== 'boolean') throw new Error('Invalid invitation sign-in setting');
  const plans = invitedPlansData(v.plans);
  const planID = v.plan_id ?? null;
  if (planID !== null && !plans.some(p => p.id === planID)) throw new Error('Invalid invitation plan');
  const accepting = (v as { accepting?: unknown }).accepting ?? servers.some(server => server.status === 'open');
  if (typeof accepting !== 'boolean' || accepting !== servers.some(server => server.status === 'open')) throw new Error('Invalid invitation server status');
  return { id: v.id, revision: v.revision, expires_at: v.expires_at, max_uses: v.max_uses, current_uses: v.current_uses, reserved_uses: v.reserved_uses, servers, accepting, grants, discord, service_sign_in: serviceSignIn === true, plans, plan_id: planID };
}

const discordStatuses = ['pending', 'exchanging', 'verified', 'consumed', 'failed', 'expired'];
function discordProof(value: unknown): DiscordProof {
  const p = value as DiscordProof;
  if (!p || typeof p.authorization_id !== 'string' || !/^[0-9a-f-]{36}$/.test(p.authorization_id) || !discordStatuses.includes(p.status) ||
      p.error_code !== null && !(typeof p.error_code === 'string' && /^[A-Z_]{1,64}$/.test(p.error_code)) || p.guild_verified !== null && typeof p.guild_verified !== 'boolean' ||
      p.invite_url !== null && typeof p.invite_url !== 'string') throw new Error('Invalid Discord sign-in status');
  let user: DiscordProof['user'] = null;
  if (p.user !== null) {
    const u = p.user;
    if (!u || typeof u.id !== 'string' || !/^\d{17,20}$/.test(u.id) || typeof u.username !== 'string' || !u.username || u.username.length > 64 || u.avatar !== null && !(typeof u.avatar === 'string' && /^(a_)?[0-9a-f]{32}$/.test(u.avatar))) throw new Error('Invalid Discord sign-in status');
    user = { id: u.id, username: u.username, avatar: u.avatar };
  }
  if ((p.status === 'verified' || p.status === 'consumed') !== (user !== null)) throw new Error('Invalid Discord sign-in status');
  return { authorization_id: p.authorization_id, status: p.status, error_code: p.error_code, user, guild_verified: p.guild_verified, invite_url: p.invite_url };
}
function plexProof(value: unknown): PlexProof {
  const p = value as PlexProof;
  if (!p || typeof p.id !== 'string' || !/^[0-9a-f-]{36}$/.test(p.id) || !['pending', 'verified', 'confirmed'].includes(p.status)) throw new Error('Invalid Plex sign-in status');
  let account: PlexProof['account'] = null;
  if (p.account !== undefined && p.account !== null) {
    const a = p.account;
    if (!a || typeof a.id !== 'string' || !/^[1-9]\d{0,18}$/.test(a.id) || typeof a.username !== 'string' || !a.username || a.username.length > 255) throw new Error('Invalid Plex sign-in status');
    account = { id: a.id, username: a.username };
  }
  if ((p.status !== 'pending') !== (account !== null)) throw new Error('Invalid Plex sign-in status');
  return { id: p.id, status: p.status, account };
}
const discordMessages: Record<string, string> = { DISCORD_GUILD_REQUIRED: 'You’re not in the Discord server yet. Join it, then continue here.', DISCORD_DENIED: 'Discord sign-in was cancelled. Try again.',
  DISCORD_JOIN_FAILED: 'You couldn’t be added to the Discord server. Join it yourself, then continue here.',
  INVITATION_CHANGED: 'The invitation changed during sign-in. Sign in again.' };

function savedAttempt(token: string, storage?: StoragePort): SavedAttempt | undefined {
  try {
    const saved = JSON.parse(storage?.getItem(storageKey(token)) ?? 'null') as SavedAttempt | null;
    if (saved?.version === 1 && typeof saved.requestID === 'string' && /^[0-9a-f-]{36}$/i.test(saved.requestID)) {
      return { version: 1, requestID: saved.requestID, invitation: publicSnapshot(saved.invitation), ...(isPeriod(saved.every) ? { every: saved.every } : {}) };
    }
  } catch { /* Untrusted or unavailable browser storage is never authoritative. */ }
  return undefined;
}

// Discord-bound requests send the HttpOnly browser-binding cookie; others omit cookies.
async function publicRequest<T>(token: string, suffix = '', body?: object, bound = false): Promise<T> {
  const response = await fetch(`/api/public/invitations/${encodeURIComponent(token)}${suffix}`, {
    method: body ? 'POST' : 'GET', credentials: bound ? 'same-origin' : 'omit', mode: 'same-origin', redirect: 'error',
    headers: { Accept: 'application/json', ...(body ? { 'Content-Type': 'application/json' } : {}) },
    ...(body ? { body: JSON.stringify(body) } : {}),
  });
  const payload = await response.json().catch(() => null);
  if (!response.ok) {
    const error = new Error(payload?.error?.message || 'Unable to load invitation') as Error & { status: number; code?: string };
    error.status = response.status;
    error.code = payload?.error?.code;
    throw error;
  }
  return payload?.data as T;
}

// serviceSignInNotice tells an invitee which logins sign them in to MUM.
export function serviceSignInNotice(servers: { name: string }[]): string {
  const names = servers.map(server => server.name);
  if (!names.length) return '';
  const list = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} or ${names[names.length - 1]}`;
  return `Sign in to MUM with your ${list} login.`;
}

// A custom invite path is resolved to the invitation's link code; every later
// request uses the code.
export async function resolveInvitationToken(value: string): Promise<string> {
  const response = await fetch(`/api/public/invitation-paths/${encodeURIComponent(value)}`, { headers: { Accept: 'application/json' } });
  const payload = await response.json().catch(() => null) as { data?: { token?: unknown } } | null;
  const token = payload?.data?.token;
  if (!response.ok || !isInvitationCode(token)) throw Object.assign(new Error('Invitation not found'), { status: response.status || 404 });
  return token;
}

// The address may hold the link code or a custom path. It is tried as a code
// first; only "not found" falls back to resolving a custom path.
export async function loadPublicInvitation(value: string, storage = storagePort()): Promise<InvitationDraft> {
  try {
    return await loadPublicInvitationByToken(value, storage);
  } catch (error) {
    if ((error as { status?: number }).status !== 404 || !/^[A-Za-z0-9_-]{3,100}$/.test(value) || value.length === 43) throw error;
    return loadPublicInvitationByToken(await resolveInvitationToken(value), storage);
  }
}

async function loadPublicInvitationByToken(token: string, storage: StoragePort | undefined): Promise<InvitationDraft> {
  const saved = savedAttempt(token, storage);
  try {
    const current = await loadWithPlan(token, storage);
    // Keep the original server scope when looking up a saved attempt.
    const matching = saved?.invitation.id === current.id ? saved : null;
    const draft = new InvitationDraft(token, matching ? { ...matching.invitation, service_sign_in: current.service_sign_in } : current, storage, matching?.requestID, Boolean(matching), matching?.every);
    if (current.discord.required && !draft.recovering) await draft.refreshDiscord();
    return draft;
  } catch (error) {
    // A reserved/consumed/revoked invitation can still return an existing receipt
    // using its browser-held reference. Cached metadata cannot authorize work.
    if ((error as { status?: number }).status === 410 && saved) return new InvitationDraft(token, saved.invitation, storage, saved.requestID, true, saved.every);
    throw error;
  }
}

// loadWithPlan reads an invitation with the plan picked before in this tab. A
// plan that can't be picked any more is forgotten.
async function loadWithPlan(token: string, storage: StoragePort | undefined): Promise<PublicInvitation> {
  let picked: string | null = null;
  try { picked = storage?.getItem(planKey(token)) ?? null; } catch { /* Storage is optional. */ }
  if (picked && /^[1-9]\d{0,15}$/.test(picked)) {
    try {
      const invitation = publicSnapshot(await publicRequest(token, `?plan=${picked}`));
      if (!invitation.plans?.find(p => p.id === invitation.plan_id)?.full) return invitation;
    } catch (error) {
      if (![400, 409].includes((error as { status?: number }).status ?? 0)) throw error;
    }
  }
  return publicSnapshot(await publicRequest(token));
}

export class InvitationDraft {
  private account?: DraftAccount;
  // Where Tofa sends its invitation, once they typed it in Tofa's step.
  private tofaEmail?: string;
  private credentials = new Map<number, Credentials>();
  private frozen?: RedemptionRequest;
  private pending?: Promise<RedemptionReceipt>;
  private requestID: string;
  private visitorID?: string;

  // Count the visible page once. Plan changes and receipt recovery are not visits.
  recordView() {
    if (this.recovering || this.visitorID) return;
    const key = 'mum.invite.visitor.' + this.invitation.id;
    let visitor = newRequestID();
    try {
      const saved = localStorage.getItem(key);
      if (saved && /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/.test(saved)) visitor = saved;
      else localStorage.setItem(key, visitor);
    } catch { /* Without browser storage, count this page on its own. */ }
    this.visitorID = visitor;
    void publicRequest(this.token, '/view', { visitor_id: visitor }).catch(() => {});
  }

	private uncertain: boolean;
  private discord: DiscordProof | null = null;
  private startedDiscord: string | null = null;
  private plex: PlexProof | null = null;
  // The invitee chose to continue without the full or unavailable servers.
  private skipAgreed = false;
  // The place is kept until it is paid for.
  private awaitingPayment = false;

  constructor(private token: string, private invitation: PublicInvitation, private storage = storagePort(), requestID?: string, readonly recovering = false, private every?: PlanPrice['every']) {
    this.invitation = publicSnapshot(invitation);
    this.requestID = requestID ?? newRequestID();
    this.uncertain = recovering;
    // A saved attempt was only submitted after the invitee chose to go without
    // its full or unavailable servers.
    this.skipAgreed = recovering && this.closedServers().length > 0;
  }

  // Reads this browser's proof; a missing proof simply means not signed in yet.
  async refreshDiscord() {
    try { this.discord = discordProof(await publicRequest(this.token, '/discord-authorization', undefined, true)); }
    catch (error) { if ((error as { status?: number }).status === 404) this.discord = null; else throw error; }
  }

  // Connecting Discord also adds them to the Discord server, unless that failed
  // before: then they join with the invite link.
  private addsMember() {
    return this.invitation.discord.requires_guild && this.invitation.discord.adds_members === true && this.discord?.error_code !== 'DISCORD_JOIN_FAILED';
  }

  // Waits for the sign-in in the other window: verified, or why it didn't work.
  async checkDiscord(): Promise<'pending' | 'verified' | 'failed'> {
    const before = this.startedDiscord;
    await this.refreshDiscord();
    if (this.discordVerified()) return 'verified';
    if (!this.discord || before && this.discord.authorization_id !== before) return 'pending';
    return ['pending', 'exchanging'].includes(this.discord.status) ? 'pending' : 'failed';
  }

  // Returns Discord's address. inWindow: it opens in a window of its own, which closes afterwards.
  async startDiscord(inWindow = false): Promise<string> {
    this.mutable();
    if (!this.invitation.discord.required || !this.invitation.discord.available) throw new Error('Discord sign-in is not available for this invitation');
    const started = await publicRequest<{ authorization_id: string; redirect_url: string }>(this.token, '/discord-authorizations', {
      invitation_revision: this.invitation.revision, ...(inWindow ? { window: true } : {}),
      ...(this.invitation.discord.requires_guild && !this.addsMember() ? { joined_already: true } : {}),
    }, true);
    const url = new URL(started.redirect_url);
    if (url.protocol !== 'https:' || url.host !== 'discord.com' || url.pathname !== '/oauth2/authorize' || !url.searchParams.get('state')) throw new Error('Invalid Discord sign-in address');
    this.startedDiscord = started.authorization_id;
    return url.href;
  }

  // The servers taking new members, and those the invitee would go without.
  private openServers() {
    return this.invitation.servers.filter(server => server.status === 'open');
  }

  private closedServers() {
    return this.invitation.servers.filter(server => server.status !== 'open');
  }

  private plans(): InvitedPlan[] {
    return (this.invitation.plans ?? []).map(invitedPlan);
  }

  private plan(): InvitedPlan | null {
    return this.plans().find(p => p.id === this.invitation.plan_id) ?? null;
  }

  // The invitation leaves it to them which plan they join, and they haven't said.
  private unpicked() {
    return this.plans().length > 0 && this.plan() === null;
  }

  // paying says whether this sign-up was sent and is about a payment, so the
  // page follows that instead of asking for details.
  get paying() {
    return this.awaitingPayment || this.uncertain && this.plan()?.pay_first === true;
  }

  // Which plan they join decides the servers, so those are read again. null
  // goes back to picking one.
  async pickPlan(id: number | null) {
    this.mutable();
    const current = publicSnapshot(await publicRequest(this.token, id === null ? '' : `?plan=${id}`));
    if (current.id !== this.invitation.id || id !== null && current.plan_id !== id) throw new Error('The invitation changed. Reload the page.');
    this.invitation = { ...current, service_sign_in: this.invitation.service_sign_in };
    this.skipAgreed = false;
    // Details that aren't enough for the plan's servers are asked again.
    try { if (this.account) this.checkAccount(this.account); } catch { this.account = undefined; this.credentials.clear(); }
    try { this.storage?.setItem(planKey(this.token), id === null ? '' : String(id)); } catch { /* Storage is optional. */ }
  }

  // Full or unavailable servers are never skipped silently: the invitee is
  // told which and why, and chooses to continue with the others.
  agreeToSkip() {
    this.mutable();
    if (!this.invitation.accepting) throw new Error('No server on this invite is taking new members right now');
    this.skipAgreed = true;
  }

  // Rereads which servers take new members after the server reported a change;
  // the account details already entered are kept.
  async refreshServers() {
    this.mutable();
    const picked = (this.invitation.plans?.length ?? 0) > 1 && this.invitation.plan_id ? `?plan=${this.invitation.plan_id}` : '';
    const current = publicSnapshot(await publicRequest(this.token, picked));
    if (current.id !== this.invitation.id) throw new Error('The invitation changed. Reload the page.');
    this.invitation = { ...this.invitation, revision: current.revision, servers: current.servers, grants: current.grants, accepting: current.accepting, plans: current.plans, plan_id: current.plan_id };
    this.skipAgreed = false;
  }

  private hasPlex() {
    return this.openServers().some(server => server.provider === 'plex');
  }

  private hasTofa() {
    return this.openServers().some(server => server.provider === 'tofa');
  }

  private needsServerCredentials() {
    return this.openServers().some(server => server.provider !== 'plex' && server.provider !== 'tofa');
  }

  // Tofa's step asks for the email, so the login asks only where the email is
  // itself a login (Komga) or no step after it does.
  private loginAsksEmail() {
    return this.needsServerCredentials() && (!this.hasTofa() || this.emailIsLogin());
  }

  private emailIsLogin() {
    return this.openServers().some(server => server.provider === 'komga');
  }

  private tofaAddress() {
    return this.tofaEmail ?? (this.emailIsLogin() ? this.account?.email ?? '' : '');
  }

  private plexConfirmed() {
    return this.plex?.status === 'confirmed' && this.plex.account !== null;
  }

  // Starts the invitee's Plex sign-in; the returned Plex address is opened for
  // them to approve, then pollPlex() completes it.
  async startPlex(): Promise<string> {
    this.mutable();
    if (!this.hasPlex()) throw new Error('This invitation does not include a Plex server');
    const started = await publicRequest<{ authorization_url?: unknown }>(this.token, '/plex-authorizations', { invitation_revision: this.invitation.revision }, true);
    const proof = plexProof(started);
    if (typeof started.authorization_url !== 'string') throw new Error('Invalid Plex sign-in address');
    const url = new URL(started.authorization_url);
    if (url.protocol !== 'https:' || url.host !== 'app.plex.tv' || url.pathname !== '/auth' || url.username || url.password) throw new Error('Invalid Plex sign-in address');
    this.plex = proof;
    return url.href;
  }

  // Checks whether the invitee approved the sign-in in Plex; once Plex reports
  // the account, it is confirmed for this invitation.
  async pollPlex(): Promise<'pending' | 'confirmed'> {
    this.mutable();
    if (!this.plex) throw new Error('Start the Plex sign-in first');
    if (this.plexConfirmed()) return 'confirmed';
    let proof = plexProof(await publicRequest(this.token, `/plex-authorizations/${this.plex.id}/poll`, {}, true));
    if (proof.status === 'verified' && proof.account) {
      proof = plexProof(await publicRequest(this.token, `/plex-authorizations/${proof.id}/confirm`, { invitation_revision: this.invitation.revision, expected_account_id: proof.account.id }, true));
    }
    if (proof.id !== this.plex.id) throw new Error('Invalid Plex sign-in status');
    this.plex = proof;
    return this.plexConfirmed() ? 'confirmed' : 'pending';
  }

  private discordVerified() {
    return this.discord?.status === 'verified' && this.discord.user !== null && (!this.invitation.discord.requires_guild || this.discord.guild_verified === true);
  }

  private mutable() {
    if (this.frozen) throw new Error('An attempt has already been submitted. Check its result with the saved details.');
  }

  private checkAccount(account: DraftAccount) {
    if (this.needsServerCredentials() && !validUsername(account.username)) throw new Error('Enter a username of 1 to 255 characters');
    if (this.hasTofa() && this.emailIsLogin() && !validInviteEmail(account.email.trim())) throw new Error('Enter a valid email address');
    if (this.needsServerCredentials() && !validPassword(account.password)) throw new Error('The password must be 12 to 1024 characters');
    if (this.needsServerCredentials() && account.password !== account.confirm_password) throw new Error('Passwords do not match');
  }

  saveAccount(account: DraftAccount) {
    this.mutable();
    this.checkAccount(account);
    this.account = { ...account, username: account.username.trim(), email: account.email.trim() };
    // Changing shared choices invalidates prepared per-server details.
    this.credentials.clear();
  }

  saveTofaEmail(value: string) {
    this.mutable();
    const email = value.trim();
    if (!validInviteEmail(email)) throw new Error('Enter a valid email address');
    this.tofaEmail = email;
  }

  formFor(serverID: number): Credentials {
    const saved = this.credentials.get(serverID);
    if (saved) return { ...saved };
    const a = this.account;
    const password = a?.use_same_password ? a.password : '';
    const email = a?.use_same_email ? a.email : '';
    const username = this.invitation.servers.find(server => server.id === serverID)?.provider === 'komga' ? email : a?.use_same_username ? a.username : '';
    return { username, email, password, password_confirm: password };
  }

  saveServer(serverID: number, value: Credentials) {
    this.mutable();
    const server = this.openServers().find(s => s.id === serverID);
    if (!this.account || !server) throw new Error('Choose an invited server after setting up your account');
    const username = server.provider === 'komga' ? value.email.trim() : value.username.trim();
    const error = invitationCredentialError(server.provider, username, value.password);
    if (error) throw new Error(error);
    if (value.password !== value.password_confirm) throw new Error('Passwords do not match');
    this.credentials.set(serverID, { ...value, username, email: server.provider === 'komga' ? username : value.email });
  }

  view(): WizardState {
    const a = this.account;
    const plans = this.plans(), plan = this.plan(), unpicked = this.unpicked();
    // Until a plan is picked it isn't known which servers they join.
    const servers = (unpicked ? [] : this.openServers()).map(s => {
      const grant = this.invitation.grants.find(g => g.server_id === s.id)!;
      const credentials = this.formFor(s.id);
      // Plex access comes from the invitee's Plex sign-in, not a username/password.
      // Tofa sends its own invitation to the email they give in its step.
      const plex = s.provider === 'plex';
      const tofa = s.provider === 'tofa';
      return { id: s.id, name: s.name, service_type: s.provider.toUpperCase(), color: s.color, access_url: s.access_url,
        completed: plex ? this.plexConfirmed() : tofa ? validInviteEmail(this.tofaAddress()) : Boolean(a && !invitationCredentialError(s.provider, credentials.username, credentials.password)), all_libraries: grant.all_libraries,
        credentials: a && !plex && !tofa ? { username: credentials.username, email: ['kavita','audiobookshelf','romm'].includes(s.provider) ? '' : credentials.email } : null, libraries: grant.all_libraries ? s.libraries : s.libraries.filter(l => grant.library_ids.includes(l.id)),
        features: { allow_downloads: grant.allow_downloads, invite_to_plex_home: grant.invite_to_plex_home === true, allow_live_tv: false, allow_4k_transcode: grant.allow_4k_transcode !== false } };
    });
    const discordRequired = this.invitation.discord.required;
    const steps = [...(plans.length > 1 ? [{ id: 'plan', name: 'Plan', icon: 'credit-card', required: true, completed: !unpicked }] : []),
      ...(discordRequired ? [{ id: 'discord', name: 'Discord', icon: 'discord', required: true, completed: this.discordVerified() }] : []),
      ...(!unpicked && this.needsServerCredentials() ? [{ id: 'user_account', name: 'Server credentials', icon: 'user-plus', required: true, completed: Boolean(a) }] : []),
      // One Plex sign-in step covers the invitation's Plex server; every other
      // server has its own step, named after the server. Tofa's step asks where
      // its emailed invitation goes.
      ...(!unpicked && this.hasPlex() ? [{ id: 'plex', name: servers.find(s => s.service_type === 'PLEX')!.name, icon: 'plex', required: true, completed: this.plexConfirmed() }] : []),
      ...servers.filter(s => s.service_type !== 'PLEX').map(s => ({ id: `server_access_${s.id}`, name: s.name, icon: 'server', required: true, completed: s.completed, server_id: s.id, server_name: s.name, server_type: s.service_type, server_color: s.color })),
      ...(plan?.pay_first ? [{ id: 'pay', name: 'Pay', icon: 'credit-card', required: true, completed: false }] : [])];
    return {
      invite: { id: this.invitation.id, token: this.token, custom_path: null, expires_at: this.invitation.expires_at,
        max_uses: this.invitation.max_uses, current_uses: this.invitation.current_uses + this.invitation.reserved_uses,
        is_active: true, is_paused: !this.invitation.accepting, allow_downloads: this.invitation.grants.some(g => g.allow_downloads),
        invite_to_plex_home: this.invitation.grants.some(g => g.invite_to_plex_home === true), allow_live_tv: false, allow_4k_transcode: this.invitation.grants.every(g => g.allow_4k_transcode !== false), membership_duration_days: null, plan,
        require_discord_auth: discordRequired, require_discord_guild_membership: this.invitation.discord.requires_guild, server_count: servers.length,
        effective_server_count: servers.length, disabled_server_count: unpicked ? 0 : this.closedServers().length },
      plans: plans.map(p => ({ ...p, servers: p.servers.map(s => ({ ...s, color: this.invitation.servers.find(o => o.id === s.id)?.color })) })),
      steps, next_step_id: steps.find(s => !s.completed)?.id ?? null,
      plex: { has_plex_servers: !unpicked && this.hasPlex(), authenticated: this.plexConfirmed(), user: this.plexConfirmed() && this.plex?.account ? { username: this.plex.account.username } : null, conflict: null },
      discord: { oauth_enabled: discordRequired && this.invitation.discord.available, requires_auth: discordRequired, requires_guild: this.invitation.discord.requires_guild, adds_members: this.addsMember(),
        authenticated: this.discordVerified(), user: this.discordVerified() && this.discord?.user ? { id: this.discord.user.id, username: this.discord.user.username, avatar: this.discord.user.avatar } : null,
        invite_url: this.discord?.invite_url ?? this.invitation.discord.invite_url, guild_verified: this.discord?.guild_verified ?? null,
        guild_error: this.discord?.status === 'failed' ? discordMessages[this.discord.error_code ?? ''] ?? 'Discord sign-in failed. Try again.' : this.discord?.status === 'expired' ? 'Discord sign-in expired. Sign in again.' : null },
      account: { allowed: !unpicked && this.needsServerCredentials(), asks_email: this.loginAsksEmail(), completed: Boolean(a), data: a ? { username: a.username, email: a.email } : null,
        preferences: { use_same_username: a?.use_same_username ?? true, use_same_email: a?.use_same_email ?? true, use_same_password: a?.use_same_password ?? true } },
      tofa_email: this.tofaAddress(),
      servers,
      disabled_servers: (unpicked ? [] : this.closedServers()).map(s => ({ id: s.id, name: s.name, service_type: s.provider.toUpperCase(), is_active: s.status !== 'unavailable', service_enabled: true, effective_active: false, reason: s.status })),
      meta: { server_label: !unpicked && servers.length === 1 ? 'server' : 'servers', has_multiple_servers: servers.length > 1, service_sign_in: this.invitation.service_sign_in === true,
        needs_skip_choice: !unpicked && this.invitation.accepting && this.closedServers().length > 0 && !this.skipAgreed, skip_agreed: this.skipAgreed },
    };
  }

  // forget drops a sign-up that is over, so a reload starts again.
  forget() {
    try { this.storage?.setItem(storageKey(this.token), 'null'); } catch { /* Storage is optional. */ }
  }

  // The page at Stripe where they pay for the plan.
  async openPayment(): Promise<string> {
    const { url } = await publicRequest<{ url: unknown }>(this.token, '/payment', { request_id: this.requestID });
    if (typeof url !== 'string' || new URL(url).protocol !== 'https:') throw new Error('Stripe’s page couldn’t be opened');
    return url;
  }

  // Has MUM look for the payment, and says how far the sign-up is.
  async checkPayment(): Promise<RedemptionReceipt> {
    return this.readReceipt(await publicRequest<RedemptionReceipt>(this.token, '/payment/check', { request_id: this.requestID }));
  }

  // They don't want to pay after all: their place is given back.
  async cancelPayment() {
    await publicRequest(this.token, '/payment/cancel', { request_id: this.requestID });
    this.forget();
  }

  // How often they pay, once that was sent.
  get period() { return this.every; }

  // readReceipt checks how far a sign-up is against what was asked for.
  private readReceipt(receipt: RedemptionReceipt): RedemptionReceipt {
    if (receipt && typeof receipt === 'object' && ('plex_progress' in receipt || Array.isArray(receipt.steps) && receipt.steps.some(step => step && typeof step === 'object' && 'plex' in step))) {
      if (!this.hasPlex() || !Array.isArray(receipt.steps) || receipt.steps.some(step => 'plex' in step && !this.openServers().some(server => server.id === step.server_id && server.provider === 'plex'))) throw new Error('Plex receipts require the dedicated pending flow; invalid server scope.');
      const progress = (receipt as RedemptionReceipt & { plex_progress?: { phase?: string; requires_review?: boolean } }).plex_progress;
      if (receipt.status === 'completed' && (!progress || progress.phase !== 'completed' || progress.requires_review !== false || receipt.steps.some(step => {
        if (!this.openServers().some(server => server.id === step.server_id && server.provider === 'plex')) return false;
        const plex = (step as typeof step & { plex?: { state?: string; completion_recorded?: boolean } }).plex;
        return !plex || plex.state !== 'access_observed' || plex.completion_recorded !== true;
      }))) throw new Error('Invalid Plex completion receipt');
    }
    if (!receipt || typeof receipt.id !== 'string' || !['awaiting_payment', 'running', 'completed', 'failed', 'cancelled'].includes(receipt.status) || typeof receipt.requires_review !== 'boolean' || !Array.isArray(receipt.steps) ||
        receipt.steps.length !== this.openServers().length || new Set(receipt.steps.map(s => s.server_id)).size !== receipt.steps.length ||
        receipt.steps.some(s => !this.openServers().some(server => server.id === s.server_id)) || receipt.status === 'failed' && !receipt.requires_review || receipt.status === 'cancelled' && receipt.requires_review ||
        !Array.isArray(receipt.skipped_servers ?? []) || (receipt.skipped_servers ?? []).map(s => s.server_id).sort((x, y) => x - y).join() !== this.closedServers().map(s => s.id).sort((x, y) => x - y).join() ||
        receipt.status === 'completed' && (receipt.requires_review || receipt.steps.some(s => s.status !== 'completed'))) throw new Error('Invalid provisioning receipt; keep this tab open and check again');
    this.awaitingPayment = receipt.status === 'awaiting_payment';
    return receipt;
  }

  redeem(every?: PlanPrice['every']): Promise<RedemptionReceipt> {
    if (this.pending) return this.pending;
    if (!this.frozen && !this.uncertain) {
      if (this.view().steps.some(s => s.required && !s.completed && s.id !== 'pay')) return Promise.reject(new Error('Complete every server and required step first'));
      if (!this.invitation.accepting || this.closedServers().length > 0 && !this.skipAgreed) return Promise.reject(new Error('Choose whether to continue without the servers that are full or unavailable'));
      const skipped = this.closedServers().map(s => s.id);
      const plan = this.plan();
      this.every = plan?.pay_first ? every : undefined;
      this.frozen = { ...(this.visitorID ? { visitor_id: this.visitorID } : {}), invitation_revision: this.invitation.revision, request_id: this.requestID, username: this.account?.username ?? '', password: this.account?.password ?? '', email: this.hasTofa() ? this.tofaAddress() : this.account?.email ?? '',
        server_credentials: this.openServers().filter(s => s.provider !== 'plex' && s.provider !== 'tofa').map(s => { const c = this.formFor(s.id); return { server_id: s.id, username: c.username, password: c.password }; }),
        ...(skipped.length ? { skipped_server_ids: skipped } : {}),
        ...(this.invitation.discord.required && this.discord ? { discord_authorization_id: this.discord.authorization_id } : {}),
        ...(this.hasPlex() && this.plex ? { plex_authorization_id: this.plex.id } : {}),
        ...(plan ? { plan_id: plan.id } : {}), ...(this.every ? { every: this.every } : {}) };
      try { this.storage?.setItem(storageKey(this.token), JSON.stringify({ version: 1, requestID: this.requestID, invitation: publicSnapshot(this.invitation), ...(this.every ? { every: this.every } : {}) } satisfies SavedAttempt)); } catch { /* In-tab recovery can still use the reference. */ }
    }
    // Discord and Plex sign-ins are bound to this browser by HttpOnly cookies.
    const request = this.uncertain ? { request_id: this.requestID, recover: true } : this.frozen;
    this.pending = publicRequest<RedemptionReceipt>(this.token, '/redeem', request, this.invitation.discord.required || this.hasPlex()).then(receipt => {
      this.readReceipt(receipt);
      this.uncertain=true;
      return receipt;
    }).catch(error => {
      const rejected=error as {status?:number;code?:string};
      const notReserved = rejected.status===400 && ['INVALID_EMAIL','INVALID_REDEMPTION','INVALID_PLAN_CHOICE','INVALID_CREDENTIALS','INVALID_REVISION','INVALID_BODY','INVALID_KAVITA_CREDENTIALS','INVALID_AUDIOBOOKSHELF_CREDENTIALS','INVALID_KOMGA_CREDENTIALS','DISCORD_AUTH_REQUIRED','DISCORD_ACCOUNT_IN_USE','PLEX_AUTH_REQUIRED'].includes(rejected.code ?? '') || rejected.status===409 && ['PLEX_ACCOUNT_IN_USE','PLAN_FULL','USERNAME_UNAVAILABLE','SERVERS_CHANGED'].includes(rejected.code ?? '');
      if (!this.uncertain && notReserved) {
        this.frozen=undefined;
        try { this.storage?.setItem(storageKey(this.token),'null'); } catch { /* Storage is optional. */ }
      } else { this.uncertain=true; }
      throw error;
    }).finally(() => { this.pending = undefined; });
    return this.pending;
  }
}
