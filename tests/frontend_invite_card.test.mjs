import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';

// Invite cards keep a box per server for one or two servers; more fold into
// the user cards' server stack, which opens the boxes inside the card.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('invite cards bunch more than two servers into the server stack', () => {
  const card = source('components/invites/InviteCard.tsx');
  assert.match(card, /const BUNCH_AFTER = 2;/);
  assert.match(card, /const bunched = sortedServers\.length > BUNCH_AFTER;/);
  assert.match(card, /import \{ ServerStack \} from '@\/components\/users\/PersonServers';/);
  assert.match(card, /<ServerStack[\s\S]{0,300}?expanded=\{showAll\}[\s\S]{0,120}?onOpen=\{\(\) => setShowAll\(\(value\) => !value\)\}/);
  assert.match(card, /\{showAll && serverBoxes\}/);
  assert.match(card, /\) : \(\s*serverBoxes\s*\)\}/, 'one or two servers keep their boxes');
  assert.doesNotMatch(card, /librarySummary|libraryCount/, 'the stack shows no library count');
  assert.match(card, /\{unavailableServers > 0 \? <span className="text-xs text-amber-600">\{unavailableServers\} unavailable<\/span> : null\}/);
});

test('the invites page shows at most three cards a row', () => {
  const page = source('pages/InvitesPage.tsx');
  assert.match(page, /<div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6">/);
  assert.doesNotMatch(page, /xl:grid-cols-4 gap-6/);
});

test('the server stack can open servers in place with a chevron', () => {
  const pieces = source('components/users/PersonServers.tsx');
  assert.match(pieces, /type StackServer = Pick<PersonServer, 'uuid' \| 'server_id' \| 'server_nickname' \| 'service_type'>;/);
  assert.match(pieces, /aria-expanded=\{expanded\}/);
  assert.match(pieces, /\{expanded !== undefined && <FontAwesomeIcon icon=\{faChevronDown\} className=\{cn\('size-3 transition-transform', expanded && 'rotate-180'\)\} \/>\}/);
});

test('invite card details use the user cards labelled rows', () => {
  const card = source('components/invites/InviteCard.tsx');
  assert.match(card, /<DetailRow icon=\{faCalendarPlus\} iconClassName="text-blue-400" label="Created:"/);
  assert.match(card, /icon=\{faClock\}\s*iconClassName=\{expired \? 'text-destructive' : invite\.expires_at \? 'text-amber-500' : 'text-blue-400'\}\s*label="Expiration:"/);
  assert.match(card, /<DetailRow icon=\{faUsers\} iconClassName=\{maxed \? 'text-amber-500' : 'text-blue-400'\} label="Uses:"/);
  assert.doesNotMatch(card, /rounded-full w-fit/, 'uses is no longer a pill');
  assert.doesNotMatch(card, /Never expires/);
  const user = source('components/users/UserCard.tsx');
  for (const label of ['Email:', 'Added:', 'Expires:', 'Joined:', 'Signed in:', 'Seen:']) assert.match(user, new RegExp(`label="${label}"`), label);
  assert.doesNotMatch(user, /uppercase tracking-wider shrink-0">/, 'one shared row');
});
