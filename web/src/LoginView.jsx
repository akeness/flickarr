import React, { useState } from 'react';
import { Lock, LogIn, Moon, Shield, Sun } from 'lucide-react';
import { apiFetch } from './api.js';

export default function LoginView({ defaultPasswordActive, version, theme, onToggleTheme, onSuccess }) {
  const [username, setUsername] = useState(defaultPasswordActive ? 'admin' : '');
  const [password, setPassword] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(e) {
    e.preventDefault();
    setErr('');
    setBusy(true);
    try {
      const d = await apiFetch('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      });
      if (d.ok && d.user) {
        onSuccess(d.user);
      } else {
        setErr(d.error || 'Sign-in failed');
      }
    } catch (ex) {
      setErr(ex.message || 'Invalid username or password');
    }
    setBusy(false);
  }

  return (
    <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center', padding: 20 }}>
      <div style={{ width: 'min(420px, 100%)', display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
          <div className="logo" style={{ cursor: 'default' }}>
            Flick<b>Arr</b><i />
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span className="tl" style={{ display: 'inline' }}>v{version || '0.4.0'}</span>
            <button className="tg" type="button" onClick={onToggleTheme} title="Toggle theme">
              {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </button>
          </div>
        </div>

        <div className="card">
          <div className="exh-h">
            <span><Lock size={12} style={{ verticalAlign: '-2px', marginRight: 5 }} /> SIGN IN TO FLICKARR</span>
            <span>PROTECTED INSTANCE</span>
          </div>
          <form className="card-body" onSubmit={submit} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            {defaultPasswordActive && (
              <div className="notice" style={{ marginBottom: 2 }}>
                <strong>First-time setup:</strong> Default admin login is <code>admin</code> / <code>flickarr</code>. Change it right after signing in under <strong>Settings → Security &amp; Users</strong>.
              </div>
            )}

            {err && (
              <div className="notice" style={{ borderLeftColor: 'var(--bad)', marginBottom: 2, color: 'var(--bad)' }}>
                {err}
              </div>
            )}

            <div className="field">
              <label htmlFor="fa-user">Username</label>
              <input
                id="fa-user"
                className="in"
                autoComplete="username"
                autoFocus
                required
                placeholder="admin"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
            </div>

            <div className="field">
              <label htmlFor="fa-pass">Password</label>
              <input
                id="fa-pass"
                className="in"
                type="password"
                autoComplete="current-password"
                required
                placeholder="Enter password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>

            <button className="btn acc" type="submit" disabled={busy} style={{ width: '100%', minHeight: 40, marginTop: 4 }}>
              <LogIn size={15} /> {busy ? 'Signing in...' : 'Sign In'}
            </button>
          </form>
        </div>

        <div className="mmeta" style={{ textAlign: 'center', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 6 }}>
          <Shield size={12} /> Admin &amp; Family Request accounts · Self-hosted MIT
        </div>
      </div>
    </div>
  );
}
