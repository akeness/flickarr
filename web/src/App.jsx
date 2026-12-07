import React, { useEffect, useState, useCallback, useRef } from 'react';
import {
  Activity, AlertTriangle, Bookmark, Check, Cloud, Compass, Download, ExternalLink, Film, HardDrive,
  Inbox, Layers, LayoutDashboard, ListVideo, Lock, LogOut, Moon, Plus, Radio, RefreshCw, Search, Shield,
  Sliders, Sparkles, Subtitles, Sun, Trash2, X, Zap,
} from 'lucide-react';
import { apiFetch, fmtBytes, subscribeEvents, timeAgo } from './api.js';
import SettingsView from './SettingsView.jsx';
import LoginView from './LoginView.jsx';

const MEDIA_TYPES = [
  { id: 'all', label: 'All' },
  { id: 'movie', label: 'Movies' },
  { id: 'tv', label: 'TV Series' },
  { id: 'anime', label: 'Anime' },
  { id: 'documentary', label: 'Documentaries' },
];

const COUNTRIES = [
  { code: '', label: 'All Regions' },
  { code: 'US', label: 'United States' },
  { code: 'GB', label: 'United Kingdom' },
  { code: 'KR', label: 'South Korea' },
  { code: 'JP', label: 'Japan' },
  { code: 'IN', label: 'India' },
  { code: 'FR', label: 'France' },
  { code: 'DE', label: 'Germany' },
  { code: 'ES', label: 'Spain' },
  { code: 'IT', label: 'Italy' },
  { code: 'HK', label: 'Hong Kong' },
  { code: 'CN', label: 'China' },
  { code: 'TH', label: 'Thailand' },
  { code: 'PH', label: 'Philippines' },
  { code: 'MX', label: 'Mexico' },
  { code: 'BR', label: 'Brazil' },
  { code: 'SE', label: 'Sweden' },
];

const GENRES = [
  '', 'Action', 'Adventure', 'Animation', 'Comedy', 'Crime', 'Documentary',
  'Drama', 'Family', 'Fantasy', 'History', 'Horror', 'Mystery', 'Romance',
  'Sci-Fi', 'Thriller', 'War',
];

const QUICK_LISTS = [
  { slug: 'trending-movies', label: 'Trending Movies' },
  { slug: 'trending-tv', label: 'Trending TV' },
  { slug: 'blockbuster-movies', label: 'Blockbusters' },
  { slug: 'imdb-top-150-movies', label: 'IMDb Top 150 Movies' },
  { slug: 'imdb-top-150-tv', label: 'IMDb Top 150 TV' },
  { slug: 'popular-anime', label: 'Popular Anime' },
  { slug: 'now-playing-movies', label: 'Now Playing' },
  { slug: 'upcoming-movies', label: 'Upcoming' },
];

const VALID_TABS = new Set(['dashboard', 'discover', 'library', 'requests', 'queue', 'lists', 'settings']);

function parseRoute() {
  const path = window.location.pathname.replace(/\/+$/, '') || '/';
  const parts = path.split('/').filter(Boolean);
  const sp = new URLSearchParams(window.location.search);
  let tab = 'dashboard';
  let settingsSub = 'storage';
  if (parts.length > 0 && VALID_TABS.has(parts[0])) {
    tab = parts[0];
    if (tab === 'settings' && parts[1]) settingsSub = parts[1];
  }
  return { tab, settingsSub, sp };
}

function buildURL(tab, settingsSub, params = {}) {
  let base = tab === 'dashboard' ? '/' : `/${tab}`;
  if (tab === 'settings' && settingsSub) base = `/settings/${settingsSub}`;
  const sp = new URLSearchParams();
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== null && String(v).trim() !== '' && v !== 'all') {
      sp.set(k, String(v));
    }
  });
  const qs = sp.toString();
  return qs ? `${base}?${qs}` : base;
}

function fmtEta(sec) {
  if (sec === undefined || sec === null || sec < 0) return '';
  if (sec === 0) return 'Done';
  if (sec < 60) return `~${sec}s left`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `~${m}m ${s}s left`;
}

