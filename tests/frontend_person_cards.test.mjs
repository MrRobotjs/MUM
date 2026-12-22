import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// One card (and one table row) per person, with their servers inside.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('a person shows their servers as one stack that opens the servers panel', () => {
  const card = source('components/users/UserCard.tsx');
  assert.match(card, /\{personServers\.length > 0 && \(\s*<div>[\s\S]{0,400}?<ServerStack servers=\{personServers\} more=\{moreServers\}/, 'one server gets the stack too');
  assert.doesNotMatch(card, /PersonServerChips|isMobile/, 'the same stack on every screen size');
  assert.doesNotMatch(source('components/users/PersonServers.tsx'), /PersonServerChips|PersonLibraries/);
  // Libraries and badges live on the server cards the stack opens, keeping a person's card short.
  assert.doesNotMatch(card, /PersonLibraries|singleServer/);
  assert.match(card, /\{isService && settings\.show_libraries_section && \(/);
  assert.match(card, /\{isService && settings\.show_roles_section && \(user\.badges \?\? \[\]\)\.length > 0 && \(/);
  // A person's card keeps MUM's gradient; server accounts keep their service's.
  assert.match(card, /const serviceType = user\.service_type\?\.toLowerCase\(\);/);
  assert.match(card, /if \(!isService\) \{\s*return 'bg-linear-to-br from-surface to-primary\/20';/);
  assert.match(card, /case 'plex':\s*return 'bg-linear-to-br from-surface to-plex\/20';/);
  assert.match(card, />MUM account<\/Badge>/);
  assert.doesNotMatch(card, /Linked Services|Local User/);
  // The panel sits outside the card so its clicks never select or open the card.
  assert.ok(card.indexOf('<PersonServersPanel') > card.indexOf('</Card>'));
});

test('the servers panel slides up on a phone', () => {
  const pieces = source('components/users/PersonServers.tsx');
  assert.match(pieces, /<ResponsiveDialog[\s\S]*sheetSide="bottom"/);
  assert.match(pieces, /aria-label=\{label\}\s*aria-expanded=\{expanded\}\s*className="inline-flex min-h-11/);
  // Stack circles are tinted and outlined like badges, not solid fills.
  assert.match(pieces, /badgeTintVariables\(getServicePalette\(server\.service_type\)\.avatar\)/);
  assert.match(source('components/common/Badge.tsx'), /\.\.\.badgeTintVariables\(color, hexColor\)/);
  // "All Libraries" sits in a row like the folder badges, so it never stretches across the grid.
  assert.match(pieces, /<div className="flex flex-wrap items-center gap-1\.5">\s*<Badge color=\{color\} icon=\{faLayerGroup\}/);
  // All libraries opens to the library names, like a server account's card.
  assert.match(pieces, /aria-expanded=\{open\}[\s\S]{0,160}?<Badge color=\{color\} hover=\{false\}>\{open \? '-' : '\+'\}\{server\.libraries\.length\}/);
});

test('now playing names the person\'s server they are watching on', async () => {
  const {userNowPlaying} = await loadFrontend("export * from './src/lib/userNowPlaying'");
  const page = {servers: [{server_id: '2', freshness: 'fresh', provider: 'jellyfin'}], items: [{server_id: '2', service_uuid: 'sa', owner_uuid: 'person', ended_observation_at: null, title: 'Film', parent_title: null, position_ticks: null, duration_ticks: null, state: 'playing'}]};
  const result = userNowPlaying(page, [{uuid: 'person', servers: [{server_id: 2, server_nickname: 'Media Box'}]}]);
  assert.equal(result.get('person').serverName, 'Media Box');
});

test('the table has one row per person with a Servers column and open rows', () => {
  const table = source('components/users/UsersTable.tsx');
  assert.match(table, /\{ id: 'servers', header: 'Servers'/);
  assert.match(table, /<ServerStack servers=\{user\.servers\}/);
  assert.doesNotMatch(table, /Linked Services|id: 'linked'/);
  assert.match(table, /\{count\} \{count === 1 \? 'library' : 'libraries'\} · \{servers\.length\} servers/);
  assert.match(table, /personSummary\(user\.servers\)\.earliestJoin/);
  assert.match(table, /aria-expanded=\{expandedPeople\.has\(user\.uuid\)\}/);
  assert.match(table, /expandedPeople\.has\(row\.original\.uuid\) && \(row\.original\.servers \?\? \[\]\)\.map/);
  const page = source('pages/UsersListPage.tsx');
  assert.match(page, /\{ key: 'servers', label: 'Servers' \}/);
  assert.match(page, /<SelectItem value="local">MUM accounts<\/SelectItem>/);
  assert.match(page, /<SelectItem value="service">Server accounts not linked<\/SelectItem>/);
});

test('bulk edits act on each account a ticked person stands for, with no tick list', () => {
  const page = source('pages/UsersListPage.tsx');
  assert.match(page, /expandPersonSelection\(users, editUserIds\)/);
  assert.match(page, /selectedUserIds=\{editSelection\.ids\}/);
  const modal = source('components/users/EditUsersModal.tsx');
  assert.doesNotMatch(modal, /excluded|accountsList|ticked/);
  // Server access reaches the servers left on; Delete asks what to delete.
  assert.match(modal, /<ServerChip key=\{server\.id\}/);
  assert.match(modal, /'MUM accounts and their server accounts'/);
  assert.match(modal, /'Server accounts only'/);
  // Every server account belongs to a MUM account, so a MUM account is never
  // deleted on its own while it has server accounts; deleting someone's last
  // server account asks about their MUM account instead.
  assert.doesNotMatch(modal, /'MUM accounts only'/);
  assert.match(modal, /peopleLosingLastServerAccount\(/);
  assert.match(modal, /<LastServerAccountChoice people=\{losingAccess\}/);
  const choice = source('components/users/LastServerAccountChoice.tsx');
  assert.match(choice, /'Keep their MUM accounts'/);
  assert.match(choice, /'Delete their MUM accounts too'/);
});

test('the users search is kept in the address so a refresh keeps it', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'users',\s*component: UsersListPage,[\s\S]*?validateSearch: \(search\): \{ search\?: string; badge\?: string; server\?: string \}/);
  const page = source('pages/UsersListPage.tsx');
  assert.match(page, /useState\(urlSearch\)/);
  assert.match(page, /search: search \|\| undefined \}\), replace: true/);
  // Only the search box: filters and sort stay out of the address (a badge
  // link's filters are read once and cleared).
  assert.doesNotMatch(page, /search: \(prev\) => \(\{ \.\.\.prev, (sort|role|badge|serverId|server): (?!undefined)/);
});

test('stack circles size service icons that carry their own size', () => {
  assert.match(source('components/users/PersonServers.tsx'), /<ServerIcon serviceType=\{server\.service_type\} className="size-full text-\[11px\]" iconClassName="size-3" \/>/);
  assert.match(source('components/users/ServerIcon.tsx'), /<ServiceIcon serviceType=\{serviceType\} className=\{iconClassName\} \/>/);
});

// Edit Users and its review show each server in the same tinted, bordered
// circle as the user cards' server stack, in the server's own colour.
test('edit and review server cards use the stack\'s server circle', () => {
  const card = source('components/users/ServerAccessCard.tsx');
  assert.match(card, /<ServerIcon serviceType=\{serviceType\} className="size-8 text-sm" iconClassName="size-4" \/>/);
  assert.doesNotMatch(card, /border-primary/);
  assert.match(source('components/users/EditReviewCard.tsx'), /<ServerAccessCard style=\{styleOf\?\.\(server\)\}/);
  const dialog = source('components/users/EditUsersModal.tsx');
  assert.equal((dialog.match(/styleOf=\{reviewServerStyle\}/g) ?? []).length, 2);
});

test('the servers panel shows each server account as a full user card', () => {
  const pieces = source('components/users/PersonServers.tsx');
  assert.match(pieces, /useUsersPaginated\(\{ linkedTo: person, pageSize: 50 \}\)/);
  assert.match(pieces, /<UserCard key=\{user\.uuid\} user=\{user\}/);
  assert.match(pieces, /<PersonServerCards person=\{person\} servers=\{servers\} onChanged=\{onChanged\} \/>/);
  assert.match(source('hooks/useUsersPaginated.ts'), /params\.set\('linked_to', filters\.linkedTo\)/);
});

test('review folds a change\'s accounts by MUM accounts and by server', () => {
  const card = source('components/users/EditReviewCard.tsx');
  assert.match(card, /label: person\.mum \? 'MUM accounts' : person\.serverId !== null \? person\.serverName : 'Accounts'/);
  assert.match(card, /<ServerBadge server=\{\{ service_type: group\.serviceType, server_id: group\.serverId \}\} label=\{group\.label\} \/>/);
  const chips = source('components/users/AccountChips.tsx');
  assert.match(chips, /avatar_url: account\.mum \? null : account\.avatarUrl/, 'MUM accounts never borrow a picture');
  assert.match(chips, /\+\{accounts\.length - limit\} more/);
  assert.match(card, /accounts=\{\[\]\}/, 'the review lists accounts under Who, not again in the header');
  const serverCard = source('components/users/ServerAccessCard.tsx');
  assert.match(serverCard, /<AccountStack accounts=\{accounts\}/, 'edit-page cards stack the accounts in the header');
  assert.match(chips, /const shown = accounts\.slice\(0, 3\);[\s\S]*?\+\{accounts\.length - shown\.length\}/, 'three pictures, then a +N circle');
  assert.match(chips, /index === 2 \? 'hidden sm:flex' : 'flex'[\s\S]*?sm:hidden">\+\{accounts\.length - 2\}/, 'a phone shows two pictures and counts the rest');
  assert.match(card, /accountCount > 1 \? <span[^>]*>\{accountCount\} accounts<\/span> : null/, 'the review keeps the total in the header');
  assert.match(source('components/users/EditUsersModal.tsx'), /const reviewBody = review && <div className="h-full min-h-0 [^"]*overflow-y-auto/, 'the review scrolls inside the dialog');
  assert.match(source('components/users/EditUsersModal.tsx'), /<span>Unsupported servers:<\/span>[\s\S]*?<ServerBadge key=\{server\.serverId\}/);
  assert.match(source('components/users/EditUsersModal.tsx'), /aria-label="Find an account"/);
});

test('the table shows libraries in their server colour, and open rows like the cards', () => {
  const table = source('components/users/UsersTable.tsx');
  assert.doesNotMatch(table, /All libraries on|color="bg-blue-500"/);
  assert.match(table, /<ServerLibraries server=\{\{ service_type: user\.service_type \?\? '', server_id: user\.server_id/);
  assert.match(table, /<UserAvatar user=\{\{ avatar_url: server\.avatar_url/);
  assert.match(table, /<ServerBadge server=\{server\} label=\{server\.server_nickname\} \/>/);
  assert.match(table, /<ServerLibraries server=\{server\} max=\{3\} \/>/);
  assert.match(source('components/users/PersonServers.tsx'), /export const ServerLibraries = [\s\S]*?style=\{colorFor\(server\)\}/);
});

test('the users table puts Servers after User, drops Type and lines opened rows up with the columns', () => {
  const table = source('components/users/UsersTable.tsx');
  assert.ok(table.indexOf("{ id: 'servers', header: 'Servers'") > table.indexOf("{ id: 'name', header: 'User'"));
  assert.ok(table.indexOf("{ id: 'servers', header: 'Servers'") < table.indexOf("{ id: 'email', header: 'Email'"));
  assert.doesNotMatch(table, /id: 'type'|type: boolean/);
  assert.match(table, /\{visibleColumns\.map\(column => <TableCell key=\{column\.id\} className=\{column\.columnDef\.meta\?\.cellClassName\}>\{children\[column\.id as UserColumnId\]\?\.\(server\)\}<\/TableCell>\)\}/);
  assert.doesNotMatch(table, /colSpan=\{visibleColumns\.length \|\| 1\}>\s*<div className="flex flex-wrap items-center gap-x-6/);
  const page = source('pages/UsersListPage.tsx');
  assert.doesNotMatch(page, /key: 'type'|\btype: true/);
});

test('the sidebar counts people, like the Users page header', () => {
  const hook = source('hooks/useUserTotal.ts');
  assert.match(hook, /serverId \? `&server_id=\$\{serverId\}&user_type=service` : '&people=true'/);
});

test('a server account links to its MUM profile even when that profile has no username', () => {
  const card = source('components/users/UserCard.tsx');
  assert.match(card, /const linkedOwner = isService && user\.linked_local_user\?\.uuid \? user\.linked_local_user : null;/);
  assert.match(card, /const linkedOwnerName = linkedOwner \? linkedOwner\.username \|\| linkedOwner\.display_name \|\| 'MUM account' : '';/);
  assert.match(card, /title=\{`Open \$\{linkedOwnerName\}'s MUM profile`\}>\s*<Badge color="bg-primary" icon=\{faUser\} maxLabelWidth="120px" hover="fill">\{linkedOwnerName\}<\/Badge>/);
});
