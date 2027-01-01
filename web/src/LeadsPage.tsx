import { crmActivityLabel, crmMoney, exportCrmPage } from './crm-data';
import { CrmState, CrmDialog as Modal } from './CrmUI';
import { workBatch, workDate } from './work-data';
import { useRecordRoute } from './useRecordRoute';
import { useState, useEffect, useCallback, useRef, useMemo } from 'react';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ArrowUpDown,
  Building2,
  Calendar,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronsRight,
  ExternalLink,
  Filter,
  Kanban as KanbanIcon,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Table as TableIcon,
  Trash2,
  X,
} from 'lucide-react';
import { api, ApiError, Lead, LeadCreateInput, LeadConvertInput, type PipelineChoice } from './api';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog, getStatusBadge, Button, Avatar, KanbanBoard } from './components';
import { useToastActions } from './ToastContext';

const DEFAULT_PAGE_SIZE = 25;

type SortKey = 'updated_desc' | 'name_asc' | 'value_desc' | 'score_desc' | 'follow_up_asc';

const statusOptions = [
  { value: 'new', label: 'New' },
  { value: 'qualified', label: 'Qualified' },
  { value: 'proposal', label: 'Proposal' },
  { value: 'negotiation', label: 'Negotiation' },
  { value: 'won', label: 'Won' },
  { value: 'lost', label: 'Lost' },
];

const priorityOptions = [
  { value: 'low', label: 'Low' },
  { value: 'medium', label: 'Medium' },
  { value: 'high', label: 'High' },
];

const sourceOptions = [
  { value: 'website', label: 'Website' },
  { value: 'referral', label: 'Referral' },
  { value: 'cold_call', label: 'Cold Call' },
  { value: 'email', label: 'Email' },
  { value: 'social', label: 'Social Media' },
  { value: 'event', label: 'Event' },
  { value: 'other', label: 'Other' },
];

const sortOptions: { value: SortKey; label: string }[] = [
  { value: 'updated_desc', label: 'Recently updated' },
  { value: 'name_asc', label: 'Name (A–Z)' },
  { value: 'value_desc', label: 'Highest value' },
  { value: 'score_desc', label: 'Highest score' },
  { value: 'follow_up_asc', label: 'Follow-up date' },
];

