import type { ReactNode } from 'react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import type { RequestFilters } from '../../lib/requests'

export const RequestListError = ({ error }: { error: unknown }) => <Alert variant="destructive"><AlertDescription>{(error as Error).message}</AlertDescription></Alert>

/** Rows while a list loads. */
export const RowSkeletons = () => <div className="space-y-px overflow-hidden rounded-xl border">{Array.from({ length: 5 }).map((_, i) => <Skeleton key={i} className="h-22 w-full rounded-none" />)}</div>

/** What an empty list says; with a search or type chosen, that they match nothing. */
export const EmptyRequests = ({ filters, children }: { filters: RequestFilters & { status?: string }; children: ReactNode }) => (
  <div className="rounded-xl border bg-muted/20 px-6 py-10 text-center text-sm text-muted-foreground">
    {filters.q || filters.type || filters.status ? 'Nothing matches these filters.' : children}
  </div>
)

export const ShowMore = ({ onClick }: { onClick: () => void }) => <div className="flex justify-center"><Button variant="outline" size="sm" onClick={onClick}>Show more</Button></div>
