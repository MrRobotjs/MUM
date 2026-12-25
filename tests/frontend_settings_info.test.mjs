import assert from 'node:assert/strict';
import test from 'node:test';
import {readFileSync, existsSync} from 'node:fs';

const read = path => readFileSync(new URL(`../frontend/src/${path}`, import.meta.url), 'utf8');

test('Info settings has a route, navigation and real monitoring status', () => {
  const nav = read('components/layout/NavSettings.tsx');
  assert.ok(nav.indexOf("title: 'Info'") < nav.indexOf("title: 'General'"));
  assert.match(read('router/AppRouter.tsx'), /settings\/info/);
  const info = read('pages/AdminSettingsInfoPage.tsx');
  assert.match(info, /MUM Configuration/);
  assert.match(info, /Background checks/);
  assert.match(info, /<TableHead>Next Run In<\/TableHead>/);
  assert.match(info, /<TableHead className="max-md:hidden">Next Run Time<\/TableHead>/);
  assert.match(info, /colSpan=\{5\}/);
  assert.match(info, /useActivityMonitoring/);
  assert.match(info, /Check for active sessions/);
  assert.match(info, /Provider subscription/);
  assert.match(info, /socketMonitoringStatus\(task\)/);
  assert.match(info, /<TaskState state=\{isSocketConnected\(task\)\?'active':'inactive'\} label="WebSocket"/);
  // Refreshing users and libraries moved to Jobs.
  assert.doesNotMatch(info, /ScheduledTaskRow|RefreshRunLog|Task Details/);
  assert.doesNotMatch(info, /<CardTitle>Activity Monitoring<\/CardTitle>/);
});

test('Jobs & Cache is a Settings section with a page for each', () => {
  const nav = read('components/layout/NavSettings.tsx');
  assert.match(nav, /title: 'Jobs & Cache'[\s\S]*?title: 'Jobs',\s*url: '\/admin\/settings\/jobs'[\s\S]*?title: 'Cache',\s*url: '\/admin\/settings\/cache'/);
  assert.doesNotMatch(nav, /settings\/advanced/);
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
  assert.match(jobs, /getServiceBadgeClass\(task\.provider\)/);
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
