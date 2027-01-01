import { crmActivityLabel, exportCrmPage } from './crm-data';
import { CrmCompanyCards, CrmState, CrmDialog as Modal } from './CrmUI';
import { workBatch } from './work-data';
import { useRecordRoute } from './useRecordRoute';
import { useState, useEffect, useCallback, useRef, useMemo } from 'react';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ArrowUpDown,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  Filter,
  Grid,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Table as TableIcon,
  Trash2,
  X,
} from 'lucide-react';
import { api, ApiError, Company, CompanyCreateInput, safeHttpUrl } from './api';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog, getStatusBadge, Avatar } from './components';
import { useToastActions } from './ToastContext';

const DEFAULT_PAGE_SIZE = 25;

type CompanySortKey = 'created_desc' | 'name_asc' | 'industry_asc';

const sizeBandOptions = [
  { value: '', label: 'Not specified' },
  { value: '1-10', label: '1-10' },
  { value: '11-50', label: '11-50' },
  { value: '51-200', label: '51-200' },
  { value: '201-500', label: '201-500' },
  { value: '501-1000', label: '501-1000' },
  { value: '1001-5000', label: '1001-5000' },
  { value: '5001+', label: '5001+' },
];

const industryOptions = [
  { value: '', label: 'Not specified' },
  { value: 'Technology', label: 'Technology' },
  { value: 'Healthcare', label: 'Healthcare' },
  { value: 'Finance', label: 'Finance' },
  { value: 'Manufacturing', label: 'Manufacturing' },
  { value: 'Retail', label: 'Retail' },
  { value: 'Education', label: 'Education' },
  { value: 'Real Estate', label: 'Real Estate' },
  { value: 'Professional Services', label: 'Professional Services' },
  { value: 'Other', label: 'Other' },
];

const statusOptions = [
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
];

const sortOptions: { value: CompanySortKey; label: string }[] = [
  { value: 'created_desc', label: 'Recently created' },
  { value: 'name_asc', label: 'Name (A–Z)' },
  { value: 'industry_asc', label: 'Industry (A–Z)' },
];

