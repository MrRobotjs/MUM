import { useEffect, useState } from 'react';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { requestJson } from '../../util/apiClient';
import { useAlerts } from '../../contexts';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { ServiceIcon } from '@/components/services/ServiceIcon';
import {
  faUser,
  faServer,
  faTriangleExclamation,
  faLightbulb,
  faCopy,
  faCircleExclamation,
} from '@fortawesome/free-solid-svg-icons';

interface ServerDataDialogProps {
  open: boolean;
  onClose: () => void;
  userUuid: string | null;
}

interface UserInfo {
  username: string;
  user_uuid: string;
  user_type: string | null;
  external_user_id?: string;
  external_user_alt_id?: string;
  service_type?: string;
  server_name?: string;
}

interface ServiceData {
  server_id: number;
  server_name: string;
  service_type: string;
  raw_data: Record<string, unknown>;
  service_settings?: Record<string, unknown>;
}

interface AccountServerData {
  user_info: UserInfo;
  service_data: ServiceData[];
  has_data: boolean;
}

interface ServerDataResponse {
  data: AccountServerData;
  meta: {
    request_id: string;
  };
}

/** What each server reports for an account, as stored at the last sync. */
export const ServerDataDialog = ({ open, onClose, userUuid }: ServerDataDialogProps) => {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [serverData, setServerData] = useState<AccountServerData | null>(null);
  const { success, error: showError } = useAlerts();

  useEffect(() => {
    if (!open || !userUuid) {
      setServerData(null);
      setError(null);
      return;
    }

    const fetchServerData = async () => {
      setLoading(true);
      setError(null);
      try {
        const response = await requestJson<ServerDataResponse>(`/api/users/${userUuid}/debug`);
        setServerData(response.data);
      } catch (err) {
        setError((err as Error).message);
      } finally {
        setLoading(false);
      }
    };

    fetchServerData();
  }, [open, userUuid]);

  const handleCopyToClipboard = async () => {
    if (!serverData) return;

    const textToCopy = JSON.stringify(serverData.service_data, null, 2);
    try {
      await navigator.clipboard.writeText(textToCopy);
      success('Raw data copied to clipboard');
    } catch (err) {
      showError('Failed to copy to clipboard');
    }
  };

  return (
    <ResponsiveDialog size="lg" open={open} onOpenChange={(isOpen) => !isOpen && onClose()}
      icon={faServer}
      title="Server Data"
      description="What each server reports for this account, as stored at the last sync. Use it to look into sync problems."
      footer={[
        <Button key="close" variant="outline" onClick={onClose}>
          Close
        </Button>,
        serverData?.has_data ? (
          <Button key="copy" onClick={handleCopyToClipboard}>
            <FontAwesomeIcon icon={faCopy} className="mr-2" />
            Copy to Clipboard
          </Button>
        ) : null,
      ]}
    >

        {loading && (
          <div className="space-y-2">
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-3/4" />
            <Skeleton className="h-4 w-5/6" />
          </div>
        )}

        {error && (
          <Alert variant="destructive">
            <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {!loading && !error && serverData && (
          <div className="space-y-4">
            {/* User Info Card */}
            <div className="bg-muted/50 rounded-lg p-4 border border-border">
                <div className="flex items-start gap-3">
                  <div className="w-8 h-8 rounded-full bg-primary/20 flex items-center justify-center shrink-0 mt-0.5">
                  <FontAwesomeIcon icon={faUser} className="text-primary text-sm" />
                </div>
                <div className="flex-1">
                  <h4 className="font-medium mb-1">User Information</h4>
                  <div className="flex flex-col gap-2 text-sm">
                    {serverData.user_info.username && (
                      <div>
                        <span className="text-muted-foreground">Username:</span>{' '}
                        <span className="font-mono">{serverData.user_info.username}</span>
                      </div>
                    )}
                    <div>
                      <span className="text-muted-foreground">User UUID:</span>{' '}
                      <span className="font-mono">{serverData.user_info.user_uuid}</span>
                    </div>
                    {serverData.user_info.external_user_id && (
                      <div>
                        <span className="text-muted-foreground">
                          {serverData.user_info.service_type ? serverData.user_info.service_type.charAt(0).toUpperCase() + serverData.user_info.service_type.slice(1) : ''} User ID:
                        </span>{' '}
                        <span className="font-mono">{serverData.user_info.external_user_id}</span>
                      </div>
                    )}
                    {serverData.user_info.external_user_alt_id && (
                      <div>
                        <span className="text-muted-foreground">Alt UUID:</span>{' '}
                        <span className="font-mono text-xs">{serverData.user_info.external_user_alt_id}</span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </div>

            {serverData.has_data ? (
              <>
                {serverData.service_data.map((service) => (
                  <section key={service.server_id} className="space-y-2">
                    <h4 className="flex items-center gap-2 text-sm font-medium">
                      <ServiceIcon serviceType={service.service_type} className="size-4" />
                      {service.server_name}
                    </h4>
                    <pre className="max-h-96 overflow-auto rounded-lg border border-border bg-muted/50 p-4 text-xs text-foreground whitespace-pre-wrap wrap-break-word">
                      <code className="break-all">{JSON.stringify(service.raw_data, null, 2)}</code>
                    </pre>
                  </section>
                ))}
              </>
            ) : (
              <div className="space-y-4">
                <div className="bg-amber-500/10 rounded-lg p-8 border border-amber-500/30 text-center">
                  <div className="w-16 h-16 rounded-full bg-amber-500/20 flex items-center justify-center mx-auto mb-4">
                    <FontAwesomeIcon icon={faTriangleExclamation} className="text-amber-600 dark:text-amber-400 text-2xl" />
                  </div>
                  <h5 className="font-medium mb-2">No Raw Data Available</h5>
                  <p className="text-sm text-muted-foreground mb-4">
                    This user doesn't have stored raw service data yet. This could happen if:
                  </p>
                  <ul className="text-sm text-muted-foreground text-left max-w-md mx-auto space-y-1">
                    <li>• The user hasn't been synced from the media service</li>
                    <li>• The user was created manually without service integration</li>
                    <li>• There was an error during the last sync operation</li>
                  </ul>
                </div>

                <div className="bg-primary/10 rounded-lg p-4 border border-primary/30">
                  <div className="flex items-start gap-3">
                    <FontAwesomeIcon icon={faLightbulb} className="text-primary text-sm mt-0.5" />
                    <div>
                      <h6 className="font-medium mb-1">Suggestion</h6>
                      <p className="text-sm text-muted-foreground">
                        Try running a user sync operation to fetch and store the raw data from your media service.
                      </p>
                    </div>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}
    </ResponsiveDialog>
  );
};
