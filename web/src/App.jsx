import React, { useEffect, useState, useCallback } from 'react';
import {
  Activity, Bookmark, Check, Compass, Download, ExternalLink, Film, Folder,
  HardDrive, Inbox, LayoutDashboard, ListVideo, Moon, Plus, Radio, RefreshCw,
  Search, Server, Settings, Sliders, Sun, Trash2, Tv, X, Zap,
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
  const [theme, setTheme] = useState(() => document.documentElement.getAttribute('data-theme') || 'dark');
  const [toast, setToast] = useState('');
  const [liveConnected, setLiveConnected] = useState(false);

  const [dash, setDash] = useState(null);
  const [library, setLibrary] = useState([]);
  const [profiles, setProfiles] = useState([]);
  const [selectedProfile, setSelectedProfile] = useState('balanced-1080p');

  // Discover state
  const [discoverSlug, setDiscoverSlug] = useState('trending-movies');
  const [discoverItems, setDiscoverItems] = useState([]);
  const [discoverQuery, setDiscoverQuery] = useState('');
  const [discoverLoading, setDiscoverLoading] = useState(false);

  // Library filters + Interactive Release Search modal
  const [libType, setLibType] = useState('all');
  const [releaseModal, setReleaseModal] = useState(null); // { item, loading, results, indexerCount }

  // Lists, Requests, Settings
  const [lists, setLists] = useState([]);
  const [requests, setRequests] = useState([]);
  const [indexers, setIndexers] = useState([]);
  const [clients, setClients] = useState([]);
  const [roots, setRoots] = useState([]);
  const [servers, setServers] = useState([]);

  // Release Parser Lab
  const [parseInput, setParseInput] = useState('Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.TrueHD.Atmos.HEVC-FraMeSToR.mkv');
  const [parseProfile, setParseProfile] = useState('4k-remux');
  const [parseResult, setParseResult] = useState(null);

  // Quick add forms
  const [newIdx, setNewIdx] = useState({ name: '', protocol: 'torznab', url: '', apiKey: '' });
  const [newClient, setNewClient] = useState({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' });
  const [newRoot, setNewRoot] = useState({ mediaType: 'all', path: '/media', hardlink: true });
  const [newServer, setNewServer] = useState({ name: '', kind: 'jellyfin', url: '', apiKey: '' });
  const [newList, setNewList] = useState({ name: '', url: '', qualityProfile: 'balanced-1080p' });

  const flash = useCallback((msg) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 2800);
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
    document.documentElement.setAttribute('data-theme', next);
    try { localStorage.setItem('flickarr-theme', next); } catch {}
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
      flash(`Added "${item.title}" to Library (${selectedProfile})`);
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
      flash(`Sent to ${d.client}!`);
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

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">Flick<span>Arr</span><i></i></div>
        <nav className="nav">
          <button className={`nav-btn ${tab === 'dashboard' ? 'active' : ''}`} onClick={() => setTab('dashboard')}>
            <LayoutDashboard size={16} /> Overview
          </button>
          <button className={`nav-btn ${tab === 'discover' ? 'active' : ''}`} onClick={() => setTab('discover')}>
            <Compass size={16} /> Discover
          </button>
          <button className={`nav-btn ${tab === 'library' ? 'active' : ''}`} onClick={() => setTab('library')}>
            <Film size={16} /> Library <span className="nav-badge">{library.length}</span>
          </button>
          <button className={`nav-btn ${tab === 'requests' ? 'active' : ''}`} onClick={() => setTab('requests')}>
            <Inbox size={16} /> Requests <span className="nav-badge">{stats.pendingRequests || 0}</span>
          </button>
          <button className={`nav-btn ${tab === 'queue' ? 'active' : ''}`} onClick={() => setTab('queue')}>
            <Activity size={16} /> Queue &amp; Log <span className="nav-badge">{(dash?.queue || []).length}</span>
          </button>
          <button className={`nav-btn ${tab === 'lists' ? 'active' : ''}`} onClick={() => setTab('lists')}>
            <ListVideo size={16} /> Lists Sync
          </button>
          <button className={`nav-btn ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
            <Settings size={16} /> Settings
          </button>
        </nav>
        <div className="sidebar-foot">
          <a className="fl-link" href={dash?.flickLedgerUrl || 'https://flickledger.com'} target="_blank" rel="noreferrer">
            <span>FlickLedger Catalog</span>
            <ExternalLink size={13} />
          </a>
          <div style={{ fontSize: '0.7rem', color: 'var(--text-dim)', padding: '0 4px', fontFamily: 'var(--mono)' }}>
            FlickArr v{dash?.version || '0.1.0'} · MIT
          </div>
        </div>
      </aside>

      <main className="main">
        <div className="topbar">
          <div className="topbar-l">
            <h1>
              {tab === 'dashboard' && 'Mission Control'}
              {tab === 'discover' && 'Discover & Add'}
              {tab === 'library' && 'Unified Movies & TV Library'}
              {tab === 'requests' && 'Request Portal'}
              {tab === 'queue' && 'Live Queue & Activity'}
              {tab === 'lists' && 'FlickLedger & Smart Lists'}
              {tab === 'settings' && 'Settings & Quality Engine'}
            </h1>
            <span className="live-pill"><i></i>{liveConnected ? 'LIVE SSE' : 'CONNECTING'}</span>
          </div>
          <div className="topbar-r">
            <button className="btn" onClick={async () => {
              const d = await apiFetch('/api/scan', { method: 'POST' });
              flash(`Scanned ${d.roots} root(s): ${d.files} file(s), notified ${d.serversNotified} server(s)`);
              loadCore();
            }}>
              <HardDrive size={14} /> Scan Disk
            </button>
            <button className="btn" onClick={() => { loadCore(); loadSettings(); flash('Refreshed'); }}>
              <RefreshCw size={14} /> Refresh
            </button>
            <button className="btn" onClick={toggleTheme} title="Toggle theme">
              {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </button>
          </div>
        </div>

        {/* ---- MISSION CONTROL ---- */}
        {tab === 'dashboard' && (
          <>
            <div className="kpi-strip">
              <div className="kpi"><div className="kpi-lbl">Movies</div><div className="kpi-val" style={{ color: 'var(--acc)' }}>{stats.movies || 0}</div><div className="kpi-sub">Unified library</div></div>
              <div className="kpi"><div className="kpi-lbl">TV Series</div><div className="kpi-val" style={{ color: 'var(--acc)' }}>{stats.tv || 0}</div><div className="kpi-sub">Monitored shows</div></div>
              <div className="kpi"><div className="kpi-lbl">Available</div><div className="kpi-val" style={{ color: 'var(--emerald)' }}>{stats.available || 0}</div><div className="kpi-sub">On disk</div></div>
              <div className="kpi"><div className="kpi-lbl">Wanted</div><div className="kpi-val" style={{ color: 'var(--gold)' }}>{stats.wanted || 0}</div><div className="kpi-sub">Monitoring releases</div></div>
              <div className="kpi"><div className="kpi-lbl">Requests</div><div className="kpi-val">{stats.pendingRequests || 0}</div><div className="kpi-sub">Pending approval</div></div>
              <div className="kpi"><div className="kpi-lbl">Connections</div><div className="kpi-val">{(stats.indexers || 0) + (stats.clients || 0)}</div><div className="kpi-sub">{stats.indexers || 0} idx · {stats.clients || 0} clients</div></div>
            </div>

            <div className="grid-2">
              <div className="card">
                <div className="card-head">
                  <h2><Zap size={15} /> Quick Start Checklist</h2>
                  <button className="btn btn-primary btn-xs" onClick={() => setTab('discover')}>Browse FlickLedger</button>
                </div>
                <table className="table">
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
                <div className="card-head">
                  <h2><Activity size={15} /> Recent Activity</h2>
                  <span className="tag">Real-time</span>
                </div>
                {(dash?.activity || []).length ? (
                  <table className="table">
                    <tbody>
                      {(dash.activity || []).slice(0, 7).map((a) => (
                        <tr key={a.id}>
                          <td style={{ width: '22%' }}><span className="tag acc">{a.kind}</span></td>
                          <td className="clip"><strong>{a.title}</strong> <span style={{ color: 'var(--text-muted)' }}>{a.detail}</span></td>
                          <td className="num" style={{ width: '18%', color: 'var(--text-muted)' }}>{timeAgo(a.createdAt)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                ) : (
                  <p style={{ color: 'var(--text-muted)', margin: 0, fontSize: '0.82rem' }}>
                    No activity yet — head to <strong>Discover</strong> to monitor your first movie or sync a FlickLedger list!
                  </p>
                )}
              </div>
            </div>
          </>
        )}

        {/* ---- DISCOVER (LIVE FLICKLEDGER) ---- */}
        {tab === 'discover' && (
          <>
            <div className="card" style={{ marginBottom: 14 }}>
              <div className="form-row" style={{ marginBottom: 8 }}>
                <form style={{ display: 'flex', gap: 7, flex: 1, minWidth: 220 }} onSubmit={(e) => { e.preventDefault(); loadDiscover(discoverSlug, discoverQuery); }}>
                  <input className="input" style={{ flex: 1 }} placeholder="Search any movie or TV show via FlickLedger..." value={discoverQuery} onChange={(e) => setDiscoverQuery(e.target.value)} />
                  <button className="btn btn-primary" type="submit"><Search size={14} /> Search</button>
                  {discoverQuery && <button className="btn" type="button" onClick={() => { setDiscoverQuery(''); loadDiscover(discoverSlug, ''); }}>Clear</button>}
                </form>
                <select className="select" value={selectedProfile} onChange={(e) => setSelectedProfile(e.target.value)} title="Default Quality Profile">
                  {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                </select>
              </div>
              <div className="seg">
                {DISCOVER_FEEDS.map((f) => (
                  <button key={f.slug} className={!discoverQuery && discoverSlug === f.slug ? 'active' : ''} onClick={() => { setDiscoverQuery(''); setDiscoverSlug(f.slug); loadDiscover(f.slug, ''); }}>
                    {f.label}
                  </button>
                ))}
              </div>
            </div>

            {discoverLoading ? (
              <div className="card" style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 36 }}>Loading live catalog from FlickLedger...</div>
            ) : (
              <div className="poster-grid">
                {discoverItems.map((it) => {
                  const inLib = libMap.has(`${it.mediaType}:${it.tmdbId}`);
                  return (
                    <div className="poster-card" key={`${it.mediaType}-${it.tmdbId}`}>
                      <div className="poster-img-wrap">
                        {it.posterUrl ? <img src={it.posterUrl} alt={it.title} loading="lazy" /> : null}
                        <span className="poster-pill">{it.mediaType === 'tv' ? 'TV' : 'FILM'}</span>
                        {it.rating > 0 && <span className="poster-score">★ {Number(it.rating).toFixed(1)}</span>}
                      </div>
                      <div className="poster-body">
                        <div className="poster-title" title={it.title}>{it.title}</div>
                        <div className="poster-meta">{it.year || '—'} · TMDB #{it.tmdbId}</div>
                        <div className="poster-actions">
                          <button className={`btn btn-xs ${inLib ? '' : 'btn-primary'}`} disabled={inLib} onClick={() => addToLibrary(it)}>
                            {inLib ? <><Check size={12} /> Added</> : <><Plus size={12} /> Monitor</>}
                          </button>
                          <button className="btn btn-xs" title="Add to Request Portal" onClick={() => submitRequest(it)}>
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

        {/* ---- UNIFIED LIBRARY ---- */}
        {tab === 'library' && (
          <div className="card">
            <div className="card-head">
              <h2>Unified Library ({filteredLib.length})</h2>
              <div className="seg">
                <button className={libType === 'all' ? 'active' : ''} onClick={() => setLibType('all')}>All</button>
                <button className={libType === 'movie' ? 'active' : ''} onClick={() => setLibType('movie')}>Movies</button>
                <button className={libType === 'tv' ? 'active' : ''} onClick={() => setLibType('tv')}>TV</button>
              </div>
            </div>
            {filteredLib.length === 0 ? (
              <p style={{ color: 'var(--text-muted)', margin: 0 }}>Your library is empty. Use <strong>Discover</strong> or <strong>Lists Sync</strong> to add Movies &amp; TV shows.</p>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th style={{ width: '36%' }}>Title</th>
                    <th style={{ width: '10%' }}>Type</th>
                    <th style={{ width: '16%' }}>Quality Profile</th>
                    <th style={{ width: '12%' }}>Status</th>
                    <th className="num" style={{ width: '26%' }}>Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredLib.map((it) => (
                    <tr key={it.id}>
                      <td className="clip"><strong>{it.title}</strong> {it.year ? <span style={{ color: 'var(--text-muted)' }}>({it.year})</span> : ''}</td>
                      <td><span className="tag">{it.mediaType === 'tv' ? 'TV' : 'FILM'}</span></td>
                      <td><span className="tag acc">{it.qualityProfile}</span></td>
                      <td><span className={`tag ${it.status === 'available' ? 'ok' : 'warn'}`}>{it.status}</span></td>
                      <td className="num">
                        <div style={{ display: 'inline-flex', gap: 5 }}>
                          <button className="btn btn-xs btn-primary" onClick={() => openReleaseSearch(it)}><Search size={12} /> Releases</button>
                          <button className="btn btn-xs" onClick={async () => {
                            await apiFetch(`/api/library/${it.id}`, { method: 'PATCH', body: JSON.stringify({ monitored: !it.monitored }) });
                            loadCore();
                          }}>{it.monitored ? 'Monitored' : 'Paused'}</button>
                          <button className="btn btn-xs btn-danger" onClick={async () => {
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

        {/* ---- REQUEST PORTAL ---- */}
        {tab === 'requests' && (
          <div className="card">
            <div className="card-head">
              <h2><Inbox size={15} /> Community Requests ({requests.length})</h2>
              <span className="tag">Replaces Overseerr / Jellyseerr</span>
            </div>
            {requests.length === 0 ? (
              <p style={{ color: 'var(--text-muted)', margin: 0 }}>No requests yet. Click the bookmark icon on any title in <strong>Discover</strong> to create a request.</p>
            ) : (
              <table className="table">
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
                            <button className="btn btn-xs btn-primary" onClick={async () => { await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'approve' }) }); flash(`Approved ${r.title}`); loadCore(); }}>Approve</button>
                            <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'decline' }) }); loadCore(); }}>Decline</button>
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

        {/* ---- LIVE QUEUE & LOG ---- */}
        {tab === 'queue' && (
          <div className="grid-2">
            <div className="card">
              <div className="card-head"><h2><Download size={15} /> Active Download Queue</h2><span className="tag ok">{(dash?.queue || []).length} active</span></div>
              {(dash?.queue || []).length === 0 ? (
                <p style={{ color: 'var(--text-muted)', margin: 0 }}>Queue is empty. Connect qBittorrent or SABnzbd in <strong>Settings</strong>.</p>
              ) : (
                <table className="table">
                  <thead><tr><th>Release</th><th className="num">Progress</th><th className="num">Speed</th></tr></thead>
                  <tbody>
                    {(dash.queue || []).map((q) => (
                      <tr key={q.id}>
                        <td className="clip"><strong>{q.name}</strong><div style={{ fontSize: '0.7rem', color: 'var(--text-muted)' }}>{q.clientName} · {q.state}</div></td>
                        <td className="num">{q.progress.toFixed(1)}%</td>
                        <td className="num">{fmtBytes(q.speedBps)}/s</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
            <div className="card">
              <div className="card-head"><h2><Activity size={15} /> Event Timeline</h2></div>
              <table className="table">
                <tbody>
                  {(dash?.activity || []).map((a) => (
                    <tr key={a.id}>
                      <td style={{ width: '20%' }}><span className="tag acc">{a.kind}</span></td>
                      <td className="clip"><strong>{a.title}</strong> <span style={{ color: 'var(--text-muted)' }}>{a.detail}</span></td>
                      <td className="num" style={{ width: '18%', color: 'var(--text-muted)' }}>{timeAgo(a.createdAt)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {/* ---- LISTS SYNC ---- */}
        {tab === 'lists' && (
          <div className="card">
            <div className="card-head">
              <h2><ListVideo size={15} /> FlickLedger &amp; Open JSON Lists</h2>
              <span className="tag acc">1-Click Sync</span>
            </div>
            <form className="form-row" onSubmit={async (e) => {
              e.preventDefault();
              try {
                await apiFetch('/api/lists', { method: 'POST', body: JSON.stringify(newList) });
                setNewList({ name: '', url: '', qualityProfile: 'balanced-1080p' });
                loadSettings();
                flash('List subscription added');
              } catch (err) { flash(err.message); }
            }}>
              <input className="input" placeholder="List name (e.g. My Watchlist)" value={newList.name} onChange={(e) => setNewList({ ...newList, name: e.target.value })} required />
              <input className="input" style={{ flex: 1, minWidth: 260 }} placeholder="https://flickledger.com/api/lists/u/akeness/watchlist.json" value={newList.url} onChange={(e) => setNewList({ ...newList, url: e.target.value })} required />
              <select className="select" value={newList.qualityProfile} onChange={(e) => setNewList({ ...newList, qualityProfile: e.target.value })}>
                {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
              </select>
              <button className="btn btn-primary" type="submit"><Plus size={14} /> Subscribe</button>
            </form>
            <table className="table">
              <thead><tr><th style={{ width: '32%' }}>List</th><th style={{ width: '34%' }}>Feed URL</th><th>Last Sync</th><th className="num">Action</th></tr></thead>
              <tbody>
                {lists.map((l) => (
                  <tr key={l.id}>
                    <td className="clip"><strong>{l.name}</strong></td>
                    <td className="clip" style={{ color: 'var(--text-muted)', fontFamily: 'var(--mono)', fontSize: '0.73rem' }}>{l.url}</td>
                    <td style={{ color: 'var(--text-muted)' }}>{l.lastSyncedAt ? `${timeAgo(l.lastSyncedAt)} (${l.itemCount})` : 'not synced'}</td>
                    <td className="num">
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        <button className="btn btn-xs btn-primary" onClick={async () => {
                          flash(`Syncing ${l.name}...`);
                          try {
                            const d = await apiFetch(`/api/lists/${l.id}/sync`, { method: 'POST' });
                            flash(`Synced ${d.added} titles from ${l.name}`);
                            loadCore(); loadSettings();
                          } catch (err) { flash(err.message); }
                        }}><RefreshCw size={12} /> Sync Now</button>
                        <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/lists/${l.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {/* ---- SETTINGS & RELEASE PARSER LAB ---- */}
        {tab === 'settings' && (
          <div className="grid-2">
            {/* Release Parser & Explainable Quality Tester */}
            <div className="card" style={{ gridColumn: '1 / -1' }}>
              <div className="card-head">
                <h2><Sliders size={15} /> Explainable Release Parser &amp; Quality Scorer Lab</h2>
                <span className="tag acc">Built-in TRaSH-style Engine</span>
              </div>
              <form className="form-row" onSubmit={runParseTest}>
                <input className="input" style={{ flex: 1, minWidth: 280, fontFamily: 'var(--mono)', fontSize: '0.78rem' }} value={parseInput} onChange={(e) => setParseInput(e.target.value)} />
                <select className="select" value={parseProfile} onChange={(e) => setParseProfile(e.target.value)}>
                  {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                </select>
                <button className="btn btn-primary" type="submit"><Zap size={14} /> Score Release</button>
              </form>
              {parseResult && (
                <div style={{ padding: 10, borderRadius: 6, background: 'var(--bg)', border: '1px solid var(--border)' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <strong>{parseResult.parsed.title}</strong>
                    {parseResult.parsed.year > 0 && <span className="tag">{parseResult.parsed.year}</span>}
                    <span className="tag acc">{parseResult.parsed.mediaType.toUpperCase()}</span>
                    {parseResult.parsed.tags.map((t) => <span className="tag" key={t}>{t}</span>)}
                    <span className={`tag ${parseResult.rejected ? 'bad' : 'ok'}`} style={{ marginLeft: 'auto' }}>
                      {parseResult.rejected ? 'REJECTED' : 'ACCEPTED'} · Score {parseResult.score}
                    </span>
                  </div>
                  <div className="reason-chips">
                    {parseResult.reasons.map((r, i) => (
                      <span key={i} className={`tag ${r.points >= 0 ? 'ok' : 'bad'}`}>
                        {r.points >= 0 ? `+${r.points}` : r.points} {r.rule}
                      </span>
                    ))}
                  </div>
                </div>
              )}
            </div>

            {/* Indexers */}
            <div className="card">
              <div className="card-head"><h2><Radio size={15} /> Torznab / Prowlarr Indexers</h2></div>
              <form className="form-row" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/indexers', { method: 'POST', body: JSON.stringify(newIdx) }); setNewIdx({ name: '', protocol: 'torznab', url: '', apiKey: '' }); loadSettings(); loadCore(); flash('Indexer added'); }}>
                <input className="input" placeholder="Name (e.g. Prowlarr)" value={newIdx.name} onChange={(e) => setNewIdx({ ...newIdx, name: e.target.value })} required />
                <input className="input" style={{ flex: 1 }} placeholder="Torznab URL" value={newIdx.url} onChange={(e) => setNewIdx({ ...newIdx, url: e.target.value })} required />
                <input className="input" placeholder="API Key" value={newIdx.apiKey} onChange={(e) => setNewIdx({ ...newIdx, apiKey: e.target.value })} />
                <button className="btn btn-primary" type="submit">Add</button>
              </form>
              {indexers.map((x) => (
                <div key={x.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '6px 0', borderTop: '1px solid var(--border)' }}>
                  <strong style={{ flex: 1 }}>{x.name}</strong>
                  <span className="tag">{x.protocol}</span>
                  <button className="btn btn-xs" onClick={async () => { const d = await apiFetch(`/api/indexers/${x.id}/test`, { method: 'POST' }); flash(d.ok ? 'Indexer OK!' : d.error); }}>Test</button>
                  <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/indexers/${x.id}`, { method: 'DELETE' }); loadSettings(); loadCore(); }}><Trash2 size={12} /></button>
                </div>
              ))}
            </div>

            {/* Download Clients */}
            <div className="card">
              <div className="card-head"><h2><Download size={15} /> Download Clients</h2></div>
              <form className="form-row" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/clients', { method: 'POST', body: JSON.stringify(newClient) }); setNewClient({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' }); loadSettings(); loadCore(); flash('Client added'); }}>
                <input className="input" placeholder="Name" value={newClient.name} onChange={(e) => setNewClient({ ...newClient, name: e.target.value })} required />
                <select className="select" value={newClient.kind} onChange={(e) => setNewClient({ ...newClient, kind: e.target.value })}>
                  <option value="qbittorrent">qBittorrent</option>
                  <option value="sabnzbd">SABnzbd</option>
                </select>
                <input className="input" style={{ flex: 1 }} placeholder="http://qbittorrent:8080" value={newClient.url} onChange={(e) => setNewClient({ ...newClient, url: e.target.value })} required />
                <input className="input" placeholder="User / API Key" value={newClient.kind === 'sabnzbd' ? newClient.apiKey : newClient.username} onChange={(e) => setNewClient(newClient.kind === 'sabnzbd' ? { ...newClient, apiKey: e.target.value } : { ...newClient, username: e.target.value })} />
                {newClient.kind === 'qbittorrent' && <input className="input" type="password" placeholder="Password" value={newClient.password} onChange={(e) => setNewClient({ ...newClient, password: e.target.value })} />}
                <button className="btn btn-primary" type="submit">Add</button>
              </form>
              {clients.map((c) => (
                <div key={c.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '6px 0', borderTop: '1px solid var(--border)' }}>
                  <strong style={{ flex: 1 }}>{c.name}</strong>
                  <span className="tag">{c.kind}</span>
                  <button className="btn btn-xs" onClick={async () => { const d = await apiFetch(`/api/clients/${c.id}/test`, { method: 'POST' }); flash(d.ok ? 'Client OK!' : d.error); }}>Test</button>
                  <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/clients/${c.id}`, { method: 'DELETE' }); loadSettings(); loadCore(); }}><Trash2 size={12} /></button>
                </div>
              ))}
            </div>

            {/* Root Folders */}
            <div className="card">
              <div className="card-head"><h2><Folder size={15} /> Root Folders (Atomic Hardlinks)</h2></div>
              <form className="form-row" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/roots', { method: 'POST', body: JSON.stringify(newRoot) }); setNewRoot({ mediaType: 'all', path: '', hardlink: true }); loadSettings(); flash('Root folder saved'); }}>
                <select className="select" value={newRoot.mediaType} onChange={(e) => setNewRoot({ ...newRoot, mediaType: e.target.value })}>
                  <option value="all">Unified (Movies + TV)</option>
                  <option value="movie">Movies</option>
                  <option value="tv">TV Shows</option>
                </select>
                <input className="input" style={{ flex: 1 }} placeholder="/media/library" value={newRoot.path} onChange={(e) => setNewRoot({ ...newRoot, path: e.target.value })} required />
                <button className="btn btn-primary" type="submit">Add</button>
              </form>
              {roots.map((r) => (
                <div key={r.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '6px 0', borderTop: '1px solid var(--border)' }}>
                  <code style={{ flex: 1 }}>{r.path}</code>
                  <span className="tag ok">{r.hardlink ? 'hardlink' : 'copy'}</span>
                  <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/roots/${r.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                </div>
              ))}
            </div>

            {/* Media Servers */}
            <div className="card">
              <div className="card-head"><h2><Server size={15} /> Media Servers (Jellyfin / Plex / Emby)</h2></div>
              <form className="form-row" onSubmit={async (e) => { e.preventDefault(); await apiFetch('/api/servers', { method: 'POST', body: JSON.stringify(newServer) }); setNewServer({ name: '', kind: 'jellyfin', url: '', apiKey: '' }); loadSettings(); flash('Media server saved'); }}>
                <input className="input" placeholder="Name" value={newServer.name} onChange={(e) => setNewServer({ ...newServer, name: e.target.value })} required />
                <select className="select" value={newServer.kind} onChange={(e) => setNewServer({ ...newServer, kind: e.target.value })}>
                  <option value="jellyfin">Jellyfin</option>
                  <option value="plex">Plex</option>
                  <option value="emby">Emby</option>
                </select>
                <input className="input" style={{ flex: 1 }} placeholder="http://jellyfin:8096" value={newServer.url} onChange={(e) => setNewServer({ ...newServer, url: e.target.value })} required />
                <input className="input" placeholder="API Key / Token" value={newServer.apiKey} onChange={(e) => setNewServer({ ...newServer, apiKey: e.target.value })} />
                <button className="btn btn-primary" type="submit">Add</button>
              </form>
              {servers.map((s) => (
                <div key={s.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '6px 0', borderTop: '1px solid var(--border)' }}>
                  <strong style={{ flex: 1 }}>{s.name}</strong>
                  <span className="tag">{s.kind}</span>
                  <button className="btn btn-xs btn-danger" onClick={async () => { await apiFetch(`/api/servers/${s.id}`, { method: 'DELETE' }); loadSettings(); }}><Trash2 size={12} /></button>
                </div>
              ))}
            </div>
          </div>
        )}
      </main>

      {/* Interactive Release Search Modal */}
      {releaseModal && (
        <div className="modal-bg" onClick={() => setReleaseModal(null)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="card-head">
              <h2>Interactive Release Search — {releaseModal.item.title}</h2>
              <button className="btn btn-xs" onClick={() => setReleaseModal(null)}><X size={14} /></button>
            </div>
            {releaseModal.loading ? (
              <p style={{ color: 'var(--text-muted)' }}>Querying Torznab indexers and scoring releases...</p>
            ) : releaseModal.indexerCount === 0 ? (
              <p style={{ color: 'var(--text-muted)' }}>No Torznab/Prowlarr indexers configured yet. Add one in <strong>Settings → Indexers</strong> to search &amp; grab releases with explainable scoring.</p>
            ) : releaseModal.results.length === 0 ? (
              <p style={{ color: 'var(--text-muted)' }}>No releases found across {releaseModal.indexerCount} indexer(s).</p>
            ) : (
              <table className="table">
                <thead><tr><th style={{ width: '54%' }}>Release &amp; Explainable Score</th><th className="num">Size</th><th className="num">Seeds</th><th className="num">Grab</th></tr></thead>
                <tbody>
                  {releaseModal.results.slice(0, 25).map((r, i) => (
                    <tr key={i}>
                      <td>
                        <div className="clip" title={r.title}><strong>{r.title}</strong></div>
                        <div className="reason-chips">
                          <span className={`tag ${r.score.rejected ? 'bad' : 'ok'}`}>{r.score.score} pts</span>
                          {r.score.reasons.slice(0, 4).map((rs, j) => (
                            <span key={j} className="tag">{rs.points >= 0 ? `+${rs.points}` : rs.points} {rs.rule}</span>
                          ))}
                        </div>
                      </td>
                      <td className="num">{fmtBytes(r.sizeBytes)}</td>
                      <td className="num">{r.seeders}</td>
                      <td className="num"><button className="btn btn-xs btn-primary" onClick={() => grabRelease(r)}>Grab</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}
