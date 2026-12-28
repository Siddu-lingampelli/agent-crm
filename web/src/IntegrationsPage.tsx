import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  KeyRound,
  Plug,
  Plus,
  RefreshCw,
  Search,
  Settings2,
  Table as TableIcon,
  Trash2,
} from 'lucide-react';
import { api, type Integration } from './api';
import { useAdminData } from './admin-data';
import { CrmDialog } from './CrmUI';
import { FormField, Input, Select, Textarea } from './components';
import { AutomationButton, AutomationDialog, AutomationLoading, AutomationMessage, AutomationStatus } from './AutomationUI';
import { automationDate, errorMessage, objectConfig, useDebouncedSearch } from './automation-data';

const providers = [
  'Generic', 'Zapier', 'Make', 'n8n', 'SendGrid', 'Mailgun', 'Postmark', 'SMTP',
  'Gmail', 'Outlook', 'Twilio', 'Vonage', 'Plivo', 'Salesforce', 'HubSpot', 'Pipedrive',
  'Close', 'Google Calendar', 'Outlook Calendar', 'Calendly', 'AWS S3', 'Google Drive',
  'Dropbox', 'OneDrive', 'OpenAI', 'Anthropic', 'Google Vertex AI', 'Azure OpenAI',
  'REST API', 'GraphQL', 'gRPC',
];

