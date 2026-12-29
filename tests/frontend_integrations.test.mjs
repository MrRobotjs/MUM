import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';

// Settings → Integrations holds Discord; its settings page lives under it.
const source = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('Discord settings live under Integrations', () => {
  const router = source('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/integrations', component: AdminSettingsIntegrationsPage/);
  assert.match(router, /path: 'settings\/integrations\/discord', component: AdminSettingsDiscordPage/);
  assert.doesNotMatch(router, /path: 'settings\/discord'/);
  assert.match(source('router/appLinks.ts'), /discordSettings: '\/admin\/settings\/integrations\/discord'/);
});

test('the sidebar and Settings list Integrations instead of Discord', () => {
  const nav = source('components/layout/NavSettings.tsx');
  assert.match(nav, /title: 'Integrations',\s*url: '\/admin\/settings\/integrations'/);
  assert.doesNotMatch(nav, /settings\/discord/);
  const settings = source('pages/AdminSettingsPage.tsx');
  assert.match(settings, /title="Integrations"[\s\S]*?href="\/admin\/settings\/integrations"/);
  assert.doesNotMatch(settings, /settings\/discord/);
});

test('pointers to Discord settings name where it is now', () => {
  for (const file of ['components/invites/InviteModal.tsx']) {
    const text = source(file);
    assert.doesNotMatch(text, /Settings → Discord/, file);
    assert.match(text, /Settings → Integrations/, file);
  }
});

test('the Discord card shows what is working and opens Discord settings', () => {
  const card = source('components/integrations/DiscordIntegrationCard.tsx');
  assert.match(card, /title="Sign-in"/);
  assert.match(card, /title="Invitations"/);
  assert.match(card, /title="Bot"/);
  assert.match(card, /navigate\(\{ to: appPaths\.discordSettings \}\)/);
  assert.match(card, /navigate\(\{ to: appPaths\.discordBot \}\)/);
  assert.doesNotMatch(source('pages/AdminSettingsIntegrationsPage.tsx'), /Stripe/i);
});
