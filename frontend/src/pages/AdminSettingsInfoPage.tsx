import {formatTaskInterval} from '../lib/scheduledTaskDisplay';
import {useActivityMonitoring} from '../hooks/useActivityMonitoring';
import type {MonitorTask} from '../lib/activityMonitoring';
import {isSocketConnected, providerSocketSubscriptions, socketMonitoringStatus} from '../lib/providerSocketDetails';
import {getServiceBadgeClass, getServiceIcon} from '../config/mediaServiceMetadata';
import {useServers} from '../hooks/useServers';
import {serverColorStyle} from '../lib/serverColor';
import { useAccountDisplay } from '../hooks/useAccountDisplay';
import { useState, useEffect } from 'react';
import { useScheduledTasks } from '../hooks/useScheduledTasks';
import { useSystemConfig } from '../hooks/useSystemConfig';
import { PageHeader } from '../components';
import { NextRunCells, TaskState } from '../components/settings/NextRunCells';
import { Button } from '../components/ui/button';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '../components/ui/card';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Spinner } from '@/components/ui/spinner'
import {
  faShield,
  faClock,
  faPlug
} from '@fortawesome/free-solid-svg-icons';

export const AdminSettingsInfoPage = () => {
  const {servers: colorServers} = useServers();
  const activity = useActivityMonitoring();
  const { current: displaySettings } = useAccountDisplay();
  const { loading:tasksLoading,error:tasksError,runtimeAvailable,checkpointError } = useScheduledTasks();
  const maintenanceState = tasksError || tasksLoading ? 'unavailable' : runtimeAvailable ? 'active' : 'inactive';
  const { config, loading: configLoading, error: configError } = useSystemConfig();
  const [socketSelection, setSocketSelection] = useState<{id:string;actor:string;token:string}|null>(null);
  const socketTask:MonitorTask|undefined = !activity.error && socketSelection && socketSelection.actor === activity.actor && socketSelection.token === activity.sessionToken ? activity.snapshot?.tasks.find(task=>task.server_id===socketSelection?.id) : undefined;

  useEffect(()=>{setSocketSelection(null)},[activity.actor,activity.sessionToken]);


  return (
    <div className="space-y-6">
      <PageHeader
        title="Info"
        description="Runtime information and background checks"
      />

      {/* MUM Configuration Section */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faShield} className="size-5 text-primary" />
            </div>
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">MUM Configuration</CardTitle>
              <CardDescription>System information and configuration details</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {configLoading ? (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Spinner className="size-4 text-muted-foreground" />
              Loading configuration...
            </div>
          ) : !config ? (
            <div className="text-sm text-muted-foreground">{configError ? 'Could not load runtime information. Refresh the page.' : 'Configuration not available'}</div>
          ) : (
            <div className="grid grid-cols-1 gap-3 text-sm md:grid-cols-2">
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Build Status</span>
                <span className="font-mono">{config.build_modified === null ? 'Not recorded' : config.build_modified ? 'Modified workspace build' : 'Clean workspace build'}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Build Revision</span>
                <span className="font-mono">{config.build_revision ?? 'Not recorded'}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Database Location</span>
                <span className="font-mono break-all">{config.database_file ?? 'Owner only'}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Database Type</span>
                <span className="font-mono">{config.database_type ?? 'Unknown'}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Log Storage</span>
                <span className="font-mono break-all">{config.log_storage}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Application Data Directory</span>
                <span className="font-mono break-all">{config.data_directory ?? 'Owner only'}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Platform</span>
                <span className="font-mono">{config.platform}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">System Timezone</span>
                <span className="font-mono">{config.timezone} (UTC offset {config.timezone_offset_seconds / 3600}h)</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Go Version</span>
                <span className="font-mono">{config.go_version}</span>
              </div>
              <div className="flex flex-col gap-1">
                <span className="font-medium text-muted-foreground">Database Version</span>
                <span className="font-mono">{config.database_version}</span>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Scheduled Tasks Section */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faClock} className="size-5 text-primary" />
            </div>
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Background checks</CardTitle>
              <CardDescription>{checkpointError?'A scheduler checkpoint failed. Refresh and inspect the jobs.':runtimeAvailable?'Checks MUM runs on its own. Refreshing users and libraries is on the Jobs page.':'Scheduler is stopped; saved configuration applies when it starts.'}</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
            <div className="rounded-md border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Task Name</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Interval</TableHead>
                  <TableHead>Next Run In</TableHead>
                  <TableHead className="max-md:hidden">Next Run Time</TableHead>
                </TableRow>
              </TableHeader>
                <TableBody>
                  {activity.error ? <TableRow><TableCell colSpan={5}>Activity monitoring status is unavailable. <Button variant="outline" onClick={() => void activity.refresh().catch(() => {})}>Refresh monitoring</Button></TableCell></TableRow> : activity.loading ? <TableRow><TableCell colSpan={5}>Loading activity monitoring...</TableCell></TableRow> : activity.snapshot?.tasks.slice().sort((a, b) => a.provider.localeCompare(b.provider) || a.server_name.localeCompare(b.server_name)).map(task => <TableRow key={`activity-${task.server_id}`} className="cursor-pointer hover:bg-muted/50" onClick={()=>{if(activity.actor&&activity.sessionToken)setSocketSelection({id:task.server_id,actor:activity.actor,token:activity.sessionToken})}}>
                    <TableCell className="min-w-36 whitespace-normal md:whitespace-nowrap"><div className="flex flex-wrap items-center gap-2"><button type="button" className="text-left hover:underline focus-visible:ring-2 ring-sidebar-ring" onClick={event=>{event.stopPropagation();if(activity.actor&&activity.sessionToken)setSocketSelection({id:task.server_id,actor:activity.actor,token:activity.sessionToken})}}>Check for active sessions</button><span style={serverColorStyle(task.provider, colorServers.find(server => String(server.id) === String(task.server_id))?.color)} className={`inline-flex items-center gap-1 rounded-full border px-2 py-1 text-xs font-semibold ${getServiceBadgeClass(task.provider)}`}>{getServiceIcon(task.provider, 'size-3')}<span className="sr-only">{task.provider}: </span>{task.server_name}</span></div></TableCell>
                    <TableCell><TaskState state={isSocketConnected(task)?'active':'inactive'} label="WebSocket" />{socketMonitoringStatus(task)==='HTTP fallback' && <div className="text-xs text-muted-foreground">HTTP fallback</div>}</TableCell>
                    <TableCell>{task.socket_enabled ? 'N/A' : task.state==='scheduled'||task.state==='running' ? `${formatTaskInterval(task.interval_seconds)} (HTTP)` : 'N/A'}</TableCell><NextRunCells value={!task.socket_enabled && (task.state==='scheduled'||task.state==='running') ? task.next_run_at : null} display={displaySettings?.display} />
                  </TableRow>)}
                  <TableRow><TableCell className="min-w-36 whitespace-normal md:whitespace-nowrap">Check local account expiry</TableCell><TableCell><TaskState state={maintenanceState}/></TableCell><TableCell>Every second</TableCell><TableCell>Within a second</TableCell><TableCell className="max-md:hidden">Within a second</TableCell></TableRow>
                  <TableRow><TableCell className="min-w-36 whitespace-normal md:whitespace-nowrap">Check service account expiry</TableCell><TableCell><TaskState state={maintenanceState}/></TableCell><TableCell>Every second</TableCell><TableCell>Within a second</TableCell><TableCell className="max-md:hidden">Within a second</TableCell></TableRow>
                  <TableRow><TableCell className="min-w-36 whitespace-normal md:whitespace-nowrap">Check server health</TableCell><TableCell><TaskState state={maintenanceState}/></TableCell><TableCell>15s sweep</TableCell><TableCell>Not recorded</TableCell><TableCell className="max-md:hidden">Not recorded</TableCell></TableRow>
                </TableBody>
              </Table>
            </div>
        </CardContent>
      </Card>

      <ResponsiveDialog icon={faPlug} open={socketSelection!==null} onOpenChange={open=>{if(!open)setSocketSelection(null)}} title="WebSocket details" description="Provider connection and session notifications" footer={<Button variant="outline" onClick={()=>setSocketSelection(null)}>Close</Button>}>
        {socketTask ? <div className="space-y-4">
          <div className="rounded-lg border bg-muted/30 p-4 space-y-2">
            <p className="font-semibold">{socketTask.server_name} ({socketTask.provider})</p>
            <div className="text-sm">Status: <TaskState state={isSocketConnected(socketTask)?'active':'inactive'} label="WebSocket" />{socketMonitoringStatus(socketTask)==='HTTP fallback' && <span className="text-muted-foreground"> · HTTP fallback</span>}</div>
            <p className="text-sm text-muted-foreground">Socket: {socketTask.socket_state}{socketTask.socket_error ? ` (${socketTask.socket_error})` : ''}</p>
          </div>
          <div className="rounded-lg border bg-muted/30 p-4 space-y-3">
            <h3 className="font-semibold text-sm uppercase tracking-wide text-muted-foreground">Provider subscription</h3>
            <p className="text-sm">{providerSocketSubscriptions(socketTask).subscription}</p>
            <p className="text-xs text-muted-foreground">MUM accepts these notification types; this is not a list of messages currently being received.</p>
            <div className="flex flex-wrap gap-2">{providerSocketSubscriptions(socketTask).events.map(event=><span key={event} className="inline-flex items-center rounded-full bg-primary/10 px-3 py-1 text-xs text-primary">{event}</span>)}</div>
          </div>
        </div> : <p className="text-sm text-muted-foreground">Current socket status is unavailable. Refresh monitoring to try again.</p>}
      </ResponsiveDialog>

    </div>
  );
};

export default AdminSettingsInfoPage;