export function LeadsPage() {
  const { success, error: toastError } = useToastActions();
  const [leads, setLeads] = useState<Lead[]>([]);
  const [pipelines, setPipelines] = useState<PipelineChoice[]>([]);
  const [conversionError, setConversionError] = useState('');
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [query, setQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  useEffect(() => {
    const id = window.setTimeout(() => setDebouncedQuery(query), 200);
    return () => window.clearTimeout(id);
  }, [query]);
  const [statusFilter, setStatusFilter] = useState('');
  const [sourceFilter, setSourceFilter] = useState('');
  const [priorityFilter, setPriorityFilter] = useState('');
  const [sortBy, setSortBy] = useState<SortKey>('updated_desc');
  const [filtersOpen, setFiltersOpen] = useState(true);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const requestSequence = useRef(0);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);

  const [modalOpen, setModalOpen] = useState(false);
  const [editingLead, setEditingLead] = useState<Lead | null>(null);
  const [formData, setFormData] = useState<LeadCreateInput>({
    display_name: '', first_name: '', last_name: '', email: '', phone: '',
    company_name: '', company_id: '', job_title: '', status: 'new',
    source: 'website', owner_id: '', priority: 'medium',
    estimated_value: 0, currency: 'USD', lead_score: 0,
    expected_close: '', follow_up_date: '', tags: [],
    custom_fields: {}, description: '', qualification: '',
  });
  const [formErrors, setFormErrors] = useState<Partial<LeadCreateInput>>({});
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<Lead | null>(null);
  const [convertModalOpen, setConvertModalOpen] = useState(false);
  const [convertingLead, setConvertingLead] = useState<Lead | null>(null);
  const [convertData, setConvertData] = useState<LeadConvertInput>({
    contact_id: '', company_id: '', deal_name: '', pipeline_id: '',
    stage_id: '', amount: 0, currency: 'USD', expected_close: '',
  });
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [viewMode, setViewMode] = useState<'table' | 'kanban'>('table');

  useEffect(() => { setSelectedIds(new Set()); }, [query, statusFilter, sourceFilter, priorityFilter, page, pageSize]);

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

  const fetchLeads = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setLoadError('');
    try {
      const sortMap: Record<SortKey, { sort: string; order: 'asc' | 'desc' }> = {
        updated_desc: { sort: 'updated_at', order: 'desc' },
        name_asc: { sort: 'display_name', order: 'asc' },
        value_desc: { sort: 'estimated_value', order: 'desc' },
        score_desc: { sort: 'lead_score', order: 'desc' },
        follow_up_asc: { sort: 'follow_up_date', order: 'asc' },
      };
      const sortCfg = sortMap[sortBy];
      const response = await api.leads.list({
        q: debouncedQuery,
        status: statusFilter || undefined,
        source: sourceFilter || undefined,
        priority: priorityFilter || undefined,
        limit: pageSize,
        offset: (page - 1) * pageSize,
        sort: sortCfg.sort,
        order: sortCfg.order,
      });
      if (sequence !== requestSequence.current) return;
      if (page > Math.max(1, Math.ceil(response.total / pageSize))) { setPage(Math.max(1, Math.ceil(response.total / pageSize))); return; }
      setLeads(response.items ?? []);
      setTotal(response.total);
    } catch {
      if (sequence !== requestSequence.current) return;
      setLoadError('Failed to load leads');
      setLeads([]);
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [debouncedQuery, statusFilter, sourceFilter, priorityFilter, sortBy, page, pageSize]);

  useEffect(() => { void fetchLeads(); }, [fetchLeads]);
  useEffect(() => {
    let active = true;
    api.get<{ items: PipelineChoice[] }>('/pipelines').then(result => { if (active) setPipelines(result.items ?? []); }).catch(() => { if (active) setConversionError('Could not load pipelines. Refresh the page to retry.'); });
    return () => { active = false; };
  }, []);

  const sortedLeads = useMemo(() => {
    const items = [...leads];
    if (sortBy === 'name_asc') {
      items.sort((a, b) => a.display_name.localeCompare(b.display_name));
    } else if (sortBy === 'value_desc') {
      items.sort((a, b) => (b.estimated_value ?? 0) - (a.estimated_value ?? 0));
    } else if (sortBy === 'score_desc') {
      items.sort((a, b) => (b.lead_score ?? 0) - (a.lead_score ?? 0));
    } else if (sortBy === 'follow_up_asc') {
      items.sort((a, b) => (a.follow_up_date || '9999').localeCompare(b.follow_up_date || '9999'));
    } else {
      items.sort((a, b) => (b.updated_at || '').localeCompare(a.updated_at || ''));
    }
    return items;
  }, [leads, sortBy]);

  const handleCreate = () => {
    setEditingLead(null);
    setFormData({
      display_name: '', first_name: '', last_name: '', email: '', phone: '',
      company_name: '', company_id: '', job_title: '', status: 'new',
      source: 'website', owner_id: '', priority: 'medium',
      estimated_value: 0, currency: 'USD', lead_score: 0,
      expected_close: '', follow_up_date: '', tags: [],
      custom_fields: {}, description: '', qualification: '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleEdit = (lead: Lead) => {
    setEditingLead(lead);
    setFormData({
      display_name: lead.display_name, first_name: lead.first_name,
      last_name: lead.last_name, email: lead.email, phone: lead.phone || '',
      company_name: lead.company_name || '', company_id: lead.company_id || '',
      job_title: lead.job_title || '', status: lead.status,
      source: lead.source, owner_id: lead.owner_id || '',
      priority: lead.priority, estimated_value: lead.estimated_value || 0,
      currency: lead.currency, lead_score: lead.lead_score || 0,
      expected_close: lead.expected_close?.slice(0, 10) || '', follow_up_date: lead.follow_up_date?.slice(0, 10) || '',
      tags: lead.tags || [], custom_fields: lead.custom_fields || {},
      description: lead.description || '', qualification: lead.qualification || '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleConvert = (lead: Lead) => {
    const pipeline = pipelines.find(item => item.is_default) || pipelines[0];
    setConvertingLead(lead);
    setConvertData({
      contact_id: '', company_id: lead.company_id || '',
      deal_name: `${lead.company_name || lead.display_name} - Deal`,
      pipeline_id: pipeline?.id || '', stage_id: pipeline?.stages[0]?.id || '', amount: lead.estimated_value || 0,
      currency: lead.currency,
      expected_close: lead.expected_close?.slice(0, 10) || new Date(Date.now() + 30 * 24 * 60 * 60 * 1000).toISOString().split('T')[0],
    });
    if (pipelines.length) setConversionError('');
    setModalOpen(false);
    setConvertModalOpen(true);
  };

  const handleDelete = (lead: Lead) => setDeleteConfirm(lead);

  const confirmDelete = async () => {
    if (!deleteConfirm) return;
    setSubmitLoading(true);
    try {
      await api.leads.archive(deleteConfirm.id);
      success('Lead archived successfully');
      fetchLeads();
    } catch {
      toastError('Failed to archive lead');
    } finally {
      setSubmitLoading(false);
      setDeleteConfirm(null);
    }
  };

  const handleBulkArchive = async () => {
    if (submitLoading) return;
    setSubmitLoading(true);
    try {
      const result = await workBatch([...selectedIds], api.leads.archive);
      setSelectedIds(new Set(result.failed));
      if (result.failed.length) {
        toastError(result.succeeded.length + ' archived; ' + result.failed.length + ' failed. Retry the selected records.');
      } else {
        success(result.succeeded.length + ' archived successfully');
      }
      await fetchLeads();
    } finally { setSubmitLoading(false); }
  };

  const handleImportUpload = async () => {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/leads/import', importFile);
      success('Leads imported successfully');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      await fetchLeads();
    } catch (error) {
      toastError(error instanceof Error ? error.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  };

  const validateForm = () => {
    const errors: Partial<LeadCreateInput> = {};
    if (!formData.first_name.trim()) errors.first_name = 'First name is required';
    if (!formData.last_name.trim()) errors.last_name = 'Last name is required';
    if (!formData.email.trim()) errors.email = 'Email is required';
    else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) errors.email = 'Invalid email format';
    setFormErrors(errors);
    if (Object.keys(errors).length > 0) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"], [role="dialog"] [aria-invalid="true"]')?.focus());
      return false;
    }
    return true;
  };

  const resetLeadForm = () => {
    setFormData({
      display_name: '', first_name: '', last_name: '', email: '', phone: '',
      company_name: '', company_id: '', job_title: '', status: 'new',
      source: 'website', owner_id: '', priority: 'medium',
      estimated_value: 0, currency: 'USD', lead_score: 0,
      expected_close: '', follow_up_date: '', tags: [],
      custom_fields: {}, description: '', qualification: '',
    });
    setFormErrors({});
  };

  const handleSubmit = async (addAnother = false) => {
    if (!validateForm()) return;
    setSubmitLoading(true);
    try {
      const leadData = {
        ...formData,
        display_name: formData.display_name.trim() || `${formData.first_name.trim()} ${formData.last_name.trim()}`.trim(),
      };
      if (editingLead) {
        await api.leads.update(editingLead.id, leadData);
        success('Lead updated successfully');
        setModalOpen(false);
      } else {
        await api.leads.create(leadData);
        success('Lead created successfully');
        if (addAnother) resetLeadForm();
        else setModalOpen(false);
      }
      fetchLeads();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) toastError(err.message);
      else toastError('Failed to save lead');
    } finally {
      setSubmitLoading(false);
    }
  };

  const handleConvertSubmit = async () => {
    if (!convertingLead) return;
    if (!convertData.deal_name.trim() || !convertData.pipeline_id || !convertData.stage_id || !convertData.expected_close || !Number.isFinite(convertData.amount) || convertData.amount < 0) {
      setConversionError('Choose a pipeline and stage, enter a deal name, close date, and a valid amount.');
      return;
    }
    setConversionError('');
    setSubmitLoading(true);
    try {
      await api.leads.convert(convertingLead.id, convertData);
      success('Lead converted successfully');
      setConvertModalOpen(false);
      fetchLeads();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) toastError(err.message);
      else toastError('Failed to convert lead');
    } finally {
      setSubmitLoading(false);
    }
  };

  const hasActiveFilters = !!statusFilter || !!sourceFilter || !!priorityFilter;
  const activeFilterCount = Number(!!statusFilter) + Number(!!sourceFilter) + Number(!!priorityFilter);

  const clearFilters = () => {
    setStatusFilter('');
    setSourceFilter('');
    setPriorityFilter('');
    setQuery('');
    setPage(1);
  };

  const allVisibleSelected = sortedLeads.length > 0 && sortedLeads.every((l) => selectedIds.has(l.id));
  const toggleSelectAll = () => {
    if (allVisibleSelected) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(new Set(sortedLeads.map((l) => l.id)));
    }
  };

  const toggleRowSelection = (id: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  const kanbanColumns = [
    { id: 'new', title: 'New', color: 'var(--color-info)', items: sortedLeads.filter(l => l.status === 'new') },
    { id: 'qualified', title: 'Qualified', color: 'var(--color-orange)', items: sortedLeads.filter(l => l.status === 'qualified') },
    { id: 'proposal', title: 'Proposal', color: 'var(--color-warning)', items: sortedLeads.filter(l => l.status === 'proposal') },
    { id: 'negotiation', title: 'Negotiation', color: 'var(--color-muted-2)', items: sortedLeads.filter(l => l.status === 'negotiation') },
    { id: 'won', title: 'Won', color: 'var(--color-success)', items: sortedLeads.filter(l => l.status === 'won') },
    { id: 'lost', title: 'Lost', color: 'var(--color-error)', items: sortedLeads.filter(l => l.status === 'lost') },
  ];

  useRecordRoute({ getRecord: api.leads.get, onCreate: handleCreate, onRecord: handleEdit, onError: message => toastError(message) });

  return (
    <div className="crm-area crm-leads hs-crm-page">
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
          <h1 className="hs-title">Leads</h1>
          <span className="hs-title-count">{total.toLocaleString()}</span>
        </div>

        <div className="hs-header-actions">
          {importFile && (
            <div className="hs-import-chip">
              <span className="truncate">{importFile.name}</span>
              <button type="button" className="hs-import-upload" onClick={handleImportUpload} disabled={importing}>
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
            aria-label="Import leads CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={loading || !!loadError || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh leads"
            aria-label="Refresh leads"
            onClick={() => { void fetchLeads(); }}
            disabled={loading}
          >
            <RefreshCw size={15} />
          </button>
          <button
            type="button"
            className="hs-primary-cta"
            onClick={handleCreate}
            disabled={loading || !!loadError}
          >
            <Plus size={15} />
            Add lead
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Lead views">
        {[
          { value: '', label: 'All leads' },
          ...statusOptions,
        ].map((tab) => {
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

      <section className="hs-workspace" aria-label="leads records">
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
                  aria-label="Search leads"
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
                  value={sortBy}
                  onChange={(e) => setSortBy(e.target.value as SortKey)}
                  aria-label="Sort leads by"
                >
                  {sortOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} className="hs-sort-chevron" />
              </label>
            </div>

            <div className="hs-toolbar-right">
              <div className="hs-view-switch" role="group" aria-label="View mode">
                <button
                  type="button"
                  className={viewMode === 'table' ? 'is-active' : undefined}
                  onClick={() => setViewMode('table')}
                  title="Table view"
                  aria-label="Table view"
                  aria-pressed={viewMode === 'table'}
                >
                  <TableIcon size={14} />
                </button>
                <button
                  type="button"
                  className={viewMode === 'kanban' ? 'is-active' : undefined}
                  onClick={() => setViewMode('kanban')}
                  title="Board view"
                  aria-label="Board view"
                  aria-pressed={viewMode === 'kanban'}
                >
                  <KanbanIcon size={14} />
                </button>
              </div>
            </div>
          </div>

          {filtersOpen && (
            <div className="hs-filter-bar">
              <label className="hs-inline-filter">
                <select
                  value={statusFilter}
                  onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by lead status"
                >
                  <option value="">Lead status</option>
                  {statusOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>

              <label className="hs-inline-filter">
                <select
                  value={sourceFilter}
                  onChange={(e) => { setSourceFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by source"
                >
                  <option value="">Source</option>
                  {sourceOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>

              <label className="hs-inline-filter">
                <select
                  value={priorityFilter}
                  onChange={(e) => { setPriorityFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by priority"
                >
                  <option value="">Priority</option>
                  {priorityOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>

              {(hasActiveFilters || query) && (
                <button type="button" className="hs-clear-filters" onClick={clearFilters}>
                  Clear filters
                </button>
              )}

              {selectedIds.size > 0 && !submitLoading && (
                <div className="hs-bulk-bar">
                  <span className="hs-bulk-count">{selectedIds.size} selected</span>
                  <button type="button" className="hs-bulk-danger" onClick={handleBulkArchive}>
                    Archive
                  </button>
                  <button type="button" className="hs-bulk-clear" onClick={() => setSelectedIds(new Set())}>
                    Clear
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        {viewMode === 'kanban' && !loading && !loadError && (
          <p className="crm-board-note">Board shows the leads on this page. Drag a card between stages to update its status.</p>
        )}

        <CrmState
          loading={loading}
          error={loadError}
          empty={!sortedLeads.length}
          onRetry={fetchLeads}
          onCreate={handleCreate}
          noun="leads"
          filtered={!!query || hasActiveFilters}
        >
          {viewMode === 'table' ? (
            <div className="hs-table-wrap">
              <table className="hs-table">
                <thead>
                  <tr>
                    <th className="hs-col-check">
                      <input
                        type="checkbox"
                        checked={allVisibleSelected}
                        onChange={toggleSelectAll}
                        aria-label="Select all leads on this page"
                      />
                    </th>
                    <th>Name</th>
                    <th>Email</th>
                    <th>Phone Number</th>
                    <th>Company</th>
                    <th>Lead status</th>
                    <th className="hs-col-num">Est. Value</th>
                    <th>Last activity</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {sortedLeads.map((lead) => {
                    const checked = selectedIds.has(lead.id);
                    return (
                      <tr
                        key={lead.id}
                        className={checked ? 'is-selected' : undefined}
                        onClick={() => handleEdit(lead)}
                      >
                        <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleRowSelection(lead.id)}
                            aria-label={`Select ${lead.display_name}`}
                          />
                        </td>
                        <td>
                          <div className="hs-name-cell">
                            <span className="hs-row-chevron" aria-hidden="true">
                              <ChevronRight size={14} />
                            </span>
                            <Avatar name={lead.display_name} size="sm" />
                            <div className="hs-name-stack">
                              <button
                                type="button"
                                className="hs-record-link"
                                onClick={(e) => { e.stopPropagation(); handleEdit(lead); }}
                              >
                                {lead.display_name}
                              </button>
                              {lead.job_title && <span className="hs-subline">{lead.job_title}</span>}
                            </div>
                          </div>
                        </td>
                        <td onClick={(e) => e.stopPropagation()}>
                          {lead.email ? (
                            <a href={`mailto:${lead.email}`} className="hs-email-link">
                              <span className="truncate">{lead.email}</span>
                              <ExternalLink size={12} />
                            </a>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          {lead.phone ? <span className="hs-tabular">{lead.phone}</span> : <span className="hs-muted">--</span>}
                        </td>
                        <td>
                          {lead.company_name ? (
                            <span className="hs-company-cell">
                              <Building2 size={13} />
                              <span className="truncate">{lead.company_name}</span>
                            </span>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          <Badge variant={getStatusBadge(lead.status)} size="sm" dot>
                            {lead.status}
                          </Badge>
                        </td>
                        <td className="hs-col-num">
                          {lead.estimated_value != null && lead.estimated_value > 0 ? (
                            <span className="hs-value-cell">{crmMoney(lead.estimated_value, lead.currency)}</span>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          <time dateTime={lead.updated_at} className="hs-activity-time">
                            {crmActivityLabel(lead.updated_at)}
                          </time>
                        </td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button
                              type="button"
                              title="Edit lead"
                              aria-label={`Edit ${lead.display_name}`}
                              onClick={() => handleEdit(lead)}
                            >
                              <Pencil size={13} />
                            </button>
                            {!['won', 'lost'].includes(lead.status) && (
                              <button
                                type="button"
                                disabled={!pipelines.length}
                                title={pipelines.length ? 'Convert to deal' : 'Create a pipeline first'}
                                aria-label={`Convert ${lead.display_name}`}
                                onClick={() => handleConvert(lead)}
                              >
                                <ChevronsRight size={14} />
                              </button>
                            )}
                            <button
                              type="button"
                              className="is-danger"
                              title="Archive lead"
                              aria-label={`Archive ${lead.display_name}`}
                              onClick={() => handleDelete(lead)}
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
          ) : (
            <KanbanBoard
              columns={kanbanColumns}
              renderCard={(lead) => (
                <div
                  role="button"
                  tabIndex={0}
                  className="p-3 hover:shadow-md transition-shadow cursor-pointer"
                  onClick={() => handleEdit(lead)}
                  onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleEdit(lead); } }}
                >
                  <div className="flex items-start justify-between gap-2 mb-2">
                    <div className="flex-1 min-w-0">
                      <button className="crm-board-open" onClick={e => { e.stopPropagation(); handleEdit(lead); }}>{lead.display_name}</button>
                      {lead.company_name && <p className="text-sm text-tertiary truncate">{lead.company_name}</p>}
                    </div>
                    <Badge variant={getStatusBadge(lead.priority)} size="sm">{lead.priority}</Badge>
                  </div>
                  <div className="flex items-center gap-2 text-xs text-secondary">
                    <span className="truncate">{lead.email}</span>
                    {lead.estimated_value != null && lead.estimated_value > 0 && (
                      <span className="font-medium text-primary">{crmMoney(lead.estimated_value, lead.currency)}</span>
                    )}
                  </div>
                  {lead.follow_up_date && (
                    <div className="mt-2 text-xs text-warning flex items-center gap-1">
                      <Calendar className="w-3 h-3" />
                      Follow up: {workDate(lead.follow_up_date)}
                    </div>
                  )}
                </div>
              )}
              onDragEnd={async (item, _sourceColumn, targetColumn) => {
                try {
                  await api.leads.update(item.id, { status: targetColumn as Lead['status'] });
                  success(`Lead moved to ${targetColumn}`);
                  fetchLeads();
                } catch {
                  toastError('Failed to update lead status');
                }
              }}
              onAddCard={(columnId) => {
                handleCreate();
                setFormData(prev => ({ ...prev, status: columnId as Lead['status'] }));
              }}
            />
          )}
        </CrmState>

        {!loadError && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'lead' : 'leads'}
              </span>
              {total > 0 && (
                <div className="hs-pager">
                  <button
                    type="button"
                    onClick={() => setPage(page - 1)}
                    disabled={loading || submitLoading || page <= 1}
                    aria-label="Previous page"
                  >
                    <ChevronLeft size={14} />
                  </button>
                  <span>Page {page} of {totalPages}</span>
                  <button
                    type="button"
                    onClick={() => setPage(page + 1)}
                    disabled={loading || submitLoading || page >= totalPages}
                    aria-label="Next page"
                  >
                    <ChevronRight size={14} />
                  </button>
                  <select
                    value={pageSize}
                    onChange={(e) => { setPageSize(Number(e.target.value)); setPage(1); }}
                    disabled={loading || submitLoading}
                    aria-label="Leads per page"
                  >
                    {[25, 50, 100].map((size) => (
                      <option key={size} value={size}>{size} per page</option>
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
                aria-label="Refresh leads"
                onClick={() => { void fetchLeads(); }}
                disabled={loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('leads', sortedLeads, [
                  { key: 'display_name', label: 'display name' },
                  { key: 'email', label: 'email' },
                  { key: 'phone', label: 'phone' },
                  { key: 'company_name', label: 'company name' },
                  { key: 'status', label: 'status' },
                  { key: 'source', label: 'source' },
                  { key: 'priority', label: 'priority' },
                  { key: 'estimated_value', label: 'estimated value' },
                  { key: 'currency', label: 'currency' },
                ])}
                disabled={loading || !sortedLeads.length}
              >
                <ArrowDownToLine size={14} />
                Export
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => fileInputRef.current?.click()}
                disabled={loading || importing}
              >
                <ArrowUpFromLine size={14} />
                Import
              </button>
            </div>
          </footer>
        )}
      </section>

      <Modal busy={submitLoading} isOpen={modalOpen} onClose={() => setModalOpen(false)} title={editingLead ? 'Edit Lead' : 'Create Lead'} size="lg" variant="drawer">
        <form className="hs-drawer-form" onSubmit={(e) => { e.preventDefault(); void handleSubmit(false); }} noValidate>
          <div className="hs-drawer-body">
            <FormField label="Email" error={formErrors.email} required>
              <Input type="email" value={formData.email} onChange={(e) => setFormData({ ...formData, email: e.target.value })} placeholder="jane@company.com" />
            </FormField>
            <FormField label="First name" error={formErrors.first_name} required>
              <Input value={formData.first_name} onChange={(e) => setFormData({ ...formData, first_name: e.target.value })} placeholder="Jane" />
            </FormField>
            <FormField label="Last name" error={formErrors.last_name} required>
              <Input value={formData.last_name} onChange={(e) => setFormData({ ...formData, last_name: e.target.value })} placeholder="Doe" />
            </FormField>
            <FormField label="Phone number">
              <Input value={formData.phone} onChange={(e) => setFormData({ ...formData, phone: e.target.value })} placeholder="+1 (555) 123-4567" />
            </FormField>
            <FormField label="Company">
              <Input value={formData.company_name} onChange={(e) => setFormData({ ...formData, company_name: e.target.value })} placeholder="Acme Inc." />
            </FormField>
            <FormField label="Job title">
              <Input value={formData.job_title} onChange={(e) => setFormData({ ...formData, job_title: e.target.value })} placeholder="Head of Operations" />
            </FormField>
            <FormField label="Lead status">
              <Select value={formData.status} onChange={(e) => setFormData({ ...formData, status: e.target.value })}>
                {statusOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>
            <div className="hs-drawer-inline-pair">
              <FormField label="Estimated value">
                <Input type="number" value={String(formData.estimated_value)} onChange={(e) => setFormData({ ...formData, estimated_value: Number(e.target.value) || 0 })} placeholder="0" />
              </FormField>
              <FormField label="Currency">
                <Select value={formData.currency} onChange={(e) => setFormData({ ...formData, currency: e.target.value })}>
                  <option value="USD">USD ($)</option>
                  <option value="INR">INR (₹)</option>
                  <option value="EUR">EUR (€)</option>
                  <option value="GBP">GBP (£)</option>
                </Select>
              </FormField>
            </div>

            <details
              className="hs-drawer-more"
              open={Boolean(editingLead && (formData.expected_close || formData.follow_up_date || formData.description || formData.qualification)) || undefined}
            >
              <summary>More details</summary>
              <div className="hs-drawer-more-fields">
                <FormField label="Source">
                  <Select value={formData.source} onChange={(e) => setFormData({ ...formData, source: e.target.value })}>
                    {sourceOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
                  </Select>
                </FormField>
                <FormField label="Priority">
                  <Select value={formData.priority} onChange={(e) => setFormData({ ...formData, priority: e.target.value })}>
                    {priorityOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
                  </Select>
                </FormField>
                <FormField label="Lead score">
                  <Input type="number" value={String(formData.lead_score)} onChange={(e) => setFormData({ ...formData, lead_score: Number(e.target.value) || 0 })} placeholder="0" />
                </FormField>
                <FormField label="Expected close date">
                  <Input type="date" value={formData.expected_close} onChange={(e) => setFormData({ ...formData, expected_close: e.target.value })} />
                </FormField>
                <FormField label="Follow up date">
                  <Input type="date" value={formData.follow_up_date} onChange={(e) => setFormData({ ...formData, follow_up_date: e.target.value })} />
                </FormField>
                <FormField label="Description">
                  <Textarea value={formData.description} onChange={(e) => setFormData({ ...formData, description: e.target.value })} placeholder="Context on this opportunity..." rows={2} />
                </FormField>
                <FormField label="Qualification notes">
                  <Textarea value={formData.qualification} onChange={(e) => setFormData({ ...formData, qualification: e.target.value })} placeholder="Budget, timeline, decision maker..." rows={2} />
                </FormField>
              </div>
            </details>
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading}>
              {submitLoading ? 'Saving...' : editingLead ? 'Save' : 'Create'}
            </button>
            {!editingLead && (
              <button type="button" className="hs-btn-secondary" onClick={() => void handleSubmit(true)} disabled={submitLoading}>
                Create and add another
              </button>
            )}
            <button type="button" className="hs-btn-secondary" onClick={() => setModalOpen(false)} disabled={submitLoading}>
              Cancel
            </button>
            {editingLead && !['won', 'lost'].includes(editingLead.status) && (
              <button type="button" className="hs-btn-purple" onClick={() => handleConvert(editingLead)} disabled={submitLoading || !pipelines.length}>
                Convert lead
              </button>
            )}
          </div>
        </form>
      </Modal>

      <Modal busy={submitLoading} isOpen={convertModalOpen} onClose={() => setConvertModalOpen(false)} title="Convert Lead" size="md">
        <form onSubmit={(e) => { e.preventDefault(); void handleConvertSubmit(); }} noValidate>
          <div className="space-y-4">
            {conversionError && <p className="form-error" role="alert">{conversionError}</p>}
            <p className="text-secondary">Create a contact, company, and deal from this lead.</p>
            <FormField label="Deal Name" required>
              <Input value={convertData.deal_name} onChange={(e) => setConvertData({ ...convertData, deal_name: e.target.value })} placeholder="Deal name" />
            </FormField>
            <FormField label="Pipeline" required>
              <Select value={convertData.pipeline_id} onChange={e => setConvertData({ ...convertData, pipeline_id: e.target.value, stage_id: pipelines.find(item => item.id === e.target.value)?.stages[0]?.id || '' })}><option value="">Choose pipeline</option>{pipelines.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</Select>
            </FormField>
            <FormField label="Stage" required>
              <Select value={convertData.stage_id} onChange={e => setConvertData({ ...convertData, stage_id: e.target.value })}><option value="">Choose stage</option>{pipelines.find(item => item.id === convertData.pipeline_id)?.stages.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</Select>
            </FormField>
            <FormField label={`Amount (${convertData.currency})`} required>
              <Input type="number" step="0.01" value={String(convertData.amount)} onChange={(e) => setConvertData({ ...convertData, amount: Number(e.target.value) || 0 })} placeholder="0" />
            </FormField>
            <FormField label="Expected Close Date" required>
              <Input type="date" value={convertData.expected_close} onChange={(e) => setConvertData({ ...convertData, expected_close: e.target.value })} />
            </FormField>
          </div>
          <div className="modal-footer">
            <Button type="button" variant="secondary" onClick={() => setConvertModalOpen(false)} disabled={submitLoading}>Cancel</Button>
            <Button type="submit" variant="primary" disabled={submitLoading} loading={submitLoading}>Convert</Button>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        isOpen={!!deleteConfirm}
        onClose={() => setDeleteConfirm(null)}
        onConfirm={confirmDelete}
        title="Archive Lead"
        message={`Are you sure you want to archive "${deleteConfirm?.display_name}"? The record will be removed from active views.`}
        confirmText="Archive"
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
