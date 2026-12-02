import type { CSSProperties } from 'react';

// Apply the selected server's color to the existing service palette within
// that server's own display, without changing other servers of the same type.
export function serverColorStyle(serviceType?: string | null, color?: string | null): CSSProperties | undefined {
  if (!serviceType || !color || !/^#[0-9a-f]{6}$/i.test(color) || !/^[a-z]+$/i.test(serviceType)) return undefined;
  const prefix = `--color-${serviceType.toLowerCase()}`;
  const values: Record<string, string> = { [prefix]: color };
  const shades: Record<number, number> = {50: 8, 100: 15, 200: 35, 300: 65, 400: 85, 500: 100, 600: 88, 700: 72, 800: 58, 900: 42, 950: 30};
  for (const [shade, percentage] of Object.entries(shades)) {
    const base = Number(shade) < 500 ? 'white' : 'black';
    values[`${prefix}-${shade}`] = `color-mix(in oklab, ${color} ${percentage}%, ${base})`;
  }
  return values as CSSProperties;
}