function IntegrationEditor({ integration, onClose, onSaved }: { integration: Integration | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(integration?.name ?? '');
  const [provider, setProvider] = useState(integration?.provider ?? '');
  const [config, setConfig] = useState(JSON.stringify(integration?.config ?? {}, null, 2));
  const [enabled, setEnabled] = useState(integration?.enabled ?? true);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (saving) return;
    const validation: Record<string, string> = {};
    let value: Record<string, unknown> = {};
    if (!name.trim()) validation.name = 'Enter a connection name.';
    if (!provider) validation.provider = 'Select a provider.';
    try {
      value = objectConfig(config);
    } catch {
      validation.config = 'Enter a valid JSON object.';
    }
    setErrors(validation);
    if (Object.keys(validation).length) return;
    setSaving(true);
    setError('');
    try {
      if (integration) await api.integrations.update(integration.id, { name: name.trim(), config: value, enabled });
      else await api.integrations.create({ name: name.trim(), provider, config: value, enabled });
      onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog
      isOpen
      onClose={onClose}
      title={integration ? 'Integration Settings' : 'New Integration'}
      variant="drawer"
      busy={saving}
    >
      <form className="hs-drawer-form" noValidate onSubmit={save}>
        <div className="hs-drawer-body">
          {error && <AutomationMessage message={error} error />}
          <FormField label="Connection name" error={errors.name} required>
            <Input
              value={name}
              onChange={(event) => { setName(event.target.value); setErrors((previous) => ({ ...previous, name: '' })); }}
              placeholder="e.g. Sales notifications"
              disabled={saving}
            />
          </FormField>
          <FormField label="Provider" error={errors.provider} required helpText={integration ? 'Provider is fixed for this connection.' : undefined}>
            <Select value={provider} onChange={(event) => setProvider(event.target.value)} disabled={saving || !!integration}>
              <option value="">Select provider</option>
              {provider && !providers.includes(provider) && <option>{provider}</option>}
              {providers.map((value) => <option key={value}>{value}</option>)}
            </Select>
          </FormField>
          <FormField label="Configuration (JSON)" error={errors.config} helpText="Non-secret settings. Credentials are stored separately.">
            <Textarea
              value={config}
              onChange={(event) => { setConfig(event.target.value); setErrors((previous) => ({ ...previous, config: '' })); }}
              rows={6}
              className="font-mono text-xs"
              disabled={saving}
            />
          </FormField>
          <label className="flex items-center gap-2 cursor-pointer text-sm">
            <input type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} disabled={saving} style={{ accentColor: 'var(--color-orange)' }} />
            <span>Enable this connection</span>
          </label>
        </div>
        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Saving...' : integration ? 'Save' : 'Create'}
          </button>
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}

function CredentialEditor({ integration, onClose, onSaved }: { integration: Integration; onClose: () => void; onSaved: () => void }) {
  const [value, setValue] = useState('');
  const [show, setShow] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (saving) return;
    if (!value.trim()) {
      setError('Enter the new credentials.');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await api.integrations.updateCredentials(integration.id, value);
      setValue('');
      onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog isOpen onClose={onClose} title={`Credentials · ${integration.name}`} variant="drawer" busy={saving}>
      <form className="hs-drawer-form" noValidate onSubmit={save}>
        <div className="hs-drawer-body">
          <p className="text-xs text-muted m-0">Enter replacement credentials for this connection. Existing values are never displayed.</p>
          {error && <AutomationMessage message={error} error />}
          <FormField label="New credentials" required>
            <Input type={show ? 'text' : 'password'} value={value} onChange={(event) => setValue(event.target.value)} autoComplete="off" disabled={saving} />
          </FormField>
          <label className="flex items-center gap-2 cursor-pointer text-sm">
            <input type="checkbox" checked={show} onChange={(event) => setShow(event.target.checked)} disabled={saving} style={{ accentColor: 'var(--color-orange)' }} />
            <span>Show credentials</span>
          </label>
        </div>
        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Saving...' : 'Update credentials'}
          </button>
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}

export function IntegrationsPage() {
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [provider, setProvider] = useState('');
  const [status, setStatus] = useState('');
  const [sort, setSort] = useState('updated_at');
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [editor, setEditor] = useState<{ integration: Integration | null } | null>(null);
  const [credentials, setCredentials] = useState<Integration | null>(null);
  const [archive, setArchive] = useState<Integration | null>(null);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState('');
  const [actionError, setActionError] = useState('');
  const [notice, setNotice] = useState('');
  const searchInputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable)) return;
      event.preventDefault();
      searchInputRef.current?.focus();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const resource = useAdminData(
    () =>
      api.integrations.list({
        q: search,
        provider: provider || undefined,
        status: status || undefined,
        sort,
        order: sort === 'name' ? 'asc' : 'desc',
        limit: size,
        offset: (page - 1) * size,
      }),
    `integrations:${search}:${provider}:${status}:${sort}:${page}:${size}`,
  );

  const items = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / size));
  const filtered = !!(query || provider || status);
  const clear = () => { setQuery(''); setProvider(''); setStatus(''); setPage(1); };

  async function toggle(integration: Integration) {
    if (pending) return;
    setPending(integration.id);
    setActionError('');
    try {
      await api.integrations.update(integration.id, { enabled: !integration.enabled });
      setNotice(`Connection ${integration.enabled ? 'disabled' : 'enabled'}.`);
      resource.refresh();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setPending('');
    }
  }

  async function runAction(integration: Integration, kind: 'test' | 'sync') {
    if (pending) return;
    setPending(integration.id);
    setActionError('');
    try {
      if (kind === 'test') await api.integrations.test(integration.id);
      else await api.integrations.sync(integration.id);
      setNotice(kind === 'test' ? 'Connection test finished.' : 'Sync finished.');
      resource.refresh();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setPending('');
    }
  }

  async function confirmArchive() {
    if (!archive || busy) return;
    setBusy(true);
    setActionError('');
    try {
      await api.integrations.archive(archive.id);
      setArchive(null);
      setNotice('Integration archived.');
      if (items.length === 1 && page > 1) setPage((value) => value - 1);
      else resource.refresh();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="crm-area hs-crm-page">
      <header className="hs-header">
        <div className="hs-title-group">
          <h1 className="hs-title">Integrations</h1>
          <span className="hs-title-count">{total.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          <Link to="/webhooks" className="hs-footer-pill-btn no-underline">Webhooks</Link>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh"
            aria-label="Refresh integrations"
            onClick={resource.refresh}
            disabled={resource.loading}
          >
            <RefreshCw size={15} className={resource.loading ? 'loading-spinner' : ''} />
          </button>
          <button type="button" className="hs-primary-cta" onClick={() => setEditor({ integration: null })}>
            <Plus size={15} />
            New integration
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Integration status views">
        {[
          { value: '', label: 'All integrations' },
          { value: 'connected', label: 'Connected' },
          { value: 'disconnected', label: 'Disconnected' },
          { value: 'error', label: 'Needs attention' },
        ].map((tab) => {
          const active = status === tab.value;
          return (
            <button
              key={tab.value || 'all'}
              type="button"
              className={active ? 'is-active' : undefined}
              aria-pressed={active}
              onClick={() => { setStatus(tab.value); setPage(1); }}
            >
              <TableIcon size={13} />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </nav>

      {notice && <AutomationMessage message={notice} onClose={() => setNotice('')} />}
      {actionError && !archive && <AutomationMessage message={actionError} error onClose={() => setActionError('')} />}

      <section className="hs-workspace" aria-label="Integrations list">
        <div className="hs-toolbar">
          <div className="hs-toolbar-primary">
            <div className="hs-toolbar-left">
              <div className="hs-search-box">
                <Search size={14} className="hs-search-icon" />
                <input
                  ref={searchInputRef}
                  type="search"
                  value={query}
                  onChange={(e) => { setQuery(e.target.value); setPage(1); }}
                  placeholder="Search ( / )"
                  aria-label="Search integrations"
                />
              </div>
              <label className="hs-inline-filter">
                <select value={provider} onChange={(e) => { setProvider(e.target.value); setPage(1); }} aria-label="Filter by provider">
                  <option value="">All providers</option>
                  {providers.map((value) => <option key={value}>{value}</option>)}
                </select>
                <ChevronDown size={13} />
              </label>
              <label className="hs-inline-filter">
                <select value={sort} onChange={(e) => { setSort(e.target.value); setPage(1); }} aria-label="Sort integrations">
                  <option value="updated_at">Recently updated</option>
                  <option value="name">Name (A–Z)</option>
                  <option value="created_at">Recently created</option>
                </select>
                <ChevronDown size={13} />
              </label>
              {filtered && (
                <button type="button" className="hs-clear-filters" onClick={clear}>
                  Clear filters
                </button>
              )}
            </div>
            <div className="hs-toolbar-right">
              <span className="hs-muted text-xs">
                {items.filter((i) => i.enabled).length} enabled on page
              </span>
            </div>
          </div>
        </div>

        {resource.error && <AutomationMessage message={resource.error} error onRetry={resource.refresh} />}

        {resource.error && !resource.data ? null : resource.loading && !resource.data ? (
          <AutomationLoading />
        ) : !items.length ? (
          <div className="crm-state crm-empty-state">
            <span className="crm-empty-title">{filtered ? 'No matching integrations' : 'No integrations yet'}</span>
            <span>{filtered ? 'Try another provider, status, or search term.' : 'Connect providers and manage credentials for your workspace.'}</span>
            <button type="button" className="crm-inline-action" onClick={() => setEditor({ integration: null })}>
              <Plus size={14} /> New integration
            </button>
          </div>
        ) : (
          <div className="hs-table-wrap">
            <table className="hs-table">
              <thead>
                <tr>
                  <th>Connection</th>
                  <th>Provider</th>
                  <th>Status</th>
                  <th>Enabled</th>
                  <th>Last sync</th>
                  <th>Last updated</th>
                  <th className="hs-col-actions" aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {items.map((integration) => (
                  <tr key={integration.id} onClick={() => setEditor({ integration })}>
                    <td>
                      <button
                        type="button"
                        className="hs-record-link"
                        onClick={(e) => { e.stopPropagation(); setEditor({ integration }); }}
                      >
                        {integration.name}
                      </button>
                    </td>
                    <td><span className="crm-purple-pill">{integration.provider}</span></td>
                    <td><AutomationStatus status={integration.status} /></td>
                    <td onClick={(e) => e.stopPropagation()}>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={integration.enabled}
                        aria-label={`Enable ${integration.name}`}
                        disabled={!!pending}
                        className="au-switch"
                        onClick={() => void toggle(integration)}
                      >
                        <span />
                      </button>
                    </td>
                    <td>
                      <div className="flex flex-col">
                        <span className="hs-activity-time">{integration.last_sync_at ? automationDate(integration.last_sync_at) : 'Never'}</span>
                        {integration.last_error && (
                          <span className="text-xs text-red-600 max-w-[200px] truncate" title={integration.last_error}>
                            {integration.last_error}
                          </span>
                        )}
                      </div>
                    </td>
                    <td><span className="hs-activity-time">{automationDate(integration.updated_at)}</span></td>
                    <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                      <div className="hs-row-actions">
                        <button type="button" title="Settings" aria-label={`Settings for ${integration.name}`} onClick={() => setEditor({ integration })} disabled={pending === integration.id}>
                          <Settings2 size={13} />
                        </button>
                        <button type="button" title="Credentials" aria-label={`Credentials for ${integration.name}`} onClick={() => setCredentials(integration)} disabled={pending === integration.id}>
                          <KeyRound size={13} />
                        </button>
                        <button type="button" title="Test connection" aria-label={`Test ${integration.name}`} onClick={() => void runAction(integration, 'test')} disabled={pending === integration.id}>
                          <Plug size={13} />
                        </button>
                        <button type="button" title="Sync" aria-label={`Sync ${integration.name}`} onClick={() => void runAction(integration, 'sync')} disabled={pending === integration.id}>
                          <RefreshCw size={13} />
                        </button>
                        <button type="button" className="is-danger" title="Archive" aria-label={`Archive ${integration.name}`} onClick={() => { setActionError(''); setArchive(integration); }} disabled={pending === integration.id}>
                          <Trash2 size={13} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        <footer className="hs-footer">
          <div className="hs-footer-left">
            <span className="hs-total-pill">{total.toLocaleString()} {total === 1 ? 'integration' : 'integrations'}</span>
            {total > 0 && (
              <div className="hs-pager">
                <button type="button" onClick={() => setPage(page - 1)} disabled={resource.loading || page <= 1} aria-label="Previous page">
                  <ChevronLeft size={14} />
                </button>
                <span>Page {page} of {totalPages}</span>
                <button type="button" onClick={() => setPage(page + 1)} disabled={resource.loading || page >= totalPages} aria-label="Next page">
                  <ChevronRight size={14} />
                </button>
                <select value={size} onChange={(e) => { setSize(Number(e.target.value)); setPage(1); }} aria-label="Integrations per page">
                  {[12, 25, 50].map((v) => <option key={v} value={v}>{v} per page</option>)}
                </select>
              </div>
            )}
          </div>
        </footer>
      </section>

      {editor && (
        <IntegrationEditor
          integration={editor.integration}
          onClose={() => setEditor(null)}
          onSaved={() => { setEditor(null); setActionError(''); setNotice('Integration saved.'); resource.refresh(); }}
        />
      )}

      {credentials && (
        <CredentialEditor
          integration={credentials}
          onClose={() => setCredentials(null)}
          onSaved={() => { setCredentials(null); setActionError(''); setNotice('Credentials updated.'); }}
        />
      )}

      {archive && (
        <AutomationDialog title="Archive integration?" description={archive.name} busy={busy} onClose={() => { setArchive(null); setActionError(''); }}>
          <div className="au-dialog-body">
            <p className="au-dialog-copy">This removes the saved integration from your connection list.</p>
            {actionError && <AutomationMessage message={actionError} error />}
          </div>
          <div className="au-dialog-footer">
            <AutomationButton disabled={busy} onClick={() => { setArchive(null); setActionError(''); }}>Cancel</AutomationButton>
            <AutomationButton className="au-dialog-danger-action" primary disabled={busy} onClick={confirmArchive}>
              {busy ? 'Archiving...' : 'Archive integration'}
            </AutomationButton>
          </div>
        </AutomationDialog>
      )}
    </div>
  );
}
