import { type CSSProperties, type ReactNode, isValidElement, useEffect, useRef, useState } from 'react';
import type { IconDefinition } from '@fortawesome/fontawesome-svg-core';
import { faCrown } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { cn } from '@/lib/utils';
import { useResolvedIconDefinition } from '@/hooks/useResolvedIconDefinition';
import type { AccountBadge } from '@/lib/serviceBadges';

/**
 * The one badge used across MUM. It owns every measurement: callers choose
 * only what the badge says (label, icon, colour, style) and its size, and
 * everything inside scales with that size.
 *
 * What a badge shows can be data (a role's colour, icon and style are saved
 * with the role); how it is drawn never is.
 */
export type BadgeSize = 'xs' | 'sm' | 'md' | 'lg';
export type BadgeVariant = 'default' | 'fill' | 'outline';

export interface BadgeProps {
  /** The label. */
  children: ReactNode;
  /** Theme colour class, e.g. 'bg-blue-500' or 'bg-primary'. */
  color?: string;
  /** A hex colour (role colours), used instead of `color`. */
  hexColor?: string | null;
  /** default: tinted; fill: solid colour; outline: border only. */
  variant?: BadgeVariant | string | null;
  /** An icon definition, a ready element (such as a service icon), or nothing. */
  icon?: IconDefinition | ReactNode;
  /** A saved icon class such as 'fa-solid fa-download' (role icons). */
  iconClass?: string | null;
  /** Font size step; padding, gap, icon, border and corners follow it. */
  size?: BadgeSize;
  /** Pill for roles, rounded for everything else. */
  shape?: 'rounded' | 'pill';
  /** Longest label width before it is cut with an ellipsis, e.g. '120px'. */
  maxLabelWidth?: string;
  title?: string;
  /** Hover tint, or 'fill' to turn solid on hover. If undefined, the tint
   * turns on when the badge is inside a link. */
  hover?: boolean | 'fill';
}

// Each size is a set of whole-pixel measurements. Whole pixels matter: a badge
// can sit at a fractional position (the rows above it decide), and Chrome
// draws text and icons snapped to the pixel grid. Fractional sizes would make
// the icon and the label round in different directions on different cards.
//   font / height / horizontal padding / icon / gap / border
// The icon is exactly as tall as the capital letters and stands on the text
// baseline: never higher, lower, taller or shorter than the text. Its height
// is the number of screen rows the capitals cover (cap height is 0.7 of the
// font size; at 12px the 8.4px capitals cover 9 rows), as measured on drawn
// pixels in Chrome at every size.
const sizeClasses: Record<BadgeSize, string> = {
  xs: 'text-[10px] h-5 px-1.5 [--badge-icon:7px] [--badge-gap:4px] border',
  sm: 'text-xs h-6 px-2 [--badge-icon:9px] [--badge-gap:4px] border',
  md: 'text-sm h-7 px-2.25 [--badge-icon:10px] [--badge-gap:5px] border',
  lg: 'text-base h-8 px-2.5 [--badge-icon:11px] [--badge-gap:6px] border',
};

// Each icon's drawing sits at its own place inside its canvas (Font Awesome
// draws on a 512-unit square; other icons have their own viewBox). The badge
// measures the drawing once per icon and scales and moves it so the drawing
// itself fills the icon box: top on the cap line, bottom on the baseline,
// left edge at the box's left. The box stays on whole pixels; only the
// drawing is transformed inside it.
type GlyphBounds = { x: number; y: number; width: number; height: number };
const glyphBounds = new Map<string, GlyphBounds>();

const glyphKey = (svg: SVGSVGElement): string | null => {
  const prefix = svg.getAttribute('data-prefix'), name = svg.getAttribute('data-icon');
  if (prefix && name) return `${prefix}:${name}`;
  const path = svg.querySelector('path')?.getAttribute('d');
  return path ? `path:${path.length}:${path.slice(0, 96)}` : null;
};

