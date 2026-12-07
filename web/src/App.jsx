import React, { useEffect, useState, useCallback } from 'react';
import {
  Activity, Bookmark, Check, Compass, Download, ExternalLink, Film, Folder, HardDrive,
  Inbox, LayoutDashboard, ListVideo, Moon, Plus, Radio, RefreshCw, Search, Server, Sliders,
  Sun, Trash2, X, Zap,
} from 'lucide-react';
import { apiFetch, fmtBytes, subscribeEvents, timeAgo } from './api.js';

const DISCOVER_FEEDS = [
  { slug: 'trending-movies', label: 'Trending Movies' },
  { slug: 'trending-tv', label: 'Trending TV' },
  { slug: 'community-most-watched', label: 'Most Watched' },
  { slug: 'philippines-movies', label: 'Philippines' },
  { slug: 'top-rated-movies', label: 'Top Rated' },
  { slug: 'scifi-mystery-tv', label: 'Sci-Fi TV' },
];

export default function App() {
  const [tab, setTab] = useState('dashboard');
  const [theme, setTheme] = useState(() => document.documentElement.dataset.theme || 'light');
  const [toast, setToast] = useState('');
  const [liveConnected, setLiveConnected] = useState(false);

  const [dash, setDash] = useState(null);
  const [library, setLibrary] = useState([]);
  const [profiles, setProfiles] = useState([]);
  const [selectedProfile, setSelectedProfile] = useState('balanced-1080p');

  const [discoverSlug, setDiscoverSlug] = useState('trending-movies');
  const [discoverItems, setDiscoverItems] = useState([]);
  const [discoverQuery, setDiscoverQuery] = useState('');
  const [discoverLoading, setDiscoverLoading] = useState(false);

  const [libType, setLibType] = useState('all');
  const [releaseModal, setReleaseModal] = useState(null);

  const [lists, setLists] = useState([]);
  const [requests, setRequests] = useState([]);
  const [indexers, setIndexers] = useState([]);
  const [clients, setClients] = useState([]);
  const [roots, setRoots] = useState([]);
  const [servers, setServers] = useState([]);

  const [parseInput, setParseInput] = useState('Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.TrueHD.Atmos.HEVC-FraMeSToR.mkv');
  const [parseProfile, setParseProfile] = useState('4k-remux');
  const [parseResult, setParseResult] = useState(null);

  const [newIdx, setNewIdx] = useState({ name: '', protocol: 'torznab', url: '', apiKey: '' });
  const [newClient, setNewClient] = useState({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' });
  const [newRoot, setNewRoot] = useState({ mediaType: 'all', path: '/media', hardlink: true });
  const [newServer, setNewServer] = useState({ name: '', kind: 'jellyfin', url: '', apiKey: '' });
  const [newList, setNewList] = useState({ name: '', url: '', qualityProfile: 'balanced-1080p' });

  const flash = useCallback((msg) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 2600);
  }, []);

  const loadCore = useCallback(async () => {
    try {
      const [d, p, l] = await Promise.all([
        apiFetch('/api/dashboard'),
        apiFetch('/api/profiles'),
        apiFetch('/api/library'),
      ]);
      setDash(d);
      setProfiles(p.profiles || []);
      setLibrary(l.items || []);
      setRequests(d.requests || []);
    } catch {}
  }, []);

  const loadSettings = useCallback(async () => {
    try {
      const [ix, cl, rt, sv, ls] = await Promise.all([
        apiFetch('/api/indexers'),
        apiFetch('/api/clients'),
        apiFetch('/api/roots'),
        apiFetch('/api/servers'),
        apiFetch('/api/lists'),
      ]);
      setIndexers(ix.items || []);
      setClients(cl.items || []);
      setRoots(rt.items || []);
      setServers(sv.items || []);
      setLists(ls.items || []);
    } catch {}
  }, []);

  const loadDiscover = useCallback(async (slug, q = '') => {
    setDiscoverLoading(true);
    try {
      const d = q.trim()
        ? await apiFetch(`/api/search?q=${encodeURIComponent(q.trim())}`)
        : await apiFetch(`/api/discover?list=${encodeURIComponent(slug)}`);
      setDiscoverItems(d.items || []);
    } catch (e) {
      flash(`Discover error: ${e.message}`);
    }
    setDiscoverLoading(false);
  }, [flash]);

  useEffect(() => {
    loadCore();
    loadSettings();
    const unsub = subscribeEvents((ev) => {
      if (ev.type === 'connected') setLiveConnected(true);
      else loadCore();
    });
    return unsub;
  }, [loadCore, loadSettings]);

  useEffect(() => {
    if (tab === 'discover' && discoverItems.length === 0 && !discoverQuery) {
      loadDiscover(discoverSlug);
    }
  }, [tab, discoverSlug, discoverItems.length, discoverQuery, loadDiscover]);

  function toggleTheme() {
    const next = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    document.documentElement.dataset.theme = next;
    try { localStorage.theme = next; } catch {}
  }

  async function addToLibrary(item) {
    try {
      await apiFetch('/api/library', {
        method: 'POST',
        body: JSON.stringify({
          mediaType: item.mediaType || 'movie',
          tmdbId: item.tmdbId,
          imdbId: item.imdbId || '',
          title: item.title,
          year: item.year || 0,
          posterUrl: item.posterUrl || '',
          overview: item.overview || '',
          rating: item.rating || 0,
          releaseDate: item.releaseDate || '',
          qualityProfile: selectedProfile,
          monitored: true,
        }),
      });
      flash(`Added "${item.title}" (${selectedProfile})`);
      loadCore();
    } catch (e) { flash(e.message); }
  }

  async function submitRequest(item) {
    try {
      await apiFetch('/api/requests', {
        method: 'POST',
        body: JSON.stringify({
          mediaType: item.mediaType || 'movie',
          tmdbId: item.tmdbId,
          title: item.title,
          year: item.year || 0,
          posterUrl: item.posterUrl || '',
          requestedBy: 'community',
          qualityProfile: selectedProfile,
        }),
      });
      flash(`Requested "${item.title}"`);
      loadCore();
    } catch (e) { flash(e.message); }
  }

  async function openReleaseSearch(item) {
    setReleaseModal({ item, loading: true, results: [], indexerCount: 0 });
    try {
      const q = item.year ? `${item.title} ${item.year}` : item.title;
      const d = await apiFetch(`/api/releases/search?q=${encodeURIComponent(q)}&type=${encodeURIComponent(item.mediaType)}&profile=${encodeURIComponent(item.qualityProfile)}`);
      setReleaseModal({ item, loading: false, results: d.results || [], indexerCount: d.indexerCount || 0 });
    } catch (e) {
      setReleaseModal({ item, loading: false, results: [], indexerCount: 0, error: e.message });
    }
  }

  async function grabRelease(rel) {
    try {
      const d = await apiFetch('/api/releases/grab', {
        method: 'POST',
        body: JSON.stringify({ title: rel.title, downloadUrl: rel.downloadUrl }),
      });
      flash(`Sent to ${d.client}`);
      setReleaseModal(null);
      loadCore();
    } catch (e) { flash(e.message); }
  }

  async function runParseTest(e) {
    e?.preventDefault();
    try {
      const d = await apiFetch('/api/parse-test', {
        method: 'POST',
        body: JSON.stringify({ release: parseInput, profile: parseProfile }),
      });
      setParseResult(d.result);
    } catch (err) { flash(err.message); }
  }

  const libMap = new Set(library.map((x) => `${x.mediaType}:${x.tmdbId}`));
  const stats = dash?.stats || {};
  const filteredLib = library.filter((x) => libType === 'all' || x.mediaType === libType);

  const navItems = [
    { id: 'dashboard', label: 'Overview', Icon: LayoutDashboard },
    { id: 'discover', label: 'Discover', Icon: Compass },
    { id: 'library', label: 'Library', Icon: Film, cnt: library.length },
    { id: 'requests', label: 'Requests', Icon: Inbox, cnt: stats.pendingRequests || 0 },
    { id: 'queue', label: 'Queue', Icon: Activity, cnt: (dash?.queue || []).length },
    { id: 'lists', label: 'Lists', Icon: ListVideo },
    { id: 'settings', label: 'Settings', Icon: Sliders },
  ];

  const metaByTab = {
    dashboard: { kick: '01 / Mission Control', title: 'Overview & System Status' },
    discover: { kick: '02 / FlickLedger Open Catalog', title: 'Discover Movies & TV' },
    library: { kick: '03 / Unified Store', title: 'Movies & TV Library' },
    requests: { kick: '04 / Community Portal', title: 'Media Requests' },
    queue: { kick: '05 / Live Automation', title: 'Download Queue & Event Log' },
    lists: { kick: '06 / Smart Subscriptions', title: 'FlickLedger & Open Lists' },
    settings: { kick: '07 / Engine & Integrations', title: 'Settings & Quality Scorer' },
  }[tab];

  return (
    <>
      <header className="hdr">
        <div className="w">
          <button className="logo" type="button" onClick={() => setTab('dashboard')} aria-label="FlickArr overview">
            <img src="/favicon.svg" alt="" width="30" height="30" className="logo-mark" />
            <span>Flick<b>Arr</b></span>
          </button>
          <span className="tl">v{dash?.version || '0.1.0'} · unified</span>
          <nav className="nav" aria-label="App navigation">
            {navItems.map((n) => (
              <button key={n.id} type="button" className={`nav-link ${tab === n.id ? 'act' : ''}`} onClick={() => setTab(n.id)}>
                <n.Icon size={14} />
                {n.label}
                {typeof n.cnt === 'number' && n.cnt > 0 ? <span className="nav-cnt">{n.cnt}</span> : null}
              </button>
            ))}
          </nav>
          <div className="hdr-r">
            <button className="btn o xs" type="button" onClick={async () => {
              const d = await apiFetch('/api/scan', { method: 'POST' });
              flash(`Scanned ${d.roots} root(s): ${d.files} file(s), notified ${d.serversNotified} server(s)`);
              loadCore();
            }}>
              <HardDrive size={13} /> Scan
            </button>
            <button className="tg" type="button" onClick={toggleTheme} aria-label="Toggle light/dark theme" title="Toggle theme">
              {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </button>
          </div>
        </div>
      </header>

      <div className="mob-nav" role="tablist" aria-label="Mobile navigation">
        {navItems.map((n) => (
          <button key={n.id} type="button" className={`nav-link ${tab === n.id ? 'act' : ''}`} onClick={() => setTab(n.id)}>
            <n.Icon size={13} />
            {n.label}
            {typeof n.cnt === 'number' && n.cnt > 0 ? <span className="nav-cnt">{n.cnt}</span> : null}
          </button>
        ))}
      </div>

      <main className="app-main">
        <div className="w">
          <div className="page-head">
            <div>
              <div className="kick">
                <span>{metaByTab.kick}</span>
                <span className="live">{liveConnected ? 'LIVE SSE' : 'CONNECTING'}</span>
              </div>
              <h1>{metaByTab.title}</h1>
            </div>
            <div className="page-actions">
              <button className="btn o xs" type="button" onClick={() => { loadCore(); loadSettings(); flash('Refreshed'); }}>
                <RefreshCw size={13} /> Refresh
              </button>
              <a className="btn o xs" href={dash?.flickLedgerUrl || 'https://flickledger.com'} target="_blank" rel="noreferrer">
                FlickLedger <ExternalLink size={12} />
              </a>
            </div>
          </div>

          {/* ---- OVERVIEW ---- */}
          {tab === 'dashboard' && (
            <>
              <div className="stat">
                <div><small>Movies</small><b>{stats.movies || 0}</b><span>Unified store</span></div>
                <div><small>TV Series</small><b>{stats.tv || 0}</b><span>Monitored</span></div>
                <div><small>Available</small><b style={{ color: 'var(--ok)' }}>{stats.available || 0}</b><span>On disk</span></div>
                <div><small>Wanted</small><b style={{ color: 'var(--warn)' }}>{stats.wanted || 0}</b><span>Searching</span></div>
                <div><small>Requests</small><b>{stats.pendingRequests || 0}</b><span>Pending</span></div>
                <div><small>Links</small><b>{(stats.indexers || 0) + (stats.clients || 0)}</b><span>{stats.indexers || 0} idx · {stats.clients || 0} cli</span></div>
              </div>

              <div className="grid2">
                <div className="card">
                  <div className="exh-h">
                    <strong><Zap size={13} /> System Readiness</strong>
                    <button className="btn xs" type="button" onClick={() => setTab('discover')}>Browse Catalog</button>
                  </div>
                  <table className="tbl">
                    <tbody>
                      <tr><td><strong>1. Native FlickLedger Discovery</strong></td><td className="num"><span className="tag ok">READY</span></td></tr>
                      <tr><td><strong>2. Explainable Quality Profiles</strong></td><td className="num"><span className="tag ok">{profiles.length} PRESETS</span></td></tr>
                      <tr><td><strong>3. Torznab / Prowlarr Indexers</strong></td><td className="num"><span className={`tag ${(stats.indexers || 0) > 0 ? 'ok' : 'warn'}`}>{stats.indexers || 0} LINKED</span></td></tr>
                      <tr><td><strong>4. qBittorrent / SABnzbd Client</strong></td><td className="num"><span className={`tag ${(stats.clients || 0) > 0 ? 'ok' : 'warn'}`}>{stats.clients || 0} LINKED</span></td></tr>
                      <tr><td><strong>5. Root Folders &amp; Media Server</strong></td><td className="num"><span className={`tag ${roots.length > 0 ? 'ok' : 'warn'}`}>{roots.length} ROOTS</span></td></tr>
                    </tbody>
                  </table>
                </div>

                <div className="card">
                  <div className="exh-h">
                    <strong><Activity size={13} /> Recent Activity</strong>
                    <span>SSE STREAM</span>
                  </div>
                  {(dash?.activity || []).length ? (
                    <table className="tbl">
                      <tbody>
                        {(dash.activity || []).slice(0, 7).map((a) => (
                          <tr key={a.id}>
                            <td style={{ width: '20%' }}><span className="tag acc">{a.kind}</span></td>
                            <td className="clip"><strong>{a.title}</strong> <span style={{ color: 'var(--mut)' }}>{a.detail}</span></td>
                            <td className="num" style={{ width: '18%', color: 'var(--mut)' }}>{timeAgo(a.createdAt)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  ) : (
                    <div className="card-b" style={{ color: 'var(--mut)' }}>
                      No activity yet — open <strong>Discover</strong> to monitor your first movie or sync a FlickLedger list.
                    </div>
                  )}
                </div>
              </div>
            </>
          )}

          {/* ---- DISCOVER ---- */}
          {tab === 'discover' && (
            <>
              <div className="card" style={{ marginBottom: 16 }}>
                <div className="card-b">
                  <div className="frow" style={{ marginBottom: 10 }}>
                    <form style={{ display: 'flex', gap: 8, flex: 1, minWidth: 220 }} onSubmit={(e) => { e.preventDefault(); loadDiscover(discoverSlug, discoverQuery); }}>
                      <input className="in" style={{ flex: 1 }} placeholder="Search any movie or TV show via FlickLedger..." value={discoverQuery} onChange={(e) => setDiscoverQuery(e.target.value)} />
                      <button className="btn" type="submit"><Search size={14} /> Search</button>
                      {discoverQuery && <button className="btn o" type="button" onClick={() => { setDiscoverQuery(''); loadDiscover(discoverSlug, ''); }}>Clear</button>}
                    </form>
                    <select className="sel" value={selectedProfile} onChange={(e) => setSelectedProfile(e.target.value)} title="Default Quality Profile">
                      {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                    </select>
                  </div>
                  <div className="seg">
                    {DISCOVER_FEEDS.map((f) => (
                      <button key={f.slug} type="button" className={!discoverQuery && discoverSlug === f.slug ? 'act' : ''} onClick={() => { setDiscoverQuery(''); setDiscoverSlug(f.slug); loadDiscover(f.slug, ''); }}>
                        {f.label}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              {discoverLoading ? (
                <div className="card"><div className="card-b" style={{ textAlign: 'center', color: 'var(--mut)', padding: 32 }}>Loading live catalog from FlickLedger...</div></div>
              ) : (
                <div className="pgrid">
                  {discoverItems.map((it) => {
                    const inLib = libMap.has(`${it.mediaType}:${it.tmdbId}`);
                    return (
                      <div className="pcard" key={`${it.mediaType}-${it.tmdbId}`}>
                        <div className="pimg">
                          {it.posterUrl ? <img src={it.posterUrl} alt={it.title} loading="lazy" /> : null}
                          <span className="ppill">{it.mediaType === 'tv' ? 'TV' : 'FILM'}</span>
                          {it.rating > 0 && <span className="pscore">★ {Number(it.rating).toFixed(1)}</span>}
                        </div>
                        <div className="pbody">
                          <div className="ptitle" title={it.title}>{it.title}</div>
                          <div className="pmeta">{it.year || '—'} · TMDB #{it.tmdbId}</div>
                          <div className="pacts">
                            <button className={`btn xs ${inLib ? 'o' : ''}`} disabled={inLib} onClick={() => addToLibrary(it)}>
                              {inLib ? <><Check size={12} /> Added</> : <><Plus size={12} /> Monitor</>}
                            </button>
                            <button className="btn o xs" style={{ flex: 'none', padding: '0 8px' }} title="Create Request" onClick={() => submitRequest(it)}>
                              <Bookmark size={12} />
                            </button>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </>
          )}

          {/* ---- LIBRARY ---- */}
          {tab === 'library' && (
            <div className="card">
              <div className="exh-h">
                <strong>Unified Library ({filteredLib.length})</strong>
                <div className="seg">
                  <button type="button" className={libType === 'all' ? 'act' : ''} onClick={() => setLibType('all')}>All</button>
                  <button type="button" className={libType === 'movie' ? 'act' : ''} onClick={() => setLibType('movie')}>Movies</button>
                  <button type="button" className={libType === 'tv' ? 'act' : ''} onClick={() => setLibType('tv')}>TV</button>
                </div>
              </div>
              {filteredLib.length === 0 ? (
                <div className="card-b" style={{ color: 'var(--mut)' }}>Your library is empty. Add titles from <strong>Discover</strong> or sync a list in <strong>Lists</strong>.</div>
              ) : (
                <table className="tbl">
                  <thead>
                    <tr>
                      <th style={{ width: '36%' }}>Title</th>
                      <th style={{ width: '10%' }}>Type</th>
                      <th style={{ width: '16%' }}>Profile</th>
                      <th style={{ width: '12%' }}>Status</th>
                      <th className="num" style={{ width: '26%' }}>Actions</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredLib.map((it) => (
                      <tr key={it.id}>
                        <td className="clip"><strong>{it.title}</strong> {it.year ? <span style={{ color: 'var(--mut)' }}>({it.year})</span> : ''}</td>
                        <td><span className="tag">{it.mediaType === 'tv' ? 'TV' : 'FILM'}</span></td>
                        <td><span className="tag acc">{it.qualityProfile}</span></td>
                        <td><span className={`tag ${it.status === 'available' ? 'ok' : 'warn'}`}>{it.status}</span></td>
                        <td className="num">
                          <div style={{ display: 'inline-flex', gap: 5 }}>
                            <button className="btn xs" onClick={() => openReleaseSearch(it)}><Search size={12} /> Releases</button>
                            <button className="btn o xs" onClick={async () => {
                              await apiFetch(`/api/library/${it.id}`, { method: 'PATCH', body: JSON.stringify({ monitored: !it.monitored }) });
                              loadCore();
                            }}>{it.monitored ? 'Monitored' : 'Paused'}</button>
                            <button className="btn o xs bad" onClick={async () => {
                              await apiFetch(`/api/library/${it.id}`, { method: 'DELETE' });
                              loadCore();
                            }}><Trash2 size={12} /></button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {/* ---- REQUESTS ---- */}
          {tab === 'requests' && (
            <div className="card">
              <div className="exh-h">
                <strong><Inbox size={13} /> Community Requests ({requests.length})</strong>
                <span>BUILT-IN PORTAL</span>
              </div>
              {requests.length === 0 ? (
                <div className="card-b" style={{ color: 'var(--mut)' }}>No requests yet. Click the bookmark button on any title in <strong>Discover</strong> to submit one.</div>
              ) : (
                <table className="tbl">
                  <thead>
                    <tr><th style={{ width: '36%' }}>Title</th><th>By</th><th>Profile</th><th>Status</th><th className="num">Action</th></tr>
                  </thead>
                  <tbody>
                    {requests.map((r) => (
                      <tr key={r.id}>
                        <td className="clip"><strong>{r.title}</strong> {r.year ? `(${r.year})` : ''}</td>
                        <td>{r.requestedBy}</td>
                        <td><span className="tag">{r.qualityProfile}</span></td>
                        <td><span className={`tag ${r.status === 'approved' ? 'ok' : r.status === 'declined' ? 'bad' : 'warn'}`}>{r.status}</span></td>
                        <td className="num">
                          {r.status === 'pending' && (
                            <div style={{ display: 'inline-flex', gap: 5 }}>
                              <button className="btn xs" onClick={async () => { await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'approve' }) }); flash(`Approved ${r.title}`); loadCore(); }}>Approve</button>
                              <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'decline' }) }); loadCore(); }}>Decline</button>
                            </div>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          )}

          {/* ---- QUEUE ---- */}
          {tab === 'queue' && (
            <div className="grid2">
              <div className="card">
                <div className="exh-h"><strong><Download size={13} /> Active Download Queue</strong><span>{(dash?.queue || []).length} ACTIVE</span></div>
                {(dash?.queue || []).length === 0 ? (
                  <div className="card-b" style={{ color: 'var(--mut)' }}>Queue is empty. Connect qBittorrent or SABnzbd in <strong>Settings</strong>.</div>
                ) : (
                  <table className="tbl">
                    <thead><tr><th>Release</th><th className="num">Progress</th><th className="num">Speed</th></tr></thead>
                    <tbody>
                      {(dash.queue || []).map((q) => (
                        <tr key={q.id}>
                          <td className="clip"><strong>{q.name}</strong><div style={{ fontSize: '11.5px', color: 'var(--mut)' }}>{q.clientName} · {q.state}</div></td>
                          <td className="num">{q.progress.toFixed(1)}%</td>
                          <td className="num">{fmtBytes(q.speedBps)}/s</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
              <div className="card">
                <div className="exh-h"><strong><Activity size={13} /> Event Timeline</strong><span>LIVE</span></div>
                <table className="tbl">
                  <tbody>
                    {(dash?.activity || []).map((a) => (
                      <tr key={a.id}>
                        <td style={{ width: '20%' }}><span className="tag acc">{a.kind}</span></td>
                        <td className="clip"><strong>{a.title}</strong> <span style={{ color: 'var(--mut)' }}>{a.detail}</span></td>
                        <td className="num" style={{ width: '18%', color: 'var(--mut)' }}>{timeAgo(a.createdAt)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {/* ---- LISTS ---- */}
          {tab === 'lists' && (
            <div className="card">
              <div className="exh-h"><strong><ListVideo size={13} /> FlickLedger &amp; Open JSON Lists</strong><span>1-CLICK SYNC</span></div>
              <div className="card-b" style={{ paddingBottom: 4 }}>
                <form className="frow" onSubmit={async (e) => {
                  e.preventDefault();
                  try {
                    await apiFetch('/api/lists', { method: 'POST', body: JSON.stringify(newList) });
                    setNewList({ name: '', url: '', qualityProfile: 'balanced-1080p' });
                    loadSettings();
                    flash('List subscription added');
                  } catch (err) { flash(err.message); }
                }}>
                  <input className="in" placeholder="List name (e.g. My Watchlist)" value={newList.name} onChange={(e) => setNewList({ ...newList, name: e.target.value })} required />
                  <input className="in" style={{ flex: 1, minWidth: 260 }} placeholder="https://flickledger.com/api/lists/u/akeness/watchlist.json" value={newList.url} onChange={(e) => setNewList({ ...newList, url: e.target.value })} required />
                  <select className="sel" value={newList.qualityProfile} onChange={(e) => setNewList({ ...newList, qualityProfile: e.target.value })}>
                    {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                  </select>
                  <button className="btn" type="submit"><Plus size={14} /> Subscribe</button>
                </form>
              </div>
              <table className="tbl">
                <thead><tr><th style={{ width: '30%' }}>List</th><th style={{ width: '36%' }}>Feed URL</th><th>Last Sync</th><th className="num">Action</th></tr></thead>
                <tbody>
                  {lists.map((l) => (
                    <tr key={l.id}>
                      <td className="clip"><strong>{l.name}</strong></td>
                      <td className="clip" style={{ color: 'var(--mut)', fontFamily: 'var(--mono)', fontSize: '12px' }}>{l.url}</td>
                      <td style={{ color: 'var(--mut)' }}>{l.lastSyncedAt ? `${timeAgo(l.lastSyncedAt)} (${l.itemCount})` : 'not synced'}</td>
                      <td className="num">
                        <div style={{ display: 'inline-flex', gap: 5 }}>
                          <button className="btn xs" onClick={async () => {
                            flash(`Syncing ${l.name}...`);
                            try {
                              const d = await apiFetch(`/api/lists/${l.id}/sync`, { method: 'POST' });
                              flash(`Synced ${d.added} titles from ${l.name}`);
                              loadCore(); loadSettings();
                            } catch (err) { flash(err.message); }
                          }}><RefreshCw size={12} /> Sync Now</button>
                          <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/lists/${l.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* ---- SETTINGS ---- */}
          {tab === 'settings' && (
            <div className="grid2">
              <div className="card" style={{ gridColumn: '1 / -1' }}>
                <div className="exh-h"><strong><Sliders size={13} /> Explainable Release Parser &amp; Quality Scorer Lab</strong><span>TRASH-STYLE ENGINE</span></div>
                <div className="card-b">
                  <form className="frow" onSubmit={runParseTest}>
                    <input className="in" style={{ flex: 1, minWidth: 280, fontFamily: 'var(--mono)', fontSize: '12.5px' }} value={parseInput} onChange={(e) => setParseInput(e.target.value)} />
                    <select className="sel" value={parseProfile} onChange={(e) => setParseProfile(e.target.value)}>
                      {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                    </select>
                    <button className="btn" type="submit"><Zap size={14} /> Score Release</button>
                  </form>
                  {parseResult && (
                    <div style={{ padding: 12, borderRadius: 4, background: 'var(--bg)', border: '1px solid var(--line)' }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 7, flexWrap: 'wrap' }}>
                        <strong>{parseResult.parsed.title}</strong>
                        {parseResult.parsed.year > 0 && <span className="tag">{parseResult.parsed.year}</span>}
                        <span className="tag acc">{parseResult.parsed.mediaType.toUpperCase()}</span>
                        {parseResult.parsed.tags.map((t) => <span className="tag" key={t}>{t}</span>)}
                        <span className={`tag ${parseResult.rejected ? 'bad' : 'ok'}`} style={{ marginLeft: 'auto' }}>
                          {parseResult.rejected ? 'REJECTED' : 'ACCEPTED'} · {parseResult.score} pts
                        </span>
                      </div>
                      <div className="reasons">
                        {parseResult.reasons.map((r, i) => (
                          <span key={i} className={`tag ${r.points >= 0 ? 'ok' : 'bad'}`}>
                            {r.points >= 0 ? `+${r.points}` : r.points} {r.rule}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              </div>

              <div className="card">
                <div className="exh-h"><strong><Radio size={13} /> Torznab / Prowlarr Indexers</strong><span>{indexers.length}</span></div>
                <div className="card-b">
                  <form className="frow" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/indexers', { method: 'POST', body: JSON.stringify(newIdx) }); setNewIdx({ name: '', protocol: 'torznab', url: '', apiKey: '' }); loadSettings(); loadCore(); flash('Indexer added'); }}>
                    <input className="in" placeholder="Name" value={newIdx.name} onChange={(e) => setNewIdx({ ...newIdx, name: e.target.value })} required />
                    <input className="in" style={{ flex: 1 }} placeholder="Torznab URL" value={newIdx.url} onChange={(e) => setNewIdx({ ...newIdx, url: e.target.value })} required />
                    <input className="in" placeholder="API Key" value={newIdx.apiKey} onChange={(e) => setNewIdx({ ...newIdx, apiKey: e.target.value })} />
                    <button className="btn" type="submit">Add</button>
                  </form>
                  {indexers.map((x) => (
                    <div key={x.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '7px 0', borderTop: '1px solid var(--line)' }}>
                      <strong style={{ flex: 1 }}>{x.name}</strong>
                      <span className="tag">{x.protocol}</span>
                      <button className="btn o xs" onClick={async () => { const d = await apiFetch(`/api/indexers/${x.id}/test`, { method: 'POST' }); flash(d.ok ? 'Indexer OK' : d.error); }}>Test</button>
                      <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/indexers/${x.id}`, { method: 'DELETE' }); loadSettings(); loadCore(); }}><Trash2 size={12} /></button>
                    </div>
                  ))}
                </div>
              </div>

              <div className="card">
                <div className="exh-h"><strong><Download size={13} /> Download Clients</strong><span>{clients.length}</span></div>
                <div className="card-b">
                  <form className="frow" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/clients', { method: 'POST', body: JSON.stringify(newClient) }); setNewClient({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' }); loadSettings(); loadCore(); flash('Client added'); }}>
                    <input className="in" placeholder="Name" value={newClient.name} onChange={(e) => setNewClient({ ...newClient, name: e.target.value })} required />
                    <select className="sel" value={newClient.kind} onChange={(e) => setNewClient({ ...newClient, kind: e.target.value })}>
                      <option value="qbittorrent">qBittorrent</option>
                      <option value="sabnzbd">SABnzbd</option>
                    </select>
                    <input className="in" style={{ flex: 1 }} placeholder="http://qbittorrent:8080" value={newClient.url} onChange={(e) => setNewClient({ ...newClient, url: e.target.value })} required />
                    <input className="in" placeholder={newClient.kind === 'sabnzbd' ? 'API Key' : 'Username'} value={newClient.kind === 'sabnzbd' ? newClient.apiKey : newClient.username} onChange={(e) => setNewClient(newClient.kind === 'sabnzbd' ? { ...newClient, apiKey: e.target.value } : { ...newClient, username: e.target.value })} />
                    {newClient.kind === 'qbittorrent' && <input className="in" type="password" placeholder="Password" value={newClient.password} onChange={(e) => setNewClient({ ...newClient, password: e.target.value })} />}
                    <button className="btn" type="submit">Add</button>
                  </form>
                  {clients.map((c) => (
                    <div key={c.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '7px 0', borderTop: '1px solid var(--line)' }}>
                      <strong style={{ flex: 1 }}>{c.name}</strong>
                      <span className="tag">{c.kind}</span>
                      <button className="btn o xs" onClick={async () => { const d = await apiFetch(`/api/clients/${c.id}/test`, { method: 'POST' }); flash(d.ok ? 'Client OK' : d.error); }}>Test</button>
                      <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/clients/${c.id}`, { method: 'DELETE' }); loadSettings(); loadCore(); }}><Trash2 size={12} /></button>
                    </div>
                  ))}
                </div>
              </div>

              <div className="card">
                <div className="exh-h"><strong><Folder size={13} /> Root Folders (Atomic Hardlinks)</strong><span>{roots.length}</span></div>
                <div className="card-b">
                  <form className="frow" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/roots', { method: 'POST', body: JSON.stringify(newRoot) }); setNewRoot({ mediaType: 'all', path: '', hardlink: true }); loadSettings(); flash('Root folder saved'); }}>
                    <select className="sel" value={newRoot.mediaType} onChange={(e) => setNewRoot({ ...newRoot, mediaType: e.target.value })}>
                      <option value="all">Unified (Movies + TV)</option>
                      <option value="movie">Movies</option>
                      <option value="tv">TV Shows</option>
                    </select>
                    <input className="in" style={{ flex: 1 }} placeholder="/media/library" value={newRoot.path} onChange={(e) => setNewRoot({ ...newRoot, path: e.target.value })} required />
                    <button className="btn" type="submit">Add</button>
                  </form>
                  {roots.map((r) => (
                    <div key={r.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '7px 0', borderTop: '1px solid var(--line)' }}>
                      <code style={{ flex: 1 }}>{r.path}</code>
                      <span className="tag ok">{r.hardlink ? 'hardlink' : 'copy'}</span>
                      <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/roots/${r.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                    </div>
                  ))}
                </div>
              </div>

              <div className="card">
                <div className="exh-h"><strong><Server size={13} /> Media Servers (Jellyfin / Plex / Emby)</strong><span>{servers.length}</span></div>
                <div className="card-b">
                  <form className="frow" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/servers', { method: 'POST', body: JSON.stringify(newServer) }); setNewServer({ name: '', kind: 'jellyfin', url: '', apiKey: '' }); loadSettings(); flash('Media server saved'); }}>
                    <input className="in" placeholder="Name" value={newServer.name} onChange={(e) => setNewServer({ ...newServer, name: e.target.value })} required />
                    <select className="sel" value={newServer.kind} onChange={(e) => setNewServer({ ...newServer, kind: e.target.value })}>
                      <option value="jellyfin">Jellyfin</option>
                      <option value="plex">Plex</option>
                      <option value="emby">Emby</option>
                    </select>
                    <input className="in" style={{ flex: 1 }} placeholder="http://jellyfin:8096" value={newServer.url} onChange={(e) => setNewServer({ ...newServer, url: e.target.value })} required />
                    <input className="in" placeholder="API Key / Token" value={newServer.apiKey} onChange={(e) => setNewServer({ ...newServer, apiKey: e.target.value })} />
                    <button className="btn" type="submit">Add</button>
                  </form>
                  {servers.map((s) => (
                    <div key={s.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '7px 0', borderTop: '1px solid var(--line)' }}>
                      <strong style={{ flex: 1 }}>{s.name}</strong>
                      <span className="tag">{s.kind}</span>
                      <button className="btn o xs bad" onClick={async () => { await apiFetch(`/api/servers/${s.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          )}
        </div>
      </main>

      <footer className="ftr">
        <div className="w">
          <span><b>FlickArr</b> v{dash?.version || '0.1.0'} · MIT · Go 1.24 · SQLite WAL</span>
          <span>
            <a href="https://flickarr.com" target="_blank" rel="noreferrer">flickarr.com</a> ·{' '}
            <a href="https://flickledger.com" target="_blank" rel="noreferrer">FlickLedger</a> ·{' '}
            <a href="https://github.com/akeness/flickarr" target="_blank" rel="noreferrer">GitHub</a> ·{' '}
            <a href="https://markgagalac.com" target="_blank" rel="noreferrer">Mark Gagalac</a>
          </span>
        </div>
      </footer>

      {releaseModal && (
        <div className="modal-bg" onClick={() => setReleaseModal(null)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="exh-h">
              <strong>Interactive Release Search — {releaseModal.item.title}</strong>
              <button className="btn o xs" type="button" onClick={() => setReleaseModal(null)}><X size={13} /></button>
            </div>
            <div className="card-b">
              {releaseModal.loading ? (
                <p style={{ color: 'var(--mut)', margin: 0 }}>Querying Torznab indexers and scoring releases...</p>
              ) : releaseModal.indexerCount === 0 ? (
                <p style={{ color: 'var(--mut)', margin: 0 }}>No Torznab/Prowlarr indexers configured yet. Add one in <strong>Settings → Indexers</strong>.</p>
              ) : releaseModal.results.length === 0 ? (
                <p style={{ color: 'var(--mut)', margin: 0 }}>No releases found across {releaseModal.indexerCount} indexer(s).</p>
              ) : (
                <table className="tbl">
                  <thead><tr><th style={{ width: '54%' }}>Release &amp; Score</th><th className="num">Size</th><th className="num">Seeds</th><th className="num">Grab</th></tr></thead>
                  <tbody>
                    {releaseModal.results.slice(0, 25).map((r, i) => (
                      <tr key={i}>
                        <td>
                          <div className="clip" title={r.title}><strong>{r.title}</strong></div>
                          <div className="reasons">
                            <span className={`tag ${r.score.rejected ? 'bad' : 'ok'}`}>{r.score.score} pts</span>
                            {r.score.reasons.slice(0, 4).map((rs, j) => (
                              <span key={j} className="tag">{rs.points >= 0 ? `+${rs.points}` : rs.points} {rs.rule}</span>
                            ))}
                          </div>
                        </td>
                        <td className="num">{fmtBytes(r.sizeBytes)}</td>
                        <td className="num">{r.seeders}</td>
                        <td className="num"><button className="btn xs" onClick={() => grabRelease(r)}>Grab</button></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      )}

      {toast && <div className="toast">{toast}</div>}
    </>
  );
}
