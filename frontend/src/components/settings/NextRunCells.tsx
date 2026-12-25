import { useEffect, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCheck, faXmark } from '@fortawesome/free-solid-svg-icons';
import { TableCell } from '@/components/ui/table';
import { formatNextRunTime } from '../../lib/scheduledTaskDisplay';
import type { DisplayValues } from '../../lib/accountDisplay';

export function TaskState({state,label}:{state:'active'|'inactive'|'unavailable';label?:string}) {
  if (state==='unavailable') return <span className="text-xs text-muted-foreground">Unavailable</span>;
  return <span className={`inline-flex items-center gap-1 text-xs ${state==='active'?'text-emerald-600':'text-red-600'}`}><FontAwesomeIcon icon={state==='active'?faCheck:faXmark} aria-hidden="true" />{label && <span className="sr-only">{state==='active'?'Connected':'Disconnected'} </span>} {label??(state==='active'?'Active':'Inactive')}</span>;
}

// Helper function to calculate countdown from next_run_time
const useCountdown = (nextRunTime: string | null, dueLabel = 'Due') => {
  const [countdown, setCountdown] = useState<string>('');

  useEffect(() => {
    if (!nextRunTime) {
      setCountdown('Not scheduled');
      return;
    }

    const calculateCountdown = () => {
      const now = new Date().getTime();
      const target = new Date(nextRunTime).getTime();
      const diff = target - now;

      if (diff <= 0) {
        return dueLabel;
      }

      const hours = Math.floor(diff / (1000 * 60 * 60));
      const minutes = Math.floor((diff % (1000 * 60 * 60)) / (1000 * 60));
      const seconds = Math.floor((diff % (1000 * 60)) / 1000);

      if (hours > 0) {
        return `${hours}h ${minutes}m ${seconds}s`;
      } else if (minutes > 0) {
        return `${minutes}m ${seconds}s`;
      } else {
        return `${seconds}s`;
      }
    };

    // Initial calculation
    setCountdown(calculateCountdown());

    // Update every second
    const interval = setInterval(() => {
      setCountdown(calculateCountdown());
    }, 1000);

    return () => clearInterval(interval);
  }, [nextRunTime, dueLabel]);

  return countdown;
};

// A shared pair of cells keeps the countdown and the viewer-local calendar time
// consistent. Phones show the countdown only; their tables hide that heading too.
// status replaces the countdown while the task is running; dueLabel is shown
// once the time has passed and the task is waiting for its turn.
export function NextRunCells({value, display, empty = 'N/A', dueLabel, status}:{value:string|null;display:DisplayValues|undefined;empty?:string;dueLabel?:string;status?:string}) {
  const countdown = useCountdown(value, dueLabel);
  return <><TableCell className={status ? 'text-sm' : 'font-mono text-sm'}>{status ?? (value ? countdown : empty)}</TableCell><TableCell className="text-sm max-md:hidden">{value ? formatNextRunTime(value,new Date().toISOString(),display) : empty}</TableCell></>;
}
