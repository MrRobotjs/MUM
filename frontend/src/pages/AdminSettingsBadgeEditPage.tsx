import { useMemo } from 'react';
import { useNavigate, useParams } from '@tanstack/react-router';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faArrowLeft, faCircleExclamation, faPen } from '@fortawesome/free-solid-svg-icons';
import { useSWRConfig } from 'swr';
import { Button } from '@/components/ui/button';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Spinner } from '@/components/ui/spinner';
import { RoleLookForm, type LookValues } from '@/components/roles/RoleLookForm';
import { resolveCssVarHex } from '@/lib/themeColors';
import { useAlerts, useTheme } from '../contexts';
import { BADGE_CATALOG_KEY, serviceLabel, useBadgeCatalog } from '../hooks/useBadgeCatalog';
import { changeBadgeLook, type BadgeStyle } from '../lib/serviceBadges';

const badgeText = {
  heading: 'Visual Display',
  headingDescription: 'Customize how this badge appears on accounts',
  settings: 'Badge Settings',
  settingsDescription: 'Update the badge name, colors, and icon style.',
  name: 'Badge Name',
  namePlaceholder: 'Downloads',
  color: 'Badge Color',
};

export const AdminSettingsBadgeEditPage = () => {
  const { serviceType, badge } = useParams({ from: '/admin/settings/badges/$serviceType/$badge' });
  const navigate = useNavigate();
  const { success, error: showError } = useAlerts();
  const { theme } = useTheme();
  const { mutate } = useSWRConfig();
  const { data: catalog, isLoading } = useBadgeCatalog();
  const look = catalog?.services.find((s) => s.serviceType === serviceType)?.badges.find((b) => b.badge === badge);
  // A badge without its own colour follows each server's colour; the
  // service's colour stands in for it here.
  const serviceHex = useMemo(() => resolveCssVarHex(`--color-${serviceType}`, '#808080'), [serviceType, theme]);
  const back = () => navigate({ to: '/admin/settings/badges' });

  if (isLoading) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Spinner className="size-4 text-muted-foreground" />
        Loading badge...
      </div>
    );
  }
  if (!catalog || !look) {
    return (
      <div className="space-y-6">
        <Alert variant="destructive">
          <FontAwesomeIcon icon={faCircleExclamation} className="h-4 w-4" />
          <AlertTitle>Badge unavailable</AlertTitle>
          <AlertDescription>Read saved badges to refresh the list.</AlertDescription>
        </Alert>
        <Button onClick={back} variant="outline">
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Badges
        </Button>
      </div>
    );
  }

  const saved: LookValues = { name: look.name, description: look.description ?? '', color: look.color, icon: look.icon ?? '', badge_style: look.badge_style };
  const save = async (values: LookValues) => {
    try {
      const fresh = await changeBadgeLook(catalog, serviceType, look.badge, {
        name: values.name.trim(), description: values.description.trim() || null, color: values.color, icon: values.icon.trim() || null, badge_style: values.badge_style as BadgeStyle,
      });
      await mutate(BADGE_CATALOG_KEY, fresh, { revalidate: false });
      success('Badge updated successfully');
    } catch (err) {
      showError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center">
        <Button variant="ghost" size="sm" onClick={back}>
          <FontAwesomeIcon icon={faArrowLeft} className="mr-2 size-4" />
          Back to Badges
        </Button>
      </div>
      <div className="flex items-center gap-4">
        <div className="flex size-12 shrink-0 items-center justify-center rounded-full bg-primary/20">
          <FontAwesomeIcon icon={faPen} className="size-5 text-primary" />
        </div>
        <div>
          <h1 className="text-2xl font-bold">Edit Badge</h1>
          <p className="text-sm text-muted-foreground">
            How <strong>{look.name}</strong> looks on {serviceLabel(serviceType)} accounts
          </p>
        </div>
      </div>
      <RoleLookForm
        key={`${serviceType}:${look.badge}:${catalog.revision}`}
        formId="badge-display-form"
        text={badgeText}
        saved={saved}
        canSave={catalog.canEdit}
        defaultColor={{ hex: serviceHex, label: 'Server color', value: null }}
        onSave={save}
      />
    </div>
  );
};

export default AdminSettingsBadgeEditPage;