export default function App() {
  const initial = parseRoute();
  const [tab, setTabState] = useState(initial.tab);
  const [settingsSub, setSettingsSubState] = useState(initial.settingsSub);
  const [theme, setTheme] = useState(() => document.documentElement.dataset.theme || 'light');
  const [toast, setToast] = useState('');
  const [busy, setBusy] = useState('');
  const [jobProg, setJobProg] = useState(null);
  const jobClearTimer = useRef(null);
  const [authState, setAuthState] = useState({ ready: false, authenticated: false, authDisabled: false, defaultPasswordActive: false, user: null, version: '0.4.0' });
  const [liveConnected, setLiveConnected] = useState(false);

  const checkAuth = useCallback(async () => {
    try {
      const d = await apiFetch('/api/auth/me');
      setAuthState({
        ready: true,
        authenticated: !!d.authenticated,
        authDisabled: !!d.authDisabled,
        defaultPasswordActive: !!d.defaultPasswordActive,
        user: d.user || null,
        version: d.version || '0.4.0',
      });
      if (d.user && d.user.role !== 'admin') {
        setTabState((cur) => (cur === 'discover' || cur === 'requests' ? cur : 'discover'));
      }
    } catch {
      setAuthState((s) => ({ ...s, ready: true, authenticated: false }));
    }
  }, []);

  useEffect(() => { checkAuth(); }, [checkAuth]);

  const [dash, setDash] = useState(null);
  const [library, setLibrary] = useState([]);
  const [profiles, setProfiles] = useState([]);
  const [shelves, setShelves] = useState([]);
  const [openLists, setOpenLists] = useState([]);

  // Discover state (hydrated from URL query params!)
  const [discType, setDiscType] = useState(initial.sp.get('type') || 'all');
  const [discList, setDiscList] = useState(initial.sp.get('list') || (initial.sp.get('type') || initial.sp.get('country') || initial.sp.get('genre') ? '' : 'trending-movies'));
  const [discCountry, setDiscCountry] = useState(initial.sp.get('country') || '');
  const [discGenre, setDiscGenre] = useState(initial.sp.get('genre') || '');
  const [discDecade, setDiscDecade] = useState(initial.sp.get('decade') || '');
  const [discMinRating, setDiscMinRating] = useState(initial.sp.get('minRating') || '');
  const [discSort, setDiscSort] = useState(initial.sp.get('sort') || 'popular');
  const [discQuery, setDiscQuery] = useState(initial.sp.get('q') || '');
  const [discItems, setDiscItems] = useState([]);
  const [discIntent, setDiscIntent] = useState(null);
  const [discLoading, setDiscLoading] = useState(false);

  // Library state
  const [libShelf, setLibShelf] = useState(initial.sp.get('shelf') || 'all');
  const [libFilter, setLibFilter] = useState('');

  // Settings data
  const [lists, setLists] = useState([]);
  const [requests, setRequests] = useState([]);
  const [indexers, setIndexers] = useState([]);
  const [clients, setClients] = useState([]);
  const [roots, setRoots] = useState([]);
  const [servers, setServers] = useState([]);
  const [newList, setNewList] = useState({ name: '', url: '', qualityProfile: 'balanced-1080p' });

  // Modals: Smart Search (Ctrl+K), Smart Add/Request, Release Search
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdQuery, setCmdQuery] = useState('');
  const [cmdRes, setCmdRes] = useState(null);
  const [cmdBusy, setCmdBusy] = useState(false);
  const cmdInputRef = useRef(null);

  const [addModal, setAddModal] = useState(null); // { mode: 'add'|'request', item, shelfSlug, qualityProfile, maxSizeGb }
  const [releaseModal, setReleaseModal] = useState(null);
  const [subModal, setSubModal] = useState(null); // { item, lang, loading, results, providersReady, notes }
  const [confirmModal, setConfirmModal] = useState(null);
  const confirmResolverRef = useRef(null);

  const askConfirm = useCallback((opts) => new Promise((resolve) => {
    confirmResolverRef.current = resolve;
    setConfirmModal({
      title: opts.title || 'Confirm action',
      message: opts.message || '',
      detail: opts.detail || '',
      confirmText: opts.confirmText || 'Confirm',
      cancelText: opts.cancelText || 'Cancel',
      tone: opts.tone || 'danger', // 'danger' | 'warn' | 'accent'
    });
  }), []);

  const resolveConfirm = useCallback((accepted) => {
    const res = confirmResolverRef.current;
    confirmResolverRef.current = null;
    setConfirmModal(null);
    if (res) res(accepted);
  }, []);

  const flash = useCallback((msg) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 2800);
  }, []);

  const navigate = useCallback((nextTab, opts = {}) => {
    const sub = opts.sub || (nextTab === 'settings' ? settingsSub : '');
    const url = buildURL(nextTab, sub, opts.params || {});
    if (window.location.pathname + window.location.search !== url) {
      window.history.pushState({}, '', url);
    }
    setTabState(nextTab);
    if (nextTab === 'settings' && sub) setSettingsSubState(sub);
  }, [settingsSub]);

  // Listen to browser Back/Forward
  useEffect(() => {
    const onPop = () => {
      const r = parseRoute();
      setTabState(r.tab);
      setSettingsSubState(r.settingsSub);
      if (r.tab === 'library') setLibShelf(r.sp.get('shelf') || 'all');
      if (r.tab === 'discover') {
        setDiscType(r.sp.get('type') || 'all');
        setDiscList(r.sp.get('list') || '');
        setDiscCountry(r.sp.get('country') || '');
        setDiscGenre(r.sp.get('genre') || '');
        setDiscDecade(r.sp.get('decade') || '');
        setDiscMinRating(r.sp.get('minRating') || '');
        setDiscSort(r.sp.get('sort') || 'popular');
        setDiscQuery(r.sp.get('q') || '');
      }
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  // Global Ctrl+K / Cmd+K shortcut for Smart Search
  useEffect(() => {
    const onKey = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
      } else if (e.key === 'Escape') {
        if (confirmResolverRef.current) {
          resolveConfirm(false);
          return;
        }
        setCmdOpen(false);
        setAddModal(null);
        setReleaseModal(null);
        setSubModal(null);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [resolveConfirm]);

  useEffect(() => {
    if (cmdOpen) setTimeout(() => cmdInputRef.current?.focus(), 40);
  }, [cmdOpen]);

  const loadCore = useCallback(async () => {
    try {
      const [d, p, l, sh] = await Promise.all([
        apiFetch('/api/dashboard'),
        apiFetch('/api/profiles'),
        apiFetch('/api/library'),
        apiFetch('/api/shelves'),
      ]);
      setDash(d);
      setProfiles(p.profiles || []);
      setLibrary(l.items || []);
      setRequests(d.requests || []);
      setShelves(sh.shelves || []);
    } catch {}
  }, []);

  const loadSettings = useCallback(async () => {
    try {
      const [ix, cl, rt, sv, ls, ol] = await Promise.all([
        apiFetch('/api/indexers'),
        apiFetch('/api/clients'),
        apiFetch('/api/roots'),
        apiFetch('/api/servers'),
        apiFetch('/api/lists'),
        apiFetch('/api/open-lists'),
      ]);
      setIndexers(ix.items || []);
      setClients(cl.items || []);
      setRoots(rt.items || []);
      setServers(sv.items || []);
      setLists(ls.items || []);
      setOpenLists(ol.lists || []);
    } catch {}
  }, []);

  const reloadAll = useCallback(() => {
    loadCore();
    loadSettings();
  }, [loadCore, loadSettings]);

  const fetchDiscover = useCallback(async (opts = {}) => {
    const q = (opts.q ?? discQuery).trim();
    const listSlug = opts.list !== undefined ? opts.list : discList;
    const type = opts.type !== undefined ? opts.type : discType;
    const country = opts.country !== undefined ? opts.country : discCountry;
    const genre = opts.genre !== undefined ? opts.genre : discGenre;
    const decade = opts.decade !== undefined ? opts.decade : discDecade;
    const minRating = opts.minRating !== undefined ? opts.minRating : discMinRating;
    const sort = opts.sort !== undefined ? opts.sort : discSort;

    setDiscLoading(true);
    setBusy(q ? `Searching "${q}"...` : 'Loading catalog...');
    setDiscIntent(null);
    try {
      if (q) {
        const d = await apiFetch(`/api/smart-search?q=${encodeURIComponent(q)}`);
        setDiscItems(d.items || []);
        setDiscIntent(d.intent || null);
      } else if (listSlug) {
        const limit = listSlug.includes('150') ? 60 : 40;
        const d = await apiFetch(`/api/discover?list=${encodeURIComponent(listSlug)}&limit=${limit}`);
        setDiscItems(d.items || []);
      } else {
        const sp = new URLSearchParams();
        sp.set('list', 'faceted');
        if (type && type !== 'all') sp.set('type', type);
        if (country) sp.set('country', country);
        if (genre) sp.set('genre', genre);
        if (minRating) sp.set('minRating', minRating);
        if (sort) sp.set('sort', sort);
        if (decade === '2026' || decade === '2025') {
          sp.set('yearFrom', decade);
          sp.set('yearTo', decade);
        } else if (decade) {
          sp.set('yearFrom', decade);
          sp.set('yearTo', String(Number(decade) + 9));
        }
        const d = await apiFetch(`/api/discover?${sp.toString()}`);
        setDiscItems(d.items || []);
      }
    } catch (e) {
      flash(`Discover error: ${e.message}`);
    }
    setDiscLoading(false);
    setBusy('');
  }, [discQuery, discList, discType, discCountry, discGenre, discDecade, discMinRating, discSort, flash]);

  useEffect(() => {
    if (!authState.ready || (!authState.authenticated && !authState.authDisabled)) return;
    loadCore();
    if (!authState.user || authState.user.role === 'admin') {
      loadSettings();
    }
    const unsub = subscribeEvents((ev) => {
      if (ev.type === 'connected') {
        setLiveConnected(true);
      } else if (ev.type === 'job_progress' && ev.payload) {
        if (jobClearTimer.current) {
          clearTimeout(jobClearTimer.current);
          jobClearTimer.current = null;
        }
        setJobProg(ev.payload);
        if (ev.payload.finished) {
          jobClearTimer.current = setTimeout(() => setJobProg(null), 900);
        }
      } else {
        loadCore();
      }
    });
    return unsub;
  }, [authState.ready, authState.authenticated, authState.authDisabled, authState.user?.role, loadCore, loadSettings]);

  // Live Search (250ms debounced search-as-you-type in Discover!)
  useEffect(() => {
    if (tab !== 'discover') return;
    const q = discQuery.trim();
    if (!q) return;
    const t = setTimeout(() => {
      updateDiscoverFilter({ list: '', q });
      fetchDiscover({ q, list: '' });
    }, 260);
    return () => clearTimeout(t);
  }, [discQuery, tab]);

  // Live Search (250ms debounced search-as-you-type in Ctrl+K modal!)
  useEffect(() => {
    if (!cmdOpen) return;
    const q = cmdQuery.trim();
    if (q.length < 2) {
      if (!q) setCmdRes(null);
      return;
    }
    const t = setTimeout(async () => {
      setCmdBusy(true);
      try {
        const d = await apiFetch(`/api/smart-search?q=${encodeURIComponent(q)}`);
        setCmdRes(d);
      } catch {}
      setCmdBusy(false);
    }, 250);
    return () => clearTimeout(t);
  }, [cmdQuery, cmdOpen]);

  // Load Discover whenever we enter /discover or facets change
  useEffect(() => {
    if (tab === 'discover') {
      fetchDiscover();
    }
  }, [tab, discList, discType, discCountry, discGenre, discDecade, discMinRating, discSort]);

  function updateDiscoverFilter(patch) {
    const next = {
      q: patch.q !== undefined ? patch.q : discQuery,
      list: patch.list !== undefined ? patch.list : discList,
      type: patch.type !== undefined ? patch.type : discType,
      country: patch.country !== undefined ? patch.country : discCountry,
      genre: patch.genre !== undefined ? patch.genre : discGenre,
      decade: patch.decade !== undefined ? patch.decade : discDecade,
      minRating: patch.minRating !== undefined ? patch.minRating : discMinRating,
      sort: patch.sort !== undefined ? patch.sort : discSort,
    };
    setDiscQuery(next.q);
    setDiscList(next.list);
    setDiscType(next.type);
    setDiscCountry(next.country);
    setDiscGenre(next.genre);
    setDiscDecade(next.decade);
    setDiscMinRating(next.minRating);
    setDiscSort(next.sort);
    const url = buildURL('discover', '', next);
    window.history.replaceState({}, '', url);
  }

  function toggleTheme() {
    const next = theme === 'dark' ? 'light' : 'dark';
    setTheme(next);
    document.documentElement.dataset.theme = next;
    try { localStorage.theme = next; } catch {}
  }

  async function openSmartAdd(item, mode = 'add') {
    let matchedShelf = shelves.find((s) => s.slug === (item.mediaType === 'tv' ? 'tv' : 'movies')) || shelves[0];
    try {
      const d = await apiFetch('/api/shelves/match', {
        method: 'POST',
        body: JSON.stringify({
          mediaType: item.mediaType,
          originCountries: item.originCountries || [],
          originalLanguage: item.originalLanguage || '',
          genres: item.genres || [],
        }),
      });
      if (d.shelf) matchedShelf = d.shelf;
    } catch {}
    const profSlug = matchedShelf?.qualityProfile || 'balanced-1080p';
    const profObj = profiles.find((p) => p.slug === profSlug);
    setAddModal({
      mode,
      item,
      shelfSlug: matchedShelf?.slug || (item.mediaType === 'tv' ? 'tv' : 'movies'),
      qualityProfile: profSlug,
      maxSizeGb: profObj?.maxSizeGb ? String(profObj.maxSizeGb) : '',
    });
  }

  async function confirmSmartAdd(e) {
    e.preventDefault();
    if (!addModal) return;
    const { mode, item, shelfSlug, qualityProfile, maxSizeGb } = addModal;
    const shelfObj = shelves.find((s) => s.slug === shelfSlug);
    setBusy(mode === 'request' ? `Submitting request for "${item.title}"...` : `Adding "${item.title}" to ${shelfObj?.name || shelfSlug}...`);
    try {
      if (mode === 'request') {
        await apiFetch('/api/requests', {
          method: 'POST',
          body: JSON.stringify({
            mediaType: item.mediaType,
            tmdbId: item.tmdbId,
            title: item.title,
            year: item.year,
            posterUrl: item.posterUrl,
            requestedBy: 'community',
            qualityProfile,
            shelfSlug,
          }),
        });
        flash(`Requested "${item.title}" → ${shelfObj?.name || shelfSlug}`);
      } else {
        await apiFetch('/api/library', {
          method: 'POST',
          body: JSON.stringify({
            mediaType: item.mediaType,
            tmdbId: item.tmdbId,
            imdbId: item.imdbId,
            title: item.title,
            year: item.year,
            posterUrl: item.posterUrl,
            overview: item.overview,
            rating: item.rating,
            releaseDate: item.releaseDate,
            originCountry: (item.originCountries || []).join(','),
            genres: (item.genres || []).join(', '),
            qualityProfile,
            shelfSlug,
            rootFolder: shelfObj?.rootPath || '',
            maxSizeGb: parseFloat(maxSizeGb) || 0,
            status: 'wanted',
            monitored: true,
          }),
        });
        flash(`Added "${item.title}" to ${shelfObj?.name || shelfSlug} shelf`);
      }
      setAddModal(null);
      loadCore();
    } catch (err) { flash(err.message); }
    setBusy('');
  }

  async function openReleaseSearch(item) {
    setReleaseModal({ item, loading: true, results: [], indexerCount: 0 });
    setBusy(`Searching indexers for "${item.title}"...`);
    try {
      const q = item.year ? `${item.title} ${item.year}` : item.title;
      const d = await apiFetch(`/api/releases/search?q=${encodeURIComponent(q)}&type=${encodeURIComponent(item.mediaType)}&profile=${encodeURIComponent(item.qualityProfile)}`);
      setReleaseModal({ item, loading: false, results: d.results || [], indexerCount: d.indexerCount || 0 });
    } catch (e) {
      setReleaseModal({ item, loading: false, results: [], indexerCount: 0, error: e.message });
    }
    setBusy('');
  }

  async function openSubSearch(item, lang = 'en') {
    setSubModal({ item, lang, loading: true, results: [], providersReady: true, notes: [] });
    setBusy(`Hunting ${lang.toUpperCase()} subtitles for "${item.title}"...`);
    try {
      const d = await apiFetch('/api/subtitles/search', {
        method: 'POST',
        body: JSON.stringify({
          title: item.title,
          year: item.year,
          imdbId: item.imdbId,
          filePath: item.filePath,
          language: lang,
        }),
      });
      setSubModal({ item, lang, loading: false, results: d.results || [], providersReady: d.providersReady, notes: d.notes || [] });
    } catch (e) {
      setSubModal({ item, lang, loading: false, results: [], providersReady: true, notes: [e.message] });
    }
    setBusy('');
  }

  async function downloadSub(cand) {
    if (!subModal) return;
    setBusy(`Downloading & cleaning ${cand.language.toUpperCase()} subtitle...`);
    try {
      const d = await apiFetch('/api/subtitles/download', {
        method: 'POST',
        body: JSON.stringify({ candidate: cand, videoPath: subModal.item.filePath || '', title: subModal.item.title }),
      });
      const removed = d.cleaned?.removedCues || 0;
      flash(d.savedPath ? `Saved ${d.savedPath} (cleaned ${removed} ad/credit cues)` : `Downloaded & cleaned ${removed} ad/credit cues`);
      setSubModal(null);
      loadCore();
    } catch (e) { flash(e.message); }
    setBusy('');
  }

  async function grabRelease(rel, shelfSlug) {
    const sh = shelves.find((s) => s.slug === shelfSlug);
    try {
      const d = await apiFetch('/api/releases/grab', {
        method: 'POST',
        body: JSON.stringify({
          title: rel.title,
          downloadUrl: rel.downloadUrl,
          category: sh?.downloadCategory || '',
        }),
      });
      flash(`Sent to ${d.client}${sh?.downloadCategory ? ` (${sh.downloadCategory})` : ''}`);
      setReleaseModal(null);
      loadCore();
    } catch (e) { flash(e.message); }
  }

  async function runCmdSearch(e) {
    e?.preventDefault();
    if (!cmdQuery.trim()) return;
    setCmdBusy(true);
    try {
      const d = await apiFetch(`/api/smart-search?q=${encodeURIComponent(cmdQuery.trim())}`);
      setCmdRes(d);
    } catch (err) { flash(err.message); }
    setCmdBusy(false);
  }

  const libMap = new Set(library.map((x) => `${x.mediaType}:${x.tmdbId}`));
  const stats = dash?.stats || {};
  const filteredLib = library.filter((x) => {
    const shelfMatch = libShelf === 'all' || x.shelfSlug === libShelf || (libShelf === 'movies' && !x.shelfSlug && x.mediaType === 'movie') || (libShelf === 'tv' && !x.shelfSlug && x.mediaType === 'tv');
    const textMatch = !libFilter.trim() || x.title.toLowerCase().includes(libFilter.trim().toLowerCase());
    return shelfMatch && textMatch;
  });

  // Group dynamic FlickLedger Open Lists by category
  const listsByCat = openLists.reduce((acc, l) => {
    const cat = l.category || 'Curated';
    (acc[cat] = acc[cat] || []).push(l);
    return acc;
  }, {});

  const isAdmin = authState.authDisabled || !authState.user || authState.user.role === 'admin';
  const storageTargets = dash?.storageTargets || [];
  const cloudTargets = storageTargets.filter((t) => ['r2', 'b2', 's3', 'webdav'].includes(t.provider));

  const navItems = isAdmin ? [
    { id: 'dashboard', label: 'Overview', Icon: LayoutDashboard },
    { id: 'discover', label: 'Discover', Icon: Compass },
    { id: 'library', label: 'Library', Icon: Film, cnt: library.length },
    { id: 'requests', label: 'Requests', Icon: Inbox, cnt: stats.pendingRequests || 0 },
    { id: 'queue', label: 'Queue', Icon: Activity, cnt: (dash?.queue || []).length },
    { id: 'lists', label: 'Lists', Icon: ListVideo },
    { id: 'settings', label: 'Settings', Icon: Sliders },
  ] : [
    { id: 'discover', label: 'Discover', Icon: Compass },
    { id: 'requests', label: 'Requests', Icon: Inbox, cnt: stats.pendingRequests || 0 },
  ];

  async function handleLogout() {
    await apiFetch('/api/auth/logout', { method: 'POST' });
    setAuthState((s) => ({ ...s, authenticated: false, user: null }));
  }

  async function offloadItemToCloud(it) {
    if (cloudTargets.length === 0) {
      navigate('settings', { sub: 'storage' });
      return;
    }
    const target = cloudTargets[0];
    const ok = await askConfirm({
      tone: 'accent',
      title: `Upload "${it.title}" to ${target.name}?`,
      message: `Stream upload directly to ${target.provider.toUpperCase()} (${target.bucket || target.endpoint})${target.mode === 'cloud_strm' ? ' and generate a local .strm file for Jellyfin/Emby Direct Play' : ''}.`,
      detail: 'Safe: Your local video file will be kept (mirror mode). Progress & ETA stream live.',
      confirmText: `Upload to ${target.provider.toUpperCase()}`,
    });
    if (!ok) return;
    setBusy(`Uploading ${it.title} to ${target.name}...`);
    try {
      const d = await apiFetch('/api/storage/offload', {
        method: 'POST',
        body: JSON.stringify({ targetId: target.id, libraryId: it.id, deleteLocal: false }),
      });
      flash(`Uploaded "${it.title}" → ${d.result?.strmPath || d.result?.objectKey || target.name}`);
    } catch (err) {
      flash(err.message);
    } finally {
      setBusy('');
    }
  }

  if (!authState.ready) {
    return (
      <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center' }}>
        <div className="mmeta">Loading FlickArr...</div>
      </div>
    );
  }

  if (!authState.authenticated && !authState.authDisabled) {
    return (
      <LoginView
        defaultPasswordActive={authState.defaultPasswordActive}
        version={authState.version}
        theme={theme}
        onToggleTheme={toggleTheme}
        onSuccess={(user) => {
          setAuthState((s) => ({ ...s, authenticated: true, user }));
          if (user.role !== 'admin') setTabState('discover');
        }}
      />
    );
  }

  const metaByTab = {
    dashboard: { kick: '01 / Mission Control', title: 'Overview & System Status' },
    discover: { kick: '02 / Global Catalog & Smart Discovery', title: 'Discover Movies, TV & Anime' },
    library: { kick: '03 / Shelf-Routed Store', title: 'Unified Media Library' },
    requests: { kick: '04 / Community Portal', title: 'Media Requests' },
    queue: { kick: '05 / Live Automation', title: 'Download Queue & Event Log' },
    lists: { kick: '06 / Global Subscriptions', title: 'FlickLedger & Open Lists' },
    settings: { kick: '07 / Engine, Rules & Migration', title: 'Settings Console' },
  }[tab];

  return (
    <>
      <header className="hdr">
        <div className="w">
          <button className="logo" type="button" onClick={() => navigate('dashboard')} aria-label="FlickArr overview">
            Flick<b>Arr</b><i aria-hidden="true" />
          </button>
          <span className="tl">v{dash?.version || '0.2.0'} · unified</span>
          <nav className="nav" aria-label="App navigation">
            {navItems.map((n) => (
              <button key={n.id} type="button" className={`nav-link ${tab === n.id ? 'act' : ''}`} onClick={() => navigate(n.id)}>
                <n.Icon size={14} />
                {n.label}
                {typeof n.cnt === 'number' && n.cnt > 0 ? <span className="nav-cnt">{n.cnt}</span> : null}
              </button>
            ))}
          </nav>
          <div className="hdr-r">
            <button className="btn o xs" type="button" onClick={() => setCmdOpen(true)} title="Smart Search (Ctrl+K)">
              <Search size={13} /> Search <span className="kbd">⌘K</span>
            </button>
            {isAdmin && (
              <button className="btn o xs" type="button" onClick={async () => {
                setBusy('Scanning root folders & notifying media servers...');
                try {
                  const d = await apiFetch('/api/scan', { method: 'POST' });
                  flash(`Scanned ${d.roots} root(s): ${d.files} file(s), notified ${d.serversNotified} server(s)`);
                  loadCore();
                } finally { setBusy(''); }
              }}>
                <HardDrive size={13} /> Scan
              </button>
            )}
            {!authState.authDisabled && authState.user && (
              <button className="btn o xs" type="button" onClick={handleLogout} title={`Signed in as ${authState.user.username} (${authState.user.role})`}>
                <LogOut size={13} /> {authState.user.username}
              </button>
            )}
            <button className="tg" type="button" onClick={toggleTheme} aria-label="Toggle light/dark theme" title="Toggle theme">
              {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </button>
          </div>
        </div>
      </header>
      {(busy || jobProg) && (
        <div
          className={`top-prog ${jobProg && jobProg.total > 0 ? 'det' : ''}`}
          role="progressbar"
          aria-label={jobProg?.label || busy}
          aria-valuenow={jobProg && jobProg.total > 0 ? jobProg.percent : undefined}
          aria-valuemin={0}
          aria-valuemax={100}
        >
          <i style={jobProg && jobProg.total > 0 ? { width: `${jobProg.percent}%` } : undefined} />
        </div>
      )}

      <div className="mob-nav" role="tablist" aria-label="Mobile navigation">
        {navItems.map((n) => (
          <button key={n.id} type="button" className={`nav-link ${tab === n.id ? 'act' : ''}`} onClick={() => navigate(n.id)}>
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
                <span className={`live ${liveConnected ? '' : 'off'}`}>{liveConnected ? 'SSE LIVE' : 'CONNECTING'}</span>
              </div>
              <h1>{metaByTab.title}</h1>
            </div>
            <div className="page-actions">
              {tab !== 'discover' && (
                <button className="btn xs" type="button" onClick={() => navigate('discover')}><Plus size={13} /> Discover Titles</button>
              )}
              {tab !== 'settings' && (
                <button className="btn o xs" type="button" onClick={() => navigate('settings', { sub: 'migrate' })}>Migrate Radarr/Sonarr</button>
              )}
              <a className="btn o xs" href="https://flickarr.com/docs/" target="_blank" rel="noopener">Docs <ExternalLink size={12} /></a>
            </div>
          </div>

          {!authState.authDisabled && authState.user?.mustChangePassword && (
            <div className="notice" style={{ borderLeftColor: 'var(--warn)', display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
              <span><Lock size={13} style={{ verticalAlign: '-2px', marginRight: 6 }} /><strong>Security reminder:</strong> You are using the default install password (<code>flickarr</code>). Change it now to secure this server.</span>
              <button className="btn acc xs" type="button" onClick={() => navigate('settings', { sub: 'security' })}>Change Password →</button>
            </div>
          )}

          {/* 01 OVERVIEW */}
          {tab === 'dashboard' && isAdmin && (
            <>
              <div className="stat">
                <div><small>Movies</small><b>{stats.movies || 0}</b></div>
                <div><small>TV &amp; Anime</small><b>{stats.tv || 0}</b></div>
                <div><small>Available</small><b className="ok">{stats.available || 0}</b></div>
                <div><small>Wanted</small><b className="acc">{stats.wanted || 0}</b></div>
                <div><small>Storage Targets</small><b>{storageTargets.length}</b></div>
                <div><small>Pending Requests</small><b className="warn">{stats.pendingRequests || 0}</b></div>
              </div>

              {/* First-Class Media Storage Strip (Local + Cloud R2/B2/S3/WebDAV/SFTP) */}
              <div className="card" style={{ marginBottom: 16 }}>
                <div className="exh-h">
                  <span>MEDIA STORAGE LOCATIONS (LOCAL &amp; CLOUD)</span>
                  <button className="btn acc xs" type="button" onClick={() => navigate('settings', { sub: 'storage' })}>
                    <Plus size={12} /> {storageTargets.length === 0 ? 'Configure Storage First' : 'Manage / Add Cloud Storage'}
                  </button>
                </div>
                {storageTargets.length === 0 ? (
                  <div className="card-body" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12 }}>
                    <div>
                      <div className="list-title">Step 1: Choose where your Movies, TV &amp; Anime live</div>
                      <div className="list-sub">Connect a Local Disk, Network/rclone Mount, Cloudflare R2 ($0 egress), Backblaze B2, Hetzner Storage Box, or SFTP server.</div>
                    </div>
                    <button className="btn acc" type="button" onClick={() => navigate('settings', { sub: 'storage' })}>
                      <Cloud size={14} /> Open Storage Wizard
                    </button>
                  </div>
                ) : (
                  <div className="card-body">
                    <div className="grid-3">
                      {storageTargets.map((st) => {
                        const usedPct = st.totalBytes > 0 ? Math.min(100, Math.round(((st.totalBytes - st.freeBytes) / st.totalBytes) * 100)) : 0;
                        return (
                          <div key={st.id} style={{ padding: 12, border: '1px solid var(--line)', borderRadius: 6, background: 'var(--bg)', display: 'flex', flexDirection: 'column', gap: 5 }}>
                            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                              <strong style={{ fontSize: 13.5, display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                                {st.provider === 'local' ? <HardDrive size={13} /> : <Cloud size={13} />} {st.name}
                              </strong>
                              <span className={`tag ${st.provider === 'r2' || st.provider === 'local' ? 'acc' : ''}`}>{st.provider.toUpperCase()}</span>
                            </div>
                            <div className="list-sub">{st.path || (st.bucket ? `bucket: ${st.bucket}` : st.endpoint)}</div>
                            {st.totalBytes > 0 ? (
                              <div>
                                <div className="mmeta">{fmtBytes(st.freeBytes)} free / {fmtBytes(st.totalBytes)}</div>
                                <div className="prog"><i style={{ width: `${usedPct}%` }} /></div>
                              </div>
                            ) : (
                              <div className="mmeta">{st.mode === 'cloud_strm' ? 'Cloud + Local .strm streaming' : st.mode === 'cloud_mirror' ? 'Cloud Mirror / Backup' : 'Remote Target'}</div>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                )}
              </div>

              <div className="grid-2">
                <section className="card">
                  <div className="exh-h">
                    <span>RECENT LIBRARY ITEMS</span>
                    <button className="btn o xs" type="button" onClick={() => navigate('library')}>View All ({library.length})</button>
                  </div>
                  {library.length === 0 ? (
                    <div className="empty">
                      No monitored titles yet. Browse <button className="btn o xs" type="button" onClick={() => navigate('discover')}>Discover</button>, sync <button className="btn o xs" type="button" onClick={() => navigate('lists')}>Open Lists</button>, or <button className="btn o xs" type="button" onClick={() => navigate('settings', { sub: 'migrate' })}>Migrate from Radarr/Sonarr</button>.
                    </div>
                  ) : (
                    <ul className="list">
                      {library.slice(0, 7).map((it) => (
                        <li key={it.id}>
                          <div className="row-title">
                            {it.posterUrl && <img className="thumb" src={it.posterUrl} alt="" />}
                            <div>
                              <div className="list-title">{it.title}</div>
                              <div className="list-sub">{it.year || '—'} · {it.shelfSlug || it.mediaType} · {it.qualityProfile}</div>
                            </div>
                          </div>
                          <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                            <span className={`tag ${it.status === 'available' ? 'ok' : 'acc'}`}>{it.status}</span>
                            <button className="btn o xs" type="button" onClick={() => openReleaseSearch(it)}><Search size={12} /></button>
                          </div>
                        </li>
                      ))}
                    </ul>
                  )}
                </section>

                <section className="card">
                  <div className="exh-h">
                    <span>LIVE ACTIVITY &amp; ENGINE SPEC</span>
                    <span>v{dash?.version || '0.2.0'}</span>
                  </div>
                  {(dash?.activity || []).length === 0 ? (
                    <div className="empty">Events stream live over SSE when titles are added, grabbed, migrated, or scanned.</div>
                  ) : (
                    <ul className="list">
                      {(dash?.activity || []).slice(0, 8).map((a) => (
                        <li key={a.id}>
                          <div className="list-main">
                            <div className="list-title">{a.title}</div>
                            <div className="list-sub">{a.detail}</div>
                          </div>
                          <span className="mmeta">{timeAgo(a.createdAt)}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </section>
              </div>
            </>
          )}

          {/* 02 GLOBAL DISCOVER */}
          {tab === 'discover' && (
            <>
              {/* Media Type Selector + Smart Search Bar */}
              <div className="bar">
                {MEDIA_TYPES.map((mt) => (
                  <button
                    key={mt.id}
                    type="button"
                    className={`chip ${!discList && discType === mt.id ? 'on' : ''}`}
                    onClick={() => updateDiscoverFilter({ type: mt.id, list: '', q: '' })}
                  >
                    {mt.label}
                  </button>
                ))}
                <form className="bar" style={{ marginBottom: 0, flex: 1, minWidth: 240 }} onSubmit={(e) => { e.preventDefault(); updateDiscoverFilter({ list: '', q: discQuery }); fetchDiscover({ q: discQuery, list: '' }); }}>
                  <input
                    className="in grow"
                    placeholder='Live search as you type: "Toy Story", "Naruto", "korean thriller 2022+ 8.0+", "tt6751668"...'
                    value={discQuery}
                    onChange={(e) => setDiscQuery(e.target.value)}
                  />
                  <button className="btn" type="submit"><Sparkles size={13} /> Search</button>
                  {discQuery && (
                    <button className="btn o" type="button" onClick={() => { updateDiscoverFilter({ q: '', list: 'trending-movies' }); }}><X size={13} /></button>
                  )}
                </form>
              </div>

              {/* Faceted Filter Bar + Global Curated Lists Selector */}
              <div className="facet-bar">
                <select
                  className="sel"
                  value={discList}
                  onChange={(e) => updateDiscoverFilter({ list: e.target.value, q: '', type: 'all', country: '', genre: '', decade: '', minRating: '' })}
                  title="FlickLedger Global Curated Lists"
                >
                  <option value="">— Custom Filter Mode —</option>
                  {Object.keys(listsByCat).length > 0 ? (
                    Object.entries(listsByCat).map(([cat, items]) => (
                      <optgroup key={cat} label={cat}>
                        {items.map((l) => <option key={l.slug} value={l.slug}>{l.title}</option>)}
                      </optgroup>
                    ))
                  ) : (
                    QUICK_LISTS.map((l) => <option key={l.slug} value={l.slug}>{l.label}</option>)
                  )}
                </select>

                <select className="sel" value={discCountry} onChange={(e) => updateDiscoverFilter({ country: e.target.value, list: '', q: '' })} title="Origin Country">
                  {COUNTRIES.map((c) => <option key={c.code} value={c.code}>{c.label}</option>)}
                </select>

                <select className="sel" value={discGenre} onChange={(e) => updateDiscoverFilter({ genre: e.target.value, list: '', q: '' })} title="Genre">
                  {GENRES.map((g) => <option key={g} value={g}>{g || 'All Genres'}</option>)}
                </select>

                <select className="sel" value={discDecade} onChange={(e) => updateDiscoverFilter({ decade: e.target.value, list: '', q: '' })} title="Year / Decade">
                  <option value="">Any Year</option>
                  <option value="2026">2026</option>
                  <option value="2025">2025</option>
                  <option value="2020">2020s</option>
                  <option value="2010">2010s</option>
                  <option value="2000">2000s</option>
                  <option value="1990">1990s</option>
                </select>

                <select className="sel" value={discMinRating} onChange={(e) => updateDiscoverFilter({ minRating: e.target.value, list: '', q: '' })} title="Minimum Rating">
                  <option value="">Any Rating</option>
                  <option value="8">8.0+ Only</option>
                  <option value="7.5">7.5+ Only</option>
                  <option value="7">7.0+ Only</option>
                </select>

                <select className="sel" value={discSort} onChange={(e) => updateDiscoverFilter({ sort: e.target.value, list: '', q: '' })} title="Sort Order">
                  <option value="popular">Sort: Popular</option>
                  <option value="rating">Sort: Top Rated</option>
                  <option value="newest">Sort: Newest</option>
                </select>
              </div>

              {/* Quick Global List Pills */}
              <div className="bar">
                {QUICK_LISTS.map((f) => (
                  <button
                    key={f.slug}
                    type="button"
                    className={`chip ${discList === f.slug && !discQuery ? 'on' : ''}`}
                    onClick={() => updateDiscoverFilter({ list: f.slug, q: '', type: 'all', country: '', genre: '', decade: '', minRating: '' })}
                  >
                    {f.label}
                  </button>
                ))}
              </div>

              {discIntent && discIntent.mode !== 'search' && (
                <div className="bar">
                  <span className="tag acc">Smart Mode: {discIntent.mode.toUpperCase()}</span>
                  {discIntent.imdbId && <span className="tag">IMDb: {discIntent.imdbId}</span>}
                  {discIntent.filters?.type && discIntent.filters.type !== 'all' && <span className="tag">Type: {discIntent.filters.type}</span>}
                  {discIntent.filters?.country && <span className="tag">Country: {discIntent.filters.country}</span>}
                  {discIntent.filters?.genre && <span className="tag">Genre: {discIntent.filters.genre}</span>}
                  {discIntent.filters?.yearFrom && <span className="tag">Year: {discIntent.filters.yearFrom}+</span>}
                  {discIntent.filters?.minRating && <span className="tag">Rating: {discIntent.filters.minRating}+</span>}
                </div>
              )}

              {discLoading ? (
                <div className="card">
                  <div className="card-body">
                    <div className="mmeta">Loading live catalog from FlickLedger Open API...</div>
                    <div className="prog indet" style={{ marginTop: 8 }}><i /></div>
                  </div>
                </div>
              ) : (
                <div className="mgrid">
                  {discItems.map((item) => {
                    const exists = libMap.has(`${item.mediaType}:${item.tmdbId}`);
                    return (
                      <article key={`${item.mediaType}-${item.tmdbId}`} className="mcard">
                        <div className="mposter">
                          {item.posterUrl ? <img src={item.posterUrl} alt={item.title} loading="lazy" /> : <div className="mposter-empty">{item.title}</div>}
                          <span className="mbadge-l">{item.mediaType}</span>
                          {item.rating > 0 && <span className="mbadge-r">★ {Number(item.rating).toFixed(1)}</span>}
                        </div>
                        <div className="mbody">
                          <div className="mtitle">{item.title}</div>
                          <div className="mmeta">
                            {item.year || '—'}
                            {item.originCountries?.[0] ? ` · ${item.originCountries[0]}` : ''}
                            {item.genres?.[0] ? ` · ${item.genres[0]}` : ''}
                          </div>
                          <div className="mact">
                            {exists ? (
                              <button className="btn o xs" type="button" disabled><Check size={12} /> In Library</button>
                            ) : (
                              <>
                                {isAdmin && <button className="btn xs" type="button" onClick={() => openSmartAdd(item, 'add')}><Plus size={12} /> Add</button>}
                                <button className={`btn ${isAdmin ? 'o' : 'acc'} xs`} type="button" onClick={() => openSmartAdd(item, 'request')} title="Request this title"><Bookmark size={12} />{!isAdmin ? ' Request' : ''}</button>
                              </>
                            )}
                          </div>
                        </div>
                      </article>
                    );
                  })}
                  {discItems.length === 0 && <div className="card" style={{ gridColumn: '1 / -1' }}><div className="empty">No titles matched your filter. Try broadening the rating or country filter.</div></div>}
                </div>
              )}
            </>
          )}

          {/* 03 SHELF-ROUTED LIBRARY */}
          {tab === 'library' && (
            <>
              <div className="bar">
                <button
                  type="button"
                  className={`chip ${libShelf === 'all' ? 'on' : ''}`}
                  onClick={() => { setLibShelf('all'); navigate('library', { params: {} }); }}
                >
                  All ({library.length})
                </button>
                {shelves.map((sh) => {
                  const cnt = library.filter((x) => x.shelfSlug === sh.slug || (!x.shelfSlug && sh.slug === (x.mediaType === 'tv' ? 'tv' : 'movies'))).length;
                  return (
                    <button
                      key={sh.slug}
                      type="button"
                      className={`chip ${libShelf === sh.slug ? 'on' : ''}`}
                      onClick={() => { setLibShelf(sh.slug); navigate('library', { params: { shelf: sh.slug } }); }}
                    >
                      <Layers size={12} /> {sh.name} ({cnt})
                    </button>
                  );
                })}
                <button className="btn o xs" type="button" onClick={() => navigate('settings', { sub: 'shelves' })}><Plus size={12} /> New Shelf</button>
                <input
                  className="in"
                  style={{ marginLeft: 'auto', minWidth: 200 }}
                  placeholder="Filter library titles..."
                  value={libFilter}
                  onChange={(e) => setLibFilter(e.target.value)}
                />
              </div>

              <div className="card">
                <div className="exh-h">
                  <span>MONITORED COLLECTION · {libShelf.toUpperCase()}</span>
                  <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                    <span>{filteredLib.length} TITLES</span>
                    {filteredLib.length > 0 && (
                      <button className="btn bad xs" type="button" onClick={async () => {
                        const label = libShelf === 'all' ? 'all library items' : `all items in "${libShelf}"`;
                        const ok = await askConfirm({
                          tone: 'danger',
                          title: libShelf === 'all' ? 'Clear Entire Library DB?' : `Clear "${libShelf}" Shelf?`,
                          message: `Remove ${label} (${filteredLib.length} titles) from FlickArr's database?`,
                          detail: 'Safe: Video files on disk, Settings, Quality Profiles, and Shelves are NOT deleted.',
                          confirmText: libShelf === 'all' ? 'Clear All Titles' : `Clear ${libShelf}`,
                        });
                        if (!ok) return;
                        setBusy(`Clearing ${label}...`);
                        try {
                          const d = await apiFetch('/api/library/clear', { method: 'POST', body: JSON.stringify({ shelf: libShelf }) });
                          flash(`Removed ${d.removed} tracked titles from DB`);
                          loadCore();
                        } finally { setBusy(''); }
                      }}><Trash2 size={11} /> Clear {libShelf === 'all' ? 'All' : libShelf}</button>
                    )}
                  </div>
                </div>
                {filteredLib.length === 0 ? (
                  <div className="empty">No titles in this shelf yet. Add titles from Discover or import your existing Radarr/Sonarr library.</div>
                ) : (
                  <div className="table-wrap">
                    <table className="tbl">
                      <thead>
                        <tr><th>Title</th><th>Shelf</th><th>Profile &amp; Cap</th><th>Status</th><th style={{ textAlign: 'right' }}>Actions</th></tr>
                      </thead>
                      <tbody>
                        {filteredLib.map((it) => (
                          <tr key={it.id}>
                            <td>
                              <div className="row-title">
                                {it.posterUrl && <img className="thumb" src={it.posterUrl} alt="" />}
                                <div>
                                  <div className="list-title">{it.title}</div>
                                  <div className="list-sub">{it.year || '—'} · {it.mediaType.toUpperCase()}{it.rating > 0 ? ` · ★ ${Number(it.rating).toFixed(1)}` : ''}{it.rootFolder ? ` · ${it.rootFolder}` : ''}</div>
                                </div>
                              </div>
                            </td>
                            <td><span className="tag acc">{it.shelfSlug || it.mediaType}</span></td>
                            <td>
                              <span className="tag">{it.qualityProfile}</span>
                              {it.maxSizeGb > 0 && <span className="tag warn" style={{ marginLeft: 4 }}>≤{it.maxSizeGb}GB</span>}
                            </td>
                            <td><span className={`tag ${it.status === 'available' ? 'ok' : 'warn'}`}>{it.status}</span></td>
                            <td style={{ textAlign: 'right', whiteSpace: 'nowrap' }}>
                              <button className="btn o xs" type="button" onClick={() => openReleaseSearch(it)}><Search size={12} /> Releases</button>{' '}
                              <button className="btn o xs" type="button" onClick={() => openSubSearch(it)} title="Hunt & Clean Subtitles"><Subtitles size={12} /> Subs</button>{' '}
                              {cloudTargets.length > 0 && it.filePath && (
                                <><button className="btn o xs" type="button" onClick={() => offloadItemToCloud(it)} title={`Upload to ${cloudTargets[0].name}`}><Cloud size={12} /> Cloud</button>{' '}</>
                              )}
                              <button className="btn bad xs" type="button" onClick={async () => {
                                await apiFetch(`/api/library/${it.id}`, { method: 'DELETE' });
                                flash(`Removed "${it.title}"`);
                                loadCore();
                              }}><Trash2 size={12} /></button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </>
          )}

          {/* 04 REQUESTS */}
          {tab === 'requests' && (
            <div className="card">
              <div className="exh-h">
                <span>BUILT-IN COMMUNITY REQUEST PORTAL</span>
                <span>{requests.length} TOTAL</span>
              </div>
              {requests.length === 0 ? (
                <div className="empty">No requests yet. Click the bookmark icon on any Discover card to submit a request.</div>
              ) : (
                <ul className="list">
                  {requests.map((r) => (
                    <li key={r.id}>
                      <div className="row-title">
                        {r.posterUrl && <img className="thumb" src={r.posterUrl} alt="" />}
                        <div>
                          <div className="list-title">{r.title} {r.year ? `(${r.year})` : ''}</div>
                          <div className="list-sub">By {r.requestedBy} · {r.shelfSlug || r.mediaType} · {r.qualityProfile} · {timeAgo(r.createdAt)}</div>
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                        <span className={`tag ${r.status === 'approved' ? 'ok' : r.status === 'declined' ? 'bad' : 'warn'}`}>{r.status}</span>
                        {isAdmin && r.status === 'pending' && (
                          <>
                            <button className="btn acc xs" type="button" onClick={async () => {
                              await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'approve' }) });
                              flash(`Approved "${r.title}"`);
                              loadCore();
                            }}><Check size={12} /> Approve</button>
                            <button className="btn bad xs" type="button" onClick={async () => {
                              await apiFetch(`/api/requests/${r.id}`, { method: 'POST', body: JSON.stringify({ action: 'decline' }) });
                              loadCore();
                            }}><X size={12} /></button>
                          </>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {/* 05 QUEUE & ACTIVITY */}
          {tab === 'queue' && (
            <div className="grid-2">
              <div className="card">
                <div className="exh-h">
                  <span>LIVE DOWNLOAD QUEUE</span>
                  <span>{(dash?.queue || []).length} ACTIVE</span>
                </div>
                {(dash?.queue || []).length === 0 ? (
                  <div className="empty">Queue idle. Connect qBittorrent or SABnzbd in Settings → Integrations.</div>
                ) : (
                  <ul className="list">
                    {(dash?.queue || []).map((q) => (
                      <li key={q.id} style={{ display: 'block' }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8 }}>
                          <strong style={{ fontSize: 13.5 }}>{q.name}</strong>
                          <span className="tag acc">{q.progress.toFixed(1)}%</span>
                        </div>
                        <div className="list-sub">{q.clientName} · {q.state} · {fmtBytes(q.sizeBytes)} · {fmtBytes(q.speedBps)}/s</div>
                        <div className="prog"><i style={{ width: `${Math.min(100, q.progress)}%` }} /></div>
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div className="card">
                <div className="exh-h"><span>REAL-TIME EVENT LOG</span><span>SSE STREAM</span></div>
                <ul className="list">
                  {(dash?.activity || []).map((a) => (
                    <li key={a.id}>
                      <div className="list-main">
                        <div className="list-title">{a.title}</div>
                        <div className="list-sub">{a.detail}</div>
                      </div>
                      <span className="mmeta">{timeAgo(a.createdAt)}</span>
                    </li>
                  ))}
                  {(dash?.activity || []).length === 0 && <div className="empty">No events recorded yet.</div>}
                </ul>
              </div>
            </div>
          )}

          {/* 06 GLOBAL OPEN LISTS */}
          {tab === 'lists' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
              <div className="card">
                <div className="exh-h">
                  <span>SUBSCRIBED LISTS (AUTO-MONITORING)</span>
                  <span>{lists.length} CONFIGURED</span>
                </div>
                <form className="form-stack" onSubmit={async (e) => {
                  e.preventDefault();
                  await apiFetch('/api/lists', { method: 'POST', body: JSON.stringify(newList) });
                  setNewList({ name: '', url: '', qualityProfile: 'balanced-1080p' });
                  flash('List subscription added');
                  loadSettings();
                }}>
                  <div className="form-row">
                    <input className="in" placeholder="List Name (e.g. IMDb Top 150 Movies)" value={newList.name} onChange={(e) => setNewList({ ...newList, name: e.target.value })} required />
                    <input className="in mono" placeholder="https://flickledger.com/api/lists/imdb-top-150-movies.json?format=full" value={newList.url} onChange={(e) => setNewList({ ...newList, url: e.target.value })} required />
                    <select className="sel" value={newList.qualityProfile} onChange={(e) => setNewList({ ...newList, qualityProfile: e.target.value })}>
                      {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                    </select>
                    <button className="btn" type="submit"><Plus size={13} /> Add List</button>
                  </div>
                </form>
                <ul className="list">
                  {lists.map((l) => (
                    <li key={l.id}>
                      <div className="list-main">
                        <div className="list-title">{l.name} <span className="tag" style={{ marginLeft: 6 }}>{l.qualityProfile}</span></div>
                        <div className="list-sub">{l.url} {l.lastSyncedAt ? `· Synced ${timeAgo(l.lastSyncedAt)} (${l.itemCount} items)` : '· Not synced yet'}</div>
                      </div>
                      <div style={{ display: 'flex', gap: 6 }}>
                        <button className="btn o xs" type="button" onClick={async () => {
                          setBusy(`Syncing "${l.name}"...`);
                          try {
                            const d = await apiFetch(`/api/lists/${l.id}/sync`, { method: 'POST' });
                            flash(`Synced ${d.added} titles from "${l.name}"`);
                            reloadAll();
                          } finally { setBusy(''); }
                        }}><RefreshCw size={12} /> Sync Now</button>
                        <button className="btn bad xs" type="button" onClick={async () => {
                          await apiFetch(`/api/lists/${l.id}`, { method: 'DELETE' });
                          loadSettings();
                        }}><Trash2 size={12} /></button>
                      </div>
                    </li>
                  ))}
                </ul>
              </div>

              {openLists.length > 0 && (
                <div className="card">
                  <div className="exh-h">
                    <span>FLICKLEDGER GLOBAL OPEN LIST CATALOG ({openLists.length} LIVE LISTS)</span>
                    <span>1-CLICK SUBSCRIBE</span>
                  </div>
                  <div className="card-body">
                    {Object.entries(listsByCat).map(([cat, items]) => (
                      <div key={cat} style={{ marginBottom: 14 }}>
                        <div className="kick" style={{ marginBottom: 8 }}>{cat}</div>
                        <div className="bar" style={{ marginBottom: 0 }}>
                          {items.map((ol) => {
                            const subbed = lists.some((s) => s.url.includes(`/api/lists/${ol.slug}.json`));
                            return (
                              <button
                                key={ol.slug}
                                type="button"
                                className="btn o xs"
                                disabled={subbed}
                                title={ol.description}
                                onClick={async () => {
                                  await apiFetch('/api/lists', {
                                    method: 'POST',
                                    body: JSON.stringify({
                                      name: `FlickLedger · ${ol.title}`,
                                      provider: 'flickledger',
                                      url: ol.jsonUrl,
                                      mediaType: ol.mediaType,
                                      qualityProfile: ol.slug.includes('anime') ? 'anime-dual-audio' : 'balanced-1080p',
                                    }),
                                  });
                                  flash(`Subscribed to "${ol.title}"`);
                                  loadSettings();
                                }}
                              >
                                {subbed ? <Check size={12} /> : <Plus size={12} />} {ol.title}
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}

          {/* 07 SETTINGS CONSOLE */}
          {tab === 'settings' && isAdmin && (
            <SettingsView
              subtab={settingsSub}
              setSubtab={(sub) => navigate('settings', { sub })}
              dash={dash}
              profiles={profiles}
              shelves={shelves}
              indexers={indexers}
              clients={clients}
              roots={roots}
              servers={servers}
              reloadAll={reloadAll}
              flash={flash}
              setBusy={setBusy}
              askConfirm={askConfirm}
              jobProg={jobProg}
              currentUser={authState.user}
              authDisabled={authState.authDisabled}
              onAuthRefresh={checkAuth}
            />
          )}
        </div>
      </main>

      <footer className="app-ftr">
        <div className="w">
          <span>FlickArr v{dash?.version || '0.2.0'} · MIT Open Source · Go 1.24 + SQLite WAL</span>
          <div style={{ display: 'flex', gap: 14, flexWrap: 'wrap' }}>
            <a href="https://flickarr.com/" target="_blank" rel="noopener">flickarr.com</a>
            <a href="https://github.com/akeness/flickarr" target="_blank" rel="noopener">GitHub</a>
            <a href="https://buymeacoffee.com/markgagalac" target="_blank" rel="noopener">Buy Me a Coffee</a>
            <a href="https://flickledger.com/" target="_blank" rel="noopener">FlickLedger</a>
            <a href="https://markgagalac.com/" target="_blank" rel="noopener">Mark Gagalac</a>
          </div>
        </div>
      </footer>

      {/* GLOBAL SMART SEARCH MODAL (Ctrl+K) */}
      {cmdOpen && (
        <div className="modal-bg" onClick={() => setCmdOpen(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="exh-h">
              <span>SMART SEARCH · LIBRARY + FLICKLEDGER + IMDB / TMDB + FILTERS</span>
              <button className="btn o xs" type="button" onClick={() => setCmdOpen(false)}><X size={13} /></button>
            </div>
            <div className="card-body">
              <form className="bar" onSubmit={runCmdSearch}>
                <input
                  ref={cmdInputRef}
                  className="in grow"
                  placeholder='Try "korean thriller 2022+ 8.0+", "anime 2024", "tt6751668", or any movie/show...'
                  value={cmdQuery}
                  onChange={(e) => setCmdQuery(e.target.value)}
                />
                <button className="btn acc" type="submit" disabled={cmdBusy}><Sparkles size={13} /> {cmdBusy ? 'Searching...' : 'Go'}</button>
              </form>
              <div className="bar" style={{ marginBottom: 12 }}>
                {['korean thriller 2020+ 7.5+', 'anime 2024', 'french drama 8.0+', 'tt6751668'].map((ex) => (
                  <button key={ex} type="button" className="chip" onClick={() => { setCmdQuery(ex); apiFetch(`/api/smart-search?q=${encodeURIComponent(ex)}`).then(setCmdRes); }}>
                    {ex}
                  </button>
                ))}
              </div>

              {cmdRes && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                  {cmdRes.library?.length > 0 && (
                    <div>
                      <div className="kick" style={{ marginBottom: 6 }}>In Your Library ({cmdRes.library.length})</div>
                      <ul className="list" style={{ border: '1px solid var(--line)', borderRadius: 'var(--r)' }}>
                        {cmdRes.library.map((it) => (
                          <li key={it.id}>
                            <div className="list-main">
                              <div className="list-title">{it.title} ({it.year || '—'}) <span className="tag acc">{it.shelfSlug || it.mediaType}</span></div>
                              <div className="list-sub">{it.status} · {it.qualityProfile}</div>
                            </div>
                            <button className="btn o xs" type="button" onClick={() => { setCmdOpen(false); openReleaseSearch(it); }}>Releases</button>
                          </li>
                        ))}
                      </ul>
                    </div>
                  )}

                  <div>
                    <div className="kick" style={{ marginBottom: 6 }}>Catalog Matches ({(cmdRes.items || []).length})</div>
                    <ul className="list" style={{ border: '1px solid var(--line)', borderRadius: 'var(--r)' }}>
                      {(cmdRes.items || []).slice(0, 10).map((it) => (
                        <li key={`${it.mediaType}-${it.tmdbId}`}>
                          <div className="row-title">
                            {it.posterUrl && <img className="thumb" src={it.posterUrl} alt="" />}
                            <div>
                              <div className="list-title">{it.title} {it.year ? `(${it.year})` : ''}</div>
                              <div className="list-sub">{it.mediaType.toUpperCase()}{it.rating > 0 ? ` · ★ ${Number(it.rating).toFixed(1)}` : ''}{it.originCountries?.[0] ? ` · ${it.originCountries[0]}` : ''}</div>
                            </div>
                          </div>
                          <div style={{ display: 'flex', gap: 5 }}>
                            {isAdmin && <button className="btn xs" type="button" onClick={() => { setCmdOpen(false); openSmartAdd(it, 'add'); }}><Plus size={12} /> Add</button>}
                            <button className={`btn ${isAdmin ? 'o' : 'acc'} xs`} type="button" onClick={() => { setCmdOpen(false); openSmartAdd(it, 'request'); }}><Bookmark size={12} />{!isAdmin ? ' Request' : ''}</button>
                          </div>
                        </li>
                      ))}
                      {(cmdRes.items || []).length === 0 && <div className="empty">No catalog matches found.</div>}
                    </ul>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* SMART ADD / REQUEST MODAL (Auto-Matched Shelf + Profile + Max Size Override) */}
      {addModal && (
        <div className="modal-bg" onClick={() => setAddModal(null)}>
          <div className="modal" style={{ width: 'min(520px, 100%)' }} onClick={(e) => e.stopPropagation()}>
            <div className="exh-h">
              <span>{addModal.mode === 'request' ? 'SUBMIT MEDIA REQUEST' : 'ADD TO SHELF-ROUTED LIBRARY'}</span>
              <button className="btn o xs" type="button" onClick={() => setAddModal(null)}><X size={13} /></button>
            </div>
            <form className="card-body" onSubmit={confirmSmartAdd} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="row-title">
                {addModal.item.posterUrl && <img className="thumb" style={{ width: 48, height: 72 }} src={addModal.item.posterUrl} alt="" />}
                <div>
                  <div className="list-title" style={{ fontSize: 16 }}>{addModal.item.title} {addModal.item.year ? `(${addModal.item.year})` : ''}</div>
                  <div className="list-sub">
                    {addModal.item.mediaType.toUpperCase()}
                    {addModal.item.originCountries?.length ? ` · ${addModal.item.originCountries.join(', ')}` : ''}
                    {addModal.item.genres?.length ? ` · ${addModal.item.genres.slice(0, 3).join(', ')}` : ''}
                  </div>
                </div>
              </div>

              <div className="field">
                <label>Target Shelf (Auto-Detected)</label>
                <select className="sel" value={addModal.shelfSlug} onChange={(e) => {
                  const sh = shelves.find((s) => s.slug === e.target.value);
                  const prof = profiles.find((p) => p.slug === (sh?.qualityProfile || addModal.qualityProfile));
                  setAddModal({
                    ...addModal,
                    shelfSlug: e.target.value,
                    qualityProfile: sh?.qualityProfile || addModal.qualityProfile,
                    maxSizeGb: prof?.maxSizeGb ? String(prof.maxSizeGb) : addModal.maxSizeGb,
                  });
                }}>
                  {shelves.map((sh) => <option key={sh.slug} value={sh.slug}>{sh.name} ({sh.rootPath})</option>)}
                </select>
              </div>

              <div className="form-row">
                <div className="field">
                  <label>Quality Profile</label>
                  <select className="sel" value={addModal.qualityProfile} onChange={(e) => {
                    const prof = profiles.find((p) => p.slug === e.target.value);
                    setAddModal({ ...addModal, qualityProfile: e.target.value, maxSizeGb: prof?.maxSizeGb ? String(prof.maxSizeGb) : '' });
                  }}>
                    {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                  </select>
                </div>
                {addModal.mode === 'add' && (
                  <div className="field">
                    <label>Max File Size Override (GB)</label>
                    <input className="in mono" type="number" step="0.5" min="0" value={addModal.maxSizeGb} onChange={(e) => setAddModal({ ...addModal, maxSizeGb: e.target.value })} placeholder="Profile default" />
                  </div>
                )}
              </div>

              <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                <button className="btn o" type="button" onClick={() => setAddModal(null)}>Cancel</button>
                <button className="btn acc" type="submit">
                  {addModal.mode === 'request' ? <><Bookmark size={13} /> Submit Request</> : <><Plus size={13} /> Add &amp; Monitor</>}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* RELEASE SEARCH MODAL */}
      {releaseModal && (
        <div className="modal-bg" onClick={() => setReleaseModal(null)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="exh-h">
              <span>RELEASES · {releaseModal.item.title} ({releaseModal.item.qualityProfile})</span>
              <button className="btn o xs" type="button" onClick={() => setReleaseModal(null)}><X size={13} /></button>
            </div>
            <div className="card-body">
              {releaseModal.loading ? (
                <div>
                  <div className="mmeta">Querying Torznab / Prowlarr indexers and scoring candidates...</div>
                  <div className="prog indet" style={{ marginTop: 8 }}><i /></div>
                </div>
              ) : releaseModal.indexerCount === 0 ? (
                <div className="empty">
                  No indexers configured yet. Add a Torznab / Prowlarr indexer in{' '}
                  <button className="btn o xs" type="button" onClick={() => { setReleaseModal(null); navigate('settings', { sub: 'integrations' }); }}>Settings → Integrations</button>.
                </div>
              ) : releaseModal.results.length === 0 ? (
                <div className="empty">No matching releases returned by your indexers.</div>
              ) : (
                <ul className="list">
                  {releaseModal.results.map((r, i) => (
                    <li key={i}>
                      <div className="list-main">
                        <div className="list-title" style={{ fontSize: 13 }}>{r.title}</div>
                        <div className="list-sub">{r.indexerName} · {fmtBytes(r.sizeBytes)} · {r.seeders} seeders</div>
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, marginTop: 6 }}>
                          <span className={`tag ${r.score.rejected ? 'bad' : 'ok'}`}>{r.score.rejected ? 'REJECTED' : `SCORE ${r.score.score}`}</span>
                          {(r.score.reasons || []).map((rs, j) => (
                            <span key={j} className={`tag ${rs.points >= 0 ? 'ok' : 'bad'}`}>{rs.points >= 0 ? `+${rs.points}` : rs.points} {rs.rule}</span>
                          ))}
                        </div>
                      </div>
                      <button className={`btn xs ${r.score.rejected ? 'o' : 'acc'}`} type="button" onClick={() => grabRelease(r, releaseModal.item.shelfSlug)}>
                        <Download size={12} /> {r.score.rejected ? 'Override' : 'Grab'}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        </div>
      )}

      {/* SUBTITLE HUNTER MODAL */}
      {subModal && (
        <div className="modal-bg" onClick={() => setSubModal(null)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="exh-h">
              <span>SUBTITLES · {subModal.item.title}</span>
              <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                <select className="sel" style={{ minHeight: 28, padding: '2px 8px', fontSize: 12 }} value={subModal.lang} onChange={(e) => openSubSearch(subModal.item, e.target.value)}>
                  <option value="en">English (en)</option>
                  <option value="es">Spanish (es)</option>
                  <option value="fr">French (fr)</option>
                  <option value="de">German (de)</option>
                  <option value="ja">Japanese (ja)</option>
                  <option value="ko">Korean (ko)</option>
                  <option value="tl">Filipino (tl)</option>
                  <option value="zh">Chinese (zh)</option>
                </select>
                <button className="btn o xs" type="button" onClick={() => setSubModal(null)}><X size={13} /></button>
              </div>
            </div>
            <div className="card-body">
              {subModal.loading ? (
                <div>
                  <div className="mmeta">Computing moviehash &amp; searching subtitle providers...</div>
                  <div className="prog indet" style={{ marginTop: 8 }}><i /></div>
                </div>
              ) : !subModal.providersReady ? (
                <div className="empty">
                  Add a free OpenSubtitles or SubDL API key in{' '}
                  <button className="btn o xs" type="button" onClick={() => { setSubModal(null); navigate('settings', { sub: 'subtitles' }); }}>Settings → Subtitles &amp; Cleaner</button>.
                </div>
              ) : subModal.results.length === 0 ? (
                <div className="empty">
                  No matching {subModal.lang.toUpperCase()} subtitles returned.
                  {subModal.notes?.length > 0 && <div className="mmeta" style={{ marginTop: 6 }}>{subModal.notes.join(' · ')}</div>}
                </div>
              ) : (
                <ul className="list">
                  {subModal.results.slice(0, 15).map((c, i) => (
                    <li key={i}>
                      <div className="list-main">
                        <div className="list-title" style={{ fontSize: 13 }}>{c.releaseName}</div>
                        <div className="list-sub" style={{ display: 'flex', gap: 5, flexWrap: 'wrap', marginTop: 4 }}>
                          <span className="tag acc">{c.provider}</span>
                          <span className="tag">{c.language}</span>
                          {c.hashMatch && <span className="tag ok">EXACT HASH MATCH</span>}
                          {c.forced && <span className="tag warn">FORCED</span>}
                          {c.hearingImpaired && <span className="tag">HI/SDH</span>}
                          <span className="tag">Score {c.score}</span>
                        </div>
                      </div>
                      <button className="btn acc xs" type="button" onClick={() => downloadSub(c)}>
                        <Download size={12} /> Download &amp; Clean
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        </div>
      )}

      {/* MODERN CONFIRMATION DIALOG (replaces native browser confirm) */}
      {confirmModal && (
        <div className="modal-bg" style={{ zIndex: 85 }} onClick={() => resolveConfirm(false)}>
          <div className="modal confirm-modal" role="alertdialog" aria-modal="true" aria-labelledby="cfmTitle" onClick={(e) => e.stopPropagation()}>
            <div className="confirm-body">
              <div className="confirm-head">
                <div className={`confirm-ic ${confirmModal.tone}`}>
                  {confirmModal.tone === 'danger' ? <Trash2 size={19} /> : confirmModal.tone === 'warn' ? <AlertTriangle size={19} /> : <Zap size={19} />}
                </div>
                <div style={{ minWidth: 0, flex: 1 }}>
                  <h3 id="cfmTitle" className="confirm-title">{confirmModal.title}</h3>
                  <p className="confirm-msg">{confirmModal.message}</p>
                </div>
                <button className="toast-x" type="button" aria-label="Close" onClick={() => resolveConfirm(false)}><X size={15} /></button>
              </div>
              {confirmModal.detail && (
                <div className="confirm-safe">
                  <Shield size={14} style={{ flex: 'none', marginTop: 1, color: 'var(--ok)' }} />
                  <span>{confirmModal.detail}</span>
                </div>
              )}
            </div>
            <div className="confirm-foot">
              <button className="btn o" type="button" onClick={() => resolveConfirm(false)}>{confirmModal.cancelText}</button>
              <button
                className={`btn ${confirmModal.tone === 'danger' ? 'bad solid' : confirmModal.tone === 'warn' ? 'warn solid' : 'acc'}`}
                type="button"
                autoFocus
                onClick={() => resolveConfirm(true)}
              >
                {confirmModal.confirmText}
              </button>
            </div>
          </div>
        </div>
      )}

      {(busy || jobProg) && (
        <div className="busy-pill" role="status">
          <div className="busy-row">
            <span className="busy-lbl">
              <span className="busy-dot" />
              <span>{jobProg?.label || busy}</span>
            </span>
            {jobProg && jobProg.total > 0 && (
              <span className="busy-eta">
                {jobProg.percent}%{fmtEta(jobProg.etaSeconds) ? ` · ${fmtEta(jobProg.etaSeconds)}` : ''}
              </span>
            )}
          </div>
          {jobProg && jobProg.total > 0 ? (
            <>
              <div className="prog" style={{ marginTop: 0 }}>
                <i style={{ width: `${jobProg.percent}%` }} />
              </div>
              <div className="busy-row" style={{ gap: 8 }}>
                <span className="busy-sub">{jobProg.detail || 'Processing...'}</span>
                <span className="busy-sub" style={{ flex: 'none' }}>{jobProg.done} / {jobProg.total}</span>
              </div>
            </>
          ) : (
            <div className="prog indet" style={{ marginTop: 0 }}><i /></div>
          )}
        </div>
      )}
      {toast && (
        <div className="toast" role="status">
          <Check size={15} style={{ color: 'var(--acc)', flex: 'none' }} />
          <span>{toast}</span>
          <button className="toast-x" type="button" aria-label="Dismiss" onClick={() => setToast('')}><X size={14} /></button>
        </div>
      )}
    </>
  );
}
