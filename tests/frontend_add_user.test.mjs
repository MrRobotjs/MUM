import assert from 'node:assert/strict';
import {existsSync, readFileSync} from 'node:fs';
import test from 'node:test';

// Users → Add User creates MUM accounts; the old administrator page is gone.
const path = file => new URL(`../frontend/src/${file}`, import.meta.url);
const source = file => readFileSync(path(file), 'utf8');

test('the Users page offers Add User to administrators', () => {
  const page = source('pages/UsersListPage.tsx');
  assert.match(page, /hasPermission\('administrator'\) && \(\s*<Button size="sm" onClick=\{\(\) => setShowAddUser\(true\)\}>/);
  assert.match(page, /<AddUserDialog open=\{showAddUser\} onOpenChange=\{setShowAddUser\} onAdded=\{\(\) => mutate\(\)\} \/>/);
});

test('Add User posts to the users endpoint with roles only when chosen', () => {
  const dialog = source('components/users/AddUserDialog.tsx');
  assert.match(dialog, /requestJson\('\/api\/users', \{\s*method: 'POST'/);
  assert.match(dialog, /chosen\.length > 0 \? \{ username: username\.trim\(\), password, role_ids: chosen, snapshot_revision: catalog\?\.snapshot_revision \} : \{ username: username\.trim\(\), password \}/);
  // Only roles the signed-in admin may hand out are offered.
  assert.match(dialog, /roles\.filter\(\(role\) => role\.member_assignment_available\)/);
  // The same 12-character minimum as the server.
  assert.match(dialog, /password\.length >= 12/);
});

test('Manage Admins is removed everywhere', () => {
  assert.equal(existsSync(path('pages/AdminSettingsAdminManagementPage.tsx')), false);
  for (const file of ['router/AppRouter.tsx', 'components/layout/NavSettings.tsx', 'pages/AdminSettingsPage.tsx']) {
    const text = source(file);
    assert.doesNotMatch(text, /settings\/admins|AdminManagement|Manage Admins|manage_admins|view_admins_tab/, file);
  }
  const permissions = source('components/roles/RolePermissionFields.tsx');
  assert.doesNotMatch(permissions, /create_admin|edit_admin|delete_admin|view_admins_tab/);
  assert.match(permissions, /create_users: \{\s*label: 'Create Users'/);
});
