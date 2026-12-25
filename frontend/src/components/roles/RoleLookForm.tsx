import { useState, lazy, Suspense, type ReactNode } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCog, faPalette, faXmark, faPaintbrush, faGrip, faCheck, faIcons } from '@fortawesome/free-solid-svg-icons'
import { Button } from '@/components/ui/button'
import { UnsavedChangesBar } from '@/components/common/UnsavedChangesBar'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { cn } from '@/lib/utils'
import { getReadableTextColor } from '@/lib/themeColors'
import { Badge as CommonBadge, RoleBadge } from '@/components/common/Badge'
import { InfoButton } from '@/components/common/InfoButton'
import { PRESET_ROLE_COLORS, ROLE_BADGE_STYLE_OPTIONS } from '@/components/roles/roleFormConstants'

import type { FontAwesomeBrowserIcon } from '@/components/icons/FontAwesomeIconBrowser'

const FontAwesomeIconBrowser = lazy(() => import('@/components/icons/FontAwesomeIconBrowser'))

/** How a role or badge looks. A null colour is the default colour. */
export type LookValues = {
  name: string
  description: string
  color: string | null
  icon: string
  badge_style: string
}

/** The words the form uses for what it edits. */
export type LookFormText = {
  heading: string
  headingDescription: string
  settings: string
  settingsDescription: string
  name: string
  namePlaceholder: string
  color: string
  /** More about the heading, shown behind an info button. */
  headingInfo?: ReactNode
}

interface RoleLookFormProps {
  formId: string
  text: LookFormText
  saved: LookValues
  canSave: boolean
  /** The first colour box: the colour shown and the value saved for it. */
  defaultColor: { hex: string; label: string; value: string | null }
  onSave: (values: LookValues) => Promise<void>
}

// The look editor shared by roles and badges: name, description, colour, icon
// and badge style, saved together with the unsaved-changes bar.
export const RoleLookForm = ({ formId, text, saved, canSave, defaultColor, onSave }: RoleLookFormProps) => {
  const [formValues, setFormValues] = useState<LookValues>(saved)
  const [submitting, setSubmitting] = useState(false)
  const dirty = canSave && (Object.keys(saved) as Array<keyof LookValues>).some((key) => saved[key] !== formValues[key])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSubmitting(true)
    try {
      await onSave(formValues)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form id={formId} onSubmit={handleSubmit} className="space-y-6">
      <RoleLookFields text={text} values={formValues} onChange={setFormValues} defaultColor={defaultColor} />
      <UnsavedChangesBar dirty={dirty} saving={submitting} onReset={() => setFormValues(saved)} formId={formId} />
    </form>
  )
}

interface RoleLookFieldsProps {
  text: LookFormText
  values: LookValues
  onChange: (values: LookValues) => void
  /** The first colour box: the colour shown and the value saved for it. */
  defaultColor: { hex: string; label: string; value: string | null }
}

