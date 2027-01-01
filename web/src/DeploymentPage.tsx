import './AdminPro.css';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowUpRight,
  CheckCircle2,
  Circle,
  Copy,
  Download,
  FileText,
  GitBranch,
  History,
  Loader2,
  RefreshCw,
  Rocket,
  RotateCcw,
  Server,
  ShieldCheck,
  SkipForward,
  Sparkles,
  Terminal,
  XCircle,
} from 'lucide-react';
import { api, ApiError, safeHttpUrl } from './api';
import { AdminEmpty, AdminError, AdminLoading, AdminStatus } from './AdminArea';
import { adminDate, downloadText } from './admin-data';
import { ConfirmDialog } from './components';
import { ReleasesDialog, ReleaseNotesSections, type ChangelogEntry, type GitHubRelease, type ReleaseSnapshot } from './ReleasesDialog';
import { useToastActions } from './ToastContext';

interface StepState {
  key: string;
  label: string;
  status: 'pending' | 'running' | 'succeeded' | 'skipped' | 'failed' | 'rolled_back';
  message?: string;
  started_at?: string;
  finished_at?: string;
}

interface DeploymentRecord {
  id: string;
  status: 'running' | 'succeeded' | 'up_to_date' | 'failed';
  force?: boolean;
  from_sha?: string;
  to_sha?: string;
  from_version?: string;
  to_version?: string;
  started_at: string;
  finished_at?: string;
  duration_ms?: number;
  message?: string;
  failed_step?: string;
  rolled_back?: boolean;
  rollback_error?: string;
  caddy_status?: string;
  steps: StepState[];
}

interface LogLine {
  index: number;
  time: string;
  step: string;
  stream: string;
  text: string;
}

interface DeploymentStatus {
  configured: boolean;
  current_version?: string;
  current_git_sha?: string;
  current_build_id?: string;
  running_server_version?: string;
  running_server_git_sha?: string;
  running_server_build_id?: string;
  git_remote?: string;
  git_branch?: string;
  compose_files?: string[];
  compose_service?: string;
  health_url?: string;
  caddy_service?: string;
  current_sha?: string;
  latest_sha?: string;
  latest_version?: string;
  update_available?: boolean;
  commits_behind?: number;
  pending_commits?: string[];
  release_notes?: string;
  check_interval_seconds?: number;
  last_checked_at?: string;
  github_repo?: string;
  latest_release?: GitHubRelease | null;
  releases_last_checked_at?: string;
  releases_error?: string;
  changelog?: ChangelogEntry[];
  running?: boolean;
  active_deployment?: DeploymentRecord | null;
  history?: DeploymentRecord[];
  logs?: LogLine[];
  next_since?: number;
}

const DEFAULT_STEPS: StepState[] = [
  { key: 'preflight', label: 'Pre-flight safety check', status: 'pending' },
  { key: 'fetch', label: 'Fetch latest from Git', status: 'pending' },
  { key: 'pull', label: 'Pull latest changes', status: 'pending' },
  { key: 'build', label: 'Build updated container image', status: 'pending' },
  { key: 'restart', label: 'Restart application container', status: 'pending' },
  { key: 'verify', label: 'Verify health & reverse proxy', status: 'pending' },
];

function shortSha(sha?: string) {
  if (!sha) return '—';
  return sha.length > 7 ? sha.slice(0, 7) : sha;
}

function formatDuration(ms?: number) {
  if (typeof ms !== 'number' || !Number.isFinite(ms) || ms < 0) return '—';
  if (ms < 1000) return `${ms} ms`;
  const totalSeconds = Math.round(ms / 1000);
  if (totalSeconds < 60) return `${totalSeconds}s`;
  const minutes = Math.floor(totalSeconds / 60);
  return `${minutes}m ${totalSeconds % 60}s`;
}

function statusPillValue(status?: DeploymentStatus | null, error?: string | null): { status: string; label: string } {
  if (!status) return error ? { status: 'down', label: 'Unreachable' } : { status: 'unknown', label: 'Loading' };
  if (!status.configured) return { status: 'degraded', label: 'Not configured' };
  if (status.running) return { status: 'degraded', label: 'Updating' };
  if (status.active_deployment?.status === 'failed') return { status: 'down', label: 'Last update failed' };
  if (status.update_available) return { status: 'degraded', label: 'Update available' };
  if (status.current_sha) return { status: 'healthy', label: 'Up to date' };
  return { status: 'healthy', label: 'Ready' };
}

