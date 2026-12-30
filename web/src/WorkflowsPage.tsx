import './AdminPro.css';
import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clock3,
  Code2,
  GitBranch,
  History,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  Webhook,
  X,
  Zap,
} from 'lucide-react';
import { api, type Workflow, type WorkflowExecution, type WorkflowStep } from './api';
import { useAdminData } from './admin-data';
import { CrmDialog } from './CrmUI';
import { FormField, Input, Select, Textarea } from './components';
import { AutomationButton, AutomationDialog, AutomationLoading, AutomationMessage, AutomationStatus } from './AutomationUI';
import { automationDate, errorMessage, objectConfig, useDebouncedSearch } from './automation-data';

const triggers = { manual: 'Manual', schedule: 'Schedule', event: 'Event', webhook: 'Webhook' };
const stepTypes = { action: 'Action', condition: 'Condition', delay: 'Delay', webhook: 'Webhook', mcp_call: 'Agent tool' };
const stepIcons = { action: Zap, condition: GitBranch, delay: Clock3, webhook: Webhook, mcp_call: Code2 };
type StepDraft = Omit<WorkflowStep, 'config'> & { config: string };

function WorkflowEditor({ workflow, onClose, onSaved }: { workflow: Workflow | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(workflow?.name ?? '');
  const [description, setDescription] = useState(workflow?.description ?? '');
  const [trigger, setTrigger] = useState<Workflow['trigger_type']>(workflow?.trigger_type ?? 'manual');
  const [config, setConfig] = useState(JSON.stringify(workflow?.trigger_config ?? {}, null, 2));
  const [status, setStatus] = useState<Workflow['status']>(workflow?.status ?? 'draft');
  const [steps, setSteps] = useState<StepDraft[]>(
    (workflow?.steps ?? []).map((step) => ({ ...step, config: JSON.stringify(step.config ?? {}, null, 2) })),
  );
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  function updateStep(id: string, update: Partial<StepDraft>) {
    setSteps((previous) => previous.map((step) => (step.id === id ? { ...step, ...update } : step)));
  }

  function moveStep(index: number, direction: number) {
    setSteps((previous) => {
      const next = [...previous];
      [next[index], next[index + direction]] = [next[index + direction], next[index]];
      return next;
    });
  }

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (saving) return;
    const validation: Record<string, string> = {};
    let triggerConfig: Record<string, unknown> = {};
    if (!name.trim()) validation.name = 'Enter a workflow name.';
    try {
      triggerConfig = objectConfig(config);
    } catch {
      validation.config = 'Enter a valid JSON object.';
    }
    if (status === 'active' && !steps.length) validation.steps = 'Add at least one step before activating.';
    const savedSteps = steps.map((step, index) => {
      let value: Record<string, unknown> = {};
      if (!step.name.trim()) validation[`${step.id}:name`] = 'Enter a step name.';
      try {
        value = objectConfig(step.config);
      } catch {
        validation[`${step.id}:config`] = 'Enter a valid JSON object for this step.';
      }
      return { ...step, name: step.name.trim(), config: value, order: index };
    });
    setErrors(validation);
    if (Object.keys(validation).length) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"]')?.focus());
      return;
    }
    setSaving(true);
    setError('');
    try {
      const data = { name: name.trim(), description, trigger_type: trigger, trigger_config: triggerConfig, status, steps: savedSteps };
      if (workflow) await api.workflows.update(workflow.id, data);
      else await api.workflows.create(data);
      onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog isOpen onClose={onClose} title={workflow ? 'Edit Workflow' : 'Create Workflow'} variant="drawer" busy={saving}>
      <form className="hs-drawer-form" noValidate onSubmit={save}>
        <div className="hs-drawer-body">
          {error && <AutomationMessage message={error} error />}
          <FormField label="Workflow name" error={errors.name} required>
            <Input
              value={name}
              onChange={(event) => { setName(event.target.value); setErrors((previous) => ({ ...previous, name: '' })); }}
              placeholder="e.g. Proposal follow-up"
              disabled={saving}
            />
          </FormField>
          <FormField label="Trigger">
            <Select value={trigger} onChange={(event) => setTrigger(event.target.value as Workflow['trigger_type'])} disabled={saving}>
              {Object.entries(triggers).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </Select>
          </FormField>
          <FormField label="Status">
            <Select value={status} onChange={(event) => setStatus(event.target.value as Workflow['status'])} disabled={saving}>
              {['draft', 'active', 'inactive'].map((value) => (
                <option key={value} value={value}>{value.charAt(0).toUpperCase() + value.slice(1)}</option>
              ))}
            </Select>
          </FormField>
          <FormField label="Description">
            <Textarea value={description} onChange={(event) => setDescription(event.target.value)} rows={2} placeholder="What does this workflow automate?" disabled={saving} />
          </FormField>

          <div className="border-t pt-4" style={{ borderColor: 'var(--surface-border)' }}>
            <div className="flex items-center justify-between mb-3">
              <strong className="text-sm font-bold" style={{ color: 'var(--color-black)' }}>Steps ({steps.length})</strong>
              <button
                type="button"
                className="hs-btn-secondary"
                style={{ height: 30, padding: '0 12px', fontSize: 12 }}
                disabled={saving}
                onClick={() =>
                  setSteps((previous) => [
                    ...previous,
                    { id: makeStepId(), name: '', type: 'delay', config: '{\n  "duration": "1s"\n}', order: previous.length },
                  ])
                }
              >
                <Plus size={13} style={{ marginRight: 4 }} /> Add step
              </button>
            </div>
            {errors.steps && <p role="alert" className="au-field-error">{errors.steps}</p>}
            {!steps.length && <p className="text-xs text-muted">No steps yet. Add a step to define the sequence.</p>}
            <div className="flex flex-col gap-3">
              {steps.map((step, index) => (
                <div className="p-3 rounded-lg border flex flex-col gap-2.5" style={{ borderColor: 'var(--surface-border)', background: 'var(--color-beige)' }} key={step.id}>
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-bold" style={{ color: 'var(--color-black)' }}>Step {index + 1}</span>
                    <div className="flex items-center gap-1">
                      <button type="button" className="p-1" disabled={saving || index === 0} onClick={() => moveStep(index, -1)} aria-label={`Move step ${index + 1} up`}><ArrowUp size={13} /></button>
                      <button type="button" className="p-1" disabled={saving || index === steps.length - 1} onClick={() => moveStep(index, 1)} aria-label={`Move step ${index + 1} down`}><ArrowDown size={13} /></button>
                      <button type="button" className="p-1 text-red-600" disabled={saving} onClick={() => setSteps((previous) => previous.filter((v) => v.id !== step.id))} aria-label={`Remove step ${index + 1}`}><X size={13} /></button>
                    </div>
                  </div>
                  <FormField label="Step name" error={errors[`${step.id}:name`]} required>
                    <Input value={step.name} onChange={(event) => updateStep(step.id, { name: event.target.value })} placeholder="Step name" disabled={saving} />
                  </FormField>
                  <FormField label="Step type">
                    <Select value={step.type} onChange={(event) => updateStep(step.id, { type: event.target.value as WorkflowStep['type'] })} disabled={saving}>
                      {Object.entries(stepTypes).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                    </Select>
                  </FormField>
                  <FormField label="Config (JSON)" error={errors[`${step.id}:config`]}>
                    <Textarea value={step.config} onChange={(event) => updateStep(step.id, { config: event.target.value })} rows={2} className="font-mono text-xs" disabled={saving} />
                  </FormField>
                </div>
              ))}
            </div>
          </div>

          <details className="hs-drawer-more" open={Boolean(errors.config) || undefined}>
            <summary>Trigger configuration (JSON)</summary>
            <div className="hs-drawer-more-fields">
              <FormField label="Trigger JSON" error={errors.config}>
                <Textarea
                  value={config}
                  onChange={(event) => { setConfig(event.target.value); setErrors((previous) => ({ ...previous, config: '' })); }}
                  rows={4}
                  className="font-mono text-xs"
                  disabled={saving}
                />
              </FormField>
            </div>
          </details>
        </div>

        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Saving...' : workflow ? 'Save' : 'Create'}
          </button>
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}

function makeStepId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `step-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function ExecutionHistory({ workflowId, workflows }: { workflowId: string; workflows: Workflow[] }) {
  const [filter, setFilter] = useState(workflowId);
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<WorkflowExecution | null>(null);
  const allWorkflows = useAdminData(
    () => api.workflows.list({ limit: 200, sort: 'name', order: 'asc' }),
    'workflows:all-lookup',
  );
  const lookup = allWorkflows.data?.items?.length ? allWorkflows.data.items : workflows;
  const resource = useAdminData(
    () => api.workflows.listExecutions({ workflow_id: filter || undefined, limit: 26, offset: (page - 1) * 25 }),
    `executions:${filter}:${page}`,
  );
  const rows = (resource.data ?? []).slice(0, 25);
  const names = new Map(lookup.map((workflow) => [workflow.id, workflow.name]));

  return (
    <div className="flex flex-col gap-3">
      <div className="hs-toolbar">
        <div className="hs-toolbar-primary">
          <div className="hs-toolbar-left">
            <label className="hs-inline-filter">
              <select aria-label="Filter executions by workflow" value={filter} onChange={(event) => { setFilter(event.target.value); setPage(1); }}>
                <option value="">All workflows</option>
                {lookup.map((workflow) => <option key={workflow.id} value={workflow.id}>{workflow.name}</option>)}
              </select>
              <ChevronDown size={13} />
            </label>
          </div>
          <button type="button" className="hs-circle-btn" onClick={resource.refresh} aria-label="Refresh runs">
            <RefreshCw size={14} className={resource.loading ? 'loading-spinner' : ''} />
          </button>
        </div>
      </div>

      {resource.error && <AutomationMessage message={resource.error} error onRetry={resource.refresh} />}

      {resource.error && !resource.data ? null : resource.loading && !resource.data ? (
        <AutomationLoading />
      ) : !rows.length ? (
        <div className="crm-state crm-empty-state">
          <span className="crm-empty-title">No executions recorded</span>
          <span>Runs will appear here after an active workflow is executed.</span>
        </div>
      ) : (
        <div className="hs-table-wrap">
          <table className="hs-table">
            <thead>
              <tr>
                <th>Workflow / Run</th>
                <th>Status</th>
                <th>Steps</th>
                <th>Started</th>
                <th>Completed</th>
                <th className="hs-col-actions" aria-label="Details" />
              </tr>
            </thead>
            <tbody>
              {rows.map((run) => (
                <tr key={run.id} onClick={() => setSelected(run)}>
                  <td>
                    <div className="hs-name-stack">
                      <span className="hs-record-link">{names.get(run.workflow_id) ?? run.workflow_id}</span>
                      <span className="hs-subline font-mono">{run.id.slice(0, 12)}</span>
                    </div>
                  </td>
                  <td><AutomationStatus status={run.status} /></td>
                  <td className="hs-tabular">{run.steps_run ?? 0} / {run.steps_total ?? 0}</td>
                  <td><span className="hs-activity-time">{automationDate(run.started_at)}</span></td>
                  <td><span className="hs-activity-time">{automationDate(run.completed_at)}</span></td>
                  <td className="hs-col-actions">
                    <button type="button" className="hs-clear-filters" onClick={(e) => { e.stopPropagation(); setSelected(run); }}>Details</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <footer className="hs-footer">
        <div className="hs-footer-left">
          <span className="hs-total-pill">Page {page}</span>
          <div className="hs-pager">
            <button type="button" disabled={page <= 1 || resource.loading} onClick={() => setPage((v) => v - 1)} aria-label="Previous"><ChevronLeft size={14} /></button>
            <button type="button" disabled={!resource.data || resource.data.length <= 25 || resource.loading} onClick={() => setPage((v) => v + 1)} aria-label="Next"><ChevronRight size={14} /></button>
          </div>
        </div>
      </footer>

      {selected && (
        <AutomationDialog title="Execution details" onClose={() => setSelected(null)}>
          <div className="au-dialog-body">
            <AutomationStatus status={selected.status} />
            <dl className="au-detail-values">
              <div><dt>Run ID</dt><dd>{selected.id}</dd></div>
              <div><dt>Progress</dt><dd>{selected.steps_run} of {selected.steps_total} steps</dd></div>
              <div><dt>Started</dt><dd>{automationDate(selected.started_at)}</dd></div>
              <div><dt>Completed</dt><dd>{automationDate(selected.completed_at)}</dd></div>
            </dl>
            {selected.error_message && <AutomationMessage message={selected.error_message} error />}
            <h3 className="au-small-heading">Trigger data</h3>
            <pre className="au-code-preview">{JSON.stringify(selected.trigger_data ?? {}, null, 2)}</pre>
          </div>
        </AutomationDialog>
      )}
    </div>
  );
}

export function WorkflowsPage() {
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [status, setStatus] = useState('');
  const [sort, setSort] = useState('updated_at');
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(12);
  const [tab, setTab] = useState<'workflows' | 'executions'>('workflows');
  const [selectedId, setSelectedId] = useState('');
  const [editor, setEditor] = useState<{ workflow: Workflow | null } | null>(null);
  const [archive, setArchive] = useState<Workflow | null>(null);
  const [run, setRun] = useState<Workflow | null>(null);
  const [triggerData, setTriggerData] = useState('{}');
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState('');
  const [notice, setNotice] = useState('');
  const [historyId, setHistoryId] = useState('');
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
      api.workflows.list({
        q: search,
        status: status || undefined,
        sort,
        order: sort === 'name' ? 'asc' : 'desc',
        limit: size,
        offset: (page - 1) * size,
      }),
    `workflows:${search}:${status}:${sort}:${page}:${size}`,
  );

  const workflows = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / size));
  const selected = workflows.find((workflow) => workflow.id === selectedId) ?? workflows[0];
  const history = (workflow?: Workflow) => { setHistoryId(workflow?.id ?? ''); setTab('executions'); };

  async function confirmArchive() {
    if (!archive || busy) return;
    setBusy(true);
    setActionError('');
    try {
      await api.workflows.archive(archive.id);
      setArchive(null);
      setNotice('Workflow archived.');
      if (workflows.length === 1 && page > 1) setPage((value) => value - 1);
      else resource.refresh();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function execute() {
    if (!run || busy) return;
    let data: Record<string, unknown>;
    try {
      data = objectConfig(triggerData);
    } catch {
      setActionError('Enter a valid JSON object.');
      return;
    }
    setBusy(true);
    setActionError('');
    try {
      await api.workflows.execute(run.id, data);
      setHistoryId(run.id);
      setRun(null);
      setTab('executions');
      setNotice('Execution requested. Check run status below.');
      resource.refresh();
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
          <h1 className="hs-title">Workflows</h1>
          <span className="hs-title-count">{total.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh"
            aria-label="Refresh workflows"
            onClick={resource.refresh}
            disabled={resource.loading}
          >
            <RefreshCw size={15} className={resource.loading ? 'loading-spinner' : ''} />
          </button>
          <button type="button" className="hs-primary-cta" onClick={() => setEditor({ workflow: null })}>
            <Plus size={15} />
            New workflow
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Workflow views">
        <button
          type="button"
          className={tab === 'workflows' ? 'is-active' : undefined}
          aria-pressed={tab === 'workflows'}
          onClick={() => setTab('workflows')}
        >
          <GitBranch size={13} />
          <span>Workflow library</span>
        </button>
        <button
          type="button"
          className={tab === 'executions' ? 'is-active' : undefined}
          aria-pressed={tab === 'executions'}
          onClick={() => history()}
        >
          <History size={13} />
          <span>Execution history</span>
        </button>
      </nav>

      {notice && <AutomationMessage message={notice} onClose={() => setNotice('')} />}

      {tab === 'executions' ? (
        <ExecutionHistory key={historyId} workflowId={historyId} workflows={workflows} />
      ) : (
        <section className="hs-workspace" aria-label="Workflows library">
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
                    aria-label="Search workflows"
                  />
                </div>
                <label className="hs-inline-filter">
                  <select value={status} onChange={(e) => { setStatus(e.target.value); setPage(1); }} aria-label="Workflow status">
                    <option value="">All statuses</option>
                    <option value="active">Active</option>
                    <option value="draft">Draft</option>
                    <option value="inactive">Inactive</option>
                  </select>
                  <ChevronDown size={13} />
                </label>
                <label className="hs-inline-filter">
                  <select value={sort} onChange={(e) => { setSort(e.target.value); setPage(1); }} aria-label="Sort workflows">
                    <option value="updated_at">Recently updated</option>
                    <option value="name">Name (A–Z)</option>
                    <option value="run_count">Most runs</option>
                  </select>
                  <ChevronDown size={13} />
                </label>
                {(query || status) && (
                  <button type="button" className="hs-clear-filters" onClick={() => { setQuery(''); setStatus(''); setPage(1); }}>
                    Clear filters
                  </button>
                )}
              </div>
            </div>
          </div>

          {resource.error && <AutomationMessage message={resource.error} error onRetry={resource.refresh} />}

          {resource.error && !resource.data ? null : resource.loading && !resource.data ? (
            <AutomationLoading />
          ) : !workflows.length ? (
            <div className="crm-state crm-empty-state">
              <span className="crm-empty-title">{query || status ? 'No matching workflows' : 'No workflows yet'}</span>
              <span>{query || status ? 'Try another search or clear your filters.' : 'Create a workflow, define its trigger, and add ordered steps.'}</span>
              <button type="button" className="crm-inline-action" onClick={() => setEditor({ workflow: null })}>
                <Plus size={14} /> New workflow
              </button>
            </div>
          ) : (
            <div className="au-workflow-layout">
              <div className="hs-table-wrap">
                <table className="hs-table">
                  <thead>
                    <tr>
                      <th>Workflow</th>
                      <th>Trigger</th>
                      <th>Steps</th>
                      <th>Runs</th>
                      <th>Status</th>
                      <th className="hs-col-actions" aria-label="Actions" />
                    </tr>
                  </thead>
                  <tbody>
                    {workflows.map((workflow) => (
                      <tr
                        key={workflow.id}
                        className={selected?.id === workflow.id ? 'is-selected' : undefined}
                        onClick={() => setSelectedId(workflow.id)}
                      >
                        <td>
                          <div className="hs-name-stack">
                            <button
                              type="button"
                              className="hs-record-link"
                              onClick={(e) => { e.stopPropagation(); setSelectedId(workflow.id); }}
                            >
                              {workflow.name}
                            </button>
                            {workflow.description && <span className="hs-subline truncate" style={{ maxWidth: 240 }}>{workflow.description}</span>}
                          </div>
                        </td>
                        <td><span className="crm-beige-pill">{triggers[workflow.trigger_type] ?? workflow.trigger_type}</span></td>
                        <td className="hs-tabular">{workflow.steps?.length ?? 0}</td>
                        <td className="hs-tabular">{workflow.run_count ?? 0}</td>
                        <td><AutomationStatus status={workflow.status} /></td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button type="button" title="Edit" aria-label={`Edit ${workflow.name}`} onClick={() => { setActionError(''); setEditor({ workflow }); }}>
                              <Pencil size={13} />
                            </button>
                            <button type="button" title="Runs" aria-label={`Runs for ${workflow.name}`} onClick={() => history(workflow)}>
                              <History size={13} />
                            </button>
                            <button type="button" className="is-danger" title="Archive" aria-label={`Archive ${workflow.name}`} onClick={() => { setActionError(''); setArchive(workflow); }}>
                              <Trash2 size={13} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {selected && (
                <aside className="ap-panel" aria-label="Workflow inspector">
                  <div className="ap-panel-head">
                    <div>
                      <h2>{selected.name}</h2>
                      <p>{triggers[selected.trigger_type] ?? selected.trigger_type} trigger</p>
                    </div>
                    <AutomationStatus status={selected.status} />
                  </div>
                  <div className="ap-panel-body">
                    <div className="grid grid-cols-3 gap-2 mb-4 pb-3 border-b" style={{ borderColor: 'var(--surface-border)' }}>
                      <div><span className="text-xs text-muted block">Total</span><strong className="text-lg font-bold">{selected.run_count ?? 0}</strong></div>
                      <div><span className="text-xs text-muted block">Success</span><strong className="text-lg font-bold">{selected.success_count ?? 0}</strong></div>
                      <div><span className="text-xs text-muted block">Failed</span><strong className="text-lg font-bold">{selected.failure_count ?? 0}</strong></div>
                    </div>

                    <div className="flex flex-col gap-2.5 mb-4">
                      <div className="flex items-center gap-2.5 p-2.5 rounded-lg border" style={{ background: 'var(--color-orange-light)', borderColor: 'var(--color-orange-border)' }}>
                        <Zap size={15} style={{ color: 'var(--color-orange)' }} />
                        <div className="text-xs"><strong>Trigger:</strong> {triggers[selected.trigger_type] ?? selected.trigger_type}</div>
                      </div>
                      {(selected.steps ?? []).map((step, index) => {
                        const Icon = stepIcons[step.type] ?? Zap;
                        return (
                          <div className="flex items-center gap-2.5 p-2.5 rounded-lg border" style={{ background: 'var(--color-beige)', borderColor: 'var(--surface-border)' }} key={step.id}>
                            <Icon size={14} style={{ color: 'var(--color-purple)' }} />
                            <div className="text-xs">
                              <strong>{index + 1}. {step.name || 'Unnamed step'}</strong>
                              <span className="text-muted ml-1.5">({stepTypes[step.type] ?? step.type})</span>
                            </div>
                          </div>
                        );
                      })}
                      <div className="flex items-center gap-2 text-xs text-muted px-1">
                        <Check size={12} /> End of workflow
                      </div>
                    </div>

                    <div className="flex items-center gap-2 flex-wrap">
                      <button
                        type="button"
                        className="hs-btn-create"
                        disabled={selected.status !== 'active'}
                        onClick={() => { setActionError(''); setTriggerData('{}'); setRun(selected); }}
                      >
                        <Play size={13} /> Run
                      </button>
                      <button type="button" className="hs-btn-secondary" onClick={() => setEditor({ workflow: selected })}>
                        <Pencil size={13} style={{ marginRight: 5 }} /> Edit
                      </button>
                    </div>
                  </div>
                </aside>
              )}
            </div>
          )}

          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">{total.toLocaleString()} {total === 1 ? 'workflow' : 'workflows'}</span>
              {total > 0 && (
                <div className="hs-pager">
                  <button type="button" onClick={() => setPage(page - 1)} disabled={resource.loading || page <= 1} aria-label="Previous page">
                    <ChevronLeft size={14} />
                  </button>
                  <span>Page {page} of {totalPages}</span>
                  <button type="button" onClick={() => setPage(page + 1)} disabled={resource.loading || page >= totalPages} aria-label="Next page">
                    <ChevronRight size={14} />
                  </button>
                  <select value={size} onChange={(e) => { setSize(Number(e.target.value)); setPage(1); }} aria-label="Workflows per page">
                    {[12, 25, 50].map((v) => <option key={v} value={v}>{v} per page</option>)}
                  </select>
                </div>
              )}
            </div>
          </footer>
        </section>
      )}

      {editor && (
        <WorkflowEditor
          workflow={editor.workflow}
          onClose={() => setEditor(null)}
          onSaved={() => { setEditor(null); setNotice('Workflow saved.'); resource.refresh(); }}
        />
      )}

      {archive && (
        <AutomationDialog title="Archive workflow?" description={archive.name} busy={busy} onClose={() => setArchive(null)}>
          <div className="au-dialog-body">
            <p className="au-dialog-copy">This removes the workflow from the library. Existing execution history remains available.</p>
            {actionError && <AutomationMessage message={actionError} error />}
          </div>
          <div className="au-dialog-footer">
            <AutomationButton disabled={busy} onClick={() => setArchive(null)}>Cancel</AutomationButton>
            <AutomationButton className="au-dialog-danger-action" primary disabled={busy} onClick={confirmArchive}>
              {busy ? 'Archiving...' : 'Archive workflow'}
            </AutomationButton>
          </div>
        </AutomationDialog>
      )}

      {run && (
        <AutomationDialog title="Run workflow" description={run.name} busy={busy} onClose={() => setRun(null)}>
          <div className="au-dialog-body">
            <p className="au-dialog-copy">Start an execution with the trigger data below.</p>
            {actionError && <AutomationMessage message={actionError} error />}
            <FormField label="Trigger data (JSON)">
              <Textarea value={triggerData} onChange={(event) => setTriggerData(event.target.value)} rows={5} className="au-code-input" disabled={busy} />
            </FormField>
          </div>
          <div className="au-dialog-footer">
            <AutomationButton disabled={busy} onClick={() => setRun(null)}>Cancel</AutomationButton>
            <AutomationButton primary disabled={busy} onClick={execute}>
              <Play size={14} />{busy ? 'Starting...' : 'Run workflow'}
            </AutomationButton>
          </div>
        </AutomationDialog>
      )}
    </div>
  );
}