// The look controls on their own, for a page that saves them with other fields.
export const RoleLookFields = ({ text, values: formValues, onChange: setFormValues, defaultColor }: RoleLookFieldsProps) => {
  const presetColors = PRESET_ROLE_COLORS
  const shownColor = formValues.color ?? defaultColor.hex
  const isDefaultColorSelected = formValues.color === defaultColor.value || (formValues.color !== null && defaultColor.value !== null && formValues.color.toLowerCase() === defaultColor.value.toLowerCase())
  const [iconBrowseOpen, setIconBrowseOpen] = useState(false)

  const handleIconSelect = (icon: FontAwesomeBrowserIcon) => {
    const prefix = icon.prefix === 'brands' ? 'fa-brands' : icon.prefix === 'regular' ? 'fa-regular' : 'fa-solid'
    setFormValues({ ...formValues, icon: `${prefix} fa-${icon.iconName}` })
    setIconBrowseOpen(false)
  }

  return (
    <div className="space-y-6">
      {/* Display Settings Overview */}
      <div className="rounded-lg border border-border bg-surface p-6">
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
            <FontAwesomeIcon icon={faPalette} className="size-5 text-primary" />
            </div>
          <div>
            <div className="mb-1 flex items-center gap-1">
              <h2 className="text-xl font-semibold">{text.heading}</h2>
              {text.headingInfo && <InfoButton title={text.heading}>{text.headingInfo}</InfoButton>}
            </div>
            <p className="text-sm text-muted-foreground">
              {text.headingDescription}
            </p>
          </div>
        </div>
      </div>

        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
                <FontAwesomeIcon icon={faCog} className="text-sm text-primary" />
              </div>
              <div>
                <CardTitle className="mb-1 text-xl font-semibold">{text.settings}</CardTitle>
                <CardDescription>{text.settingsDescription}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent className="space-y-4">
            {/* Role Name */}
            <div className="space-y-2">
              <Label htmlFor="name">{text.name}</Label>
              <Input
                id="name"
                value={formValues.name}
                onChange={(e) => setFormValues({ ...formValues, name: e.target.value })}
                required
                placeholder={text.namePlaceholder}
              />
            </div>

            {/* Description */}
            <div className="space-y-2">
              <Label htmlFor="description">Description</Label>
              <Textarea
                id="description"
                value={formValues.description}
                onChange={(e) => setFormValues({ ...formValues, description: e.target.value })}
                placeholder="Short description shown alongside the badge."
                rows={3}
              />
            </div>

            {/* Color Picker */}
            <div className="space-y-3">
              <div className="space-y-1">
                <Label htmlFor="color">{text.color}</Label>
              </div>

              <div className="flex flex-wrap gap-3">
                {/* Default Color Box */}
                <button
                  type="button"
                  className={cn(
                    'relative flex size-16 shrink-0 items-center justify-center rounded-md border transition-all',
                    isDefaultColorSelected
                      ? 'border-transparent'
                      : 'border-transparent hover:border-border'
                  )}
                  style={{ backgroundColor: defaultColor.hex }}
                  title={defaultColor.label}
                  onClick={() => setFormValues({ ...formValues, color: defaultColor.value })}
                >
                  {isDefaultColorSelected && (
                    <FontAwesomeIcon
                      icon={faCheck}
                      className="size-6 drop-shadow-sm"
                      style={{ color: getReadableTextColor(defaultColor.hex) }}
                    />
                  )}
                  <span className="sr-only">{defaultColor.label}</span>
                </button>

                {/* Custom Color Box */}
                <div
                  className={cn(
                    'relative flex size-16 shrink-0 items-center justify-center rounded-md border transition-all',
                    isDefaultColorSelected
                      ? 'border-border/60 bg-transparent'
                      : 'border-transparent shadow-sm'
                  )}
                  style={{ backgroundColor: isDefaultColorSelected ? 'transparent' : shownColor }}
                >
                  {/* Edit Pencil Icon (using Wand to avoid new import for now, or could check if Pencil exists) */}
                  <FontAwesomeIcon
                    icon={faPaintbrush}
                    className="absolute right-1 top-1 size-4 drop-shadow-md"
                    style={{ color: getReadableTextColor(shownColor) }}
                  />
                  <Input
                    id="color"
                    type="color"
                    value={shownColor}
                    onChange={(e) => setFormValues({ ...formValues, color: e.target.value })}
                    className="absolute inset-0 h-full w-full cursor-pointer opacity-0"
                    aria-label="Choose badge color"
                  />
                  {/* Active Indicator for Custom Color (if it's not one of the presets, or just always show outline) */}
                </div>

                {/* Divider/Separator ? Or just spacing. The image shows them grouped. */}

                {/* Preset Colors Grid */}
                <div className="grid grid-cols-10 gap-1.5 pt-0.5">
                  {presetColors.map((preset) => {
                    const isSelected = formValues.color !== null && preset.hex.toLowerCase() === formValues.color.toLowerCase()
                    return (
                      <button
                        key={preset.hex}
                        type="button"
                        className={cn(
                          'relative flex size-7 items-center justify-center rounded-md transition-all',
                          isSelected ? 'scale-110 z-10' : 'hover:scale-110 hover:z-10'
                        )}
                        style={{ backgroundColor: preset.hex }}
                        title={preset.label}
                        onClick={() => setFormValues({ ...formValues, color: preset.hex })}
                      >
                        {isSelected && (
                          <FontAwesomeIcon
                            icon={faCheck}
                            className="size-4 drop-shadow-sm"
                            style={{ color: getReadableTextColor(preset.hex) }}
                          />
                        )}
                        <span className="sr-only">{preset.label}</span>
                      </button>
                    )
                  })}
                </div>
              </div>
              <div className="mt-2 flex items-center gap-2 text-xs text-muted-foreground">
                <span className="font-medium text-foreground">Selected</span>
                <span className="font-mono uppercase">{formValues.color ?? defaultColor.label}</span>
              </div>
            </div>

            {/* Icon Picker */}
            <div className="space-y-2">
              <Label htmlFor="icon">Icon (FontAwesome)</Label>
              <div className="flex gap-2">
                <div className="relative flex-1">
                  <Input
                    id="icon"
                    value={formValues.icon}
                    onChange={(e) => setFormValues({ ...formValues, icon: e.target.value })}
                    placeholder="e.g. fa-solid fa-crown"
                    className="pr-10 font-mono text-base md:text-xs"
                  />
                  {formValues.icon && (
                    <button
                      type="button"
                      onClick={() => setFormValues({ ...formValues, icon: '' })}
                      className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                    >
                      <FontAwesomeIcon icon={faXmark} className="size-4" />
                    </button>
                  )}
                </div>

                    <Button variant="outline" className="gap-2" type="button" onClick={() => setIconBrowseOpen(true)}>
                      <FontAwesomeIcon icon={faGrip} className="size-4" />
                      Browse Icons
                    </Button>
                    <Suspense
                      fallback={(
                        <ResponsiveDialog icon={faIcons} size="lg"
                          open={iconBrowseOpen}
                          onOpenChange={setIconBrowseOpen}
                          title="Browse icons"
                          description="Choose a Font Awesome style and icon."
                        >
                          <div className="flex h-48 items-center justify-center text-sm text-muted-foreground">
                            Loading icon browser…
                          </div>
                        </ResponsiveDialog>
                      )}
                    >
                      <FontAwesomeIconBrowser
                        open={iconBrowseOpen}
                        onOpenChange={setIconBrowseOpen}
                        onSelect={handleIconSelect}
                        renderStyleBadge={({ isActive, label, StyleIcon }) => (
                          <CommonBadge color={isActive ? 'bg-primary' : 'bg-muted/60'} icon={<StyleIcon />} shape="pill" hover={false}>
                        {label}
                      </CommonBadge>
                        )}
                      />
                    </Suspense>
              </div>
              <p className="text-xs text-muted-foreground">
                Search and select an icon from the FontAwesome library.
              </p>
            </div>

            {/* Badge Style */}
            <div className="space-y-3">
              <Label>Badge Style</Label>
              <div className="grid gap-3 sm:grid-cols-3">
                {ROLE_BADGE_STYLE_OPTIONS.map((option) => {
                  const isSelected = formValues.badge_style === option.value;
                  return (
                    <button
                      key={option.value}
                      type="button"
                      onClick={() => setFormValues({ ...formValues, badge_style: option.value })}
                      aria-pressed={isSelected}
                      className={cn(
                        'flex flex-col items-start gap-2 rounded-lg border p-3 text-left transition',
                        isSelected
                          ? 'border-primary bg-primary/5 shadow-sm'
                          : 'border-border bg-muted/30 hover:border-border/60'
                      )}
                    >
                      <RoleBadge kind="user" role={{ name: formValues.name || text.name, color: shownColor, icon: formValues.icon || null, badge_style: option.value }} />
                      <div>
                        <div className="text-xs font-semibold text-foreground">{option.label}</div>
                        <div className="text-[10px] text-muted-foreground">{option.description}</div>
                      </div>
                    </button>
                  );
                })}
              </div>
            </div>

          </CardContent>
        </Card>
    </div>
  )
}
