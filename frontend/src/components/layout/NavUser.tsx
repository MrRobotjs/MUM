import { useAuth } from '../../contexts/AuthContext';
import { useTheme } from '../../contexts/ThemeContext';
import { LOGIN_PATH, ACCOUNT_PATH } from '../../router/routePaths';
"use client"

import { FontAwesomeIcon } from "@fortawesome/react-fontawesome"
import {
  faRightFromBracket,
  faUserCircle,
  faGear,
  faMoon,
  faSun,
  faDesktop,
} from "@fortawesome/free-solid-svg-icons"

import {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from "@/components/ui/avatar"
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

export function NavUser({
  user,
}: {
  user: {
    name: string
    avatar: string
  }
}) {
  const navigate = useNavigate()
  const { hasAdminAccess } = useAuth()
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

  const getInitials = (name: string) => {
    return name
      .split(' ')
      .map((n) => n[0])
      .join('')
      .toUpperCase()
      .slice(0, 2)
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
              <Avatar className="size-8 rounded-full">
                <AvatarImage src={user.avatar} alt={user.name} />
                <AvatarFallback className="rounded-full bg-primary/20 text-primary">
                  {getInitials(user.name || 'U')}
                </AvatarFallback>
              </Avatar>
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
                <Avatar className="size-20 rounded-full">
                  <AvatarImage src={user.avatar} alt={user.name} />
                  <AvatarFallback className="rounded-full bg-primary/20 text-2xl text-primary">
                    {getInitials(user.name || 'U')}
                  </AvatarFallback>
                </Avatar>
                <div className="grid w-full gap-1 leading-tight">
                  <span className="truncate font-semibold">{user.name}</span>
                </div>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem
                onSelect={(event) => {
                  event.preventDefault()
                  navigate({ to: ACCOUNT_PATH })
                }}
              >
                <FontAwesomeIcon icon={faUserCircle} className="h-4 w-4" />
                My Account
              </DropdownMenuItem>
              {hasAdminAccess && (
              <DropdownMenuItem
                onSelect={(event) => {
                  event.preventDefault()
                  navigate({ to: "/admin/settings/general" })
                }}
              >
                <FontAwesomeIcon icon={faGear} className="h-4 w-4" />
                App Settings
              </DropdownMenuItem>
              )}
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
