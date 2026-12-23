import { useState } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faDiscord } from '@fortawesome/free-brands-svg-icons'
import { discordMarkdown, type DiscordPreview as Preview } from '../../lib/destinations'
import { cn } from '@/lib/utils'

// Discord's own dark chat colours, so the preview looks like the channel
// whichever MUM theme is on.
const DISCORD_CHAT = 'bg-[#313338] text-[#dbdee1]'
const DISCORD_EMBED = 'bg-[#2b2d31]'
const DISCORD_NAME = 'text-[#f2f3f5]'
const DISCORD_MUTED = 'text-[#949ba4]'
const DISCORD_DARK = 'bg-[#1e1f22]'

const Formatted = ({ text }: { text: string }) => (
  <>
    {discordMarkdown(text).map((s, i) => (
      <span key={i} className={cn(s.bold && 'font-semibold', s.italic && 'italic', s.underline && 'underline', s.strike && 'line-through',
        s.code && cn('rounded px-1 font-mono text-[85%]', DISCORD_DARK), s.spoiler && cn('rounded px-0.5', DISCORD_DARK), s.link && 'text-[#00a8fc]')}>{s.text}</span>
    ))}
  </>
)

// Discord leaves out a picture it can't load, such as an album with no cover.
const Picture = ({ src, className }: { src: string; className: string }) => {
  const [failed, setFailed] = useState(false)
  return failed ? null : <img src={src} alt="" onError={() => setFailed(true)} className={className} />
}

/**
 * One webhook message as Discord shows it in a channel: the poster's name and
 * picture, then the embed with its colour bar, title, text, poster, links and time.
 */
export const DiscordPreview = ({ preview }: { preview: Preview }) => {
  const time = `Today at ${new Date(preview.timestamp).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`
  const bar = preview.colour ? `#${preview.colour.toString(16).padStart(6, '0')}` : '#4e5058'
  return (
    <div className="space-y-2">
      <div className={cn('rounded-lg p-4 text-[15px] leading-snug', DISCORD_CHAT)} role="img" aria-label={`Discord preview: ${preview.title}. ${preview.description}`}>
        <div className="flex gap-4">
          {preview.avatarUrl
            ? <img src={preview.avatarUrl} alt="" className="size-10 shrink-0 rounded-full object-cover" />
            : <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-[#5865f2] text-white"><FontAwesomeIcon icon={faDiscord} className="text-lg" /></div>}
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-baseline gap-x-1.5">
              <span className={cn('font-medium', DISCORD_NAME)}>{preview.username ?? 'Webhook'}</span>
              <span className="rounded bg-[#5865f2] px-1 text-[10px] leading-4 font-semibold text-white">APP</span>
              <span className={cn('text-xs', DISCORD_MUTED)}>{time}</span>
            </div>
            <div className={cn('mt-1 max-w-130 rounded border-l-4 py-2 pr-4 pl-3', DISCORD_EMBED)} style={{ borderLeftColor: bar }}>
              <div className="flex items-start gap-4">
                <div className="min-w-0 flex-1">
                  {preview.title ? <p title={preview.url ?? undefined} className={cn('font-semibold wrap-break-word', preview.url ? 'text-[#00a8fc]' : DISCORD_NAME)}><Formatted text={preview.title} /></p> : null}
                  {preview.description ? <p className="mt-2 text-sm wrap-break-word whitespace-pre-wrap"><Formatted text={preview.description} /></p> : null}
                  {preview.fields.map((field) => (
                    <div key={field.name} className="mt-2 text-sm">
                      <p className={cn('font-semibold', DISCORD_NAME)}>{field.name}</p>
                      <p className="wrap-break-word"><Formatted text={field.value} /></p>
                    </div>
                  ))}
                </div>
                {preview.thumbnail ? <Picture key={preview.thumbnail} src={preview.thumbnail} className="mt-1 max-h-20 max-w-20 shrink-0 rounded object-contain" /> : null}
              </div>
              {preview.image ? <Picture key={preview.image} src={preview.image} className="mt-4 max-h-75 max-w-full rounded object-contain" /> : null}
              <p className={cn('mt-2 text-xs', DISCORD_MUTED)}>{time}</p>
            </div>
          </div>
        </div>
      </div>
      {!preview.username || !preview.avatarUrl
        ? <p className="text-xs text-muted-foreground">Where no username or avatar is set, Discord uses the webhook’s own.</p>
        : null}
    </div>
  )
}

export default DiscordPreview
