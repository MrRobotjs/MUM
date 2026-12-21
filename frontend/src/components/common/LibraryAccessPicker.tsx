import { useState, type ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { ChangedMark } from '@/components/common/ChangedMark';

export type PickerLibrary = { id: string; name: string };

/**
 * A server's library choice: the count, All / None, a search and the
 * libraries as a grid of checkboxes. Used wherever libraries are granted
 * (invites, editing users).
 */
export function LibraryAccessPicker({ label = 'Library Access', libraries, isSelected, onToggle, onAll, onNone, changed, actions, status, fill }: {
  label?: string;
  libraries: PickerLibrary[];
  isSelected: (id: string) => boolean;
  onToggle: (id: string) => void;
  onAll: () => void;
  onNone: () => void;
  /** Marks a library that differs from what is saved. */
  changed?: (id: string) => boolean;
  /** Extra buttons after All / None, such as a refresh. */
  actions?: ReactNode;
  /** Shown instead of the libraries (loading, unavailable). */
  status?: ReactNode;
  /** Show every library at three columns instead of a short scrolling list. */
  fill?: boolean;
}) {
  const [search, setSearch] = useState('');
  const term = search.toLowerCase().trim();
  const shown = term ? libraries.filter(library => library.name.toLowerCase().includes(term)) : libraries;
  const selected = libraries.filter(library => isSelected(library.id)).length;
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <span>{label}</span>
        <span className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-1 text-[11px]">
          {selected}/{libraries.length} selected
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex items-center gap-1 text-xs">
          <Button type="button" variant="outline" size="sm" onClick={onAll}>All</Button>
          <Button type="button" variant="outline" size="sm" onClick={onNone}>None</Button>
          {actions}
        </div>
        <Input className="h-9 w-full md:w-64" placeholder="Search libraries..." value={search} onChange={e => setSearch(e.target.value)} />
      </div>
      <div className={fill ? 'rounded-md border bg-background/60 p-3 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2' : 'max-h-44 overflow-y-auto rounded-md border bg-background/60 p-3 grid grid-cols-1 sm:grid-cols-2 gap-2'}>
        {status ? status : shown.length === 0 ? (
          <div className="col-span-2 text-center text-xs text-muted-foreground">
            {libraries.length === 0 ? 'No libraries found' : 'No matches'}
          </div>
        ) : shown.map(library => (
          <label key={library.id} className="flex items-center gap-2 rounded-md border px-2 py-1 text-sm hover:border-primary/50 cursor-pointer">
            <Checkbox checked={isSelected(library.id)} onCheckedChange={() => onToggle(library.id)} />
            <span className="truncate" title={library.name}>{library.name}</span>
            {changed?.(library.id) && <span className="ml-auto"><ChangedMark /></span>}
          </label>
        ))}
      </div>
    </>
  );
}
