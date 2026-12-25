import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// One ranked role list for everyone; Administrator needs a MUM password.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');
const role = (extra = {}) => ({id: 'mods', name: 'Mods', color: '#123abc', icon: null, badge_style: 'default', description: null, administrator: true, ...extra});

test('account roles are checked before use', async () => {
  const {parseAccountRoles} = await loadFrontend("export * from './src/lib/accountRoles'");
  assert.deepEqual(parseAccountRoles(undefined), []);
  const [parsed] = parseAccountRoles([role()]);
  assert.equal(parsed.administrator, true);
  for (const bad of [[role({id: 'bad id'})], [role({administrator: 'yes'})], [role({badge_style: 'glow'})], [role({name: ''})], {}])
    assert.throws(() => parseAccountRoles(bad), /Unexpected roles/);
});

test('Settings has one Roles page and no separate user or admin role pages', () => {
  const nav = source('components/layout/NavSettings.tsx');
  assert.equal(nav.split("url: '/admin/settings/roles'").length, 2);
  assert.doesNotMatch(nav, /user-roles|admin-roles/);
  const users = nav.slice(nav.indexOf("title: 'Users'"), nav.indexOf("title: 'Media Servers'"));
  assert.match(users, /title: 'Roles',\s*url: '\/admin\/settings\/roles'/, 'Roles is in the Users section');
  assert.doesNotMatch(users, /permission: 'view_users',\s*items/, 'the section shows whenever one of its pages may be opened');
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/roles', component: RolesPage/);
  assert.doesNotMatch(router, /user-roles|admin-roles/);
});

test('someone waiting for admin access is asked to set a password', () => {
  const banner = source('components/layout/AdminAccessWaitingBanner.tsx');
  assert.match(banner, /if \(!user\?\.admin_access_waiting\) return null/);
  assert.match(banner, /Admin access starts when you set a password/);
  assert.match(banner, /to="\/account"/);
  assert.match(source('components/layout/EnhancedAppLayout.tsx'), /<AdminAccessWaitingBanner \/>/);
});

test('the Administrator permission says it needs a MUM password', () => {
  assert.match(source('components/roles/RolePermissionFields.tsx'), /Needs a MUM password/);
});

test('Create Role is a page with Display and Permissions tabs', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/roles\/new', component: RoleCreatePage/);
  const roles = source('pages/RolesPage.tsx');
  assert.match(roles, /navigate\(\{ to: '\/admin\/settings\/roles\/new' \}\)/);
  assert.doesNotMatch(roles, /ResponsiveDialog/);
  const page = source('pages/RoleCreatePage.tsx');
  assert.match(page, /<TabsTrigger value="display">/);
  assert.match(page, /<TabsTrigger value="permissions">/);
  // The create page and the edit tabs share the same controls.
  assert.match(page, /<RoleLookFields /);
  assert.match(page, /<RolePermissionFields /);
  assert.match(source('components/roles/RoleDisplayTab.tsx'), /<RoleLookForm/);
  assert.match(source('components/roles/RolePermissionsTab.tsx'), /<RolePermissionFields /);
  // Once created, leaving for the new role's Members tab isn't held by the save bar.
  assert.match(page, /const dirty = createdId === null && /);
  assert.match(page, /edit\?tab=members/);
});

test('the owner is told when someone\'s admin access starts', async () => {
  const lib = source('lib/notifications.ts');
  assert.match(lib, /NOTIFICATION_TYPES=\[[^\]]*'ADMIN_ACCESS_STARTED'/);
  assert.match(lib, /!NOTIFICATION_TYPES\.includes\(n\.notification_type\)/);
});

test('@everyone offers every permission a role can get except Administrator', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const e = await loadFrontend("export * from './src/lib/everyonePermissions'");
  assert.ok(p.REQUEST_PERMISSIONS.some((x) => x.id === 'request_for_others' && x.label === 'Request for Others'));
  assert.equal(p.ROLE_ONLY_PERMISSIONS, undefined);
  const all = [...p.MEMBER_PERMISSION_IDS];
  assert.deepEqual(e.parseEveryonePermissions({permission_ids: all, snapshot_revision: 3}).permission_ids, [...all].sort());
  assert.throws(() => e.parseEveryonePermissions({permission_ids: ['admin'], snapshot_revision: 3}));
  assert.doesNotMatch(source('components/roles/RolePermissionFields.tsx'), /ROLE_ONLY/);
});

