// createSequencer tracks overlapping async loads. Every call returns a ticket;
// only the newest ticket is "latest", so stale responses finishing out of order
// can be dropped instead of overwriting newer data.
export function createSequencer() {
  let latest = 0;
  return () => {
    const id = ++latest;
    return { isLatest: () => id === latest };
  };
}
