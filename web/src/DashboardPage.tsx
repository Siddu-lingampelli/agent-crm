import { useRef, useState, type ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  ArrowUpRight,
  CalendarDays,
  CheckCheck,
  Circle,
  CircleAlert,
  Clock3,
  Copy,
  ExternalLink,
  Info,
  Loader2,
  MapPin,
  Plus,
  RefreshCw,
  ScrollText,
  Settings,
  Share2,
  Video,
  X,
} from 'lucide-react';
import { api, type CalendarEvent, type PipelineChoice, type Task } from './api';
import { useAdminData, type AdminPage, type AuditRecord } from './admin-data';
import { AutomationDialog } from './AutomationUI';
import { actorLabel, resourceLabel, shortID } from './audit-data';
import { addDays, dayStart, eventTime, parseDay, safeHttpURL } from './communications-data';
import { money, shortDate } from './dashboard-data';
import { useWorkToday } from './work-data';
import {
  dashboardDealParams,
  dashboardTaskParams,
  relativeAuditTime,
  revenueMonths,
  stagesInCurrency,
  type DashboardDealView,
  type DashboardTaskView,
} from './dashboard-overview';
import styles from './Dashboard.module.css';

type Resource<T> = ReturnType<typeof useAdminData<T>>;

function ViewLink({ to, children = 'View all' }: { to: string; children?: ReactNode }) {
  return (
    <Link className={styles.textLink} to={to}>
      {children}
      <ArrowUpRight size={13} />
    </Link>
  );
}

function Empty({ title, note, action }: { title: string; note: string; action?: ReactNode }) {
  return (
    <div className={styles.empty}>
      <strong>{title}</strong>
      <span>{note}</span>
      {action}
    </div>
  );
}

function LoadingSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <div className={styles.skeletonStack} role="status" aria-label="Loading workspace data">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={styles.skeletonRow} />
      ))}
    </div>
  );
}

function ErrorMessage({ message, retry, stale = false }: { message: string; retry: () => void; stale?: boolean }) {
  return (
    <div className={styles.panelError} role="alert">
      <CircleAlert size={15} />
      <div>
        {message}
        {stale && <small className="block">Showing last loaded data.</small>}
      </div>
      <button type="button" onClick={retry}>Retry</button>
    </div>
  );
}

function ResourceContent<T>({
  resource,
  rows = 4,
  children,
}: {
  resource: Resource<T>;
  rows?: number;
  children: (data: T) => ReactNode;
}) {
  return (
    <>
      {resource.error && <ErrorMessage message={resource.error} retry={resource.refresh} stale={!!resource.data} />}
      <div aria-busy={resource.loading}>
        {resource.data ? children(resource.data) : resource.loading ? <LoadingSkeleton rows={rows} /> : null}
      </div>
    </>
  );
}

