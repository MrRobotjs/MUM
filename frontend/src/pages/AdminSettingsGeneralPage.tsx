import { useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faGear } from '@fortawesome/free-solid-svg-icons';

import { useGeneralSettings, type GeneralSettings } from '../hooks/useSettings';
import { PageHeader } from '../components';
import { PageLink } from '../components/common/PageLink';
import { requestJson } from '../util/apiClient';
import { useAlerts } from '../contexts';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '../components/ui/card';
import { Spinner } from '@/components/ui/spinner'
import { UnsavedChangesBar } from '../components/common/UnsavedChangesBar';

const buildGeneralFormValues = (settings: GeneralSettings | null): GeneralSettings => ({
  app_name: '',
  ...(settings ?? {}),
});

type GeneralSettingsFormProps = {
  initialValues: GeneralSettings;
  refresh: () => Promise<unknown>;
};

// The General page is one form, saved from the save bar.
const GeneralSettingsForm = ({ initialValues, refresh }: GeneralSettingsFormProps) => {
  const { success, error: showError } = useAlerts();
  const [formValues, setFormValues] = useState<GeneralSettings>(initialValues);
  const [submitting, setSubmitting] = useState(false);
  // Changed when the form differs from what's saved; changing a field back clears it.
  const hasChanges = formValues.app_name !== initialValues.app_name;

  const handleChange = (field: keyof GeneralSettings, value: string) => {
    setFormValues((prev) => ({ ...prev, [field]: value }));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    try {
      await requestJson('/api/settings/general', {
        method: 'PATCH',
        body: JSON.stringify({ app_name: formValues.app_name }),
      });
      await refresh();
      success('Settings saved');
    } catch (err) {
      showError(`Couldn’t save the general settings: ${(err as Error).message}`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleReset = () => {
    setFormValues(initialValues);
  };

  return (
    <form id="general-settings-form" onSubmit={handleSubmit} className="space-y-6">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faGear} className="size-5 text-primary" />
            </div>
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Application</CardTitle>
              <CardDescription>Set the basics that users see across the app</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="app_name">
              Application Name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="app_name"
              type="text"
              value={formValues.app_name}
              onChange={(e) => handleChange('app_name', e.target.value)}
              required
              placeholder="Multimedia User Manager"
            />
            <p className="text-xs text-muted-foreground">
              Displayed in the header and page titles
            </p>
          </div>

          <p className="text-sm text-muted-foreground">
            The Public Address is under <PageLink to="/admin/settings/network" className="font-medium text-primary hover:underline">System → Network</PageLink>, and how long people stay signed in is under <PageLink to="/admin/settings/users/general" className="font-medium text-primary hover:underline">Users → General</PageLink>.
          </p>
        </CardContent>
      </Card>

      <UnsavedChangesBar dirty={hasChanges} saving={submitting} onReset={handleReset} formId="general-settings-form" />
    </form>
  );
};

export const AdminSettingsGeneralPage = () => {
  const { settings, loading, error, refresh } = useGeneralSettings();

  if (loading) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Spinner className="h-4 w-4" />
        Loading settings...
      </div>
    );
  }

  if (error) {
    return (
      <div className="rounded border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive">
        Failed to load settings: {(error as Error).message}
      </div>
    );
  }

  const settingsKey = settings ? JSON.stringify(settings) : 'empty';
  const initialValues = buildGeneralFormValues(settings);

  return (
    <div className="space-y-6">
      <PageHeader
        title="General Settings"
        description="Configure application-wide settings"
      />
      <GeneralSettingsForm key={settingsKey} initialValues={initialValues} refresh={refresh} />
    </div>
  );
};

export default AdminSettingsGeneralPage;
