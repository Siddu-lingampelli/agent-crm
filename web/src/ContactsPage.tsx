import { crmActivityLabel, exportCrmPage } from './crm-data';
import { CrmContactCards, CrmState, CrmDialog as Modal } from './CrmUI';
import { workBatch } from './work-data';
import { useRecordRoute } from './useRecordRoute';
import { useState, useEffect, useCallback, useRef, useMemo } from 'react';
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  ArrowUpDown,
  Building2,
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
import { api, ApiError, Contact, ContactCreateInput, Company } from './api';
import { FormField, Input, Textarea, Select, Badge, ConfirmDialog, getStatusBadge, Avatar } from './components';
import { useToastActions } from './ToastContext';

const DEFAULT_PAGE_SIZE = 25;

type ContactSortKey = 'updated_desc' | 'name_asc' | 'email_asc';

const statusOptions = [
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
];

const sortOptions: { value: ContactSortKey; label: string }[] = [
  { value: 'updated_desc', label: 'Recently updated' },
  { value: 'name_asc', label: 'Name (A–Z)' },
  { value: 'email_asc', label: 'Email (A–Z)' },
];

export function ContactsPage() {
  const { success, error: toastError } = useToastActions();
  const [contacts, setContacts] = useState<Contact[]>([]);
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
  const [companyFilter, setCompanyFilter] = useState('');
  const [sortBy, setSortBy] = useState<ContactSortKey>('updated_desc');
  const [filtersOpen, setFiltersOpen] = useState(true);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const requestSequence = useRef(0);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);

  const [modalOpen, setModalOpen] = useState(false);
  const [editingContact, setEditingContact] = useState<Contact | null>(null);
  const [formData, setFormData] = useState<ContactCreateInput>({
    first_name: '', last_name: '', email: '', phone: '', job_title: '',
    company_id: '', owner_id: '', status: 'active', tags: [],
    custom_fields: {}, notes: '',
  });
  const [formErrors, setFormErrors] = useState<Partial<ContactCreateInput>>({});
  const [submitLoading, setSubmitLoading] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<Contact | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [viewMode, setViewMode] = useState<'table' | 'cards'>('table');

  useEffect(() => { setSelectedIds(new Set()); }, [query, statusFilter, companyFilter, page, pageSize]);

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

  const fetchContacts = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setLoadError('');
    try {
      const sortMap: Record<ContactSortKey, { sort: string; order: 'asc' | 'desc' }> = {
        updated_desc: { sort: 'updated_at', order: 'desc' },
        name_asc: { sort: 'first_name', order: 'asc' },
        email_asc: { sort: 'email', order: 'asc' },
      };
      const sortCfg = sortMap[sortBy];
      const response = await api.contacts.list({
        q: debouncedQuery,
        status: statusFilter || undefined,
        company_id: companyFilter || undefined,
        limit: pageSize,
        offset: (page - 1) * pageSize,
        sort: sortCfg.sort,
        order: sortCfg.order,
      });
      if (sequence !== requestSequence.current) return;
      if (page > Math.max(1, Math.ceil(response.total / pageSize))) { setPage(Math.max(1, Math.ceil(response.total / pageSize))); return; }
      setContacts(response.items ?? []);
      setTotal(response.total);
    } catch {
      if (sequence !== requestSequence.current) return;
      setLoadError('Failed to load contacts');
      setContacts([]);
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [debouncedQuery, statusFilter, companyFilter, sortBy, page, pageSize]);

  const fetchCompanies = useCallback(async () => {
    try {
      const response = await api.companies.list({ limit: 1000, status: 'active' });
      setCompanies(response.items ?? []);
    } catch {
      toastError('Could not load company options');
    }
  }, [toastError]);

  useEffect(() => {
    fetchContacts();
    fetchCompanies();
  }, [fetchContacts, fetchCompanies]);

  const sortedContacts = useMemo(() => {
    const items = [...contacts];
    if (sortBy === 'name_asc') {
      items.sort((a, b) => `${a.first_name} ${a.last_name}`.localeCompare(`${b.first_name} ${b.last_name}`));
    } else if (sortBy === 'email_asc') {
      items.sort((a, b) => (a.email || '').localeCompare(b.email || ''));
    } else {
      items.sort((a, b) => (b.updated_at || '').localeCompare(a.updated_at || ''));
    }
    return items;
  }, [contacts, sortBy]);

  const handleCreate = () => {
    setEditingContact(null);
    setFormData({
      first_name: '', last_name: '', email: '', phone: '', job_title: '',
      company_id: '', owner_id: '', status: 'active', tags: [],
      custom_fields: {}, notes: '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleEdit = (contact: Contact) => {
    setEditingContact(contact);
    setFormData({
      first_name: contact.first_name, last_name: contact.last_name,
      email: contact.email, phone: contact.phone || '',
      job_title: contact.job_title || '', company_id: contact.company_id || '',
      owner_id: contact.owner_id || '', status: contact.status,
      tags: contact.tags || [], custom_fields: contact.custom_fields || {},
      notes: contact.notes || '',
    });
    setFormErrors({});
    setModalOpen(true);
  };

  const handleDelete = (contact: Contact) => setDeleteConfirm(contact);

  const handleBulkArchive = async () => {
    if (submitLoading) return;
    setSubmitLoading(true);
    try {
      const result = await workBatch([...selectedIds], api.contacts.archive);
      setSelectedIds(new Set(result.failed));
      if (result.failed.length) {
        toastError(result.succeeded.length + ' archived; ' + result.failed.length + ' failed. Retry the selected records.');
      } else {
        success(result.succeeded.length + ' archived successfully');
      }
      await fetchContacts();
    } finally { setSubmitLoading(false); }
  };

  const confirmDelete = async () => {
    if (!deleteConfirm) return;
    setSubmitLoading(true);
    try {
      await api.contacts.archive(deleteConfirm.id);
      success('Contact archived successfully');
      fetchContacts();
    } catch {
      toastError('Failed to archive contact');
    } finally {
      setSubmitLoading(false);
      setDeleteConfirm(null);
    }
  };

  const handleImportUpload = async () => {
    if (!importFile || importing) return;
    setImporting(true);
    try {
      await api.upload('/contacts/import', importFile);
      success('Contacts imported successfully');
      setImportFile(null);
      if (fileInputRef.current) fileInputRef.current.value = '';
      await fetchContacts();
    } catch (error) {
      toastError(error instanceof Error ? error.message : 'Import failed');
    } finally {
      setImporting(false);
    }
  };

  const validateForm = () => {
    const errors: Partial<ContactCreateInput> = {};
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

  const resetContactForm = () => {
    setFormData({
      first_name: '', last_name: '', email: '', phone: '', job_title: '',
      company_id: '', owner_id: '', status: 'active', tags: [],
      custom_fields: {}, notes: '',
    });
    setFormErrors({});
  };

  const handleSubmit = async (addAnother = false) => {
    if (!validateForm()) return;
    setSubmitLoading(true);
    try {
      if (editingContact) {
        await api.contacts.update(editingContact.id, formData);
        success('Contact updated successfully');
        setModalOpen(false);
      } else {
        await api.contacts.create(formData);
        success('Contact created successfully');
        if (addAnother) resetContactForm();
        else setModalOpen(false);
      }
      fetchContacts();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) toastError(err.message);
      else toastError('Failed to save contact');
    } finally {
      setSubmitLoading(false);
    }
  };

  const hasActiveFilters = !!statusFilter || !!companyFilter;
  const activeFilterCount = Number(!!statusFilter) + Number(!!companyFilter);

  const clearFilters = () => {
    setStatusFilter('');
    setCompanyFilter('');
    setQuery('');
    setPage(1);
  };

  const allVisibleSelected = sortedContacts.length > 0 && sortedContacts.every((c) => selectedIds.has(c.id));
  const toggleSelectAll = () => {
    if (allVisibleSelected) setSelectedIds(new Set());
    else setSelectedIds(new Set(sortedContacts.map((c) => c.id)));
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

  useRecordRoute({ getRecord: api.contacts.get, onCreate: handleCreate, onRecord: handleEdit, onError: message => toastError(message) });

  return (
    <div className="crm-area crm-contacts hs-crm-page">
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
          <h1 className="hs-title">Contacts</h1>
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
            aria-label="Import contacts CSV"
            onClick={() => fileInputRef.current?.click()}
            disabled={loading || !!loadError || importing}
          >
            <ArrowUpFromLine size={15} />
          </button>
          <button
            type="button"
            className="hs-circle-btn"
            title="Refresh contacts"
            aria-label="Refresh contacts"
            onClick={() => { void fetchContacts(); }}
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
            Add contact
          </button>
        </div>
      </header>

      <nav className="hs-view-tabs" aria-label="Contact views">
        {[
          { value: '', label: 'All contacts' },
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

      <section className="hs-workspace" aria-label="contacts records">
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
                  aria-label="Search contacts"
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
                  onChange={(e) => setSortBy(e.target.value as ContactSortKey)}
                  aria-label="Sort contacts by"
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
                  aria-label="Filter by contact status"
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
                  value={companyFilter}
                  onChange={(e) => { setCompanyFilter(e.target.value); setPage(1); }}
                  aria-label="Filter by company"
                >
                  <option value="">Company</option>
                  {companies.map((c) => (
                    <option key={c.id} value={c.id}>{c.name}</option>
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

        <CrmState loading={loading} error={loadError} empty={!sortedContacts.length} onRetry={fetchContacts} onCreate={handleCreate} noun="contacts" filtered={!!query || hasActiveFilters}>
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
                        aria-label="Select all contacts on this page"
                      />
                    </th>
                    <th>Name</th>
                    <th>Email</th>
                    <th>Phone Number</th>
                    <th>Primary company</th>
                    <th>Status</th>
                    <th>Last activity</th>
                    <th className="hs-col-actions" aria-label="Actions" />
                  </tr>
                </thead>
                <tbody>
                  {sortedContacts.map((contact) => {
                    const checked = selectedIds.has(contact.id);
                    const fullName = `${contact.first_name} ${contact.last_name}`.trim();
                    const company = companies.find(co => co.id === contact.company_id);
                    return (
                      <tr
                        key={contact.id}
                        className={checked ? 'is-selected' : undefined}
                        onClick={() => handleEdit(contact)}
                      >
                        <td className="hs-col-check" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleRowSelection(contact.id)}
                            aria-label={`Select ${fullName}`}
                          />
                        </td>
                        <td>
                          <div className="hs-name-cell">
                            <span className="hs-row-chevron" aria-hidden="true">
                              <ChevronRight size={14} />
                            </span>
                            <Avatar name={fullName} size="sm" />
                            <div className="hs-name-stack">
                              <button
                                type="button"
                                className="hs-record-link"
                                onClick={(e) => { e.stopPropagation(); handleEdit(contact); }}
                              >
                                {fullName}
                              </button>
                              {contact.job_title && <span className="hs-subline">{contact.job_title}</span>}
                            </div>
                          </div>
                        </td>
                        <td onClick={(e) => e.stopPropagation()}>
                          {contact.email ? (
                            <a href={`mailto:${contact.email}`} className="hs-email-link">
                              <span className="truncate">{contact.email}</span>
                              <ExternalLink size={12} />
                            </a>
                          ) : (
                            <span className="hs-muted">--</span>
                          )}
                        </td>
                        <td onClick={(e) => e.stopPropagation()}>
                          {contact.phone ? (
                            <a href={`tel:${contact.phone}`} className="hs-tabular hs-email-link">{contact.phone}</a>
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
                          <Badge variant={getStatusBadge(contact.status)} size="sm" dot>
                            {contact.status}
                          </Badge>
                        </td>
                        <td>
                          <time dateTime={contact.updated_at} className="hs-activity-time">
                            {crmActivityLabel(contact.updated_at)}
                          </time>
                        </td>
                        <td className="hs-col-actions" onClick={(e) => e.stopPropagation()}>
                          <div className="hs-row-actions">
                            <button
                              type="button"
                              title="Edit contact"
                              aria-label={`Edit ${fullName}`}
                              onClick={() => handleEdit(contact)}
                            >
                              <Pencil size={13} />
                            </button>
                            <button
                              type="button"
                              className="is-danger"
                              title="Archive contact"
                              aria-label={`Archive ${fullName}`}
                              onClick={() => handleDelete(contact)}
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
            <CrmContactCards items={sortedContacts} companies={companies} selected={selectedIds} onSelect={setSelectedIds} onEdit={handleEdit} onArchive={handleDelete} />
          )}
        </CrmState>

        {!loadError && (
          <footer className="hs-footer">
            <div className="hs-footer-left">
              <span className="hs-total-pill">
                {total.toLocaleString()} {total === 1 ? 'contact' : 'contacts'}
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
                    aria-label="Contacts per page"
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
                aria-label="Refresh contacts"
                onClick={() => { void fetchContacts(); }}
                disabled={loading}
              >
                <RefreshCw size={14} />
              </button>
              <button
                type="button"
                className="hs-footer-pill-btn"
                onClick={() => exportCrmPage('contacts', sortedContacts, [
                  { key: 'first_name', label: 'first name' },
                  { key: 'last_name', label: 'last name' },
                  { key: 'email', label: 'email' },
                  { key: 'phone', label: 'phone' },
                  { key: 'company_id', label: 'company id' },
                  { key: 'status', label: 'status' },
                ])}
                disabled={loading || !sortedContacts.length}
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

      <Modal busy={submitLoading} isOpen={modalOpen} onClose={() => setModalOpen(false)} title={editingContact ? 'Edit Contact' : 'Create Contact'} size="lg" variant="drawer">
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
            <FormField label="Job title">
              <Input value={formData.job_title} onChange={(e) => setFormData({ ...formData, job_title: e.target.value })} placeholder="Head of Operations" />
            </FormField>
            <FormField label="Phone number">
              <Input value={formData.phone} onChange={(e) => setFormData({ ...formData, phone: e.target.value })} placeholder="+1 (555) 123-4567" />
            </FormField>
            <FormField label="Primary company">
              <Select value={formData.company_id} onChange={(e) => setFormData({ ...formData, company_id: e.target.value })}>
                <option value="">Select company (optional)</option>
                {companies.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </Select>
            </FormField>
            <FormField label="Status">
              <Select value={formData.status} onChange={(e) => setFormData({ ...formData, status: e.target.value })}>
                {statusOptions.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
              </Select>
            </FormField>

            <details
              className="hs-drawer-more"
              open={Boolean(editingContact && formData.notes) || undefined}
            >
              <summary>Notes</summary>
              <div className="hs-drawer-more-fields">
                <FormField label="Notes">
                  <Textarea value={formData.notes} onChange={(e) => setFormData({ ...formData, notes: e.target.value })} placeholder="Internal notes..." rows={3} />
                </FormField>
              </div>
            </details>
          </div>
          <div className="hs-drawer-footer">
            <button type="submit" className="hs-btn-create" disabled={submitLoading}>
              {submitLoading ? 'Saving...' : editingContact ? 'Save' : 'Create'}
            </button>
            {!editingContact && (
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
        title="Archive Contact"
        message={`Are you sure you want to archive "${deleteConfirm?.first_name} ${deleteConfirm?.last_name}"? The record will be removed from active views.`}
        confirmText="Archive"
        variant="danger"
        loading={submitLoading}
      />
    </div>
  );
}
