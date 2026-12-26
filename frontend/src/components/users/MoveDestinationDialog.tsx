import {useCallback, useEffect, useState} from 'react';
import {Button} from '../ui/button';
import {ResponsiveDialog} from '../ui/responsive-dialog';
import {MUMAccountPicker} from './MUMAccountPicker';
import type {MUMAccountOption} from '../../lib/mumAccounts';
import { faArrowRightArrowLeft } from '@fortawesome/free-solid-svg-icons';

// Choosing the MUM account a server account moves to. The account it belongs
// to now is not offered.
export function MoveDestinationDialog({open, accountName, exclude, onClose, onChoose}: {
  open: boolean; accountName: string; exclude: string;
  onClose: () => void; onChoose: (account: MUMAccountOption) => void;
}) {
  const [choice, setChoice] = useState<MUMAccountOption | null>(null);
  useEffect(() => { if (open) setChoice(null); }, [open]);
  const offered = useCallback((account: MUMAccountOption) => account.uuid !== exclude, [exclude]);
  return <ResponsiveDialog icon={faArrowRightArrowLeft} open={open} onOpenChange={value => { if (!value) onClose(); }}
    title="Move to another account"
    description={`Choose the MUM account ${accountName} moves to. You'll see the move before anything changes.`}
    footer={[
      <Button key="cancel" variant="outline" onClick={onClose}>Cancel</Button>,
      <Button key="next" disabled={!choice} onClick={() => { if (choice) onChoose(choice); }}>Preview the move</Button>,
    ]}>
    <MUMAccountPicker id="move-destination" offered={offered} selected={choice} onSelect={setChoice} />
  </ResponsiveDialog>;
}

export default MoveDestinationDialog;