function recordStatusBadge(status: DeploymentRecord['status']): { status: string; label: string } {
  switch (status) {
    case 'succeeded':
      return { status: 'healthy', label: 'Succeeded' };
    case 'up_to_date':
      return { status: 'healthy', label: 'Up to date' };
    case 'running':
      return { status: 'degraded', label: 'Running' };
    case 'failed':
      return { status: 'down', label: 'Failed' };
  }
}

function StepIcon({ status }: { status: StepState['status'] }) {
  switch (status) {
    case 'running':
      return <Loader2 size={16} className="loading-spinner" style={{ color: 'var(--color-orange)' }} aria-hidden="true" />;
    case 'succeeded':
      return <CheckCircle2 size={16} style={{ color: 'var(--color-success)' }} aria-hidden="true" />;
    case 'failed':
      return <XCircle size={16} style={{ color: 'var(--color-error)' }} aria-hidden="true" />;
    case 'rolled_back':
      return <RotateCcw size={16} style={{ color: 'var(--color-warning)' }} aria-hidden="true" />;
    case 'skipped':
      return <SkipForward size={16} style={{ color: 'var(--text-tertiary)' }} aria-hidden="true" />;
    default:
      return <Circle size={16} style={{ color: 'var(--surface-border-strong)' }} aria-hidden="true" />;
  }
}

