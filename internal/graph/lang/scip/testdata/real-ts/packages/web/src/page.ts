import { open } from 'api';

export function page(): number {
  return open().size();
}
