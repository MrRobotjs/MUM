import { useState, type ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { ChangedMark } from '@/components/common/ChangedMark';
import { SearchInput } from '@/components/common/SearchInput';

export type PickerLibrary = { id: string; name: string };

/**
 * A server's library choice: the count, All / None, a search and the
 * libraries as a grid of checkboxes. Used wherever libraries are granted
 * (invites, editing users). compact drops the heading and the search and puts
 * the count after All / None.
 */
export function LibraryAccessPicker({ label = 'Library Access', libraries, isSelected, isMixed, onToggle, onAll, onNone, changed, actions, status, fill, compact = false }: {
  label?: string;
  libraries: PickerLibrary[];
  isSelected: (id: string) => boolean;
  /** A library only some of the accounts have; shown as a dash and left as it is until clicked. */
  isMixed?: (id: string) => boolean;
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
  compact?: boolean;
}) {
  const [search, setSearch] = useState('');
  const term = compact ? '' : search.toLowerCase().trim();
  const shown = term ? libraries.filter(library => library.name.toLowerCase().includes(term)) : libraries;
  const selected = libraries.filter(library => isSelected(library.id)).length;
  const count = (
    <span className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-1 text-[11px] text-muted-foreground">
      {selected}/{libraries.length} selected
    </span>
  );
  const buttons = <>
    <Button type="button" variant="outline" size="sm" onClick={onAll}>All</Button>
    <Button type="button" variant="outline" size="sm" onClick={onNone}>None</Button>
    {actions}
  </>;
  return (
    <>
      {compact ? (
        <div className="flex flex-wrap items-center gap-2">{buttons}{count}</div>
      ) : <>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span>{label}</span>
          {count}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-1 text-xs">{buttons}</div>
          <SearchInput className="md:w-64" placeholder="Search libraries" aria-label="Search libraries" value={search} onChange={setSearch} />
        </div>
      </>}
      <div className={fill ? 'rounded-md border bg-background/60 p-3 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2' : 'max-h-44 overflow-y-auto rounded-md border bg-background/60 p-3 grid grid-cols-1 sm:grid-cols-2 gap-2'}>
        {status ? status : shown.length === 0 ? (
          <div className="col-span-2 text-center text-xs text-muted-foreground">
            {libraries.length === 0 ? 'No libraries found' : 'No matches'}
          </div>
        ) : shown.map(library => (
          <label key={library.id} className="flex items-center gap-2 rounded-md border px-2 py-1 text-sm hover:border-primary/50 cursor-pointer">
            <Checkbox checked={isMixed?.(library.id) ? 'indeterminate' : isSelected(library.id)} onCheckedChange={() => onToggle(library.id)} />
            <span className="truncate" title={library.name}>{library.name}</span>
            {isMixed?.(library.id) && <span className="text-xs text-muted-foreground">Some have it</span>}
            {changed?.(library.id) && <span className="ml-auto"><ChangedMark /></span>}
          </label>
        ))}
      </div>
    </>
  );
}