export function DeploymentPage() {
  const { success: toastSuccess, error: toastError, info: toastInfo } = useToastActions();
  const [status, setStatus] = useState<DeploymentStatus | null>(null);
  const [logs, setLogs] = useState<LogLine[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [reconnecting, setReconnecting] = useState(false);
  const [checking, setChecking] = useState(false);
  const [starting, setStarting] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const [releasesOpen, setReleasesOpen] = useState(false);
  const [releaseSnapshot, setReleaseSnapshot] = useState<ReleaseSnapshot | null>(null);

  const nextSinceRef = useRef(0);
  const logBoxRef = useRef<HTMLDivElement>(null);
  const prevRunningRef = useRef(false);
  const lastFinishedIdRef = useRef<string | null>(null);
  const pollSeqRef = useRef(0);
  const reconnectErrorsRef = useRef(0);
  const mountedRef = useRef(true);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      abortRef.current?.abort();
    };
  }, []);

  const loadStatus = useCallback(async (incremental: boolean) => {
    const seq = ++pollSeqRef.current;
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    const since = incremental ? nextSinceRef.current : 0;
    try {
      const data = await api.get<DeploymentStatus>('/admin/deployment/status', { params: { since }, signal: controller.signal });
      if (!mountedRef.current || seq !== pollSeqRef.current) return;
      reconnectErrorsRef.current = 0;
      setStatus(data);
      setError('');
      setReconnecting(false);

      const incoming = data.logs ?? [];
      const nextSince = data.next_since ?? 0;

      if (!incremental || nextSince < nextSinceRef.current) {
        setLogs(incoming);
      } else if (incoming.length > 0) {
        setLogs((prev) => {
          const seen = new Set(prev.map((l) => l.index));
          const merged = [...prev];
          for (const line of incoming) {
            if (!seen.has(line.index)) merged.push(line);
          }
          return merged.slice(-1000);
        });
      }
      nextSinceRef.current = nextSince;

      const active = data.active_deployment;
      if (prevRunningRef.current && !data.running && active && active.id !== lastFinishedIdRef.current) {
        lastFinishedIdRef.current = active.id;
        if (active.status === 'succeeded' || active.status === 'up_to_date') {
          toastSuccess(active.message || 'Deployment completed successfully.');
        } else if (active.status === 'failed') {
          toastError(active.message || 'Deployment failed.');
        }
      }
      prevRunningRef.current = Boolean(data.running);
    } catch (err) {
      if (controller.signal.aborted || !mountedRef.current || seq !== pollSeqRef.current) return;
      const transient = !(err instanceof ApiError) || err.status === 502 || err.status === 503 || err.status === 504;
      // During container restart, the CRM backend drops briefly; retry transient failures up to 80 polls (~2 min).
      if (prevRunningRef.current && transient && reconnectErrorsRef.current < 80) {
        reconnectErrorsRef.current += 1;
        setReconnecting(true);
        return;
      }
      setReconnecting(false);
      setError(err instanceof ApiError || err instanceof Error ? err.message : 'Could not load deployment status.');
    } finally {
      if (seq === pollSeqRef.current) setLoading(false);
    }
  }, [toastSuccess, toastError]);

  useEffect(() => {
    const controller = new AbortController();
    void loadStatus(false);
    api.get<ReleaseSnapshot>('/releases', { signal: controller.signal })
      .then((snap) => { if (mountedRef.current) setReleaseSnapshot(snap); })
      .catch(() => { });
    return () => controller.abort();
  }, [loadStatus]);

  useEffect(() => {
    if (!status?.running && !reconnecting) return;
    const timer = window.setInterval(() => {
      void loadStatus(true);
    }, 1500);
    return () => window.clearInterval(timer);
  }, [status?.running, reconnecting, loadStatus]);

  useEffect(() => {
    if (autoScroll && logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [logs, autoScroll]);

  const handleCheck = async () => {
    setChecking(true);
    setError('');
    try {
      const data = await api.post<DeploymentStatus>('/admin/deployment/check', {});
      setStatus(data);
      if (Array.isArray(data.logs)) {
        setLogs(data.logs);
      }
      if (typeof data.next_since === 'number') {
        nextSinceRef.current = data.next_since;
      }
      if (data.update_available) {
        toastInfo(`Update available: ${data.latest_version || data.latest_release?.tag_name || shortSha(data.latest_sha)}`);
      } else if (!data.configured) {
        toastInfo('Checked GitHub Releases. Host updater is not configured, so Git commits were not checked.');
      } else {
        toastSuccess('Checked Git and GitHub Releases. No newer updates found.');
      }
      api.get<ReleaseSnapshot>('/releases').then(setReleaseSnapshot).catch(() => { });
    } catch (err) {
      const msg = err instanceof ApiError || err instanceof Error ? err.message : 'Failed to check for updates.';
      setError(msg);
      toastError(msg);
    } finally {
      setChecking(false);
    }
  };

  const handleUpdate = async () => {
    setStarting(true);
    setError('');
    try {
      const force = Boolean(status?.current_sha && status?.latest_sha && status.current_sha === status.latest_sha);
      const record = await api.post<DeploymentRecord>('/admin/deployment/update', { force });
      setConfirmOpen(false);
      nextSinceRef.current = 0;
      setLogs([]);
      prevRunningRef.current = true;
      setStatus((prev) => (prev ? { ...prev, running: true, active_deployment: record } : prev));
      toastInfo('Update started. Streaming deployment progress and logs.');
      void loadStatus(true);
    } catch (err) {
      setConfirmOpen(false);
      const msg = err instanceof ApiError || err instanceof Error ? err.message : 'Failed to start update.';
      setError(msg);
      toastError(msg);
    } finally {
      setStarting(false);
    }
  };

  const copyLogs = async () => {
    const text = logs.map((l) => `[${l.time}] [${l.step}] ${l.text}`).join('\n');
    try {
      await navigator.clipboard.writeText(text);
      toastSuccess('Deployment logs copied to clipboard.');
    } catch {
      toastError('Could not copy logs from this browser.');
    }
  };

  const downloadLogs = () => {
    const text = logs.map((l) => `[${l.time}] [${l.step}] ${l.text}`).join('\n');
    const id = status?.active_deployment?.id ?? 'latest';
    downloadText(`torq-deployment-${id}.log`, text, 'text/plain;charset=utf-8');
  };

  const active = status?.active_deployment ?? null;
  const steps = active?.steps?.length ? active.steps : DEFAULT_STEPS;
  const pill = statusPillValue(status, error);
  const runningVer = status?.current_version || status?.running_server_version || '—';
  const runningSha = status?.current_sha || status?.running_server_git_sha || '';
  const alreadyLatest = Boolean(status?.current_sha && status?.latest_sha && status.current_sha === status.latest_sha);
  const history = status?.history ?? [];
  const latestRelease = status?.latest_release ?? releaseSnapshot?.latest_release ?? null;
  const latestLabel = status?.latest_version || latestRelease?.tag_name || (status?.configured ? 'Not checked' : 'No release yet');
  const latestFootnote = status?.latest_sha
    ? `${status.commits_behind ? `${status.commits_behind} commit${status.commits_behind === 1 ? '' : 's'} behind · ` : ''}Commit ${shortSha(status.latest_sha)}`
    : latestRelease?.published_at
      ? `Published ${adminDate(latestRelease.published_at)}`
      : 'Auto-checks every 30 min';
  const changelogPreview = status?.changelog?.[0] ?? releaseSnapshot?.changelog?.[0] ?? null;
  const pendingCommits = status?.pending_commits ?? [];
  const latestReleaseUrl = latestRelease ? safeHttpUrl(latestRelease.url) : null;

  const confirmMessage = alreadyLatest
    ? `This server is already running ${status?.current_version || shortSha(runningSha)}. Rebuild and restart only the ${status?.compose_service || 'crm'} container? Existing database volumes, .env settings, networking, and Caddy stay untouched.`
    : `Pull the latest changes from ${status?.git_remote || 'origin'}/${status?.git_branch || 'master'}${status?.latest_version ? ` (${status.latest_version})` : ''}${status?.commits_behind ? ` — ${status.commits_behind} commit${status.commits_behind === 1 ? '' : 's'} ahead` : ''}, rebuild the ${status?.compose_service || 'crm'} container image, and restart it? Existing database volumes, .env settings, networking, and Caddy stay untouched. If a database migration is included, download a backup from Settings first.`;

  return (
    <div className="ap-page">
      <header className="ap-header">
        <div>
          <div className="flex items-center gap-3 flex-wrap">
            <h1>Deployment</h1>
            <AdminStatus status={pill.status} label={pill.label} />
            {reconnecting && (
              <span className="ap-badge-pill" role="status">
                <Loader2 size={11} className="loading-spinner" aria-hidden="true" />
                Reconnecting…
              </span>
            )}
          </div>
          <p>Pull the latest Git release, rebuild the container image, and verify health without losing data.</p>
        </div>
        <div className="ap-header-actions">
          <button
            type="button"
            className="ap-btn"
            onClick={() => setReleasesOpen(true)}
          >
            <Sparkles size={14} aria-hidden="true" />
            What&apos;s New
          </button>
          <button
            type="button"
            className="ap-btn"
            onClick={() => void handleCheck()}
            disabled={checking || Boolean(status?.running) || starting}
          >
            <RefreshCw size={14} className={checking ? 'loading-spinner' : ''} aria-hidden="true" />
            {checking ? 'Checking...' : 'Check for updates'}
          </button>
          <button
            type="button"
            className="ap-btn ap-btn-primary"
            onClick={() => setConfirmOpen(true)}
            disabled={!status?.configured || Boolean(status?.running) || starting}
          >
            {status?.running || starting ? (
              <Loader2 size={14} className="loading-spinner" aria-hidden="true" />
            ) : (
              <Rocket size={14} aria-hidden="true" />
            )}
            {status?.running ? 'Updating...' : 'Update Application'}
          </button>
        </div>
      </header>

      {error && <AdminError message={error} onRetry={() => void loadStatus(false)} />}

      {reconnecting && (
        <div className="ap-callout" role="status">
          <Loader2 size={16} className="loading-spinner" aria-hidden="true" />
          <h3>Restarting application container</h3>
          <p>
            The CRM backend is briefly restarting while the updater finishes verification.
            This page reconnects automatically and resumes live deployment logs.
          </p>
        </div>
      )}

      {!reconnecting && active && active.status === 'succeeded' && (
        <div className="ap-alert-success" role="status">
          <CheckCircle2 size={16} aria-hidden="true" />
          <span>{active.message || `Updated to ${active.to_version || shortSha(active.to_sha)} and verified healthy.`}</span>
        </div>
      )}

      {!reconnecting && active && active.status === 'up_to_date' && (
        <div className="ap-alert-success" role="status">
          <CheckCircle2 size={16} aria-hidden="true" />
          <span>{active.message || 'Already running the latest version.'}</span>
        </div>
      )}

      {!reconnecting && active && active.status === 'failed' && (
        <div className="ap-alert-error" role="alert">
          <strong>Update failed{active.failed_step ? ` at ${active.failed_step}` : ''}:</strong>{' '}
          {active.message || 'Check the deployment logs below.'}
          {active.rolled_back && ' Previous version was restored automatically.'}
          {!active.rolled_back && active.rollback_error && ` Rollback issue: ${active.rollback_error}`}
        </div>
      )}

      {loading && !status ? (
        <section className="ap-panel">
          <div className="ap-panel-body">
            <AdminLoading label="Loading deployment status" />
          </div>
        </section>
      ) : (
        <>
          <div className="ap-kpi-grid">
            <div className="ap-kpi-card">
              <div className="ap-kpi-top">
                <span>Running version</span>
                <Server size={15} aria-hidden="true" />
              </div>
              <strong className="ap-kpi-value">{runningVer}</strong>
              <span className="ap-kpi-foot">Commit {shortSha(runningSha)}</span>
            </div>

            <div className="ap-kpi-card">
              <div className="ap-kpi-top">
                <span>Latest available</span>
                <GitBranch size={15} aria-hidden="true" />
              </div>
              <strong className="ap-kpi-value">
                {latestLabel}
              </strong>
              <span className="ap-kpi-foot">
                {latestFootnote}
              </span>
            </div>

            <div className="ap-kpi-card">
              <div className="ap-kpi-top">
                <span>Update status</span>
                <Rocket size={15} aria-hidden="true" />
              </div>
              <strong className="ap-kpi-value">{pill.label}</strong>
              <span className="ap-kpi-foot">
                {active?.duration_ms ? `Last run: ${formatDuration(active.duration_ms)}` : status?.running ? 'Deployment in progress' : 'Ready to deploy'}
              </span>
            </div>

            <div className="ap-kpi-card">
              <div className="ap-kpi-top">
                <span>Last checked</span>
                <History size={15} aria-hidden="true" />
              </div>
              <strong className="ap-kpi-value" style={{ fontSize: 18 }}>
                {status?.last_checked_at || status?.releases_last_checked_at
                  ? adminDate(status?.last_checked_at || status?.releases_last_checked_at)
                  : '—'}
              </strong>
              <span className="ap-kpi-foot">
                {status?.check_interval_seconds
                  ? `Auto-check every ${Math.max(1, Math.round(status.check_interval_seconds / 60))} min`
                  : 'GitHub Releases auto-check: 30 min'}
              </span>
            </div>
          </div>

          {!status?.configured && (
            <section className="ap-panel">
              <div className="ap-panel-head">
                <div>
                  <h2>Host updater not configured</h2>
                  <p>Wire the lightweight host-side updater service so TORQ can update safely without mounting the Docker socket.</p>
                </div>
                <ShieldCheck size={16} style={{ color: 'var(--color-purple)' }} aria-hidden="true" />
              </div>
              <div className="ap-panel-body space-y-3 text-sm" style={{ color: 'var(--text-secondary)' }}>
                <p>
                  Because the CRM container runs non-root with a read-only filesystem, updates are executed by the host-side{' '}
                  <code>torq-updater</code> daemon outside Docker. Caddy, networking, <code>.env</code>, and database volumes stay untouched.
                </p>
                <ol className="list-decimal pl-5 space-y-1.5">
                  <li>Build and install <code>torq-updater</code> on the VPS using <code>deploy/torq-updater.service</code>.</li>
                  <li>Set <code>CRM_UPDATER_URL</code> (e.g., <code>http://host.docker.internal:9099</code>) and a shared 32+ char <code>CRM_UPDATER_TOKEN</code> in the CRM <code>.env</code>.</li>
                  <li>Restart the <code>crm</code> container once so it picks up those two variables.</li>
                </ol>
                <p className="text-xs" style={{ color: 'var(--text-tertiary)' }}>
                  Full setup instructions live in <code>docs/one-click-update.md</code>.
                </p>
              </div>
            </section>
          )}

          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Release notes &amp; changelog</h2>
                <p>
                  {latestRelease
                    ? `Latest GitHub Release: ${latestRelease.name || latestRelease.tag_name}`
                    : pendingCommits.length > 0
                      ? `${pendingCommits.length} pending commit${pendingCommits.length === 1 ? '' : 's'} ready to deploy`
                      : changelogPreview
                        ? `Current changelog entry: ${changelogPreview.version}`
                        : 'Review changes before updating'}
                </p>
              </div>
              <div className="flex items-center gap-3 flex-wrap">
                {latestReleaseUrl && (
                  <a href={latestReleaseUrl} target="_blank" rel="noreferrer noopener" className="ap-panel-link">
                    View on GitHub <ArrowUpRight size={12} aria-hidden="true" />
                  </a>
                )}
                <button type="button" className="ap-btn" onClick={() => setReleasesOpen(true)}>
                  <FileText size={13} aria-hidden="true" />
                  All notes
                </button>
              </div>
            </div>
            <div className="ap-panel-body">
              {status?.releases_error && (
                <div className="ap-alert-error mb-3" role="status">{status.releases_error}</div>
              )}
              {latestRelease?.sections?.length ? (
                <ReleaseNotesSections sections={latestRelease.sections} />
              ) : status?.release_notes ? (
                <pre className="ap-release-plain" style={{ fontFamily: 'inherit' }}>{status.release_notes}</pre>
              ) : changelogPreview?.sections?.length ? (
                <ReleaseNotesSections sections={changelogPreview.sections} />
              ) : (
                <AdminEmpty icon={<FileText size={22} />} title="No release notes available yet.">
                  Publish a GitHub Release tag or add entries under Unreleased in CHANGELOG.md.
                </AdminEmpty>
              )}
              {pendingCommits.length > 0 && (
                <ul className="ap-commit-list" aria-label="Pending commits">
                  {pendingCommits.map((commit, idx) => (
                    <li key={idx}>{commit}</li>
                  ))}
                </ul>
              )}
            </div>
          </section>

          <div className="ap-grid">
            <div className="ap-col">
              <section className="ap-panel">
                <div className="ap-panel-head">
                  <div>
                    <h2>Update progress</h2>
                    <p>
                      {active
                        ? `Deployment ${active.id} · started ${adminDate(active.started_at)}`
                        : 'Each phase executes safely with automatic rollback on failure.'}
                    </p>
                  </div>
                  {active && <AdminStatus {...recordStatusBadge(active.status)} />}
                </div>
                <ol className="ap-step-list">
                  {steps.map((step) => (
                    <li key={step.key} className={`ap-step-row ap-step-${step.status}`}>
                      <span className="ap-step-icon"><StepIcon status={step.status} /></span>
                      <div className="ap-step-copy">
                        <strong>{step.label}</strong>
                        <small>{step.message || 'Waiting'}</small>
                      </div>
                      <span className="ap-step-state">{step.status.replace('_', ' ')}</span>
                    </li>
                  ))}
                </ol>
              </section>

              <section className="ap-panel">
                <div className="ap-panel-head">
                  <div>
                    <h2>Deployment logs</h2>
                    <p>Live sanitized output from Git, Docker Compose, and health checks</p>
                  </div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <label className="flex items-center gap-1.5 text-xs font-semibold cursor-pointer">
                      <input
                        type="checkbox"
                        checked={autoScroll}
                        onChange={(e) => setAutoScroll(e.target.checked)}
                        style={{ accentColor: 'var(--color-orange)' }}
                      />
                      Auto-scroll
                    </label>
                    <button type="button" className="ap-btn" onClick={() => void copyLogs()} disabled={!logs.length}>
                      <Copy size={13} aria-hidden="true" />
                      Copy
                    </button>
                    <button type="button" className="ap-btn" onClick={downloadLogs} disabled={!logs.length}>
                      <Download size={13} aria-hidden="true" />
                      Download
                    </button>
                  </div>
                </div>
                {logs.length === 0 ? (
                  <div className="ap-panel-body">
                    <AdminEmpty icon={<Terminal size={22} />} title="No deployment logs yet.">
                      Click Update Application to run an update and stream live logs here.
                    </AdminEmpty>
                  </div>
                ) : (
                  <div ref={logBoxRef} className="ap-log-box" role="region" aria-label="Deployment logs" tabIndex={0}>
                    {logs.map((line) => (
                      <div key={line.index} className={`ap-log-line ap-log-${line.stream}`}>
                        <span className="ap-log-step">[{line.step}]</span>
                        <span className="ap-log-text">{line.text}</span>
                      </div>
                    ))}
                  </div>
                )}
              </section>
            </div>

            <div className="ap-col">
              <section className="ap-panel">
                <div className="ap-panel-head">
                  <div>
                    <h2>Protected target</h2>
                    <p>Read-only settings from the VPS updater</p>
                  </div>
                </div>
                <dl className="ap-kv-list">
                  <div><dt>Git remote / branch</dt><dd>{status?.git_remote || '—'} / {status?.git_branch || '—'}</dd></div>
                  <div><dt>Compose service</dt><dd>{status?.compose_service || '—'}</dd></div>
                  <div><dt>Compose files</dt><dd>{status?.compose_files?.join(', ') || '—'}</dd></div>
                  <div><dt>Readiness check</dt><dd>{status?.health_url || '—'}</dd></div>
                  <div><dt>Caddy check</dt><dd>{status?.caddy_service ? `${status.caddy_service} (${active?.caddy_status || 'read-only'})` : 'Not configured'}</dd></div>
                </dl>
              </section>

              <div className="ap-callout">
                <ShieldCheck size={18} aria-hidden="true" />
                <h3>Safety guarantees</h3>
                <ul className="ap-guard-list">
                  <li>Database volumes and persistent storage are never removed or reset.</li>
                  <li>Existing <code>.env</code> secrets, networking, and Caddy configs stay untouched.</li>
                  <li>Uses <code>docker compose build</code> before restarting only the target service (<code>--no-deps</code>).</li>
                  <li>Rolls back image and clean Git checkout automatically if health check fails.</li>
                </ul>
                <Link className="ap-panel-link" to="/settings">
                  Download a .db backup in Settings
                </Link>
              </div>
            </div>
          </div>

          <section className="ap-panel">
            <div className="ap-panel-head">
              <div>
                <h2>Deployment history</h2>
                <p>Recent update attempts recorded on the VPS</p>
              </div>
              <History size={16} style={{ color: 'var(--color-orange)' }} aria-hidden="true" />
            </div>
            {history.length === 0 ? (
              <div className="ap-panel-body">
                <AdminEmpty icon={<History size={22} />} title="No deployments recorded yet.">
                  Completed and failed update runs will appear here.
                </AdminEmpty>
              </div>
            ) : (
              <div className="hs-table-wrap" style={{ border: 0, borderRadius: 0 }}>
                <table className="hs-table">
                  <thead>
                    <tr>
                      <th scope="col">Started</th>
                      <th scope="col">Versions</th>
                      <th scope="col">Status</th>
                      <th scope="col">Duration</th>
                      <th scope="col">Result</th>
                    </tr>
                  </thead>
                  <tbody>
                    {history.map((item) => (
                      <tr key={item.id}>
                        <td>
                          <div className="hs-name-stack">
                            <strong className="text-sm">{adminDate(item.started_at)}</strong>
                            <span className="hs-subline">{item.id}</span>
                          </div>
                        </td>
                        <td>
                          <span className="text-sm">
                            {item.from_version || shortSha(item.from_sha)} → {item.to_version || shortSha(item.to_sha)}
                          </span>
                        </td>
                        <td>
                          <AdminStatus {...recordStatusBadge(item.status)} />
                        </td>
                        <td>{formatDuration(item.duration_ms)}</td>
                        <td>
                          <span className="text-xs" style={{ color: 'var(--text-secondary)' }}>
                            {item.message || item.status}
                            {item.rolled_back ? ' (rolled back)' : ''}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </>
      )}

      <ConfirmDialog
        isOpen={confirmOpen}
        onClose={() => { if (!starting) setConfirmOpen(false); }}
        onConfirm={() => void handleUpdate()}
        title={alreadyLatest ? 'Rebuild and restart TORQ CRM?' : 'Update TORQ CRM now?'}
        message={confirmMessage}
        confirmText={alreadyLatest ? 'Rebuild & restart' : 'Update Application'}
        variant="primary"
        destructive={false}
        loading={starting}
      />

      <ReleasesDialog
        open={releasesOpen}
        onClose={() => setReleasesOpen(false)}
        snapshot={releaseSnapshot}
      />
    </div>
  );
}
