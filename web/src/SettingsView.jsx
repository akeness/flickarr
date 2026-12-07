import React, { useEffect, useState } from 'react';
import {
  ArrowRightLeft, Check, Copy, Cpu, Download, Folder, HardDrive, History, Layers,
  Lock, Plus, Radar, RefreshCw, RotateCcw, Save, Server, Shield, Sliders, Sparkles,
  Subtitles, Trash2, Zap,
} from 'lucide-react';
import { apiFetch, fmtBytes, timeAgo } from './api.js';
import StoragePanel from './StoragePanel.jsx';
import SecurityPanel from './SecurityPanel.jsx';

const NO_AUTOFILL = {
  autoComplete: 'off',
  'data-lpignore': 'true',
  'data-1p-ignore': 'true',
  'data-bwignore': 'true',
  'data-form-type': 'other',
  spellCheck: false,
};

const SUB_LANGUAGES = [
  { code: 'en', name: 'English' },
  { code: 'es', name: 'Spanish' },
  { code: 'fr', name: 'French' },
  { code: 'de', name: 'German' },
  { code: 'ja', name: 'Japanese' },
  { code: 'ko', name: 'Korean' },
  { code: 'zh', name: 'Chinese' },
  { code: 'pt', name: 'Portuguese' },
  { code: 'it', name: 'Italian' },
  { code: 'tl', name: 'Filipino / Tagalog' },
  { code: 'id', name: 'Indonesian' },
  { code: 'ar', name: 'Arabic' },
  { code: 'hi', name: 'Hindi' },
  { code: 'ru', name: 'Russian' },
  { code: 'nl', name: 'Dutch' },
  { code: 'sv', name: 'Swedish' },
];

const SAMPLE_DIRTY_SRT = `1
00:00:01,000 --> 00:00:04,000
Advertise your product or brand here
contact www.OpenSubtitles.org today

2
00:00:05,000 --> 00:00:07,500
[door slams]
JOHN: We need to leave now.

3
00:00:08,000 --> 00:00:10,000
♪ dramatic music playing ♪

4
00:00:11,000 --> 00:00:13,500
Everything is ready.

5
00:00:14,000 --> 00:00:17,000
Synced and corrected by SceneGroup - Downloaded from YTS.mx
`;

const SHELF_TEMPLATES = [
  { slug: 'animated-movies', name: 'Animated Films (Pixar/Disney)', mediaType: 'movie', originCountries: '', originalLanguage: '', genres: 'Animation', rootPath: '/media/animated-movies', qualityProfile: 'balanced-1080p', downloadCategory: 'flickarr-animated', priority: 18 },
  { slug: 'korean-movies', name: 'Korean Cinema', mediaType: 'movie', originCountries: 'KR', originalLanguage: 'ko', genres: '', rootPath: '/media/korean-movies', qualityProfile: 'balanced-1080p', downloadCategory: 'flickarr-kr-movies', priority: 20 },
  { slug: 'kdrama', name: 'K-Drama', mediaType: 'tv', originCountries: 'KR', originalLanguage: 'ko', genres: '', rootPath: '/media/kdrama', qualityProfile: 'compact-hevc-av1', downloadCategory: 'flickarr-kdrama', priority: 22 },
  { slug: '4k-showcase', name: '4K Showcase', mediaType: 'movie', originCountries: '', originalLanguage: '', genres: 'Sci-Fi,Action', rootPath: '/media/movies-4k', qualityProfile: '4k-hdr-dv', downloadCategory: 'flickarr-4k', priority: 30 },
  { slug: 'kids-family', name: 'Kids & Family', mediaType: 'all', originCountries: '', originalLanguage: '', genres: 'Family,Kids', rootPath: '/media/family', qualityProfile: 'compact-hevc-av1', downloadCategory: 'flickarr-family', priority: 25 },
  { slug: 'documentaries', name: 'Documentaries', mediaType: 'all', originCountries: '', originalLanguage: '', genres: 'Documentary', rootPath: '/media/documentaries', qualityProfile: 'compact-hevc-av1', downloadCategory: 'flickarr-docs', priority: 28 },
  { slug: 'indian-cinema', name: 'Indian / Bollywood', mediaType: 'movie', originCountries: 'IN', originalLanguage: 'hi', genres: '', rootPath: '/media/indian-cinema', qualityProfile: 'balanced-1080p', downloadCategory: 'flickarr-in', priority: 32 },
  { slug: 'european-cinema', name: 'European Cinema', mediaType: 'movie', originCountries: 'FR,DE,ES,IT,SE,DK', originalLanguage: '', genres: '', rootPath: '/media/european', qualityProfile: 'balanced-1080p', downloadCategory: 'flickarr-eu', priority: 34 },
];

const SUBTABS = [
  { id: 'storage', label: 'Storage', Icon: HardDrive },
  { id: 'profiles', label: 'Quality & Size Limits', Icon: Sliders },
  { id: 'rules', label: 'Release Rules', Icon: Shield },
  { id: 'shelves', label: 'Shelves & Routing', Icon: Layers },
  { id: 'subtitles', label: 'Subtitles & Cleaner', Icon: Subtitles },
  { id: 'media', label: 'Media & Naming', Icon: Folder },
  { id: 'integrations', label: 'Integrations & Detect', Icon: Server },
  { id: 'migrate', label: 'Migrate Radarr/Sonarr', Icon: ArrowRightLeft },
  { id: 'security', label: 'Security & Users', Icon: Lock },
  { id: 'system', label: 'System & Updates', Icon: Cpu },
];

function fmtEtaShort(sec) {
  if (sec === undefined || sec === null || sec < 0) return '';
  if (sec === 0) return 'Done';
  if (sec < 60) return `~${sec}s left`;
  return `~${Math.floor(sec / 60)}m ${sec % 60}s left`;
}

