import { useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faTableCellsLarge, faTableList } from '@fortawesome/free-solid-svg-icons';
import { Button } from '../ui/button';

export type ListView = 'cards' | 'table';

/** Cards or a table, remembered in this browser. */
export function useListView(key: string): [ListView, (view: ListView) => void] {
  const [view, setView] = useState<ListView>(() => {
    try { return localStorage.getItem(key) === 'table' ? 'table' : 'cards'; } catch { return 'cards'; }
  });
  return [view, (next) => {
    try { localStorage.setItem(key, next); } catch { /* not remembered */ }
    setView(next);
  }];
}

export function ViewSwitch({ view, onChange, className }: { view: ListView; onChange: (view: ListView) => void; className?: string }) {
  const label = view === 'table' ? 'Show cards' : 'Show table';
  return (
    <Button type="button" variant="outline" size="icon" className={className} aria-label={label} title={label} onClick={() => onChange(view === 'table' ? 'cards' : 'table')}>
      <FontAwesomeIcon icon={view === 'table' ? faTableCellsLarge : faTableList} />
    </Button>
  );
}
