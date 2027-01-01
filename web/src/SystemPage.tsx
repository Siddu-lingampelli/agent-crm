import './AdminPro.css';
import './Crm.css';
import { useEffect, useState } from 'react';
import { Activity, Clock3, Database, Layers, MemoryStick, RefreshCw, Server, ShieldCheck } from 'lucide-react';
import { api } from './api';
import { AdminEmpty, AdminError, AdminLoading, AdminStatus } from './AdminArea';
import { adminDate, bytes, healthState, loadHealth, uptime, useAdminData, type ProcessMemory, type QueueStats, type RuntimeMetrics } from './admin-data';

export function ProcessMemoryPanel({ memory, loading }: { memory?: ProcessMemory | null; loading: boolean }) {
  return (
    <section className="ap-panel">
      <div className="ap-panel-head">
        <div>
          <h2>Application memory</h2>
          <p>RAM used by the CRM backend process, including runtime and native allocations</p>
        </div>
        {memory && <span className="hs-title-count">PID {memory.pid}</span>}
      </div>
      {loading && !memory ? (
        <div className="ap-panel-body"><AdminLoading label="Reading application memory" /></div>
      ) : !memory ? (
        <div className="ap-panel-body">
          <AdminEmpty icon={<MemoryStick size={24} />} title="Process RAM data is unavailable.">
            Refresh to try again. Go runtime memory is available below.
          </AdminEmpty>
        </div>
      ) : (
        <>
          <dl className="ap-kv-list">
            <div><dt>Current process RAM</dt><dd>{bytes(memory.resident_bytes)}</dd></div>
            <div><dt>Peak RAM</dt><dd>{bytes(memory.peak_resident_bytes)}</dd></div>
            <div><dt>Process ID</dt><dd>{memory.pid}</dd></div>
          </dl>
          <div className="ap-panel-foot">
            Sampled {adminDate(memory.sampled_at)}. Peak is measured since this process started.
          </div>
        </>
      )}
    </section>
  );
}

