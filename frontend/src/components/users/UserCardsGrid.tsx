import { useMemo } from 'react';
import { UserCard } from './UserCard';
import { Pagination } from '../common/Pagination';
import { useActivityCurrent } from '../../hooks/useActivityHistory';
import { userNowPlaying } from '../../lib/userNowPlaying';
import type { UserRow, SelectionModifiers } from '../../lib/userRow';
import { Skeleton } from '../ui/skeleton';
import { Card, CardContent } from '../ui/card';

interface UserCardsGridProps {
  users: UserRow[];
  loading?: boolean;
  selectedUserIds?: Set<string>;
  onToggleSelection?: (userId: string, modifiers?: SelectionModifiers) => void;
  currentPage?: number;
  totalPages?: number;
  onPageChange?: (page: number) => void;
  onLibraryChanged?: () => void;
  onEdit?: (userId: string) => void;
}

export const UserCardSkeleton = () => (
  <Card className="shadow-lg">
    <CardContent className="p-4">
      <div className="flex flex-row items-center mb-3">
        <Skeleton className="w-10 h-10 rounded-full mr-3" />
        <div className="flex-1 space-y-2">
          <Skeleton className="h-5 w-32" />
          <Skeleton className="h-4 w-24" />
        </div>
      </div>
      <div className="space-y-2">
        <Skeleton className="h-3 w-full" />
        <Skeleton className="h-3 w-full" />
        <Skeleton className="h-3 w-3/4" />
      </div>
      <div className="mt-3 flex gap-1">
        <Skeleton className="h-6 w-16" />
        <Skeleton className="h-6 w-16" />
      </div>
    </CardContent>
  </Card>
);

export const UserCardsGrid = ({
  users,
  loading,
  selectedUserIds = new Set(),
  onToggleSelection,
  currentPage = 1,
  totalPages = 1,
  onPageChange,
  onLibraryChanged,
  onEdit
}: UserCardsGridProps) => {
  // Live playback comes from the administrator current-activity read the
  // Streaming page uses (same cache, refreshed by realtime events). Only fresh
  // server data counts, so a card never claims playback from a stale snapshot.
  const current = useActivityCurrent('all');
  const nowPlaying = useMemo(() => userNowPlaying(current.page, users), [current.page, users]);
  return (
    <div className="space-y-4">
      {users.length === 0 && !loading ? (
        <div className="rounded-xl border bg-surface p-12 text-center">
          <p className="text-sm text-muted-foreground">No people match the current filters.</p>
        </div>
      ) : (
        <>
          {loading ? (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {Array.from({ length: 8 }).map((_, idx) => (
                <UserCardSkeleton key={idx} />
              ))}
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {users.map((user) => (
                <UserCard
                  key={user.uuid}
                  user={user}
                  isSelected={selectedUserIds.has(user.uuid)}
                  onToggleSelection={onToggleSelection}
                  nowPlaying={nowPlaying.get(user.uuid) ?? null}
                  onLibraryChanged={onLibraryChanged}
                  onEdit={onEdit}
                />
              ))}
            </div>
          )}

          {/* Pagination */}
          {onPageChange && totalPages > 1 && (
            <Pagination
              currentPage={currentPage}
              totalPages={totalPages}
              onPageChange={onPageChange}
              loading={loading}
            />
          )}
        </>
      )}
    </div>
  );
};
