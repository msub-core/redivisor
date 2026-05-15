// formatBytes turns a byte count into a short, human-friendly string.
// We default to IEC units (KiB) because that matches Redis's own
// reporting style and avoids the ambiguity of "1 MB" meaning 10^6
// or 2^20.
export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return '—';
  if (n === 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  const exp = Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1);
  const value = n / Math.pow(1024, exp);
  // 3 significant digits for values below 100, 1 decimal for the rest.
  const formatted = value >= 100 ? value.toFixed(0) : value.toPrecision(3);
  return `${formatted} ${units[exp]}`;
}

// formatDuration returns "1.2 s", "00:01:23", or "—" depending on the
// magnitude. start/finish may be undefined (queued or still running).
export function formatDuration(start?: string, finish?: string): string {
  if (!start || !finish) return '—';
  const ms = Date.parse(finish) - Date.parse(start);
  if (!Number.isFinite(ms) || ms < 0) return '—';
  if (ms < 1000) return `${ms} ms`;
  if (ms < 10_000) return `${(ms / 1000).toFixed(2)} s`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)} s`;
  const totalSec = Math.round(ms / 1000);
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const pad = (n: number) => n.toString().padStart(2, '0');
  return h > 0 ? `${pad(h)}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}
