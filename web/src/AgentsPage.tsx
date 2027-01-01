import './Crm.css';
import { useSearchParams } from 'react-router-dom';
import { useState, useEffect, useCallback, useRef } from 'react';
import {
  Bot,
  ChevronLeft,
  ChevronRight,
  Copy,
  Eye,
  KeyRound,
  Pencil,
  Plus,
  RefreshCw,
  RotateCw,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { api, type ApiKey } from './api';
import { useDebouncedSearch } from './automation-data';
import { CrmDialog } from './CrmUI';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog } from './components';
import { useToastActions } from './ToastContext';

export type { ApiKey };

export interface Agent {
  id: string;
  name: string;
  description: string;
  provider: string;
  enabled: boolean;
  scopes: string[];
  rate_limit?: number;
  last_used_at?: string;
  created_at: string;
  updated_at: string;
}

const DEFAULT_PAGE_SIZE = 25;

const scopeOptions = [
  { value: 'companies:read', label: 'Companies: Read' },
  { value: 'companies:write', label: 'Companies: Write' },
  { value: 'contacts:read', label: 'Contacts: Read' },
  { value: 'contacts:write', label: 'Contacts: Write' },
  { value: 'leads:read', label: 'Leads: Read' },
  { value: 'leads:write', label: 'Leads: Write' },
  { value: 'deals:read', label: 'Deals: Read' },
  { value: 'deals:write', label: 'Deals: Write' },
  { value: 'tasks:read', label: 'Tasks: Read' },
  { value: 'tasks:write', label: 'Tasks: Write' },
  { value: 'projects:read', label: 'Projects: Read' },
  { value: 'projects:write', label: 'Projects: Write' },
  { value: 'search:read', label: 'Search: Read' },
  { value: 'workflows:read', label: 'Workflows: Read' },
  { value: 'workflows:write', label: 'Workflows: Write' },
  { value: 'integrations:read', label: 'Integrations: Read' },
  { value: 'integrations:write', label: 'Integrations: Write' },
  { value: 'admin:read', label: 'Admin: Read' },
  { value: 'admin:write', label: 'Admin: Write' },
];

const agentTypes = [
  { value: 'chat', label: 'Chat Agent' },
  { value: 'worker', label: 'Background Worker' },
  { value: 'webhook', label: 'Webhook Handler' },
  { value: 'mcp', label: 'MCP Server' },
];

