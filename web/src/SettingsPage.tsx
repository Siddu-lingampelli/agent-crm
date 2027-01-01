import './AdminPro.css';
import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowUpRight,
  Check,
  Database,
  Download,
  Eye,
  EyeOff,
  FileInput,
  KeyRound,
  Loader2,
  LockKeyhole,
  Mail,
  Plug,
  RefreshCw,
  ShieldCheck,
  Upload,
  Webhook,
} from 'lucide-react';
import { api, getCsrfToken, type MailOAuthConfig } from './api';
import { ConfirmDialog, FormField, Input } from './components';
import { AdminError, AdminLoading } from './AdminArea';
import { useAdminData, type AccountIdentity } from './admin-data';

export function SettingsPage() {
  const location = useLocation();
  const [confirmGmailDelete, setConfirmGmailDelete] = useState(false);
  const copyTimer = useRef<number | null>(null);
  const identity = useAdminData(() => api.get<AccountIdentity>('/auth/me'), 'settings-identity');
  const [current, setCurrent] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [show, setShow] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [backupBusy, setBackupBusy] = useState<'download' | 'import' | null>(null);
  const [backupError, setBackupError] = useState('');
  const [backupMsg, setBackupMsg] = useState('');
  const [pendingImport, setPendingImport] = useState<File | null>(null);
  const [confirmRestoreOpen, setConfirmRestoreOpen] = useState(false);
  const [gmailCfg, setGmailCfg] = useState<MailOAuthConfig | null>(null);
  const [gmailForbidden, setGmailForbidden] = useState(false);
  const [gmailClientId, setGmailClientId] = useState('');
  const [gmailSecret, setGmailSecret] = useState('');
  const [showGmailSecret, setShowGmailSecret] = useState(false);
  const [gmailBusy, setGmailBusy] = useState<'save' | 'remove' | null>(null);
  const [gmailError, setGmailError] = useState('');
  const [gmailMsg, setGmailMsg] = useState('');
  const [gmailCopied, setGmailCopied] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const reloadTimer = useRef<number | null>(null);

  useEffect(() => {
    let active = true;
    api.mail.oauthConfig('google')
      .then((cfg) => {
        if (!active) return;
        setGmailCfg(cfg);
        setGmailClientId(cfg.client_id || '');
      })
      .catch((err) => {
        if (!active) return;
        if (err && typeof err === 'object' && 'status' in err && (err as { status?: number }).status === 403) {
          setGmailForbidden(true);
        } else {
          setGmailError(err instanceof Error ? err.message : 'Could not load Google OAuth settings.');
        }
      });
    return () => { active = false; };
  }, []);

  async function saveGmailConfig(e: React.FormEvent) {
    e.preventDefault();
    setGmailError('');
    setGmailMsg('');
    const id = gmailClientId.trim();
    if (!id) {
      setGmailError('Google Client ID is required.');
      return;
    }
    if (!gmailSecret.trim() && gmailCfg?.source !== 'workspace') {
      setGmailError('Google Client Secret is required.');
      return;
    }
    setGmailBusy('save');
    try {
      const saved = await api.mail.saveOAuthConfig({ provider: 'google', client_id: id, client_secret: gmailSecret });
      setGmailCfg(saved);
      setGmailClientId(saved.client_id || '');
      setGmailSecret('');
      setGmailMsg('Google OAuth credentials saved and encrypted. You can now connect Gmail in Inbox.');
    } catch (err) {
      setGmailError(err instanceof Error ? err.message : 'Could not save Google OAuth credentials.');
    } finally {
      setGmailBusy(null);
    }
  }

  async function removeGmailConfig() {
    setGmailBusy('remove');
    setGmailError('');
    setGmailMsg('');
    try {
      await api.mail.deleteOAuthConfig('google');
      const next = await api.mail.oauthConfig('google');
      setGmailCfg(next);
      setGmailClientId(next.client_id || '');
      setGmailSecret('');
      setGmailMsg(next.source === 'env' ? 'Workspace override removed. Server environment credentials remain active.' : 'Saved Google OAuth credentials removed.');
    } catch (err) {
      setGmailError(err instanceof Error ? err.message : 'Could not remove Google OAuth credentials.');
    } finally {
      setGmailBusy(null);
    }
  }

  async function copyRedirectUri() {
    if (!gmailCfg?.redirect_uri) return;
    try {
      await navigator.clipboard.writeText(gmailCfg.redirect_uri);
      setGmailCopied(true);
      if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
      copyTimer.current = window.setTimeout(() => setGmailCopied(false), 1800);
    } catch {
      setGmailError('Could not copy redirect URI from this browser.');
    }
  }

  useEffect(() => {
    if (!location.hash) return;
    const id = location.hash.slice(1);
    const frame = window.requestAnimationFrame(() => {
      document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [location.hash]);

  useEffect(() => () => {
    if (reloadTimer.current !== null) window.clearTimeout(reloadTimer.current);
    if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
  }, []);

  const downloadBackup = async () => {
    setBackupBusy('download');
    setBackupError('');
    setBackupMsg('');
    try {
      const res = await fetch('/api/v1/admin/backup/download', { credentials: 'include' });
      if (!res.ok) {
        const j = await res.json().catch(() => null);
        throw new Error(j?.error?.message || 'Download failed');
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      const cd = res.headers.get('Content-Disposition') || '';
      const match = /filename="([^"]+)"/.exec(cd);
      a.download = match ? match[1] : `crm-backup-${new Date().toISOString().slice(0, 10)}.db`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      setBackupMsg('Backup downloaded — keep the .db file somewhere safe.');
    } catch (e) {
      setBackupError(e instanceof Error ? e.message : 'Could not download backup.');
    } finally {
      setBackupBusy(null);
    }
  };

  const importBackup = async () => {
    if (!pendingImport) return;
    setBackupBusy('import');
    setBackupError('');
    setBackupMsg('');
    try {
      const csrf = getCsrfToken();
      const form = new FormData();
      form.append('database', pendingImport);
      const res = await fetch('/api/v1/admin/backup/import', {
        method: 'POST',
        credentials: 'include',
        body: form,
        headers: csrf ? { 'X-CSRF-Token': csrf } : undefined,
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body?.error?.message || 'Import failed');
      setBackupMsg('CRM records restored — reloading page...');
      setPendingImport(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      reloadTimer.current = window.setTimeout(() => window.location.reload(), 1500);
    } catch (e) {
      setBackupError(e instanceof Error ? e.message : 'Could not import backup.');
      setPendingImport(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
    } finally {
      setBackupBusy(null);
      setConfirmRestoreOpen(false);
    }
  };

  const changePassword = async (event: React.FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setError('');
    setSuccess('');
    if (password !== confirm) {
      setError('The new passwords do not match.');
      return;
    }
    if (password.length < 8) {
      setError('Use at least 8 characters for your new password.');
      return;
    }
    setSaving(true);
    try {
      await api.post('/admin/settings/password', { current_password: current, new_password: password });
      setCurrent('');
      setPassword('');
      setConfirm('');
      setSuccess('Password updated. Other login sessions have been signed out.');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Could not change your password.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="ap-page">
      <header className="ap-header">
        <div>
          <h1>Settings</h1>
          <p>Your account, sign-in security, connected tools, and workspace backup.</p>
        </div>
        <div className="ap-header-actions">
          <button type="button" className="ap-btn" onClick={identity.refresh} disabled={identity.loading}>
            <RefreshCw size={14} className={identity.loading ? 'loading-spinner' : ''} />
            Refresh account
          </button>
        </div>
      </header>

      {identity.error && <AdminError message={identity.error} onRetry={identity.refresh} />}

      <div className="ap-settings-grid">
        <div className="ap-col">
          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Your account</h2>
                <p>Current workspace sign-in</p>
              </div>
            </div>
            <div className="ap-panel-body">
              {identity.loading && !identity.data ? (
                <AdminLoading />
              ) : (
                <div className="ap-profile">
                  <div className="ap-profile-top">
                    <span className="ap-avatar">{identity.data?.email?.slice(0, 2).toUpperCase() || 'T'}</span>
                    <div className="min-w-0">
                      <strong>{identity.data?.email || 'Account unavailable'}</strong>
                      <span className="ap-badge-pill">
                        <ShieldCheck size={11} />
                        Workspace account
                      </span>
                    </div>
                  </div>

                  <div>
                    <label htmlFor="account-email" className="block text-xs font-semibold mb-1.5">Sign-in email</label>
                    <div className="ap-readonly">
                      <Mail size={14} />
                      <input id="account-email" value={identity.data?.email || ''} readOnly />
                    </div>
                  </div>

                  <details className="hs-drawer-more">
                    <summary>Account identifiers</summary>
                    <dl className="ap-kv-list" style={{ marginTop: 8 }}>
                      <div style={{ padding: '6px 0' }}>
                        <dt>Account ID</dt>
                        <dd className="text-xs font-mono">{identity.data?.id || '—'}</dd>
                      </div>
                      <div style={{ padding: '6px 0' }}>
                        <dt>Workspace ID</dt>
                        <dd className="text-xs font-mono">{identity.data?.workspace_id || '—'}</dd>
                      </div>
                    </dl>
                  </details>
                </div>
              )}
            </div>
          </section>

          <div className="ap-callout">
            <ShieldCheck size={18} />
            <h3>Scoped access for every agent.</h3>
            <p>Keep agent permissions and API keys aligned with the work they need to do.</p>
            <Link className="ap-panel-link" to="/agents">
              Manage access
              <ArrowUpRight size={13} />
            </Link>
          </div>
        </div>

        <div className="ap-col">
          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Sign-in security</h2>
                <p>Update your password and revoke other active sessions.</p>
              </div>
              <LockKeyhole size={17} style={{ color: 'var(--color-orange)' }} />
            </div>
            <div className="ap-panel-body">
              <form className="ap-form-stack" onSubmit={changePassword} aria-busy={saving}>
                {error && <div className="ap-alert-error" role="alert">{error}</div>}
                {success && <div className="ap-alert-success" role="status"><Check size={15} />{success}</div>}

                <FormField label="Current password" required>
                  <Input
                    name="current_password"
                    type={show ? 'text' : 'password'}
                    autoComplete="current-password"
                    value={current}
                    onChange={(event) => setCurrent(event.target.value)}
                    required
                    disabled={saving}
                    maxLength={4096}
                  />
                </FormField>

                <div className="ap-two-col">
                  <FormField label="New password" helpText="At least 8 characters." required>
                    <Input
                      name="new_password"
                      type={show ? 'text' : 'password'}
                      autoComplete="new-password"
                      value={password}
                      onChange={(event) => setPassword(event.target.value)}
                      required
                      disabled={saving}
                      minLength={8}
                      maxLength={4096}
                    />
                  </FormField>
                  <FormField label="Confirm new password" required>
                    <Input
                      name="confirm_password"
                      type={show ? 'text' : 'password'}
                      autoComplete="new-password"
                      value={confirm}
                      onChange={(event) => setConfirm(event.target.value)}
                      required
                      disabled={saving}
                      minLength={8}
                      maxLength={4096}
                    />
                  </FormField>
                </div>

                <div className="ap-form-actions">
                  <button type="button" className="ap-btn" aria-pressed={show} onClick={() => setShow(!show)}>
                    {show ? <EyeOff size={14} /> : <Eye size={14} />}
                    {show ? 'Hide passwords' : 'Show passwords'}
                  </button>
                  <button type="submit" className="ap-btn ap-btn-primary" disabled={saving}>
                    {saving ? <Loader2 size={14} className="loading-spinner" /> : <KeyRound size={14} />}
                    {saving ? 'Updating...' : 'Update password'}
                  </button>
                </div>
              </form>
            </div>
          </section>

          <section className="ap-panel" id="google-gmail">
            <div className="ap-panel-head">
              <div>
                <h2>Google OAuth (Gmail)</h2>
                <p>Add your Google Cloud Client ID and Secret to connect Gmail with one click in Inbox.</p>
              </div>
              {gmailCfg && (
                <span className={`ad-status ad-status-${gmailCfg.configured ? 'healthy' : 'degraded'}`}>
                  <i aria-hidden="true" />
                  {gmailCfg.configured
                    ? gmailCfg.source === 'workspace' ? 'Configured · Workspace' : 'Configured · Environment'
                    : 'Not configured'}
                </span>
              )}
            </div>
            <div className="ap-panel-body space-y-4">
              {gmailForbidden ? (
                <p className="text-sm" style={{ color: 'var(--text-secondary)' }}>
                  Only administrators can manage Google OAuth credentials for this workspace.
                </p>
              ) : (
                <>
                  {gmailCfg && !gmailCfg.public_url_configured && (
                    <div className="ap-alert-error" role="status">
                      Set <code>CRM_PUBLIC_URL</code> (for example <code>http://localhost:8080</code> locally or your HTTPS domain on VPS) and restart TORQ CRM so Google can redirect back after sign-in.
                    </div>
                  )}

                  {gmailCfg?.redirect_uri && (
                    <div className="ap-backup-row" style={{ paddingTop: 0 }}>
                      <div className="ap-backup-copy">
                        <h4><Mail size={15} style={{ color: 'var(--color-orange)' }} aria-hidden="true" /> Authorized redirect URI</h4>
                        <p>Add this exact URL in Google Cloud Console under <strong>OAuth 2.0 Client IDs → Authorized redirect URIs</strong>.</p>
                        <code className="inline-block mt-1 px-2 py-1 rounded text-xs" style={{ background: 'var(--color-beige-2)' }}>
                          {gmailCfg.redirect_uri}
                        </code>
                      </div>
                      <button type="button" className="ap-btn" onClick={() => void copyRedirectUri()}>
                        {gmailCopied ? <Check size={14} aria-hidden="true" /> : null}
                        {gmailCopied ? 'Copied' : 'Copy URI'}
                      </button>
                    </div>
                  )}

                  <form onSubmit={(e) => void saveGmailConfig(e)} className="space-y-3" noValidate>
                    <FormField label="Google Client ID" required>
                      <Input
                        id="gmail-client-id"
                        value={gmailClientId}
                        onChange={(e) => setGmailClientId(e.target.value)}
                        placeholder="1234567890-abcdef.apps.googleusercontent.com"
                        autoComplete="off"
                      />
                    </FormField>

                    <div className="form-field">
                      <label htmlFor="gmail-client-secret" className="form-label">
                        Google Client Secret
                        {gmailCfg?.source !== 'workspace' && <span className="form-required" aria-hidden="true"> *</span>}
                      </label>
                      <div className="flex items-center gap-2">
                        <Input
                          id="gmail-client-secret"
                          type={showGmailSecret ? 'text' : 'password'}
                          value={gmailSecret}
                          onChange={(e) => setGmailSecret(e.target.value)}
                          placeholder={gmailCfg?.source === 'workspace' ? 'Saved (leave blank to keep)' : 'GOCSPX-...'}
                          autoComplete="new-password"
                          aria-required={gmailCfg?.source !== 'workspace'}
                        />
                        <button
                          type="button"
                          className="ap-btn"
                          onClick={() => setShowGmailSecret((s) => !s)}
                          aria-label={showGmailSecret ? 'Hide client secret' : 'Show client secret'}
                        >
                          {showGmailSecret ? <EyeOff size={14} aria-hidden="true" /> : <Eye size={14} aria-hidden="true" />}
                        </button>
                      </div>
                      <p className="form-help">
                        {gmailCfg?.source === 'workspace'
                          ? 'Stored encrypted with CRM_ENCRYPTION_KEY. Leave blank to keep the saved secret.'
                          : 'Stored encrypted with CRM_ENCRYPTION_KEY and never returned after saving.'}
                      </p>
                    </div>

                    <div className="flex items-center gap-2 flex-wrap">
                      <button type="submit" className="ap-btn ap-btn-primary" disabled={gmailBusy !== null}>
                        {gmailBusy === 'save' ? <Loader2 size={14} className="loading-spinner" aria-hidden="true" /> : <Mail size={14} aria-hidden="true" />}
                        {gmailBusy === 'save' ? 'Saving...' : 'Save Google credentials'}
                      </button>
                      {gmailCfg?.source === 'workspace' && (
                        <button type="button" className="ap-btn" onClick={() => setConfirmGmailDelete(true)} disabled={gmailBusy !== null}>
                          {gmailBusy === 'remove' ? <Loader2 size={14} className="loading-spinner" aria-hidden="true" /> : null}
                          Remove saved credentials
                        </button>
                      )}
                      {gmailCfg?.configured && (
                        <Link to="/inbox" className="ap-btn">
                          Connect Gmail in Inbox
                          <ArrowUpRight size={14} aria-hidden="true" />
                        </Link>
                      )}
                    </div>
                  </form>

                  {(gmailError || gmailMsg) && (
                    <div className={gmailError ? 'ap-alert-error' : 'ap-alert-success'} role={gmailError ? 'alert' : 'status'}>
                      {gmailError || gmailMsg}
                    </div>
                  )}

                  <p className="text-xs" style={{ color: 'var(--text-tertiary)' }}>
                    Google Cloud setup: enable the <strong>Gmail API</strong>, configure OAuth consent screen (add your Gmail as a test user if in Testing mode), create a <strong>Web application</strong> OAuth client, paste the Redirect URI above, then save your Client ID and Secret here.
                  </p>
                </>
              )}
            </div>
          </section>

          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Connected tools</h2>
                <p>Configure integrations, webhooks, and workspace API keys.</p>
              </div>
            </div>
            <div className="ap-panel-body">
              <div className="ap-dest-grid">
                {[
                  { href: '/integrations', title: 'Integrations', text: 'Connected providers & service config.', icon: Plug },
                  { href: '/webhooks', title: 'Webhooks', text: 'Event destinations & deliveries.', icon: Webhook },
                  { href: '/agents', title: 'Agents & API keys', text: 'Automation access & credentials.', icon: KeyRound },
                ].map((item) => (
                  <Link key={item.href} to={item.href} className="ap-dest-card">
                    <span className="ap-dest-icon"><item.icon size={17} /></span>
                    <div>
                      <h3>{item.title}</h3>
                      <p>{item.text}</p>
                    </div>
                    <ArrowUpRight size={14} className="ap-dest-arrow" />
                  </Link>
                ))}
              </div>
            </div>
          </section>

          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Backup &amp; restore</h2>
                <p>Download a full SQLite backup or restore CRM records from a .db file.</p>
              </div>
            </div>
            <div className="ap-panel-body">
              <div className="ap-backup-row">
                <div className="ap-backup-copy">
                  <h4><Database size={16} style={{ color: 'var(--color-orange)' }} /> Download backup</h4>
                  <p>Exports the complete SQLite database file with all CRM records, users, agents, keys, mailboxes, and settings.</p>
                </div>
                <button type="button" className="ap-btn" onClick={downloadBackup} disabled={backupBusy !== null}>
                  {backupBusy === 'download' ? <Loader2 size={14} className="loading-spinner" /> : <Download size={14} />}
                  {backupBusy === 'download' ? 'Downloading...' : 'Download .db'}
                </button>
              </div>

              <div className="ap-backup-row">
                <div className="ap-backup-copy">
                  <h4><Upload size={16} style={{ color: 'var(--color-purple)' }} /> Restore from backup</h4>
                  <p>
                    <AlertTriangle size={13} style={{ display: 'inline', marginRight: 4, color: 'var(--color-orange)' }} />
                    Replaces CRM records in this workspace. Your account, password, and mailboxes stay unchanged.
                  </p>
                </div>
                <div className="flex items-center gap-2 flex-wrap">
                  <label className="ap-btn">
                    <FileInput size={14} />
                    Choose .db file
                    <input
                      ref={fileInputRef}
                      type="file"
                      accept=".db,.sqlite,.sqlite3"
                      className="sr-only"
                      onChange={(e) => {
                        const f = e.target.files?.[0];
                        if (f) setPendingImport(f);
                      }}
                      disabled={backupBusy === 'import'}
                    />
                  </label>
                  {pendingImport && (
                    <span className="text-xs font-medium text-muted">
                      {pendingImport.name} ({Math.round(pendingImport.size / 1024)} KB)
                    </span>
                  )}
                  <button
                    type="button"
                    className="ap-btn ap-btn-primary"
                    onClick={() => setConfirmRestoreOpen(true)}
                    disabled={backupBusy === 'import' || !pendingImport}
                  >
                    {backupBusy === 'import' ? <Loader2 size={14} className="loading-spinner" /> : <Upload size={14} />}
                    {backupBusy === 'import' ? 'Restoring...' : 'Restore'}
                  </button>
                </div>
              </div>

              {(backupError || backupMsg) && (
                <div className={backupError ? 'ap-alert-error mt-3' : 'ap-alert-success mt-3'} role={backupError ? 'alert' : 'status'}>
                  {backupError || backupMsg}
                </div>
              )}
            </div>
          </section>
        </div>
      </div>
      <ConfirmDialog
        isOpen={confirmGmailDelete}
        onClose={() => { if (gmailBusy !== 'remove') setConfirmGmailDelete(false); }}
        onConfirm={() => { setConfirmGmailDelete(false); void removeGmailConfig(); }}
        title="Remove saved Google OAuth credentials?"
        message="This deletes the encrypted workspace Client ID and Secret. Environment credentials, if set, will become active."
        confirmText="Remove credentials"
        variant="danger"
        loading={gmailBusy === 'remove'}
      />
      <ConfirmDialog
        isOpen={confirmRestoreOpen}
        onClose={() => {
          if (backupBusy === 'import') return;
          setConfirmRestoreOpen(false);
          setPendingImport(null);
          if (fileInputRef.current) fileInputRef.current.value = '';
        }}
        onConfirm={() => void importBackup()}
        title="Restore workspace backup?"
        message={
          pendingImport
            ? `This will replace all CRM records in this workspace with data from "${pendingImport.name}". Your account, password, and mailboxes stay unchanged.`
            : 'This will replace all CRM records in this workspace.'
        }
        confirmText="Restore backup"
        variant="danger"
        loading={backupBusy === 'import'}
      />
    </div>
  );
}
