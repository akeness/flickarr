export async function apiFetch(path, opts = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

export function subscribeEvents(onEvent) {
  let es;
  try {
    es = new EventSource('/api/events');
    es.onmessage = (e) => {
      try { onEvent(JSON.parse(e.data)); } catch {}
    };
  } catch {}
  return () => { try { es?.close(); } catch {} };
}

export function fmtBytes(bytes) {
  const b = Number(bytes || 0);
  if (b <= 0) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0, v = b;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(v >= 10 || i < 2 ? 1 : 2)} ${units[i]}`;
}

export function timeAgo(ts) {
  if (!ts) return 'never';
  const diff = Math.max(1, Math.floor((Date.now() - Number(ts)) / 1000));
  if (diff < 60) return `${diff}s ago`;
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
  return `${Math.floor(diff / 86400)}d ago`;
}
