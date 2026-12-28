import './AdminPro.css';
import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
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
import { api, getCsrfToken } from './api';
import { ConfirmDialog, FormField, Input } from './components';
import { AdminError, AdminLoading } from './AdminArea';
import { useAdminData, type AccountIdentity } from './admin-data';

export function SettingsPage() {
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
  const fileInputRef = useRef<HTMLInputElement>(null);
  const reloadTimer = useRef<number | null>(null);

  useEffect(() => () => {
    if (reloadTimer.current !== null) window.clearTimeout(reloadTimer.current);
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
