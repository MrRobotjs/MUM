import assert from 'node:assert/strict';
import test from 'node:test';
import {loadFrontend} from './frontendLoader.mjs';

// SWR hands a fetcher the whole cache key; the issue hooks key on
// [path, account, sign-in generation, ...], so every fetcher must request the
// path alone, never the key joined into a URL.
const mocks = {
  filter: specifier => /^(react|swr|swr\/infinite)$/.test(specifier) || /contexts\/AuthContext$|store\/authStore$|util\/apiClient$/.test(specifier),
  module: specifier => ({
    react: 'export const useSyncExternalStore = (subscribe, get) => get();',
    swr: 'export default (key, fetcher) => { globalThis.__swr.push({key, fetcher}); return {data: undefined}; }; export const useSWRConfig = () => ({mutate() {}});',
    'swr/infinite': 'export default () => ({data: undefined, setSize() {}, mutate() {}});',
  })[specifier] ?? (specifier.endsWith('AuthContext')
    ? "export const useAuth = () => ({user: {uuid: 'u-1'}, hasPermission: () => true, isAdministrator:true,hasPermission:()=>true,hasAnyPermission:()=>true});"
    : specifier.endsWith('authStore')
      ? "export const getAuthSnapshot = () => ({status: 'authenticated', generation: 3}); export const subscribeToAuthStore = () => () => {};"
      : "export class ApiError extends Error{} export const requestJson = async path => { globalThis.__paths.push(path); return {data: globalThis.__reply(path)}; };"),
};

test('issue hooks request their own path, not the cache key', async () => {
  globalThis.__swr = [];
  globalThis.__paths = [];
  globalThis.__reply = path => path.endsWith('/summary') ? {open: 4} : {servers: [{id: 1, name: 'Plex Home', service_type: 'plex'}]};
  const m = await loadFrontend("export {useOpenIssueCount, useIssueServers} from './src/hooks/useIssues';", {mock: mocks});
  m.useOpenIssueCount(true);
  m.useIssueServers();
  const [summary, servers] = globalThis.__swr;
  assert.ok(Array.isArray(summary.key) && summary.key[0] === '/api/issues/summary', 'keyed per account');
  assert.equal(await summary.fetcher(summary.key), 4);
  assert.deepEqual(await servers.fetcher(servers.key), [{id: 1, name: 'Plex Home', service_type: 'plex'}]);
  assert.deepEqual(globalThis.__paths, ['/api/issues/summary', '/api/issues/servers']);
});
