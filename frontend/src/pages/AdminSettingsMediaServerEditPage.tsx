import { appPaths, appLinks } from '../router/appLinks';
import { TofaKeyNote } from '../components/servers/TofaKeyNote';
import { serverNicknameIssue } from '../lib/serverNickname';
import { connectionFieldsKey } from '../lib/serverConnection';
import { useServerRoutes } from '../lib/serverRoutes';
import { useState, useMemo, useEffect } from 'react';
import {ServerRefreshSettings} from '../components/settings/ServerRefreshSettings';
import {ImageCacheSettings} from '../components/settings/ImageCacheSettings';
import { useNavigate, useParams } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faWifi, faCheck, faXmark, faCircleExclamation, faPaintbrush } from '@fortawesome/free-solid-svg-icons';
import { PageHeader } from '../components';
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar';
import { FormField } from '../components';
import { useServers, useServerDetail } from '../hooks/useServers';
import { useMediaServiceCapabilities, useMediaServices } from '../hooks/useMediaServices';
import { useAlerts } from '../contexts';
import { requestJson } from '../util/apiClient';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Checkbox } from '@/components/ui/checkbox';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { SERVICE_TYPES, getServiceIcon, getServicePalette } from '@/config/mediaServiceMetadata';
import { PRESET_ROLE_COLORS } from '@/components/roles/roleFormConstants';
import { getReadableTextColor } from '@/lib/themeColors';
import { useSWRConfig } from 'swr';
import { Badge as ServerBadge } from '@/components/common/Badge';
import { serverColorStyle } from '@/lib/serverColor';
import { Spinner } from '@/components/ui/spinner'

type ConnectionTestStatus = 'idle' | 'testing' | 'success' | 'error';

type ServerCapabilityFlags = {
  supportsWebsocketRefreshInterval: boolean;
  supportsOwnerUserContext: boolean;
};

type ServerFormValues = {
  server_nickname: string;
  service_type: string;
  url: string;
  api_key?: string;
  username?: string;
  password?: string;
  public_url?: string;
  jellyfin_owner_user_id?: string;
  overseerr_url?: string;
  overseerr_api_key?: string;
  overseerr_enabled?: boolean;
  is_active: boolean;
  cache_images: boolean;
  color: string;
  websocket_refresh_interval?: number;
};

const normalizeServerPayload = (
  values: ServerFormValues,
  serviceId: string,
  capabilityFlags: ServerCapabilityFlags
) => {
  const payload: Record<string, unknown> = {
    server_nickname: values.server_nickname,
    service_type: serviceId,
    url: values.url,
    public_url: values.public_url || '',
    is_active: values.is_active,
    cache_images: values.cache_images,
    color: values.color,
    overseerr_enabled: values.overseerr_enabled ?? false,
    overseerr_url: values.overseerr_url || null
  };

  if (values.api_key) {
    payload.api_key = values.api_key;
  }

  if (values.username) {
    payload.username = values.username;
  }

  if (values.password) {
    payload.password = values.password;
  }

  if (values.overseerr_api_key) {
    payload.overseerr_api_key = values.overseerr_api_key;
  }

  if (capabilityFlags.supportsWebsocketRefreshInterval) {
    payload.websocket_refresh_interval = values.websocket_refresh_interval ?? 30;
  }

  if (capabilityFlags.supportsOwnerUserContext) {
    const ownerId = values.jellyfin_owner_user_id?.trim();
    payload.jellyfin_owner_user_id = ownerId || '';
  }

  return payload;
};