test('the role editor knows every permission the server implements', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const go = readFileSync(new URL('../server/permissions.go', import.meta.url), 'utf8');
  const list = go.slice(go.indexOf('var permissionCatalogue'), go.indexOf('\n}', go.indexOf('var permissionCatalogue')));
  const server = [...list.matchAll(/\{ID: "([a-z0-9_]+)", Name: "([a-z0-9_]+)"/g)].map(([, id, name]) => ({id, name}));
  assert.ok(server.length > 0);
  // A permission the server calls implemented but the editor doesn't know makes the whole list unreadable.
  assert.deepEqual([...p.ROLE_PERMISSIONS].map((x) => ({...x})), server);
  const listed = new Set(p.MEMBER_PERMISSION_IDS);
  for (const {id} of server) if (id !== 'admin') assert.ok(listed.has(id), `${id} has no switch in the role editor`);
});

test('@everyone is the last row and saves only its Request and Issues permissions', () => {
  const roles = source('pages/RolesPage.tsx');
  // Highest first, so @everyone at the bottom sits below every role.
  assert.match(roles, /sort\(\(a, b\) => b\.position - a\.position\)/);
  assert.match(roles, /roleOrderPositions\(sortedRoles,moved\.map\(role=>role\.id\)\.reverse\(\)\)/);
  assert.ok(roles.indexOf('<EveryoneRow ') > roles.indexOf('</DragDropProvider>'));
  assert.match(source('router/AppRouter.tsx'), /path: 'settings\/roles\/everyone', component: RoleEveryonePage/);
  const page = source('pages/RoleEveryonePage.tsx');
  assert.match(page, /showAdministrator=\{false\}/);
  // No look or member tabs; Request and Issues save through the page's save bar, Administrator never shows.
  assert.doesNotMatch(page, /value="display"|value="members"/);
  assert.match(page, /<UnsavedChangesBar /);
  assert.match(page, /onMemberPermissionsChange=\{saved \? setForm : undefined\}/);
  assert.match(source('components/roles/RolePermissionFields.tsx'), /\{showAdministrator && /);
});

test('Manage Requests leads the Request card with its children indented under it', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const ids = p.REQUEST_PERMISSIONS.map(x => x.id);
  assert.deepEqual(ids, ['manage_requests', 'view_requests', 'review_requests', 'delete_requests', 'remove_requested_media', 'advanced_requests', 'auto_approve_movies', 'auto_approve_series', 'auto_approve_music', 'auto_approve_4k_movies', 'auto_approve_4k_series',
    'request_movies', 'request_series', 'request_music', 'request_4k_movies', 'request_4k_series', 'request_for_others']);
  assert.equal(p.REQUEST_PERMISSIONS[0].label, 'Manage Requests');
  assert.equal(p.REQUEST_PERMISSIONS[1].label, 'View Requests');
  assert.equal(p.REQUEST_PERMISSIONS[5].label, 'Advanced Requests');
  // Every child of Manage Requests says so, and only they do.
  for (const x of p.REQUEST_PERMISSIONS) assert.equal(x.parent !== undefined, p.PERMISSION_INCLUDES.manage_requests.includes(x.id), x.id);
  assert.deepEqual([...p.PERMISSION_INCLUDES.manage_requests], ['view_requests', 'review_requests', 'delete_requests', 'remove_requested_media', 'advanced_requests', 'auto_approve_movies', 'auto_approve_series', 'auto_approve_music', 'auto_approve_4k_movies', 'auto_approve_4k_series']);
  assert.ok(!p.MEMBER_PERMISSION_GROUPS.some(g => g.key === 'autoApprove'), 'Auto-Approve is no longer its own card');
  assert.equal(p.includedBy(['manage_requests'], 'view_requests'), 'Manage Requests');
  assert.equal(p.includedBy(['manage_requests'], 'request_movies'), undefined);
  assert.equal(p.includedBy([], 'advanced_requests'), undefined);
  const fields = source('components/roles/RolePermissionFields.tsx');
  // Included switches show on and locked. The password note and the @everyone warning are said once.
  assert.match(fields, /includedBy\(memberPermissions, permission\.id\)/);
  assert.equal(fields.match(/work only for members who have a MUM password/g).length, 1);
  assert.equal(fields.match(/gives it to every account that has one/g).length, 1);
  assert.match(fields, /PASSWORD_PERMISSION_IDS\.includes\(permission\.id\) && <PasswordLock /);
  assert.equal(p.REQUEST_PERMISSIONS.find(x => x.id === 'remove_requested_media').parent, 'delete_requests');
  assert.equal(p.includedBy(['delete_requests'], 'remove_requested_media'), undefined);
  assert.equal(p.includedBy(['delete_requests'], 'view_requests'), 'Delete Requests');
  assert.equal(p.includedBy(['review_requests'], 'view_requests'), 'Review Requests');
  assert.equal(p.includedBy(['review_requests'], 'auto_approve_movies'), undefined);
});

