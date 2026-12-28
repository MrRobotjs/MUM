import { useSystemConfig } from '../hooks/useSystemConfig';
import { PageHeader } from '../components';
import { LiveUpdatesCard } from '../components/settings/LiveUpdatesCard';
import { LogLevelCard } from '../components/settings/LogLevelCard';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '../components/ui/card';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Spinner } from '@/components/ui/spinner'
import { faShield } from '@fortawesome/free-solid-svg-icons';

export const AdminSettingsInfoPage = () => {
  const { config, loading: configLoading, error: configError, refresh } = useSystemConfig();

  return (
    <div className="space-y-6">
      <PageHeader
        title="Info"
        description="Runtime information, the log and live updates"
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
                <span className="font-medium text-muted-foreground">MUM Version</span>
                <span className="font-mono break-all">{config.version === 'dev' ? 'Development build' : config.version}</span>
              </div>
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
                <span className="font-mono break-all">{config.database_file ?? 'Not recorded'}</span>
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
                <span className="font-mono break-all">{config.data_directory ?? 'Not recorded'}</span>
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

      {config ? <LogLevelCard level={config.log_level} fixedBy={config.log_level_fixed_by} refresh={refresh} /> : null}

      <LiveUpdatesCard />
    </div>
  );
};

export default AdminSettingsInfoPage;