export const AdminSettingsMediaServerEditPage = () => {
  const { serviceId, serverId } = useParams({ from: appPaths.serverEdit });
  const navigate = useNavigate();
  const { success, error: showError } = useAlerts();
  const { mutate } = useSWRConfig();
  const { hasCapability } = useMediaServiceCapabilities();
  const { services } = useMediaServices();
  const { refresh: refreshServers } = useServers({ serviceType: serviceId || undefined });
  const routes = useServerRoutes();
  const matchingServer = routes.settingsServerFor(serverId, serviceId);
  const numericServerId = matchingServer?.service_type === serviceId ? matchingServer.id : undefined;
  const { server, loading: serverLoading, error: serverError } = useServerDetail(numericServerId);

  const service = useMemo(() => services.find((item) => item.id === serviceId), [services, serviceId]);
  const isServiceEnabled = service?.enabled ?? server?.provider_enabled ?? true;
  const requiresUsernamePasswordAuth = hasCapability(serviceId, 'auth.username_password');
  const supportsWebsocketRefreshInterval = hasCapability(serviceId, 'sessions.websocket.refresh_interval');
  const supportsOwnerUserContext = hasCapability(serviceId, 'auth.owner_user_context');
  const supportsOverseerr = hasCapability(serviceId, 'integrations.overseerr');

  const [values, setValues] = useState<ServerFormValues>({
    server_nickname: '',
    service_type: serviceId || 'plex',
    url: '',
    api_key: '',
    username: '',
    password: '',
    public_url: '',
    jellyfin_owner_user_id: '',
    overseerr_url: '',
    overseerr_api_key: '',
    overseerr_enabled: false,
    is_active: true,
    cache_images: true,
    color: '',
    websocket_refresh_interval: 30,
  });

  // The values as saved: the save bar shows while the form differs from them.
  const [baseline, setBaseline] = useState<ServerFormValues | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [clearingImages, setClearingImages] = useState(false);
  const [imageCacheRefresh, setImageCacheRefresh] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [nicknameError, setNicknameError] = useState('');
  // A result belongs to the connection fields it tested, so it holds until one
  // of them changes and a result for older fields is never shown.
  const [connectionTest, setConnectionTest] = useState<{ status: ConnectionTestStatus; key: string }>({ status: 'idle', key: '' });
  const connectionTestStatus: ConnectionTestStatus = connectionTest.key === connectionFieldsKey(values) ? connectionTest.status : 'idle';
  const [activeTab, setActiveTab] = useState<'details' | 'overseerr'>('details');

  useEffect(() => {
    if (server) {
      const loaded: ServerFormValues = {
        server_nickname: server.server_nickname,
        service_type: server.service_type,
        url: server.url,
        api_key: '',
        username: '',
        password: '',
        public_url: server.public_url || '',
        jellyfin_owner_user_id: server.jellyfin_owner_user_id || '',
        overseerr_url: server.overseerr_url || '',
        overseerr_api_key: '',
        overseerr_enabled: server.overseerr_enabled ?? false,
        is_active: server.is_active,
        cache_images: server.cache_images,
        color: server.color || '',
        websocket_refresh_interval:
          supportsWebsocketRefreshInterval
            ? server.websocket_refresh_interval ?? 30
            : undefined,
      };
      setValues(loaded);
      setBaseline(loaded);
    }
  }, [server, supportsWebsocketRefreshInterval]);

  const dirty = baseline !== null && JSON.stringify(values) !== JSON.stringify(baseline);
  // The test sends only what the form holds, not the saved key, so it can run
  // once an address, key or Overseerr field has changed and a key is entered.
  const connectionChanged = baseline !== null && connectionFieldsKey(values) !== connectionFieldsKey(baseline);
  const canTestConnection = connectionChanged && Boolean(values.api_key);
  const connectionTestHint = !connectionChanged
    ? 'Change the address, key or Overseerr settings to test them before saving.'
    : !canTestConnection
      ? 'Enter the API key to test the changed settings.'
      : 'Checks the address and credentials above without saving them.';
  const backToService = () => navigate(appLinks.mediaService(serviceId));
  // After a save the page goes back to the service once the bar has gone, so
  // leaving isn't held as unsaved.
  useEffect(() => {
    if (leaving && !dirty) backToService();
  }, [leaving, dirty]);

  const handleTestConnection = async () => {
    const key = connectionFieldsKey(values);
    const setConnectionTestStatus = (status: ConnectionTestStatus) => setConnectionTest({ status, key });
    setConnectionTestStatus('testing');
    setError(null);

    try {
      if (requiresUsernamePasswordAuth && (!values.username?.trim() || !values.password)) {
        setConnectionTestStatus('error');
        showError('This provider requires both username and password.');
        return;
      }

      const testData: any = {
        name: values.server_nickname,
        url: values.url,
        service_type: values.service_type,
      };

      if (values.api_key) {
        testData.api_key = values.api_key;
      }

      if (values.username) {
        testData.username = values.username;
      }

      if (values.password) {
        testData.password = values.password;
      }

      if (values.overseerr_enabled) {
        testData.overseerr_enabled = true;
        testData.overseerr_url = values.overseerr_url || '';
        testData.overseerr_api_key = values.overseerr_api_key || '';
      }

        const response = await requestJson<any>(`/api/providers/${values.service_type}/test-connection`, {
          method: 'POST',
          body: JSON.stringify(testData),
        });

        const payload = response?.data || response;

        if (payload?.success) {
          let message = payload.message || 'Connection successful';

          if (payload.overseerr) {
            if (payload.overseerr.success) {
              message += ` | Overseerr: ${payload.overseerr.message}`;
              if (payload.overseerr.linked_users && payload.overseerr.linked_users.length > 0) {
                const linkedCount = payload.overseerr.linked_users.filter((u: any) => u.is_linked).length;
                message += ` (${linkedCount} users linked)`;
              }
            } else {
              setConnectionTestStatus('error');
              showError(`Overseerr connection failed: ${payload.overseerr.message || 'Unknown error'}`);
              return;
            }
          }

          setConnectionTestStatus('success');
          success(message);
        } else {
          setConnectionTestStatus('error');
          showError(`Connection test failed: ${payload?.message || 'Unknown error'}`);
        }
    } catch (err) {
      setConnectionTestStatus('error');
      showError(`Error testing connection: ${(err as Error).message}`);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const issue = serverNicknameIssue(values.server_nickname);
    if (issue && values.server_nickname !== baseline?.server_nickname) { setNicknameError(issue); return; }
    setNicknameError('');

    if (requiresUsernamePasswordAuth) {
      const hasUsername = Boolean(values.username?.trim());
      const hasPassword = Boolean(values.password);
      if (hasUsername !== hasPassword) {
        showError('Provide both username and password, or leave both blank to keep existing credentials.');
        return;
      }
    }

    if (supportsWebsocketRefreshInterval) {
      const interval = values.websocket_refresh_interval ?? 30;
      if (!Number.isFinite(interval) || interval < 2 || interval > 300) {
        showError('WebSocket refresh interval must be between 2 and 300 seconds.');
        return;
      }
    }

    const payload = normalizeServerPayload(values, serviceId, {
      supportsWebsocketRefreshInterval,
      supportsOwnerUserContext,
    });

    try {
      setSubmitting(true);
      await requestJson(`/api/servers/${numericServerId}`, {
        method: 'PATCH',
        body: JSON.stringify(payload)
      });
      success(`Server "${values.server_nickname}" updated`);
      await Promise.all([refreshServers(), routes.refresh(), mutate(key => typeof key === 'string' && key.startsWith('/api/servers?'))]);
      setBaseline(values);
      setLeaving(true);
    } catch (err) {
      const message = (err as Error).message || 'Failed to save server';
      if (message.includes('nickname') || message.includes('Nickname')) setNicknameError(message);
      setError(message);
      showError(`Failed to save server: ${(err as Error).message}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleFieldChange = (field: keyof ServerFormValues, value: any) => {
    setValues((prev) => {
      const updated: ServerFormValues = { ...prev, [field]: value };

      if (field === 'service_type') {
        if (hasCapability(String(value), 'auth.username_password')) {
          updated.api_key = '';
        }
        if (hasCapability(String(value), 'sessions.websocket.refresh_interval')) {
          if (!updated.websocket_refresh_interval || updated.websocket_refresh_interval < 2) {
            updated.websocket_refresh_interval = 30;
          }
        } else {
          updated.websocket_refresh_interval = undefined;
        }
      }

      if (field === 'websocket_refresh_interval') {
        updated.websocket_refresh_interval = Number(value);
      }

      return updated;
    });
  };


  if (serverLoading || routes.loading) {
    return (
      <div className="space-y-6">
        <PageHeader
          title="Loading..."
          description="Fetching server details"
        />
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner className="size-4 text-muted-foreground" />
          Loading server details...
        </div>
      </div>
    );
  }

  if (serverError || !server) {
    return (
      <div className="space-y-6">
        <Button variant="ghost" onClick={backToService}>
          ← Back
        </Button>
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Server not found</AlertTitle>
          <AlertDescription>
            {serverError ? (serverError as Error).message : 'The requested server could not be found.'}
          </AlertDescription>
        </Alert>
      </div>
    );
  }

  const getTestButtonContent = () => {
    if (connectionTestStatus === 'testing') {
      return (
        <>
          <Spinner className="size-4" />
          Testing...
        </>
      );
    }
    if (connectionTestStatus === 'success') {
      return (
        <>
          <FontAwesomeIcon icon={faCheck} className="size-4" />
          Connection Successful
        </>
      );
    }
    if (connectionTestStatus === 'error') {
      return (
        <>
          <FontAwesomeIcon icon={faXmark} className="size-4" />
          Connection Failed
        </>
      );
    }
    return (
      <>
        <FontAwesomeIcon icon={faWifi} className="size-4" />
        Test Connection
      </>
    );
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Edit Server: ${server.server_nickname}`}
        description={`Modify settings for this ${service?.name || serviceId} server`}
      />

      <form id="server-edit-form" onSubmit={handleSubmit} className="space-y-6">
        {error && (
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertTitle>Error</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <Tabs value={activeTab} onValueChange={(value) => setActiveTab(value as 'details' | 'overseerr')}>
          <TabsList className="w-full justify-start">
            <TabsTrigger value="details">Details</TabsTrigger>
            {supportsOverseerr && (
              <TabsTrigger value="overseerr">Overseerr</TabsTrigger>
            )}
          </TabsList>

          <TabsContent value="details" className="mt-6">
            <Card>
              <CardContent>
                <div className="space-y-4">
                  <FormField id="server_nickname" label="Server Nickname" required>
                    <Input
                      id="server_nickname"
                      type="text"
                      maxLength={100}
                      value={values.server_nickname}
                      onChange={(e) => { setNicknameError(''); setValues({ ...values, server_nickname: e.target.value }); }}
                    aria-invalid={Boolean(nicknameError)}
                    aria-describedby="server-nickname-help"
                      required
                      placeholder="My Plex Server"
                    />
                    <p id="server-nickname-help" className={nicknameError ? "text-xs text-destructive mt-1" : "text-xs text-muted-foreground mt-1"}>
                      {nicknameError || 'Letters, numbers, spaces, hyphens, underscores and + are allowed. Spaces become hyphens in the URL.'}
                    </p>
                  </FormField>

                  <div className="space-y-3">
                    <Label htmlFor="server-color">Server Color</Label>
                    <div className="flex flex-wrap items-start gap-3">
                      <button type="button" onClick={() => setValues({...values, color: ''})} aria-pressed={!values.color} title="Default server color" className="flex size-16 items-center justify-center rounded-md border border-transparent" style={{backgroundColor: `var(--color-${values.service_type})`}}>{!values.color && <FontAwesomeIcon icon={faCheck} className="size-6 text-white drop-shadow-sm" />}<span className="sr-only">Default server color</span></button>
                      <div className="relative flex size-16 items-center justify-center rounded-md border border-border" style={{backgroundColor: values.color || '#3b82f6'}}>
                        <FontAwesomeIcon icon={faPaintbrush} className="absolute right-1 top-1 size-4 drop-shadow-md" style={{color: getReadableTextColor(values.color || '#3b82f6')}} />
                        <Input id="server-color" type="color" value={values.color || '#3b82f6'} onChange={event => setValues({...values, color: event.target.value})} className="absolute inset-0 h-full w-full cursor-pointer opacity-0" aria-label="Choose server color" />
                      </div>
                      <div className="grid grid-cols-10 gap-1.5 pt-0.5">
                        {PRESET_ROLE_COLORS.map(preset => <button key={preset.hex} type="button" title={preset.label} aria-label={preset.label} aria-pressed={values.color.toLowerCase() === preset.hex.toLowerCase()} onClick={() => setValues({...values, color: preset.hex})} className="flex size-7 items-center justify-center rounded-md transition-transform hover:scale-110" style={{backgroundColor: preset.hex}}>{values.color.toLowerCase() === preset.hex.toLowerCase() && <FontAwesomeIcon icon={faCheck} className="size-4" style={{color: getReadableTextColor(preset.hex)}} />}</button>)}
                      </div>
                    </div>
                    <div className="flex items-center gap-2 text-sm"><span className="text-muted-foreground">Preview</span><span style={serverColorStyle(values.service_type, values.color)}><ServerBadge color={getServicePalette(values.service_type).avatar} icon={getServiceIcon(values.service_type, 'size-3')} hover={false}>{values.server_nickname || 'Server'}</ServerBadge></span></div>
                  </div>

                  <div className="space-y-2">
                    <div className="flex items-center gap-2">
                      <Checkbox id="cache_images" checked={values.cache_images} onCheckedChange={checked => setValues({...values, cache_images: checked === true})}/>
                      <Label htmlFor="cache_images">Cache images</Label>
                    </div>
                    <p className="text-xs text-muted-foreground">Keep images on disk to reduce requests and retain them after MUM restarts.</p>
                    <Button type="button" variant="outline" disabled={clearingImages} onClick={async()=>{setClearingImages(true); try {await requestJson(`/api/servers/${numericServerId}/image-cache/clear`,{method:'POST',retryAuthentication:false});setImageCacheRefresh(n=>n+1);success('Image cache cleared');} catch {showError('Could not clear the image cache.');} finally {setClearingImages(false);}}}>{clearingImages ? 'Clearing...' : 'Clear image cache'}</Button>
                    {numericServerId && <ImageCacheSettings serverId={numericServerId} refreshKey={imageCacheRefresh} />}
                  </div>

                  <FormField id="service_type" label="Service Type" required>
                    <div className="flex h-9 w-full items-center justify-between rounded-md border border-input bg-transparent px-3 py-1 text-base shadow-xs md:text-sm">
                      <span className="text-sm">
                        {SERVICE_TYPES.find((type) => type.value === values.service_type)?.label ?? values.service_type}
                      </span>
                      <Badge variant="secondary">Locked</Badge>
                    </div>
                  </FormField>

                  <FormField id="url" label="Server URL" required>
                    <Input
                      id="url"
                      type="url"
                      value={values.url}
                      onChange={(e) => handleFieldChange('url', e.target.value)}
                      required
                      placeholder="https://plex.example.com:32400"
                    />
                  </FormField>

                  {requiresUsernamePasswordAuth ? (
                    <>
                      <FormField id="username" label="Username">
                        <Input
                          id="username"
                          type="text"
                          value={values.username ?? ''}
                          onChange={(e) => handleFieldChange('username', e.target.value)}
                          placeholder="Enter username"
                        />
                      </FormField>
                      <FormField id="password" label="Password">
                        <Input
                          id="password"
                          type="password"
                          value={values.password ?? ''}
                          onChange={(e) => handleFieldChange('password', e.target.value)}
                          placeholder="••••••••"
                        />
                        <p className="text-xs text-muted-foreground mt-1">
                          Leave both fields blank to keep existing credentials
                        </p>
                      </FormField>
                    </>
                  ) : (
                    <FormField id="api_key" label="API Key">
                      <Input
                        id="api_key"
                        type="password"
                        value={values.api_key}
                        onChange={(e) => handleFieldChange('api_key', e.target.value)}
                        placeholder="••••••••"
                      />
                      <p className="text-xs text-muted-foreground mt-1">
                        Leave blank to keep existing key
                      </p>
                      {values.service_type === 'tofa' && <TofaKeyNote />}
                    </FormField>
                  )}

                  {supportsOwnerUserContext ? (
                    <FormField
                      id="jellyfin_owner_user_id"
                      label="Owner ID (Optional)"
                      description="Jellyfin app tokens are not user-scoped. Provide the owner user ID to enable Owner role detection."
                    >
                      <Input
                        id="jellyfin_owner_user_id"
                        type="text"
                        value={values.jellyfin_owner_user_id ?? ''}
                        onChange={(e) => handleFieldChange('jellyfin_owner_user_id', e.target.value)}
                        placeholder="e.g. 811aef0f3fed4fccbaf491c3715acabb"
                      />
                    </FormField>
                  ) : null}

                  <FormField id="public_url" label="Public URL (Optional)">
                    <Input
                      id="public_url"
                      type="url"
                      value={values.public_url}
                      onChange={(e) => setValues({ ...values, public_url: e.target.value })}
                      placeholder="https://public.example.com"
                    />
                  </FormField>

                  {supportsWebsocketRefreshInterval ? (
                    <div className="rounded-lg border border-border bg-muted/40 p-4 space-y-2">
                      <FormField
                        id="websocket_refresh_interval"
                        label="WebSocket refresh interval (seconds)"
                        description="How often to re-sync live playback progress while using Plex WebSocket updates."
                      >
                        <Input
                          id="websocket_refresh_interval"
                          type="number"
                          min={2}
                          max={300}
                          step={1}
                          value={values.websocket_refresh_interval ?? 30}
                          onChange={(e) => handleFieldChange('websocket_refresh_interval', Number(e.target.value))}
                        />
                      </FormField>
                      <p className="text-xs text-muted-foreground">
                        Lower intervals can make progress jump backward or forward because Plex periodically reports inconsistent
                        timestamps when polled too frequently.
                      </p>
                    </div>
                  ) : null}

                  <div className="flex flex-wrap items-center gap-3">
                    <Button
                      variant={connectionTestStatus === 'success' ? 'default' : connectionTestStatus === 'error' ? 'destructive' : 'outline'}
                      onClick={handleTestConnection}
                      disabled={!canTestConnection || connectionTestStatus === 'testing' || submitting}
                      type="button"
                      size="sm"
                    >
                      {getTestButtonContent()}
                    </Button>
                    <span className="text-xs text-muted-foreground">{connectionTestHint}</span>
                  </div>

                  <FormField id="is_active" label="Status">
                    <div className="flex flex-col gap-1">
                      <div className="flex items-center gap-3">
                        <Switch
                          id="is_active"
                          checked={values.is_active}
                          onCheckedChange={(checked) => setValues({ ...values, is_active: checked })}
                          disabled={!isServiceEnabled}
                        />
                        <Label htmlFor="is_active" className="cursor-pointer">
                          Active
                        </Label>
                      </div>
                      {!isServiceEnabled ? (
                        <p className="text-xs text-muted-foreground">
                          Enable this media service to change server status.
                        </p>
                      ) : null}
                    </div>
                  </FormField>
                </div>
              </CardContent>
            </Card>
          </TabsContent>

          {supportsOverseerr && (
            <TabsContent value="overseerr" className="mt-6">
              <Card>
                <CardContent>
                  <div className="space-y-4">
                    <FormField id="overseerr_enabled" label="Overseerr Integration">
                      <div className="flex items-center gap-3">
                        <Switch
                          id="overseerr_enabled"
                          checked={values.overseerr_enabled ?? false}
                          onCheckedChange={(checked) => setValues({ ...values, overseerr_enabled: checked })}
                        />
                        <Label htmlFor="overseerr_enabled" className="cursor-pointer">
                          Enable Overseerr integration
                        </Label>
                      </div>
                      <p className="text-xs text-muted-foreground mt-1">
                        Link this server to Overseerr for request management
                      </p>
                    </FormField>

                    {values.overseerr_enabled && (
                      <>
                        <FormField id="overseerr_url" label="Overseerr URL" required>
                          <Input
                            id="overseerr_url"
                            type="url"
                            value={values.overseerr_url}
                            onChange={(e) => setValues({ ...values, overseerr_url: e.target.value })}
                            placeholder="https://overseerr.example.com"
                          />
                        </FormField>

                        <FormField id="overseerr_api_key" label="Overseerr API Key" required>
                          <Input
                            id="overseerr_api_key"
                            type="password"
                            value={values.overseerr_api_key}
                            onChange={(e) => setValues({ ...values, overseerr_api_key: e.target.value })}
                            placeholder={server?.has_overseerr_api_key ? '••••••••' : 'Overseerr API key'}
                          />
                          <p className="text-xs text-muted-foreground mt-1">
                            Leave blank to keep existing key
                          </p>
                        </FormField>
                      </>
                    )}
                  </div>
                </CardContent>
              </Card>
            </TabsContent>
          )}
        </Tabs>

        <UnsavedChangesBar dirty={dirty} saving={submitting} onReset={() => baseline && setValues(baseline)} formId="server-edit-form" />
      </form>
      <ServerRefreshSettings serverId={numericServerId!} />
    </div>
  );
};

export default AdminSettingsMediaServerEditPage;
