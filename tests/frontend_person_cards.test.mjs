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
  assert.doesNotMatch(card, />MUM account<\/Badge>/, 'every card on People is a MUM account');
  assert.doesNotMatch(card, /Linked Services|Local User/);
  // The panel sits outside the card so its clicks never select or open the card.
  assert.ok(card.indexOf('<PersonServersPanel') > card.indexOf('</Card>'));
});

test('the servers panel slides up on a phone', () => {
  const pieces = source('components/users/PersonServers.tsx');
  assert.match(pieces, /<ResponsiveDialog[\s\S]*sheetSide="bottom"/);
  // The panel is about one person, so its cards don't repeat who they are or their other accounts.
  assert.match(pieces, /<UserCard key=\{user\.uuid\} user=\{user\} showPerson=\{false\} showMumSignIn=\{false\}/);
  assert.match(pieces, /aria-label=\{label\}\s*aria-expanded=\{expanded\}\s*className="inline-flex min-h-11/);
  // Stack circles are tinted and outlined like badges, not solid fills.
  assert.match(pieces, /badgeTintVariables\(getServicePalette\(server\.service_type\)\.avatar\)/);
  assert.match(source('components/common/Badge.tsx'), /\.\.\.badgeTintVariables\(color, hexColor\)/);
});

test('now playing names the person\'s server they are watching on', async () => {
  const {userNowPlaying} = await loadFrontend("export * from './src/lib/userNowPlaying'");
  const page = {servers: [{server_id: '2', freshness: 'fresh', provider: 'jellyfin'}], items: [{server_id: '2', service_uuid: 'sa', owner_uuid: 'person', ended_observation_at: null, title: 'Film', parent_title: null, position_ticks: null, duration_ticks: null, state: 'playing'}]};
  const result = userNowPlaying(page, [{uuid: 'person', servers: [{server_id: 2, server_nickname: 'Media Box'}]}]);
  assert.equal(result.get('person').serverName, 'Media Box');
});

test('the table has one row per person that opens to a line for each server account', () => {
  const table = source('components/users/PeopleTable.tsx');
  assert.match(table, /<ServerStack servers=\{person\.servers\}/);
  assert.match(table, /openPeople\.has\(row\.original\.uuid\) && \(row\.original\.servers \?\? \[\]\)\.map/);
  assert.match(table, /\{shown\.map\(\(column\) => <TableCell key=\{column\.id\} className=\{column\.className\}>\{column\.account\?\.\(server\)\}<\/TableCell>\)\}/, 'in the same columns');
  // A person's roles are MUM's; what a server says about an account is on that account's line.
  assert.match(table, /person\.roles\.map\(\(role\) => <RoleBadge/);
  assert.match(table, /server\.badges\.map\(\(badge\) => <ServiceBadge/);
  assert.doesNotMatch(table, /person\.badges/);
  // Roles and Added give way first where there is less room.
  assert.match(table, /const wideOnly = 'hidden @min-\[70rem\]:table-cell'/);
  assert.match(table, /header: 'MUM sign-in', className: mediumOnly/);
  assert.match(table, /<div className="@container /);
  assert.equal((table.match(/className: (`\$\{)?wideOnly/g) ?? []).length, 2);
});

test('People lists MUM accounts only, and shows them as a grid or a table like Issues', () => {
  const page = source('pages/PeoplePage.tsx');
  assert.match(page, /userType: 'mum'/);
  assert.match(page, /useListView\('mum\.people\.view'\)/, 'the choice is remembered');
  assert.doesNotMatch(page, /isMobile/, 'a phone can switch too');
  assert.match(page, /viewButtons\('sm:hidden'\)[\s\S]*viewButtons\('ml-auto hidden sm:inline-flex'\)/);
  assert.match(page, /<ViewButtons label="People view"/);
  assert.match(source('pages/IssuesPage.tsx'), /<ViewButtons label="Issue view"/);
  // Syncing and purging belong to each server's page.
  assert.doesNotMatch(page, /Purge|syncServerUsers|syncAllUsers|useSyncStatus/);
  const server = source('components/servers/ServerUsersCard.tsx');
  assert.match(server, /Sync users/); assert.match(server, /<PurgeUsersModal server=/);
});

test('bulk edits act on each account a ticked person stands for, with no tick list', () => {
  const page = source('pages/PeoplePage.tsx');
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

test('the people search is kept in the address so a refresh keeps it', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/people', component: PeoplePage, validateSearch: peopleSearch/);
  // The address people's pages are under leads there with the same search.
  assert.match(router, /path: 'users',\s*validateSearch: peopleSearch,\s*beforeLoad: \(\{ search \}\) => \{ throw redirect\(\{ to: appPaths\.people, search, replace: true \}\) \}/);
  const page = source('pages/PeoplePage.tsx');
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

test('an opened person shows each server account with its picture and its server in its colour', () => {
  const table = source('components/users/PeopleTable.tsx');
  assert.match(table, /<UserAvatar user=\{\{ avatar_url: server\.avatar_url/);
  assert.match(table, /<ServerBadge server=\{server\} label=\{server\.server_nickname\} \/>/);
});

test('the sidebar counts each server\'s accounts', () => {
  assert.match(source('hooks/useUserTotal.ts'), /&server_id=\$\{serverId\}&user_type=service`/);
});

test('a server account links to its MUM profile even when that profile has no username', () => {
  const card = source('components/users/UserCard.tsx');
  assert.match(card, /const linkedOwner = isService && user\.linked_local_user\?\.uuid \? user\.linked_local_user : null;/);
  assert.match(card, /const linkedOwnerName = linkedOwner \? linkedOwner\.username \|\| linkedOwner\.display_name \|\| 'MUM account' : '';/);
  assert.match(card, /title=\{`Open \$\{linkedOwnerName\}'s MUM profile`\}>\s*<Badge color="bg-primary" icon=\{faUser\} maxLabelWidth="120px" hover="fill">\{linkedOwnerName\}<\/Badge>/);
});

test('the clear button takes the search button\'s place on Issues', () => {
  const page = source('pages/IssuesPage.tsx');
  assert.match(page, /\{draft \|\| search\s*\? <Button key="clear" type="button"[^\n]*aria-label="Clear issue search"[^\n]*\s*: <Button key="search" type="submit"/);
  assert.match(page, /enterKeyHint="search"/, 'Enter runs the search');
});
