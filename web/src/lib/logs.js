export const LOG_LEVELS = ['warn', 'error', 'fatal'];

// mergeLogs appends newer lines (by id) and keeps at most max of the newest lines.
export function mergeLogs(existing, incoming, max = 1000) {
  const lastId = existing.at(-1)?.id ?? 0;
  const fresh = incoming.filter(l => l.id > lastId);
  if (!fresh.length) return existing;
  const all = existing.concat(fresh);
  return all.length > max ? all.slice(all.length - max) : all;
}

export function filterLogs(logs, levels, query) {
  const q = query.trim().toLowerCase();
  return logs.filter(l => levels.includes(l.level) && (!q || l.message.toLowerCase().includes(q)));
}

export function countLevels(logs) {
  const counts = Object.fromEntries(LOG_LEVELS.map(l => [l, 0]));
  for (const l of logs) if (l.level in counts) counts[l.level]++;
  return counts;
}

export function logTime(ts) {
  const d = new Date(ts);
  const pad = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
