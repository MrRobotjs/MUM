/** The servers on the landing page: what they hold and what MUM can do with each. */
export const servers = [
  { name: 'Plex', holds: 'Movies, shows and music', colour: '#e0a000', can: [true, true, true, true, true] },
  { name: 'Jellyfin', holds: 'Movies, shows and music', colour: '#a83bf0', can: [true, true, true, true, true] },
  { name: 'Emby', holds: 'Movies, shows and music', colour: '#22b35e', can: [true, true, true, true, true] },
  { name: 'Tofa', holds: 'Movies and shows', colour: '#14b8a6', can: [true, false, true, true, false] },
  { name: 'Audiobookshelf', holds: 'Audiobooks and podcasts', colour: '#a8783a', can: [true, true, true, false, true] },
  { name: 'Kavita', holds: 'Comics, manga and books', colour: '#2fae86', can: [true, true, true, false, false] },
  { name: 'Komga', holds: 'Comics and manga', colour: '#ea4a35', can: [true, true, true, false, false] },
  { name: 'RomM', holds: 'Retro games', colour: '#6f67dd', can: [true, false, true, false, false] },
];

export const abilities = ['Invites and accounts', 'Library access per person', 'Browse titles', 'See and stop streams', 'Bring in old history'];

const onList = ['Plex', 'Jellyfin', 'Emby', 'Audiobookshelf', 'Kavita', 'RomM'];
export const guestServers = servers.filter((server) => onList.includes(server.name));

/** Invented people, and which of the servers above each can open at first. */
export const guests = [
  { name: 'Marisol', opens: [true, true, false, false, false, false] },
  { name: 'Theo', opens: [true, true, true, false, true, false] },
  { name: 'Priya', opens: [true, false, true, true, false, false] },
  { name: 'Jun', opens: [true, false, false, false, false, true] },
  { name: 'Wren', opens: [false, true, false, true, true, false] },
  { name: 'Nora', opens: [true, true, true, true, true, true] },
];

export const compose = `services:
  mum:
    image: ghcr.io/mrrobotjs/mum:edge
    restart: unless-stopped
    ports:
      - "5699:5699"
    volumes:
      - mum-data:/data # back this up
    environment:
      TZ: America/New_York # your time zone
    stop_grace_period: 30s

volumes:
  mum-data:`;
