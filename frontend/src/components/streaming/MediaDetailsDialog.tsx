import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ActiveSession } from '@/types/streaming';
import { Button } from '@/components/ui/button';
import { useAlerts } from '@/contexts/AlertContext';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faCopy } from '@fortawesome/free-solid-svg-icons';

interface MediaDetailsDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    session: ActiveSession;
}

interface MediaDetailItem {
    label: string;
    value: string | number | null | undefined;
}

const DetailCard = ({ label, value }: MediaDetailItem) => (
    <div className="flex flex-col rounded-lg border border-border bg-surface p-3">
        <span className="text-[10px] uppercase text-muted-foreground font-semibold tracking-wider mb-1">{label}</span>
        <span className="text-sm font-medium text-foreground truncate" title={String(value)}>{value ?? 'N/A'}</span>
    </div>
);

export function MediaDetailsDialog({ open, onOpenChange, session }: MediaDetailsDialogProps) {
    const { success, error: showError } = useAlerts();

    const details = {
        path: session.media_path,
        duration: session.media_duration,
        bitrate: session.media_bitrate,
        width: session.media_width,
        height: session.media_height,
        aspectRatio: session.media_aspect_ratio,
        audioChannels: session.media_audio_channels,
        audioCodec: session.media_audio_codec,
        videoCodec: session.media_video_codec,
        videoResolution: session.media_video_resolution,
        container: session.media_container,
        videoFrameRate: session.media_video_frame_rate,
        videoProfile: session.media_video_profile,
        hasVoiceActivity: session.media_has_voice_activity,
        author: session.media_author,
        publisher: session.media_publisher,
        isbn: session.media_isbn,
        genres: session.media_genres,
        chapterTitle: session.media_chapter_title,
        chapterIndex: session.media_chapter_index,
        chapterCount: session.media_chapter_count,
        mediaPlayer: session.media_player,
        abridged: session.media_abridged,
        explicit: session.media_explicit,
        language: session.media_language,
        series: session.media_series,
    };

    // Formatting helpers
    const formatDuration = (ms?: number) => {
        if (!ms) return 'N/A';
        const totalSeconds = Math.floor(ms / 1000);
        const h = Math.floor(totalSeconds / 3600);
        const m = Math.floor((totalSeconds % 3600) / 60);
        const s = totalSeconds % 60;
        return `${h.toString().padStart(2, '0')}:${m.toString().padStart(2, '0')}:${s.toString().padStart(2, '0')}`;
    };

    const formatBitrate = (kbps?: number) => {
        if (!kbps) return 'N/A';
        if (kbps >= 1000) return `${(kbps / 1000).toFixed(1)} Mbps`;
        return `${kbps.toFixed(0)} kbps`;
    };

    const handleCopyPath = async () => {
        if (details.path) {
            try {
                await navigator.clipboard.writeText(details.path);
                success('Path copied to clipboard');
            } catch (err) {
                showError('Failed to copy path');
            }
        }
    };

    const hasVoiceActivity = details.hasVoiceActivity == null ? undefined :
        details.hasVoiceActivity === 1 ||
        details.hasVoiceActivity === '1' ||
        details.hasVoiceActivity === true;
    const hasVideo =
        Boolean(details.videoCodec) ||
        Boolean(details.videoProfile) ||
        Boolean(details.videoResolution) ||
        Boolean(details.width) ||
        Boolean(details.height);

    const chapterIndex = typeof details.chapterIndex === 'number' ? details.chapterIndex : undefined;
    const chapterCount = typeof details.chapterCount === 'number' ? details.chapterCount : undefined;
    const chapterTitle = details.chapterTitle ? String(details.chapterTitle) : '';
    let chapterValue: string | undefined;
    if (chapterIndex && chapterCount) {
        chapterValue = `Chapter ${chapterIndex} / ${chapterCount}${chapterTitle ? `: ${chapterTitle}` : ''}`;
    } else if (chapterTitle) {
        chapterValue = chapterTitle;
    }

    const detailItems: MediaDetailItem[] = [
        { label: 'DURATION', value: formatDuration(details.duration as number | undefined) },
        { label: 'BITRATE', value: formatBitrate(details.bitrate as number | undefined) },
        { label: 'WIDTH', value: details.width, },
        { label: 'HEIGHT', value: details.height, },
        { label: 'ASPECT RATIO', value: details.aspectRatio, },
        { label: 'AUDIO CHANNELS', value: details.audioChannels, },
        { label: 'AUDIO CODEC', value: details.audioCodec ? String(details.audioCodec).toUpperCase() : 'N/A' },
        { label: 'VIDEO CODEC', value: details.videoCodec ? String(details.videoCodec).toUpperCase() : 'N/A' },
        { label: 'VIDEO RESOLUTION', value: details.videoResolution, },
        { label: 'CONTAINER', value: details.container ? String(details.container).toUpperCase() : 'N/A' },
        { label: 'VIDEO FRAME RATE', value: details.videoFrameRate, },
        { label: 'VIDEO PROFILE', value: details.videoProfile ? String(details.videoProfile).toUpperCase() : 'N/A' },
        { label: 'HAS VOICE ACTIVITY', value: hasVoiceActivity ? 'Yes' : hasVoiceActivity === false ? 'No' : undefined },
        { label: 'AUTHOR', value: details.author },
        { label: 'SERIES', value: details.series },
        { label: 'PUBLISHER', value: details.publisher },
        { label: 'ISBN', value: details.isbn },
        { label: 'LANGUAGE', value: details.language },
        { label: 'GENRES', value: details.genres },
        { label: 'MEDIA PLAYER', value: details.mediaPlayer },
        { label: 'CHAPTER', value: chapterValue },
        { label: 'ABRIDGED', value: details.abridged === true ? 'Yes' : details.abridged === false ? 'No' : undefined },
        { label: 'EXPLICIT', value: details.explicit === true ? 'Yes' : details.explicit === false ? 'No' : undefined },
    ];

    return (
        <ResponsiveDialog size="md"
            open={open}
            onOpenChange={onOpenChange}
            title={<span className="text-base font-bold tracking-wide uppercase">MEDIA DETAILS</span>}
            contentClassName="p-0 gap-0 overflow-hidden"
            headerClassName="px-6 py-4 border-b border-border bg-surface-raised"
            bodyClassName="p-0"
        >
            <div className="max-h-[80vh] overflow-y-auto">
                <div className="p-6 space-y-6">

                    {/* Path Section */}
                    <div className="rounded-lg border border-border bg-surface p-4 flex items-center justify-between group">
                        <div className="flex flex-col min-w-0 pr-4">
                            <span className="text-[10px] uppercase text-muted-foreground font-semibold tracking-wider mb-1">PATH</span>
                            <span className="text-sm font-medium text-foreground break-all leading-relaxed font-mono">
                                {details.path || 'Path unavailable'}
                            </span>
                        </div>
                        {details.path && (
                            <Button
                                variant="ghost"
                                size="icon"
                                onClick={handleCopyPath}
                                aria-label="Copy path"
                                className="text-muted-foreground hover:text-foreground hover:bg-accent shrink-0"
                            >
                                <FontAwesomeIcon icon={faCopy} />
                            </Button>
                        )}
                    </div>

                    {/* Grid Details */}
                    <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
                        {detailItems
                            .filter((item) => {
                                const hiddenWhenNoVideo = new Set([
                                    'WIDTH',
                                    'HEIGHT',
                                    'ASPECT RATIO',
                                    'VIDEO RESOLUTION',
                                    'VIDEO FRAME RATE',
                                ]);
                                if (!hasVideo && hiddenWhenNoVideo.has(item.label)) return false;
                                const value = item.value;
                                if (value === null || value === undefined || value === '') return false;
                                if (value === 'N/A' && !['VIDEO CODEC', 'VIDEO PROFILE'].includes(item.label)) return false;
                                return true;
                            })
                            .map((item) => (
                                <DetailCard key={item.label} label={item.label} value={item.value} />
                            ))}
                    </div>

                </div>
            </div>
        </ResponsiveDialog>
    );
}
