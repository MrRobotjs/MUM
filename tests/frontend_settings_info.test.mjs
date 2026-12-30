import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync, existsSync} from 'node:fs';

const read = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('Info settings has a route, navigation and real monitoring status', () => {
  const nav = read('components/layout/NavSettings.tsx');
  assert.match(nav, /url: '\/admin\/settings\/info'/);
  assert.match(read('router/AppRouter.tsx'), /settings\/info/);
  const info = read('pages/AdminSettingsInfoPage.tsx');
  assert.match(info, /MUM Configuration/);
  assert.match(info, /<LiveUpdatesCard \/>/);
  const live = read('components/settings/LiveUpdatesCard.tsx');
  assert.match(live, /useActivityMonitoring/);
  assert.match(live, /<TableHead>Connection<\/TableHead>/);
  assert.match(live, /<TableHead>Last update<\/TableHead>/);
  assert.match(live, /if \(!actor\) return null/);
  // Checks nobody can change or run are not listed.
  assert.doesNotMatch(info + live, /Background checks|account expiry|Check server health/);
  // Refreshing users and libraries moved to Jobs.
  assert.doesNotMatch(info, /ScheduledTaskRow|RefreshRunLog|Task Details/);
  assert.doesNotMatch(info, /<CardTitle>Activity Monitoring<\/CardTitle>/);
});

test('System is the last Settings section, with the pages about MUM itself', () => {
  const nav = read('components/layout/NavSettings.tsx');
  const system = nav.slice(nav.indexOf("title: 'System'"), nav.indexOf('const canAccessSettings'));
  assert.deepEqual([...system.matchAll(/title: '([^']+)'/g)].map(match => match[1]), ['System', 'Info', 'Network', 'Backups', 'Jobs', 'Cache', 'API Docs', 'API Debug']);
  assert.match(system, /url: '\/admin\/api-docs',[^}]*newTab: true/);
  assert.doesNotMatch(nav, /settings\/advanced/);
  // Minimized to icons, an open section still shows its pages.
  assert.match(nav, /<SidebarIconRail>[\s\S]*?<SettingsPageLink page=\{subItem\}/);
  assert.match(read('pages/AdminSettingsInfoPage.tsx'), /MUM Version/);
  const router = read('router/AppRouter.tsx');
  assert.match(router, /path: 'settings\/jobs'/);
  assert.match(router, /path: 'settings\/cache'/);
  assert.doesNotMatch(router, /settings\/advanced/);
  assert.equal(existsSync(new URL('../frontend/src/pages/AdminSettingsAdvancedPage.tsx', import.meta.url)), false);
  assert.match(read('components/layout/ActivityDropdown.tsx'), /to: '\/admin\/settings\/jobs'/);
  const hook = read('hooks/useScheduledTasks.ts');
  assert.match(hook, /Refresh users list/);
  assert.match(hook, /Refresh libraries list/);
});

test('job and cache rows act through labelled icon buttons', () => {
  const jobs = read('pages/AdminSettingsJobsPage.tsx');
  assert.match(jobs, /aria-label=\{`Edit \$\{task\.name\.toLowerCase\(\)\} for \$\{task\.server_name\}`\}/);
  assert.match(jobs, /aria-label=\{`Run \$\{task\.name\.toLowerCase\(\)\} for \$\{task\.server_name\} now`\}/);
  assert.match(jobs, /<ServerChip server=\{task\} \/>/);
  const cache = read('pages/AdminSettingsCachePage.tsx');
  assert.match(cache, /aria-label=\{`Clear cached images for \$\{label\}`\}/);
  assert.match(cache, /<UnsavedChangesBar dirty=\{dirty\}/);
  assert.match(cache, /title="Clear cached images\?"/);
  // A server's cache and refresh settings live on these pages only.
  const edit = read('pages/AdminSettingsMediaServerEditPage.tsx');
  assert.doesNotMatch(edit, /cache_images|ServerRefreshSettings|ImageCacheSettings/);
  assert.match(edit, /to="\/admin\/settings\/cache"/);
  assert.match(edit, /to="\/admin\/settings\/jobs"/);
});
