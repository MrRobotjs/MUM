import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// A MUM account's picture looks the same everywhere: one shared avatar, a
// solid primary circle with the first letter when there is no picture.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('every MUM account avatar uses the shared avatar', () => {
  for (const path of ['components/layout/NavUser.tsx', 'pages/AccountSettingsPage.tsx', 'pages/UserDetailPage.tsx', 'components/roles/RoleMembersTab.tsx', 'components/users/UserCard.tsx']) {
    const file = source(path);
    assert.match(file, /<UserAvatar /, path);
    assert.doesNotMatch(file, /AvatarFallback|getInitials|const initials/, `${path} draws no avatar of its own`);
  }
});

test('a MUM account without a picture is a solid primary circle with one letter', async t => {
  // The server renderer opens message channels; close them so the test can end.
  const Original = globalThis.MessageChannel, channels = [];
  globalThis.MessageChannel = class extends Original { constructor() { super(); channels.push(this); } };
  t.after(() => { globalThis.MessageChannel = Original; for (const channel of channels) { channel.port1.close(); channel.port2.close(); } });
  const {html} = await loadFrontend(`import React from 'react';import {renderToString} from 'react-dom/server';import {UserAvatar} from './src/components/users/UserAvatar';
export const html=(user,className)=>renderToString(React.createElement(UserAvatar,{user,className}));`,
    {mock: {filter: /config\/mediaServiceMetadata$/, module: () => "export const getServicePalette=()=>({avatar:'bg-service'});"}});
  const local = html({display_name: 'admin user', user_type: 'local'}, 'size-20 text-4xl');
  assert.match(local, /bg-primary text-primary-foreground/);
  assert.doesNotMatch(local, /bg-primary\/\d/);
  assert.match(local, />A<\/div>$/);
  assert.match(local, /size-20/);
  assert.doesNotMatch(local, /\bw-8\b|\bh-8\b/, 'a size passed in replaces the default size');
  assert.match(html({display_name: 'owner', user_type: 'owner'}), /bg-primary text-primary-foreground/);
});
