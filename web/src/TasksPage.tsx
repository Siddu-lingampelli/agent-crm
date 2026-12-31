import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ArrowUpDown,
  CalendarDays,
  Check,
  CheckSquare,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Circle,
  Columns3,
  Filter,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Table as TableIcon,
  Trash2,
  X,
} from 'lucide-react';
import { api, type Task } from './api';
import { useRecordRoute } from './useRecordRoute';
import { useAdminData } from './admin-data';
import {
  AutomationButton as Button,
  AutomationDialog as Dialog,
  AutomationLoading as Loading,
  AutomationMessage as Message,
  AutomationStatus as Status,
} from './AutomationUI';
import { automationDate, errorMessage, useDebouncedSearch } from './automation-data';
import { WorkEditor } from './WorkEditor';
import { RecordFilter, WorkEmpty, WorkPriority } from './WorkUI';
import { crmActivityLabel, exportCrmPage } from './crm-data';
import { recordUrl } from './dashboard-data';
import { isOverdue, loadWorkBoard, priorities, taskStatuses, useWorkNames, useWorkToday, workBatch, workDate } from './work-data';

export function TasksPage() {
  const [params, setParams] = useSearchParams();
  const project = params.get('project') ?? '';
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [status, setStatus] = useState('');
  const [priority, setPriority] = useState('');
  const scope: 'all' | 'today' | 'overdue' = params.get('scope') === 'today' ? 'today' : params.get('scope') === 'overdue' ? 'overdue' : 'all';

  function setScope(value: 'all' | 'today' | 'overdue') {
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      if (value === 'all') next.delete('scope');
      else next.set('scope', value);
      return next;
    });
  }

  const [sort, setSort] = useState('due_date');
  const [filtersOpen, setFiltersOpen] = useState(true);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [view, setView] = useState<'list' | 'board'>('list');
  const [selection, setSelection] = useState<Set<string>>(new Set());
  const [editor, setEditor] = useState<{ record: Task | null; status?: string } | null>(null);
  const [detail, setDetail] = useState<Task | null>(null);
  const [archive, setArchive] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<Set<string>>(new Set());
  const [error, setError] = useState('');
  const [archiveError, setArchiveError] = useState('');
  const [notice, setNotice] = useState('');
  const [dragging, setDragging] = useState('');
  const [dropTarget, setDropTarget] = useState('');
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const today = useWorkToday();

  const filters = {
    q: search,
    status: status || undefined,
    priority: priority || undefined,
    project_id: project || undefined,
    due_before: scope === 'overdue' ? today : undefined,
    due_on: scope === 'today' ? today : undefined,
    sort,
    order: sort === 'due_date' || sort === 'title' ? 'asc' : 'desc',
  };

  const resource = useAdminData(
    () =>
      view === 'board'
        ? loadWorkBoard((offset) => api.tasks.list({ ...filters, limit: 200, offset }))
        : api.tasks.list({ ...filters, limit: size, offset: (page - 1) * size }),
    `tasks:${search}:${status}:${priority}:${project}:${scope}:${today}:${sort}:${page}:${size}:${view}`,
  );

  const items = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / size));
  const names = useWorkNames('projects', items.map((item) => item.project_id));
  const chosen = items.filter((item) => selection.has(item.id));
  const actionable = chosen.filter((item) => !['completed', 'cancelled'].includes(item.status));
  const filtered = !!(query || status || priority || project || scope !== 'all');
  const activeFilterCount = Number(!!status) + Number(!!priority) + Number(!!project) + Number(scope !== 'all');

  useRecordRoute({
    getRecord: api.tasks.get,
    onCreate: () => setEditor({ record: null }),
    onRecord: (record) => setEditor({ record }),
    onError: setError,
  });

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

  function resetPage() {
    setPage(1);
    setSelection(new Set());
  }

  function select(id: string) {
    setSelection((previous) => {
      const next = new Set(previous);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function setProject(value: string) {
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      if (value) next.set('project', value);
      else next.delete('project');
      return next;
    });
    resetPage();
  }

  function chooseArchive(ids: string[]) {
    setArchiveError('');
    setArchive(ids);
  }

  async function handleImportUpload() {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/tasks/import', importFile);
      setNotice('Tasks imported successfully.');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      resource.refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  }

  async function changeStatus(task: Task, next: string) {
    if (pending.has(task.id) || busy || task.status === next) return;
    setPending((previous) => new Set(previous).add(task.id));
    setError('');
    try {
      if (next === 'completed') await api.tasks.complete(task.id);
      else await api.tasks.update(task.id, { status: next });
      setNotice(next === 'completed' ? 'Task completed.' : 'Task status updated.');
      resource.refresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPending((previous) => {
        const updated = new Set(previous);
        updated.delete(task.id);
        return updated;
      });
    }
  }

  async function bulkComplete() {
    if (busy || !actionable.length) return;
    setBusy(true);
    setError('');
    const result = await workBatch(actionable.map((item) => item.id), (id) => api.tasks.complete(id));
    setSelection(new Set(result.failed));
    if (result.succeeded.length) {
      setNotice(`${result.succeeded.length} tasks completed.`);
      resource.refresh();
    }
    if (result.failed.length) setError(`${result.failed.length} tasks could not be completed. Their selection has been kept.`);
    setBusy(false);
  }

  async function confirmArchive() {
    if (busy || !archive.length) return;
    setBusy(true);
    setArchiveError('');
    const result = await workBatch(archive, (id) => api.tasks.archive(id));
    setSelection(new Set(result.failed));
    if (result.succeeded.length) {
      setNotice(`${result.succeeded.length} task${result.succeeded.length === 1 ? '' : 's'} archived.`);
      if (view === 'list' && result.succeeded.length === items.length && page > 1) setPage((value) => value - 1);
      else resource.refresh();
    }
    if (result.failed.length) {
      setArchive(result.failed);
      setArchiveError(`${result.failed.length} tasks could not be archived. Try again.`);
    } else setArchive([]);
    setBusy(false);
  }

  const completion = (task: Task) => (
    <button
      className={`wm-completion${task.status === 'completed' ? ' is-completed' : ''}`}
      aria-label={task.status === 'completed' ? `${task.title} completed` : `Complete ${task.title}`}
      disabled={busy || pending.has(task.id) || ['completed', 'cancelled'].includes(task.status)}
      onClick={(e) => { e.stopPropagation(); void changeStatus(task, 'completed'); }}
    >
      {task.status === 'completed' ? <Check size={13} /> : <Circle size={16} />}
    </button>
  );

  const projectLink = (task: Task) =>
    task.project_id ? (
      <Link className="wm-task-project" to={`/projects?record=${encodeURIComponent(task.project_id)}`} onClick={(e) => e.stopPropagation()}>
        {names.data?.[task.project_id] ?? 'Linked project'}
      </Link>
    ) : (
      <span className="hs-muted">--</span>
    );

  const due = (task: Task) => (
    <span className={`wm-task-due${isOverdue(task.due_date, task.status, today) ? ' is-overdue' : ''}`}>
      <CalendarDays size={12} />
      {task.due_date ? workDate(task.due_date) : 'No due date'}
      {isOverdue(task.due_date, task.status, today) && <small>Overdue</small>}
    </span>
  );

  const columns = [
    ...Object.entries(taskStatuses),
    ...[...new Set(items.map((item) => item.status))].filter((value) => !(value in taskStatuses)).map((value) => [value, value]),
  ];

  return (
    <div className="crm-area work-area hs-crm-page">
      <input
        type="file"
        ref={fileInputRef}
        accept=".csv"
        className="sr-only"
        tabIndex={-1}
        aria-hidden="true"
        onChange={(event) => setImportFile(event.target.files?.[0] || null)}
        disabled={importing}
      />

      <header className="hs-header">
        <div className="hs-title-group">
          <h1 className="hs-title">Tasks</h1>
          <span className="hs-title-count">{total.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          {importFile && (
            <div className="hs-import-chip">
              <span className="truncate">{importFile.name}</span>
              <button type="button" className="hs-import-upload" onClick={() => void handleImportUpload()} disabled={importing}>
                {importing ? <Loader2 size={12} className="loading-spinner" /> : 'Upload CSV'}
              </button>
              <button type="button" className="hs-icon-dismiss" aria-label="Cancel file" onClick={() => { setImportFile(null); if (fileInputRef.current) fileInputRef.current.value = ''; }}>
                <X size={13} />
              </button>
            </div>
          )}
          <button
            type="button"
            className="hs-circle-btn"
            title="Import CSV"
            aria-label="Import tasks CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={resource.loading || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh tasks"
            aria-label="Refresh tasks"
            onClick={resource.refresh}
            disabled={resource.loading}
          >
            <RefreshCw size={15} />
          </button>
          <button
            type="button"
            className="hs-primary-cta"
            onClick={() => setEditor({ record: null })}
          >
            <Plus size={15} />
            Add task
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Task status views">
        {[
          { value: '', label: 'All tasks' },
          ...Object.entries(taskStatuses).map(([value, label]) => ({ value, label })),
        ].map((tab) => {
          const active = status === tab.value;
          return (
            <button
              key={tab.value || 'all'}
              type="button"
              className={active ? 'is-active' : undefined}
              aria-pressed={active}
              onClick={() => { setStatus(tab.value); resetPage(); }}
            >
              <TableIcon size={13} />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </nav>

      {notice && <Message message={notice} onClose={() => setNotice('')} />}
      {error && <Message message={error} error onClose={() => setError('')} />}

      <section className="hs-workspace" aria-label="tasks records">
        <div className="hs-toolbar">
          <div className="hs-toolbar-primary">
            <div className="hs-toolbar-left">
              <div className="hs-search-box">
                <Search size={14} className="hs-search-icon" />
                <input
                  ref={searchInputRef}
                  type="search"
                  value={query}
                  onChange={(e) => { setQuery(e.target.value); resetPage(); }}
                  placeholder="Search ( / )"
                  aria-label="Search tasks"
                />
              </div>

              <button
                type="button"
                className={`hs-pill-btn${filtersOpen || activeFilterCount > 0 ? ' is-active' : ''}`}
                onClick={() => setFiltersOpen((open) => !open)}
                aria-expanded={filtersOpen}
              >
                <Filter size={13} />
                <span>Filter</span>
                {activeFilterCount > 0 && <span className="hs-filter-badge">{activeFilterCount}</span>}
              </button>

              <label className="hs-sort-pill">
                <ArrowUpDown size={13} />
                <span>Sort by</span>
                <select
                  aria-label="Sort tasks"
                  value={sort}
                  onChange={(e) => { setSort(e.target.value); resetPage(); }}
                >
                  <option value="due_date">Due date</option>
                  <option value="updated_at">Recently updated</option>
                  <option value="title">Title (A–Z)</option>
                </select>
                <ChevronDown size={13} className="hs-sort-chevron" />
              </label>
            </div>

            <div className="hs-toolbar-right">
              <div className="hs-view-switch" role="group" aria-label="Task view">
                <button
                  type="button"
                  className={view === 'list' ? 'is-active' : undefined}
                  aria-pressed={view === 'list'}
                  onClick={() => { setView('list'); resetPage(); }}
                  title="Table view"
                  aria-label="Task list"
                >
                  <TableIcon size={14} />
                </button>
                <button
                  type="button"
                  className={view === 'board' ? 'is-active' : undefined}
                  aria-pressed={view === 'board'}
                  onClick={() => { setView('board'); resetPage(); }}
                  title="Board view"
                  aria-label="Task board"
                >
                  <Columns3 size={14} />
                </button>
              </div>
            </div>
          </div>

          {filtersOpen && (
            <div className="hs-filter-bar">
              <label className="hs-inline-filter">
                <select
                  aria-label="Due date"
                  value={scope}
                  onChange={(e) => { setScope(e.target.value as 'all' | 'today' | 'overdue'); resetPage(); }}
                >
                  <option value="all">Due date</option>
                  <option value="today">Due today</option>
                  <option value="overdue">Overdue</option>
                </select>
                <ChevronDown size={13} />
              </label>

              <label className="hs-inline-filter">
                <select
                  aria-label="Task priority"
                  value={priority}
                  onChange={(e) => { setPriority(e.target.value); resetPage(); }}
                >
                  <option value="">Priority</option>
                  {Object.entries(priorities).map(([value, label]) => (
                    <option key={value} value={value}>{label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>

              <div className="hs-inline-filter">
                <RecordFilter kind="project" value={project} onChange={setProject} />
              </div>

              {filtered && (
                <button
                  type="button"
                  className="hs-clear-filters"
                  onClick={() => { setQuery(''); setStatus(''); setPriority(''); setProject(''); setScope('all'); resetPage(); }}
                >
                  Clear filters
                </button>
              )}

              {!!chosen.length && view === 'list' && (
                <div className="hs-bulk-bar">
                  <span className="hs-bulk-count">{chosen.length} selected</span>
                  <button
                    type="button"
                    className="hs-import-upload"
                    onClick={bulkComplete}
                    disabled={busy || !actionable.length}
                  >
                    <CheckSquare size={12} style={{ display: 'inline', marginRight: 4 }} />
                    Complete
                  </button>
                  <button type="button" className="hs-bulk-danger" disabled={busy} onClick={() => chooseArchive(chosen.map((item) => item.id))}>
                    Archive
                  </button>
                  <button type="button" className="hs-bulk-clear" onClick={() => setSelection(new Set())}>
                    Clear
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        {resource.error && <Message message={resource.error} error onRetry={resource.refresh} />}

        {resource.loading && !resource.data ? (
          <section className="au-panel"><Loading /></section>
        ) : resource.error && !resource.data ? null : !items.length ? (
          <section className="au-panel">
            <WorkEmpty
              title={filtered ? 'No matching tasks' : 'No tasks yet'}
              description={filtered ? 'Try another search or clear the filters.' : 'Create a task and assign its next action.'}
            >
              {filtered ? (
                <button
                  type="button"
                  className="hs-clear-filters"
                  onClick={() => { setQuery(''); setStatus(''); setPriority(''); setProject(''); setScope('all'); resetPage(); }}
                >
                  Clear filters
                </button>
              ) : (
                <button type="button" className="wm-add-action" onClick={() => setEditor({ record: null })}>
                  <Plus size={15} />Add task
                </button>
              )}
            </WorkEmpty>
          </section>
        ) : view === 'list' ? (
          <div className="hs-table-wrap">
            <table className="hs-table">
              <thead>
                <tr>
                  <th className="hs-col-check">
                    <input
                      type="checkbox"
                      aria-label="Select all visible tasks"
                      checked={!!items.length && chosen.length === items.length}
                      onChange={() => setSelection(chosen.length === items.length ? new Set() : new Set(items.map((item) => item.id)))}
                    />
                  </th>
                  <th>Task</th>
                  <th>Project</th>
                  <th>Status</th>
                  <th>Priority</th>
                  <th>Due date</th>
                  <th>Last activity</th>
                  <th className="hs-col-actions" aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {items.map((task) => {
                  const checked = selection.has(task.id);
                  return (
                    <tr
                      key={task.id}
                      className={`${checked ? 'is-selected ' : ''}${task.status === 'completed' ? 'wm-task-completed' : ''}`}
                      onClick={() => setDetail(task)}
                    >
                      <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          checked={checked}
                          aria-label={`Select ${task.title}`}
                          onChange={() => select(task.id)}
                        />
                      </td>
                      <td>
                        <div className="hs-name-cell">
                          {completion(task)}
                          <div className="hs-name-stack">
                            <button
                              type="button"
                              className="hs-record-link"
                              onClick={(e) => { e.stopPropagation(); setDetail(task); }}
                            >
                              {task.title}
                            </button>
                            {task.description && <span className="hs-subline truncate" style={{ maxWidth: 260 }}>{task.description}</span>}
                          </div>
                        </div>
                      </td>
                      <td>{projectLink(task)}</td>
                      <td><Status status={task.status} /></td>
                      <td><WorkPriority value={task.priority} /></td>
                      <td>{due(task)}</td>
                      <td>
                        <time dateTime={task.updated_at} className="hs-activity-time">
                          {crmActivityLabel(task.updated_at)}
                        </time>
                      </td>
                      <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                        <div className="hs-row-actions">
                          <button type="button" onClick={() => setEditor({ record: task })} aria-label={`Edit ${task.title}`} disabled={busy || pending.has(task.id)} title="Edit task">
                            <Pencil size={13} />
                          </button>
                          <button type="button" className="is-danger" onClick={() => chooseArchive([task.id])} aria-label={`Archive ${task.title}`} disabled={busy || pending.has(task.id)} title="Archive task">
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
        ) : (
          <section className="au-panel wm-board-panel">
            <div className="au-panel-heading">
              <div><h2>Task board</h2><p>Drag a task between columns or use its status menu.</p></div>
              <span className="au-count">All {resource.data?.total} matching tasks</span>
            </div>
            <div className="wm-board-scroll">
              <div className="wm-task-board">
                {columns.map(([value, label]) => (
                  <section
                    key={value}
                    aria-label={label}
                    className={`wm-board-column${dropTarget === value ? ' is-drop-target' : ''}`}
                    onDragOver={(e) => { e.preventDefault(); setDropTarget(value); }}
                    onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setDropTarget(''); }}
                    onDrop={(e) => {
                      e.preventDefault();
                      const task = items.find((item) => item.id === e.dataTransfer.getData('text/plain'));
                      setDropTarget('');
                      setDragging('');
                      if (task) void changeStatus(task, value);
                    }}
                  >
                    <div className="wm-board-column-heading">
                      <span><i />{label}</span>
                      <small>{items.filter((task) => task.status === value).length}</small>
                      <button aria-label={`Create task in ${label}`} onClick={() => setEditor({ record: null, status: value })}><Plus size={14} /></button>
                    </div>
                    <div className="wm-board-cards">
                      {items.filter((task) => task.status === value).map((task) => (
                        <article
                          draggable={!busy && !pending.has(task.id)}
                          onDragStart={(e) => { e.dataTransfer.setData('text/plain', task.id); e.dataTransfer.effectAllowed = 'move'; setDragging(task.id); }}
                          onDragEnd={() => { setDragging(''); setDropTarget(''); }}
                          key={task.id}
                          className={`wm-task-card${dragging === task.id ? ' is-dragging' : ''}`}
                        >
                          <div className="wm-task-card-top">
                            {completion(task)}
                            <WorkPriority value={task.priority} />
                            <button onClick={() => setEditor({ record: task })} aria-label={`Edit ${task.title}`} disabled={busy || pending.has(task.id)}><Pencil size={14} /></button>
                          </div>
                          <button className="wm-task-card-title" onClick={() => setDetail(task)}>{task.title}</button>
                          {projectLink(task)}
                          <div className="wm-task-card-due">{due(task)}</div>
                          <label className="wm-board-status">
                            <span className="au-sr-only">Move {task.title}</span>
                            <select value={task.status} onChange={(e) => void changeStatus(task, e.target.value)} disabled={busy || pending.has(task.id)} aria-label={`Move ${task.title}`}>
                              {columns.map(([state, name]) => <option key={state} value={state}>{name}</option>)}
                            </select>
                          </label>
                        </article>
                      ))}
                      {!items.some((task) => task.status === value) && <p className="wm-column-empty">No tasks</p>}
                    </div>
                  </section>
                ))}
              </div>
            </div>
          </section>
        )}

        {!resource.error && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'task' : 'tasks'}
              </span>
              {view === 'list' && total > 0 && (
                <div className="hs-pager">
                  <button
                    type="button"
                    onClick={() => { setPage(page - 1); setSelection(new Set()); }}
                    disabled={resource.loading || page <= 1}
                    aria-label="Previous page"
                  >
                    <ChevronLeft size={14} />
                  </button>
                  <span>Page {page} of {totalPages}</span>
                  <button
                    type="button"
                    onClick={() => { setPage(page + 1); setSelection(new Set()); }}
                    disabled={resource.loading || page >= totalPages}
                    aria-label="Next page"
                  >
                    <ChevronRight size={14} />
                  </button>
                  <select
                    value={size}
                    onChange={(e) => { setSize(Number(e.target.value)); resetPage(); }}
                    disabled={resource.loading}
                    aria-label="Tasks per page"
                  >
                    {[12, 25, 50, 100].map((val) => (
                      <option key={val} value={val}>{val} per page</option>
                    ))}
                  </select>
                </div>
              )}
            </div>

            <div className="hs-footer-right">
              <button
                type="button"
                className="hs-footer-icon-btn"
                title="Refresh"
                aria-label="Refresh tasks"
                onClick={resource.refresh}
                disabled={resource.loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('tasks', items, [
                  { key: 'title', label: 'title' },
                  { key: 'description', label: 'description' },
                  { key: 'status', label: 'status' },
                  { key: 'priority', label: 'priority' },
                  { key: 'due_date', label: 'due date' },
                  { key: 'project_id', label: 'project id' },
                ])}
                disabled={resource.loading || !items.length}
              >
                <ArrowDownToLine size={14} />
                Export
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => fileInputRef.current?.click()}
                disabled={resource.loading || importing}
              >
                <ArrowUpFromLine size={14} />
                Import
              </button>
            </div>
          </footer>
        )}
      </section>

      {editor && (
        <WorkEditor
          kind="task"
          record={editor.record}
          projectId={project}
          initialStatus={editor.status}
          onClose={() => setEditor(null)}
          onSaved={(keepOpen) => {
            if (!keepOpen) setEditor(null);
            setNotice('Task saved.');
            resource.refresh();
          }}
        />
      )}

      {detail && (
        <Dialog title={detail.title} onClose={() => setDetail(null)}>
          <div className="au-dialog-body">
            <div className="wm-detail-tags">
              <Status status={detail.status} />
              <WorkPriority value={detail.priority} />
            </div>
            {detail.description && <p className="wm-detail-description">{detail.description}</p>}
            <dl className="au-detail-values">
              <div><dt>Project</dt><dd>{projectLink(detail)}</dd></div>
              <div><dt>Due</dt><dd>{workDate(detail.due_date)}</dd></div>
              {detail.status === 'completed' && <div><dt>Completed</dt><dd>{automationDate(detail.completed_at)}</dd></div>}
              <div><dt>Updated</dt><dd>{automationDate(detail.updated_at)}</dd></div>
              {detail.related_id && (
                <div>
                  <dt>Related record</dt>
                  <dd>
                    {recordUrl(detail.related_type, detail.related_id) ? (
                      <Link className="hs-record-link" to={recordUrl(detail.related_type, detail.related_id)!}>
                        {detail.related_type} / {detail.related_id}
                      </Link>
                    ) : (
                      `${detail.related_type} / ${detail.related_id}`
                    )}
                  </dd>
                </div>
              )}
            </dl>
          </div>
          <div className="au-dialog-footer">
            <Button onClick={() => { chooseArchive([detail.id]); setDetail(null); }}><Trash2 size={14} />Archive</Button>
            <Button primary onClick={() => { setEditor({ record: detail }); setDetail(null); }}><Pencil size={14} />Edit task</Button>
          </div>
        </Dialog>
      )}

      {!!archive.length && (
        <Dialog
          title={`Archive ${archive.length === 1 ? 'task' : archive.length + ' tasks'}?`}
          description="Selected tasks will be removed from the task list."
          onClose={() => setArchive([])}
          busy={busy}
        >
          <div className="au-dialog-body wm-archive-confirmation">
            {archiveError && <Message message={archiveError} error />}
            <p className="au-dialog-copy">
              {archive.length === 1
                ? `Are you sure you want to archive "${items.find((item) => item.id === archive[0])?.title ?? 'Selected task'}"? The record will be removed from active views.`
                : `Are you sure you want to archive ${archive.length} selected tasks? They will be removed from active views.`}
            </p>
          </div>
          <div className="au-dialog-footer">
            <Button disabled={busy} onClick={() => setArchive([])}>Cancel</Button>
            <Button className="wm-archive-confirm" primary disabled={busy} onClick={confirmArchive}>
              {busy ? 'Archiving...' : 'Archive'}
            </Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
