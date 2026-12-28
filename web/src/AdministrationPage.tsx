import './AdminPro.css';
import { Link } from 'react-router-dom';
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  Bot,
  Clock3,
  Database,
  KeyRound,
  RefreshCw,
  ScrollText,
  Server,
  Settings2,
  ShieldCheck,
  Webhook,
} from 'lucide-react';
import { api } from './api';
import { adminSections } from './admin-navigation';
import { AdminEmpty, AdminError, AdminLoading, AdminStatus } from './AdminArea';
import { adminDate, bytes, healthState, loadHealth, uptime, useAdminData, type AdminPage, type AuditRecord, type RuntimeMetrics } from './admin-data';

type Counted = AdminPage<{ id: string }>;

export function AdministrationPage() {
  const health = useAdminData(loadHealth, 'admin-overview-health');
  const metrics = useAdminData(() => api.get<RuntimeMetrics>('/admin/metrics'), 'admin-overview-metrics');
  const agents = useAdminData(() => api.get<Counted>('/agents', { params: { limit: 1 } }), 'admin-overview-agents');
  const keys = useAdminData(() => api.get<Counted>('/api-keys', { params: { limit: 1 } }), 'admin-overview-keys');
  const webhooks = useAdminData(() => api.get<Counted>('/webhooks', { params: { limit: 1 } }), 'admin-overview-webhooks');
  const audit = useAdminData(() => api.get<AdminPage<AuditRecord>>('/admin/audit', { params: { limit: 5, sort: 'created_at', order: 'desc' } }), 'admin-overview-audit');

  const resources = [health, metrics, agents, keys, webhooks, audit];
  const loading = resources.some((resource) => resource.loading);
  const refresh = () => resources.forEach((resource) => resource.refresh());
  const state = healthState(health.data?.checks);

  const cards = [
    { label: 'Agents', value: agents.data?.total, note: 'Workspace automation access', href: '/agents?tab=agents', icon: Bot, error: agents.error },
    { label: 'API keys', value: keys.data?.total, note: 'Issued workspace credentials', href: '/agents', icon: KeyRound, error: keys.error },
    { label: 'Webhooks', value: webhooks.data?.total, note: 'Configured event connections', href: '/webhooks', icon: Webhook, error: webhooks.error },
  ];

  return (
    <div className="ap-page">
      <header className="ap-header">
        <div>
          <h1>Administration</h1>
          <p>Workspace access, service health, and runtime operations.</p>
        </div>
        <div className="ap-header-actions">
          <Link className="ap-btn" to="/settings">
            <Settings2 size={14} />
            Settings
          </Link>
          <button type="button" className="ap-btn ap-btn-primary" onClick={refresh} disabled={loading}>
            <RefreshCw size={14} className={loading ? 'loading-spinner' : ''} />
            Refresh
          </button>
        </div>
      </header>

      {resources.some((resource) => resource.error) && (
        <AdminError message="Some administration data could not be refreshed. Available data is kept below." onRetry={refresh} />
      )}

      <div className="ap-kpi-grid">
        <Link to="/system" className="ap-kpi-card">
          <div className="ap-kpi-top">
            <span>System status</span>
            <Activity size={15} />
          </div>
          <strong className="ap-kpi-value">
            {health.loading && !health.data ? 'Checking...' : state === 'healthy' ? 'Operational' : state === 'unknown' ? 'Unavailable' : 'Needs attention'}
          </strong>
          <span className="ap-kpi-foot">
            <i className={state === 'healthy' ? 'ap-dot-live' : 'ap-dot-warn'} />
            {health.data ? `${health.data.checks.length} service checks` : 'Waiting for health data'}
            <ArrowUpRight size={12} />
          </span>
        </Link>

        {cards.map((card) => (
          <Link key={card.label} to={card.href} className="ap-kpi-card">
            <div className="ap-kpi-top">
              <span>{card.label}</span>
              <card.icon size={15} />
            </div>
            <strong className="ap-kpi-value">
              {card.value === undefined ? '—' : card.value.toLocaleString()}
            </strong>
            <span className="ap-kpi-foot">
              {card.error ? 'Could not refresh count' : card.note}
              <ArrowUpRight size={12} />
            </span>
          </Link>
        ))}
      </div>

      <div className="ap-grid">
        <div className="ap-col">
          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Manage your workspace</h2>
                <p>Core controls organized by purpose.</p>
              </div>
            </div>
            <div className="ap-panel-body">
              <div className="ap-dest-grid">
                {adminSections.filter((section) => section.href !== '/admin').map((section) => (
                  <Link key={section.href} to={section.href} className="ap-dest-card">
                    <span className="ap-dest-icon"><section.icon size={17} /></span>
                    <div>
                      <h3>{section.title}</h3>
                      <p>{section.description}</p>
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
                <h2>Recent recorded changes</h2>
                <p>Latest audit events in this workspace</p>
              </div>
              <Link className="ap-panel-link" to="/audit">
                View audit log
                <ArrowUpRight size={13} />
              </Link>
            </div>
            {audit.loading && !audit.data ? (
              <div className="ap-panel-body"><AdminLoading /></div>
            ) : audit.error && !audit.data ? (
              <div className="ap-panel-body"><AdminError message={audit.error} onRetry={audit.refresh} /></div>
            ) : !audit.data?.items.length ? (
              <div className="ap-panel-body">
                <AdminEmpty icon={<ScrollText size={24} />} title="No recorded changes yet.">
                  Workspace activity will appear here as records are changed.
                </AdminEmpty>
              </div>
            ) : (
              <div className="ap-event-list">
                {audit.data.items.map((record) => (
                  <Link className="ap-event-row" key={record.id} to={`/audit?event=${encodeURIComponent(record.id)}`}>
                    <span className="ap-event-icon"><ScrollText size={14} /></span>
                    <div>
                      <strong>
                        <code>{record.action.toUpperCase()}</code>{' '}
                        {record.resource_type.replace(/_/g, ' ')}
                      </strong>
                      <p>
                        {record.actor_type === 'agent' ? 'Agent' : record.actor_type === 'system' ? 'System' : 'User'}{' '}
                        {record.actor_id ? <code>{record.actor_id.slice(0, 12)}...</code> : <span>—</span>}
                      </p>
                    </div>
                    <time dateTime={record.created_at}>{adminDate(record.created_at)}</time>
                    <ArrowUpRight size={12} />
                  </Link>
                ))}
              </div>
            )}
          </section>
        </div>

        <div className="ap-col">
          <section className="ap-panel">
            <div className="ap-panel-head">
              <div><h2>Service health</h2></div>
              <Link className="ap-panel-link" to="/system">
                Details
                <ArrowUpRight size={13} />
              </Link>
            </div>
            {health.loading && !health.data ? (
              <div className="ap-panel-body"><AdminLoading /></div>
            ) : health.error && !health.data ? (
              <div className="ap-panel-body"><AdminError message={health.error} onRetry={health.refresh} /></div>
            ) : (
              <div className="ap-service-list">
                {health.data?.checks.map((check) => (
                  <div className="ap-service-row" key={check.id || check.name}>
                    <span className="ap-service-icon">
                      {check.name === 'database' ? <Database size={15} /> : <Server size={15} />}
                    </span>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <strong>{check.name === 'jobs' ? 'Background jobs' : check.name === 'database' ? 'Database' : check.name}</strong>
                      <small>{check.message}</small>
                    </div>
                    <AdminStatus status={check.status} />
                  </div>
                ))}
              </div>
            )}
            <div className="ap-panel-foot">
              {health.updatedAt ? `Checked ${health.updatedAt.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}` : 'Health check pending'}
            </div>
          </section>

          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Runtime snapshot</h2>
                <p>Current application process</p>
              </div>
            </div>
            <dl className="ap-kv-list">
              <div>
                <dt><Clock3 size={13} />Uptime</dt>
                <dd>{uptime(metrics.data?.uptime_seconds)}</dd>
              </div>
              <div>
                <dt>Heap allocated</dt>
                <dd>{bytes(metrics.data?.memory_usage)}</dd>
              </div>
              <div>
                <dt>Database connections</dt>
                <dd>{metrics.data?.db_connections ?? '—'}</dd>
              </div>
              <div>
                <dt>Goroutines</dt>
                <dd>{metrics.data?.goroutines ?? '—'}</dd>
              </div>
            </dl>
            {metrics.error && <div className="ap-panel-body"><AdminError message={metrics.error} onRetry={metrics.refresh} /></div>}
          </section>

          <div className="ap-callout">
            <ShieldCheck size={18} />
            <h3>Keep access intentional.</h3>
            <p>Review agent scopes and API keys as your workspace evolves.</p>
            <Link className="ap-panel-link" to="/agents">
              Review access
              <ArrowUpRight size={13} />
            </Link>
          </div>
        </div>
      </div>

      <footer className="ap-footer">
        <span className="flex items-center gap-1.5"><ShieldCheck size={13} />Administration for your current workspace</span>
        <Link to="/agent-console">Open Agent Console<ArrowRight size={12} /></Link>
      </footer>
    </div>
  );
}
