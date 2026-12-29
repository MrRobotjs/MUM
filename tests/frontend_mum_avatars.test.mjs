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
  const custom = {display_name:'Alex',user_type:'local',avatar_character:80,avatar_color:'#00CCFF'};
  assert.match(html(custom), /80-96\.webp/);
  assert.match(html(custom), /background-color:#00CCFF/);
  assert.match(html({...custom,avatar_character:81}), />A<\/div>$/);
  const service = html({...custom,user_type:'service',avatar_url:'/api/user-avatars/1?signature=fixture'});
  assert.match(service, /src="\/api\/user-avatars\/1/);
  assert.doesNotMatch(service, /\/images\/avatars\//);
  assert.match(html({display_name: 'owner', user_type: 'owner'}), /bg-primary text-primary-foreground/);
});

test('all 80 characters have individual responsive images', async () => {
  const {avatarCharacters, avatarSources, hasAvatar} = await loadFrontend("export * from './src/lib/avatarCharacters';");
  assert.equal(new Set(avatarCharacters).size, 80);
  for (let id = 1; id <= 80; id++) {
    const choice = {avatar_character: id, avatar_color: '#8B83F6'};
    assert.equal(hasAvatar(choice), true);
    const sources = avatarSources(id);
    assert.equal(sources.loading, 'lazy');
    assert.match(sources.sizes, /^auto,/);
    assert.equal(sources.src, '/images/avatars/' + id + '-96.webp');
    const expected = [48, 96, 160, 288].map(width => {
      const path = '/images/avatars/' + id + '-' + width + '.webp';
      const bytes = readFileSync(new URL('../frontend/public' + path, import.meta.url));
      assert.equal(bytes.toString('ascii', 8, 12), 'WEBP');
      assert.equal(bytes.readUIntLE(24, 3) + 1, width);
      assert.equal(bytes.readUIntLE(27, 3) + 1, width);
      return path + ' ' + width + 'w';
    });
    assert.equal(sources.srcSet, expected.join(', '));
  }
  for (const id of [-1, 0, 1.5, 81, '1']) assert.equal(hasAvatar({avatar_character:id, avatar_color:'#FFFFFF'}), false);
  assert.equal(hasAvatar({avatar_character:1, avatar_color:'url(https://example.invalid)'}), false);
});
