import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { faRotateRight } from '@fortawesome/free-solid-svg-icons';
import { Badge } from '../ui/badge';

/** Beside a setting MUM reads only when it starts; amber once a saved change is waiting. */
export const RestartBadge = ({ waiting }: { waiting: boolean }) => (
  <Badge variant={waiting ? 'warning' : 'secondary'}>
    <FontAwesomeIcon icon={faRotateRight} aria-hidden="true" />
    {waiting ? 'Waiting for restart' : 'Requires restart'}
  </Badge>
);
