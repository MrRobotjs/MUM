import { useAuth } from '../../contexts/AuthContext';
import { useTheme } from '../../contexts/ThemeContext';
import { useProfilesFeature } from '../../hooks/useProfile';
import { appPaths } from '../../router/appLinks';
import { LOGIN_PATH, ACCOUNT_PATH, canOpenPage } from '../../router/routePaths';
"use client"

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import {
  faRightFromBracket,
  faUserCircle,
  faGear,
  faSliders,
  faMoon,
  faSun,
  faDesktop,
} from "@fortawesome/free-solid-svg-icons"

import { UserAvatar } from "@/components/users/UserAvatar"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Button } from "@/components/ui/button"
import { requestJson } from "@/util/apiClient"
import { clearAccessToken } from "@/util/tokenStore"
import { useNavigate } from "@tanstack/react-router"

import type { AvatarChoice } from "../../lib/avatarCharacters"

export function NavUser({
  user,
}: {
  user: {
    name: string
    avatar?: AvatarChoice
  }
}) {
  const navigate = useNavigate()
  const { hasPermission } = useAuth()
  const profiles = useProfilesFeature()
  const { theme, setTheme } = useTheme()
  const themeLabel = theme === 'dark' ? 'Dark' : theme === 'light' ? 'Light' : 'System'

  const handleLogout = async () => {
    try {
      // Use keepalive so the request can complete even during navigation/unload
      await requestJson('/api/auth/logout', { method: 'POST', keepalive: true })
    } catch (_error) {
      // Ignore logout errors; proceed with client-side cleanup
    } finally {
      clearAccessToken()
      navigate({ to: LOGIN_PATH, replace: true })
    }
  }

  return (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Account menu"
              title="Account menu"
              className="rounded-full data-[state=open]:bg-accent"
            >
              <UserAvatar user={{ ...user.avatar, display_name: user.name, user_type: 'local' }} />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="w-64 max-w-[calc(100vw-1rem)] rounded-lg"
            side="bottom"
            align="end"
            sideOffset={6}
            collisionPadding={8}
          >
            <DropdownMenuLabel className="p-0 font-normal">
              <div className="flex flex-col items-center gap-2 rounded-md bg-muted/50 px-4 py-5 text-center text-sm">
                <UserAvatar user={{ ...user.avatar, display_name: user.name, user_type: 'local' }} className="size-20 text-4xl" />
                <div className="grid w-full gap-1 leading-tight">
                  <span className="truncate font-semibold">{user.name}</span>
                </div>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              {profiles && (
              <DropdownMenuItem onSelect={() => navigate({ to: appPaths.ownProfile })}>
                <FontAwesomeIcon icon={faUserCircle} className="h-4 w-4" />
                View Profile
              </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={() => navigate({ to: ACCOUNT_PATH })}>
                <FontAwesomeIcon icon={faSliders} className="h-4 w-4" />
                Account Settings
              </DropdownMenuItem>
              {canOpenPage('/admin/settings', hasPermission) && (
              <DropdownMenuItem onSelect={() => navigate({ to: canOpenPage('/admin/settings/general', hasPermission) ? '/admin/settings/general' : '/admin/settings' })}>
                <FontAwesomeIcon icon={faGear} className="h-4 w-4" />
                App Settings
              </DropdownMenuItem>
              )}
              {/* Appearance stays open so the theme can be cycled in place. */}
              <DropdownMenuItem onSelect={(event) => {
                event.preventDefault()
                setTheme(theme === 'dark' ? 'light' : theme === 'light' ? 'system' : 'dark')
              }}>
                <FontAwesomeIcon icon={theme === 'dark' ? faMoon : theme === 'light' ? faSun : faDesktop} className="h-4 w-4" />
                Appearance <span className="ml-auto text-xs text-muted-foreground">{themeLabel}</span>
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={handleLogout}>
              <FontAwesomeIcon icon={faRightFromBracket} className="h-4 w-4" />
              Log out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
  )
}
