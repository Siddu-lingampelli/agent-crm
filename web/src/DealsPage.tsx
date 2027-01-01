import { crmActivityLabel, crmMoney, exportCrmPage } from './crm-data';
import { CrmState, CrmDialog as Modal } from './CrmUI';
import { workBatch, workDate } from './work-data';
import { useSearchParams } from 'react-router-dom';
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
import { api, ApiError, Deal, Company } from './api';
import type { Contact, PipelineChoice } from './api';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog, getStatusBadge, Avatar, KanbanBoard } from './components';
import { useToastActions } from './ToastContext';

const DEFAULT_PAGE_SIZE = 25;

type DealSortKey = 'updated_desc' | 'name_asc' | 'amount_desc' | 'prob_desc' | 'close_asc';

const currencyOptions = [
  { value: 'USD', label: 'USD ($)' },
  { value: 'INR', label: 'INR (₹)' },
  { value: 'EUR', label: 'EUR (€)' },
  { value: 'GBP', label: 'GBP (£)' },
];

const sortOptions: { value: DealSortKey; label: string }[] = [
  { value: 'updated_desc', label: 'Recently updated' },
  { value: 'name_asc', label: 'Name (A–Z)' },
  { value: 'amount_desc', label: 'Highest amount' },
  { value: 'prob_desc', label: 'Highest probability' },
  { value: 'close_asc', label: 'Close date' },
];

