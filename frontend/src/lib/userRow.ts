import type { AccessState } from './profileMetadata';
import type { HistoryService } from './playHistory';
import type { AccountBadge } from './serviceBadges';
import type { AccountRole } from './accountRoles';
import type { PersonServer } from './personServers';

/** One account as cards and tables show it: a person, or a server account on its own. */
export type UserRow = Partial<import('../lib/avatarCharacters').AvatarChoice> & {
  uuid: string;
  username?: string;
  email?: string;
  external_email?: string;
  user_type: string;
  display_name?: string;
  avatar_url?: string | null;
  created_at?: string;
  last_streamed_at?: string | null;
  last_streamed_source?: 'mum' | HistoryService | null;
  service_join_date?: string | null;
  is_active: boolean;
  /** Invitation or access status of a server account. */
  access_state?: AccessState | null;
  /** Their roles, highest first. */
  roles: AccountRole[];
  /** Badges their servers report. */
  badges?: AccountBadge[];
  linked_service_count: number;
  server_id?: number | null;
  server_nickname?: string;
  service_type?: string;
  libraries?: string[];
  has_all_libraries?: boolean;
  library_policy_known: boolean;
  access_expires_at?: string | null;
  linked_local_user?: {
    uuid: string;
    username?: string | null;
    display_name?: string | null;
  } | null;
  /** When the MUM account (a server account's owner) last signed in. */
  mum_last_login_at?: string | null;
  /** The owner's other server accounts. */
  linked_accounts?: Array<{
    uuid: string;
    service_type: string;
    server_nickname: string;
    username: string;
  }>;
  notes?: string | null;
  /** A person's server accounts (people view only). */
  servers?: PersonServer[];
  /** Removed from every server they were on (people view only). */
  no_server_access?: boolean;
  /** What they watched, for who can see history, and their address, for who can see those (people view only). */
  plays?: number | null;
  watch_seconds?: number | null;
  last_played?: { title: string; parent_title: string | null } | null;
  last_ip?: string | null;
};

/** The keys held while ticking an account. */
export type SelectionModifiers = {
  shiftKey?: boolean;
  ctrlKey?: boolean;
  metaKey?: boolean;
  source?: 'row' | 'card' | 'checkbox';
};
