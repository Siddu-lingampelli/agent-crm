import './Crm.css';
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ArrowUpDown,
  Building2,
  CalendarDays,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Filter,
  FolderKanban,
  Grid2X2,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Table as TableIcon,
  Trash2,
  X,
} from 'lucide-react';
import { api, type Project } from './api';
import { useRecordRoute } from './useRecordRoute';
import { useAdminData } from './admin-data';
import {
  AutomationButton as Button,
  AutomationDialog as Dialog,
  AutomationLoading as Loading,
  AutomationMessage as Message,
  AutomationStatus as Status,
} from './AutomationUI';
import { automationDate, useDebouncedSearch } from './automation-data';
import { WorkEditor } from './WorkEditor';
import { RecordFilter, WorkEmpty, WorkPriority, WorkProgress } from './WorkUI';
import { priorities, projectStatuses, useWorkNames, workBatch, workDate } from './work-data';
import { crmActivityLabel, exportCrmPage } from './crm-data';

export function ProjectsPage() {
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [status, setStatus] = useState('');
  const [priority, setPriority] = useState('');
  const [company, setCompany] = useState('');
  const [sort, setSort] = useState('updated_at');
  const [filtersOpen, setFiltersOpen] = useState(true);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [view, setView] = useState<'cards' | 'table'>('table');
  const [selection, setSelection] = useState<Set<string>>(new Set());
  const [editor, setEditor] = useState<{ record: Project | null } | null>(null);
  const [detail, setDetail] = useState<Project | null>(null);
  const [archive, setArchive] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [archiveError, setArchiveError] = useState('');
  const [notice, setNotice] = useState('');
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const resource = useAdminData(
    () =>
      api.projects.list({
        q: search,
        status: status || undefined,
        priority: priority || undefined,
        company_id: company || undefined,
        sort,
        order: sort === 'name' ? 'asc' : 'desc',
        limit: size,
        offset: (page - 1) * size,
      }),
    `projects:${search}:${status}:${priority}:${company}:${sort}:${page}:${size}`,
  );

  const items = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / size));
  const names = useWorkNames('companies', items.map((item) => item.company_id));
  const chosen = items.filter((item) => selection.has(item.id));
  const filtered = !!(query || status || priority || company);
  const activeFilterCount = Number(!!status) + Number(!!priority) + Number(!!company);

  useRecordRoute({
    getRecord: api.projects.get,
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

  function chooseArchive(ids: string[]) {
    setArchiveError('');
    setArchive(ids);
  }

  async function handleImportUpload() {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/projects/import', importFile);
      setNotice('Projects imported successfully.');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      resource.refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  }

  async function confirmArchive() {
    if (busy || !archive.length) return;
    setBusy(true);
    setArchiveError('');
    const result = await workBatch(archive, (id) => api.projects.archive(id));
    setSelection(new Set(result.failed));
    if (result.succeeded.length) {
      setNotice(`${result.succeeded.length} project${result.succeeded.length === 1 ? '' : 's'} archived.`);
      if (result.succeeded.length === items.length && page > 1) setPage((value) => value - 1);
      else resource.refresh();
    }
    if (result.failed.length) {
      setArchive(result.failed);
      setArchiveError(`${result.failed.length} project${result.failed.length === 1 ? '' : 's'} could not be archived. Try again.`);
    } else setArchive([]);
    setBusy(false);
  }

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
          <h1 className="hs-title">Projects</h1>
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
            aria-label="Import projects CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={resource.loading || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh projects"
            aria-label="Refresh projects"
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
            Add project
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Project status views">
        {[
          { value: '', label: 'All projects' },
          ...Object.entries(projectStatuses).map(([value, label]) => ({ value, label })),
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

      <section className="hs-workspace" aria-label="projects records">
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
                  aria-label="Search projects"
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
                  aria-label="Sort projects"
                  value={sort}
                  onChange={(e) => { setSort(e.target.value); resetPage(); }}
                >
                  <option value="updated_at">Recently updated</option>
                  <option value="name">Name (A–Z)</option>
                  <option value="created_at">Recently created</option>
                </select>
                <ChevronDown size={13} className="hs-sort-chevron" />
              </label>
            </div>

            <div className="hs-toolbar-right">
              <div className="hs-view-switch" role="group" aria-label="Project view">
                <button
                  type="button"
                  className={view === 'table' ? 'is-active' : undefined}
                  aria-pressed={view === 'table'}
                  onClick={() => setView('table')}
                  title="Table view"
                  aria-label="Project table"
                >
                  <TableIcon size={14} />
                </button>
                <button
                  type="button"
                  className={view === 'cards' ? 'is-active' : undefined}
                  aria-pressed={view === 'cards'}
                  onClick={() => setView('cards')}
                  title="Cards view"
                  aria-label="Project cards"
                >
                  <Grid2X2 size={14} />
                </button>
              </div>
            </div>
          </div>

          {filtersOpen && (
            <div className="hs-filter-bar">
              <label className="hs-inline-filter">
                <select
                  aria-label="Project priority"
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
                <RecordFilter kind="company" value={company} onChange={(value) => { setCompany(value); resetPage(); }} />
              </div>

              {filtered && (
                <button
                  type="button"
                  className="hs-clear-filters"
                  onClick={() => { setQuery(''); setStatus(''); setPriority(''); setCompany(''); resetPage(); }}
                >
                  Clear filters
                </button>
              )}

              {!!chosen.length && (
                <div className="hs-bulk-bar">
                  <span className="hs-bulk-count">{chosen.length} selected</span>
                  <button type="button" className="hs-bulk-danger" onClick={() => chooseArchive(chosen.map((item) => item.id))}>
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
              title={filtered ? 'No matching projects' : 'No projects yet'}
              description={filtered ? 'Try another search or clear the filters.' : 'Create a project to track its scope, dates, and progress.'}
            >
              {filtered ? (
                <button
                  type="button"
                  className="hs-clear-filters"
                  onClick={() => { setQuery(''); setStatus(''); setPriority(''); setCompany(''); resetPage(); }}
                >
                  Clear filters
                </button>
              ) : (
                <button type="button" className="wm-add-action" onClick={() => setEditor({ record: null })}>
                  <Plus size={15} />Add project
                </button>
              )}
            </WorkEmpty>
          </section>
        ) : view === 'cards' ? (
          <div className="wm-project-grid">
            {items.map((project) => (
              <article className="wm-project-card" key={project.id}>
                <div className="wm-card-top">
                  <span className="wm-project-mark"><FolderKanban size={19} /></span>
                  <Status status={project.status} />
                  <input
                    type="checkbox"
                    aria-label={`Select ${project.name}`}
                    checked={selection.has(project.id)}
                    onChange={() => select(project.id)}
                  />
                </div>
                <button className="wm-project-title" onClick={() => setDetail(project)}>{project.name}</button>
                <p className="wm-project-description">{project.description || 'No description'}</p>
                <div className="wm-project-context">
                  {project.company_id ? (
                    <Link to={`/companies?record=${encodeURIComponent(project.company_id)}`}>
                      {names.data?.[project.company_id] ?? 'Linked company'}
                    </Link>
                  ) : (
                    <span>No company linked</span>
                  )}
                  <WorkPriority value={project.priority} />
                </div>
                <WorkProgress value={project.progress} />
                <div className="wm-project-dates">
                  <CalendarDays size={14} />
                  <span>
                    {project.start_date ? workDate(project.start_date) : 'No start date'}
                    <span> / </span>
                    {project.end_date ? workDate(project.end_date) : 'No end date'}
                  </span>
                </div>
                <div className="wm-project-card-footer">
                  <Link to={`/tasks?project=${encodeURIComponent(project.id)}`}>View tasks</Link>
                  <button onClick={() => setEditor({ record: project })} aria-label={`Edit ${project.name}`}><Pencil size={14} /></button>
                  <button onClick={() => chooseArchive([project.id])} aria-label={`Archive ${project.name}`}><Trash2 size={14} /></button>
                </div>
              </article>
            ))}
          </div>
        ) : (
          <div className="hs-table-wrap">
            <table className="hs-table">
              <thead>
                <tr>
                  <th className="hs-col-check">
                    <input
                      type="checkbox"
                      aria-label="Select all visible projects"
                      checked={!!items.length && chosen.length === items.length}
                      onChange={() => setSelection(chosen.length === items.length ? new Set() : new Set(items.map((item) => item.id)))}
                    />
                  </th>
                  <th>Project name</th>
                  <th>Company</th>
                  <th>Status</th>
                  <th>Priority</th>
                  <th>Progress</th>
                  <th>End date</th>
                  <th>Last activity</th>
                  <th className="hs-col-actions" aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {items.map((project) => {
                  const checked = selection.has(project.id);
                  return (
                    <tr
                      key={project.id}
                      className={checked ? 'is-selected' : undefined}
                      onClick={() => setDetail(project)}
                    >
                      <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          aria-label={`Select ${project.name}`}
                          checked={checked}
                          onChange={() => select(project.id)}
                        />
                      </td>
                      <td>
                        <div className="hs-name-cell">
                          <span className="hs-row-chevron" aria-hidden="true">
                            <ChevronRight size={14} />
                          </span>
                          <div className="hs-name-stack">
                            <button
                              type="button"
                              className="hs-record-link"
                              onClick={(e) => { e.stopPropagation(); setDetail(project); }}
                            >
                              {project.name}
                            </button>
                          </div>
                        </div>
                      </td>
                      <td>
                        {project.company_id ? (
                          <span className="hs-company-cell">
                            <Building2 size={13} />
                            <span className="truncate">{names.data?.[project.company_id] ?? 'Linked company'}</span>
                          </span>
                        ) : (
                          <span className="hs-muted">--</span>
                        )}
                      </td>
                      <td><Status status={project.status} /></td>
                      <td><WorkPriority value={project.priority} /></td>
                      <td><WorkProgress value={project.progress} /></td>
                      <td>{project.end_date ? <span className="hs-tabular">{workDate(project.end_date)}</span> : <span className="hs-muted">--</span>}</td>
                      <td>
                        <time dateTime={project.updated_at} className="hs-activity-time">
                          {crmActivityLabel(project.updated_at)}
                        </time>
                      </td>
                      <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                        <div className="hs-row-actions">
                          <button type="button" onClick={() => setEditor({ record: project })} aria-label={`Edit ${project.name}`} title="Edit project">
                            <Pencil size={13} />
                          </button>
                          <button type="button" className="is-danger" onClick={() => chooseArchive([project.id])} aria-label={`Archive ${project.name}`} title="Archive project">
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

        {!resource.error && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'project' : 'projects'}
              </span>
              {total > 0 && (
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
                    aria-label="Projects per page"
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
                aria-label="Refresh projects"
                onClick={resource.refresh}
                disabled={resource.loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('projects', items, [
                  { key: 'name', label: 'name' },
                  { key: 'description', label: 'description' },
                  { key: 'status', label: 'status' },
                  { key: 'priority', label: 'priority' },
                  { key: 'company_id', label: 'company id' },
                  { key: 'progress', label: 'progress' },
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
          kind="project"
          record={editor.record}
          onClose={() => setEditor(null)}
          onSaved={(keepOpen) => {
            if (!keepOpen) setEditor(null);
            setNotice('Project saved.');
            resource.refresh();
          }}
        />
      )}

      {detail && (
        <Dialog title={detail.name} onClose={() => setDetail(null)}>
          <div className="au-dialog-body">
            <div className="wm-detail-tags">
              <Status status={detail.status} />
              <WorkPriority value={detail.priority} />
            </div>
            {detail.description && <p className="wm-detail-description">{detail.description}</p>}
            <WorkProgress value={detail.progress} />
            <dl className="au-detail-values">
              <div><dt>Company</dt><dd>{detail.company_id ? names.data?.[detail.company_id] ?? 'Linked company' : 'None'}</dd></div>
              <div><dt>Starts</dt><dd>{workDate(detail.start_date)}</dd></div>
              <div><dt>Ends</dt><dd>{workDate(detail.end_date)}</dd></div>
              <div><dt>Updated</dt><dd>{automationDate(detail.updated_at)}</dd></div>
            </dl>
            <Link className="au-button wm-detail-link" to={`/tasks?project=${encodeURIComponent(detail.id)}`}>View project tasks</Link>
          </div>
          <div className="au-dialog-footer">
            <Button onClick={() => { chooseArchive([detail.id]); setDetail(null); }}><Trash2 size={14} />Archive</Button>
            <Button primary onClick={() => { setEditor({ record: detail }); setDetail(null); }}><Pencil size={14} />Edit project</Button>
          </div>
        </Dialog>
      )}

      {!!archive.length && (
        <Dialog
          title={`Archive ${archive.length === 1 ? 'project' : archive.length + ' projects'}?`}
          description="Selected projects will be removed from the project list."
          onClose={() => setArchive([])}
          busy={busy}
        >
          <div className="au-dialog-body wm-archive-confirmation">
            {archiveError && <Message message={archiveError} error />}
            <p className="au-dialog-copy">
              {archive.length === 1
                ? `Are you sure you want to archive "${items.find((item) => item.id === archive[0])?.name ?? 'Selected project'}"? The record will be removed from active views.`
                : `Are you sure you want to archive ${archive.length} selected projects? They will be removed from active views.`}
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
