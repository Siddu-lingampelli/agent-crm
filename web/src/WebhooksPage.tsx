import './Crm.css';
import { useState, useEffect, useCallback, useRef } from 'react';
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Table as TableIcon,
  TestTube,
  Trash2,
  Webhook as WebhookIcon,
} from 'lucide-react';
import { api, safeHttpUrl } from './api';
import { useDebouncedSearch } from './automation-data';
import { CrmDialog } from './CrmUI';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog, getStatusBadge } from './components';
import { useToastActions } from './ToastContext';

interface Webhook {
  id: string;
  workspace_id: string;
  name: string;
  url: string;
  events: string[];
  secret: string;
  status: 'active' | 'inactive' | 'disabled';
  failure_count: number;
  last_triggered_at: string | null;
  last_success_at: string | null;
  last_failure_at: string | null;
  last_failure_reason: string;
  created_at: string;
  updated_at: string;
}

const DEFAULT_PAGE_SIZE = 25;

const statusOptions = [
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'disabled', label: 'Disabled' },
];

export function WebhooksPage() {
  const { success, error: toastError } = useToastActions();
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [query, setQuery] = useState('');
  const debouncedQuery = useDebouncedSearch(query);
  const [statusFilter, setStatusFilter] = useState('');
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editingWebhook, setEditingWebhook] = useState<Webhook | null>(null);
  const [deleteConfirm, setDeleteConfirm] = useState<Webhook | null>(null);
  const [testLoadingIds, setTestLoadingIds] = useState<Set<string>>(() => new Set());
  const searchInputRef = useRef<HTMLInputElement>(null);

  interface WebhookFormData {
    name: string;
    url: string;
    events: string;
    secret: string;
    status: string;
  }

  const [formData, setFormData] = useState<WebhookFormData>({
    name: '',
    url: '',
    events: '["lead.created", "deal.updated"]',
    secret: '',
    status: 'active',
  });
  const [formErrors, setFormErrors] = useState<Record<string, string>>({});
  const [submitLoading, setSubmitLoading] = useState(false);

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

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

  const reqSeqRef = useRef(0);

  const fetchWebhooks = useCallback(async () => {
    const seq = ++reqSeqRef.current;
    setLoading(true);
    setLoadError('');
    try {
      const response = await api.webhooks.list({
        q: debouncedQuery.trim() || undefined,
        status: statusFilter || undefined,
        limit: pageSize,
        offset: (page - 1) * pageSize,
      });
      if (seq !== reqSeqRef.current) return;
      const items = response.items || [];
      const nextTotal = response.total || 0;
      const maxPage = Math.max(1, Math.ceil(nextTotal / pageSize));
      if (page > maxPage) {
        setPage(maxPage);
        return;
      }
      setWebhooks(items);
      setTotal(nextTotal);
    } catch (err) {
      if (seq !== reqSeqRef.current) return;
      const msg = err instanceof Error ? err.message : 'Failed to load webhooks';
      setLoadError(msg);
      toastError(msg);
    } finally {
      if (seq === reqSeqRef.current) setLoading(false);
    }
  }, [debouncedQuery, statusFilter, page, pageSize, toastError]);

  useEffect(() => {
    void fetchWebhooks();
  }, [fetchWebhooks]);

  const handleCreate = () => {
    setEditingWebhook(null);
    setFormData({
      name: '',
      url: '',
      events: '["lead.created", "deal.updated"]',
      secret: '',
      status: 'active',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleEdit = (webhook: Webhook) => {
    setEditingWebhook(webhook);
    setFormData({
      name: webhook.name,
      url: webhook.url,
      events: JSON.stringify(webhook.events, null, 2),
      secret: '',
      status: webhook.status,
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const confirmDelete = async () => {
    if (!deleteConfirm) return;
    setSubmitLoading(true);
    try {
      await api.webhooks.archive(deleteConfirm.id);
      success('Webhook deleted successfully');
      setDeleteConfirm(null);
      void fetchWebhooks();
    } catch (err) {
      toastError(err instanceof Error ? err.message : 'Failed to delete webhook');
    } finally {
      setSubmitLoading(false);
    }
  };

  const handleTest = async (webhook: Webhook) => {
    setTestLoadingIds((prev) => new Set(prev).add(webhook.id));
    try {
      await api.webhooks.test(webhook.id);
      success('Test webhook sent successfully');
      void fetchWebhooks();
    } catch (err) {
      toastError(err instanceof Error ? err.message : 'Failed to test webhook');
    } finally {
      setTestLoadingIds((prev) => {
        const next = new Set(prev);
        next.delete(webhook.id);
        return next;
      });
    }
  };

  const validateForm = () => {
    const errors: Record<string, string> = {};
    if (!formData.name?.trim()) errors.name = 'Webhook name is required';
    if (!formData.url?.trim()) errors.url = 'URL is required';
    else if (!safeHttpUrl(formData.url)) errors.url = 'URL must start with http:// or https://';
    if (!formData.events?.trim()) errors.events = 'Events are required';
    else {
      try {
        const parsed = JSON.parse(formData.events);
        if (!Array.isArray(parsed) || parsed.length === 0 || parsed.some((e) => typeof e !== 'string' || !e.trim())) {
          errors.events = 'Events must be a non-empty JSON array of event names';
        }
      } catch {
        errors.events = 'Invalid JSON array';
      }
    }
    if (!editingWebhook && !formData.secret?.trim()) errors.secret = 'Secret is required';
    setFormErrors(errors);
    if (Object.keys(errors).length > 0) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"]')?.focus());
      return false;
    }
    return true;
  };

  const handleSubmit = async () => {
    if (!validateForm()) return;
    setSubmitLoading(true);
    try {
      let events;
      try {
        events = JSON.parse(formData.events);
      } catch {
        events = [];
      }
      const webhookData = {
        name: formData.name,
        url: formData.url,
        events,
        ...(formData.secret.trim() ? { secret: formData.secret } : {}),
        status: formData.status,
      };
      if (editingWebhook) {
        await api.webhooks.update(editingWebhook.id, webhookData);
        success('Webhook updated successfully');
      } else {
        await api.webhooks.create({ ...webhookData, secret: formData.secret });
        success('Webhook created successfully');
      }
      setModalOpen(false);
      void fetchWebhooks();
    } catch (err: unknown) {
      const e = err as { status?: number; message?: string };
      if (typeof e?.status === 'number' && e.status >= 400 && e.status < 500) toastError(e.message || 'Validation failed');
      else toastError('Failed to save webhook');
    } finally {
      setSubmitLoading(false);
    }
  };

  return (
    <div className="crm-area hs-crm-page">
      <header className="hs-header">
        <div className="hs-title-group">
          <h1 className="hs-title">Webhooks</h1>
          <span className="hs-title-count">{total.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh webhooks"
            aria-label="Refresh webhooks"
            onClick={() => { void fetchWebhooks(); }}
            disabled={loading}
          >
            <RefreshCw size={15} className={loading ? 'loading-spinner' : ''} />
          </button>
          <button type="button" className="hs-primary-cta" onClick={handleCreate}>
            <Plus size={15} />
            New webhook
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Webhook status views">
        {[{ value: '', label: 'All webhooks' }, ...statusOptions].map((tab) => {
          const active = statusFilter === tab.value;
          return (
            <button
              key={tab.value || 'all'}
              type="button"
              className={active ? 'is-active' : undefined}
              aria-pressed={active}
              onClick={() => { setStatusFilter(tab.value); setPage(1); }}
            >
              <TableIcon size={13} />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </nav>

      <section className="hs-workspace" aria-label="Webhooks list">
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
                  aria-label="Search webhooks"
                />
              </div>
              <label className="hs-inline-filter">
                <select
                  value={statusFilter}
                  onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by webhook status"
                >
                  <option value="">All statuses</option>
                  {statusOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>
              {(query || statusFilter) && (
                <button
                  type="button"
                  className="hs-clear-filters"
                  onClick={() => { setQuery(''); setStatusFilter(''); setPage(1); }}
                >
                  Clear filters
                </button>
              )}
            </div>
          </div>
        </div>

        {loadError && (
          <div className="crm-state crm-error-state" role="alert">
            <span>{loadError}</span>
            <button type="button" className="crm-inline-action" onClick={() => void fetchWebhooks()}>
              Retry
            </button>
          </div>
        )}

        {loading && !webhooks.length ? (
          <div className="crm-skeleton-stack" role="status" aria-label="Loading webhooks">
            {[0, 1, 2, 3].map((i) => <div key={i} className="crm-skeleton-row" />)}
          </div>
        ) : loadError && !webhooks.length ? null : !webhooks.length ? (
          <div className="crm-state crm-empty-state" role="status">
            <span className="crm-empty-title">{query || statusFilter ? 'No matching webhooks' : 'No webhooks yet'}</span>
            <span>
              {query || statusFilter
                ? 'Try clearing your search or status filter.'
                : 'Connect CRM events to your external services and monitor delivery health.'}
            </span>
            {!(query || statusFilter) && (
              <button type="button" className="crm-inline-action" onClick={handleCreate}>
                <Plus size={14} /> New webhook
              </button>
            )}
          </div>
        ) : (
          <div className="hs-table-wrap">
            <table className="hs-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Endpoint URL</th>
                  <th>Subscribed events</th>
                  <th>Status</th>
                  <th className="hs-col-num">Failures</th>
                  <th>Last triggered</th>
                  <th className="hs-col-actions" aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {webhooks.map((w) => (
                  <tr key={w.id} onClick={() => handleEdit(w)}>
                    <td>
                      <div className="hs-name-cell">
                        <WebhookIcon size={15} style={{ color: 'var(--color-orange)', flexShrink: 0 }} />
                        <button
                          type="button"
                          className="hs-record-link"
                          onClick={(e) => { e.stopPropagation(); handleEdit(w); }}
                        >
                          {w.name}
                        </button>
                      </div>
                    </td>
                    <td>
                      <code className="text-xs font-mono" style={{ color: 'var(--color-purple-ink)' }}>{w.url}</code>
                    </td>
                    <td>
                      <div className="flex items-center gap-1.5 flex-wrap">
                        {(w.events || []).slice(0, 2).map((ev) => (
                          <span key={ev} className="crm-beige-pill text-xs">{ev}</span>
                        ))}
                        {(w.events || []).length > 2 && (
                          <span className="hs-muted text-xs">+{(w.events || []).length - 2} more</span>
                        )}
                      </div>
                    </td>
                    <td>
                      <Badge variant={getStatusBadge(w.status)} size="sm" dot>{w.status}</Badge>
                    </td>
                    <td className="hs-col-num">
                      {w.failure_count > 0 ? (
                        <div className="flex flex-col items-end">
                          <span className="text-red-600 font-semibold">{w.failure_count}</span>
                          {w.last_failure_reason && (
                            <span className="text-xs text-red-600 max-w-[180px] truncate" title={w.last_failure_reason}>
                              {w.last_failure_reason}
                            </span>
                          )}
                        </div>
                      ) : (
                        <span className="hs-muted">0</span>
                      )}
                    </td>
                    <td>
                      <span className="hs-activity-time">
                        {w.last_triggered_at ? new Date(w.last_triggered_at).toLocaleString() : 'Never'}
                      </span>
                    </td>
                    <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                      <div className="hs-row-actions">
                        <button
                          type="button"
                          title="Send test event"
                          aria-label={`Test webhook ${w.name}`}
                          onClick={() => void handleTest(w)}
                          disabled={testLoadingIds.has(w.id)}
                        >
                          {testLoadingIds.has(w.id) ? <Loader2 size={13} className="loading-spinner" /> : <TestTube size={13} />}
                        </button>
                        <button
                          type="button"
                          title="Edit webhook"
                          aria-label={`Edit webhook ${w.name}`}
                          onClick={() => handleEdit(w)}
                        >
                          <Pencil size={13} />
                        </button>
                        <button
                          type="button"
                          className="is-danger"
                          title="Delete webhook"
                          aria-label={`Delete webhook ${w.name}`}
                          onClick={() => setDeleteConfirm(w)}
                        >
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
            <span className="hs-total-pill">{total.toLocaleString()} {total === 1 ? 'webhook' : 'webhooks'}</span>
            {total > 0 && (
              <div className="hs-pager">
                <button type="button" onClick={() => setPage(page - 1)} disabled={loading || page <= 1} aria-label="Previous page">
                  <ChevronLeft size={14} />
                </button>
                <span>Page {page} of {totalPages}</span>
                <button type="button" onClick={() => setPage(page + 1)} disabled={loading || page >= totalPages} aria-label="Next page">
                  <ChevronRight size={14} />
                </button>
                <select value={pageSize} onChange={(e) => { setPageSize(Number(e.target.value)); setPage(1); }} aria-label="Webhooks per page">
                  {[25, 50, 100].map((size) => <option key={size} value={size}>{size} per page</option>)}
                </select>
              </div>
            )}
          </div>
        </footer>
      </section>

      <CrmDialog
        isOpen={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editingWebhook ? 'Edit Webhook' : 'Create Webhook'}
        variant="drawer"
        busy={submitLoading}
      >
        <form className="hs-drawer-form" noValidate onSubmit={(e) => { e.preventDefault(); void handleSubmit(); }}>
          <div className="hs-drawer-body">
            <FormField label="Name" error={formErrors.name} required>
              <Input value={formData.name} onChange={(e) => setFormData({ ...formData, name: e.target.value })} placeholder="e.g. CRM Lead Sync" />
            </FormField>
            <FormField label="Endpoint URL" error={formErrors.url} required>
              <Input value={formData.url} onChange={(e) => setFormData({ ...formData, url: e.target.value })} placeholder="https://example.com/webhook" type="url" />
            </FormField>
            <FormField label="Events (JSON Array)" error={formErrors.events} required>
              <Textarea
                value={formData.events}
                onChange={(e) => setFormData({ ...formData, events: e.target.value })}
                placeholder='["lead.created", "deal.updated"]'
                rows={4}
                className="font-mono text-sm"
              />
            </FormField>
            <FormField label="Signing secret" error={formErrors.secret} required={!editingWebhook} helpText={editingWebhook ? 'Leave blank to keep existing secret.' : undefined}>
              <Input value={formData.secret} onChange={(e) => setFormData({ ...formData, secret: e.target.value })} placeholder="Webhook signing secret" type="password" />
            </FormField>
            <FormField label="Status" required>
              <Select value={formData.status} onChange={(e) => setFormData({ ...formData, status: e.target.value })}>
                {statusOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading}>
              {submitLoading ? 'Saving...' : editingWebhook ? 'Save' : 'Create'}
            </button>
            <button type="button" className="hs-btn-secondary" onClick={() => setModalOpen(false)} disabled={submitLoading}>
              Cancel
            </button>
          </div>
        </form>
      </CrmDialog>

      <ConfirmDialog
        isOpen={!!deleteConfirm}
        onClose={() => setDeleteConfirm(null)}
        onConfirm={confirmDelete}
        title="Delete Webhook"
        message={`Are you sure you want to delete "${deleteConfirm?.name}"? This action cannot be undone.`}
        confirmText="Delete"
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
