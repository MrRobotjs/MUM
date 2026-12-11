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

test('Request for Others is a role permission @everyone never offers', async () => {
  const p = await loadFrontend("export * from './src/lib/rolePermissions'");
  assert.ok(p.permissionImplemented('request_for_others', 'request_for_others'));
  assert.ok(p.REQUEST_PERMISSIONS.some((x) => x.id === 'request_for_others' && x.label === 'Request for Others'));
  assert.deepEqual(p.ROLE_ONLY_PERMISSIONS, ['request_for_others']);
  assert.match(source('components/roles/RolePermissionFields.tsx'), /showAdministrator \|\| !ROLE_ONLY_PERMISSIONS\.includes\(p\.id\)/);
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
