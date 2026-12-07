import React, { useEffect, useState } from 'react';
import {
  Check, Cloud, ExternalLink, Folder, HardDrive, Network, Plus, Radar, RefreshCw,
  Server, Star, Trash2, Zap,
} from 'lucide-react';
import { apiFetch, fmtBytes } from './api.js';

const NO_AUTOFILL = {
  autoComplete: 'off',
  'data-lpignore': 'true',
  'data-1p-ignore': 'true',
  'data-bwignore': 'true',
  'data-form-type': 'other',
  spellCheck: false,
};

const PROVIDERS = [
  {
    id: 'r2',
    name: 'Cloudflare R2',
    badge: '$0 EGRESS · RECOMMENDED',
    tone: 'acc',
    desc: 'Zero-egress object storage. Connect Cloudflare, auto-load buckets, and stream via .strm.',
    tokenUrl: 'https://dash.cloudflare.com/?to=/:account/r2/api-tokens',
    tokenLabel: 'Open Cloudflare R2 API Tokens',
    help: 'Create an R2 API Token with "Object Read & Write" permission, then paste Account ID, Access Key ID, and Secret Key below.',
  },
  {
    id: 'local',
    name: 'Local Disk',
    badge: 'HARDLINKS · FASTEST',
    tone: 'ok',
    desc: 'NVMe, HDD, or RAID folders on this server with atomic zero-copy hardlinks.',
  },
  {
    id: 'mount',
    name: 'Network / rclone Mount',
    badge: 'NFS · SMB · RCLONE',
    tone: '',
    desc: 'Mounted NAS shares or rclone VFS mounts. Uses safe copy/move instead of hardlinks.',
  },
  {
    id: 'b2',
    name: 'Backblaze B2',
    badge: 'CHEAP ARCHIVE · S3',
    tone: '',
    desc: 'Low-cost S3-compatible storage (~$6/TB/mo) with free Cloudflare egress.',
    tokenUrl: 'https://secure.backblaze.com/app_keys.htm',
    tokenLabel: 'Open Backblaze B2 App Keys',
    help: 'Create a B2 Application Key and enter your region (e.g. us-west-004), Key ID, and Application Key.',
  },
  {
    id: 'webdav',
    name: 'Hetzner Box / WebDAV',
    badge: 'BULK HTTPS STORAGE',
    tone: '',
    desc: 'Hetzner Storage Box (~€3.20/TB), Nextcloud, or Zurg over standard WebDAV.',
  },
  {
    id: 's3',
    name: 'Wasabi / MinIO / AWS S3',
    badge: 'ANY S3 COMPATIBLE',
    tone: '',
    desc: 'Works with Wasabi, Hetzner Object Storage, MinIO, Storj, Spaces, or AWS S3.',
  },
  {
    id: 'sftp',
    name: 'SFTP / Remote VPS',
    badge: 'SSH TRANSFER',
    tone: '',
    desc: 'Connect directly to another Linux server over SSH/SFTP.',
  },
];

const EMPTY_FORM = (provider = 'r2') => ({
  id: 0,
  name: provider === 'r2' ? 'Cloudflare R2 Media' : provider === 'local' ? 'Local Media Drive' : provider === 'mount' ? 'Mounted Storage' : provider === 'b2' ? 'Backblaze B2' : provider === 'webdav' ? 'Hetzner Storage Box' : provider === 'sftp' ? 'Remote Linux Server' : 'S3 Object Storage',
  provider,
  mode: provider === 'local' || provider === 'mount' ? 'direct' : 'cloud_strm',
  path: provider === 'local' ? '/media' : provider === 'mount' ? '/mnt/media' : '',
  endpoint: provider === 'webdav' ? 'https://u123456.your-storagebox.de' : '',
  region: provider === 'r2' ? 'auto' : provider === 'b2' ? 'us-west-004' : 'us-east-1',
  accountId: '',
  bucket: '',
  prefix: 'media',
  accessKey: '',
  secretKey: '',
  username: '',
  password: '',
  publicUrl: '',
  localStrmDir: '/media/cloud-strm',
  isDefault: false,
});

