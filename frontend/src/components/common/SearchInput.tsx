import { useRef, type ComponentProps } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faMagnifyingGlass, faXmark } from '@fortawesome/free-solid-svg-icons';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { cn } from '@/lib/utils';

type SearchInputProps = Omit<ComponentProps<'input'>, 'type' | 'size' | 'value' | 'onChange' | 'ref'> & {
  value: string;
  onChange: (text: string) => void;
  /** Large for a search that stands on its own above a page's content. */
  size?: 'default' | 'lg';
};

/**
 * The app's search box: a magnifying glass at the end, which gives way to a
 * clear button while there is text. The class name places the whole box.
 */
export function SearchInput({ value, onChange, size = 'default', className, disabled, maxLength = 200, ...props }: SearchInputProps) {
  const input = useRef<HTMLInputElement>(null);
  const large = size === 'lg';
  const end = cn('absolute top-1/2 -translate-y-1/2', large ? 'right-1.5 size-8' : 'right-1 size-7');
  return (
    <div className={cn('relative w-full min-w-0', large ? 'h-11' : 'h-9', className)}>
      <Input {...props} ref={input} type="search" enterKeyHint="search" autoComplete="off" maxLength={maxLength} disabled={disabled}
        value={value} onChange={(event) => onChange(event.target.value)}
        className={cn('appearance-none [&::-webkit-search-cancel-button]:appearance-none', large ? 'h-full pr-12' : 'h-full pr-10')} />
      {value && !disabled ? (
        <Button type="button" variant="secondary" size="icon-sm" className={end} aria-label="Clear search" title="Clear search"
          onClick={() => { onChange(''); input.current?.focus(); }}>
          <FontAwesomeIcon icon={faXmark} />
        </Button>
      ) : (
        <span aria-hidden="true" className={cn(end, 'pointer-events-none flex items-center justify-center rounded-md bg-secondary text-sm text-secondary-foreground', disabled && 'opacity-50')}>
          <FontAwesomeIcon icon={faMagnifyingGlass} />
        </span>
      )}
    </div>
  );
}
