// Character numbers are saved on accounts. Keep this order when adding artwork.
export const avatarCharacters = [
  'Jade dragon', 'Gold paladin', 'Crimson witch', 'Ice giant', 'Masked duelist', 'Raven oracle', 'Forest elf', 'Desert djinn', 'Sun priestess', 'Deep sea kraken', 'Flame knight', 'White stag king', 'Storm monk', 'Mushroom druid', 'Bat gargoyle', 'Ruby empress',
  'Neon android', 'Martian ambassador', 'Galactic bounty hunter', 'Pink haired hacker', 'Retro television robot', 'Blue space squid', 'Gold space marine', 'Emerald cyborg woman', 'Orange astronaut cat', 'Chrome racer', 'Crystal alien', 'Teal drone', 'Starship admiral', 'Purple mutant mantis', 'Solar sentinel', 'Radioactive slime scientist',
  'Red panda courier', 'White tiger', 'Top hat penguin', 'Barn owl scholar', 'Golden retriever pilot', 'Raccoon thief', 'Black panther king', 'Calico cat wizard', 'Steampunk hare', 'Grizzly lumberjack', 'Cobra pharaoh', 'Otter sailor', 'Shiba ninja', 'Blue jay bard', 'Highland cow', 'Axolotl medic',
  'Spaghetti western outlaw', 'Masked wrestler', 'Pink mohawk punk', 'Film noir spy', 'Reggae DJ', 'Victorian ghost bride', 'Boxing champion', 'Disco diva', 'Haunted pumpkin', 'Skull mariachi', 'Motorcycle racer', 'Swamp zombie', 'Blue haired rock singer', 'Red bearded viking', 'Gold mask carnival dancer', 'Deep sea diver',
  'Red horned dragon head', 'Golden firebird with wings spread', 'Violet owl', 'Blue unicorn head', 'Green hydra', 'White yeti', 'Sea serpent', 'Three headed hellhound', 'Retro boombox', 'Striped popcorn bucket', 'Flying saucer', 'Game controller', 'Film projector', 'Blue arcade cabinet', 'Retro movie camera', 'Red headphones',
];

export type AvatarChoice = { avatar_character: number; avatar_color: string };

export function hasAvatar(value: Partial<AvatarChoice>): value is AvatarChoice {
  const { avatar_character: id, avatar_color: color } = value;
  return typeof id === 'number' && Number.isInteger(id) && id >= 1 && id <= avatarCharacters.length &&
    typeof color === 'string' && /^#[0-9A-F]{6}$/.test(color);
}

// The browser uses the rendered width and screen density for each avatar.
export function avatarSources(id: number) {
  const base = '/images/avatars/' + id + '-';
  return {
    src: base + '96.webp',
    srcSet: [48, 96, 160, 288].map(width => base + width + '.webp ' + width + 'w').join(', '),
    sizes: 'auto, 96px',
    loading: 'lazy' as const,
    decoding: 'async' as const,
  };
}
