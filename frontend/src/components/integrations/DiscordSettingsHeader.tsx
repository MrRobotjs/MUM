import { useNavigate } from '@tanstack/react-router'
import { PageHeader } from '..'
import { useAuth } from '../../contexts/AuthContext'
import { appPaths } from '../../router/appLinks'
import { canOpenPage } from '../../router/routePaths'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const TABS = [
  { path: appPaths.discordSettings, label: 'Sign-in and invites' },
  { path: appPaths.discordBot, label: 'Bot' },
] as const

/** The top of the Discord settings: its two pages as tabs, for whoever can open both. */
export const DiscordSettingsHeader = ({ page }: { page: typeof TABS[number]['path'] }) => {
  const { hasPermission } = useAuth()
  const navigate = useNavigate()
  const tabs = TABS.filter((tab) => canOpenPage(tab.path, hasPermission))
  return (
    <>
      <PageHeader title="Discord Settings" description="Sign in with Discord, and MUM’s own bot for your Discord server" />
      {tabs.length > 1 && (
        <Tabs value={page} onValueChange={(path) => void navigate({ to: path })}>
          <TabsList aria-label="Discord settings">
            {tabs.map((tab) => <TabsTrigger key={tab.path} value={tab.path}>{tab.label}</TabsTrigger>)}
          </TabsList>
        </Tabs>
      )}
    </>
  )
}
