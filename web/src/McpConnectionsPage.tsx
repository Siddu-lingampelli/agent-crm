import './Crm.css';
import { useEffect, useState, useCallback, useRef } from 'react';
import { Link } from 'react-router-dom';
import {
  Activity,
  AlertCircle,
  ArrowRight,
  ArrowUpRight,
  Bot,
  Code2,
  Copy,
  ExternalLink,
  History,
  Key,
  Network,
  Plus,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import { api, getCsrfToken, type McpClient, type McpToken, type McpToolStat, type McpToolCall, ApiError } from './api';
import { Agent } from './AgentsPage';
import { CrmDialog } from './CrmUI';
import { Badge, ConfirmDialog, FormField, Input, Select, Textarea } from './components';
import {
  AdminHeader,
  AdminLoading,
  AdminError,
} from './AdminArea';
import { useToastActions } from './ToastContext';
import styles from './McpConnectionsPage.module.css';

type McpTab = 'clients' | 'tokens' | 'activity';

const OAUTH_SCOPE_OPTIONS = [
  'search:read',
  'companies:read',
  'contacts:read',
  'leads:read',
  'deals:read',
  'tasks:read',
  'calendar:read',
  'companies:write',
  'contacts:write',
  'leads:write',
  'deals:write',
  'tasks:write',
];

export function McpConnectionsPage() {
  const { success, error: toastError } = useToastActions();
  const [clients, setClients] = useState<McpClient[]>([]);
  const [tokens, setTokens] = useState<McpToken[]>([]);
  const [stats, setStats] = useState<McpToolStat[]>([]);
  const [calls, setCalls] = useState<McpToolCall[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [sinceHours, setSinceHours] = useState(24);
  const [activeTab, setActiveTab] = useState<McpTab>('clients');

  // Generate API key drawer
  const [genOpen, setGenOpen] = useState(false);
  const [genAgent, setGenAgent] = useState('');
  const [genName, setGenName] = useState('');
  const [genKey, setGenKey] = useState<string | null>(null);
  const [genLoading, setGenLoading] = useState(false);
  const [genError, setGenError] = useState<string | null>(null);

  // Register OAuth client drawer
  const [regOpen, setRegOpen] = useState(false);
  const [regName, setRegName] = useState('');
  const [regRedirect, setRegRedirect] = useState('http://localhost:3000/callback');
  const [regScopes, setRegScopes] = useState<string[]>(['search:read', 'companies:read', 'contacts:read', 'leads:read', 'tasks:read', 'calendar:read']);
  const [regConfidential, setRegConfidential] = useState(false);
  const [regLoading, setRegLoading] = useState(false);
  const [regError, setRegError] = useState<string | null>(null);
  const [regResult, setRegResult] = useState<{ client_id: string; client_secret?: string } | null>(null);

  // Confirmations
  const [deleteTokenAction, setDeleteTokenAction] = useState<{ hash: string; hard: boolean } | null>(null);
  const [deleteClient, setDeleteClient] = useState<McpClient | null>(null);
  const [revokeLoading, setRevokeLoading] = useState(false);

  const reqSeqRef = useRef(0);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const fetchAll = useCallback(async () => {
    const seq = ++reqSeqRef.current;
    setLoading(true);
    setError(null);
    const results = await Promise.allSettled([
      api.mcp.clients(),
      api.mcp.tokens(),
      api.mcp.stats(sinceHours),
      api.mcp.calls(),
      api.get<{ items: Agent[] }>('/agents', { params: { limit: 200 } }),
    ]);
    if (seq !== reqSeqRef.current) return;
    const [clientsRes, tokensRes, statsRes, callsRes, agentsRes] = results;
    if (clientsRes.status === 'fulfilled') setClients(clientsRes.value.items ?? []);
    if (tokensRes.status === 'fulfilled') setTokens(tokensRes.value.items ?? []);
    if (statsRes.status === 'fulfilled') setStats(statsRes.value.items ?? []);
    if (callsRes.status === 'fulfilled') setCalls(callsRes.value.items ?? []);
    if (agentsRes.status === 'fulfilled') setAgents(agentsRes.value.items ?? []);
    setNowMs(Date.now());
    const rejected = results.filter((r): r is PromiseRejectedResult => r.status === 'rejected');
    if (rejected.length === results.length) {
      const first = rejected[0].reason;
      setError(first instanceof ApiError && first.status === 404
        ? 'MCP observability not enabled on this server.'
        : first instanceof Error ? first.message : 'Failed to load MCP connections');
    } else if (rejected.length > 0) {
      const first = rejected[0].reason;
      toastError(first instanceof Error ? `Partial load failure: ${first.message}` : 'Some MCP sections failed to refresh');
    }
    setLoading(false);
  }, [sinceHours, toastError]);

  useEffect(() => { fetchAll(); }, [fetchAll]);

  const copyToClipboard = async (text: string, label = 'Copied to clipboard') => {
    if (!navigator.clipboard?.writeText) {
      toastError('Clipboard is unavailable in this browser');
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
      success(label);
    } catch {
      toastError('Could not copy to clipboard');
    }
  };

  const mcpUrl = `${window.location.origin}/mcp`;
  const mcpConfigSnippet = JSON.stringify({
    mcpServers: {
      torq: {
        url: mcpUrl,
        headers: {
          Authorization: 'Bearer <YOUR_MCP_TOKEN_OR_API_KEY>',
        },
      },
    },
  }, null, 2);

  const formatDuration = (us: number) => {
    if (us < 1000) return `${us} µs`;
    if (us < 1_000_000) return `${(us / 1000).toFixed(1)} ms`;
    return `${(us / 1_000_000).toFixed(2)} s`;
  };

  const formatTime = (iso: string) => new Date(iso).toLocaleString('en-US', {
    hour: 'numeric',
    minute: '2-digit',
    second: '2-digit',
    month: 'short',
    day: 'numeric',
  });

  const isTokenAlive = (token: McpToken) => {
    if (token.revoked_at) return false;
    return new Date(token.expires_at).getTime() > nowMs;
  };

  const statusBadge = (status: 'ok' | 'error') => (
    <Badge variant={status === 'ok' ? 'success' : 'error'} size="sm" dot>
      {status === 'ok' ? 'OK' : 'Error'}
    </Badge>
  );

  const hasEnabledAgent = agents.some((a) => a.enabled);

  const activeTokenCount = tokens.filter(isTokenAlive).length;
  const totalCalls = stats.reduce((sum, item) => sum + item.calls, 0);
  const totalErrors = stats.reduce((sum, item) => sum + item.errors, 0);

  const openGenerateKey = () => {
    setGenError(null);
    setGenKey(null);
    setGenAgent(agents.find((a) => a.enabled)?.id || '');
    setGenName('MCP agent key');
    setGenOpen(true);
  };

  const openRegisterClient = () => {
    setRegError(null);
    setRegResult(null);
    setRegName('');
    setRegRedirect('http://localhost:3000/callback');
    setRegConfidential(false);
    setRegOpen(true);
  };

  const handleRegisterClient = async () => {
    const uris = regRedirect.split(/[\n,]+/).map((u) => u.trim()).filter(Boolean);
    if (!regName.trim()) {
      setRegError('Client name is required');
      return;
    }
    if (!uris.length) {
      setRegError('At least one redirect URI is required');
      return;
    }
    setRegLoading(true);
    setRegError(null);
    try {
      const headers: Record<string, string> = { 'Content-Type': 'application/json' };
      const csrf = getCsrfToken();
      if (csrf) headers['X-CSRF-Token'] = csrf;
      const res = await fetch('/oauth/register', {
        method: 'POST',
        credentials: 'include',
        headers,
        body: JSON.stringify({
          client_name: regName.trim(),
          redirect_uris: uris,
          scopes: regScopes,
          confidential: regConfidential,
        }),
      });
      const raw = await res.text();
      let data: { client_id?: string; client_secret?: string; error_description?: string; message?: string } = {};
      if (raw) {
        try { data = JSON.parse(raw) as typeof data; } catch { data = {}; }
      }
      if (!res.ok) {
        throw new Error(data?.error_description || data?.message || 'Failed to register OAuth client');
      }
      if (!data.client_id) {
        throw new Error('Server returned an invalid OAuth client response');
      }
      setRegResult({ client_id: data.client_id, client_secret: data.client_secret });
      success(`OAuth client "${regName.trim()}" registered`);
      void fetchAll();
    } catch (err) {
      setRegError(err instanceof Error ? err.message : 'Failed to register OAuth client');
    } finally {
      setRegLoading(false);
    }
  };

  if (error && !loading) {
    return (
      <div className={`ad-page ${styles.page}`}>
        <AdminHeader
          title="MCP connections"
          description="OAuth 2.1 clients, issued tokens, and live tool observability for your workspace MCP server."
        />
        <AdminError message={error} onRetry={fetchAll} />
      </div>
    );
  }

  return (
    <div className={`ad-page ${styles.page}`}>
      <AdminHeader
        title="MCP connections"
        description="OAuth 2.1 clients, issued tokens, and live tool observability for your workspace MCP server."
        actions={
          <>
            <button type="button" className="ad-button" onClick={openRegisterClient}>
              <Plus size={14} /> Register client
            </button>
            <button
              type="button"
              className="ad-button ad-button-primary"
              onClick={openGenerateKey}
              disabled={!hasEnabledAgent}
            >
              <Key size={14} /> Generate API key
            </button>
            <Link className="ad-button" to="/agents?tab=agents"><Bot size={14} /> Agents</Link>
            <button
              type="button"
              className="ad-button"
              onClick={fetchAll}
              disabled={loading}
              aria-label="Refresh"
            >
              <RefreshCw size={14} className={loading ? 'loading-spinner' : ''} />
              Refresh
            </button>
          </>
        }
      />

      {/* Endpoint & Quick-Connect Bar */}
      <section className={styles.endpointCard} aria-label="MCP connection details">
        <div className={styles.endpointMain}>
          <span className={styles.eyebrow}>
            <span className={styles.statusDot} />
            MCP server endpoint
          </span>
          <div className={styles.endpointPill}>
            <code title={mcpUrl}>{mcpUrl}</code>
            <button
              type="button"
              className={styles.copyBtn}
              onClick={() => void copyToClipboard(mcpUrl, 'MCP URL copied')}
              aria-label="Copy MCP server URL"
            >
              <Copy size={12} /> Copy
            </button>
            <button
              type="button"
              className={styles.copyBtn}
              onClick={() => void copyToClipboard(mcpConfigSnippet, 'MCP client JSON copied')}
              aria-label="Copy MCP client JSON"
              title="Copy JSON config for Claude Desktop / Cursor"
            >
              <Code2 size={12} /> JSON
            </button>
          </div>
        </div>

        <dl className={styles.specs}>
          <div>
            <dt>Transport</dt>
            <dd>Stateless HTTP</dd>
            <small>JSON-RPC 2.0</small>
          </div>
          <div>
            <dt>Authentication</dt>
            <dd>Bearer token</dd>
            <small>OAuth JWT or crm_ key</small>
          </div>
          <div>
            <dt>Protocol</dt>
            <dd>2025-03-26</dd>
            <small>OAuth 2.1 + PKCE</small>
          </div>
        </dl>

        <div className={styles.endpointLinks}>
          <a href="/.well-known/oauth-protected-resource" target="_blank" rel="noopener noreferrer">
            Discovery metadata <ExternalLink size={12} />
          </a>
          <Link to="/agent-console">
            Agent console <ArrowUpRight size={12} />
          </Link>
        </div>
      </section>

      {/* 4-Column Full-Width KPI Strip */}
      <section className={styles.kpiGrid} aria-label="MCP connection summary" aria-busy={loading}>
        <div className={styles.kpiCard}>
          <div className={styles.kpiMeta}>
            <span className={styles.kpiLabel}>OAuth clients</span>
            <strong className={styles.kpiValue}>{loading ? '—' : clients.length}</strong>
          </div>
          <span className={`${styles.kpiIcon} ${styles.kpiIconPurple}`}><Network size={16} /></span>
        </div>
        <div className={styles.kpiCard}>
          <div className={styles.kpiMeta}>
            <span className={styles.kpiLabel}>Active tokens</span>
            <strong className={styles.kpiValue}>{loading ? '—' : activeTokenCount}</strong>
          </div>
          <span className={`${styles.kpiIcon} ${styles.kpiIconGreen}`}><ShieldCheck size={16} /></span>
        </div>
        <div className={styles.kpiCard}>
          <div className={styles.kpiMeta}>
            <span className={styles.kpiLabel}>Tool calls ({sinceHours}h)</span>
            <strong className={styles.kpiValue}>{loading ? '—' : totalCalls.toLocaleString()}</strong>
          </div>
          <span className={`${styles.kpiIcon} ${styles.kpiIconStone}`}><Activity size={16} /></span>
        </div>
        <div className={styles.kpiCard}>
          <div className={styles.kpiMeta}>
            <span className={styles.kpiLabel}>Tool errors</span>
            <strong className={`${styles.kpiValue} ${totalErrors ? styles.kpiValueWarn : ''}`}>
              {loading ? '—' : totalErrors.toLocaleString()}
            </strong>
          </div>
          <span className={`${styles.kpiIcon} ${styles.kpiIconOrange}`}><AlertCircle size={16} /></span>
        </div>
      </section>

      {/* Tabs */}
      <div className={styles.tabsRow}>
        <div
          className={styles.tabs}
          role="tablist"
          aria-orientation="horizontal"
          aria-label="MCP sections"
          onKeyDown={(e) => {
            const order: McpTab[] = ['clients', 'tokens', 'activity'];
            const idx = order.indexOf(activeTab);
            let next: McpTab | undefined;
            if (e.key === 'ArrowRight') next = order[(idx + 1) % order.length];
            else if (e.key === 'ArrowLeft') next = order[(idx - 1 + order.length) % order.length];
            else if (e.key === 'Home') next = order[0];
            else if (e.key === 'End') next = order[order.length - 1];
            if (!next) return;
            e.preventDefault();
            setActiveTab(next);
            document.getElementById(`mcp-tab-${next}`)?.focus();
          }}
        >
          <button
            id="mcp-tab-clients"
            type="button"
            role="tab"
            tabIndex={activeTab === 'clients' ? 0 : -1}
            aria-controls="mcp-panel-clients"
            aria-selected={activeTab === 'clients'}
            className={`${styles.tabBtn} ${activeTab === 'clients' ? styles.isActive : ''}`}
            onClick={() => setActiveTab('clients')}
          >
            OAuth clients <span className={styles.tabCount}>{clients.length}</span>
          </button>
          <button
            id="mcp-tab-tokens"
            type="button"
            role="tab"
            tabIndex={activeTab === 'tokens' ? 0 : -1}
            aria-controls="mcp-panel-tokens"
            aria-selected={activeTab === 'tokens'}
            className={`${styles.tabBtn} ${activeTab === 'tokens' ? styles.isActive : ''}`}
            onClick={() => setActiveTab('tokens')}
          >
            Access tokens <span className={styles.tabCount}>{tokens.length}</span>
          </button>
          <button
            id="mcp-tab-activity"
            type="button"
            role="tab"
            tabIndex={activeTab === 'activity' ? 0 : -1}
            aria-controls="mcp-panel-activity"
            aria-selected={activeTab === 'activity'}
            className={`${styles.tabBtn} ${activeTab === 'activity' ? styles.isActive : ''}`}
            onClick={() => setActiveTab('activity')}
          >
            Tool activity <span className={styles.tabCount}>{calls.length}</span>
          </button>
        </div>

        {activeTab === 'activity' && (
          <select
            aria-label="Time window"
            value={sinceHours}
            onChange={(e) => setSinceHours(Number(e.target.value))}
            className={styles.filterSelect}
          >
            <option value={1}>Last 1 hour</option>
            <option value={6}>Last 6 hours</option>
            <option value={24}>Last 24 hours</option>
            <option value={168}>Last 7 days</option>
          </select>
        )}
      </div>

      {/* Tab 1: OAuth Clients */}
      {activeTab === 'clients' && (
        <section id="mcp-panel-clients" role="tabpanel" aria-labelledby="mcp-tab-clients" className={styles.panel}>
          <div className={styles.panelHead}>
            <div>
              <h2>Registered OAuth 2.1 clients</h2>
              <p>Applications authorized to request workspace-scoped MCP access tokens via PKCE.</p>
            </div>
            <button type="button" className="ad-button" onClick={openRegisterClient}>
              <Plus size={14} /> Register client
            </button>
          </div>
          {loading && !clients.length ? (
            <AdminLoading label="Loading OAuth clients…" />
          ) : clients.length === 0 ? (
            <div className={styles.emptyBox}>
              <span className={styles.emptyIcon}><Network size={20} /></span>
              <strong>No OAuth clients registered yet</strong>
              <p>Register an OAuth 2.1 client for external AI tools, or generate an API key directly for quick agent setup.</p>
              <div className={styles.emptyActions}>
                <button type="button" className="ad-button ad-button-primary" onClick={openRegisterClient}>
                  <Plus size={14} /> Register client
                </button>
                <button type="button" className="ad-button" onClick={openGenerateKey} disabled={!hasEnabledAgent}>
                  <Key size={14} /> Generate API key
                </button>
              </div>
            </div>
          ) : (
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th scope="col">Client ID</th>
                    <th scope="col">Name</th>
                    <th scope="col">Auth type</th>
                    <th scope="col">Scopes</th>
                    <th scope="col">Redirect URIs</th>
                    <th scope="col">Created</th>
                    <th scope="col">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {clients.map((c) => (
                    <tr key={c.id}>
                      <td>
                        <div className={styles.rowActions}>
                          <code className={styles.monoCode}>{c.client_id}</code>
                          <button
                            type="button"
                            className="ad-icon-button"
                            onClick={() => void copyToClipboard(c.client_id, 'Client ID copied')}
                            aria-label={`Copy client ID for ${c.name}`}
                            title="Copy client ID"
                          >
                            <Copy size={12} />
                          </button>
                        </div>
                      </td>
                      <td><strong>{c.name}</strong></td>
                      <td>
                        <Badge variant={c.token_endpoint_auth_method === 'none' ? 'info' : 'neutral'} size="sm">
                          {c.token_endpoint_auth_method === 'none' ? 'Public (PKCE)' : 'Confidential'}
                        </Badge>
                      </td>
                      <td>
                        <div className={styles.scopeList}>
                          {(c.scopes ?? []).map((s) => <span key={s} className={styles.scopeTag}>{s}</span>)}
                        </div>
                      </td>
                      <td>
                        <div className={styles.uris}>
                          {(c.redirect_uris ?? []).map((u) => <code key={u} className={styles.monoCode}>{u}</code>)}
                        </div>
                      </td>
                      <td>{formatTime(c.created_at)}</td>
                      <td>
                        <button
                          type="button"
                          className="ad-icon-button ad-danger"
                          onClick={() => setDeleteClient(c)}
                          aria-label={`Delete OAuth client ${c.name}`}
                          title="Delete OAuth client"
                          disabled={loading}
                        >
                          <Trash2 size={13} />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* Tab 2: Issued Access Tokens */}
      {activeTab === 'tokens' && (
        <section id="mcp-panel-tokens" role="tabpanel" aria-labelledby="mcp-tab-tokens" className={styles.panel}>
          <div className={styles.panelHead}>
            <div>
              <h2>Issued access tokens</h2>
              <p>Active, expired, and revoked OAuth tokens bound to this workspace.</p>
            </div>
          </div>
          {loading && !tokens.length ? (
            <AdminLoading label="Loading tokens…" />
          ) : tokens.length === 0 ? (
            <div className={styles.emptyBox}>
              <span className={styles.emptyIcon}><ShieldCheck size={20} /></span>
              <strong>No access tokens issued yet</strong>
              <p>Tokens appear here after an OAuth client completes the authorization code + PKCE flow.</p>
            </div>
          ) : (
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th scope="col">Token (prefix)</th>
                    <th scope="col">Client ID</th>
                    <th scope="col">User</th>
                    <th scope="col">Scopes</th>
                    <th scope="col">Status</th>
                    <th scope="col">Expires</th>
                    <th scope="col">Created</th>
                    <th scope="col">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {tokens.map((t) => {
                    const alive = isTokenAlive(t);
                    return (
                      <tr key={t.token_hash}>
                        <td><code className={styles.monoCode}>{t.token_hash}</code></td>
                        <td><code className={styles.monoCode}>{t.client_id}</code></td>
                        <td><code className={styles.monoCode}>{(t.user_id || '').slice(0, 12)}…</code></td>
                        <td>
                          <div className={styles.scopeList}>
                            {(t.scopes ?? []).map((s) => <span key={s} className={styles.scopeTag}>{s}</span>)}
                          </div>
                        </td>
                        <td>
                          {alive ? (
                            <Badge variant="success" size="sm" dot>Active</Badge>
                          ) : t.revoked_at ? (
                            <Badge variant="neutral" size="sm" dot>Revoked</Badge>
                          ) : (
                            <Badge variant="warning" size="sm" dot>Expired</Badge>
                          )}
                        </td>
                        <td>{formatTime(t.expires_at)}</td>
                        <td>{formatTime(t.created_at)}</td>
                        <td>
                          <div className={styles.rowActions}>
                            {alive && (
                              <button
                                type="button"
                                className="ad-icon-button ad-danger"
                                onClick={() => setDeleteTokenAction({ hash: t.token_hash, hard: false })}
                                aria-label={`Revoke token ${t.token_hash}`}
                                title="Revoke token"
                                disabled={loading}
                              >
                                <X size={13} />
                              </button>
                            )}
                            <button
                              type="button"
                              className="ad-icon-button ad-danger"
                              onClick={() => setDeleteTokenAction({ hash: t.token_hash, hard: true })}
                              aria-label={`Delete token ${t.token_hash}`}
                              title="Delete token"
                              disabled={loading}
                            >
                              <Trash2 size={13} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* Tab 3: Tool Activity */}
      {activeTab === 'activity' && (
        <div id="mcp-panel-activity" role="tabpanel" aria-labelledby="mcp-tab-activity" className={styles.activityStack}>
          <section className={styles.panel} aria-label="Per-tool statistics">
            <div className={styles.panelHead}>
              <div>
                <h2>Per-tool activity · last {sinceHours}h</h2>
                <p>Call volume, error rate, and latency breakdown per MCP tool.</p>
              </div>
            </div>
            {loading && !stats.length ? (
              <AdminLoading label="Loading tool stats…" />
            ) : stats.length === 0 ? (
              <div className={styles.emptyBox}>
                <span className={styles.emptyIcon}><History size={20} /></span>
                <strong>No tool calls recorded in this window</strong>
                <p>Use the Agent Console or a connected MCP client to invoke tools and inspect latency here.</p>
                <div className={styles.emptyActions}>
                  <Link className="ad-button" to="/agent-console">
                    Open Agent Console <ArrowRight size={13} />
                  </Link>
                </div>
              </div>
            ) : (
              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th scope="col">Tool</th>
                      <th scope="col">Calls</th>
                      <th scope="col">Errors</th>
                      <th scope="col">Error rate</th>
                      <th scope="col">Total time</th>
                      <th scope="col">Avg time</th>
                    </tr>
                  </thead>
                  <tbody>
                    {stats.map((s) => (
                      <tr key={s.tool}>
                        <td><code className={styles.monoCode}>{s.tool}</code></td>
                        <td>{s.calls.toLocaleString()}</td>
                        <td>{s.errors.toLocaleString()}</td>
                        <td>{s.calls > 0 ? `${((s.errors / s.calls) * 100).toFixed(1)}%` : '—'}</td>
                        <td>{formatDuration(s.total_duration_us)}</td>
                        <td>{formatDuration(s.avg_duration_us)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className={styles.panel} aria-label="Recent MCP tool calls">
            <div className={styles.panelHead}>
              <div>
                <h2>Recent tool calls</h2>
                <p>Newest individual MCP tool invocations with actor, latency, and error details.</p>
              </div>
            </div>
            {loading && !calls.length ? (
              <AdminLoading label="Loading recent calls…" />
            ) : calls.length === 0 ? (
              <div className={styles.emptyBox}>
                <span className={styles.emptyIcon}><Activity size={20} /></span>
                <strong>No recent tool calls</strong>
                <p>Individual requests appear here as soon as an agent invokes an MCP tool.</p>
              </div>
            ) : (
              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th scope="col">Time</th>
                      <th scope="col">Actor</th>
                      <th scope="col">Tool</th>
                      <th scope="col">Status</th>
                      <th scope="col">Duration</th>
                      <th scope="col">Error</th>
                      <th scope="col">IP</th>
                    </tr>
                  </thead>
                  <tbody>
                    {calls.map((c) => (
                      <tr key={c.id}>
                        <td>{formatTime(c.created_at)}</td>
                        <td><code className={styles.monoCode}>{c.actor_type}:{(c.actor_id || '').slice(0, 12)}…</code></td>
                        <td><code className={styles.monoCode}>{c.tool}</code></td>
                        <td>{statusBadge(c.status)}</td>
                        <td>{formatDuration(c.duration_us)}</td>
                        <td>
                          {c.error && (
                            <span className={styles.errorText} title={c.error}>
                              {c.error.length > 60 ? c.error.slice(0, 60) + '…' : c.error}
                            </span>
                          )}
                        </td>
                        <td><code className={styles.monoCode}>{c.ip_address || '—'}</code></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      )}

      {/* Drawer: Generate MCP API Key */}
      <CrmDialog
        isOpen={genOpen}
        onClose={() => { if (!genLoading) { setGenOpen(false); setGenKey(null); setGenError(null); } }}
        title="Generate MCP API key"
        variant="drawer"
        busy={genLoading}
      >
        <form
          className="hs-drawer-form"
          noValidate
          onSubmit={async (e) => {
            e.preventDefault();
            if (genKey || genLoading || !genAgent) return;
            setGenLoading(true);
            setGenError(null);
            try {
              const res = await api.apiKeys.createMCPKey(genAgent, genName);
              setGenKey(res.key);
              success('MCP API key created');
              void fetchAll();
            } catch (err: unknown) {
              setGenError(err instanceof Error ? err.message : 'Failed to generate key');
            } finally {
              setGenLoading(false);
            }
          }}
        >
          <div className="hs-drawer-body">
            {genKey ? (
              <div className={styles.secretReveal}>
                <p className="text-sm text-neutral-700 m-0">
                  Key created. Copy it now — stored encrypted and revealable in Agents &amp; API Keys when CRM_ENCRYPTION_KEY is configured.
                </p>
                <div className={styles.secretRow}>
                  <code>{genKey}</code>
                  <button
                    type="button"
                    className="hs-btn-create"
                    onClick={() => void copyToClipboard(genKey, 'API key copied')}
                  >
                    <Copy size={14} /> Copy
                  </button>
                </div>
              </div>
            ) : (
              <>
                <FormField label="Agent" required>
                  <Select value={genAgent} onChange={(e) => setGenAgent(e.target.value)}>
                    <option value="">Select an enabled agent</option>
                    {agents.filter((a) => a.enabled).map((a) => (
                      <option key={a.id} value={a.id}>{a.name} ({a.provider})</option>
                    ))}
                  </Select>
                </FormField>
                <FormField label="Key name">
                  <Input
                    value={genName}
                    onChange={(e) => setGenName(e.target.value)}
                    placeholder="MCP agent key"
                  />
                </FormField>
                {genError && <p role="alert" className="text-sm text-red-600 m-0">{genError}</p>}
              </>
            )}
          </div>
          <div className="hs-drawer-footer">
            {genKey ? (
              <button
                type="button"
                className="hs-btn-create"
                onClick={() => { setGenOpen(false); setGenKey(null); setGenError(null); }}
              >
                Done
              </button>
            ) : (
              <>
                <button
                  type="submit"
                  className="hs-btn-create"
                  disabled={genLoading || !genAgent}
                >
                  {genLoading ? 'Generating…' : 'Generate key'}
                </button>
                <button
                  type="button"
                  className="hs-btn-secondary"
                  onClick={() => { setGenOpen(false); setGenKey(null); setGenError(null); }}
                  disabled={genLoading}
                >
                  Cancel
                </button>
              </>
            )}
          </div>
        </form>
      </CrmDialog>

      {/* Drawer: Register OAuth 2.1 Client */}
      <CrmDialog
        isOpen={regOpen}
        onClose={() => { if (!regLoading) { setRegOpen(false); setRegResult(null); setRegError(null); } }}
        title="Register OAuth 2.1 client"
        variant="drawer"
        busy={regLoading}
      >
        <form className="hs-drawer-form" noValidate onSubmit={(e) => { e.preventDefault(); if (!regResult && !regLoading) void handleRegisterClient(); }}>
          <div className="hs-drawer-body">
            {regResult ? (
              <div className={styles.secretReveal}>
                <p className="text-sm text-neutral-700 m-0">
                  OAuth client registered. Copy the credentials below for your MCP client.
                </p>
                <FormField label="Client ID">
                  <div className={styles.secretRow}>
                    <code>{regResult.client_id}</code>
                    <button
                      type="button"
                      className="hs-btn-secondary"
                      onClick={() => void copyToClipboard(regResult.client_id, 'Client ID copied')}
                    >
                      <Copy size={13} /> Copy
                    </button>
                  </div>
                </FormField>
                {regResult.client_secret && (
                  <FormField label="Client secret (shown once)">
                    <div className={styles.secretRow}>
                      <code>{regResult.client_secret}</code>
                      <button
                        type="button"
                        className="hs-btn-create"
                        onClick={() => void copyToClipboard(regResult.client_secret!, 'Client secret copied')}
                      >
                        <Copy size={13} /> Copy
                      </button>
                    </div>
                  </FormField>
                )}
              </div>
            ) : (
              <>
                <FormField label="Client name" required>
                  <Input
                    value={regName}
                    onChange={(e) => setRegName(e.target.value)}
                    placeholder="e.g. Claude Desktop"
                  />
                </FormField>
                <FormField label="Redirect URIs (comma or newline separated)" required>
                  <Textarea
                    rows={3}
                    value={regRedirect}
                    onChange={(e) => setRegRedirect(e.target.value)}
                    placeholder="http://localhost:3000/callback"
                  />
                </FormField>
                <FormField label="Allowed scopes">
                  <div className={styles.scopePicker}>
                    {OAUTH_SCOPE_OPTIONS.map((scope) => {
                      const active = regScopes.includes(scope);
                      return (
                        <button
                          key={scope}
                          type="button"
                          aria-pressed={active}
                          className={`${styles.scopeChip} ${active ? styles.isSelected : ''}`}
                          onClick={() =>
                            setRegScopes((prev) =>
                              prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope],
                            )
                          }
                        >
                          {scope}
                        </button>
                      );
                    })}
                  </div>
                </FormField>
                <label className="flex items-center gap-2 text-sm text-neutral-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={regConfidential}
                    onChange={(e) => setRegConfidential(e.target.checked)}
                  />
                  Confidential client (issue client_secret)
                </label>
                {regError && <p role="alert" className="text-sm text-red-600 m-0">{regError}</p>}
              </>
            )}
          </div>
          <div className="hs-drawer-footer">
            {regResult ? (
              <button
                type="button"
                className="hs-btn-create"
                onClick={() => { setRegOpen(false); setRegResult(null); setRegError(null); }}
              >
                Done
              </button>
            ) : (
              <>
                <button
                  type="submit"
                  className="hs-btn-create"
                  disabled={regLoading}
                >
                  {regLoading ? 'Registering…' : 'Register client'}
                </button>
                <button
                  type="button"
                  className="hs-btn-secondary"
                  onClick={() => { setRegOpen(false); setRegResult(null); setRegError(null); }}
                  disabled={regLoading}
                >
                  Cancel
                </button>
              </>
            )}
          </div>
        </form>
      </CrmDialog>

      <ConfirmDialog
        isOpen={Boolean(deleteTokenAction)}
        onClose={() => { if (!revokeLoading) setDeleteTokenAction(null); }}
        onConfirm={async () => {
          if (!deleteTokenAction || revokeLoading) return;
          setRevokeLoading(true);
          try {
            const suffix = deleteTokenAction.hard ? '?action=delete' : '';
            await api.delete(`/mcp/tokens/${encodeURIComponent(deleteTokenAction.hash)}${suffix}`);
            success(deleteTokenAction.hard ? 'Access token deleted' : 'Access token revoked');
            setDeleteTokenAction(null);
            fetchAll();
          } catch (e: unknown) {
            toastError(e instanceof Error ? e.message : 'Failed to update token');
          } finally {
            setRevokeLoading(false);
          }
        }}
        title={deleteTokenAction?.hard ? 'Delete access token' : 'Revoke access token'}
        message={
          deleteTokenAction?.hard
            ? 'This will permanently delete this access token record from the workspace.'
            : 'This will immediately revoke the access token. The token can no longer be used to authenticate MCP requests. This action cannot be undone.'
        }
        confirmText={deleteTokenAction?.hard ? 'Delete' : 'Revoke'}
        variant="danger"
        loading={revokeLoading}
      />

      <ConfirmDialog
        isOpen={Boolean(deleteClient)}
        onClose={() => { if (!revokeLoading) setDeleteClient(null); }}
        onConfirm={async () => {
          if (!deleteClient || revokeLoading) return;
          setRevokeLoading(true);
          try {
            await api.delete(`/mcp/clients/${encodeURIComponent(deleteClient.id)}`);
            success(`OAuth client "${deleteClient.name}" deleted`);
            setDeleteClient(null);
            fetchAll();
          } catch (e: unknown) {
            toastError(e instanceof Error ? e.message : 'Failed to delete OAuth client');
          } finally {
            setRevokeLoading(false);
          }
        }}
        title="Delete OAuth client"
        message={`Delete OAuth client "${deleteClient?.name}"? Any issued access tokens for this client will also be removed.`}
        confirmText="Delete client"
        variant="danger"
        loading={revokeLoading}
      />
    </div>
  );
}
