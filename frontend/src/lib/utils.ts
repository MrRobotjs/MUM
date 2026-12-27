import { clsx, type ClassValue } from "clsx"
import { extendTailwindMerge } from "tailwind-merge"

// In Tailwind 4 a font size such as text-xl keeps a line height set before it,
// so a card title stays leading-none at every size.
// This turns that on early; it becomes the default in tailwind-merge 4, where
// this override can be removed.
const twMerge = extendTailwindMerge({ override: { conflictingClassGroups: { "font-size": [] } } })

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/** "A", "A and B", "A, B and C". */
export const listNames = (names: readonly string[]) => names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