export default function SettingsView({
  subtab, setSubtab, dash, profiles, shelves, indexers, clients, roots, servers,
  reloadAll, flash, setBusy, askConfirm, jobProg, currentUser, authDisabled, onAuthRefresh,
}) {
  const activeSub = SUBTABS.some((s) => s.id === subtab) ? subtab : 'storage';

  // Profile editor state
  const [editSlug, setEditSlug] = useState(profiles[0]?.slug || 'balanced-1080p');
  const [profForm, setProfForm] = useState(null);

  // Parser test state
  const [parseInput, setParseInput] = useState('Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.TrueHD.Atmos.HEVC-FraMeSToR.mkv');
  const [parseSizeGb, setParseSizeGb] = useState('14.5');
  const [parseSeeders, setParseSeeders] = useState('25');
  const [parseResult, setParseResult] = useState(null);

  // Release rules state
  const [rules, setRules] = useState(null);
  const [rulesDraft, setRulesDraft] = useState({
    minSeeders: 2,
    blockedKeywords: '',
    requiredKeywords: '',
    preferredGroups: '',
    preferredGroupBonus: 150,
    preferredLanguages: '',
    delayMinutes: 0,
    maxConcurrentDownloads: 3,
  });

  // Naming settings state
  const [naming, setNaming] = useState(null);

  // Shelf form
  const [newShelf, setNewShelf] = useState({
    name: '', mediaType: 'all', originCountries: '', originalLanguage: '',
    genres: '', rootPath: '', qualityProfile: 'balanced-1080p', downloadCategory: '', priority: 35,
  });

  // Integration forms
  const [newIdx, setNewIdx] = useState({ name: '', protocol: 'torznab', url: '', apiKey: '' });
  const [newClient, setNewClient] = useState({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' });
  const [newRoot, setNewRoot] = useState({ mediaType: 'all', path: '/media', hardlink: true });
  const [newServer, setNewServer] = useState({ name: '', kind: 'jellyfin', url: '', apiKey: '' });

  // Auto-detect state
  const [detecting, setDetecting] = useState(false);
  const [detectRes, setDetectRes] = useState(null);

  // Test connection feedback map
  const [testMap, setTestMap] = useState({});

  // Radarr / Sonarr migration state
  const [mig, setMig] = useState({ kind: 'radarr', url: 'http://127.0.0.1:7878', apiKey: '', qualityProfile: 'balanced-1080p', importRoots: true });
  const [migBusy, setMigBusy] = useState(false);
  const [migSummary, setMigSummary] = useState(null);

  // Subtitles settings & live cleaner sandbox
  const [subCfg, setSubCfg] = useState(null);
  const [subCustomText, setSubCustomText] = useState('');
  const [subSample, setSubSample] = useState(SAMPLE_DIRTY_SRT);
  const [subCleanRes, setSubCleanRes] = useState(null);
  const [subBusy, setSubBusy] = useState(false);

  // Updates, rollback & DB backups state
  const [updStatus, setUpdStatus] = useState(null);
  const [updBusy, setUpdBusy] = useState(false);
  const [restartingMsg, setRestartingMsg] = useState('');

  useEffect(() => {
    if (activeSub === 'subtitles' && !subCfg) {
      apiFetch('/api/settings/subtitles').then((d) => {
        if (d.settings) {
          setSubCfg(d.settings);
          setSubCustomText((d.settings.customBlockedPhrases || []).join(', '));
        }
      }).catch(() => {});
    }
  }, [activeSub, subCfg]);

  async function saveSubSettings(e) {
    e?.preventDefault();
    if (!subCfg) return;
    setSubBusy(true);
    setBusy?.('Saving subtitle settings...');
    try {
      const payload = {
        ...subCfg,
        customBlockedPhrases: subCustomText.split(',').map((x) => x.trim()).filter(Boolean),
      };
      const d = await apiFetch('/api/settings/subtitles', { method: 'PUT', body: JSON.stringify(payload) });
      setSubCfg(d.settings);
      flash('Saved subtitle settings');
    } catch (err) { flash(err.message); }
    setSubBusy(false);
    setBusy?.('');
  }

  async function runSubCleanTest() {
    setSubBusy(true);
    try {
      const d = await apiFetch('/api/subtitles/clean', {
        method: 'POST',
        body: JSON.stringify({
          text: subSample,
          removeAds: subCfg?.autoCleanAds ?? true,
          stripHi: subCfg?.stripHi ?? false,
          normalizeUtf8: subCfg?.normalizeUtf8 ?? true,
          customBlockedPhrases: subCustomText.split(',').map((x) => x.trim()).filter(Boolean),
        }),
      });
      setSubCleanRes(d.result);
    } catch (err) { flash(err.message); }
    setSubBusy(false);
  }

  async function runBatchCleanLibrary() {
    if (askConfirm) {
      const ok = await askConfirm({
        tone: 'accent',
        title: 'Clean All Existing Library Subtitles?',
        message: 'Scan all configured Root Folders and scrub promo ads, URLs, and release credits from existing .srt sidecars.',
        detail: subCfg?.pruneExtraLangs
          ? 'Note: "Prune Extra Languages" is ON — unwanted language .srt sidecars will also be removed.'
          : 'Safe: Video files are never modified; only .srt text cues are cleaned and normalized to UTF-8.',
        confirmText: 'Scan & Clean .srt Files',
      });
      if (!ok) return;
    }
    setSubBusy(true);
    setBusy?.('Scanning & cleaning library .srt files...');
    try {
      const d = await apiFetch('/api/subtitles/clean-library', { method: 'POST' });
      const r = d.report || {};
      flash(`Scanned ${r.filesScanned || 0} .srt files · cleaned ${r.filesCleaned || 0} (${r.cuesRemoved || 0} ads/credits removed) · pruned ${r.filesPruned || 0}`);
    } catch (err) { flash(err.message); }
    setSubBusy(false);
    setBusy?.('');
  }

  const loadUpdates = async (force = false) => {
    setUpdBusy(true);
    setBusy?.('Checking GitHub Releases...');
    try {
      const d = await apiFetch(`/api/system/updates${force ? '?refresh=1' : ''}`);
      if (d.status) setUpdStatus(d.status);
    } catch (err) { flash(err.message); }
    setUpdBusy(false);
    setBusy?.('');
  };

  useEffect(() => {
    if (activeSub === 'system' && !updStatus) {
      loadUpdates(false);
    }
  }, [activeSub]);

  async function applyVersionChange(payload, label) {
    if (askConfirm) {
      const isRollback = payload.action === 'rollback';
      const ok = await askConfirm({
        tone: isRollback ? 'warn' : 'accent',
        title: isRollback ? 'Rollback FlickArr Binary?' : `${label}?`,
        message: isRollback
          ? `Restore the previous binary${updStatus?.rollbackVersion ? ` (v${updStatus.rollbackVersion})` : ''} and restart FlickArr automatically.`
          : `Download SHA-256 verified ${payload.version || 'latest'} from GitHub Releases, atomically swap the binary, and restart.`,
        detail: 'Safe: An automatic SQLite VACUUM INTO snapshot is saved before swapping.',
        confirmText: isRollback ? 'Rollback & Restart' : 'Install & Restart',
      });
      if (!ok) return;
    }
    setUpdBusy(true);
    try {
      const d = await apiFetch('/api/system/update', { method: 'POST', body: JSON.stringify(payload) });
      setRestartingMsg(`Switched to v${d.version} (DB backed up: ${d.backup?.name || 'ok'}). Waiting for FlickArr to restart...`);
      // Poll /api/health until the new binary comes back up, then reload
      const started = Date.now();
      const poll = async () => {
        if (Date.now() - started > 45000) {
          setRestartingMsg('Restart took longer than expected — refresh the page to reconnect.');
          setUpdBusy(false);
          return;
        }
        try {
          const r = await fetch('/api/health', { cache: 'no-store' });
          if (r.ok) {
            const h = await r.json();
            if (h.ok) {
              setRestartingMsg(`FlickArr v${h.version} is back online! Reloading...`);
              setTimeout(() => window.location.reload(), 600);
              return;
            }
          }
        } catch {}
        setTimeout(poll, 1200);
      };
      setTimeout(poll, 1800);
    } catch (err) {
      flash(`${label} failed: ${err.message}`);
      setUpdBusy(false);
    }
  }

  useEffect(() => {
    const found = profiles.find((p) => p.slug === editSlug) || profiles[0];
    if (found) {
      setProfForm(JSON.parse(JSON.stringify(found)));
      if (found.slug !== editSlug) setEditSlug(found.slug);
    }
  }, [profiles, editSlug]);

  useEffect(() => {
    apiFetch('/api/rules').then((d) => {
      if (d.rules) {
        setRules(d.rules);
        setRulesDraft({
          minSeeders: d.rules.minSeeders ?? 2,
          blockedKeywords: (d.rules.blockedKeywords || []).join(', '),
          requiredKeywords: (d.rules.requiredKeywords || []).join(', '),
          preferredGroups: (d.rules.preferredGroups || []).join(', '),
          preferredGroupBonus: d.rules.preferredGroupBonus ?? 150,
          preferredLanguages: (d.rules.preferredLanguages || []).join(', '),
          delayMinutes: d.rules.delayMinutes ?? 0,
          maxConcurrentDownloads: d.rules.maxConcurrentDownloads ?? 3,
        });
      }
    }).catch(() => {});
    apiFetch('/api/settings/naming').then((d) => {
      if (d.naming) setNaming(d.naming);
    }).catch(() => {});
  }, []);

  async function saveProfile(e) {
    e.preventDefault();
    if (!profForm) return;
    try {
      const payload = {
        ...profForm,
        minScore: Number(profForm.minScore) || 0,
        upgradeUntil: Number(profForm.upgradeUntil) || 0,
        minSizeGb: Number(profForm.minSizeGb) || 0,
        maxSizeGb: Number(profForm.maxSizeGb) || 0,
        minEpisodeMb: Number(profForm.minEpisodeMb) || 0,
        maxEpisodeMb: Number(profForm.maxEpisodeMb) || 0,
        maxPackGb: Number(profForm.maxPackGb) || 0,
        hdrBonus: Number(profForm.hdrBonus) || 0,
        atmosBonus: Number(profForm.atmosBonus) || 0,
        dualAudioBonus: Number(profForm.dualAudioBonus) || 0,
        properBonus: Number(profForm.properBonus) || 0,
      };
      const d = await apiFetch('/api/profiles', { method: 'PUT', body: JSON.stringify(payload) });
      setEditSlug(d.profile.slug);
      flash(`Saved quality profile "${d.profile.name}"`);
      reloadAll();
    } catch (err) { flash(err.message); }
  }

  function startNewProfile() {
    setProfForm({
      slug: 'custom-profile',
      name: 'Custom Profile',
      description: 'Custom file size and scoring rules.',
      minScore: 400,
      upgradeUntil: 1500,
      autoUpgrade: true,
      rejectCam: true,
      minSizeGb: 1,
      maxSizeGb: 12,
      minEpisodeMb: 200,
      maxEpisodeMb: 2500,
      maxPackGb: 35,
      hdrBonus: 100,
      atmosBonus: 100,
      dualAudioBonus: 0,
      properBonus: 60,
      resolution: { '2160p': 400, '1080p': 850, '720p': 250, '480p': -300 },
      source: { REMUX: 300, BluRay: 550, 'WEB-DL': 500, WEBRip: 300, HDTV: 100, CAM: -2000 },
      codec: { AV1: 200, HEVC: 200, H264: 120 },
    });
  }

  async function runParseTest(e) {
    e?.preventDefault();
    try {
      const d = await apiFetch('/api/parse-test', {
        method: 'POST',
        body: JSON.stringify({
          release: parseInput,
          profile: profForm?.slug || editSlug,
          sizeGb: parseFloat(parseSizeGb) || 0,
          seeders: parseInt(parseSeeders, 10),
        }),
      });
      setParseResult(d.result);
    } catch (err) { flash(err.message); }
  }

  async function saveRules(e) {
    e.preventDefault();
    const split = (s) => s.split(',').map((x) => x.trim()).filter(Boolean);
    try {
      await apiFetch('/api/rules', {
        method: 'PUT',
        body: JSON.stringify({
          scope: 'global',
          minSeeders: Number(rulesDraft.minSeeders) || 0,
          blockedKeywords: split(rulesDraft.blockedKeywords),
          requiredKeywords: split(rulesDraft.requiredKeywords),
          preferredGroups: split(rulesDraft.preferredGroups),
          preferredGroupBonus: Number(rulesDraft.preferredGroupBonus) || 0,
          preferredLanguages: split(rulesDraft.preferredLanguages),
          delayMinutes: Number(rulesDraft.delayMinutes) || 0,
          maxConcurrentDownloads: Number(rulesDraft.maxConcurrentDownloads) || 3,
        }),
      });
      flash('Saved global release rules');
    } catch (err) { flash(err.message); }
  }

  async function saveShelf(sh) {
    try {
      const d = await apiFetch('/api/shelves', { method: 'POST', body: JSON.stringify({ ...sh, enabled: true }) });
      flash(`Shelf "${d.shelf.name}" saved`);
      reloadAll();
    } catch (err) { flash(err.message); }
  }

  async function saveNaming(e) {
    e.preventDefault();
    if (!naming) return;
    try {
      await apiFetch('/api/settings/naming', { method: 'PUT', body: JSON.stringify(naming) });
      flash('Saved naming & scheduler settings');
    } catch (err) { flash(err.message); }
  }

  async function runDetect() {
    setDetecting(true);
    setBusy?.('Scanning localhost, Docker & LAN for media apps...');
    try {
      const d = await apiFetch('/api/system/detect', { method: 'POST' });
      setDetectRes(d);
    } catch (err) { flash(err.message); }
    setDetecting(false);
    setBusy?.('');
  }

  function applyDetected(svc) {
    if (svc.category === 'server') {
      setNewServer({ name: svc.name, kind: svc.kind, url: svc.url, apiKey: '' });
      flash(`Pre-filled Media Server: ${svc.name} — paste API key & Save`);
    } else if (svc.category === 'client') {
      setNewClient({ name: svc.name, kind: svc.kind, url: svc.url, username: '', password: '', apiKey: '', category: 'flickarr' });
      flash(`Pre-filled Download Client: ${svc.name}`);
    } else if (svc.category === 'indexer') {
      setNewIdx({ name: svc.name, protocol: 'torznab', url: svc.url, apiKey: '' });
      flash(`Pre-filled Indexer: ${svc.name}`);
    } else if (svc.category === 'migrate') {
      setMig((m) => ({ ...m, kind: svc.kind, url: svc.url }));
      setSubtab('migrate');
      flash(`Pre-filled ${svc.name} migration — paste API key & Preview`);
    }
  }

  async function testConnection(kind, id) {
    const key = `${kind}:${id}`;
    setTestMap((m) => ({ ...m, [key]: { busy: true } }));
    try {
      const d = await apiFetch(`/api/${kind}/${id}/test`, { method: 'POST' });
      setTestMap((m) => ({ ...m, [key]: d }));
      flash(d.ok ? `Connection OK (${d.latencyMs}ms)` : `Test failed: ${d.error}`);
    } catch (err) {
      setTestMap((m) => ({ ...m, [key]: { ok: false, error: err.message } }));
    }
  }

  async function runMigrate(dryRun) {
    setMigBusy(true);
    setBusy?.(dryRun ? `Previewing ${mig.kind} library...` : `Importing full ${mig.kind} library...`);
    try {
      const d = await apiFetch('/api/migrate/arr', {
        method: 'POST',
        body: JSON.stringify({ ...mig, dryRun }),
      });
      setMigSummary(d.summary);
      if (!dryRun) {
        flash(`Imported ${d.summary.imported} titles from ${mig.kind}`);
        reloadAll();
      }
    } catch (err) { flash(err.message); }
    setMigBusy(false);
    setBusy?.('');
  }

  return (
    <div>
      <div className="subtabs" role="tablist" aria-label="Settings sections">
        {SUBTABS.map((s) => (
          <button key={s.id} type="button" className={`chip ${activeSub === s.id ? 'on' : ''}`} onClick={() => setSubtab(s.id)}>
            <s.Icon size={13} /> {s.label}
          </button>
        ))}
      </div>

      {/* 0. FIRST-CLASS STORAGE TARGETS (LOCAL, MOUNT, R2, B2, S3, WEBDAV, SFTP) */}
      {activeSub === 'storage' && (
        <StoragePanel
          dash={dash}
          reloadAll={reloadAll}
          flash={flash}
          setBusy={setBusy}
          askConfirm={askConfirm}
        />
      )}

      {/* 1. QUALITY PROFILES & FILE SIZE LIMITS */}
      {activeSub === 'profiles' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div className="card">
            <div className="exh-h">
              <span>QUALITY PROFILES &amp; FILE SIZE GUARDRAILS</span>
              <button className="btn o xs" type="button" onClick={startNewProfile}><Plus size={12} /> New Profile</button>
            </div>
            <div className="card-body">
              <div className="bar">
                {profiles.map((p) => (
                  <button key={p.slug} type="button" className={`chip ${profForm?.slug === p.slug ? 'on' : ''}`} onClick={() => setEditSlug(p.slug)}>
                    {p.name} · ≤{p.maxSizeGb || '∞'}GB
                  </button>
                ))}
              </div>

              {profForm && (
                <form onSubmit={saveProfile} style={{ display: 'flex', flexDirection: 'column', gap: 14, marginTop: 12 }}>
                  <div className="field-grid">
                    <div className="field">
                      <label>Profile Name</label>
                      <input className="in" value={profForm.name || ''} onChange={(e) => setProfForm({ ...profForm, name: e.target.value })} required />
                    </div>
                    <div className="field">
                      <label>Slug ID</label>
                      <input className="in mono" value={profForm.slug || ''} onChange={(e) => setProfForm({ ...profForm, slug: e.target.value })} required />
                    </div>
                    <div className="field" style={{ gridColumn: 'span 2' }}>
                      <label>Description</label>
                      <input className="in" value={profForm.description || ''} onChange={(e) => setProfForm({ ...profForm, description: e.target.value })} />
                    </div>
                  </div>

                  <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                    <div className="kick" style={{ marginBottom: 10 }}>File Size Download Limits (0 = Unlimited)</div>
                    <div className="field-grid">
                      <div className="field">
                        <label>Min Movie (GB)</label>
                        <input className="in mono" type="number" step="0.1" min="0" value={profForm.minSizeGb ?? 0} onChange={(e) => setProfForm({ ...profForm, minSizeGb: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Max Movie (GB)</label>
                        <input className="in mono" type="number" step="0.5" min="0" value={profForm.maxSizeGb ?? 0} onChange={(e) => setProfForm({ ...profForm, maxSizeGb: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Min Episode (MB)</label>
                        <input className="in mono" type="number" step="50" min="0" value={profForm.minEpisodeMb ?? 0} onChange={(e) => setProfForm({ ...profForm, minEpisodeMb: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Max Episode (MB)</label>
                        <input className="in mono" type="number" step="100" min="0" value={profForm.maxEpisodeMb ?? 0} onChange={(e) => setProfForm({ ...profForm, maxEpisodeMb: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Max Season Pack (GB)</label>
                        <input className="in mono" type="number" step="1" min="0" value={profForm.maxPackGb ?? 0} onChange={(e) => setProfForm({ ...profForm, maxPackGb: e.target.value })} />
                      </div>
                    </div>
                  </div>

                  <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                    <div className="kick" style={{ marginBottom: 10 }}>Score Thresholds &amp; Bonus Weights</div>
                    <div className="field-grid">
                      <div className="field">
                        <label>Min Accept Score</label>
                        <input className="in mono" type="number" value={profForm.minScore ?? 400} onChange={(e) => setProfForm({ ...profForm, minScore: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Upgrade Cutoff Score</label>
                        <input className="in mono" type="number" value={profForm.upgradeUntil ?? 1500} onChange={(e) => setProfForm({ ...profForm, upgradeUntil: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>HDR / DV Bonus</label>
                        <input className="in mono" type="number" value={profForm.hdrBonus ?? 0} onChange={(e) => setProfForm({ ...profForm, hdrBonus: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Atmos / TrueHD Bonus</label>
                        <input className="in mono" type="number" value={profForm.atmosBonus ?? 0} onChange={(e) => setProfForm({ ...profForm, atmosBonus: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>Dual-Audio Bonus</label>
                        <input className="in mono" type="number" value={profForm.dualAudioBonus ?? 0} onChange={(e) => setProfForm({ ...profForm, dualAudioBonus: e.target.value })} />
                      </div>
                      <div className="field">
                        <label>PROPER/REPACK Bonus</label>
                        <input className="in mono" type="number" value={profForm.properBonus ?? 0} onChange={(e) => setProfForm({ ...profForm, properBonus: e.target.value })} />
                      </div>
                    </div>
                    <div className="bar" style={{ marginTop: 12, marginBottom: 0 }}>
                      <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13 }}>
                        <input type="checkbox" checked={!!profForm.rejectCam} onChange={(e) => setProfForm({ ...profForm, rejectCam: e.target.checked })} />
                        Auto-reject CAM / HDCAM / TS / Telesync
                      </label>
                      <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13 }}>
                        <input type="checkbox" checked={!!profForm.autoUpgrade} onChange={(e) => setProfForm({ ...profForm, autoUpgrade: e.target.checked })} />
                        Auto-upgrade until cutoff score reached
                      </label>
                    </div>
                  </div>

                  <div className="bar" style={{ marginBottom: 0, justifyContent: 'space-between' }}>
                    <button className="btn acc" type="submit"><Save size={14} /> Save Profile</button>
                    {profiles.length > 1 && (
                      <button className="btn bad xs" type="button" onClick={async () => {
                        await apiFetch(`/api/profiles/${encodeURIComponent(profForm.slug)}`, { method: 'DELETE' });
                        flash(`Deleted profile "${profForm.name}"`);
                        reloadAll();
                      }}><Trash2 size={13} /> Delete Profile</button>
                    )}
                  </div>
                </form>
              )}
            </div>
          </div>

          <div className="card">
            <div className="exh-h">
              <span>LIVE RELEASE SCORER &amp; SIZE / SEEDER SANDBOX</span>
              <span>PROFILE: {profForm?.name || editSlug}</span>
            </div>
            <div className="card-body">
              <form className="bar" onSubmit={runParseTest}>
                <input className="in mono grow" value={parseInput} onChange={(e) => setParseInput(e.target.value)} placeholder="Paste release name..." />
                <input className="in mono" style={{ width: 92 }} type="number" step="0.1" value={parseSizeGb} onChange={(e) => setParseSizeGb(e.target.value)} title="File size in GB" placeholder="Size GB" />
                <input className="in mono" style={{ width: 90 }} type="number" value={parseSeeders} onChange={(e) => setParseSeeders(e.target.value)} title="Seeders count" placeholder="Seeders" />
                <button className="btn" type="submit"><Zap size={13} /> Test Rules</button>
              </form>
              {parseResult && (
                <div style={{ padding: 12, border: '1px solid var(--line)', borderRadius: 'var(--r)', background: 'var(--bg)' }}>
                  <div className="bar" style={{ marginBottom: 8 }}>
                    <strong>{parseResult.parsed.title}</strong>
                    {(parseResult.parsed.tags || []).map((t) => <span key={t} className="tag acc">{t}</span>)}
                    <span className={`tag ${parseResult.rejected ? 'bad' : 'ok'}`} style={{ marginLeft: 'auto' }}>
                      {parseResult.rejected ? 'REJECTED' : 'ACCEPTED'} · {parseResult.score} pts
                    </span>
                  </div>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5 }}>
                    {(parseResult.reasons || []).map((r, i) => (
                      <span key={i} className={`tag ${r.points >= 0 ? 'ok' : 'bad'}`}>
                        {r.points >= 0 ? `+${r.points}` : r.points} {r.rule}
                      </span>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* 2. GLOBAL RELEASE RULES */}
      {activeSub === 'rules' && (
        <div className="card">
          <div className="exh-h">
            <span>GLOBAL DOWNLOAD &amp; RELEASE RULES</span>
            <span>ENFORCED ON EVERY INDEXER SEARCH</span>
          </div>
          <form className="card-body" onSubmit={saveRules} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div className="field-grid">
              <div className="field">
                <label>Minimum Seeders</label>
                <input className="in mono" type="number" min="0" value={rulesDraft.minSeeders} onChange={(e) => setRulesDraft({ ...rulesDraft, minSeeders: e.target.value })} />
              </div>
              <div className="field">
                <label>Max Concurrent Downloads</label>
                <input className="in mono" type="number" min="1" max="50" value={rulesDraft.maxConcurrentDownloads} onChange={(e) => setRulesDraft({ ...rulesDraft, maxConcurrentDownloads: e.target.value })} />
              </div>
              <div className="field">
                <label>Grab Delay Timer (Minutes)</label>
                <input className="in mono" type="number" min="0" value={rulesDraft.delayMinutes} onChange={(e) => setRulesDraft({ ...rulesDraft, delayMinutes: e.target.value })} />
              </div>
              <div className="field">
                <label>Preferred Group Bonus (Pts)</label>
                <input className="in mono" type="number" value={rulesDraft.preferredGroupBonus} onChange={(e) => setRulesDraft({ ...rulesDraft, preferredGroupBonus: e.target.value })} />
              </div>
            </div>

            <div className="field">
              <label>Blocked Keywords / Groups (comma-separated — instant reject)</label>
              <input className="in mono" value={rulesDraft.blockedKeywords} onChange={(e) => setRulesDraft({ ...rulesDraft, blockedKeywords: e.target.value })} placeholder="CAM, HDCAM, TS, KORSUB, HC, SAMPLE" />
            </div>

            <div className="field">
              <label>Required Keywords (comma-separated — leave empty for none)</label>
              <input className="in mono" value={rulesDraft.requiredKeywords} onChange={(e) => setRulesDraft({ ...rulesDraft, requiredKeywords: e.target.value })} placeholder="e.g. ENG, MULTI, Dual-Audio" />
            </div>

            <div className="field">
              <label>Preferred Release Groups (awarded bonus points)</label>
              <input className="in mono" value={rulesDraft.preferredGroups} onChange={(e) => setRulesDraft({ ...rulesDraft, preferredGroups: e.target.value })} placeholder="FraMeSToR, NTb, FLUX, EMBER, SubsPlease" />
            </div>

            <div className="field">
              <label>Preferred Audio / Subtitle Languages</label>
              <input className="in" value={rulesDraft.preferredLanguages} onChange={(e) => setRulesDraft({ ...rulesDraft, preferredLanguages: e.target.value })} placeholder="Original, English" />
            </div>

            <div>
              <button className="btn acc" type="submit"><Save size={14} /> Save Release Rules</button>
            </div>
          </form>
        </div>
      )}

      {/* 3. SHELVES & AUTO-ROUTING */}
      {activeSub === 'shelves' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div className="notice">
            <strong>Shelves replace running multiple Radarr/Sonarr containers.</strong> Titles matching a shelf’s country, language, or genre automatically route to its own root folder, quality profile, and download client category.
          </div>

          <div className="card">
            <div className="exh-h">
              <span>1-CLICK GLOBAL SHELF TEMPLATES</span>
              <span>ADD SEPARATE LIBRARIES INSTANTLY</span>
            </div>
            <div className="card-body">
              <div className="bar" style={{ marginBottom: 0 }}>
                {SHELF_TEMPLATES.map((tpl) => {
                  const exists = shelves.some((s) => s.slug === tpl.slug);
                  return (
                    <button key={tpl.slug} type="button" className={`btn o xs`} disabled={exists} onClick={() => saveShelf(tpl)}>
                      {exists ? <Check size={12} /> : <Plus size={12} />} {tpl.name}
                    </button>
                  );
                })}
              </div>
            </div>
          </div>

          <div className="grid-2">
            <div className="card">
              <div className="exh-h"><span>ACTIVE SHELVES ({shelves.length})</span><span>PRIORITY ORDER</span></div>
              <ul className="list">
                {shelves.map((sh) => (
                  <li key={sh.slug}>
                    <div className="list-main">
                      <div className="list-title">
                        {sh.name} <span className="tag acc" style={{ marginLeft: 6 }}>{sh.mediaType}</span>
                        {sh.originCountries && <span className="tag" style={{ marginLeft: 4 }}>Country: {sh.originCountries}</span>}
                        {sh.genres && <span className="tag" style={{ marginLeft: 4 }}>Genre: {sh.genres}</span>}
                      </div>
                      <div className="list-sub">
                        Root: {sh.rootPath} · Profile: {sh.qualityProfile} · Tag: {sh.downloadCategory} · Prio {sh.priority}
                      </div>
                    </div>
                    {!['movies', 'tv'].includes(sh.slug) && (
                      <button className="btn bad xs" type="button" onClick={async () => {
                        await apiFetch(`/api/shelves/${encodeURIComponent(sh.slug)}`, { method: 'DELETE' });
                        flash(`Removed shelf "${sh.name}"`);
                        reloadAll();
                      }}><Trash2 size={12} /></button>
                    )}
                  </li>
                ))}
              </ul>
            </div>

            <div className="card">
              <div className="exh-h"><span>CREATE CUSTOM SHELF</span><span>ANY COUNTRY / GENRE</span></div>
              <form className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 10 }} onSubmit={(e) => {
                e.preventDefault();
                saveShelf(newShelf);
                setNewShelf({ name: '', mediaType: 'all', originCountries: '', originalLanguage: '', genres: '', rootPath: '', qualityProfile: 'balanced-1080p', downloadCategory: '', priority: 35 });
              }}>
                <div className="form-row">
                  <div className="field"><label>Shelf Name</label><input className="in" placeholder="e.g. Korean Thrillers" value={newShelf.name} onChange={(e) => setNewShelf({ ...newShelf, name: e.target.value })} required /></div>
                  <div className="field"><label>Media Type</label>
                    <select className="sel" value={newShelf.mediaType} onChange={(e) => setNewShelf({ ...newShelf, mediaType: e.target.value })}>
                      <option value="all">All (Movies + TV)</option>
                      <option value="movie">Movies Only</option>
                      <option value="tv">TV Only</option>
                    </select>
                  </div>
                </div>
                <div className="form-row">
                  <div className="field"><label>Origin Countries (ISO)</label><input className="in mono" placeholder="KR, JP, FR, IN..." value={newShelf.originCountries} onChange={(e) => setNewShelf({ ...newShelf, originCountries: e.target.value })} /></div>
                  <div className="field"><label>Original Language</label><input className="in mono" placeholder="ko, ja, fr, hi..." value={newShelf.originalLanguage} onChange={(e) => setNewShelf({ ...newShelf, originalLanguage: e.target.value })} /></div>
                </div>
                <div className="field"><label>Match Genres (comma-separated)</label><input className="in" placeholder="Animation, Thriller, Documentary..." value={newShelf.genres} onChange={(e) => setNewShelf({ ...newShelf, genres: e.target.value })} /></div>
                <div className="form-row">
                  <div className="field"><label>Target Root Folder</label><input className="in mono" placeholder="/media/korean-movies" value={newShelf.rootPath} onChange={(e) => setNewShelf({ ...newShelf, rootPath: e.target.value })} /></div>
                  <div className="field"><label>Default Profile</label>
                    <select className="sel" value={newShelf.qualityProfile} onChange={(e) => setNewShelf({ ...newShelf, qualityProfile: e.target.value })}>
                      {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                    </select>
                  </div>
                </div>
                <div className="form-row">
                  <div className="field"><label>Download Client Category</label><input className="in mono" placeholder="flickarr-custom" value={newShelf.downloadCategory} onChange={(e) => setNewShelf({ ...newShelf, downloadCategory: e.target.value })} /></div>
                  <div className="field"><label>Priority (Lower = First)</label><input className="in mono" type="number" value={newShelf.priority} onChange={(e) => setNewShelf({ ...newShelf, priority: Number(e.target.value) || 35 })} /></div>
                </div>
                <button className="btn acc" type="submit"><Plus size={14} /> Add Shelf</button>
              </form>
            </div>
          </div>
        </div>
      )}

      {/* 4. SUBTITLES & AD/CREDIT CLEANER */}
      {activeSub === 'subtitles' && subCfg && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div className="card">
            <div className="exh-h">
              <span>LANGUAGES, KEEP POLICY &amp; AUTO-CLEANER</span>
              <button className="btn o xs" type="button" disabled={subBusy} onClick={runBatchCleanLibrary}>
                <Sparkles size={12} /> {subBusy ? 'Cleaning...' : 'Clean Existing Library .srt Files'}
              </button>
            </div>
            <form className="card-body" onSubmit={saveSubSettings} style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
              <div>
                <div className="kick" style={{ marginBottom: 8 }}>Wanted Languages (Click to toggle — kept in sidecar .srt files)</div>
                <div className="bar" style={{ marginBottom: 0 }}>
                  {SUB_LANGUAGES.map((l) => {
                    const on = (subCfg.languages || []).includes(l.code);
                    return (
                      <button
                        key={l.code}
                        type="button"
                        className={`chip ${on ? 'on' : ''}`}
                        onClick={() => {
                          const cur = subCfg.languages || [];
                          const next = on ? cur.filter((x) => x !== l.code) : [...cur, l.code];
                          setSubCfg({ ...subCfg, languages: next.length ? next : ['en'] });
                        }}
                      >
                        {on && <Check size={11} />} {l.name} ({l.code})
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="grid-2" style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <div className="kick">Hunting &amp; Keep Rules</div>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.includeForced} onChange={(e) => setSubCfg({ ...subCfg, includeForced: e.target.checked })} />
                    Also grab Forced subtitles (foreign dialogue scenes)
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.skipIfPresent} onChange={(e) => setSubCfg({ ...subCfg, skipIfPresent: e.target.checked })} />
                    Skip hunting when language sidecar is already present
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.pruneExtraSidecars} onChange={(e) => setSubCfg({ ...subCfg, pruneExtraSidecars: e.target.checked })} />
                    Prune extra unwanted-language .srt sidecars on batch clean
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.preferHi} onChange={(e) => setSubCfg({ ...subCfg, preferHi: e.target.checked })} />
                    Prefer Hearing-Impaired (HI / SDH) releases
                  </label>
                </div>

                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <div className="kick">Auto-Clean Subtitle Text</div>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.autoCleanAds} onChange={(e) => setSubCfg({ ...subCfg, autoCleanAds: e.target.checked })} />
                    Remove promotional ads, URLs &amp; release credits automatically
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.stripHi} onChange={(e) => setSubCfg({ ...subCfg, stripHi: e.target.checked })} />
                    Strip HI/SDH tags (<code>[door slams]</code>, <code>♪</code>, <code>JOHN:</code>)
                  </label>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13.5 }}>
                    <input type="checkbox" checked={!!subCfg.normalizeUtf8} onChange={(e) => setSubCfg({ ...subCfg, normalizeUtf8: e.target.checked })} />
                    Normalize encoding to clean UTF-8 (fixes garbled TV accents)
                  </label>
                </div>
              </div>

              <div className="field">
                <label>Extra Custom Blocked Phrases (comma-separated)</label>
                <input className="in mono" value={subCustomText} onChange={(e) => setSubCustomText(e.target.value)} placeholder="e.g. MyPromoSite, Join our Telegram" />
              </div>

              <div style={{ borderTop: '1px solid var(--line)', paddingTop: 12 }}>
                <div className="kick" style={{ marginBottom: 8 }}>Subtitle Providers (Free API Keys — Hash-First Exact Sync Matching)</div>
                <div className="form-row">
                  <div className="field">
                    <label>OpenSubtitles.com API Key (MovieHash + IMDb)</label>
                    <input {...NO_AUTOFILL} className="in mono secret" type="text" value={subCfg.openSubtitlesApiKey || ''} onChange={(e) => setSubCfg({ ...subCfg, openSubtitlesApiKey: e.target.value })} placeholder="Paste OpenSubtitles REST API key" />
                  </div>
                  <div className="field">
                    <label>SubDL API Key (Great for K-Drama, Anime &amp; Global)</label>
                    <input {...NO_AUTOFILL} className="in mono secret" type="text" value={subCfg.subdlApiKey || ''} onChange={(e) => setSubCfg({ ...subCfg, subdlApiKey: e.target.value })} placeholder="Paste SubDL API key" />
                  </div>
                </div>
              </div>

              <div>
                <button className="btn acc" type="submit" disabled={subBusy}><Save size={14} /> Save Subtitle Settings</button>
              </div>
              {subBusy && (
                <div style={{ marginTop: 6 }}>
                  {jobProg?.job === 'subtitles' && jobProg.total > 0 ? (
                    <>
                      <div className="bar" style={{ marginBottom: 4, justifyContent: 'space-between' }}>
                        <span className="mmeta">{jobProg.label}: <strong>{jobProg.done} / {jobProg.total}</strong> ({jobProg.percent}%){fmtEtaShort(jobProg.etaSeconds) ? ` · ${fmtEtaShort(jobProg.etaSeconds)}` : ''}</span>
                        <span className="mmeta">{jobProg.detail}</span>
                      </div>
                      <div className="prog"><i style={{ width: `${jobProg.percent}%` }} /></div>
                    </>
                  ) : (
                    <div className="prog indet"><i /></div>
                  )}
                </div>
              )}
            </form>
          </div>

          <div className="card">
            <div className="exh-h">
              <span>LIVE SUBTITLE AD &amp; CREDIT CLEANER SANDBOX</span>
              <button className="btn xs" type="button" onClick={runSubCleanTest}><Sparkles size={12} /> Clean &amp; Preview Diff</button>
            </div>
            <div className="card-body">
              <div className="grid-2">
                <div className="field">
                  <label>Input .srt (Paste any subtitle to test)</label>
                  <textarea className="in mono" rows={11} style={{ width: '100%', resize: 'vertical' }} value={subSample} onChange={(e) => setSubSample(e.target.value)} />
                </div>
                <div className="field">
                  <label>Cleaned Output {subCleanRes ? `(Kept ${subCleanRes.keptCues}/${subCleanRes.originalCues} · Removed ${subCleanRes.removedCues})` : ''}</label>
                  <textarea className="in mono" rows={11} style={{ width: '100%', resize: 'vertical' }} readOnly value={subCleanRes ? subCleanRes.cleaned : 'Click "Clean & Preview Diff" to inspect removed promo ads, release credits, and optional HI tags.'} />
                </div>
              </div>
              {subCleanRes?.removedSamples?.length > 0 && (
                <div style={{ marginTop: 10, display: 'flex', flexWrap: 'wrap', gap: 5 }}>
                  <span className="tag bad">Removed Cues:</span>
                  {subCleanRes.removedSamples.map((s, i) => <span key={i} className="tag">{s}</span>)}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* 5. MEDIA MANAGEMENT & NAMING */}
      {activeSub === 'media' && (
        <div className="grid-2">
          <div className="card">
            <div className="exh-h"><span>ROOT FOLDERS (HARDLINK-FIRST)</span><span>{roots.length} MOUNTED</span></div>
            <form className="form-stack" onSubmit={async (e) => {
              e.preventDefault();
              await apiFetch('/api/roots', { method: 'POST', body: JSON.stringify(newRoot) });
              setNewRoot({ mediaType: 'all', path: '/media', hardlink: true });
              flash('Root folder added');
              reloadAll();
            }}>
              <div className="form-row">
                <select className="sel" value={newRoot.mediaType} onChange={(e) => setNewRoot({ ...newRoot, mediaType: e.target.value })}>
                  <option value="all">All Media</option>
                  <option value="movie">Movies</option>
                  <option value="tv">TV Shows</option>
                </select>
                <input className="in mono" placeholder="/media/movies" value={newRoot.path} onChange={(e) => setNewRoot({ ...newRoot, path: e.target.value })} required />
              </div>
              <button className="btn" type="submit"><HardDrive size={13} /> Add Root Folder</button>
            </form>
            <ul className="list">
              {roots.map((r) => (
                <li key={r.id}>
                  <div className="list-main">
                    <div className="list-title"><code>{r.path}</code></div>
                    <div className="list-sub">{r.mediaType.toUpperCase()} · {r.hardlink ? 'Atomic Hardlinks' : 'Copy/Move'}</div>
                  </div>
                  <button className="btn bad xs" type="button" onClick={async () => { await apiFetch(`/api/roots/${r.id}`, { method: 'DELETE' }); reloadAll(); }}><Trash2 size={12} /></button>
                </li>
              ))}
              {roots.length === 0 && <div className="empty">No root folders configured yet.</div>}
            </ul>
          </div>

          <div className="card">
            <div className="exh-h"><span>FILE NAMING &amp; SCHEDULER</span><span>JELLYFIN / PLEX CLEAN</span></div>
            {naming && (
              <form className="card-body" onSubmit={saveNaming} style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div className="field"><label>Movie Folder Template</label><input className="in mono" value={naming.movieFolderTemplate} onChange={(e) => setNaming({ ...naming, movieFolderTemplate: e.target.value })} /></div>
                <div className="field"><label>Movie File Template</label><input className="in mono" value={naming.movieFileTemplate} onChange={(e) => setNaming({ ...naming, movieFileTemplate: e.target.value })} /></div>
                <div className="field"><label>Series Folder Template</label><input className="in mono" value={naming.seriesFolderTemplate} onChange={(e) => setNaming({ ...naming, seriesFolderTemplate: e.target.value })} /></div>
                <div className="field"><label>Episode File Template</label><input className="in mono" value={naming.episodeFileTemplate} onChange={(e) => setNaming({ ...naming, episodeFileTemplate: e.target.value })} /></div>
                <div className="form-row">
                  <div className="field"><label>RSS Sync Interval (min)</label><input className="in mono" type="number" min="5" value={naming.rssSyncMinutes} onChange={(e) => setNaming({ ...naming, rssSyncMinutes: Number(e.target.value) || 15 })} /></div>
                  <div className="field"><label>List Sync Interval (hrs)</label><input className="in mono" type="number" min="1" value={naming.listSyncHours} onChange={(e) => setNaming({ ...naming, listSyncHours: Number(e.target.value) || 6 })} /></div>
                </div>
                <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13 }}>
                  <input type="checkbox" checked={!!naming.preferHardlinks} onChange={(e) => setNaming({ ...naming, preferHardlinks: e.target.checked })} />
                  Prefer atomic hardlinks (zero extra disk space while seeding)
                </label>
                <button className="btn acc" type="submit"><Save size={14} /> Save Naming Settings</button>
              </form>
            )}
          </div>
        </div>
      )}

      {/* 5. INTEGRATIONS & LOCAL AUTO-DETECT */}
      {activeSub === 'integrations' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div className="card">
            <div className="exh-h">
              <span>AUTO-DETECT LOCAL &amp; DOCKER SERVICES</span>
              <button className="btn acc xs" type="button" onClick={runDetect} disabled={detecting}>
                <Radar size={12} /> {detecting ? 'Scanning Host & Docker...' : 'Scan Local Machine'}
              </button>
            </div>
            <div className="card-body">
              <p style={{ margin: '0 0 10px', fontSize: 13.5, color: 'var(--mut)' }}>
                Automatically probes <code>localhost</code>, Docker host bridge, Compose DNS aliases, and LAN UDP for <strong>Jellyfin, Emby, Plex, qBittorrent, SABnzbd, Prowlarr, Jackett, Radarr &amp; Sonarr</strong>.
              </p>
              {detectRes?.disabled && (
                <div className="notice" style={{ marginBottom: 0 }}>{detectRes.message}</div>
              )}
              {detectRes && !detectRes.disabled && (
                <div>
                  <div className="mmeta" style={{ marginBottom: 8 }}>Scan completed in {detectRes.tookMs}ms · {detectRes.services.length} service(s) found</div>
                  {detectRes.services.length === 0 ? (
                    <div className="empty" style={{ padding: 14 }}>No sibling media services detected on standard ports. You can add them manually below.</div>
                  ) : (
                    <ul className="list" style={{ border: '1px solid var(--line)', borderRadius: 'var(--r)' }}>
                      {detectRes.services.map((svc, i) => (
                        <li key={i}>
                          <div className="list-main">
                            <div className="list-title">
                              {svc.name} <span className="tag acc" style={{ marginLeft: 5 }}>{svc.kind}</span>
                              <span className="tag" style={{ marginLeft: 4 }}>{svc.via}</span>
                            </div>
                            <div className="list-sub">{svc.url}{svc.version ? ` · v${svc.version}` : ''}{svc.detail ? ` · ${svc.detail}` : ''}</div>
                          </div>
                          <button className="btn o xs" type="button" onClick={() => applyDetected(svc)}>
                            {svc.category === 'migrate' ? 'Migrate →' : 'Use This'}
                          </button>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              )}
            </div>
          </div>

          <div className="grid-2">
            {/* Indexers */}
            <div className="card">
              <div className="exh-h"><span>INDEXERS (TORZNAB / PROWLARR / NEWZNAB)</span><span>{indexers.length} ACTIVE</span></div>
              <form className="form-stack" autoComplete="off" onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/indexers', { method: 'POST', body: JSON.stringify(newIdx) });
                setNewIdx({ name: '', protocol: 'torznab', url: '', apiKey: '' });
                flash('Indexer saved');
                reloadAll();
              }}>
                <div className="form-row">
                  <input {...NO_AUTOFILL} className="in" name="idx_label" placeholder="Name (e.g. Prowlarr or NZBGeek)" value={newIdx.name} onChange={(e) => setNewIdx({ ...newIdx, name: e.target.value })} required />
                  <select className="sel" value={newIdx.protocol} onChange={(e) => setNewIdx({ ...newIdx, protocol: e.target.value })}>
                    <option value="torznab">Torznab</option>
                    <option value="newznab">Newznab</option>
                  </select>
                </div>
                <input {...NO_AUTOFILL} className="in mono" name="idx_endpoint" placeholder="https://api.nzbgeek.info or http://prowlarr:9696/1/api" value={newIdx.url} onChange={(e) => setNewIdx({ ...newIdx, url: e.target.value })} required />
                <input {...NO_AUTOFILL} className="in mono" name="idx_token" type="text" placeholder="Full Indexer API Key (visible while pasting)" value={newIdx.apiKey} onChange={(e) => setNewIdx({ ...newIdx, apiKey: e.target.value })} />
                <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                  <button className="btn acc" type="submit"><Plus size={13} /> Add Indexer</button>
                </div>
              </form>
              <ul className="list">
                {indexers.map((x) => {
                  const t = testMap[`indexers:${x.id}`];
                  return (
                    <li key={x.id}>
                      <div className="list-main">
                        <div className="list-title">{x.name} <span className="tag">{x.protocol}</span> {t && !t.busy && <span className={`tag ${t.ok ? 'ok' : 'bad'}`}>{t.ok ? `OK ${t.latencyMs}ms` : 'FAIL'}</span>}</div>
                        <div className="list-sub">{x.url}</div>
                      </div>
                      <div style={{ display: 'flex', gap: 5 }}>
                        <button className="btn o xs" type="button" onClick={() => testConnection('indexers', x.id)}>{t?.busy ? '...' : 'Test'}</button>
                        <button className="btn bad xs" type="button" onClick={async () => { await apiFetch(`/api/indexers/${x.id}`, { method: 'DELETE' }); reloadAll(); }}><Trash2 size={12} /></button>
                      </div>
                    </li>
                  );
                })}
                {indexers.length === 0 && <div className="empty">No indexers configured.</div>}
              </ul>
            </div>

            {/* Download Clients */}
            <div className="card">
              <div className="exh-h"><span>DOWNLOAD CLIENTS</span><span>{clients.length} ACTIVE</span></div>
              <form className="form-stack" autoComplete="off" onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/clients', { method: 'POST', body: JSON.stringify(newClient) });
                setNewClient({ name: '', kind: 'qbittorrent', url: '', username: '', password: '', apiKey: '', category: 'flickarr' });
                flash('Download client saved');
                reloadAll();
              }}>
                <div className="form-row">
                  <input {...NO_AUTOFILL} className="in" name="dl_label" placeholder="Name (e.g. SABnzbd or qBit)" value={newClient.name} onChange={(e) => setNewClient({ ...newClient, name: e.target.value })} required />
                  <select className="sel" value={newClient.kind} onChange={(e) => setNewClient({ ...newClient, kind: e.target.value })}>
                    <option value="qbittorrent">qBittorrent</option>
                    <option value="sabnzbd">SABnzbd</option>
                  </select>
                </div>
                <input {...NO_AUTOFILL} className="in mono" name="dl_endpoint" placeholder={newClient.kind === 'sabnzbd' ? 'http://127.0.0.1:8080' : 'http://127.0.0.1:8081'} value={newClient.url} onChange={(e) => setNewClient({ ...newClient, url: e.target.value })} required />
                {newClient.kind === 'sabnzbd' ? (
                  <input {...NO_AUTOFILL} className="in mono" name="sab_token" type="text" placeholder="Full SABnzbd API Key (visible while pasting)" value={newClient.apiKey} onChange={(e) => setNewClient({ ...newClient, apiKey: e.target.value })} />
                ) : (
                  <div className="form-row">
                    <input {...NO_AUTOFILL} className="in" name="qbt_acct" type="text" placeholder="WebUI Account (optional on localhost)" value={newClient.username} onChange={(e) => setNewClient({ ...newClient, username: e.target.value })} />
                    <input {...NO_AUTOFILL} className="in secret" name="qbt_cred" type="text" placeholder="WebUI Access Secret" value={newClient.password} onChange={(e) => setNewClient({ ...newClient, password: e.target.value })} />
                  </div>
                )}
                <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                  <button className="btn acc" type="submit"><Plus size={13} /> Add Client</button>
                </div>
              </form>
              <ul className="list">
                {clients.map((c) => {
                  const t = testMap[`clients:${c.id}`];
                  return (
                    <li key={c.id}>
                      <div className="list-main">
                        <div className="list-title">{c.name} <span className="tag">{c.kind}</span> {t && !t.busy && <span className={`tag ${t.ok ? 'ok' : 'bad'}`}>{t.ok ? `OK ${t.latencyMs}ms` : 'FAIL'}</span>}</div>
                        <div className="list-sub">{c.url} · cat: {c.category}</div>
                      </div>
                      <div style={{ display: 'flex', gap: 5 }}>
                        <button className="btn o xs" type="button" onClick={() => testConnection('clients', c.id)}>{t?.busy ? '...' : 'Test'}</button>
                        <button className="btn bad xs" type="button" onClick={async () => { await apiFetch(`/api/clients/${c.id}`, { method: 'DELETE' }); reloadAll(); }}><Trash2 size={12} /></button>
                      </div>
                    </li>
                  );
                })}
                {clients.length === 0 && <div className="empty">No download clients configured.</div>}
              </ul>
            </div>

            {/* Media Servers */}
            <div className="card" style={{ gridColumn: '1 / -1' }}>
              <div className="exh-h"><span>MEDIA SERVERS (JELLYFIN / PLEX / EMBY)</span><span>{servers.length} LINKED</span></div>
              <form className="form-stack" autoComplete="off" onSubmit={async (e) => {
                e.preventDefault();
                await apiFetch('/api/servers', { method: 'POST', body: JSON.stringify(newServer) });
                setNewServer({ name: '', kind: 'jellyfin', url: '', apiKey: '' });
                flash('Media server linked');
                reloadAll();
              }}>
                <div className="form-row">
                  <input {...NO_AUTOFILL} className="in" name="srv_label" placeholder="Name (e.g. Home Jellyfin)" value={newServer.name} onChange={(e) => setNewServer({ ...newServer, name: e.target.value })} required />
                  <select className="sel" value={newServer.kind} onChange={(e) => setNewServer({ ...newServer, kind: e.target.value })}>
                    <option value="jellyfin">Jellyfin</option>
                    <option value="plex">Plex</option>
                    <option value="emby">Emby</option>
                  </select>
                  <input {...NO_AUTOFILL} className="in mono" name="srv_endpoint" placeholder="http://jellyfin:8096" value={newServer.url} onChange={(e) => setNewServer({ ...newServer, url: e.target.value })} required />
                </div>
                <input {...NO_AUTOFILL} className="in mono" name="srv_token" type="text" placeholder="Full API Key / X-Plex-Token (visible while pasting)" value={newServer.apiKey} onChange={(e) => setNewServer({ ...newServer, apiKey: e.target.value })} />
                <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                  <button className="btn acc" type="submit"><Plus size={13} /> Add Server</button>
                </div>
              </form>
              <ul className="list">
                {servers.map((sv) => {
                  const t = testMap[`servers:${sv.id}`];
                  return (
                    <li key={sv.id}>
                      <div className="list-main">
                        <div className="list-title">{sv.name} <span className="tag">{sv.kind}</span> {t && !t.busy && <span className={`tag ${t.ok ? 'ok' : 'bad'}`}>{t.ok ? `OK ${t.latencyMs}ms` : 'FAIL'}</span>}</div>
                        <div className="list-sub">{sv.url}</div>
                      </div>
                      <div style={{ display: 'flex', gap: 5 }}>
                        <button className="btn o xs" type="button" onClick={() => testConnection('servers', sv.id)}>{t?.busy ? '...' : 'Test'}</button>
                        <button className="btn bad xs" type="button" onClick={async () => { await apiFetch(`/api/servers/${sv.id}`, { method: 'DELETE' }); reloadAll(); }}><Trash2 size={12} /></button>
                      </div>
                    </li>
                  );
                })}
                {servers.length === 0 && <div className="empty">No media servers linked. Click "Scan Local Machine" above or add one manually.</div>}
              </ul>
            </div>
          </div>
        </div>
      )}

      {/* 6. 1-CLICK RADARR / SONARR MIGRATION */}
      {activeSub === 'migrate' && (
        <div className="card">
          <div className="exh-h">
            <span>1-CLICK LIBRARY MIGRATION FROM RADARR OR SONARR</span>
            <span>READ-ONLY · NON-DESTRUCTIVE</span>
          </div>
          <div className="card-body">
            <p style={{ margin: '0 0 14px', fontSize: 13.8, color: 'var(--mut)' }}>
              Pull your entire existing Movies, TV, or Anime library (monitored flags, existing file status, genres, and root folders) directly from Radarr v3 or Sonarr v3 without modifying your existing setup.
            </p>
            <div className="field-grid" style={{ marginBottom: 12 }}>
              <div className="field">
                <label>Source App</label>
                <select className="sel" value={mig.kind} onChange={(e) => setMig({ ...mig, kind: e.target.value, url: e.target.value === 'sonarr' ? 'http://127.0.0.1:8989' : 'http://127.0.0.1:7878' })}>
                  <option value="radarr">Radarr v3 (Movies)</option>
                  <option value="sonarr">Sonarr v3 (TV &amp; Anime)</option>
                </select>
              </div>
              <div className="field">
                <label>Instance URL</label>
                <input {...NO_AUTOFILL} className="in mono" value={mig.url} onChange={(e) => setMig({ ...mig, url: e.target.value })} placeholder="http://127.0.0.1:7878" />
              </div>
              <div className="field">
                <label>API Key (Optional on localhost)</label>
                <input {...NO_AUTOFILL} className="in mono secret" type="text" value={mig.apiKey} onChange={(e) => setMig({ ...mig, apiKey: e.target.value })} placeholder="Leave blank for local 127.0.0.1 or paste key" />
              </div>
              <div className="field">
                <label>Assign Quality Profile</label>
                <select className="sel" value={mig.qualityProfile} onChange={(e) => setMig({ ...mig, qualityProfile: e.target.value })}>
                  {profiles.map((p) => <option key={p.slug} value={p.slug}>{p.name}</option>)}
                </select>
              </div>
            </div>
            <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13, marginBottom: 14 }}>
              <input type="checkbox" checked={mig.importRoots} onChange={(e) => setMig({ ...mig, importRoots: e.target.checked })} />
              Also import Root Folders (Anime series from Sonarr auto-route to the Anime shelf)
            </label>
            <div className="bar" style={{ marginBottom: 0 }}>
              <button className="btn o" type="button" disabled={migBusy || !mig.url} onClick={() => runMigrate(true)}>
                <RefreshCw size={13} /> {migBusy ? 'Connecting...' : 'Preview Library (Dry Run)'}
              </button>
              <button className="btn acc" type="button" disabled={migBusy || !mig.url} onClick={() => runMigrate(false)}>
                <ArrowRightLeft size={13} /> Import Full Library
              </button>
            </div>
            {migBusy && (
              <div style={{ marginTop: 12 }}>
                {jobProg?.job === 'migrate' && jobProg.total > 0 ? (
                  <>
                    <div className="bar" style={{ marginBottom: 4, justifyContent: 'space-between' }}>
                      <span className="mmeta">
                        {jobProg.label}: <strong>{jobProg.done} / {jobProg.total}</strong> ({jobProg.percent}%)
                        {fmtEtaShort(jobProg.etaSeconds) ? ` · ${fmtEtaShort(jobProg.etaSeconds)}` : ''}
                      </span>
                      <span className="mmeta">{jobProg.detail}</span>
                    </div>
                    <div className="prog"><i style={{ width: `${jobProg.percent}%` }} /></div>
                  </>
                ) : (
                  <>
                    <div className="mmeta">{jobProg?.job === 'migrate' ? `${jobProg.label}${jobProg.detail ? ` (${jobProg.detail})` : ''}...` : `Reading ${mig.kind} library from ${mig.url}...`}</div>
                    <div className="prog indet"><i /></div>
                  </>
                )}
              </div>
            )}

            {migSummary && (
              <div style={{ marginTop: 16, padding: 14, border: '1px solid var(--line)', borderRadius: 'var(--r)', background: 'var(--bg)' }}>
                <div className="bar" style={{ marginBottom: 8 }}>
                  <strong>{migSummary.kind.toUpperCase()} {migSummary.appVersion ? `v${migSummary.appVersion}` : ''}</strong>
                  <span className={`tag ${migSummary.dryRun ? 'warn' : 'ok'}`}>{migSummary.dryRun ? 'DRY RUN PREVIEW' : `IMPORTED ${migSummary.imported} TITLES`}</span>
                </div>
                <div className="mmeta">
                  Found: {migSummary.totalFound} titles ({migSummary.availableCount} on disk · {migSummary.wantedCount} wanted{migSummary.animeCount ? ` · ${migSummary.animeCount} anime` : ''}) · Root folders: {migSummary.rootsFound}
                </div>
                {migSummary.sampleTitles?.length > 0 && (
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5, marginTop: 8 }}>
                    {migSummary.sampleTitles.map((t, i) => <span key={i} className="tag">{t}</span>)}
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      {/* 6B. SECURITY, ADMIN LOGIN & FAMILY ACCOUNTS */}
      {activeSub === 'security' && (
        <SecurityPanel
          currentUser={currentUser}
          authDisabled={authDisabled}
          onAuthRefresh={onAuthRefresh}
          flash={flash}
          setBusy={setBusy}
          askConfirm={askConfirm}
        />
      )}

      {/* 7. SYSTEM — UPDATES, VERSION SWITCHER, ROLLBACK & DB BACKUPS */}
      {activeSub === 'system' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          {restartingMsg && (
            <div className="notice" style={{ borderLeftColor: 'var(--ok)' }}>
              <strong>{restartingMsg}</strong>
              <div className="prog indet" style={{ marginTop: 8 }}><i /></div>
            </div>
          )}
          {updBusy && !restartingMsg && (
            <div className="notice">
              <strong>Contacting GitHub Releases / preparing verified update...</strong>
              <div className="prog indet" style={{ marginTop: 8 }}><i /></div>
            </div>
          )}

          <div className="card">
            <div className="exh-h">
              <span>UPDATES, VERSION SWITCHER &amp; INSTANT ROLLBACK</span>
              <div style={{ display: 'flex', gap: 6 }}>
                <button className="btn o xs" type="button" disabled={updBusy} onClick={() => loadUpdates(true)}>
                  <RefreshCw size={12} /> {updBusy ? 'Checking...' : 'Check Releases'}
                </button>
                {updStatus?.canSelfUpdate && updStatus?.hasRollback && (
                  <button className="btn bad xs" type="button" disabled={updBusy} onClick={() => applyVersionChange({ action: 'rollback' }, 'Rollback')}>
                    <RotateCcw size={12} /> Rollback{updStatus.rollbackVersion ? ` to v${updStatus.rollbackVersion}` : ''}
                  </button>
                )}
                {updStatus?.canSelfUpdate && updStatus?.updateAvailable && updStatus?.releases?.[0]?.hasBinary && (
                  <button className="btn acc xs" type="button" disabled={updBusy} onClick={() => applyVersionChange({ action: 'update', version: updStatus.releases[0].tag }, 'Update')}>
                    <Download size={12} /> Update to {updStatus.releases[0].tag}
                  </button>
                )}
              </div>
            </div>
            <div className="card-body">
              <div className="stat" style={{ marginBottom: 14 }}>
                <div><small>Current Version</small><b>v{updStatus?.currentVersion || dash?.version || '0.2.2'}</b></div>
                <div><small>Latest Release</small><b className={updStatus?.updateAvailable ? 'acc' : 'ok'}>{updStatus?.latestVersion ? `v${updStatus.latestVersion}` : 'Checking...'}</b></div>
                <div><small>Install Mode</small><b>{(updStatus?.installMode || 'native').toUpperCase()}</b></div>
                <div><small>Rollback Ready</small><b className={updStatus?.hasRollback ? 'ok' : ''}>{updStatus?.hasRollback ? `v${updStatus.rollbackVersion || 'prev'}` : 'None yet'}</b></div>
              </div>

              {updStatus?.disableReason && (
                <div className="notice" style={{ marginBottom: 12 }}>{updStatus.disableReason}</div>
              )}

              <div className="kick" style={{ marginBottom: 8 }}><History size={12} /> GitHub Releases ({(updStatus?.releases || []).length})</div>
              {(updStatus?.releases || []).length === 0 ? (
                <div className="empty" style={{ padding: 14 }}>No GitHub Releases published yet, or GitHub API unreachable.</div>
              ) : (
                <ul className="list" style={{ border: '1px solid var(--line)', borderRadius: 'var(--r)' }}>
                  {(updStatus.releases || []).map((rel) => {
                    const isCurrent = rel.version === updStatus.currentVersion;
                    return (
                      <li key={rel.tag}>
                        <div className="list-main">
                          <div className="list-title">
                            {rel.tag}
                            {isCurrent && <span className="tag ok" style={{ marginLeft: 6 }}>INSTALLED</span>}
                            {rel.hasBinary && <span className="tag acc" style={{ marginLeft: 4 }}>SHA-256 BINARY</span>}
                          </div>
                          <div className="list-sub">
                            {rel.publishedAt ? new Date(rel.publishedAt).toLocaleDateString() : ''} · <code>{rel.dockerImage}</code>
                          </div>
                        </div>
                        <div style={{ display: 'flex', gap: 6 }}>
                          {updStatus.canSelfUpdate && rel.hasBinary && !isCurrent && (
                            <button className="btn o xs" type="button" disabled={updBusy} onClick={() => applyVersionChange({ action: 'update', version: rel.tag }, `Switch to ${rel.tag}`)}>
                              <Download size={12} /> Switch to {rel.tag}
                            </button>
                          )}
                          <button className="btn o xs" type="button" onClick={() => {
                            const cmd = `docker pull ${rel.dockerImage}`;
                            navigator.clipboard?.writeText(cmd);
                            flash(`Copied: ${cmd}`);
                          }}><Copy size={12} /> Docker Tag</button>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )}
            </div>
          </div>

          <div className="grid-2">
            <div className="card">
              <div className="exh-h">
                <span>SQLITE DATABASE SNAPSHOTS</span>
                <button className="btn o xs" type="button" onClick={async () => {
                  const d = await apiFetch('/api/system/backup', { method: 'POST' });
                  flash(`Snapshot created: ${d.backup.name}`);
                  loadUpdates(false);
                }}><Plus size={12} /> Snapshot Now</button>
              </div>
              <ul className="list">
                {(updStatus?.backups || []).map((b) => (
                  <li key={b.name}>
                    <div className="list-main">
                      <div className="list-title"><code>{b.name}</code></div>
                      <div className="list-sub">{fmtBytes(b.sizeBytes)} · {timeAgo(b.createdAt)}</div>
                    </div>
                    <a className="btn o xs" href={`/api/system/backups/${encodeURIComponent(b.name)}`} download><Download size={12} /> Download</a>
                  </li>
                ))}
                {(updStatus?.backups || []).length === 0 && <div className="empty">Snapshots are automatically taken before every update or rollback.</div>}
              </ul>
            </div>

            <div className="card">
              <div className="exh-h"><span>ENGINE RUNTIME &amp; START FRESH</span><span>v{dash?.version || '0.3.0'}</span></div>
              <ul className="list">
                <li><div className="list-main"><div className="list-title">FlickArr Engine</div><div className="list-sub">Go 1.24 static binary · Pure-Go SQLite WAL · Real-time SSE · {updStatus?.arch || 'linux/amd64'}</div></div><span className="tag ok">ONLINE</span></li>
                <li><div className="list-main"><div className="list-title">Catalog Provider</div><div className="list-sub">{dash?.flickLedgerUrl || 'https://flickledger.com'} (26 Open Lists + Faceted Global Discover)</div></div><span className="tag acc">NATIVE</span></li>
                <li><div className="list-main"><div className="list-title">Local Service Auto-Detect</div><div className="list-sub">{dash?.autoDetectEnabled ? 'Enabled (scans localhost, Docker host, Compose DNS, LAN UDP)' : 'Disabled via FLICKARR_DISABLE_AUTODETECT=true'}</div></div><span className={`tag ${dash?.autoDetectEnabled ? 'ok' : 'warn'}`}>{dash?.autoDetectEnabled ? 'ENABLED' : 'DEMO SAFE'}</span></li>
                <li>
                  <div className="list-main">
                    <div className="list-title">Start Fresh · Clear Library (DB Only)</div>
                    <div className="list-sub">Removes all tracked movies &amp; TV from FlickArr DB. Disk files, settings, profiles, and shelves stay untouched.</div>
                  </div>
                  <button className="btn bad xs" type="button" onClick={async () => {
                    const ok = askConfirm ? await askConfirm({
                      tone: 'danger',
                      title: 'Clear FlickArr Library Database?',
                      message: 'Remove all tracked Movies & TV entries from FlickArr so you can start fresh or re-import cleanly.',
                      detail: 'Safe: Your video files on disk, Settings, Quality Profiles, and Shelves are NOT touched.',
                      confirmText: 'Clear Library DB',
                    }) : true;
                    if (!ok) return;
                    setBusy?.('Clearing library database...');
                    try {
                      const d = await apiFetch('/api/library/clear', { method: 'POST', body: JSON.stringify({ shelf: 'all' }) });
                      flash(`Cleared ${d.removed} tracked items from library DB`);
                      reloadAll();
                    } finally { setBusy?.(''); }
                  }}><Trash2 size={12} /> Clear Library</button>
                </li>
              </ul>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
