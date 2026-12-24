import { open, Sink } from './store';

export function run(sink: Sink): number {
  const store = open();
  store.write('x');
  sink.write('y');
  return store.size();
}