export function AgentsPage() {
  const { success, error: toastError } = useToastActions();
  const [apiKeys, setApiKeys] = useState<ApiKey[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [availableAgents, setAvailableAgents] = useState<Agent[]>([]);
  const [agentsLoadError, setAgentsLoadError] = useState('');
  const [totalKeys, setTotalKeys] = useState(0);
  const [totalAgents, setTotalAgents] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize] = useState(DEFAULT_PAGE_SIZE);
  const [query, setQuery] = useState('');
  const debouncedQuery = useDebouncedSearch(query);
  const [params] = useSearchParams();
  const [activeTab, setActiveTab] = useState<'keys' | 'agents'>(() => (params.get('tab') === 'agents' ? 'agents' : 'keys'));
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editingKey, setEditingKey] = useState<ApiKey | null>(null);
  const [editingAgent, setEditingAgent] = useState<Agent | null>(null);
  const [formData, setFormData] = useState({
    name: '',
    scopes: [] as string[],
    rate_limit: '1000',
    expires_at: '',
    description: '',
    type: 'chat' as 'chat' | 'worker' | 'webhook' | 'mcp',
    config: '{}',
  });
  const [formErrors, setFormErrors] = useState<Record<string, string>>({});
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<ApiKey | Agent | null>(null);
  const [deleteType, setDeleteType] = useState<'key' | 'agent' | null>(null);
  const [permanentDelete, setPermanentDelete] = useState(false);
  const [selectedAgentID, setSelectedAgentID] = useState('');
  const [generatedKey, setGeneratedKey] = useState<string | null>(null);
  const [revealedKey, setRevealedKey] = useState<string | null>(null);
  const [keyActionBusy, setKeyActionBusy] = useState<string | null>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const totalCount = activeTab === 'keys' ? totalKeys : totalAgents;
  const totalPages = Math.max(1, Math.ceil(totalCount / pageSize));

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

  const fetchAvailableAgents = useCallback(async () => {
    try {
      const response = await api.get<{ items: Agent[]; total: number }>('/agents', { params: { limit: 200 } });
      setAvailableAgents(response.items || []);
      setAgentsLoadError('');
    } catch (err) {
      setAgentsLoadError(err instanceof Error ? err.message : 'Failed to load agent choices');
    }
  }, []);

  const keysSeqRef = useRef(0);
  const agentsSeqRef = useRef(0);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const fetchApiKeys = useCallback(async () => {
    const seq = ++keysSeqRef.current;
    setLoading(true);
    setLoadError('');
    try {
      const response = await api.get<{ items: ApiKey[]; total: number }>('/api-keys', {
        params: { q: debouncedQuery, limit: pageSize, offset: (page - 1) * pageSize },
      });
      if (seq !== keysSeqRef.current) return;
      const items = response.items || [];
      const total = response.total || 0;
      const maxPage = Math.max(1, Math.ceil(total / pageSize));
      if (page > maxPage) {
        setPage(maxPage);
        return;
      }
      setApiKeys(items);
      setTotalKeys(total);
      setNowMs(Date.now());
    } catch (err) {
      if (seq !== keysSeqRef.current) return;
      const msg = err instanceof Error ? err.message : 'Failed to load API keys';
      setLoadError(msg);
      toastError(msg);
    } finally {
      if (seq === keysSeqRef.current) setLoading(false);
    }
  }, [debouncedQuery, page, pageSize, toastError]);

  const fetchAgents = useCallback(async () => {
    const seq = ++agentsSeqRef.current;
    setLoading(true);
    setLoadError('');
    try {
      const response = await api.get<{ items: Agent[]; total: number }>('/agents', {
        params: { q: debouncedQuery, limit: pageSize, offset: (page - 1) * pageSize },
      });
      if (seq !== agentsSeqRef.current) return;
      const items = response.items || [];
      const nextTotal = response.total || 0;
      const maxPage = Math.max(1, Math.ceil(nextTotal / pageSize));
      if (page > maxPage) {
        setPage(maxPage);
        return;
      }
      setAgents(items);
      setTotalAgents(nextTotal);
    } catch (err) {
      if (seq !== agentsSeqRef.current) return;
      const msg = err instanceof Error ? err.message : 'Failed to load agents';
      setLoadError(msg);
      toastError(msg);
    } finally {
      if (seq === agentsSeqRef.current) setLoading(false);
    }
  }, [debouncedQuery, page, pageSize, toastError]);

  useEffect(() => { void fetchAvailableAgents(); }, [fetchAvailableAgents]);
  useEffect(() => {
    if (activeTab === 'keys') void fetchApiKeys();
    else void fetchAgents();
  }, [activeTab, fetchApiKeys, fetchAgents]);

  const handleCreateKey = () => {
    setEditingKey(null);
    setEditingAgent(null);
    setSelectedAgentID(availableAgents.find((a) => a.enabled)?.id || '');
    setFormData({ name: '', scopes: [], rate_limit: '1000', expires_at: '', description: '', type: 'chat', config: '{}' });
    setFormErrors({});
    setGeneratedKey(null);
    setModalOpen(true);
  };

  const handleCreateAgent = () => {
    setEditingKey(null);
    setEditingAgent(null);
    setFormData({ name: '', scopes: [], rate_limit: '1000', expires_at: '', description: '', type: 'chat', config: '{}' });
    setFormErrors({});
    setGeneratedKey(null);
    setModalOpen(true);
  };

  const handleEditKey = (key: ApiKey) => {
    setEditingAgent(null);
    setEditingKey(key);
    setSelectedAgentID(key.agent_id);
    setFormData({ name: key.name, scopes: key.scopes || [], rate_limit: String(key.rate_limit), expires_at: key.expires_at ? key.expires_at.split('T')[0] : '', description: '', type: 'chat', config: '{}' });
    setFormErrors({});
    setGeneratedKey(null);
    setModalOpen(true);
  };

  const handleEditAgent = (agent: Agent) => {
    setEditingKey(null);
    setEditingAgent(agent);
    setFormData({ name: agent.name, scopes: agent.scopes || [], rate_limit: String(agent.rate_limit || 1000), expires_at: '', description: agent.description, type: agent.provider as typeof formData.type, config: '{}' });
    setFormErrors({});
    setGeneratedKey(null);
    setModalOpen(true);
  };

  const handleDelete = (item: ApiKey | Agent, type: 'key' | 'agent', permanent = false) => {
    setDeleteConfirm(item);
    setDeleteType(type);
    setPermanentDelete(permanent);
  };

  const handleRestoreAgent = async (a: Agent) => {
    try {
      await api.patch(`/agents/${encodeURIComponent(a.id)}/restore`, {});
      success(`Agent "${a.name}" re-enabled`);
      void fetchAgents();
      void fetchAvailableAgents();
    } catch (e: unknown) {
      toastError(e instanceof Error ? e.message : 'Failed to restore agent');
    }
  };

  const confirmDelete = async () => {
    if (!deleteConfirm || !deleteType) return;
    setSubmitLoading(true);
    try {
      if (deleteType === 'key') {
        if (permanentDelete) {
          await api.apiKeys.delete(deleteConfirm.id);
          success('API key permanently deleted');
        } else {
          await api.delete(`/api-keys/${encodeURIComponent(deleteConfirm.id)}`);
          success('API key revoked');
        }
        void fetchApiKeys();
      } else {
        if (permanentDelete) {
          await api.delete(`/agents/${encodeURIComponent(deleteConfirm.id)}?action=delete`);
          success('Agent permanently deleted');
        } else {
          await api.delete(`/agents/${encodeURIComponent(deleteConfirm.id)}`);
          success('Agent disabled — its API keys are revoked');
        }
        void fetchAgents();
        void fetchAvailableAgents();
      }
      setDeleteConfirm(null);
      setDeleteType(null);
      setPermanentDelete(false);
    } catch (err) {
      toastError(err instanceof Error ? err.message : 'Operation failed');
    } finally {
      setSubmitLoading(false);
    }
  };

  const validateForm = () => {
    const errors: Record<string, string> = {};
    if (!formData.name?.trim()) errors.name = 'Name is required';
    if (formData.scopes.length === 0) errors.scopes = 'At least one scope is required';
    if (activeTab === 'keys' && !selectedAgentID) errors.agent_id = 'Select an agent';
    if (activeTab === 'agents' && !formData.type) errors.type = 'Agent type is required';
    const rateLimit = Number(formData.rate_limit);
    if (isNaN(rateLimit) || rateLimit < 1) errors.rate_limit = 'Rate limit must be positive';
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
      if (activeTab === 'keys') {
        const keyData = {
          name: formData.name,
          ...(editingKey ? {} : { agent_id: selectedAgentID }),
          scopes: formData.scopes,
          rate_limit: Number(formData.rate_limit),
          expires_at: formData.expires_at ? new Date(formData.expires_at + 'T23:59:59Z').toISOString() : editingKey ? '' : undefined,
        };
        let keepOpenForKey = false;
        if (editingKey) {
          await api.patch(`/api-keys/${encodeURIComponent(editingKey.id)}`, keyData);
          success('API key updated');
        } else {
          const response = await api.post<{ key: string; api_key: ApiKey }>('/api-keys/create', keyData);
          success('API key created');
          if (response.key) {
            setGeneratedKey(response.key);
            keepOpenForKey = true;
          }
        }
        void fetchApiKeys();
        if (!keepOpenForKey) setModalOpen(false);
      } else {
        const agentData = {
          name: formData.name,
          description: formData.description,
          provider: formData.type,
          enabled: editingAgent?.enabled ?? true,
          scopes: formData.scopes,
          rate_limit: Number(formData.rate_limit),
        };
        if (editingAgent) {
          await api.patch(`/agents/${encodeURIComponent(editingAgent.id)}`, agentData);
          success('Agent updated');
        } else {
          await api.post('/agents/create', agentData);
          success('Agent created');
        }
        void fetchAgents();
        void fetchAvailableAgents();
        setModalOpen(false);
      }
    } catch (err: unknown) {
      const e = err as { status?: number; message?: string };
      if (typeof e?.status === 'number' && e.status >= 400 && e.status < 500) toastError(e.message || 'Validation failed');
      else toastError('Failed to save');
    } finally {
      setSubmitLoading(false);
    }
  };

  const copyText = async (value: string, successMessage: string) => {
    if (!navigator.clipboard?.writeText) {
      toastError('Clipboard unavailable — copy manually');
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      success(successMessage);
    } catch {
      toastError('Could not copy to clipboard');
    }
  };

  const handleKeyAction = async (action: 'copy' | 'show' | 'rotate' | 'revoke' | 'delete', k: ApiKey) => {
    if (action === 'revoke') { handleDelete(k, 'key'); return; }
    if (action === 'delete') { setDeleteConfirm(k); setDeleteType('key'); setPermanentDelete(true); return; }
    if (keyActionBusy) return;
    setKeyActionBusy(k.id);
    try {
      if (action === 'copy') {
        const res = await api.post<{ key: string }>(`/api-keys/${encodeURIComponent(k.id)}/reveal`, {});
        await copyText(res.key, 'Full API key copied to clipboard');
      } else if (action === 'show') {
        const res = await api.post<{ key: string }>(`/api-keys/${encodeURIComponent(k.id)}/reveal`, {});
        setRevealedKey(res.key);
      } else if (action === 'rotate') {
        const res = await api.post<{ key: string; api_key: ApiKey }>(`/api-keys/${encodeURIComponent(k.id)}/rotate`, {});
        setRevealedKey(res.key);
        success('Key rotated — copy the new key now');
        void fetchApiKeys();
      }
    } catch (e: unknown) {
      toastError(e instanceof Error ? e.message : 'Action failed');
    } finally {
      setKeyActionBusy(null);
    }
  };

  return (
    <div className="crm-area hs-crm-page">
      <header className="hs-header">
        <div className="hs-title-group">
          <h1 className="hs-title">Agents &amp; API Keys</h1>
          <span className="hs-title-count">{totalCount.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh"
            aria-label="Refresh list"
            onClick={() => { if (activeTab === 'keys') void fetchApiKeys(); else void fetchAgents(); }}
            disabled={loading}
          >
            <RefreshCw size={15} className={loading ? 'loading-spinner' : ''} />
          </button>
          <button
            type="button"
            className="hs-primary-cta"
            onClick={activeTab === 'keys' ? handleCreateKey : handleCreateAgent}
          >
            <Plus size={15} />
            {activeTab === 'keys' ? 'New API key' : 'New agent'}
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Access management tabs">
        <button
          type="button"
          className={activeTab === 'keys' ? 'is-active' : undefined}
          aria-pressed={activeTab === 'keys'}
          onClick={() => { setActiveTab('keys'); setPage(1); }}
        >
          <KeyRound size={13} />
          <span>API Keys</span>
        </button>
        <button
          type="button"
          className={activeTab === 'agents' ? 'is-active' : undefined}
          aria-pressed={activeTab === 'agents'}
          onClick={() => { setActiveTab('agents'); setPage(1); }}
        >
          <Bot size={13} />
          <span>Agents</span>
        </button>
      </nav>

      <section className="hs-workspace" aria-label="Access management records">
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
                  placeholder={activeTab === 'keys' ? 'Search API keys ( / )' : 'Search agents ( / )'}
                  aria-label="Search access records"
                />
              </div>
              {query && (
                <button type="button" className="hs-clear-filters" onClick={() => { setQuery(''); setPage(1); }}>
                  Clear search
                </button>
              )}
            </div>
          </div>
        </div>

        {revealedKey && (
          <div className="p-3.5 rounded-lg border flex items-center justify-between gap-3 flex-wrap" style={{ background: 'var(--color-orange-light)', borderColor: 'var(--color-orange)' }}>
            <div className="min-w-0 flex-1">
              <p className="text-xs font-bold text-black mb-1">Full API Key (stored encrypted — reveal anytime while active when CRM_ENCRYPTION_KEY is configured)</p>
              <code className="text-xs font-mono break-all bg-white px-2.5 py-1.5 rounded border border-neutral-200 block">{revealedKey}</code>
            </div>
            <div className="flex items-center gap-2">
              <button type="button" className="hs-btn-create" onClick={() => void copyText(revealedKey, 'Copied')}>
                <Copy size={13} /> Copy
              </button>
              <button type="button" className="hs-btn-secondary" onClick={() => setRevealedKey(null)}>
                <X size={13} /> Hide
              </button>
            </div>
          </div>
        )}

        {loadError && (
          <div className="crm-state crm-error-state" role="alert">
            <span>{loadError}</span>
            <button type="button" className="crm-inline-action" onClick={() => { if (activeTab === 'keys') void fetchApiKeys(); else void fetchAgents(); }}>
              Retry
            </button>
          </div>
        )}

        {activeTab === 'keys' ? (
          loading && !apiKeys.length ? (
            <div className="crm-skeleton-stack" role="status"><div className="crm-skeleton-row" /><div className="crm-skeleton-row" /></div>
          ) : loadError && !apiKeys.length ? null : !apiKeys.length ? (
            <div className="crm-state crm-empty-state">
              <span className="crm-empty-title">No API keys yet</span>
              <span>Issue scoped API keys for your agents and MCP integrations.</span>
              <button type="button" className="crm-inline-action" onClick={handleCreateKey}><Plus size={14} /> New API key</button>
            </div>
          ) : (
            <div className="hs-table-wrap">
              <table className="hs-table">
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Key prefix</th>
                    <th>Scopes</th>
                    <th>Rate limit</th>
                    <th>Status</th>
                    <th>Last used</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {apiKeys.map((k) => {
                    const isActive = !k.revoked_at && (!k.expires_at || new Date(k.expires_at).getTime() > nowMs);
                    return (
                      <tr key={k.id} onClick={() => handleEditKey(k)}>
                        <td>
                          <button type="button" className="hs-record-link" onClick={(e) => { e.stopPropagation(); handleEditKey(k); }}>
                            {k.name}
                          </button>
                        </td>
                        <td><code className="text-xs font-mono">{k.prefix}…</code></td>
                        <td>
                          <div className="flex items-center gap-1 flex-wrap">
                            {(k.scopes || []).slice(0, 2).map((s) => <span key={s} className="crm-beige-pill text-xs">{s}</span>)}
                            {(k.scopes || []).length > 2 && <span className="hs-muted text-xs">+{(k.scopes || []).length - 2}</span>}
                          </div>
                        </td>
                        <td className="hs-tabular">{k.rate_limit}/min</td>
                        <td>
                          <Badge variant={isActive ? 'success' : 'neutral'} size="sm" dot>
                            {k.revoked_at ? 'Revoked' : isActive ? 'Active' : 'Expired'}
                          </Badge>
                        </td>
                        <td><span className="hs-activity-time">{k.last_used_at ? new Date(k.last_used_at).toLocaleString() : 'Never'}</span></td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button type="button" title="Copy key" aria-label={`Copy key ${k.name}`} onClick={() => void handleKeyAction('copy', k)}><Copy size={13} /></button>
                            <button type="button" title="Reveal key" aria-label={`Reveal key ${k.name}`} onClick={() => void handleKeyAction('show', k)}><Eye size={13} /></button>
                            <button type="button" title="Rotate key" aria-label={`Rotate key ${k.name}`} onClick={() => void handleKeyAction('rotate', k)}><RotateCw size={13} /></button>
                            <button type="button" title="Edit key" aria-label={`Edit key ${k.name}`} onClick={() => handleEditKey(k)}><Pencil size={13} /></button>
                            {isActive && (
                              <button type="button" title="Revoke key" aria-label={`Revoke key ${k.name}`} onClick={() => void handleKeyAction('revoke', k)}><X size={13} /></button>
                            )}
                            <button type="button" className="is-danger" title="Delete key permanently" aria-label={`Delete key ${k.name} permanently`} onClick={() => void handleKeyAction('delete', k)}><Trash2 size={13} /></button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )
        ) : (
          loading && !agents.length ? (
            <div className="crm-skeleton-stack" role="status"><div className="crm-skeleton-row" /><div className="crm-skeleton-row" /></div>
          ) : loadError && !agents.length ? null : !agents.length ? (
            <div className="crm-state crm-empty-state">
              <span className="crm-empty-title">No agents yet</span>
              <span>Create workspace agents with scoped CRM permissions.</span>
              <button type="button" className="crm-inline-action" onClick={handleCreateAgent}><Plus size={14} /> New agent</button>
            </div>
          ) : (
            <div className="hs-table-wrap">
              <table className="hs-table">
                <thead>
                  <tr>
                    <th>Agent name</th>
                    <th>Type</th>
                    <th>Status</th>
                    <th>Scopes</th>
                    <th>Last used</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {agents.map((a) => (
                    <tr key={a.id} onClick={() => handleEditAgent(a)}>
                      <td>
                        <button type="button" className="hs-record-link" onClick={(e) => { e.stopPropagation(); handleEditAgent(a); }}>
                          {a.name}
                        </button>
                      </td>
                      <td><span className="crm-purple-pill">{a.provider}</span></td>
                      <td><Badge variant={a.enabled ? 'success' : 'neutral'} size="sm" dot>{a.enabled ? 'Active' : 'Disabled'}</Badge></td>
                      <td>
                        <div className="flex items-center gap-1 flex-wrap">
                          {(a.scopes || []).slice(0, 2).map((s) => <span key={s} className="crm-beige-pill text-xs">{s}</span>)}
                          {(a.scopes || []).length > 2 && <span className="hs-muted text-xs">+{(a.scopes || []).length - 2}</span>}
                        </div>
                      </td>
                      <td><span className="hs-activity-time">{a.last_used_at ? new Date(a.last_used_at).toLocaleString() : 'Never'}</span></td>
                      <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                        <div className="hs-row-actions">
                          {!a.enabled ? (
                            <button type="button" title="Restore agent" aria-label={`Restore agent ${a.name}`} onClick={() => void handleRestoreAgent(a)}>
                              <RefreshCw size={13} />
                            </button>
                          ) : (
                            <button type="button" title="Disable agent" aria-label={`Disable agent ${a.name}`} onClick={() => handleDelete(a, 'agent', false)}>
                              <X size={13} />
                            </button>
                          )}
                          <button type="button" title="Edit agent" aria-label={`Edit agent ${a.name}`} onClick={() => handleEditAgent(a)}><Pencil size={13} /></button>
                          <button type="button" className="is-danger" title="Delete agent permanently" aria-label={`Delete agent ${a.name} permanently`} onClick={() => handleDelete(a, 'agent', true)}><Trash2 size={13} /></button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        )}

        <footer className="hs-footer">
          <div className="hs-footer-left">
            <span className="hs-total-pill">{totalCount.toLocaleString()} {activeTab === 'keys' ? 'keys' : 'agents'}</span>
            {totalCount > 0 && (
              <div className="hs-pager">
                <button type="button" onClick={() => setPage(page - 1)} disabled={loading || page <= 1} aria-label="Previous page">
                  <ChevronLeft size={14} />
                </button>
                <span>Page {page} of {totalPages}</span>
                <button type="button" onClick={() => setPage(page + 1)} disabled={loading || page >= totalPages} aria-label="Next page">
                  <ChevronRight size={14} />
                </button>
              </div>
            )}
          </div>
        </footer>
      </section>

      <CrmDialog
        isOpen={modalOpen}
        onClose={() => { setModalOpen(false); setGeneratedKey(null); setEditingKey(null); setEditingAgent(null); }}
        title={activeTab === 'keys' ? (editingKey ? 'Edit API Key' : 'Create API Key') : (editingAgent ? 'Edit Agent' : 'Create Agent')}
        variant="drawer"
        busy={submitLoading}
      >
        <form className="hs-drawer-form" noValidate onSubmit={(e) => { e.preventDefault(); if (!generatedKey) void handleSubmit(); }}>
          <div className="hs-drawer-body">
            <FormField label="Name" error={formErrors.name} required>
              <Input value={formData.name} onChange={(e) => setFormData({ ...formData, name: e.target.value })} placeholder={activeTab === 'keys' ? 'API key label' : 'Agent name'} />
            </FormField>

            <FormField label="Permissions (Scopes)" error={formErrors.scopes} required>
              <div className="flex items-center gap-2 mb-2 flex-wrap">
                <button type="button" className="hs-btn-secondary" style={{ height: 28, padding: '0 10px', fontSize: 12 }} onClick={() => setFormData({ ...formData, scopes: scopeOptions.map((s) => s.value) })}>
                  Select all
                </button>
                <button type="button" className="hs-btn-secondary" style={{ height: 28, padding: '0 10px', fontSize: 12 }} onClick={() => setFormData({ ...formData, scopes: [] })}>
                  Clear
                </button>
                <span className="text-xs text-muted ml-auto">{formData.scopes.length} selected</span>
              </div>
              <div className="agent-scope-grid">
                {scopeOptions.map((scope) => (
                  <label key={scope.value} className="agent-scope-option">
                    <input
                      type="checkbox"
                      checked={formData.scopes.includes(scope.value)}
                      onChange={(e) =>
                        setFormData({
                          ...formData,
                          scopes: e.target.checked ? [...formData.scopes, scope.value] : formData.scopes.filter((s) => s !== scope.value),
                        })
                      }
                    />
                    <span className="text-xs">{scope.label}</span>
                  </label>
                ))}
              </div>
            </FormField>

            {activeTab === 'keys' ? (
              <>
                {!editingKey && (
                  <FormField label="Agent" error={formErrors.agent_id || agentsLoadError} required>
                    <Select value={selectedAgentID} onChange={(e) => setSelectedAgentID(e.target.value)}>
                      <option value="">Select agent</option>
                      {availableAgents.filter((a) => a.enabled).map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
                    </Select>
                    {agentsLoadError && (
                      <button type="button" className="crm-inline-action" onClick={() => void fetchAvailableAgents()}>
                        Retry loading agents
                      </button>
                    )}
                  </FormField>
                )}
                <FormField label="Rate limit (req/min)" error={formErrors.rate_limit}>
                  <Input type="number" min="1" value={formData.rate_limit} onChange={(e) => setFormData({ ...formData, rate_limit: e.target.value })} placeholder="1000" />
                </FormField>
                <FormField label="Expires at (optional)">
                  <Input type="date" value={formData.expires_at} onChange={(e) => setFormData({ ...formData, expires_at: e.target.value })} />
                </FormField>
              </>
            ) : (
              <>
                <FormField label="Agent type" error={formErrors.type} required>
                  <Select value={formData.type} onChange={(e) => setFormData({ ...formData, type: e.target.value as typeof formData.type })}>
                    {agentTypes.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
                  </Select>
                </FormField>
                <FormField label="Description">
                  <Textarea value={formData.description} onChange={(e) => setFormData({ ...formData, description: e.target.value })} placeholder="What this agent does..." rows={3} />
                </FormField>
              </>
            )}

            {generatedKey && (
              <div className="p-3.5 rounded-lg border" style={{ background: 'var(--color-orange-light)', borderColor: 'var(--color-orange)' }}>
                <div className="flex items-center justify-between mb-2">
                  <span className="text-xs font-bold text-black">Generated API Key (copy now — stored encrypted)</span>
                  <button type="button" onClick={() => void copyText(generatedKey, 'API key copied')} className="hs-btn-secondary" style={{ height: 26, padding: '0 10px', fontSize: 11.5 }}>
                    <Copy size={12} style={{ marginRight: 4 }} /> Copy
                  </button>
                </div>
                <code className="text-xs font-mono break-all bg-white p-2 rounded border border-neutral-200 block">{generatedKey}</code>
              </div>
            )}
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading || !!generatedKey}>
              {submitLoading ? 'Saving...' : editingKey || editingAgent ? 'Save' : 'Create'}
            </button>
            <button
              type="button"
              className="hs-btn-secondary"
              onClick={() => { setModalOpen(false); setGeneratedKey(null); setEditingKey(null); setEditingAgent(null); }}
              disabled={submitLoading}
            >
              {generatedKey ? 'Done' : 'Cancel'}
            </button>
          </div>
        </form>
      </CrmDialog>

      <ConfirmDialog
        isOpen={!!deleteConfirm}
        onClose={() => { setDeleteConfirm(null); setDeleteType(null); setPermanentDelete(false); }}
        onConfirm={confirmDelete}
        title={
          deleteType === 'key'
            ? permanentDelete ? 'Delete API key permanently' : 'Revoke API key'
            : permanentDelete ? 'Delete agent permanently' : 'Disable agent'
        }
        message={
          deleteType === 'key'
            ? permanentDelete
              ? `Permanently delete "${deleteConfirm?.name}"?`
              : `Revoke "${deleteConfirm?.name}"? It stops working immediately.`
            : permanentDelete
              ? `Permanently delete "${deleteConfirm?.name}" and all of its API keys? This cannot be undone.`
              : `Disable "${deleteConfirm?.name}"? Its API keys will stop working until restored.`
        }
        confirmText={
          deleteType === 'key'
            ? permanentDelete ? 'Delete permanently' : 'Revoke key'
            : permanentDelete ? 'Delete permanently' : 'Disable agent'
        }
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
