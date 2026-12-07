import React, { useEffect, useState } from 'react';
import { Check, Copy, Key, Lock, Plus, RefreshCw, Shield, Trash2, UserPlus, Users } from 'lucide-react';
import { apiFetch, timeAgo } from './api.js';

const NO_AUTOFILL = {
  autoComplete: 'off',
  'data-lpignore': 'true',
  'data-1p-ignore': 'true',
  'data-bwignore': 'true',
  'data-form-type': 'other',
  spellCheck: false,
};

export default function SecurityPanel({ currentUser, authDisabled, onAuthRefresh, flash, setBusy, askConfirm }) {
  const [users, setUsers] = useState([]);
  const [authCfg, setAuthCfg] = useState(null);

  // Change own credentials
  const [ownForm, setOwnForm] = useState({
    currentPassword: '',
    newUsername: currentUser?.username || '',
    displayName: currentUser?.displayName || '',
    newPassword: '',
  });

  // Create family / member / admin account
  const [newUser, setNewUser] = useState({
    username: '',
    displayName: '',
    password: '',
    role: 'member',
    autoApprove: false,
  });

  async function loadAll() {
    try {
      const [uRes, sRes] = await Promise.all([
        apiFetch('/api/users'),
        apiFetch('/api/settings/auth'),
      ]);
      setUsers(uRes.users || []);
      if (sRes.settings) setAuthCfg(sRes.settings);
    } catch {}
  }

  useEffect(() => { loadAll(); }, []);

  async function updateOwnAccount(e) {
    e.preventDefault();
    setBusy?.('Updating account credentials...');
    try {
      await apiFetch('/api/auth/password', { method: 'POST', body: JSON.stringify(ownForm) });
      setOwnForm((f) => ({ ...f, currentPassword: '', newPassword: '' }));
      flash('Account credentials updated');
      onAuthRefresh?.();
      loadAll();
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  async function createMember(e) {
    e.preventDefault();
    setBusy?.('Creating account...');
    try {
      await apiFetch('/api/users', { method: 'POST', body: JSON.stringify(newUser) });
      setNewUser({ username: '', displayName: '', password: '', role: 'member', autoApprove: false });
      flash(`Created ${newUser.role} account "${newUser.username}"`);
      loadAll();
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  async function toggleAutoApprove(u) {
    await apiFetch(`/api/users/${u.id}`, {
      method: 'PATCH',
      body: JSON.stringify({
        username: u.username,
        displayName: u.displayName,
        role: u.role,
        autoApprove: !u.autoApprove,
      }),
    });
    flash(`${u.username}: Auto-Approve ${!u.autoApprove ? 'ON' : 'OFF'}`);
    loadAll();
  }

  async function deleteUser(u) {
    const ok = askConfirm ? await askConfirm({
      tone: 'danger',
      title: `Delete Account "${u.username}"?`,
      message: 'This user will immediately be signed out and lose access to FlickArr.',
      confirmText: 'Delete Account',
    }) : true;
    if (!ok) return;
    try {
      await apiFetch(`/api/users/${u.id}`, { method: 'DELETE' });
      flash(`Deleted account "${u.username}"`);
      loadAll();
    } catch (err) {
      flash(err.message);
    }
  }

  async function saveAuthSettings(rotateApiKey = false) {
    if (!authCfg) return;
    setBusy?.(rotateApiKey ? 'Rotating API key...' : 'Saving security settings...');
    try {
      const d = await apiFetch('/api/settings/auth', {
        method: 'PUT',
        body: JSON.stringify({
          trustProxyHeader: authCfg.trustProxyHeader,
          proxyHeaderName: authCfg.proxyHeaderName,
          rotateApiKey,
        }),
      });
      if (d.settings) setAuthCfg(d.settings);
      flash(rotateApiKey ? 'Rotated FlickArr API key' : 'Saved SSO & security settings');
    } catch (err) {
      flash(err.message);
    }
    setBusy?.('');
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      {authDisabled && (
        <div className="notice">
          <strong>Public Demo Mode:</strong> Authentication is disabled via <code>FLICKARR_DISABLE_AUTH=true</code> so visitors can test FlickArr freely. On your own server, leave it unset to require Admin/Family sign-in.
        </div>
      )}

      <div className="grid-2">
        {/* Admin Password & Username Update */}
        <div className="card">
          <div className="exh-h">
            <span><Lock size={12} style={{ verticalAlign: '-2px', marginRight: 5 }} /> YOUR ADMIN LOGIN</span>
            <span>{currentUser?.username || 'admin'}</span>
          </div>
          <form className="card-body" onSubmit={updateOwnAccount} style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {currentUser?.mustChangePassword && (
              <div className="notice" style={{ borderLeftColor: 'var(--warn)', marginBottom: 2 }}>
                <strong>Default password active:</strong> Change <code>flickarr</code> to your own strong password now.
              </div>
            )}
            <div className="field-grid">
              <div className="field">
                <label>Username</label>
                <input className="in" {...NO_AUTOFILL} value={ownForm.newUsername} onChange={(e) => setOwnForm({ ...ownForm, newUsername: e.target.value })} />
              </div>
              <div className="field">
                <label>Display Name</label>
                <input className="in" {...NO_AUTOFILL} value={ownForm.displayName} onChange={(e) => setOwnForm({ ...ownForm, displayName: e.target.value })} />
              </div>
            </div>
            <div className="field">
              <label>Current Password</label>
              <input className="in secret" {...NO_AUTOFILL} required={!authDisabled} disabled={authDisabled} value={ownForm.currentPassword} onChange={(e) => setOwnForm({ ...ownForm, currentPassword: e.target.value })} placeholder="Default is flickarr" />
            </div>
            <div className="field">
              <label>New Password (Min 4 Chars)</label>
              <input className="in secret" {...NO_AUTOFILL} disabled={authDisabled} value={ownForm.newPassword} onChange={(e) => setOwnForm({ ...ownForm, newPassword: e.target.value })} placeholder="Leave blank to only update username/name" />
            </div>
            <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
              <button className="btn acc" type="submit" disabled={authDisabled}><Check size={14} /> Update My Login</button>
            </div>
          </form>
        </div>

        {/* Create Family / Request-Only Account */}
        <div className="card">
          <div className="exh-h">
            <span><UserPlus size={12} style={{ verticalAlign: '-2px', marginRight: 5 }} /> ADD FAMILY / MEMBER ACCOUNT</span>
            <span>REQUEST-ONLY OR ADMIN</span>
          </div>
          <form className="card-body" onSubmit={createMember} style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div className="field-grid">
              <div className="field">
                <label>Username</label>
                <input className="in" {...NO_AUTOFILL} required value={newUser.username} onChange={(e) => setNewUser({ ...newUser, username: e.target.value })} placeholder="e.g. alex" />
              </div>
              <div className="field">
                <label>Display Name</label>
                <input className="in" {...NO_AUTOFILL} value={newUser.displayName} onChange={(e) => setNewUser({ ...newUser, displayName: e.target.value })} placeholder="e.g. Alex" />
              </div>
            </div>
            <div className="field-grid">
              <div className="field">
                <label>Role</label>
                <select className="sel" value={newUser.role} onChange={(e) => setNewUser({ ...newUser, role: e.target.value })}>
                  <option value="member">Family / Member (Discover + Requests Only)</option>
                  <option value="admin">Admin (Full Control)</option>
                </select>
              </div>
              <div className="field">
                <label>Password</label>
                <input className="in secret" {...NO_AUTOFILL} required value={newUser.password} onChange={(e) => setNewUser({ ...newUser, password: e.target.value })} placeholder="Min 4 characters" />
              </div>
            </div>
            {newUser.role === 'member' && (
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 13.5 }}>
                <input type="checkbox" checked={newUser.autoApprove} onChange={(e) => setNewUser({ ...newUser, autoApprove: e.target.checked })} />
                Auto-Approve requests from this family member straight into Library
              </label>
            )}
            <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
              <button className="btn acc" type="submit"><Plus size={14} /> Create Account</button>
            </div>
          </form>
        </div>
      </div>

      {/* Accounts Table */}
      <div className="card">
        <div className="exh-h">
          <span><Users size={12} style={{ verticalAlign: '-2px', marginRight: 5 }} /> ACCOUNTS ({users.length})</span>
          <span>PBKDF2-SHA256 · 30-DAY HTTPONLY SESSIONS</span>
        </div>
        <ul className="list">
          {users.map((u) => (
            <li key={u.id}>
              <div className="list-main">
                <div className="list-title" style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                  <span>{u.displayName || u.username}</span>
                  <code style={{ fontSize: 12, color: 'var(--mut)' }}>@{u.username}</code>
                  <span className={`tag ${u.role === 'admin' ? 'acc' : ''}`}>{u.role.toUpperCase()}</span>
                  {u.autoApprove && u.role === 'member' && <span className="tag ok">AUTO-APPROVE</span>}
                  {u.mustChangePassword && <span className="tag warn">DEFAULT PASSWORD</span>}
                </div>
                <div className="list-sub">
                  {u.lastLoginAt ? `Last sign-in ${timeAgo(u.lastLoginAt)}` : 'Never signed in yet'}
                </div>
              </div>
              <div style={{ display: 'flex', gap: 6 }}>
                {u.role === 'member' && (
                  <button className="btn o xs" type="button" onClick={() => toggleAutoApprove(u)}>
                    {u.autoApprove ? 'Disable Auto-Approve' : 'Enable Auto-Approve'}
                  </button>
                )}
                <button className="btn bad xs" type="button" onClick={() => deleteUser(u)}><Trash2 size={12} /></button>
              </div>
            </li>
          ))}
        </ul>
      </div>

      {/* API Key & Reverse Proxy / Cloudflare Access SSO */}
      {authCfg && (
        <div className="card">
          <div className="exh-h">
            <span><Shield size={12} style={{ verticalAlign: '-2px', marginRight: 5 }} /> API KEY &amp; CLOUDFLARE ACCESS / PROXY SSO</span>
            <span>AUTOMATION &amp; ZERO TRUST</span>
          </div>
          <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div className="field">
              <label>FlickArr Personal API Key (Header: X-Api-Key)</label>
              <div className="bar" style={{ marginBottom: 0 }}>
                <input className="in mono grow" readOnly value={authCfg.apiKey} />
                <button className="btn o" type="button" onClick={() => { navigator.clipboard?.writeText(authCfg.apiKey); flash('Copied API key'); }}>
                  <Copy size={13} /> Copy
                </button>
                <button className="btn o" type="button" onClick={() => saveAuthSettings(true)}>
                  <RefreshCw size={13} /> Rotate
                </button>
              </div>
            </div>

            <div style={{ paddingTop: 12, borderTop: '1px solid var(--line)', display: 'flex', flexDirection: 'column', gap: 10 }}>
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 13.8, fontWeight: 600 }}>
                <input
                  type="checkbox"
                  checked={!!authCfg.trustProxyHeader}
                  onChange={(e) => setAuthCfg({ ...authCfg, trustProxyHeader: e.target.checked })}
                />
                Trust Reverse Proxy / Cloudflare Access SSO Header (Skip Login Screen When Authenticated by Proxy)
              </label>
              <div className="field">
                <label>Trusted Identity Header Name</label>
                <input
                  className="in mono"
                  {...NO_AUTOFILL}
                  value={authCfg.proxyHeaderName || ''}
                  onChange={(e) => setAuthCfg({ ...authCfg, proxyHeaderName: e.target.value })}
                  placeholder="Cf-Access-Authenticated-User-Email or Remote-User"
                />
              </div>
              <div className="bar" style={{ marginBottom: 0, justifyContent: 'flex-end' }}>
                <button className="btn acc" type="button" onClick={() => saveAuthSettings(false)}>
                  <Key size={13} /> Save SSO Settings
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