test('media removal can be saved in advance without granting deletion', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const removal = p.changeRolePermission([], 'remove_requested_media', true);
  assert.deepEqual(removal, ['remove_requested_media']);
  const both = p.changeRolePermission(removal, 'delete_requests', true);
  assert.deepEqual(p.changeRolePermission(both, 'delete_requests', false), removal);
  assert.deepEqual(p.changeRolePermission(removal, 'remove_requested_media', false), []);
});

test('permission categories have plain headings and individual switches', () => {
  const fields = source('components/roles/RolePermissionFields.tsx');
  assert.doesNotMatch(fields, /<Checkbox|role=["']checkbox|type=["']checkbox/);
  assert.match(fields, /<h3[^>]*>\{group.title\}/);
  assert.match(fields, /<h3[^>]*>\{data.label\}/);
  assert.match(fields, /setPermission\(permission.id, checked === true\)/);
});

test('Manage Issues includes exactly its displayed children', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const children = p.ISSUE_PERMISSIONS.filter(x => x.parent === 'manage_issues').map(x => x.id);
  assert.deepEqual([...children].sort(), ['delete_issues', 'report_issues', 'reveal_anonymous_reporters', 'review_issues', 'view_issues']);
  assert.deepEqual([...p.PERMISSION_INCLUDES.manage_issues].sort(), [...children].sort());
  for (const id of children) assert.equal(p.includedBy(['manage_issues'], id), 'Manage Issues');
  assert.equal(p.includedBy(['review_issues'], 'delete_issues'), undefined);
  assert.equal(p.includedBy(['review_issues'], 'reveal_anonymous_reporters'), undefined);
  assert.equal(p.includedBy(['review_issues'], 'view_issues'), 'Review Issues');
});

test('the lock marks exactly the permissions the server asks a password for', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  const go = readFileSync(new URL('../server/permissions.go', import.meta.url), 'utf8');
  const needs = [...go.matchAll(/\{ID: "(\w+)"[^{}]*NeedsPassword: true/g)].map(m => m[1]).filter(id => id !== 'admin');
  assert.deepEqual([...p.PASSWORD_PERMISSION_IDS], needs);
});

test('Remove Requested Media shows one line for what it waits for', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  assert.match(p.removalStatus([], false), /Delete Requests and an Arr app allows it/);
  assert.match(p.removalStatus([], true), /Delete Requests, from this role or another/);
  assert.equal(p.removalStatus(['delete_requests'], false), 'Works once an Arr app allows it.');
  assert.equal(p.removalStatus(['manage_requests'], false), 'Works once an Arr app allows it.');
  assert.equal(p.removalStatus(['delete_requests'], true), undefined);
  assert.equal(p.removalStatus(['delete_requests'], undefined), undefined);
});

test('View Requests holders see Requests without decision buttons', () => {
  const page = source('pages/RequestsPage.tsx');
  assert.match(page, /decisions: canReviewRequests \? decisions : null/);
  assert.match(page, /onDeleted: canDeleteRequests \? refresh : undefined/);
  assert.match(page, /selecting = tab === 'pending' && canReviewRequests/);
  assert.match(page, /canDeleteRequests = hasPermission\('delete_requests'\)/);
  assert.match(page, /canReviewRequests = hasPermission\('review_requests'\)/);
});

test('the app reads permissions from the list the server expands', () => {
  const auth = source('contexts/AuthContext.tsx');
  assert.match(auth, /hasPermission = \(permission: Permission\): boolean => permissions\.includes\(permission\)/);
  assert.match(auth, /isAdministrator = permissions\.includes\('administrator'\)/);
  assert.doesNotMatch(auth, /canViewRequests|canManageRequests/);
});