// The drawing's bounds relative to the canvas, as fractions of the canvas
// height (the rendered icon height); null while the icon is not laid out.
const measureGlyph = (svg: SVGSVGElement): GlyphBounds | null => {
  const viewBox = svg.viewBox?.baseVal;
  if (!viewBox || !viewBox.height) return null;
  let drawing: DOMRect;
  try {
    drawing = svg.getBBox();
  } catch {
    return null;
  }
  if (!drawing.height || !drawing.width) return null;
  return {
    x: (drawing.x - viewBox.x) / viewBox.height,
    y: (drawing.y - viewBox.y) / viewBox.height,
    width: drawing.width / viewBox.height,
    height: drawing.height / viewBox.height,
  };
};

type BadgeStyle = CSSProperties & { [key: `--${string}`]: string | number | undefined };

const resolveVariant = (value?: string | null): BadgeVariant => (value === 'fill' || value === 'outline' ? value : 'default');

const parseHexColor = (hex?: string | null) => {
  if (!hex) return null;
  const cleaned = hex.trim();
  if (!/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(cleaned)) return null;
  const value = cleaned.length === 4
    ? `${cleaned[1]}${cleaned[1]}${cleaned[2]}${cleaned[2]}${cleaned[3]}${cleaned[3]}`
    : cleaned.slice(1);
  return { r: parseInt(value.slice(0, 2), 16), g: parseInt(value.slice(2, 4), 16), b: parseInt(value.slice(4, 6), 16) };
};

const readableTextColor = (hex?: string | null) => {
  const rgb = parseHexColor(hex);
  if (!rgb) return '#ffffff';
  return (0.2126 * rgb.r + 0.7152 * rgb.g + 0.0722 * rgb.b) / 255 > 0.6 ? '#111827' : '#ffffff';
};

// Status colours are mapped with `@theme inline`, so they exist only as
// their own variable (--status-success, --destructive), not as --color-*.
const STATUS_COLOR = /^(status-[\w-]+|destructive)$/;

// The CSS colour for a colour class, falling back to the primary colour.
const colorValue = (bgClass: string): string => {
  const shade = bgClass.match(/^bg-([\w-]+)-(\d{2,3})$/);
  if (shade) return `var(--color-${shade[1]}-${shade[2]}, var(--primary))`;
  const opacity = bgClass.match(/^bg-([\w-]+)\/\d+$/);
  if (opacity) return `var(--${opacity[1]}, var(--primary))`;
  const simple = bgClass.match(/^bg-([\w-]+)$/);
  if (simple && STATUS_COLOR.test(simple[1])) return `var(--${simple[1]}, var(--primary))`;
  if (simple) return `var(--color-${simple[1]}, var(--primary))`;
  return 'var(--primary)';
};

/**
 * A badge's tint for a colour: a lighter or darker shade of it behind, the
 * colour as the outline and a readable shade for the text, in both themes.
 * Anything drawn like a badge (the server circles) uses these with
 * `badgeTintClasses`, reading `--badge-bg`, `--badge-border` and `--badge-text`.
 */
export const badgeTintVariables = (color: string, hexColor?: string | null): BadgeStyle => ({
  '--badge-color': hexColor || colorValue(color),
  '--badge-bg-light': 'color-mix(in oklch, var(--badge-color) 14%, white 86%)',
  '--badge-border-light': 'color-mix(in oklch, var(--badge-color) 55%, white 20%)',
  '--badge-text-light': 'color-mix(in oklch, var(--badge-color) 75%, black 15%)',
  '--badge-bg-hover-light': 'color-mix(in oklch, var(--badge-color) 18%, white 82%)',
  '--badge-border-hover-light': 'color-mix(in oklch, var(--badge-color) 65%, white 28%)',
  '--badge-text-hover-light': 'color-mix(in oklch, var(--badge-color) 78%, black 8%)',
  '--badge-bg-dark': 'color-mix(in oklch, var(--badge-color) 22%, black 20%)',
  '--badge-border-dark': 'color-mix(in oklch, var(--badge-color) 75%, white 0%)',
  '--badge-text-dark': 'color-mix(in oklch, var(--badge-color) 70%, white 40%)',
  '--badge-bg-hover-dark': 'color-mix(in oklch, var(--badge-color) 32%, black 10%)',
  '--badge-border-hover-dark': 'color-mix(in oklch, var(--badge-color) 90%, white 14%)',
  '--badge-text-hover-dark': 'color-mix(in oklch, var(--badge-color) 80%, white 45%)',
});