export default function StoragePanel({ dash, reloadAll, flash, setBusy, askConfirm }) {
  const [targets, setTargets] = useState([]);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [form, setForm] = useState(EMPTY_FORM('r2'));
  const [buckets, setBuckets] = useState([]);
  const [newBucketName, setNewBucketName] = useState('');
  const [testRes, setTestRes] = useState(null);
  const [testing, setTesting] = useState(false);
  const [cardTestMap, setCardTestMap] = useState({});

  // Local folder browser state
  const [browsePath, setBrowsePath] = useState('/');
  const [browseEntries, setBrowseEntries] = useState([]);
  const [browseOpen, setBrowseOpen] = useState(false);

  // Auto-detect drives & rclone.conf state
  const [detecting, setDetecting] = useState(false);
  const [detected, setDetected] = useState(null);

  async function loadTargets() {
    try {
      const d = await apiFetch('/api/storage');
      setTargets(d.items || []);
    } catch {}
  }

  useEffect(() => { loadTargets(); }, []);

  function pickProvider(pid) {
    setForm(EMPTY_FORM(pid));
    setBuckets([]);
    setTestRes(null);
    setBrowseOpen(false);
    setWizardOpen(true);
  }

  async function openFolderBrowser(startPath) {
    const p = startPath || form.path || '/';
    try {
      const d = await apiFetch(`/api/storage/browse?path=${encodeURIComponent(p)}`);
      setBrowsePath(d.path || p);
      setBrowseEntries(d.entries || []);
      setBrowseOpen(true);
    } catch (err) {
      flash(err.message);
    }
  }

  async function runWizardTest() {
    setTesting(true);
    setTestRes(null);
    setBusy?.(`Testing ${form.provider.toUpperCase()} connection...`);
    try {
      const d = await apiFetch('/api/storage/test', { method: 'POST', body: JSON.stringify(form) });
      setTestRes(d.result);
      if (d.result?.buckets?.length) {
        setBuckets(d.result.buckets);
        if (!form.bucket) setForm((f) => ({ ...f, bucket: d.result.buckets[0] }));
      }
      if (d.result?.endpoint && !form.endpoint && (form.provider === 'r2' || form.provider === 'b2')) {
        setForm((f) => ({ ...f, endpoint: d.result.endpoint }));
      }
    } catch (err) {
      setTestRes({ ok: false, message: err.message });
    }
    setTesting(false);
    setBusy?.('');
  }

  async function createBucket() {
    if (!newBucketName.trim()) return;
    setBusy?.(`Creating bucket "${newBucketName.trim()}"...`);
    try {
      const d = await apiFetch('/api/storage/create-bucket', {
        method: 'POST',
        body: JSON.stringify({ ...form, bucket: newBucketName.trim() }),
      });
      setBuckets((prev) => Array.from(new Set([d.bucket, ...prev])));
      setForm((f) => ({ ...f, bucket: d.bucket }));
      setNewBucketName('');
      flash(`Created bucket "${d.bucket}"`);
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  async function saveTarget(e) {
    e.preventDefault();
    setBusy?.('Saving storage target...');
    try {
      await apiFetch('/api/storage', { method: 'POST', body: JSON.stringify(form) });
      flash(`Saved storage target "${form.name}"`);
      setWizardOpen(false);
      await loadTargets();
      reloadAll();
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  async function testSavedTarget(t) {
    setCardTestMap((m) => ({ ...m, [t.id]: { loading: true } }));
    try {
      const d = await apiFetch(`/api/storage/${t.id}/test`, { method: 'POST' });
      setCardTestMap((m) => ({ ...m, [t.id]: d.result }));
    } catch (err) {
      setCardTestMap((m) => ({ ...m, [t.id]: { ok: false, message: err.message } }));
    }
  }

  async function deleteTarget(t) {
    const ok = askConfirm ? await askConfirm({
      tone: 'danger',
      title: `Remove "${t.name}"?`,
      message: 'Remove this storage target from FlickArr settings?',
      detail: 'Safe: No files on your disk or cloud bucket will be deleted.',
      confirmText: 'Remove Target',
    }) : true;
    if (!ok) return;
    await apiFetch(`/api/storage/${t.id}`, { method: 'DELETE' });
    flash(`Removed "${t.name}"`);
    await loadTargets();
    reloadAll();
  }

  async function runDetect() {
    setDetecting(true);
    setBusy?.('Scanning local drives, mounts & rclone.conf...');
    try {
      const d = await apiFetch('/api/storage/detect', { method: 'POST' });
      setDetected(d);
      flash(`Found ${(d.mounts || []).length} drive(s)/mount(s) and ${(d.rcloneRemotes || []).length} rclone remote(s)`);
    } catch (err) {
      flash(err.message);
    }
    setDetecting(false);
    setBusy?.('');
  }

  async function importRclone(remote) {
    setBusy?.(`Importing rclone remote "${remote.name}"...`);
    try {
      await apiFetch('/api/storage/import-rclone', {
        method: 'POST',
        body: JSON.stringify({ remoteName: remote.name }),
      });
      flash(`Imported "${remote.name}" (${remote.provider.toUpperCase()})`);
      await loadTargets();
      reloadAll();
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  const activeProv = PROVIDERS.find((p) => p.id === form.provider) || PROVIDERS[0];
  const isS3 = form.provider === 'r2' || form.provider === 'b2' || form.provider === 's3';

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      {/* Configured Storage Targets */}
      <div className="card">
        <div className="exh-h">
          <span>CONFIGURED MEDIA STORAGE TARGETS ({targets.length})</span>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {dash?.autoDetectEnabled && (
              <button className="btn o xs" type="button" disabled={detecting} onClick={runDetect}>
                <Radar size={12} /> {detecting ? 'Scanning...' : 'Scan Drives & rclone.conf'}
              </button>
            )}
            <button className="btn acc xs" type="button" onClick={() => setWizardOpen((v) => !v)}>
              <Plus size={12} /> {wizardOpen ? 'Close Wizard' : 'Add Storage'}
            </button>
          </div>
        </div>

        {targets.length === 0 ? (
          <div className="empty">
            No storage targets configured yet. Choose a provider below (Local Disk, Cloudflare R2, Backblaze B2, Hetzner WebDAV, S3, or SFTP) to set where your media lives.
          </div>
        ) : (
          <ul className="list">
            {targets.map((t) => {
              const tr = cardTestMap[t.id];
              const usedPct = t.totalBytes > 0 ? Math.min(100, Math.round(((t.totalBytes - t.freeBytes) / t.totalBytes) * 100)) : 0;
              return (
                <li key={t.id}>
                  <div className="list-main">
                    <div className="list-title" style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      {t.provider === 'local' ? <HardDrive size={14} /> : t.provider === 'mount' ? <Network size={14} /> : <Cloud size={14} />}
                      <span>{t.name}</span>
                      <span className={`tag ${t.provider === 'r2' || t.provider === 'local' ? 'acc' : ''}`}>{t.provider.toUpperCase()}</span>
                      <span className="tag">{t.mode === 'cloud_strm' ? 'CLOUD + .STRM' : t.mode === 'cloud_mirror' ? 'CLOUD MIRROR' : 'DIRECT'}</span>
                      {t.isDefault && <span className="tag ok"><Star size={10} /> DEFAULT</span>}
                      {t.hasSecret && <span className="tag ok">KEY SAVED</span>}
                    </div>
                    <div className="list-sub">
                      {t.path && <span>{t.path}</span>}
                      {t.bucket && <span>bucket: <code>{t.bucket}</code>{t.prefix ? `/${t.prefix}` : ''}</span>}
                      {t.endpoint && <span> · {t.endpoint}</span>}
                      {t.publicUrl && <span> · CDN: {t.publicUrl}</span>}
                    </div>
                    {t.totalBytes > 0 && (
                      <div style={{ maxWidth: 320, marginTop: 6 }}>
                        <div className="mmeta">{fmtBytes(t.freeBytes)} free of {fmtBytes(t.totalBytes)} ({usedPct}% used)</div>
                        <div className="prog"><i style={{ width: `${usedPct}%` }} /></div>
                      </div>
                    )}
                    {tr && !tr.loading && (
                      <div style={{ marginTop: 5 }}>
                        <span className={`tag ${tr.ok ? 'ok' : 'bad'}`}>{tr.ok ? 'OK' : 'FAIL'} · {tr.message}{tr.latencyMs ? ` (${tr.latencyMs}ms)` : ''}</span>
                      </div>
                    )}
                  </div>
                  <div style={{ display: 'flex', gap: 6 }}>
                    <button className="btn o xs" type="button" disabled={tr?.loading} onClick={() => testSavedTarget(t)}>
                      <Zap size={12} /> {tr?.loading ? '...' : 'Test'}
                    </button>
                    <button className="btn bad xs" type="button" onClick={() => deleteTarget(t)}><Trash2 size={12} /></button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      {/* Auto-Detected Drives & Local rclone.conf Remotes */}
      {detected && (
        <div className="card">
          <div className="exh-h">
            <span>AUTO-DETECTED SERVER DRIVES &amp; RCLONE REMOTES</span>
            <span>{(detected.mounts || []).length} DRIVES · {(detected.rcloneRemotes || []).length} RCLONE</span>
          </div>
          <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            {(detected.rcloneRemotes || []).length > 0 && (
              <div>
                <div className="kick" style={{ marginBottom: 6 }}>Local rclone.conf Remotes (1-Click Server-Side Import)</div>
                <ul className="list" style={{ border: '1px solid var(--line)', borderRadius: 'var(--r)' }}>
                  {detected.rcloneRemotes.map((r) => (
                    <li key={r.name}>
                      <div className="list-main">
                        <div className="list-title">{r.name} <span className="tag acc">{r.provider.toUpperCase()}</span></div>
                        <div className="list-sub">{r.endpoint || r.type} · from <code>{r.source}</code></div>
                      </div>
                      <button className="btn acc xs" type="button" onClick={() => importRclone(r)}>
                        <Plus size={12} /> Import Remote
                      </button>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {(detected.mounts || []).length > 0 && (
              <div>
                <div className="kick" style={{ marginBottom: 6 }}>Mounted Drives &amp; Network Shares</div>
                <div className="bar" style={{ marginBottom: 0 }}>
                  {detected.mounts.map((m) => (
                    <button
                      key={m.path}
                      type="button"
                      className="btn o xs"
                      onClick={() => {
                        setForm({
                          ...EMPTY_FORM(m.provider),
                          name: `${m.provider === 'mount' ? 'Mount' : 'Drive'} (${m.path})`,
                          path: m.path,
                        });
                        setWizardOpen(true);
                      }}
                    >
                      <HardDrive size={12} /> {m.path} ({fmtBytes(m.freeBytes)} free · {m.fsType})
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/* Provider Picker Cards */}
      <div className="card">
        <div className="exh-h">
          <span>ADD STORAGE TARGET · CHOOSE PROVIDER</span>
          <span>LOCAL · CLOUDFLARE R2 · B2 · S3 · WEBDAV · SFTP</span>
        </div>
        <div className="card-body">
          <div className="grid-3">
            {PROVIDERS.map((p) => {
              const active = wizardOpen && form.provider === p.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => pickProvider(p.id)}
                  style={{
                    textAlign: 'left',
                    padding: 14,
                    borderRadius: 6,
                    border: `1px solid ${active ? 'var(--acc)' : 'var(--line)'}`,
                    background: active ? 'var(--acc2)' : 'var(--bg)',
                    cursor: 'pointer',
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 6,
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                    <strong style={{ fontSize: 14.5, color: 'var(--fg)' }}>{p.name}</strong>
                    <span className={`tag ${p.tone}`}>{p.badge}</span>
                  </div>
                  <span style={{ fontSize: 12.6, color: 'var(--mut)', lineHeight: 1.45 }}>{p.desc}</span>
                </button>
              );
            })}
          </div>

          {/* Guided Connect Wizard Form */}
          {wizardOpen && (
            <form onSubmit={saveTarget} style={{ marginTop: 18, paddingTop: 18, borderTop: '1px solid var(--line)', display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
                <div className="kick" style={{ marginBottom: 0 }}>
                  GUIDED CONNECT · {activeProv.name.toUpperCase()}
                </div>
                {activeProv.tokenUrl && (
                  <a className="btn o xs" href={activeProv.tokenUrl} target="_blank" rel="noopener noreferrer">
                    <ExternalLink size={12} /> {activeProv.tokenLabel}
                  </a>
                )}
              </div>

              {activeProv.help && (
                <div className="notice" style={{ marginBottom: 0 }}>{activeProv.help}</div>
              )}

              <div className="field-grid">
                <div className="field">
                  <label>Display Name</label>
                  <input className="in" {...NO_AUTOFILL} required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
                </div>
                <div className="field">
                  <label>Storage Mode</label>
                  <select className="sel" value={form.mode} onChange={(e) => setForm({ ...form, mode: e.target.value })}>
                    {(form.provider === 'local' || form.provider === 'mount') ? (
                      <option value="direct">Direct Disk / Mount</option>
                    ) : (
                      <>
                        <option value="cloud_strm">Cloud Upload + Local .strm (Jellyfin / Emby Direct Stream)</option>
                        <option value="cloud_mirror">Cloud Mirror / Backup (Keep Local Copy)</option>
                        <option value="direct">Remote Target Only</option>
                      </>
                    )}
                  </select>
                </div>
              </div>

              {/* Local or Mount Path + Visual Folder Browser */}
              {(form.provider === 'local' || form.provider === 'mount') && (
                <div className="field">
                  <label>{form.provider === 'local' ? 'Local Directory Path' : 'Mount Directory Path (NFS / SMB / rclone)'}</label>
                  <div className="bar" style={{ marginBottom: 0 }}>
                    <input className="in mono grow" {...NO_AUTOFILL} required value={form.path} onChange={(e) => setForm({ ...form, path: e.target.value })} placeholder="/media/movies" />
                    {dash?.autoDetectEnabled && (
                      <button className="btn o" type="button" onClick={() => openFolderBrowser(form.path || '/')}>
                        <Folder size={14} /> Browse Server
                      </button>
                    )}
                  </div>
                  {browseOpen && (
                    <div style={{ marginTop: 8, padding: 10, border: '1px solid var(--line)', borderRadius: 6, background: 'var(--bg)' }}>
                      <div className="bar" style={{ marginBottom: 8, justifyContent: 'space-between' }}>
                        <code style={{ fontSize: 12.5 }}>{browsePath}</code>
                        <div style={{ display: 'flex', gap: 6 }}>
                          {browsePath !== '/' && (
                            <button className="btn o xs" type="button" onClick={() => openFolderBrowser(browsePath.split('/').slice(0, -1).join('/') || '/')}>↑ Up</button>
                          )}
                          <button className="btn acc xs" type="button" onClick={() => { setForm({ ...form, path: browsePath }); setBrowseOpen(false); }}>
                            <Check size={12} /> Select This Folder
                          </button>
                        </div>
                      </div>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, maxHeight: 160, overflow: 'auto' }}>
                        {browseEntries.map((en) => (
                          <button key={en.path} type="button" className="chip" onClick={() => openFolderBrowser(en.path)}>
                            <Folder size={11} /> {en.name}
                          </button>
                        ))}
                        {browseEntries.length === 0 && <span className="mmeta">No subdirectories.</span>}
                      </div>
                    </div>
                  )}
                </div>
              )}

              {/* Cloudflare R2 / Backblaze B2 / Generic S3 Fields */}
              {isS3 && (
                <>
                  <div className="field-grid">
                    {form.provider === 'r2' ? (
                      <div className="field">
                        <label>Cloudflare Account ID</label>
                        <input
                          className="in mono"
                          {...NO_AUTOFILL}
                          placeholder="e.g. 9f3c... (from Cloudflare R2 dashboard URL)"
                          value={form.accountId}
                          onChange={(e) => {
                            const acct = e.target.value.trim();
                            setForm({
                              ...form,
                              accountId: acct,
                              endpoint: acct ? `https://${acct}.r2.cloudflarestorage.com` : '',
                            });
                          }}
                        />
                      </div>
                    ) : (
                      <div className="field">
                        <label>Region</label>
                        <input className="in mono" {...NO_AUTOFILL} value={form.region} onChange={(e) => setForm({ ...form, region: e.target.value })} placeholder="us-west-004 or us-east-1" />
                      </div>
                    )}
                    <div className="field">
                      <label>S3 Endpoint URL (Auto-Filled for R2)</label>
                      <input className="in mono" {...NO_AUTOFILL} value={form.endpoint} onChange={(e) => setForm({ ...form, endpoint: e.target.value })} placeholder="https://<account>.r2.cloudflarestorage.com" />
                    </div>
                  </div>

                  {/* Full-width Access Key & Secret Key (never squished!) */}
                  <div className="field">
                    <label>Access Key ID</label>
                    <input className="in mono" {...NO_AUTOFILL} required value={form.accessKey} onChange={(e) => setForm({ ...form, accessKey: e.target.value })} placeholder="Paste full Access Key ID" />
                  </div>
                  <div className="field">
                    <label>Secret Access Key</label>
                    <input className="in mono secret" {...NO_AUTOFILL} required={!form.id} value={form.secretKey} onChange={(e) => setForm({ ...form, secretKey: e.target.value })} placeholder="Paste full Secret Access Key" />
                  </div>

                  {/* Live Bucket Picker + Create Bucket */}
                  <div className="field-grid">
                    <div className="field">
                      <label>Bucket Name {buckets.length > 0 ? `(${buckets.length} Loaded)` : ''}</label>
                      {buckets.length > 0 ? (
                        <select className="sel" value={form.bucket} onChange={(e) => setForm({ ...form, bucket: e.target.value })}>
                          {buckets.map((b) => <option key={b} value={b}>{b}</option>)}
                        </select>
                      ) : (
                        <input className="in mono" {...NO_AUTOFILL} value={form.bucket} onChange={(e) => setForm({ ...form, bucket: e.target.value })} placeholder="Click Connect to load buckets, or type bucket name" />
                      )}
                    </div>
                    <div className="field">
                      <label>Folder Prefix (Optional)</label>
                      <input className="in mono" {...NO_AUTOFILL} value={form.prefix} onChange={(e) => setForm({ ...form, prefix: e.target.value })} placeholder="media" />
                    </div>
                  </div>

                  {testRes?.ok && (
                    <div className="bar" style={{ marginBottom: 0 }}>
                      <input className="in mono grow" {...NO_AUTOFILL} placeholder="Create a new bucket (lowercase, e.g. flickarr-media)" value={newBucketName} onChange={(e) => setNewBucketName(e.target.value)} />
                      <button className="btn o xs" type="button" onClick={createBucket}><Plus size={12} /> Create Bucket</button>
                    </div>
                  )}

                  {form.mode === 'cloud_strm' && (
                    <div className="field-grid">
                      <div className="field">
                        <label>Public / Custom CDN Domain (For .strm Streaming)</label>
                        <input className="in mono" {...NO_AUTOFILL} value={form.publicUrl} onChange={(e) => setForm({ ...form, publicUrl: e.target.value })} placeholder="https://media.yourdomain.com (or R2.dev URL)" />
                      </div>
                      <div className="field">
                        <label>Local .strm Output Folder</label>
                        <input className="in mono" {...NO_AUTOFILL} value={form.localStrmDir} onChange={(e) => setForm({ ...form, localStrmDir: e.target.value })} placeholder="/media/cloud-strm" />
                      </div>
                    </div>
                  )}
                </>
              )}

              {/* WebDAV / SFTP Fields */}
              {(form.provider === 'webdav' || form.provider === 'sftp') && (
                <>
                  <div className="field-grid">
                    <div className="field">
                      <label>{form.provider === 'webdav' ? 'WebDAV HTTPS URL' : 'SFTP Host:Port'}</label>
                      <input className="in mono" {...NO_AUTOFILL} required value={form.endpoint} onChange={(e) => setForm({ ...form, endpoint: e.target.value })} placeholder={form.provider === 'webdav' ? 'https://u123456.your-storagebox.de' : '141.94.99.61:22'} />
                    </div>
                    <div className="field">
                      <label>Remote Folder Path</label>
                      <input className="in mono" {...NO_AUTOFILL} value={form.path} onChange={(e) => setForm({ ...form, path: e.target.value })} placeholder="/media" />
                    </div>
                  </div>
                  <div className="field-grid">
                    <div className="field">
                      <label>Username</label>
                      <input className="in mono" {...NO_AUTOFILL} value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} placeholder="u123456 or root" />
                    </div>
                    <div className="field">
                      <label>Password / Access Secret</label>
                      <input className="in mono secret" {...NO_AUTOFILL} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} placeholder="Optional if using SSH key" />
                    </div>
                  </div>
                </>
              )}

              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 13.5 }}>
                <input type="checkbox" checked={form.isDefault} onChange={(e) => setForm({ ...form, isDefault: e.target.checked })} />
                Set as Default Storage Target
              </label>

              {testRes && (
                <div className="notice" style={{ borderLeftColor: testRes.ok ? 'var(--ok)' : 'var(--bad)', marginBottom: 0 }}>
                  <strong>{testRes.ok ? 'Connected' : 'Connection Failed'}:</strong> {testRes.message}
                  {testRes.latencyMs > 0 ? ` (${testRes.latencyMs}ms)` : ''}
                  {testRes.totalBytes > 0 ? ` · ${fmtBytes(testRes.freeBytes)} free of ${fmtBytes(testRes.totalBytes)}` : ''}
                </div>
              )}

              <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                <button className="btn o" type="button" disabled={testing} onClick={runWizardTest}>
                  <RefreshCw size={13} /> {testing ? 'Connecting...' : isS3 ? 'Connect & Load Buckets' : 'Test Connection'}
                </button>
                <button className="btn acc" type="submit">
                  <Check size={14} /> Save Storage Target
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