export function DealsPage() {
  const [routeParams] = useSearchParams();
  const { success, error: toastError } = useToastActions();
  const [deals, setDeals] = useState<Deal[]>([]);
  const [pipelines, setPipelines] = useState<PipelineChoice[]>([]);
  const [pipelineError, setPipelineError] = useState('');
  const pipelineStages = useMemo(
    () =>
      pipelines.flatMap((pipeline) =>
        pipeline.stages.map((stage) => ({
          ...stage,
          pipeline_id: pipeline.id,
          color:
            stage.category === 'won'
              ? 'var(--color-success)'
              : stage.category === 'lost'
                ? 'var(--color-error)'
                : 'var(--color-accent)',
        })),
      ),
    [pipelines],
  );
  const [companies, setCompanies] = useState<Company[]>([]);
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [query, setQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  useEffect(() => {
    const id = window.setTimeout(() => setDebouncedQuery(query), 200);
    return () => window.clearTimeout(id);
  }, [query]);
  const [stageFilter, setStageFilter] = useState(routeParams.get('stage_id') ?? '');
  const [categoryFilter, setCategoryFilter] = useState(routeParams.get('category') ?? '');
  const [sortBy, setSortBy] = useState<DealSortKey>('updated_desc');
  const [filtersOpen, setFiltersOpen] = useState(true);

  const routeStage = routeParams.get('stage_id') ?? '';
  const routeCategory = routeParams.get('category') ?? '';
  useEffect(() => {
    setStageFilter(routeStage);
    setCategoryFilter(routeCategory);
    setPage(1);
  }, [routeStage, routeCategory]);

  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const requestSequence = useRef(0);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);

  const [modalOpen, setModalOpen] = useState(false);
  const [editingDeal, setEditingDeal] = useState<Deal | null>(null);

  interface DealFormData {
    name: string;
    pipeline_id: string;
    stage_id: string;
    amount: number | string;
    currency: string;
    probability: number | string;
    expected_close: string;
    company_id: string;
    primary_contact_id: string;
    lead_id: string;
    owner_id: string;
    source: string;
    description: string;
    lost_reason: string;
    custom_fields: Record<string, any>;
  }

  const [formData, setFormData] = useState<DealFormData>({
    name: '',
    pipeline_id: (pipelines.find(pipeline => pipeline.is_default) || pipelines[0])?.id || '',
    stage_id: (pipelines.find(pipeline => pipeline.is_default) || pipelines[0])?.stages[0]?.id || '',
    amount: 0,
    currency: 'USD',
    probability: 50,
    expected_close: '',
    company_id: '',
    primary_contact_id: '',
    lead_id: '',
    owner_id: '',
    source: '',
    description: '',
    lost_reason: '',
    custom_fields: {},
  });
  const [formErrors, setFormErrors] = useState<Record<string, string>>({});
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<Deal | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [viewMode, setViewMode] = useState<'table' | 'kanban'>('table');

  useEffect(() => { setSelectedIds(new Set()); }, [query, stageFilter, categoryFilter, page, pageSize]);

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

  const fetchDeals = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setLoadError('');
    try {
      const sortMap: Record<DealSortKey, { sort: string; order: 'asc' | 'desc' }> = {
        updated_desc: { sort: 'updated_at', order: 'desc' },
        name_asc: { sort: 'name', order: 'asc' },
        amount_desc: { sort: 'amount', order: 'desc' },
        prob_desc: { sort: 'probability', order: 'desc' },
        close_asc: { sort: 'expected_close', order: 'asc' },
      };
      const sortCfg = sortMap[sortBy];
      const response = await api.deals.list({
        q: debouncedQuery,
        stage_id: stageFilter || undefined,
        category: categoryFilter || undefined,
        limit: pageSize,
        offset: (page - 1) * pageSize,
        sort: sortCfg.sort,
        order: sortCfg.order,
      });
      if (sequence !== requestSequence.current) return;
      if (page > Math.max(1, Math.ceil(response.total / pageSize))) { setPage(Math.max(1, Math.ceil(response.total / pageSize))); return; }
      setDeals(response.items ?? []);
      setTotal(response.total);
    } catch {
      if (sequence !== requestSequence.current) return;
      setLoadError('Failed to load deals');
      setDeals([]);
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [debouncedQuery, stageFilter, categoryFilter, sortBy, page, pageSize]);

  const fetchCompanies = useCallback(async () => {
    try {
      const response = await api.companies.list({ limit: 1000, status: 'active' });
      setCompanies(response.items ?? []);
    } catch {
      toastError('Could not load company options');
    }
  }, [toastError]);

  const fetchContacts = useCallback(async () => {
    try {
      const response = await api.contacts.list({ limit: 1000, status: 'active' });
      setContacts(response.items ?? []);
    } catch {
      toastError('Could not load contact options');
    }
  }, [toastError]);

  useEffect(() => {
    fetchDeals();
    fetchCompanies();
    fetchContacts();
  }, [fetchDeals, fetchCompanies, fetchContacts]);

  useEffect(() => {
    let active = true;
    api.get<{ items: PipelineChoice[] }>('/pipelines').then(data => { if (active) setPipelines(data.items ?? []); })
      .catch(() => { if (active) setPipelineError('Could not load pipelines. Refresh this page to try again.'); });
    return () => { active = false; };
  }, []);

  const sortedDeals = useMemo(() => {
    const items = [...deals];
    if (sortBy === 'name_asc') {
      items.sort((a, b) => a.name.localeCompare(b.name));
    } else if (sortBy === 'amount_desc') {
      items.sort((a, b) => (b.amount ?? 0) - (a.amount ?? 0));
    } else if (sortBy === 'prob_desc') {
      items.sort((a, b) => (b.probability ?? 0) - (a.probability ?? 0));
    } else if (sortBy === 'close_asc') {
      items.sort((a, b) => (a.expected_close || '9999').localeCompare(b.expected_close || '9999'));
    } else {
      items.sort((a, b) => (b.updated_at || '').localeCompare(a.updated_at || ''));
    }
    return items;
  }, [deals, sortBy]);

  const handleCreate = () => {
    const defaultPipeline = pipelines.find(pipeline => pipeline.is_default) || pipelines[0];
    setEditingDeal(null);
    setFormData({
      name: '',
      pipeline_id: defaultPipeline?.id || '',
      stage_id: defaultPipeline?.stages[0]?.id || '',
      amount: 0,
      currency: 'USD',
      probability: 50,
      expected_close: '',
      company_id: '',
      primary_contact_id: '',
      lead_id: '',
      owner_id: '',
      source: '',
      description: '',
      lost_reason: '',
      custom_fields: {},
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleEdit = (deal: Deal) => {
    setEditingDeal(deal);
    setFormData({
      name: deal.name, pipeline_id: deal.pipeline_id || '', stage_id: deal.stage_id || '',
      amount: deal.amount || 0, currency: deal.currency,
      probability: deal.probability ?? 50, expected_close: deal.expected_close ? deal.expected_close.split('T')[0] : '',
      company_id: deal.company_id || '', primary_contact_id: deal.primary_contact_id || '',
      lead_id: deal.lead_id || '', owner_id: deal.owner_id || '',
      source: deal.source || '', description: deal.description || '',
      lost_reason: deal.lost_reason || '', custom_fields: deal.custom_fields || {},
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleDelete = (deal: Deal) => setDeleteConfirm(deal);

  const handleBulkArchive = async () => {
    if (submitLoading) return;
    setSubmitLoading(true);
    try {
      const result = await workBatch([...selectedIds], api.deals.archive);
      setSelectedIds(new Set(result.failed));
      if (result.failed.length) {
        toastError(result.succeeded.length + ' archived; ' + result.failed.length + ' failed. Retry the selected records.');
      } else {
        success(result.succeeded.length + ' archived successfully');
      }
      await fetchDeals();
    } finally { setSubmitLoading(false); }
  };

  const confirmDelete = async () => {
    if (!deleteConfirm) return;
    setSubmitLoading(true);
    try {
      await api.deals.archive(deleteConfirm.id);
      success('Deal archived successfully');
      fetchDeals();
    } catch {
      toastError('Failed to archive deal');
    } finally {
      setSubmitLoading(false);
      setDeleteConfirm(null);
    }
  };

  const handleImportUpload = async () => {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/deals/import', importFile);
      success('Deals imported successfully');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      await fetchDeals();
    } catch (error) {
      toastError(error instanceof Error ? error.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  };

  const validateForm = () => {
    const errors: Record<string, string> = {};
    if (!formData.name.trim()) errors.name = 'Deal name is required';
    if (!formData.pipeline_id.trim()) errors.pipeline_id = 'Pipeline is required';
    if (!formData.stage_id.trim()) errors.stage_id = 'Stage is required';
    if (!formData.expected_close.trim()) errors.expected_close = 'Expected close date is required';
    const amount = Number(formData.amount ?? 0);
    const probability = Number(formData.probability ?? 50);
    if (!Number.isFinite(amount) || amount < 0) errors.amount = 'Enter a valid, nonnegative amount';
    if (!Number.isFinite(probability) || probability < 0 || probability > 100) errors.probability = 'Probability must be between 0 and 100';
    setFormErrors(errors);
    if (Object.keys(errors).length > 0) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"], [role="dialog"] [aria-invalid="true"]')?.focus());
      return false;
    }
    return true;
  };

  const resetDealForm = () => {
    const defaultPipeline = pipelines.find(pipeline => pipeline.is_default) || pipelines[0];
    setFormData({
      name: '',
      pipeline_id: defaultPipeline?.id || '',
      stage_id: defaultPipeline?.stages[0]?.id || '',
      amount: 0,
      currency: 'USD',
      probability: 50,
      expected_close: '',
      company_id: '',
      primary_contact_id: '',
      lead_id: '',
      owner_id: '',
      source: '',
      description: '',
      lost_reason: '',
      custom_fields: {},
    });
    setFormErrors({});
  };

  const handleSubmit = async (addAnother = false) => {
    if (!validateForm()) return;
    setSubmitLoading(true);
    try {
      const dealData = {
        name: formData.name, pipeline_id: formData.pipeline_id, stage_id: formData.stage_id,
        amount: Number(formData.amount ?? 0), currency: formData.currency, probability: Number(formData.probability ?? 50),
        expected_close: formData.expected_close, company_id: formData.company_id || undefined,
        primary_contact_id: formData.primary_contact_id || undefined, lead_id: formData.lead_id || undefined,
        owner_id: formData.owner_id || undefined, source: formData.source || undefined,
        description: formData.description || undefined, lost_reason: formData.lost_reason || undefined,
        custom_fields: formData.custom_fields || {},
      };
      if (editingDeal) {
        await api.deals.update(editingDeal.id, dealData);
        success('Deal updated successfully');
        setModalOpen(false);
      } else {
        await api.deals.create(dealData);
        success('Deal created successfully');
        if (addAnother) resetDealForm();
        else setModalOpen(false);
      }
      fetchDeals();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) toastError(err.message);
      else toastError('Failed to save deal');
    } finally {
      setSubmitLoading(false);
    }
  };

  const hasActiveFilters = !!stageFilter || !!categoryFilter;
  const activeFilterCount = Number(!!stageFilter) + Number(!!categoryFilter);

  const clearFilters = () => {
    setStageFilter('');
    setCategoryFilter('');
    setQuery('');
    setPage(1);
  };

  const allVisibleSelected = sortedDeals.length > 0 && sortedDeals.every((d) => selectedIds.has(d.id));
  const toggleSelectAll = () => {
    if (allVisibleSelected) setSelectedIds(new Set());
    else setSelectedIds(new Set(sortedDeals.map((d) => d.id)));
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

  const kanbanColumns = pipelineStages.map(stage => ({
    id: stage.id,
    title: pipelines.length > 1 ? `${pipelines.find(p => p.id === stage.pipeline_id)?.name} / ${stage.name}` : stage.name,
    color: stage.color,
    items: sortedDeals.filter(d => d.stage_id === stage.id),
  }));

  useRecordRoute({ getRecord: api.deals.get, onCreate: handleCreate, onRecord: handleEdit, onError: message => toastError(message) });

  return (
    <div className="crm-area crm-deals hs-crm-page">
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
          <h1 className="hs-title">Deals</h1>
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
            aria-label="Import deals CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={loading || !!loadError || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh deals"
            aria-label="Refresh deals"
            onClick={() => { void fetchDeals(); }}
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
            Add deal
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Deal views">
        {[
          { value: '', label: 'All deals' },
          { value: 'open', label: 'Open deals' },
          { value: 'won', label: 'Won deals' },
          { value: 'lost', label: 'Lost deals' },
        ].map((tab) => {
          const active = categoryFilter === tab.value;
          return (
            <button
              key={tab.value || 'all'}
              type="button"
              className={active ? 'is-active' : undefined}
              aria-pressed={active}
              onClick={() => { setCategoryFilter(tab.value); setStageFilter(''); setPage(1); }}
            >
              <TableIcon size={13} />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </nav>

      <section className="hs-workspace" aria-label="deals records">
        {pipelineError && <p className="crm-notice" role="alert">{pipelineError} The table view is still available.</p>}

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
                  aria-label="Search deals"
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
                  onChange={(e) => setSortBy(e.target.value as DealSortKey)}
                  aria-label="Sort deals by"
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
                  value={stageFilter}
                  onChange={(e) => { setStageFilter(e.target.value); setCategoryFilter(''); setPage(1); }}
                  aria-label="Filter by deal stage"
                >
                  <option value="">Deal stage</option>
                  {pipelineStages.map((s) => (
                    <option key={s.id} value={s.id}>
                      {pipelines.length > 1 ? `${pipelines.find(p => p.id === s.pipeline_id)?.name} / ${s.name}` : s.name}
                    </option>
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
          <p className="crm-board-note">Board shows the deals on this page. Drag a card between stages to update it.</p>
        )}

        <CrmState loading={loading} error={loadError} empty={!sortedDeals.length} onRetry={fetchDeals} onCreate={handleCreate} noun="deals" filtered={!!query || hasActiveFilters}>
          {viewMode === 'kanban' ? (
            <KanbanBoard
              columns={kanbanColumns}
              renderCard={(deal) => {
                const company = companies.find(c => c.id === deal.company_id);
                const contact = contacts.find(c => c.id === deal.primary_contact_id);
                return (
                  <div
                    role="button"
                    tabIndex={0}
                    className="p-3 hover:shadow-md transition-shadow cursor-pointer"
                    onClick={() => handleEdit(deal)}
                    onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleEdit(deal); } }}
                  >
                    <div className="flex items-start justify-between gap-2 mb-2">
                      <div className="flex-1 min-w-0">
                        <button className="crm-board-open" onClick={e => { e.stopPropagation(); handleEdit(deal); }}>{deal.name}</button>
                        {company && <p className="text-sm text-tertiary truncate">{company.name}</p>}
                      </div>
                      <Badge variant="warning" size="sm">
                        {crmMoney(deal.amount || 0, deal.currency)}
                      </Badge>
                    </div>
                    <div className="flex items-center gap-2 text-xs text-secondary">
                      {contact && <span className="truncate">{contact.first_name} {contact.last_name}</span>}
                      <div className="crm-prob-wrap">
                        <div className="crm-prob-track">
                          <div className="crm-prob-fill" style={{ width: `${deal.probability}%` }} />
                        </div>
                        <span className="crm-prob-label">{deal.probability}%</span>
                      </div>
                    </div>
                    {deal.expected_close && (
                      <div className="mt-2 text-xs text-warning flex items-center gap-1">
                        <Calendar className="w-3 h-3" />
                        Close: {workDate(deal.expected_close)}
                      </div>
                    )}
                  </div>
                );
              }}
              onDragEnd={async (item, _sourceColumn, targetColumn) => {
                try {
                  await api.deals.update(item.id, { stage_id: targetColumn, pipeline_id: pipelineStages.find(stage => stage.id === targetColumn)?.pipeline_id });
                  success(`Deal moved to ${pipelineStages.find(s => s.id === targetColumn)?.name}`);
                  fetchDeals();
                } catch {
                  toastError('Failed to update deal stage');
                }
              }}
              onAddCard={(columnId) => {
                handleCreate();
                setFormData(prev => ({ ...prev, stage_id: columnId, pipeline_id: pipelineStages.find(stage => stage.id === columnId)?.pipeline_id || '' }));
              }}
            />
          ) : (
            <div className="hs-table-wrap">
              <table className="hs-table">
                <thead>
                  <tr>
                    <th className="hs-col-check">
                      <input
                        type="checkbox"
                        checked={allVisibleSelected}
                        onChange={toggleSelectAll}
                        aria-label="Select all deals on this page"
                      />
                    </th>
                    <th>Deal name</th>
                    <th>Deal stage</th>
                    <th className="hs-col-num">Amount</th>
                    <th>Company</th>
                    <th>Close date</th>
                    <th>Probability</th>
                    <th>Last activity</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {sortedDeals.map((deal) => {
                    const checked = selectedIds.has(deal.id);
                    const stage = pipelineStages.find(s => s.id === deal.stage_id);
                    const company = companies.find(c => c.id === deal.company_id);
                    return (
                      <tr
                        key={deal.id}
                        className={checked ? 'is-selected' : undefined}
                        onClick={() => handleEdit(deal)}
                      >
                        <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleRowSelection(deal.id)}
                            aria-label={`Select ${deal.name}`}
                          />
                        </td>
                        <td>
                          <div className="hs-name-cell">
                            <span className="hs-row-chevron" aria-hidden="true">
                              <ChevronRight size={14} />
                            </span>
                            <Avatar name={deal.name} size="sm" />
                            <div className="hs-name-stack">
                              <button
                                type="button"
                                className="hs-record-link"
                                onClick={(e) => { e.stopPropagation(); handleEdit(deal); }}
                              >
                                {deal.name}
                              </button>
                            </div>
                          </div>
                        </td>
                        <td>
                          {stage ? (
                            <Badge variant={getStatusBadge(stage.category)} size="sm" dot>{stage.name}</Badge>
                          ) : (
                            <Badge variant="neutral" size="sm">{deal.stage_id}</Badge>
                          )}
                        </td>
                        <td className="hs-col-num">
                          {deal.amount !== null ? (
                            <span className="hs-value-cell">{crmMoney(deal.amount, deal.currency)}</span>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          {company ? (
                            <span className="hs-company-cell">
                              <Building2 size={13} />
                              <span className="truncate">{company.name}</span>
                            </span>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          {deal.expected_close ? (
                            <span className="hs-tabular">{workDate(deal.expected_close)}</span>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td>
                          <div className="crm-prob-wrap">
                            <div className="crm-prob-track">
                              <div className="crm-prob-fill" style={{ width: `${deal.probability}%` }} />
                            </div>
                            <span className="crm-prob-label">{deal.probability}%</span>
                          </div>
                        </td>
                        <td>
                          <time dateTime={deal.updated_at} className="hs-activity-time">
                            {crmActivityLabel(deal.updated_at)}
                          </time>
                        </td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button
                              type="button"
                              title="Edit deal"
                              aria-label={`Edit ${deal.name}`}
                              onClick={() => handleEdit(deal)}
                            >
                              <Pencil size={13} />
                            </button>
                            <button
                              type="button"
                              className="is-danger"
                              title="Archive deal"
                              aria-label={`Archive ${deal.name}`}
                              onClick={() => handleDelete(deal)}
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
        </CrmState>

        {!loadError && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'deal' : 'deals'}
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
                    aria-label="Deals per page"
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
                aria-label="Refresh deals"
                onClick={() => { void fetchDeals(); }}
                disabled={loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('deals', sortedDeals, [
                  { key: 'name', label: 'name' },
                  { key: 'amount', label: 'amount' },
                  { key: 'currency', label: 'currency' },
                  { key: 'probability', label: 'probability' },
                  { key: 'stage_id', label: 'stage id' },
                  { key: 'expected_close', label: 'expected close' },
                ])}
                disabled={loading || !sortedDeals.length}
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

      <Modal busy={submitLoading} isOpen={modalOpen} onClose={() => setModalOpen(false)} title={editingDeal ? 'Edit Deal' : 'Create Deal'} size="lg" variant="drawer">
        <form className="hs-drawer-form" onSubmit={(e) => { e.preventDefault(); void handleSubmit(false); }} noValidate>
          <div className="hs-drawer-body">
            {pipelineError && <p className="form-error deal-dialog-error" role="alert">{pipelineError}</p>}
            <FormField label="Deal name" error={formErrors.name} required>
              <Input value={formData.name} onChange={(e) => setFormData({ ...formData, name: e.target.value })} placeholder="e.g. Acme annual plan" />
            </FormField>
            <FormField label="Pipeline" error={formErrors.pipeline_id} required>
              <Select value={formData.pipeline_id} onChange={event => setFormData({ ...formData, pipeline_id: event.target.value, stage_id: pipelines.find(pipeline => pipeline.id === event.target.value)?.stages[0]?.id || '' })}>
                <option value="">Select pipeline</option>
                {pipelines.map(pipeline => <option key={pipeline.id} value={pipeline.id}>{pipeline.name}</option>)}
              </Select>
            </FormField>
            <FormField label="Deal stage" error={formErrors.stage_id} required>
              <Select value={formData.stage_id} onChange={(e) => setFormData({ ...formData, stage_id: e.target.value })}>
                <option value="">Select stage</option>
                {pipelineStages.filter(stage => stage.pipeline_id === formData.pipeline_id).map(opt => <option key={opt.id} value={opt.id}>{opt.name}</option>)}
              </Select>
            </FormField>
            <div className="hs-drawer-inline-pair">
              <FormField label="Amount" error={formErrors.amount} required>
                <Input type="number" step="0.01" value={String(formData.amount ?? 0)} onChange={(e) => setFormData({ ...formData, amount: e.target.value })} placeholder="0" />
              </FormField>
              <FormField label="Currency">
                <Select value={formData.currency} onChange={(e) => setFormData({ ...formData, currency: e.target.value })}>
                  {formData.currency && !currencyOptions.some((opt) => opt.value === formData.currency) && (
                    <option value={formData.currency}>{formData.currency}</option>
                  )}
                  {currencyOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
                </Select>
              </FormField>
            </div>
            <FormField label="Close date" error={formErrors.expected_close} required>
              <Input type="date" value={formData.expected_close} onChange={(e) => setFormData({ ...formData, expected_close: e.target.value })} />
            </FormField>
            <FormField label="Probability (%)" error={formErrors.probability} required>
              <Input type="number" min="0" max="100" value={String(formData.probability ?? 50)} onChange={(e) => setFormData({ ...formData, probability: e.target.value })} placeholder="50" />
            </FormField>
            <FormField label="Company">
              <Select value={formData.company_id} onChange={(e) => setFormData({ ...formData, company_id: e.target.value })}>
                <option value="">Select company (optional)</option>
                {companies.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </Select>
            </FormField>

            <details
              className="hs-drawer-more"
              open={Boolean(editingDeal && (formData.primary_contact_id || formData.source || formData.description || formData.lost_reason)) || undefined}
            >
              <summary>Contact, source &amp; notes</summary>
              <div className="hs-drawer-more-fields">
                <FormField label="Primary contact">
                  <Select value={formData.primary_contact_id} onChange={(e) => setFormData({ ...formData, primary_contact_id: e.target.value })}>
                    <option value="">Select contact (optional)</option>
                    {contacts.map((c) => <option key={c.id} value={c.id}>{c.first_name} {c.last_name} ({c.email})</option>)}
                  </Select>
                </FormField>
                <FormField label="Source">
                  <Input value={formData.source} onChange={(e) => setFormData({ ...formData, source: e.target.value })} placeholder="Lead source" />
                </FormField>
                <FormField label="Description">
                  <Textarea value={formData.description} onChange={(e) => setFormData({ ...formData, description: e.target.value })} placeholder="Deal context..." rows={2} />
                </FormField>
                <FormField label="Lost reason">
                  <Textarea value={formData.lost_reason} onChange={(e) => setFormData({ ...formData, lost_reason: e.target.value })} placeholder="Reason if lost" rows={2} />
                </FormField>
              </div>
            </details>
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading}>
              {submitLoading ? 'Saving...' : editingDeal ? 'Save' : 'Create'}
            </button>
            {!editingDeal && (
              <button type="button" className="hs-btn-secondary" onClick={() => void handleSubmit(true)} disabled={submitLoading}>
                Create and add another
              </button>
            )}
            <button type="button" className="hs-btn-secondary" onClick={() => setModalOpen(false)} disabled={submitLoading}>
              Cancel
            </button>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        isOpen={!!deleteConfirm}
        onClose={() => setDeleteConfirm(null)}
        onConfirm={confirmDelete}
        title="Archive Deal"
        message={`Are you sure you want to archive "${deleteConfirm?.name}"? The record will be removed from active views.`}
        confirmText="Archive"
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
