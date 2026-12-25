import { useEffect, useState, useSyncExternalStore, type FormEvent } from 'react';
import useSWR from 'swr';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCompactDisc, faFilm, faImage, faTrash, faTv, faUsers, type IconDefinition } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../components/ui/card';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../components/ui/select';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { narrowPinnedCell, narrowPinnedHead, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useAlerts } from '../contexts';
import { useServers } from '../hooks/useServers';
import { getServiceBadgeClass, getServiceIcon } from '../config/mediaServiceMetadata';
import { serverColorStyle } from '../lib/serverColor';
import { CACHE_MODES, MAX_CACHE_MB, cacheForm, cacheFormChanged, cacheFormProblem, cacheSaveBody, cacheSize, parseCacheSettings, type CacheForm, type CacheMode, type CacheRowForm } from '../lib/imageCache';
import { getAccessToken, getAuthSnapshot, subscribeToAuthStore } from '../store/authStore';
import { cn } from '../lib/utils';
import { requestJson } from '../util/apiClient';

const CACHE_URL = '/api/settings/image-cache';
const CATALOGUE_ICONS: Record<string, IconDefinition> = { tmdb: faFilm, tvdb: faTv, cover_art_archive: faCompactDisc, fanart_tv: faUsers };
type Clearing = { label: string; path: string } | null;

function ModeCell({ id, row, label, disabled, onChange }: { id: string; row: CacheRowForm; label: string; disabled: boolean; onChange: (row: CacheRowForm) => void }) {
  return (
    <>
      <TableCell>
        <Select value={row.mode} disabled={disabled} onValueChange={mode => onChange({ ...row, mode: mode as CacheMode })}>
          <SelectTrigger id={`${id}-mode`} aria-label={`Cache mode for ${label}`} className="w-44"><SelectValue /></SelectTrigger>
          <SelectContent>{Object.entries(CACHE_MODES).map(([value, text]) => <SelectItem key={value} value={value}>{text}</SelectItem>)}</SelectContent>
        </Select>
      </TableCell>
      <TableCell>
        {row.mode === 'override'
          ? <Input id={`${id}-limit`} aria-label={`Cache limit for ${label} (MB)`} type="number" min={1} max={MAX_CACHE_MB} className="w-28" value={row.limit} disabled={disabled} onChange={event => onChange({ ...row, limit: event.target.value })} />
          : <span className="text-sm text-muted-foreground">{row.mode === 'global' ? 'Global' : '—'}</span>}
      </TableCell>
    </>
  );
}