export function CompaniesPage() {
  const { success, error: toastError } = useToastActions();
  const [companies, setCompanies] = useState<Company[]>([]);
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
  const [isClientFilter, setIsClientFilter] = useState('');
  const [sortBy, setSortBy] = useState<CompanySortKey>('created_desc');
  const [filtersOpen, setFiltersOpen] = useState(true);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const requestSequence = useRef(0);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);

  const [modalOpen, setModalOpen] = useState(false);
  const [editingCompany, setEditingCompany] = useState<Company | null>(null);
  const [formData, setFormData] = useState<CompanyCreateInput>({
    name: '', domain: '', industry: '', size_band: '', website: '',
    phone: '', email: '', address: '', is_client: false,
    status: 'active', owner_id: '', tags: [], custom_fields: {}, notes: '',
  });
  const [formErrors, setFormErrors] = useState<Partial<CompanyCreateInput>>({});
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<Company | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [viewMode, setViewMode] = useState<'table' | 'cards'>('table');

  useEffect(() => { setSelectedIds(new Set()); }, [query, statusFilter, isClientFilter, page, pageSize]);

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

  const fetchCompanies = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setLoadError('');
    try {
      const sortMap: Record<CompanySortKey, { sort: string; order: 'asc' | 'desc' }> = {
        created_desc: { sort: 'created_at', order: 'desc' },
        name_asc: { sort: 'name', order: 'asc' },
        industry_asc: { sort: 'industry', order: 'asc' },
      };
      const sortCfg = sortMap[sortBy];
      const response = await api.companies.list({
        q: debouncedQuery,
        status: statusFilter || undefined,
        is_client: isClientFilter ? isClientFilter === 'true' : undefined,
        limit: pageSize,
        offset: (page - 1) * pageSize,
        sort: sortCfg.sort,
        order: sortCfg.order,
      });
      if (sequence !== requestSequence.current) return;
      if (page > Math.max(1, Math.ceil(response.total / pageSize))) { setPage(Math.max(1, Math.ceil(response.total / pageSize))); return; }
      setCompanies(response.items ?? []);
      setTotal(response.total);
    } catch {
      if (sequence !== requestSequence.current) return;
      setLoadError('Failed to load companies');
      setCompanies([]);
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [debouncedQuery, statusFilter, isClientFilter, sortBy, page, pageSize]);

  useEffect(() => { fetchCompanies(); }, [fetchCompanies]);

  const sortedCompanies = useMemo(() => {
    const items = [...companies];
    if (sortBy === 'name_asc') {
      items.sort((a, b) => a.name.localeCompare(b.name));
    } else if (sortBy === 'industry_asc') {
      items.sort((a, b) => (a.industry || '').localeCompare(b.industry || ''));
    }
    return items;
  }, [companies, sortBy]);

  const handleCreate = () => {
    setEditingCompany(null);
    setFormData({
      name: '', domain: '', industry: '', size_band: '', website: '',
      phone: '', email: '', address: '', is_client: false,
      status: 'active', owner_id: '', tags: [], custom_fields: {}, notes: '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleEdit = (company: Company) => {
    setEditingCompany(company);
    setFormData({
      name: company.name, domain: company.domain, industry: company.industry,
      size_band: company.size_band || '', website: company.website || '',
      phone: company.phone || '', email: company.email || '',
      address: company.address || '', is_client: company.is_client,
      status: company.status, owner_id: company.owner_id || '',
      tags: company.tags || [], custom_fields: company.custom_fields || {},
      notes: company.notes || '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleDelete = (company: Company) => setDeleteConfirm(company);

  const handleBulkArchive = async () => {
    if (submitLoading) return;
    setSubmitLoading(true);
    try {
      const result = await workBatch([...selectedIds], api.companies.archive);
      setSelectedIds(new Set(result.failed));
      if (result.failed.length) {
        toastError(result.succeeded.length + ' archived; ' + result.failed.length + ' failed. Retry the selected records.');
      } else {
        success(result.succeeded.length + ' archived successfully');
      }
      await fetchCompanies();
    } finally { setSubmitLoading(false); }
  };

  const confirmDelete = async () => {
    if (!deleteConfirm) return;
    setSubmitLoading(true);
    try {
      await api.companies.archive(deleteConfirm.id);
      success('Company archived successfully');
      fetchCompanies();
    } catch {
      toastError('Failed to archive company');
    } finally {
      setSubmitLoading(false);
      setDeleteConfirm(null);
    }
  };

  const handleImportUpload = async () => {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/companies/import', importFile);
      success('Companies imported successfully');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      await fetchCompanies();
    } catch (error) {
      toastError(error instanceof Error ? error.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  };

  const validateForm = () => {
    const errors: Partial<CompanyCreateInput> = {};
    if (!formData.name.trim()) errors.name = 'Name is required';
    if (!formData.domain.trim()) errors.domain = 'Domain is required';
    if (!formData.industry.trim()) errors.industry = 'Industry is required';
    setFormErrors(errors);
    if (Object.keys(errors).length > 0) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"], [role="dialog"] [aria-invalid="true"]')?.focus());
      return false;
    }
    return true;
  };

  const resetCompanyForm = () => {
    setFormData({
      name: '', domain: '', industry: '', size_band: '', website: '',
      phone: '', email: '', address: '', is_client: false,
      status: 'active', owner_id: '', tags: [], custom_fields: {}, notes: '',
    });
    setFormErrors({});
  };

  const handleSubmit = async (addAnother = false) => {
    if (!validateForm()) return;
    setSubmitLoading(true);
    try {
      if (editingCompany) {
        await api.companies.update(editingCompany.id, formData);
        success('Company updated successfully');
        setModalOpen(false);
      } else {
        await api.companies.create(formData);
        success('Company created successfully');
        if (addAnother) resetCompanyForm();
        else setModalOpen(false);
      }
      fetchCompanies();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) toastError(err.message);
      else toastError('Failed to save company');
    } finally {
      setSubmitLoading(false);
    }
  };

  const hasActiveFilters = !!statusFilter || !!isClientFilter;
  const activeFilterCount = Number(!!statusFilter) + Number(!!isClientFilter);

  const clearFilters = () => {
    setStatusFilter('');
    setIsClientFilter('');
    setQuery('');
    setPage(1);
  };

  const allVisibleSelected = sortedCompanies.length > 0 && sortedCompanies.every((c) => selectedIds.has(c.id));
  const toggleSelectAll = () => {
    if (allVisibleSelected) setSelectedIds(new Set());
    else setSelectedIds(new Set(sortedCompanies.map((c) => c.id)));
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

  useRecordRoute({ getRecord: api.companies.get, onCreate: handleCreate, onRecord: handleEdit, onError: message => toastError(message) });

  return (
    <div className="crm-area crm-companies hs-crm-page">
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
          <h1 className="hs-title">Companies</h1>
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
            aria-label="Import companies CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={loading || !!loadError || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh companies"
            aria-label="Refresh companies"
            onClick={() => { void fetchCompanies(); }}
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
            Add company
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Company views">
        {[
          { value: '', label: 'All companies' },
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

      <section className="hs-workspace" aria-label="companies records">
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
                  aria-label="Search companies"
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
                  onChange={(e) => setSortBy(e.target.value as CompanySortKey)}
                  aria-label="Sort companies by"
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
                  className={viewMode === 'cards' ? 'is-active' : undefined}
                  onClick={() => setViewMode('cards')}
                  title="Cards view"
                  aria-label="Cards view"
                  aria-pressed={viewMode === 'cards'}
                >
                  <Grid size={14} />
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
                  aria-label="Filter by status"
                >
                  <option value="">Status</option>
                  {statusOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
                <ChevronDown size={13} />
              </label>

              <label className="hs-inline-filter">
                <select
                  value={isClientFilter}
                  onChange={(e) => { setIsClientFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by account type"
                >
                  <option value="">Account type</option>
                  <option value="true">Client</option>
                  <option value="false">Prospect</option>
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

        <CrmState loading={loading} error={loadError} empty={!sortedCompanies.length} onRetry={fetchCompanies} onCreate={handleCreate} noun="companies" filtered={!!query || hasActiveFilters}>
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
                        aria-label="Select all companies on this page"
                      />
                    </th>
                    <th>Company name</th>
                    <th>Domain</th>
                    <th>Industry</th>
                    <th>Size</th>
                    <th>Account type</th>
                    <th>Status</th>
                    <th>Last activity</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {sortedCompanies.map((company) => {
                    const checked = selectedIds.has(company.id);
                    return (
                      <tr
                        key={company.id}
                        className={checked ? 'is-selected' : undefined}
                        onClick={() => handleEdit(company)}
                      >
                        <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleRowSelection(company.id)}
                            aria-label={`Select ${company.name}`}
                          />
                        </td>
                        <td>
                          <div className="hs-name-cell">
                            <span className="hs-row-chevron" aria-hidden="true">
                              <ChevronRight size={14} />
                            </span>
                            <Avatar name={company.name} size="sm" />
                            <div className="hs-name-stack">
                              <button
                                type="button"
                                className="hs-record-link"
                                onClick={(e) => { e.stopPropagation(); handleEdit(company); }}
                              >
                                {company.name}
                              </button>
                            </div>
                          </div>
                        </td>
                        <td onClick={(e) => e.stopPropagation()}>
                          {(() => {
                            const href = safeHttpUrl(company.website) || (company.domain ? safeHttpUrl(`https://${company.domain}`) : null);
                            if (href && company.domain) {
                              return (
                                <a href={href} target="_blank" rel="noreferrer" className="hs-email-link">
                                  <span className="truncate">{company.domain}</span>
                                  <ExternalLink size={12} />
                                </a>
                              );
                            }
                            return company.domain ? <span className="truncate">{company.domain}</span> : <span className="hs-muted">--</span>;
                          })()}
                        </td>
                        <td>{company.industry || <span className="hs-muted">--</span>}</td>
                        <td>{company.size_band || <span className="hs-muted">--</span>}</td>
                        <td>
                          <span className={company.is_client ? 'crm-purple-pill' : 'crm-beige-pill'}>
                            {company.is_client ? 'Client' : 'Prospect'}
                          </span>
                        </td>
                        <td>
                          <Badge variant={getStatusBadge(company.status)} size="sm" dot>
                            {company.status}
                          </Badge>
                        </td>
                        <td>
                          <time dateTime={company.updated_at} className="hs-activity-time">
                            {crmActivityLabel(company.updated_at)}
                          </time>
                        </td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button
                              type="button"
                              title="Edit company"
                              aria-label={`Edit ${company.name}`}
                              onClick={() => handleEdit(company)}
                            >
                              <Pencil size={13} />
                            </button>
                            <button
                              type="button"
                              className="is-danger"
                              title="Archive company"
                              aria-label={`Archive ${company.name}`}
                              onClick={() => handleDelete(company)}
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
            <CrmCompanyCards items={sortedCompanies} selected={selectedIds} onSelect={setSelectedIds} onEdit={handleEdit} onArchive={handleDelete} />
          )}
        </CrmState>

        {!loadError && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'company' : 'companies'}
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
                    aria-label="Companies per page"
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
                aria-label="Refresh companies"
                onClick={() => { void fetchCompanies(); }}
                disabled={loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('companies', sortedCompanies, [
                  { key: 'name', label: 'name' },
                  { key: 'domain', label: 'domain' },
                  { key: 'industry', label: 'industry' },
                  { key: 'status', label: 'status' },
                  { key: 'is_client', label: 'is client' },
                  { key: 'email', label: 'email' },
                ])}
                disabled={loading || !sortedCompanies.length}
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

      <Modal busy={submitLoading} isOpen={modalOpen} onClose={() => setModalOpen(false)} title={editingCompany ? 'Edit Company' : 'Create Company'} size="lg" variant="drawer">
        <form className="hs-drawer-form" onSubmit={(e) => { e.preventDefault(); void handleSubmit(false); }} noValidate>
          <div className="hs-drawer-body">
            <FormField label="Company domain name" error={formErrors.domain} required>
              <Input value={formData.domain} onChange={(e) => setFormData({ ...formData, domain: e.target.value })} placeholder="acme.com" />
            </FormField>
            <FormField label="Company name" error={formErrors.name} required>
              <Input value={formData.name} onChange={(e) => setFormData({ ...formData, name: e.target.value })} placeholder="Acme Inc." />
            </FormField>
            <FormField label="Industry" error={formErrors.industry} required>
              <Select value={formData.industry} onChange={(e) => setFormData({ ...formData, industry: e.target.value })}>
                {formData.industry && !industryOptions.some((opt) => opt.value === formData.industry) && (
                  <option value={formData.industry}>{formData.industry}</option>
                )}
                {industryOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>
            <FormField label="Company size">
              <Select value={formData.size_band} onChange={(e) => setFormData({ ...formData, size_band: e.target.value })}>
                {sizeBandOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>
            <FormField label="Status">
              <Select value={formData.status} onChange={(e) => setFormData({ ...formData, status: e.target.value })}>
                {statusOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>
            <FormField label="Account type">
              <label className="flex items-center gap-2 cursor-pointer" style={{ minHeight: '36px' }}>
                <input type="checkbox" checked={formData.is_client} onChange={(e) => setFormData({ ...formData, is_client: e.target.checked })} className="w-4 h-4" style={{ accentColor: 'var(--color-orange)' }} />
                <span className="text-sm font-medium">Mark as active client</span>
              </label>
            </FormField>

            <details
              className="hs-drawer-more"
              open={Boolean(editingCompany && (formData.website || formData.phone || formData.email || formData.address || formData.notes)) || undefined}
            >
              <summary>Website, contact info &amp; notes</summary>
              <div className="hs-drawer-more-fields">
                <FormField label="Website">
                  <Input type="url" value={formData.website} onChange={(e) => setFormData({ ...formData, website: e.target.value })} placeholder="https://acme.com" />
                </FormField>
                <FormField label="Phone number">
                  <Input value={formData.phone} onChange={(e) => setFormData({ ...formData, phone: e.target.value })} placeholder="+1 (555) 123-4567" />
                </FormField>
                <FormField label="Email">
                  <Input type="email" value={formData.email} onChange={(e) => setFormData({ ...formData, email: e.target.value })} placeholder="hello@acme.com" />
                </FormField>
                <FormField label="Address">
                  <Textarea value={formData.address} onChange={(e) => setFormData({ ...formData, address: e.target.value })} placeholder="Company address" rows={2} />
                </FormField>
                <FormField label="Notes">
                  <Textarea value={formData.notes} onChange={(e) => setFormData({ ...formData, notes: e.target.value })} placeholder="Internal notes..." rows={2} />
                </FormField>
              </div>
            </details>
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading}>
              {submitLoading ? 'Saving...' : editingCompany ? 'Save' : 'Create'}
            </button>
            {!editingCompany && (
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
        title="Archive Company"
        message={`Are you sure you want to archive "${deleteConfirm?.name}"? The record will be removed from active views.`}
        confirmText="Archive"
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