/** Picks the light or dark shades of `badgeTintVariables` for the theme. */
export const badgeTintClasses = cn(
  '[--badge-bg:var(--badge-bg-light)] [--badge-border:var(--badge-border-light)] [--badge-text:var(--badge-text-light)]',
  '[--badge-bg-hover:var(--badge-bg-hover-light)] [--badge-border-hover:var(--badge-border-hover-light)] [--badge-text-hover:var(--badge-text-hover-light)]',
  'dark:[--badge-bg:var(--badge-bg-dark)] dark:[--badge-border:var(--badge-border-dark)] dark:[--badge-text:var(--badge-text-dark)]',
  'dark:[--badge-bg-hover:var(--badge-bg-hover-dark)] dark:[--badge-border-hover:var(--badge-border-hover-dark)] dark:[--badge-text-hover:var(--badge-text-hover-dark)]'
);

const isIconDefinition = (value: unknown): value is IconDefinition =>
  typeof value === 'object' && value !== null && !isValidElement(value) && 'iconName' in value && 'prefix' in value;

export const Badge = ({
  children,
  color = 'bg-muted',
  hexColor,
  variant,
  icon,
  iconClass,
  size = 'sm',
  shape = 'rounded',
  maxLabelWidth,
  title,
  hover,
}: BadgeProps) => {
  const ref = useRef<HTMLSpanElement | null>(null);
  const [insideLink, setInsideLink] = useState(false);
  const [hovering, setHovering] = useState(false);
  useEffect(() => {
    if (hover === undefined && ref.current) setInsideLink(Boolean(ref.current.closest('a, [role="link"]')));
  }, [hover]);
  const hoverable = Boolean(hover ?? insideLink);
  const hovered = hoverable && hovering;

  const resolvedIconDefinition = useResolvedIconDefinition(iconClass);
  const iconDefinition = isIconDefinition(icon) ? icon : resolvedIconDefinition;
  const iconNode = iconDefinition ? <FontAwesomeIcon icon={iconDefinition} /> : (icon as ReactNode) ?? null;

  const glyphRef = useRef<HTMLSpanElement | null>(null);
  const definitionKey = iconDefinition ? `${iconDefinition.prefix}:${iconDefinition.iconName}` : null;
  const [measured, setMeasured] = useState<{ key: string; bounds: GlyphBounds } | null>(null);
  const glyph = (definitionKey !== null ? glyphBounds.get(definitionKey) : undefined) ?? measured?.bounds ?? null;
  useEffect(() => {
    const svg = glyphRef.current?.querySelector('svg');
    const key = svg ? glyphKey(svg) : null;
    if (!svg || !key) return;
    let bounds = glyphBounds.get(key);
    if (bounds === undefined) {
      const value = measureGlyph(svg);
      if (value === null) return;
      bounds = value;
      glyphBounds.set(key, bounds);
    }
    const next = bounds;
    setMeasured((prev) => (prev?.key === key && prev.bounds === next ? prev : { key, bounds: next }));
  });
  // The drawing, scaled to the icon height and moved to the box's corner; the
  // box is as wide as the drawing, so the gap starts at the visible edge.
  const fit = glyph ? 1 / glyph.height : 1;

  const style = hover === 'fill' && hovered ? 'fill' : resolveVariant(variant);
  const tint = (state: string) => (hovered ? `var(--badge-${state}-hover)` : `var(--badge-${state})`);
  const inlineStyle: BadgeStyle = {
    ...badgeTintVariables(color, hexColor),
    textShadow: '0 1px 1px rgba(0,0,0,0.2)',
    backgroundColor: style === 'fill' ? 'var(--badge-color)' : style === 'outline' ? 'transparent' : tint('bg'),
    borderColor: style === 'fill' ? 'var(--badge-color)' : tint('border'),
    color: style !== 'fill' ? tint('text')
      : hexColor ? readableTextColor(hexColor)
      // Solid on hover: black on a light colour, white on a dark one.
      : hover === 'fill' ? 'oklch(from var(--badge-color) clamp(0, (0.65 - l) * 1000, 1) 0 0)'
      : 'var(--badge-text)',
  };

  return (
    <span
      ref={ref}
      title={title}
      style={inlineStyle}
      onMouseEnter={hoverable ? () => setHovering(true) : undefined}
      onMouseLeave={hoverable ? () => setHovering(false) : undefined}
      className={cn(
        // Geometry comes from the size step.
        'inline-flex max-w-full shrink-0 items-center align-middle',
        'border-solid font-medium leading-none whitespace-nowrap',
        shape === 'pill' ? 'rounded-full' : 'rounded-[0.5em]',
        sizeClasses[size],
        // Font Awesome 7 gives every icon a 1.25em-wide box; badges use each
        // icon's own width so the gap to the label is always the same.
        '[--fa-width:auto]',
        hover === 'fill' ? 'transition-colors duration-150 ease-out' : 'transition-[border-color] duration-150 ease-out',
        badgeTintClasses
      )}
    >
      <span
        className={cn(
          // One line, trimmed to the capital letters so the badge centres the
          // text optically (browsers without text-box centre the line box).
          'block min-w-0 [text-box:trim-both_cap_alphabetic]',
          maxLabelWidth && 'overflow-x-clip text-ellipsis [overflow-clip-margin:0.25em]'
        )}
        style={maxLabelWidth ? { maxWidth: iconNode ? `calc(${maxLabelWidth} + var(--badge-icon) + var(--badge-gap))` : maxLabelWidth } : undefined}
      >
        {iconNode && (
          // The icon box stands on the text baseline at a whole-pixel height:
          // it is then always drawn exactly where the text is, wherever the
          // badge lands on the pixel grid.
          // Font Awesome's runtime stylesheet is not in a cascade layer, so it
          // outranks utilities: its icons are sized through its own rules
          // instead (1em of the slot's font size, display block, no nudge).
          // A solid hover draws a coloured icon (a service's) in the text colour.
          <span
            className={cn('mr-(--badge-gap) inline-block h-(--badge-icon) overflow-hidden align-baseline [font-size:var(--badge-icon)] [--fa-display:block] [&_svg]:h-full [&_svg]:w-auto [&_img]:h-full [&_img]:w-auto', hover === 'fill' && hovered && '[&_svg]:text-current')}
            style={glyph ? { width: `${glyph.width * fit}em` } : undefined}
          >
            {/* A flex box, so an icon inside a button (the removable library
                badge) is placed exactly like a bare icon. */}
            <span
              ref={glyphRef}
              className="flex h-full origin-top-left"
              style={glyph ? { transform: `translate(${-glyph.x * fit}em, ${-glyph.y * fit}em) scale(${fit})` } : undefined}
            >
              {iconNode}
            </span>
          </span>
        )}
        {children}
      </span>
    </span>
  );
};