/** Cache: the images MUM keeps on disk, how much room they may take, and clearing them. */
export const AdminSettingsCachePage = () => {
  const { success, error: showError } = useAlerts();
  const { servers: colorServers } = useServers();
  const token = useSyncExternalStore(subscribeToAuthStore, getAuthSnapshot).accessToken;
  const { data, error, mutate } = useSWR(token ? [CACHE_URL, token] as const : null, async ([path, expected]) => {
    const { data } = await requestJson<{ data: unknown }>(path, { retryAuthentication: false });
    if (getAccessToken() !== expected) throw new Error('Signed out');
    return parseCacheSettings(data);
  }, { keepPreviousData: false });
  const saved = data ? cacheForm(data) : null;
  const [form, setForm] = useState<CacheForm | null>(null);
  const [saving, setSaving] = useState(false);
  const [clearing, setClearing] = useState<Clearing>(null);
  const [clearBusy, setClearBusy] = useState(false);
  // A fresh read replaces the form unless something is being edited.
  useEffect(() => { if (data) setForm(current => (current && saved && cacheFormChanged(current, saved) ? current : cacheForm(data))); }, [data]);
  const dirty = Boolean(form && saved && cacheFormChanged(form, saved));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!form || !data || !dirty || saving) return;
    const problem = cacheFormProblem(form, data);
    if (problem) { showError(problem); return; }
    setSaving(true);
    try {
      await requestJson(CACHE_URL, { method: 'PUT', retryAuthentication: false, body: JSON.stringify(cacheSaveBody(form, data)) });
      const next = await mutate();
      if (next) setForm(cacheForm(next));
      success('Cache settings saved.');
    } catch {
      showError('Could not confirm the cache settings. Refresh the page before trying again.');
    } finally {
      setSaving(false);
    }
  };
  const clear = async () => {
    if (!clearing || clearBusy) return;
    setClearBusy(true);
    try {
      await requestJson(clearing.path, { method: 'POST', retryAuthentication: false });
      success(`${clearing.label} cleared.`);
      setClearing(null);
      await mutate().catch(() => undefined);
    } catch {
      showError('Could not clear the cached images.');
    } finally {
      setClearBusy(false);
    }
  };

  const clearButton = (label: string, path: string, empty: boolean) => (
    <Button type="button" variant="ghost" size="icon" aria-label={`Clear cached images for ${label}`} title="Clear cached images" disabled={empty || !data?.available} onClick={() => setClearing({ label: `${label} images`, path })}>
      <FontAwesomeIcon icon={faTrash} />
    </Button>
  );

  return (
    <div className="space-y-6">
      <PageHeader title="Cache" description="Images MUM keeps on disk, so they load quickly and stay after MUM restarts." />
      {error ? <p className="text-sm text-destructive">Could not load the cache settings.</p> : !data || !form ? <p className="text-sm text-muted-foreground">Loading cache settings…</p> : (
        <form id="image-cache-form" onSubmit={event => void submit(event)} className="space-y-6">
          {!data.available && <p className="text-sm text-destructive">The disk image cache is unavailable, so nothing is kept on disk right now.</p>}
          <Card>
            <CardHeader>
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <CardTitle>Global limit</CardTitle>
                  <CardDescription>Shared by every source set to use it. The least recently used images are removed when a limit is reached.</CardDescription>
                </div>
                <Button type="button" variant="outline" disabled={!data.available || data.usage_bytes === 0} onClick={() => setClearing({ label: 'All cached images', path: '/api/settings/image-cache/clear' })}>
                  <FontAwesomeIcon icon={faTrash} />Clear all
                </Button>
              </div>
            </CardHeader>
            <CardContent className="space-y-2">
              <Label htmlFor="cache-global-limit">Global cache limit (MB)</Label>
              <Input id="cache-global-limit" type="number" min={1} max={MAX_CACHE_MB} className="max-w-xs" value={form.limit} disabled={saving} onChange={event => setForm({ ...form, limit: event.target.value })} />
              <p className="text-sm text-muted-foreground">Total on disk: {cacheSize(data.usage_bytes)}.</p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>Cached images</CardTitle>
              <CardDescription>Choose for each source whether its images use the global limit, keep to a limit of their own, or aren't kept at all.</CardDescription>
            </CardHeader>
            <CardContent>
              <div className="rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Source</TableHead>
                      <TableHead>Mode</TableHead>
                      <TableHead>Limit (MB)</TableHead>
                      <TableHead>Used</TableHead>
                      <TableHead className={narrowPinnedHead}><span className="sr-only">Actions</span></TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {data.servers.map(row => form.servers[row.id] && (
                      <TableRow key={row.id} className="group">
                        <TableCell>
                          <span style={serverColorStyle(row.provider, colorServers.find(server => server.id === row.id)?.color)} className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-xs font-semibold ${getServiceBadgeClass(row.provider)}`}>
                            {getServiceIcon(row.provider, 'size-3')}<span className="sr-only">{row.provider}: </span>{row.name}
                          </span>
                        </TableCell>
                        <ModeCell id={`cache-server-${row.id}`} row={form.servers[row.id]} label={row.name} disabled={saving} onChange={next => setForm({ ...form, servers: { ...form.servers, [row.id]: next } })} />
                        <TableCell className="text-sm">{cacheSize(row.usage_bytes)}</TableCell>
                        <TableCell className={cn(narrowPinnedCell, 'text-right')}>{clearButton(row.name, `/api/servers/${row.id}/image-cache/clear`, row.usage_bytes === 0)}</TableCell>
                      </TableRow>
                    ))}
                    {data.catalogues.map(row => form.catalogues[row.id] && (
                      <TableRow key={row.id} className="group">
                        <TableCell>
                          <span className="inline-flex items-center gap-1 rounded-full border px-2 py-1 text-xs font-semibold"><FontAwesomeIcon icon={CATALOGUE_ICONS[row.id] ?? faImage} className="size-3" />{row.name}</span>
                        </TableCell>
                        <ModeCell id={`cache-catalogue-${row.id}`} row={form.catalogues[row.id]} label={row.name} disabled={saving} onChange={next => setForm({ ...form, catalogues: { ...form.catalogues, [row.id]: next } })} />
                        <TableCell className="text-sm">{cacheSize(row.usage_bytes)}</TableCell>
                        <TableCell className={cn(narrowPinnedCell, 'text-right')}>{clearButton(row.name, `/api/settings/image-cache/catalogues/${row.id}/clear`, row.usage_bytes === 0)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
              <p className="mt-3 text-sm text-muted-foreground">Disabling a source removes its cached images when you save. TMDB and TVDB hold posters and other pictures of movies and shows; Cover Art Archive holds album covers and Fanart.tv pictures of artists.</p>
            </CardContent>
          </Card>
          <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => saved && setForm(saved)} formId="image-cache-form" />
        </form>
      )}

      <ResponsiveDialog icon={faTrash} tone="destructive" open={clearing !== null} onOpenChange={open => { if (!open && !clearBusy) setClearing(null); }}
        title="Clear cached images?" description={clearing ? `${clearing.label} will be removed from disk and downloaded again when next shown.` : undefined}
        footer={<><Button variant="outline" disabled={clearBusy} onClick={() => setClearing(null)}>Cancel</Button><Button variant="destructive" disabled={clearBusy} onClick={() => void clear()}>{clearBusy ? 'Clearing...' : 'Clear'}</Button></>}>
        <p className="text-sm text-muted-foreground">This frees the space now; it doesn't change any limit.</p>
      </ResponsiveDialog>
    </div>
  );
};

export default AdminSettingsCachePage;
