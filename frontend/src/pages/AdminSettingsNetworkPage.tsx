import { useState, type FormEvent, type ReactNode } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faNetworkWired, faRotateRight, faShieldHalved, type IconDefinition } from '@fortawesome/free-solid-svg-icons';

import { PageHeader } from '../components';
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar';
import { FixedBy, FixedSettingNote } from '../components/settings/FixedSettingNote';
import { PhoneTest } from '../components/settings/PhoneTest';
import { PublicAddressInput } from '../components/settings/PublicAddressInput';
import { RestartBadge } from '../components/settings/RestartBadge';
import { Alert, AlertDescription, AlertTitle } from '../components/ui/alert';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '../components/ui/card';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../components/ui/select';
import { Spinner } from '../components/ui/spinner';
import { Switch } from '../components/ui/switch';
import { useAlerts } from '../contexts';
import { useNetworkSettings } from '../hooks/useSettings';
import { cookieStatus, listsProxy, networkForm, networkPayload, networkProblems, splitListen, waitingForRestart, withProxy, type NetworkForm, type NetworkSettings, type Reach } from '../lib/networkSettings';
import { addressReach } from '../lib/publicAddress';
import { cn } from '../lib/utils';
import { requestJson } from '../util/apiClient';

const Section = ({ icon, title, description, children }: { icon: IconDefinition; title: string; description: string; children: ReactNode }) => (
  <Card>
    <CardHeader>
      <div className="flex items-center gap-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={icon} className="size-5 text-primary" />
        </div>
        <div>
          <CardTitle className="mb-1 text-xl font-semibold">{title}</CardTitle>
          <CardDescription>{description}</CardDescription>
        </div>
      </div>
    </CardHeader>
    <CardContent className="space-y-6">{children}</CardContent>
  </Card>
);
const Name = ({ id, badge, children }: { id: string; badge?: ReactNode; children: ReactNode }) => <div className="flex flex-wrap items-center gap-2"><Label htmlFor={id}>{children}</Label>{badge}</div>;
const Hint = ({ children }: { children: ReactNode }) => <p className="text-xs text-muted-foreground">{children}</p>;
const Warning = ({ children }: { children: ReactNode }) => <p className="text-xs text-amber-600 dark:text-amber-400">{children}</p>;
const Problem = ({ children }: { children: ReactNode }) => <p className="text-xs text-destructive">{children}</p>;

/** What to restart, and how, while a saved change isn't used yet. */
const RestartMessage = ({ settings }: { settings: NetworkSettings }) => {
  const waiting = waitingForRestart(settings), port = splitListen(settings.listen).port;
  if (waiting.length === 0) return null;
  return (
    <Alert variant="warning" role="status">
      <FontAwesomeIcon icon={faRotateRight} />
      <AlertTitle className="line-clamp-none">Restart MUM to apply your changes</AlertTitle>
      <AlertDescription>
        <p>Waiting for a restart: {waiting.join(', ')}. MUM keeps using the old settings until then.</p>
        <p>
          {settings.docker ? <>Run <code className="font-mono">docker compose restart</code> in the folder with your compose file.</> : 'Close MUM and open it again.'}
          {waiting.includes('Port') ? ` MUM will then use port ${port}.` : ''}
        </p>
      </AlertDescription>
    </Alert>
  );
};

