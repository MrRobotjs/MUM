import { useRef, useState } from 'react';
import { faCheck, faChevronLeft, faChevronRight, faPen, faRotateLeft, faUserPen } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon as Icon } from '@fortawesome/react-fontawesome';
import { useAlerts } from '../../contexts/AlertContext';
import { saveAvatar, type AccountAvatar, type useAccountAvatar } from '../../hooks/useAccountAvatar';
import { avatarCharacters, avatarSources } from '../../lib/avatarCharacters';
import { Button } from '../ui/button';
import { ResponsiveDialog } from '../ui/responsive-dialog';
import { UserAvatar } from './UserAvatar';
import './EditAvatar.css';

const colors = ['#8B83F6', '#529AF7', '#28BDB2', '#87CE73', '#FFBF5B', '#F77C68', '#EE80B3', '#9CAABC'];
const pageSize = 8;
const pages = Math.ceil(avatarCharacters.length / pageSize);

type Props = { account: ReturnType<typeof useAccountAvatar>; name: string };

export function EditAvatar({ account, name }: Props) {
  const [original, setOriginal] = useState<AccountAvatar>();
  const [character, setCharacter] = useState(0);
  const [color, setColor] = useState(colors[0]);
  const [page, setPage] = useState(0);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const pending = useRef(false);
  const { success } = useAlerts();
  const valid = /^#[0-9A-F]{6}$/.test(color);
  const background = valid ? color : colors[0];
  const stale = original && original.avatar_revision !== account.current?.avatar_revision;
  const changed = original && (original.avatar_character !== character || (character !== 0 && original.avatar_color !== color));

  function open() {
    if (!account.current) return;
    const id = account.current.avatar_character || 1;
    setOriginal(account.current);
    setCharacter(id);
    setPage(Math.floor((id - 1) / pageSize));
    setColor(account.current.avatar_color || colors[0]);
    setFailed(false);
  }

  function close() {
    if (!pending.current) setOriginal(undefined);
  }

  async function save() {
    if (!original || !changed || stale || failed || pending.current || !valid) return;
    pending.current = true;
    setBusy(true);
    try {
      const saved = await saveAvatar(original, { avatar_character: character, avatar_color: character ? color : '' });
      await account.mutate(saved, { revalidate: false });
      setOriginal(undefined);
      success('Avatar saved.');
    } catch {
      setFailed(true);
      void account.mutate().catch(() => {});
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  return <>
    {account.error ? <Button size="sm" variant="outline" onClick={() => void account.mutate().catch(() => {})}>Retry loading avatar</Button> :
      <Button size="sm" variant="outline" disabled={!account.current} onClick={open}><Icon icon={faPen} />Edit avatar</Button>}
    <ResponsiveDialog open={Boolean(original)} onOpenChange={value => { if (!value) close(); }}
      size="md" title="Edit avatar" icon={faUserPen} description="Choose a character and a background color."
      footerClassName="avatar-actions" closeButton={!busy}
      footer={<>
        <Button variant="ghost" disabled={busy} onClick={() => { setCharacter(0); setColor(colors[0]); }}><Icon icon={faRotateLeft} />Reset</Button>
        <Button variant="outline" disabled={busy} onClick={close}>Cancel</Button>
        <Button disabled={busy || !changed || !valid || failed || Boolean(stale)} onClick={() => void save()}>{busy ? 'Saving…' : 'Save avatar'}</Button>
      </>}>
      <fieldset disabled={busy} className="avatar-editor">
        <div className="avatar-picker">
          <div className="avatar-preview">
            <UserAvatar user={{ display_name: name, user_type: 'local', avatar_character: character, avatar_color: background }} className="size-27 text-5xl ring-0 md:size-40 md:text-7xl" />
            <strong className="hidden text-sm font-medium text-muted-foreground md:block">{avatarCharacters[character - 1] || 'Initial'}</strong>
          </div>
          <div>
            <div className="avatar-pages">
              <h3>Character</h3>
              <Button variant="outline" size="icon-sm" aria-label="Previous characters" onClick={() => setPage((page + pages - 1) % pages)}><Icon icon={faChevronLeft} /></Button>
              <span aria-live="polite">{page + 1} / {pages}</span>
              <Button variant="outline" size="icon-sm" aria-label="Next characters" onClick={() => setPage((page + 1) % pages)}><Icon icon={faChevronRight} /></Button>
            </div>
            <div className="avatar-choices">
              {avatarCharacters.slice(page * pageSize, (page + 1) * pageSize).map((label, offset) => {
                const id = page * pageSize + offset + 1;
                const selected = character === id;
                return <button key={id} type="button" title={label} aria-label={label} aria-pressed={selected} onClick={() => setCharacter(id)}>
                  <span style={{ backgroundColor: selected ? background : 'transparent' }}>
                    <img {...avatarSources(id)} alt="" className="size-full rounded-full" />
                  </span>
                  {selected && <b><Icon icon={faCheck} /></b>}
                </button>;
              })}
            </div>
          </div>
        </div>
        {character !== 0 && <div className="avatar-palette">
          <h3>Background color</h3>
          <div className="avatar-tones">
            <div>{colors.map(tone => <button key={tone} type="button" style={{ backgroundColor: tone }}
              aria-label={tone} aria-pressed={tone === color} onClick={() => setColor(tone)}>{tone === color && <Icon icon={faCheck} />}</button>)}</div>
            <div className="avatar-custom">
              <input aria-label="Custom color" type="color" value={background} onChange={e => setColor(e.target.value.toUpperCase())} />
              <input aria-label="Hex color" aria-invalid={!valid} value={color} maxLength={7} onChange={e => setColor(e.target.value.toUpperCase())} />
            </div>
          </div>
          {!valid && <small role="alert">Use six hex digits, such as #8B83F6.</small>}
        </div>}
        {failed ? <p role="alert">Could not confirm the save. Close and reopen the editor to check your avatar.</p> :
          stale && !busy && <p role="alert">Your avatar changed. Close and reopen the editor to load it.</p>}
      </fieldset>
    </ResponsiveDialog>
  </>;
}