/** A link wrapped around a badge (with hover="fill"): keeps the badge's
 * shape and shows the focus ring around it. */
export const badgeLinkClass = 'inline-flex max-w-full rounded-[0.5em] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';

/** A user or admin role, drawn from its saved name, colour, icon and style. */
export interface RoleBadgeRole {
  name: string;
  color?: string | null;
  icon?: string | null;
  badge_style?: string | null;
  description?: string | null;
}

export const RoleBadge = ({ role, kind, size = 'sm' }: { role: RoleBadgeRole; kind: 'user' | 'admin'; size?: BadgeSize }) => (
  <Badge
    hexColor={role.color}
    color={kind === 'admin' ? 'bg-blue-500' : 'bg-secondary'}
    iconClass={role.icon}
    variant={role.badge_style}
    shape="pill"
    size={size}
    title={role.description ?? undefined}
    hover={false}
  >
    {role.name}
  </Badge>
);

/** Marks the owner of MUM. */
export const OwnerBadge = ({ size }: { size?: BadgeSize }) => (
  <Badge color="bg-amber-500" icon={faCrown} size={size} hover={false}>Owner</Badge>
);

/** A badge a server reported, in its own colour or else its server's. */
export const ServiceBadge = ({ badge, size = 'sm' }: { badge: AccountBadge; size?: BadgeSize }) => (
  <Badge
    hexColor={badge.color}
    color={`bg-${badge.service_type}`}
    iconClass={badge.icon}
    variant={badge.badge_style}
    shape="pill"
    size={size}
    title={[badge.server_nickname, badge.description].filter(Boolean).join(' · ') || undefined}
    hover={false}
  >
    {badge.name}
  </Badge>
);

export default Badge;
