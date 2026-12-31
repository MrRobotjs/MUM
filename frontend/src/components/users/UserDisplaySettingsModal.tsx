import { useState, useEffect } from 'react';
import { useAlerts } from '../../contexts/AlertContext';
import { Switch } from '../ui/switch';
import { Label } from '../ui/label';
import { Button } from '../ui/button';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { Spinner } from '@/components/ui/spinner'
import {
  faNoteSticky,
  faEnvelope,
  faCalendarPlus,
  faPlay,
  faFolder,
  faUserTag,
  faSave,
  faSliders
} from '@fortawesome/free-solid-svg-icons';

interface UserDisplaySettings {
  show_user_notes: boolean;
  show_email_section: boolean;
  show_added_section: boolean;
  show_streamed_section: boolean;
  show_libraries_section: boolean;
  show_roles_section: boolean;
}

interface UserDisplaySettingsModalProps {
  isOpen: boolean;
  onClose: () => void;
}

export const UserDisplaySettingsModal = ({ isOpen, onClose }: UserDisplaySettingsModalProps) => {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const { success, error: showError } = useAlerts();

  // Settings state
  const [showUserNotes, setShowUserNotes] = useState(false);
  const [showEmailSection, setShowEmailSection] = useState(true);
  const [showAddedSection, setShowAddedSection] = useState(true);
  const [showStreamedSection, setShowStreamedSection] = useState(true);
  const [showLibrariesSection, setShowLibrariesSection] = useState(true);
  const [showRolesSection, setShowRolesSection] = useState(true);

  // Load settings when modal opens
  useEffect(() => {
    if (isOpen) {
      loadSettings();
    }
  }, [isOpen]);

  const loadSettings = () => {
    setLoading(true);
    try {
      const savedSettings = localStorage.getItem('userDisplaySettings');
      if (savedSettings) {
        const settings: UserDisplaySettings = JSON.parse(savedSettings);
        setShowUserNotes(settings.show_user_notes ?? false);
        setShowEmailSection(settings.show_email_section ?? true);
        setShowAddedSection(settings.show_added_section ?? true);
        setShowStreamedSection(settings.show_streamed_section ?? true);
        setShowLibrariesSection(settings.show_libraries_section ?? true);
        setShowRolesSection(settings.show_roles_section ?? true);
      }
    } catch (err) {
      console.error('Failed to load settings from localStorage:', err);
    } finally {
      setLoading(false);
    }
  };

  const handleSave = () => {
    setSaving(true);
    try {
      const settings: UserDisplaySettings = {
        show_user_notes: showUserNotes,
        show_email_section: showEmailSection,
        show_added_section: showAddedSection,
        show_streamed_section: showStreamedSection,
        show_libraries_section: showLibrariesSection,
        show_roles_section: showRolesSection
      };

      localStorage.setItem('userDisplaySettings', JSON.stringify(settings));

      success('Display settings saved. Refresh the page to see the changes.');

      onClose();
    } catch (err) {
      showError(err instanceof Error ? err.message : 'Failed to save settings');
    } finally {
      setSaving(false);
    }
  };

  const ToggleOption = ({
    icon,
    iconColor,
    label,
    description,
    checked,
    onChange,
  }: {
    icon: IconDefinition;
    iconColor: string;
    label: string;
    description: string;
    checked: boolean;
    onChange: (checked: boolean) => void;
  }) => (
    <div className="rounded-lg border bg-muted/50 p-4 transition-colors hover:bg-muted/70">
      <div className="flex items-center justify-between gap-4">
        <div className="flex-1">
          <div className="flex items-center gap-2 mb-1">
            <FontAwesomeIcon icon={icon} className={`${iconColor} text-sm`} />
            <Label htmlFor={label} className="cursor-pointer font-medium text-foreground">
              {label}
            </Label>
          </div>
          <p className="text-sm text-muted-foreground">{description}</p>
        </div>
        <Switch
          id={label}
          checked={checked}
          onCheckedChange={onChange}
        />
      </div>
    </div>
  );

  const handleOpenChange = (open: boolean) => {
    if (!open) {
      onClose();
    }
  };

  const footer = [
    <Button
      key="cancel"
      type="button"
      variant="outline"
      onClick={onClose}
      disabled={saving}
    >
      Cancel
    </Button>,
    <Button
      key="save"
      type="button"
      onClick={handleSave}
      disabled={saving}
    >
      {saving ? (
        <>
          <Spinner className="size-3" />
          Saving...
        </>
      ) : (
        <>
          <FontAwesomeIcon icon={faSave} className="mr-2" />
          Save Settings
        </>
      )}
    </Button>,
  ];

  const body = loading ? (
    <div className="flex items-center justify-center py-8">
      <Spinner className="size-6" />
    </div>
  ) : (
    <div className="space-y-6">

      {/* Card Display Options */}
      <div className="space-y-3">
        <h4 className="mb-3 text-lg font-medium text-foreground">Card Display Options</h4>

        <ToggleOption
          icon={faNoteSticky}
          iconColor="text-amber-600 dark:text-amber-400"
          label="Show User Notes on Cards"
          description="Display user notes directly on user cards for quick reference"
          checked={showUserNotes}
          onChange={setShowUserNotes}
        />

        <ToggleOption
          icon={faEnvelope}
          iconColor="text-blue-500"
          label="Show Email Section"
          description="Display email information on user cards"
          checked={showEmailSection}
          onChange={setShowEmailSection}
        />

        <ToggleOption
          icon={faCalendarPlus}
          iconColor="text-green-500"
          label="Show Added Section"
          description="Display when the user was added to the system"
          checked={showAddedSection}
          onChange={setShowAddedSection}
        />

        <ToggleOption
          icon={faPlay}
          iconColor="text-purple-500"
          label="Show Streamed Section"
          description="Display streaming activity and statistics"
          checked={showStreamedSection}
          onChange={setShowStreamedSection}
        />

        <ToggleOption
          icon={faFolder}
          iconColor="text-orange-500"
          label="Show Libraries Section"
          description="Display library access and permissions"
          checked={showLibrariesSection}
          onChange={setShowLibrariesSection}
        />

        <ToggleOption
          icon={faUserTag}
          iconColor="text-red-500"
          label="Show Roles Section"
          description="Display user roles and permissions"
          checked={showRolesSection}
          onChange={setShowRolesSection}
        />

      </div>
    </div>
  );

  return (
    <ResponsiveDialog icon={faSliders} size="md"
      open={isOpen}
      onOpenChange={handleOpenChange}
      title="Display Settings"
      description="Choose what the cards show in this browser."
      footer={footer}
      bodyClassName="px-0"
    >
      {body}
    </ResponsiveDialog>
  );
};
