import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCompactDisc, faFilm, faLayerGroup, faMusic, faTv, faRotate } from '@fortawesome/free-solid-svg-icons';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Button } from '@/components/ui/button';
import { useAlerts } from '../../contexts/AlertContext';
import { useScheduledTasks } from '../../hooks/useScheduledTasks';
import { startLibrariesRefresh } from '../../lib/serverLibraries';

// Sync libraries starts the server's libraries refresh, the run Jobs
// shows; its state and progress come from the task list. onFinished
// runs when a run on this server ends, so the page can read its data again.
export function useLibrariesSync(serverId: number, onFinished?: () => void) {
  const { success, error: showError } = useAlerts();
  const { tasks, refresh: refreshTasks } = useScheduledTasks();
  const task = tasks.find(t => t.server_id === serverId && t.scope === 'libraries');
  const running = task?.state === 'running';
  // Due but not started: libraries sync one server at a time, so this one
  // waits while another server's are syncing.
  const waiting = task?.state === 'scheduled' && task.next_run_time !== null && Date.parse(task.next_run_time) <= Date.now();
  const [starting, setStarting] = useState(false);
  const start = async (includeEpisodesAndTracks: boolean) => {
    setStarting(true);
    try {
      await startLibrariesRefresh(serverId, includeEpisodesAndTracks);
      success('Library sync started. Its progress shows on the Libraries page and in the Activity menu.');
      await refreshTasks().catch(() => undefined);
    } catch (err) {
      setStarting(false);
      showError(err instanceof Error ? err.message : 'The library sync could not be started.');
    }
  };
  // Starting lasts until the task list shows the run waiting or running.
  useEffect(() => { if (running || waiting) setStarting(false); }, [running, waiting]);
  useEffect(() => {
    if (!starting) return;
    const timer = setTimeout(() => setStarting(false), 30000);
    return () => clearTimeout(timer);
  }, [starting]);
  const finished = useEffectEvent(() => onFinished?.());
  const wasRunning = useRef(running);
  useEffect(() => {
    if (wasRunning.current && !running) finished();
    wasRunning.current = running;
  }, [running]);
  return { task, running, waiting, syncing: starting || running || waiting, start, refreshTasks };
}

// The choice Sync libraries offers: every library's items, or those plus
// every show's episodes and album's tracks where the server has them.
export function SyncLibrariesDialog({ open, onOpenChange, serverName, episodesAndTracksSupported, childrenLabel = 'Episodes/Tracks', onStart }: {
  open: boolean; onOpenChange: (open: boolean) => void; serverName: string; episodesAndTracksSupported: boolean; childrenLabel?: string;
  onStart: (includeEpisodesAndTracks: boolean) => void;
}) {
  const choose = (include: boolean) => { onOpenChange(false); onStart(include); };
  return (
    <ResponsiveDialog icon={faRotate}
      open={open}
      onOpenChange={onOpenChange}
      title="Sync Libraries"
      description={`Choose what to sync for every library on ${serverName}`}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button variant={episodesAndTracksSupported ? 'secondary' : 'default'} onClick={() => choose(false)}>Sync All</Button>
          {episodesAndTracksSupported && <Button onClick={() => choose(true)}>Sync All + {childrenLabel}</Button>}
        </>
      }
    >
      <div className="space-y-4 py-4">
        <div className="space-y-2">
          <h4 className="font-medium flex items-center gap-2"><FontAwesomeIcon icon={faLayerGroup} className="h-4 w-4" />Sync All</h4>
          <p className="text-sm text-muted-foreground">Reads the server&apos;s list of libraries, then every library&apos;s items. Use this for a quick update.</p>
        </div>
        {episodesAndTracksSupported && <div className="space-y-2">
          <h4 className="font-medium flex items-center gap-2"><FontAwesomeIcon icon={faTv} className="h-4 w-4" />Sync All + {childrenLabel}</h4>
          <p className="text-sm text-muted-foreground">{childrenLabel === 'Books' ? 'Also reads every series\u2019 books.' : childrenLabel === 'Episodes' ? 'Also reads every podcast\u2019s episodes.' : 'Also reads every TV show\u2019s episodes and every album\u2019s tracks.'} This takes much longer.</p>
        </div>}
        <p className="text-sm text-muted-foreground">The sync runs in the background; you can leave this page. Its progress shows on the Libraries page and in the Activity menu, and its log in Jobs.</p>
      </div>
    </ResponsiveDialog>
  );
}

// The choice a TV or music library's own sync offers: its shows or albums
// only, or those with every episode or track.
export function SyncLibraryDialog({ library, childItems, libraryType, onOpenChange, onStart }: {
  library: string | null; childItems: 'episodes' | 'tracks' | 'books'; libraryType?: string | null; onOpenChange: (open: boolean) => void;
  onStart: (includeEpisodesAndTracks: boolean) => void;
}) {
  const music = childItems === 'tracks';
  const words = music ? { parents: 'albums', Parents: 'Albums', entry: 'album', Children: 'Tracks', kind: 'music' }
    : childItems === 'books' ? { parents: 'series', Parents: 'Series', entry: 'series', Children: 'Books', kind: 'comic and book' }
    : libraryType === 'podcast' ? { parents: 'podcasts', Parents: 'Podcasts', entry: 'podcast', Children: 'Episodes', kind: 'podcast' }
    : { parents: 'TV shows', Parents: 'TV Shows', entry: 'TV show', Children: 'Episodes', kind: 'TV show' };
  const choose = (include: boolean) => { onOpenChange(false); onStart(include); };
  return (
    <ResponsiveDialog icon={faRotate}
      open={library !== null}
      onOpenChange={onOpenChange}
      title={`Sync ${library ?? 'Library'}`}
      description={`Choose what you want to sync for this ${words.kind} library`}
      footer={
        <>
          <Button variant="outline" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button variant="secondary" onClick={() => choose(false)}>{words.Parents} Only</Button>
          <Button onClick={() => choose(true)}>{words.Parents} + {words.Children}</Button>
        </>
      }
    >
      <div className="space-y-4 py-4">
        <div className="space-y-2">
          <h4 className="font-medium flex items-center gap-2"><FontAwesomeIcon icon={music ? faCompactDisc : faFilm} className="h-4 w-4" />{words.Parents} Only</h4>
          <p className="text-sm text-muted-foreground">Syncs only the {words.entry} entries. {words.Children} will not be synced. Use this for a quick library update.</p>
        </div>
        <div className="space-y-2">
          <h4 className="font-medium flex items-center gap-2"><FontAwesomeIcon icon={music ? faMusic : faLayerGroup} className="h-4 w-4" />{words.Parents} + {words.Children}</h4>
          <p className="text-sm text-muted-foreground">Syncs {words.parents} and all their {words.Children.toLowerCase()}. This will take significantly longer but ensures all {words.Children.toLowerCase()} are up to date.</p>
        </div>
        <p className="text-sm text-muted-foreground">The sync runs in the background; you can leave this page. Its progress shows here and in the Activity menu.</p>
      </div>
    </ResponsiveDialog>
  );
}