export function DashboardPage() {
  const today = useWorkToday();
  const [params, setParams] = useSearchParams();
  const taskParam = params.get('tasks');
  const taskView: DashboardTaskView =
    taskParam === 'overdue' || taskParam === 'upcoming' || taskParam === 'unscheduled' ? taskParam : 'today';
  const dealParam = params.get('deals');
  const dealView: DashboardDealView =
    dealParam === 'past_due' || dealParam === 'inactive' || dealParam === 'recent' ? dealParam : 'closing';
  const [now, setNow] = useState(() => new Date());

  const metrics = useAdminData(() => api.dashboard.getMetrics(today), `dashboard-metrics:${today}`);
  const tasks = useAdminData(() => api.tasks.list(dashboardTaskParams(taskView, today)), `dashboard-tasks:${today}:${taskView}`);
  const deals = useAdminData(
    () => api.deals.list(dashboardDealParams(dealView, today, now)),
    `dashboard-deals:${today}:${dealView}:${now.toISOString().slice(0, 10)}`,
  );
  const pipelines = useAdminData(() => api.get<{ items: PipelineChoice[] }>('/pipelines'), 'dashboard-pipelines');
  const leads = useAdminData(() => api.leads.list({ status: 'new', sort: 'created_at', order: 'desc', limit: 5 }), 'dashboard-leads');
  const agenda = useAdminData(
    () =>
      api.calendar.list({
        status: 'confirmed',
        range_start: dayStart(parseDay(today)).toISOString(),
        range_end: addDays(parseDay(today), 1).toISOString(),
        sort: 'start_time',
        order: 'asc',
        limit: 5,
      }),
    `dashboard-agenda:${today}`,
  );
  const history = useAdminData(
    () => api.get<AdminPage<AuditRecord>>('/admin/audit', { params: { limit: 5, sort: 'created_at', order: 'desc' } }),
    'dashboard-history',
  );

  const [pending, setPending] = useState<Set<string>>(() => new Set());
  const pendingRef = useRef(new Set<string>());
  const [taskError, setTaskError] = useState('');
  const [notice, setNotice] = useState('');
  const [event, setEvent] = useState<CalendarEvent | null>(null);

  const m = metrics.data;
  const insights = m?.insights;
  const returnedCurrencies = insights?.currencies.map((item) => item.currency) ?? [];
  const currencies = Array.from(new Set([...returnedCurrencies, 'USD', 'INR', 'EUR', 'GBP']));
  const defaultCurrency = returnedCurrencies[0] ?? 'USD';
  const requestedCurrency = params.get('currency') ?? '';
  const currency = currencies.includes(requestedCurrency) ? requestedCurrency : defaultCurrency;
  const financial = insights?.currencies.find((item) => item.currency === currency);
  const stages = stagesInCurrency(insights?.stages ?? [], currency);
  const months = revenueMonths(insights, currency, today);
  const maxRevenue = Math.max(...months.map((item) => item.value), 1);
  const maxStageCount = Math.max(...stages.map((stage) => stage.count), 1);
  const openStages = stages.filter((stage) => stage.category === 'open');
  const stageOpen = openStages.reduce((sum, stage) => sum + stage.count, 0);
  const openPipelineValue = openStages.reduce((sum, stage) => sum + stage.value, 0);
  const closed = (financial?.won_deals ?? 0) + (financial?.lost_deals ?? 0);
  const winRate = closed ? (financial!.won_deals / closed) * 100 : null;
  const wonThisMonth = financial?.won_this_month ?? 0;
  const wonLastMonth = financial?.won_last_month ?? 0;
  const monthDelta = wonLastMonth > 0 ? Math.round(((wonThisMonth - wonLastMonth) / wonLastMonth) * 100) : null;

  const resources = [metrics, tasks, deals, pipelines, leads, agenda, history];
  const refreshing = resources.some((resource) => resource.loading);

  function update(key: string, value: string) {
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        if (value) next.set(key, value);
        else next.delete(key);
        return next;
      },
      { replace: true },
    );
  }

  function refresh() {
    setNow(new Date());
    for (const resource of resources) resource.refresh();
  }

  async function copyShareLink() {
    if (!navigator.clipboard?.writeText) {
      setNotice('Clipboard is unavailable in this browser.');
      return;
    }
    try {
      await navigator.clipboard.writeText(window.location.href);
      setNotice('Dashboard link copied to clipboard.');
    } catch {
      setNotice('Could not copy dashboard link.');
    }
  }

  async function complete(task: Task) {
    if (pendingRef.current.has(task.id)) return;
    pendingRef.current.add(task.id);
    setPending(new Set(pendingRef.current));
    setTaskError('');
    try {
      await api.tasks.complete(task.id);
      setNotice(`Completed: ${task.title}`);
      tasks.refresh();
      metrics.refresh();
      history.refresh();
    } catch (error) {
      setTaskError(error instanceof Error ? error.message : 'Could not complete this task.');
    } finally {
      pendingRef.current.delete(task.id);
      setPending(new Set(pendingRef.current));
    }
  }

  const totalDirectory = (insights?.companies ?? 0) + (insights?.contacts ?? 0) + (insights?.total_leads ?? 0);

  return (
    <div className={styles.dashboard}>
      <header className={styles.hubHeader}>
        <div className={styles.hubTitleGroup}>
          <h1 className={styles.hubTitle}>CRM Data Overview</h1>
          <span className={styles.hubRefreshed}>
            {refreshing ? 'Refreshing...' : `Refreshed ${now.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`}
          </span>
          <button
            type="button"
            className={styles.hubIconBtn}
            onClick={refresh}
            disabled={refreshing}
            title="Refresh dashboard"
            aria-label="Refresh dashboard"
          >
            <RefreshCw size={14} className={refreshing ? styles.spinning : ''} />
          </button>
        </div>

        <div className={styles.hubHeaderActions}>
          <div className={styles.hubSplitBtn}>
            <button type="button" onClick={copyShareLink}>
              <Share2 size={13} />
              Share
            </button>
            <button type="button" onClick={copyShareLink} title="Copy dashboard link" aria-label="Copy link">
              <Copy size={13} />
            </button>
          </div>
          <Link className={styles.secondaryButton} to="/tasks?create=1">
            <Plus size={14} />
            Add task
          </Link>
          <Link className={styles.primaryButton} to="/deals?create=1">
            <Plus size={14} />
            Add deal
          </Link>
          <Link className={styles.hubIconBtn} to="/settings" title="Settings" aria-label="Workspace settings">
            <Settings size={15} />
          </Link>
        </div>
      </header>

      <div className={styles.hubFilterBar}>
        <div className={styles.hubFilterLeft}>
          <span className={styles.hubFilterLabel}>Quick filters</span>
          <label>
            <span className="sr-only">Currency</span>
            <select
              className={styles.hubFilterSelect}
              aria-label="Currency"
              value={currency}
              onChange={(e) => update('currency', e.target.value)}
            >
              {(currencies.length ? currencies : ['USD']).map((value) => (
                <option key={value} value={value}>Currency: {value}</option>
              ))}
            </select>
          </label>
          <label>
            <span className="sr-only">Tasks scope</span>
            <select
              className={styles.hubFilterSelect}
              aria-label="Tasks scope"
              value={taskView}
              onChange={(e) => update('tasks', e.target.value === 'today' ? '' : e.target.value)}
            >
              <option value="today">Tasks: Due today</option>
              <option value="overdue">Tasks: Overdue</option>
              <option value="upcoming">Tasks: Upcoming</option>
              <option value="unscheduled">Tasks: Unscheduled</option>
            </select>
          </label>
          <label>
            <span className="sr-only">Deals scope</span>
            <select
              className={styles.hubFilterSelect}
              aria-label="Deals scope"
              value={dealView}
              onChange={(e) => update('deals', e.target.value === 'closing' ? '' : e.target.value)}
            >
              <option value="closing">Deals: Closing soon</option>
              <option value="past_due">Deals: Past due</option>
              <option value="inactive">Deals: Inactive</option>
              <option value="recent">Deals: Recently updated</option>
            </select>
          </label>
        </div>

        <div className={styles.hubAttentionPills}>
          <button
            type="button"
            className={`${styles.hubAttentionPill}${(m?.tasks_overdue_count ?? 0) > 0 ? ` ${styles.isAlert}` : ''}`}
            onClick={() => update('tasks', 'overdue')}
          >
            <strong>{m?.tasks_overdue_count ?? 0}</strong> overdue tasks
          </button>
          <button
            type="button"
            className={`${styles.hubAttentionPill}${(m?.tasks_due_count ?? 0) > 0 ? ` ${styles.isAlert}` : ''}`}
            onClick={() => update('tasks', '')}
          >
            <strong>{m?.tasks_due_count ?? 0}</strong> tasks due today
          </button>
        </div>
      </div>

      {notice && (
        <div className={styles.notice} role="status">
          <CheckCheck size={15} />
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice('')} aria-label="Dismiss notice">
            <X size={15} />
          </button>
        </div>
      )}

      {metrics.error && <ErrorMessage message={metrics.error} retry={metrics.refresh} stale={!!m} />}

      {/* Row 1: Left 2 stacked KPI cards + Right wide Deals by Stage bar chart */}
      <div className={styles.hubGridTop}>
        <div className={styles.hubLeftStack}>
          <section className={styles.reportCard}>
            <div className={styles.reportHead}>
              <div>
                <div className={styles.reportTitleRow}>
                  <h2>CRM Records &amp; Leads</h2>
                  <Info size={13} />
                </div>
                <div className={styles.reportTags} style={{ marginTop: 6 }}>
                  <span className={styles.reportTag}>Workspace directory</span>
                  <span className={styles.reportTag}>
                    {insights?.total_leads
                      ? `${((insights.converted_leads / insights.total_leads) * 100).toFixed(0)}% converted`
                      : 'Active'}
                  </span>
                </div>
              </div>
              <ViewLink to="/leads">Leads</ViewLink>
            </div>
            <span className={styles.bigMetricLabel}>(Count) Total CRM records</span>
            <div className={styles.bigMetricValue}>
              <span>{m ? totalDirectory.toLocaleString() : '—'}</span>
            </div>
            <div className={styles.miniDirectory}>
              <Link to="/leads">
                <strong>{insights?.total_leads.toLocaleString() ?? '—'}</strong>
                <span>Leads</span>
              </Link>
              <Link to="/contacts">
                <strong>{insights?.contacts.toLocaleString() ?? '—'}</strong>
                <span>Contacts</span>
              </Link>
              <Link to="/companies">
                <strong>{insights?.companies.toLocaleString() ?? '—'}</strong>
                <span>Companies</span>
              </Link>
            </div>
          </section>

          <section className={styles.reportCard}>
            <div className={styles.reportHead}>
              <div>
                <div className={styles.reportTitleRow}>
                  <h2>Won Revenue ({currency})</h2>
                  <Info size={13} />
                </div>
                <div className={styles.reportTags} style={{ marginTop: 6 }}>
                  <span className={styles.reportTag}>This month</span>
                  <span className={styles.reportTag}>Compared to | Last month</span>
                </div>
              </div>
              <ViewLink to="/deals">Deals</ViewLink>
            </div>
            <span className={styles.bigMetricLabel}>Closed-won revenue</span>
            <div className={styles.bigMetricValue}>
              <span>{m ? money(wonThisMonth, currency) : '—'}</span>
              {monthDelta !== null && (
                <span className={`${styles.deltaPill} ${monthDelta >= 0 ? styles.isPositive : ''}`}>
                  {monthDelta >= 0 ? `+${monthDelta}%` : `${monthDelta}%`}
                </span>
              )}
            </div>
            <span className={styles.rowMeta}>
              {winRate !== null ? `${winRate.toFixed(1)}% win rate · ` : ''}
              Open pipeline: {m ? money(openPipelineValue, currency) : '—'} ({stageOpen} deals)
            </span>
          </section>
        </div>

        <section className={styles.reportCard} id="dashboard-pipeline">
          <div className={styles.reportHead}>
            <div>
              <div className={styles.reportTitleRow}>
                <h2>Deals by Stage</h2>
                <Info size={13} />
              </div>
              <div className={styles.reportTags} style={{ marginTop: 6 }}>
                <span className={styles.reportTag}>Default pipeline</span>
                <span className={styles.reportTag}>{stages.reduce((s, x) => s + x.count, 0)} total deals</span>
              </div>
            </div>
            <ViewLink to="/deals">Open deals</ViewLink>
          </div>

          <div className={styles.barLegend}>
            <span className={styles.barLegendItem}>
              <i className={styles.barLegendDot} />
              Open stages
            </span>
            <span className={styles.barLegendItem}>
              <i className={`${styles.barLegendDot} ${styles.isPurple}`} />
              Won
            </span>
          </div>

          {!stages.length ? (
            <Empty title="No pipeline stages yet" note="Create deals to see your stage distribution chart." />
          ) : (
            <div className={styles.barChartWrap}>
              <div className={styles.barPlot}>
                {stages.map((stage) => {
                  const pct = Math.max(4, Math.round((stage.count / maxStageCount) * 100));
                  return (
                    <Link
                      key={stage.id}
                      to={`/deals?stage_id=${encodeURIComponent(stage.id)}`}
                      className={styles.barCol}
                      title={`${stage.name}: ${stage.count} deals (${money(stage.value, currency)})`}
                    >
                      <span className={styles.barCount}>{stage.count}</span>
                      <div
                        className={`${styles.barFill}${
                          stage.category === 'won' ? ` ${styles.isWon}` : stage.category === 'lost' ? ` ${styles.isLost}` : ''
                        }`}
                        style={{ height: `${stage.count === 0 ? 4 : pct}%` }}
                      />
                    </Link>
                  );
                })}
              </div>
              <div className={styles.barAxisLabels}>
                {stages.map((stage) => (
                  <span key={stage.id} className={styles.barAxisLabel} title={stage.name}>
                    {stage.name}
                  </span>
                ))}
              </div>
            </div>
          )}
        </section>
      </div>

      {/* Row 2: Revenue Over Time + Tasks */}
      <div className={styles.hubGridTwo}>
        <section className={styles.reportCard} id="dashboard-revenue">
          <div className={styles.reportHead}>
            <div>
              <div className={styles.reportTitleRow}>
                <h2>Revenue Closed Over Time</h2>
                <Info size={13} />
              </div>
              <div className={styles.reportTags} style={{ marginTop: 6 }}>
                <span className={styles.reportTag}>Last 6 months | Monthly</span>
              </div>
            </div>
            <ViewLink to="/deals?category=won">Won deals</ViewLink>
          </div>

          <div className={styles.barChartWrap}>
            <div className={styles.barPlot}>
              {months.map((item) => {
                const pct = Math.max(4, Math.round((item.value / maxRevenue) * 100));
                return (
                  <div key={item.key} className={styles.barCol} title={`${item.label}: ${money(item.value, currency)}`}>
                    <span className={styles.barCount}>{item.value > 0 ? money(item.value, currency) : '0'}</span>
                    <div
                      className={`${styles.barFill} ${styles.isWon}`}
                      style={{ height: `${item.value === 0 ? 4 : pct}%` }}
                    />
                  </div>
                );
              })}
            </div>
            <div className={styles.barAxisLabels}>
              {months.map((item) => (
                <span key={item.key} className={styles.barAxisLabel}>{item.label}</span>
              ))}
            </div>
          </div>
        </section>

        <section className={styles.reportCard} id="dashboard-tasks">
          <div className={styles.reportHead}>
            <div>
              <div className={styles.reportTitleRow}>
                <h2>Tasks &amp; Follow-ups</h2>
                <Info size={13} />
              </div>
            </div>
            <ViewLink to="/tasks">All tasks</ViewLink>
          </div>

          <div className={styles.cardTabs}>
            {(
              [
                ['today', 'Today'],
                ['overdue', 'Overdue'],
                ['upcoming', 'Upcoming'],
                ['unscheduled', 'Unscheduled'],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                className={`${styles.cardTab} ${taskView === key ? styles.isActive : ''}`}
                onClick={() => update('tasks', key === 'today' ? '' : key)}
              >
                {label}
              </button>
            ))}
          </div>

          {taskError && <ErrorMessage message={taskError} retry={() => setTaskError('')} />}

          <ResourceContent resource={tasks} rows={4}>
            {(data) =>
              !data.items.length ? (
                <Empty
                  title={`No ${taskView} tasks`}
                  note="Everything in this view is clear."
                  action={<Link className={styles.secondaryButton} to="/tasks?create=1">Add task</Link>}
                />
              ) : (
                <div className={styles.rowList}>
                  {data.items.slice(0, 5).map((task) => (
                    <div className={styles.rowItem} key={task.id}>
                      <div className="flex items-center gap-2.5 min-w-0">
                        <button
                          type="button"
                          className={styles.taskCheck}
                          disabled={pending.has(task.id)}
                          onClick={() => void complete(task)}
                          aria-label={`Complete ${task.title}`}
                        >
                          {pending.has(task.id) ? <Loader2 size={14} className={styles.spinning} /> : <Circle size={15} />}
                        </button>
                        <Link className={styles.rowItemLink} to={`/tasks?record=${encodeURIComponent(task.id)}`}>
                          {task.title}
                        </Link>
                      </div>
                      <span className={styles.rowMeta}>
                        {task.due_date ? shortDate(task.due_date) : 'No date'}
                      </span>
                    </div>
                  ))}
                </div>
              )
            }
          </ResourceContent>
        </section>
      </div>

      {/* Row 3: Active Deals + Today's Schedule & Recent Activity */}
      <div className={styles.hubGridTwo}>
        <section className={styles.reportCard} id="dashboard-deals">
          <div className={styles.reportHead}>
            <div>
              <div className={styles.reportTitleRow}>
                <h2>Active Deals</h2>
                <Info size={13} />
              </div>
            </div>
            <ViewLink to="/deals">All deals</ViewLink>
          </div>

          <div className={styles.cardTabs}>
            {(
              [
                ['closing', 'Closing soon'],
                ['past_due', 'Past due'],
                ['inactive', 'Inactive'],
                ['recent', 'Recent'],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                className={`${styles.cardTab} ${dealView === key ? styles.isActive : ''}`}
                onClick={() => update('deals', key === 'closing' ? '' : key)}
              >
                {label}
              </button>
            ))}
          </div>

          <ResourceContent resource={deals} rows={4}>
            {(data) =>
              !data.items.length ? (
                <Empty
                  title="No matching deals"
                  note="No deals match this filter right now."
                  action={<Link className={styles.secondaryButton} to="/deals?create=1">Create deal</Link>}
                />
              ) : (
                <div className={styles.rowList}>
                  {data.items.slice(0, 5).map((deal) => (
                    <div className={styles.rowItem} key={deal.id}>
                      <Link className={styles.rowItemLink} to={`/deals?record=${encodeURIComponent(deal.id)}`}>
                        {deal.name}
                      </Link>
                      <span className={styles.rowMeta}>
                        {money(deal.amount ?? 0, deal.currency)} · {deal.expected_close ? shortDate(deal.expected_close) : 'No close date'}
                      </span>
                    </div>
                  ))}
                </div>
              )
            }
          </ResourceContent>
        </section>

        <section className={styles.reportCard}>
          <div className={styles.reportHead}>
            <div>
              <div className={styles.reportTitleRow}>
                <h2>Today&apos;s Schedule &amp; Audit Feed</h2>
                <Info size={13} />
              </div>
            </div>
            <ViewLink to="/calendar">Calendar</ViewLink>
          </div>

          <ResourceContent resource={agenda} rows={3}>
            {(data) =>
              data.items.length > 0 ? (
                <div className={styles.rowList}>
                  {data.items.map((item) => (
                    <div className={styles.rowItem} key={item.id}>
                      <button
                        type="button"
                        className={styles.rowItemLink}
                        style={{ border: 0, background: 'transparent', padding: 0, textAlign: 'left', cursor: 'pointer' }}
                        onClick={() => setEvent(item)}
                      >
                        <CalendarDays size={13} style={{ display: 'inline', marginRight: 6, color: '#ff5a1f' }} />
                        {item.title}
                      </button>
                      <span className={styles.rowMeta}>{eventTime(item)}</span>
                    </div>
                  ))}
                </div>
              ) : null
            }
          </ResourceContent>

          <ResourceContent resource={history} rows={3}>
            {(data) =>
              !data.items.length && !(agenda.data?.items.length) ? (
                <Empty title="No schedule or activity yet" note="Events and CRM changes will appear here." />
              ) : (
                <div className={styles.rowList}>
                  {data.items.slice(0, 4).map((record) => (
                    <div className={styles.rowItem} key={record.id}>
                      <Link className={styles.rowItemLink} to={`/audit?event=${encodeURIComponent(record.id)}`}>
                        <ScrollText size={13} style={{ display: 'inline', marginRight: 6, color: '#4a38f5' }} />
                        {actorLabel(record.actor_type)} · {record.action} {resourceLabel(record.resource_type)} ({shortID(record.resource_id)})
                      </Link>
                      <span className={styles.rowMeta}>{relativeAuditTime(record.created_at)}</span>
                    </div>
                  ))}
                </div>
              )
            }
          </ResourceContent>
        </section>
      </div>

      {event && (
        <AutomationDialog
          title={event.title}
          description={shortDate(event.start_time)}
          onClose={() => setEvent(null)}
        >
          <div className="au-dialog-body">
            <dl className="au-detail-values">
              <div>
                <dt><Clock3 size={13} style={{ display: 'inline', marginRight: 4 }} />Starts</dt>
                <dd>{eventTime(event)}</dd>
              </div>
              {event.location && (
                <div>
                  <dt><MapPin size={13} style={{ display: 'inline', marginRight: 4 }} />Location</dt>
                  <dd>{event.location}</dd>
                </div>
              )}
              {event.description && (
                <div>
                  <dt>Notes</dt>
                  <dd>{event.description}</dd>
                </div>
              )}
            </dl>
            {event.meeting_url && safeHttpURL(event.meeting_url) && (
              <a
                className={styles.primaryButton}
                style={{ marginTop: 14 }}
                href={safeHttpURL(event.meeting_url)!}
                target="_blank"
                rel="noopener noreferrer"
              >
                <Video size={14} />
                Open meeting
                <ExternalLink size={12} />
              </a>
            )}
          </div>
          <div className="au-dialog-footer">
            <button type="button" className={styles.secondaryButton} onClick={() => setEvent(null)}>Close</button>
          </div>
        </AutomationDialog>
      )}
    </div>
  );
}