export function SystemPage() {
  const health = useAdminData(loadHealth, 'system-health');
  const metrics = useAdminData(() => api.get<RuntimeMetrics>('/admin/metrics'), 'system-metrics');
  const queues = useAdminData(() => api.get<{ queues: QueueStats[] }>('/admin/queues'), 'system-queues');
  const [autoRefresh, setAutoRefresh] = useState(true);
  const loading = health.loading || metrics.loading || queues.loading;
  const refreshHealth = health.refresh;
  const refreshMetrics = metrics.refresh;
  const refreshQueues = queues.refresh;
  const refresh = () => { refreshHealth(); refreshMetrics(); refreshQueues(); };

  const authError = [health.error, metrics.error, queues.error].some((e) => e && /unauthorized|forbidden|401|403|session has expired/i.test(e));

  useEffect(() => {
    if (!autoRefresh || authError) return;
    const timer = window.setInterval(() => {
      if (!document.hidden) {
        refreshHealth();
        refreshMetrics();
        refreshQueues();
      }
    }, 30000);
    return () => window.clearInterval(timer);
  }, [autoRefresh, authError, refreshHealth, refreshMetrics, refreshQueues]);

  const values = [
    { label: 'Application RAM', value: bytes(metrics.data?.process_memory?.resident_bytes), note: metrics.data?.process_memory ? 'CRM backend process' : 'Reading process memory', icon: MemoryStick },
    { label: 'Database connections', value: metrics.data?.db_connections ?? '—', note: `${metrics.data?.db_idle ?? '—'} idle connections`, icon: Database },
    { label: 'Goroutines', value: metrics.data?.goroutines ?? '—', note: 'Active runtime goroutines', icon: Layers },
    { label: 'Uptime', value: uptime(metrics.data?.uptime_seconds), note: 'Since process started', icon: Clock3 },
  ];

  const status = healthState(health.data?.checks);

  return (
    <div className="ap-page">
      <header className="ap-header">
        <div>
          <div className="flex items-center gap-3 flex-wrap">
            <h1>System health</h1>
            <AdminStatus status={status} />
          </div>
          <p>
            Monitor backend services, memory, database pool, and background job queues.
            {health.updatedAt ? ` Checked ${health.updatedAt.toLocaleTimeString()}.` : ''}
          </p>
        </div>
        <div className="ap-header-actions">
          <label className="flex items-center gap-2 text-xs font-semibold cursor-pointer px-3 py-1.5 rounded-full border bg-white" style={{ borderColor: 'var(--surface-border)' }}>
            <input type="checkbox" checked={autoRefresh} onChange={(event) => setAutoRefresh(event.target.checked)} style={{ accentColor: 'var(--color-orange)' }} />
            Auto-refresh · 30s
          </label>
          <button type="button" className="ap-btn ap-btn-primary" onClick={refresh} disabled={loading}>
            <RefreshCw size={14} className={loading ? 'loading-spinner' : ''} />
            Refresh
          </button>
        </div>
      </header>

      {[health, metrics, queues].filter((resource) => resource.error).map((resource, index) => (
        <AdminError key={index} message={resource.error} onRetry={resource.refresh} />
      ))}

      <div className="ap-kpi-grid">
        {values.map((value) => (
          <div className="ap-kpi-card" key={value.label}>
            <div className="ap-kpi-top">
              <span>{value.label}</span>
              <value.icon size={15} />
            </div>
            <strong className="ap-kpi-value">{value.value}</strong>
            <span className="ap-kpi-foot">{value.note}</span>
          </div>
        ))}
      </div>

      <ProcessMemoryPanel memory={metrics.data?.process_memory} loading={metrics.loading} />

      <div className="ap-grid">
        <section className="ap-panel">
          <div className="ap-panel-head">
            <div>
              <h2>Service checks</h2>
              <p>Availability reported by the application</p>
            </div>
            <ShieldCheck size={16} style={{ color: 'var(--color-purple)' }} />
          </div>
          {health.loading && !health.data ? (
            <div className="ap-panel-body"><AdminLoading /></div>
          ) : health.error && !health.data ? (
            <div className="ap-panel-body"><AdminError message={health.error} onRetry={health.refresh} /></div>
          ) : !health.data?.checks.length ? (
            <div className="ap-panel-body">
              <AdminEmpty icon={<ShieldCheck size={24} />} title="No service checks reported.">
                Refresh this page to re-check backend service status.
              </AdminEmpty>
            </div>
          ) : (
            <div className="ap-service-list">
              {health.data.checks.map((check) => (
                <div className="ap-service-row" key={check.id || check.name}>
                  <span className="ap-service-icon">
                    {check.name === 'database' ? <Database size={15} /> : <Server size={15} />}
                  </span>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <strong>{check.name === 'database' ? 'Database' : check.name === 'jobs' ? 'Background jobs' : check.name}</strong>
                    <small>{check.message}</small>
                    <small>{adminDate(check.timestamp)} · {check.latency_ms == null ? '—' : `${check.latency_ms.toFixed(2)} ms`}</small>
                  </div>
                  <AdminStatus status={check.status} />
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="ap-panel">
          <div className="ap-panel-head">
            <div>
              <h2>Runtime &amp; database</h2>
              <p>Measured process values</p>
            </div>
          </div>
          <dl className="ap-kv-list">
            <div><dt>Memory obtained by runtime</dt><dd>{bytes(metrics.data?.memory_total)}</dd></div>
            <div><dt>Heap allocated</dt><dd>{bytes(metrics.data?.memory_usage)}</dd></div>
            <div><dt>Open database connections</dt><dd>{metrics.data?.db_connections ?? '—'}</dd></div>
            <div><dt>Connections in use</dt><dd>{metrics.data ? Math.max(0, metrics.data.db_connections - metrics.data.db_idle) : '—'}</dd></div>
            <div><dt>Idle connections</dt><dd>{metrics.data?.db_idle ?? '—'}</dd></div>
          </dl>
        </section>
      </div>

      <section className="ap-panel">
        <div className="ap-panel-head">
          <div>
            <h2>Background jobs</h2>
            <p>Queue capacity, activity, and processing outcomes</p>
          </div>
          <Activity size={16} style={{ color: 'var(--color-orange)' }} />
        </div>
        {queues.loading && !queues.data ? (
          <div className="ap-panel-body"><AdminLoading /></div>
        ) : queues.error && !queues.data ? (
          <div className="ap-panel-body"><AdminError message={queues.error} onRetry={queues.refresh} /></div>
        ) : !queues.data?.queues.length ? (
          <div className="ap-panel-body">
            <AdminEmpty icon={<Activity size={24} />} title="No queue data available.">
              Refresh this page to check for background job information.
            </AdminEmpty>
          </div>
        ) : (
          <div className="hs-table-wrap" style={{ border: 0, borderRadius: 0 }}>
            <table className="hs-table">
              <thead>
                <tr>
                  <th scope="col">Queue</th>
                  <th scope="col">Status</th>
                  <th scope="col" className="hs-col-num">Workers</th>
                  <th scope="col" className="hs-col-num">Pending</th>
                  <th scope="col" className="hs-col-num">Processing</th>
                  <th scope="col" className="hs-col-num">Completed</th>
                  <th scope="col" className="hs-col-num">Failed</th>
                  <th scope="col" className="hs-col-num">Throughput / min</th>
                </tr>
              </thead>
              <tbody>
                {queues.data.queues.map((queue) => (
                  <tr key={queue.name}>
                    <td>
                      <div className="hs-name-stack">
                        <strong className="text-sm">{queue.name}</strong>
                        <span className="hs-subline">Capacity: {queue.queue_size}</span>
                      </div>
                    </td>
                    <td><AdminStatus status={queue.closed ? 'down' : 'healthy'} /></td>
                    <td className="hs-col-num">{queue.workers}</td>
                    <td className="hs-col-num">{queue.pending}</td>
                    <td className="hs-col-num">{queue.processing}</td>
                    <td className="hs-col-num">{queue.completed}</td>
                    <td className="hs-col-num">
                      <span className={queue.failed > 0 ? 'text-red-600 font-semibold' : 'hs-muted'}>{queue.failed}</span>
                    </td>
                    <td className="hs-col-num">
                      {typeof queue.throughput_per_min === 'number' ? queue.throughput_per_min.toFixed(1) : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