const NetworkSettingsForm = ({ saved, refresh }: { saved: NetworkSettings; refresh: () => Promise<unknown> }) => {
  const { success, error: showError } = useAlerts();
  const initial = networkForm(saved);
  const [form, setForm] = useState<NetworkForm>(initial);
  const [saving, setSaving] = useState(false);
  const [tried, setTried] = useState(false);
  const set = <K extends keyof NetworkForm>(field: K, value: NetworkForm[K]) => setForm((prev) => ({ ...prev, [field]: value }));
  const dirty = (Object.keys(initial) as (keyof NetworkForm)[]).some(field => form[field] !== initial[field]);
  const problems = networkProblems(form);
  const waiting = waitingForRestart(saved);
  const cookies = cookieStatus(saved, window.location.protocol === 'https:');
  const proxyToAdd = saved.fixed_by.trusted_proxies ? undefined : cookies.add;
  const badge = (name: string, fixedBy: string | null) => fixedBy ? null : <RestartBadge waiting={waiting.includes(name)} />;

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setTried(true);
    if (Object.keys(problems).length > 0) return;
    setSaving(true);
    try {
      const { data } = await requestJson<{ data: NetworkSettings }>('/api/settings/network', { method: 'PATCH', body: JSON.stringify(networkPayload(form, saved)) });
      await refresh();
      if (data.restart_needed.length > 0) {
        success('Settings saved. Restart MUM to apply them.');
        window.scrollTo({ top: 0 });
      } else success('Settings saved');
    } catch (err) {
      showError(`Couldn’t save the network settings: ${(err as Error).message}`);
    } finally {
      setSaving(false);
    }
  };

  // The address this page is open on, offered when it's an https:// address
  // people outside could reach and differs from the one in the form.
  const origin = window.location.origin;
  const currentAddress = origin.startsWith('https://') && addressReach(origin) !== 'local' && origin !== form.publicAddress.trim().replace(/\/+$/, '') ? origin : '';
  const fromThisComputer = ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname);

  return (
    <form id="network-settings-form" onSubmit={handleSubmit} className="space-y-6">
      <Section icon={faNetworkWired} title="Address" description="Where people open MUM">
        <div className="space-y-2">
          <Name id="public_address">Public Address</Name>
          <PublicAddressInput id="public_address" value={form.publicAddress} onChange={(address) => set('publicAddress', address)} />
          <Hint>The address people outside your network use to reach MUM. Invite links, Discord sign-in and approving with your phone use it. Optional: without it, links and QR codes use the address you’re browsing on, and Discord sign-in stays off.</Hint>
          {currentAddress ? <Button type="button" variant="outline" size="sm" onClick={() => set('publicAddress', currentAddress)}>Use {currentAddress} (this address)</Button> : null}
          <div className="space-y-1 rounded-lg border border-border/70 bg-muted/40 p-3 text-xs text-muted-foreground">
            <p className="font-medium text-foreground">Making MUM reachable from outside</p>
            <p>A domain name such as mum.example.com is the best choice. It usually points to a reverse proxy (Caddy, Nginx, Traefik and the like), which forwards visitors to MUM and gives you the https:// address Discord sign-in needs.</p>
            <p>Without a domain, people outside your network can only reach MUM if your router forwards MUM’s port to this computer (port forwarding). Your internet provider may change your IP address, and sharing it shows it to everyone you invite.</p>
          </div>
          <Hint>To approve a sign-in with a phone, that phone has to be able to open MUM: from anywhere if the address is on the internet, or only at home if it’s a home network address.</Hint>
          <PhoneTest savedAddress={saved.public_address} />
        </div>

        {saved.docker && saved.fixed_by.listen ? (
          <div className="space-y-2">
            <p className="text-sm leading-none font-medium">Port</p>
            <FixedSettingNote>Managed by Docker. Change it under <code className="font-mono text-foreground">ports</code> in your compose file.</FixedSettingNote>
          </div>
        ) : (
          <div className="grid gap-6 md:grid-cols-2">
            <div className="space-y-2">
              <Name id="reach" badge={badge('Who can reach MUM', saved.fixed_by.listen)}>Who can reach MUM</Name>
              <Select value={form.reach} disabled={saved.fixed_by.listen !== null} onValueChange={(reach) => set('reach', reach as Reach)}>
                <SelectTrigger id="reach" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="computer">Only this computer</SelectItem>
                  <SelectItem value="network">Every device on your network</SelectItem>
                  {initial.reach === 'address' ? <SelectItem value="address">Devices that reach {splitListen(saved.listen).host}</SelectItem> : null}
                </SelectContent>
              </Select>
              {saved.fixed_by.listen ? <FixedBy source={saved.fixed_by.listen} /> : <Hint>“This computer” is the one MUM runs on. That is enough if a reverse proxy on it passes visitors on.</Hint>}
              {form.reach === 'computer' && initial.reach !== 'computer' && !fromThisComputer ? <Warning>You’re using MUM from another address. After the restart it only opens on the computer MUM runs on, or through a reverse proxy there.</Warning> : null}
            </div>
            <div className="space-y-2">
              <Name id="port" badge={badge('Port', saved.fixed_by.listen)}>Port</Name>
              <Input id="port" inputMode="numeric" value={form.port} disabled={saved.fixed_by.listen !== null} aria-invalid={problems.port !== undefined} onChange={(e) => set('port', e.target.value)} />
              {saved.fixed_by.listen ? <FixedBy source={saved.fixed_by.listen} /> : problems.port ? <Problem>{problems.port}</Problem> : <Hint>1 to 65535. MUM checks that it can use the port before saving.</Hint>}
            </div>
          </div>
        )}

        {saved.docker ? null : (
          <div className="flex items-start justify-between gap-4">
            <div className="space-y-1">
              <Name id="open_browser">Open the browser when MUM starts</Name>
              <Hint>Opens MUM in the default browser of the computer it runs on.</Hint>
            </div>
            <Switch id="open_browser" checked={form.openBrowser} onCheckedChange={(on) => set('openBrowser', on)} />
          </div>
        )}
      </Section>

      <Section icon={faShieldHalved} title="Security" description="Reverse proxies, cookies and other websites">
        <div className="space-y-2">
          <Name id="trusted_proxies" badge={badge('Trusted Proxies', saved.fixed_by.trusted_proxies)}>Trusted Proxies</Name>
          <Input id="trusted_proxies" value={form.trustedProxies} disabled={saved.fixed_by.trusted_proxies !== null} autoCapitalize="none" spellCheck={false} placeholder={saved.docker ? '172.16.0.0/12' : '127.0.0.1'} onChange={(e) => set('trustedProxies', e.target.value)} />
          {saved.fixed_by.trusted_proxies ? <FixedBy source={saved.fixed_by.trusted_proxies} /> : <Hint>The address or range of your reverse proxy. Separate several with commas. List only your own: a proxy on this list can tell MUM a false visitor address.</Hint>}
          <div className="space-y-2 rounded-lg border border-border/70 bg-muted/40 p-3">
            <p className={cn('text-xs break-words', cookies.ok ? 'text-muted-foreground' : 'text-amber-600 dark:text-amber-400')}>{cookies.text}</p>
            {proxyToAdd && !listsProxy(form.trustedProxies, proxyToAdd) ? <Button type="button" variant="outline" size="sm" onClick={() => set('trustedProxies', withProxy(form.trustedProxies, proxyToAdd))}>Add {proxyToAdd}</Button> : null}
            {proxyToAdd && listsProxy(form.trustedProxies, proxyToAdd) ? <Hint>Save if this is your own proxy, then restart MUM.</Hint> : null}
          </div>
        </div>

        <div className="space-y-2">
          <div className="flex items-start justify-between gap-4">
            <div className="space-y-1">
              <Name id="secure_cookies" badge={badge('Secure Cookies', saved.fixed_by.secure_cookies)}>Secure Cookies</Name>
              <Hint>Most people can leave this off: visits over https:// get secure cookies automatically, once your reverse proxy is in Trusted Proxies. Turning it on forces them for every visit, so signing in at a local http:// address stops working.</Hint>
            </div>
            <Switch id="secure_cookies" checked={form.secureCookies} disabled={saved.fixed_by.secure_cookies !== null} onCheckedChange={(on) => set('secureCookies', on)} />
          </div>
          {saved.fixed_by.secure_cookies ? <FixedBy source={saved.fixed_by.secure_cookies} /> : null}
          {form.secureCookies && !initial.secureCookies && window.location.protocol === 'http:' ? <Warning>You opened MUM with http://. After the restart you can’t sign in from this address any more, only from an https:// one.</Warning> : null}
        </div>

        <div className="space-y-3">
          <div className="flex items-start justify-between gap-4">
            <div className="space-y-1">
              <Name id="allow_frames">Allow MUM inside other websites</Name>
              <Hint>Lets a dashboard show MUM in a frame. While this is off, no other website can.</Hint>
            </div>
            <Switch id="allow_frames" checked={form.allowFrames} onCheckedChange={(on) => set('allowFrames', on)} />
          </div>
          {form.allowFrames ? (
            <div className="space-y-2 rounded-lg border bg-muted/40 p-4">
              <Label htmlFor="frame_sites">Allowed Websites</Label>
              <Input id="frame_sites" value={form.frameSites} inputMode="url" autoCapitalize="none" spellCheck={false} placeholder="dashboard.example.com" onChange={(e) => set('frameSites', e.target.value)} />
              <Hint>Only these can show MUM. Separate several with commas. People stay signed in only if the website shares MUM’s domain, such as dashboard.example.com and mum.example.com.</Hint>
              {tried && problems.frameSites ? <Problem>{problems.frameSites}</Problem> : null}
            </div>
          ) : null}
        </div>
      </Section>

      <UnsavedChangesBar dirty={dirty} saving={saving} onReset={() => { setForm(initial); setTried(false); }} formId="network-settings-form" />
    </form>
  );
};

export const AdminSettingsNetworkPage = () => {
  const { settings, loading, error, refresh } = useNetworkSettings();
  // The form starts over when a saved value changes, not when only the restart message or what MUM sees of this visit does.
  const formKey = settings ? JSON.stringify({ ...settings, restart_needed: undefined, https_detected: undefined, connected_from: undefined, proxy_trust: undefined }) : '';
  return (
    <div className="space-y-6">
      <PageHeader title="Network" description="How MUM is reached, and which proxies and websites it trusts" />
      {settings ? (
        <>
          <RestartMessage settings={settings} />
          <NetworkSettingsForm key={formKey} saved={settings} refresh={refresh} />
        </>
      ) : loading ? (
        <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="h-4 w-4" />Loading settings...</div>
      ) : (
        <div className="rounded border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">Couldn’t load the network settings: {(error as Error | undefined)?.message ?? 'Refresh the page.'}</div>
      )}
    </div>
  );
};

export default AdminSettingsNetworkPage;
