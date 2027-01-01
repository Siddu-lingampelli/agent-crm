import './Crm.css';
import './MailGmail.css';
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowLeft,
  CheckCheck,
  ChevronRight,
  Clock3,
  ExternalLink,
  FileText,
  Film,
  Inbox,
  Mail,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  Send,
  Trash2,
  Video,
  X,
} from 'lucide-react';
import { api, safeHttpUrl, type Email, type EmailTemplate } from './api';
import { useAdminData } from './admin-data';
import { FormField, Input, Select, Textarea } from './components';
import { CrmDialog } from './CrmUI';
import { AutomationButton as Button, AutomationDialog as Dialog, AutomationLoading as Loading, AutomationMessage as Message, AutomationPagination as Pagination, AutomationStatus as Status } from './AutomationUI';
import { automationDate, errorMessage, useDebouncedSearch } from './automation-data';
import { extractMailMedia, mailPreview, sandboxEmailHTML } from './communications-data';

type EditorState = { email?: Email; template?: EmailTemplate; source?: EmailTemplate; templateMode?: boolean };
type ConfirmAction = { kind: 'approve' | 'send' | 'delete'; email: Email } | { kind: 'retry' } | { kind: 'template-delete'; template: EmailTemplate };

const folders = [
  { id: 'all', label: 'All outbox', icon: Inbox },
  { id: 'draft', label: 'Drafts', icon: Pencil },
  { id: 'queued', label: 'Queued', icon: Clock3 },
  { id: 'sending', label: 'Sending', icon: Send },
  { id: 'sent', label: 'Sent', icon: CheckCheck },
  { id: 'failed', label: 'Failed', icon: RotateCcw },
  { id: 'templates', label: 'Templates', icon: FileText },
];

function ComposeEditor({
  editor,
  templates,
  onClose,
  onSaved,
}: {
  editor: EditorState;
  templates: EmailTemplate[];
  onClose: () => void;
  onSaved: (record: Email | EmailTemplate, sendNow?: boolean) => void;
}) {
  const initial = editor.email ?? editor.template ?? editor.source;
  const isTemplate = !!editor.templateMode;
  const [fields, setFields] = useState({
    name: editor.template?.name ?? '',
    to: editor.email?.to ?? '',
    cc: editor.email?.cc ?? '',
    bcc: editor.email?.bcc ?? '',
    subject: initial?.subject ?? '',
    body: initial?.body ?? '',
    body_html: initial?.body_html ?? '',
    video_url: '',
    related_type: editor.email?.related_type ?? '',
    related_id: editor.email?.related_id ?? '',
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [createdDraftId, setCreatedDraftId] = useState('');
  const [approvedDraftId, setApprovedDraftId] = useState('');
  const [saving, setSaving] = useState(false);

  const update = (key: keyof typeof fields, value: string) => {
    setFields((previous) => ({ ...previous, [key]: value }));
    setErrors((previous) => ({ ...previous, [key]: '' }));
  };

  async function save(sendNow = false) {
    if (saving) return;
    const validation: Record<string, string> = {};
    if (isTemplate && !fields.name.trim()) validation.name = 'Enter a template name.';
    if (!isTemplate && !fields.to.trim()) validation.to = 'Enter a recipient.';
    if (!fields.subject.trim()) validation.subject = 'Enter a subject.';
    if (!fields.body.trim() && !fields.body_html.trim() && !fields.video_url.trim()) {
      validation.body = 'Write a message, add a video link, or provide HTML content.';
    }
    if (!isTemplate && fields.video_url.trim() && !safeHttpUrl(fields.video_url.trim())) {
      validation.video_url = 'Enter a valid http:// or https:// video link.';
    }
    if (!isTemplate && !editor.email && !!fields.related_type !== !!fields.related_id) {
      validation.related_id = 'Choose a record type and ID, or leave both empty.';
    }
    setErrors(validation);
    if (Object.keys(validation).length) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"]')?.focus());
      return;
    }

    setSaving(true);
    setError('');
    try {
      const composedBody = fields.video_url.trim()
        ? `${fields.body.trim()}\n\nVideo message: ${fields.video_url.trim()}`.trim()
        : fields.body;
      let record: Email | EmailTemplate;
      if (isTemplate) {
        const data = { name: fields.name.trim(), subject: fields.subject.trim(), body: composedBody, body_html: fields.body_html };
        record = editor.template ? await api.emailTemplates.update(editor.template.id, data) : await api.emailTemplates.create(data);
        onSaved(record, false);
      } else {
        const data = {
          to: fields.to.trim(),
          cc: fields.cc.trim(),
          bcc: fields.bcc.trim(),
          subject: fields.subject.trim(),
          body: composedBody,
          body_html: fields.body_html,
        };
        const existingId = editor.email?.id || createdDraftId;
        if (approvedDraftId) {
          if (!sendNow) return;
          await api.emails.send(approvedDraftId);
          record = { ...(editor.email ?? ({ id: approvedDraftId } as Email)), ...data, status: 'queued' };
        } else {
          record = existingId
            ? await api.emails.update(existingId, data)
            : await api.emails.create({ ...data, related_type: fields.related_type, related_id: fields.related_id });
          if (!existingId) setCreatedDraftId(record.id);
          if (sendNow) {
            await api.emails.approve(record.id);
            setApprovedDraftId(record.id);
            await api.emails.send(record.id);
          }
        }
        onSaved(record, sendNow);
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog
      isOpen
      onClose={onClose}
      title={isTemplate ? (editor.template ? 'Edit Template' : 'New Template') : editor.email ? 'Edit Draft' : 'New Message'}
      variant="drawer"
      busy={saving}
    >
      <form
        className="hs-drawer-form"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          void save(false);
        }}
      >
        <div className="hs-drawer-body">
          {error && <Message message={error} error />}
          {isTemplate ? (
            <FormField label="Template name" error={errors.name} required>
              <Input value={fields.name} onChange={(e) => update('name', e.target.value)} placeholder="Follow-up intro" disabled={saving} />
            </FormField>
          ) : (
            <>
              <FormField label="To" error={errors.to} required>
                <Input value={fields.to} onChange={(e) => update('to', e.target.value)} placeholder="name@company.com" autoComplete="off" disabled={saving || Boolean(approvedDraftId)} />
              </FormField>
              {!!templates.length && !editor.email && !approvedDraftId && (
                <FormField label="Template">
                  <Select
                    defaultValue=""
                    onChange={(e) => {
                      const template = templates.find((value) => value.id === e.target.value);
                      if (template) {
                        setFields((previous) => ({
                          ...previous,
                          subject: template.subject,
                          body: template.body,
                          body_html: template.body_html,
                        }));
                      }
                    }}
                    disabled={saving}
                  >
                    <option value="">Choose a template (optional)</option>
                    {templates.map((template) => (
                      <option key={template.id} value={template.id}>{template.name}</option>
                    ))}
                  </Select>
                </FormField>
              )}
            </>
          )}

          <FormField label="Subject" error={errors.subject} required>
            <Input value={fields.subject} onChange={(e) => update('subject', e.target.value)} placeholder="Subject" disabled={saving || Boolean(approvedDraftId)} />
          </FormField>

          <FormField label="Message" error={errors.body} required>
            <Textarea value={fields.body} onChange={(e) => update('body', e.target.value)} placeholder="Write your message..." rows={7} disabled={saving || Boolean(approvedDraftId)} />
          </FormField>

          {!isTemplate && (
            <FormField label="Video mail link (optional)" error={errors.video_url} helpText="Embeds a Loom, YouTube, Vimeo, or MP4 video card.">
              <Input value={fields.video_url} onChange={(e) => update('video_url', e.target.value)} placeholder="https://www.loom.com/share/..." disabled={saving || Boolean(approvedDraftId)} />
            </FormField>
          )}

          <details className="hs-drawer-more" open={!isTemplate && Boolean(errors.related_id) || undefined}>
            <summary>{isTemplate ? 'HTML content' : 'Cc / Bcc, HTML & CRM link'}</summary>
            <div className="hs-drawer-more-fields">
              {!isTemplate && (
                <>
                  <FormField label="Cc">
                    <Input value={fields.cc} onChange={(e) => update('cc', e.target.value)} disabled={saving || Boolean(approvedDraftId)} />
                  </FormField>
                  <FormField label="Bcc">
                    <Input value={fields.bcc} onChange={(e) => update('bcc', e.target.value)} disabled={saving || Boolean(approvedDraftId)} />
                  </FormField>
                </>
              )}
              <FormField label="HTML message (optional)">
                <Textarea value={fields.body_html} onChange={(e) => update('body_html', e.target.value)} rows={4} className="au-code-input" disabled={saving || Boolean(approvedDraftId)} />
              </FormField>
              {!isTemplate && (
                <>
                  <FormField label="Related record type">
                    <Select value={fields.related_type} onChange={(e) => update('related_type', e.target.value)} disabled={saving || !!editor.email}>
                      <option value="">None</option>
                      {['contact', 'company', 'lead', 'deal', 'task', 'project'].map((value) => (
                        <option key={value}>{value}</option>
                      ))}
                    </Select>
                  </FormField>
                  <FormField label="Related record ID" error={errors.related_id}>
                    <Input value={fields.related_id} onChange={(e) => update('related_id', e.target.value)} disabled={saving || !!editor.email} />
                  </FormField>
                </>
              )}
            </div>
          </details>
        </div>

        <div className="hs-drawer-footer">
          {!isTemplate && (!editor.email || editor.email.status === 'draft') && (
            <button type="button" className="hs-btn-create" onClick={() => void save(true)} disabled={saving}>
              <Send size={13} />
              {saving ? 'Sending...' : approvedDraftId ? 'Retry send' : 'Send now'}
            </button>
          )}
          {!approvedDraftId && (
            <button type="submit" className={isTemplate ? 'hs-btn-create' : 'hs-btn-secondary'} disabled={saving}>
              {saving ? 'Saving...' : isTemplate ? 'Save template' : 'Save draft'}
            </button>
          )}
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}

function EmailReader({
  email,
  onBack,
  onEdit,
  onAction,
}: {
  email: Email;
  onBack: () => void;
  onEdit: () => void;
  onAction: (action: ConfirmAction) => void;
}) {
  const [html, setHtml] = useState(!email.body && !!email.body_html);
  const [activeMediaUrl, setActiveMediaUrl] = useState<string | null>(null);
  const mediaItems = useMemo(() => extractMailMedia(email.body || '', email.body_html || ''), [email.body, email.body_html]);

  return (
    <section className="gm-reader" aria-label="Email reading pane">
      <div className="gm-reader-toolbar">
        <button type="button" className="gm-pill-action" onClick={onBack}>
          <ArrowLeft size={14} />
          Back to outbox
        </button>
        <div className="gm-reader-tools">
          <Status status={email.status} />
          {email.status === 'draft' && (
            <>
              <button type="button" className="gm-pill-action" onClick={onEdit}>
                <Pencil size={13} />
                Edit draft
              </button>
              <button type="button" className="gm-pill-action is-primary" onClick={() => onAction({ kind: 'approve', email })}>
                <CheckCheck size={13} />
                Approve
              </button>
              <button type="button" className="gm-icon-btn" aria-label="Delete draft" onClick={() => onAction({ kind: 'delete', email })}>
                <Trash2 size={14} />
              </button>
            </>
          )}
          {email.status === 'queued' && (
            <button type="button" className="gm-pill-action is-primary" onClick={() => onAction({ kind: 'send', email })}>
              <Send size={13} />
              Send
            </button>
          )}
          {email.status === 'failed' && (
            <button type="button" className="gm-pill-action is-primary" onClick={() => onAction({ kind: 'retry' })}>
              <RotateCcw size={13} />
              Retry failed
            </button>
          )}
        </div>
      </div>

      <div className="gm-reader-header">
        <div className="gm-reader-subject-row">
          <h2 className="gm-reader-subject">{email.subject}</h2>
          {mediaItems.length > 0 && (
            <span className="gm-video-badge">
              <Video size={11} />
              {mediaItems.length} {mediaItems.length === 1 ? 'video / media' : 'videos / media'}
            </span>
          )}
          {email.related_id && (
            <span className="gm-crm-badge">
              {email.related_type}
            </span>
          )}
        </div>

        <div className="gm-reader-sender-row">
          <span className="gm-reader-avatar" aria-hidden="true">
            {email.to.slice(0, 1).toUpperCase()}
          </span>
          <div className="gm-reader-sender-meta">
            <strong>To {email.to}</strong>
            <span>
              {email.cc ? `Cc: ${email.cc} · ` : ''}
              {email.provider || 'Outgoing mail'}
            </span>
          </div>
          <time className="gm-reader-date" dateTime={email.sent_at || email.created_at}>
            {automationDate(email.sent_at || email.created_at)}
          </time>
        </div>
      </div>

      {email.status === 'failed' && email.error_message && (
        <div className="p-4"><Message message={email.error_message} error /></div>
      )}

      {mediaItems.length > 0 && (
        <div className="gm-media-strip">
          {mediaItems.map((media) => {
            const isPlaying = activeMediaUrl === media.url;
            const safeLink = safeHttpUrl(media.url);
            return (
              <div className="gm-media-card" key={media.url}>
                <div className="gm-media-card-head">
                  <div className="gm-media-card-title">
                    <Film size={15} />
                    <span>{media.label}</span>
                  </div>
                  <div className="gm-media-actions">
                    {(media.embedUrl || media.kind === 'video') && (
                      <button
                        type="button"
                        className="gm-media-btn"
                        onClick={() => setActiveMediaUrl(isPlaying ? null : media.url)}
                      >
                        <Play size={12} />
                        {isPlaying ? 'Hide player' : 'Play video'}
                      </button>
                    )}
                    {safeLink && (
                      <a href={safeLink} target="_blank" rel="noreferrer" className="gm-media-btn is-ghost">
                        <ExternalLink size={12} />
                        Open link
                      </a>
                    )}
                  </div>
                </div>
                {isPlaying && media.embedUrl && (
                  <iframe
                    className="gm-media-frame"
                    title={media.label}
                    src={media.embedUrl}
                    sandbox="allow-scripts allow-same-origin allow-presentation"
                    allow="autoplay; fullscreen; picture-in-picture"
                    allowFullScreen
                    referrerPolicy="no-referrer"
                  />
                )}
                {isPlaying && media.kind === 'video' && safeLink && (
                  <video className="gm-media-frame" controls src={safeLink} />
                )}
              </div>
            );
          })}
        </div>
      )}

      {email.body_html && (
        <div className="cm-body-format" role="group" aria-label="Message format">
          <button type="button" aria-pressed={!html} onClick={() => setHtml(false)}>Plain text</button>
          <button type="button" aria-pressed={html} onClick={() => setHtml(true)}>HTML preview</button>
          <span>Remote images are blocked.</span>
        </div>
      )}

      <div className="gm-reader-body">
        {html && email.body_html ? (
          <iframe title="Email HTML preview" sandbox="" referrerPolicy="no-referrer" srcDoc={sandboxEmailHTML(email.body_html)} />
        ) : (
          <pre>{email.body || 'This message contains HTML content only. Select HTML preview to read it.'}</pre>
        )}
      </div>
    </section>
  );
}

export function EmailsPage() {
  const [folder, setFolder] = useState('all');
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [related, setRelated] = useState('');
  const [sort, setSort] = useState('updated_at');
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [selectedId, setSelectedId] = useState('');
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [action, setAction] = useState<ConfirmAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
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

  const messages = useAdminData(
    () =>
      api.emails.list({
        q: search || undefined,
        status: ['all', 'templates'].includes(folder) ? undefined : folder,
        related_type: related || undefined,
        sort,
        order: 'desc',
        limit: size,
        offset: (page - 1) * size,
      }),
    `emails:${search}:${folder}:${related}:${sort}:${page}:${size}`,
  );
  const templates = useAdminData(() => api.emailTemplates.list(), 'inbox-templates');

  const items = useMemo(() => messages.data?.items ?? [], [messages.data?.items]);
  const savedTemplates = templates.data?.items ?? [];
  const selected = items.find((email) => email.id === selectedId);
  const templateItems = savedTemplates.filter((template) =>
    `${template.name} ${template.subject} ${template.body}`.toLowerCase().includes(search.toLowerCase()),
  );

  useEffect(() => {
    if (selectedId && items.length && !items.some((email) => email.id === selectedId)) setSelectedId('');
  }, [items, selectedId]);

  function changeFolder(value: string) {
    setFolder(value);
    setPage(1);
    setSelectedId('');
  }

  function confirm(value: ConfirmAction) {
    setError('');
    setAction(value);
  }

  async function perform() {
    if (!action || busy) return;
    setBusy(true);
    setError('');
    try {
      if (action.kind === 'approve') {
        await api.emails.approve(action.email.id);
        setFolder('queued');
        setPage(1);
        setSelectedId(action.email.id);
        setNotice('Email approved and queued. Use Send to start delivery.');
      } else if (action.kind === 'send') {
        await api.emails.send(action.email.id);
        setFolder('all');
        setPage(1);
        setNotice('Email queued for delivery.');
      } else if (action.kind === 'delete') {
        await api.emails.archive(action.email.id);
        setSelectedId('');
        if (items.length === 1 && page > 1) setPage((value) => value - 1);
        setNotice('Draft deleted.');
      } else if (action.kind === 'template-delete') {
        await api.emailTemplates.archive(action.template.id);
        templates.refresh();
        setNotice('Template deleted.');
      } else {
        const result = await api.emails.retryFailed();
        setNotice(`${result.retried} failed emails queued for retry.`);
        setFolder('all');
        setPage(1);
      }
      messages.refresh();
      setAction(null);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const actionTitle =
    action?.kind === 'approve'
      ? 'Approve email?'
      : action?.kind === 'send'
        ? 'Send email?'
        : action?.kind === 'retry'
          ? 'Retry failed emails?'
          : action?.kind === 'template-delete'
            ? 'Delete template?'
            : 'Delete draft?';

  return (
    <div className="gm-mail-page">
      <header className="gm-topbar">
        <div className="gm-topbar-left">
          <h1 className="gm-title">Outbox</h1>
          <div className="gm-search-pill">
            <Search size={15} />
            <input
              ref={searchInputRef}
              type="search"
              value={query}
              onChange={(e) => { setQuery(e.target.value); setPage(1); setSelectedId(''); }}
              placeholder={folder === 'templates' ? 'Search templates ( / )' : 'Search outgoing mail ( / )'}
              aria-label="Search outbox"
            />
            {query && (
              <button type="button" className="gm-search-clear" aria-label="Clear search" onClick={() => { setQuery(''); setPage(1); }}>
                <X size={13} />
              </button>
            )}
          </div>
        </div>

        <div className="gm-topbar-actions">
          <button
            type="button"
            className="gm-icon-btn"
            title="Refresh"
            aria-label="Refresh outbox"
            onClick={folder === 'templates' ? templates.refresh : messages.refresh}
          >
            <RefreshCw size={15} className={(folder === 'templates' ? templates.loading : messages.loading) ? 'au-spin' : ''} />
          </button>
          <button
            type="button"
            className="gm-pill-action is-primary"
            onClick={() => setEditor(folder === 'templates' ? { templateMode: true } : {})}
          >
            <Plus size={15} />
            {folder === 'templates' ? 'New template' : 'Compose'}
          </button>
        </div>
      </header>

      {notice && <Message message={notice} onClose={() => setNotice('')} />}

      <section className="gm-shell">
        <aside className="gm-rail">
          <button
            type="button"
            className="gm-compose-btn"
            onClick={() => setEditor(folder === 'templates' ? { templateMode: true } : {})}
          >
            <Pencil size={16} />
            {folder === 'templates' ? 'New template' : 'Compose'}
          </button>

          <nav className="gm-nav" aria-label="Email folders">
            {folders.map((item) => (
              <button
                key={item.id}
                type="button"
                className={folder === item.id ? 'is-active' : undefined}
                aria-pressed={folder === item.id}
                onClick={() => changeFolder(item.id)}
              >
                <item.icon size={16} />
                <span>{item.label}</span>
                {folder === item.id && (
                  <small>{folder === 'templates' ? savedTemplates.length : messages.data?.total ?? '—'}</small>
                )}
              </button>
            ))}
          </nav>

          <div className="gm-rail-footer">
            <span className="gm-rail-label">Delivery flow</span>
            <p className="text-xs text-muted px-2 leading-relaxed m-0">
              Compose drafts, attach video links, approve, and track delivery.
            </p>
          </div>
        </aside>

        <div className="gm-main">
          {!selected && folder !== 'templates' && (
            <div className="gm-list-toolbar">
              <div className="gm-list-tabs">
                <select
                  className="gm-inline-select"
                  value={related}
                  onChange={(e) => { setRelated(e.target.value); setPage(1); setSelectedId(''); }}
                  aria-label="Related record filter"
                >
                  <option value="">All record types</option>
                  {['contact', 'company', 'lead', 'deal', 'task', 'project'].map((value) => (
                    <option key={value} value={value}>{value}</option>
                  ))}
                </select>
                <select
                  className="gm-inline-select"
                  value={sort}
                  onChange={(e) => { setSort(e.target.value); setPage(1); }}
                  aria-label="Sort email"
                >
                  <option value="updated_at">Recently updated</option>
                  <option value="created_at">Recently created</option>
                </select>
                {(query || related) && (
                  <button
                    type="button"
                    className="gm-chip-filter is-active"
                    onClick={() => { setQuery(''); setRelated(''); setPage(1); }}
                  >
                    Clear filters
                  </button>
                )}
              </div>
              <div className="gm-list-meta">
                <span>{items.length} of {messages.data?.total ?? 0}</span>
              </div>
            </div>
          )}

          {folder === 'templates' ? (
            <>
              {templates.error && <div className="p-4"><Message message={templates.error} error onRetry={templates.refresh} /></div>}
              {templates.loading && !templates.data ? (
                <div className="p-6"><Loading /></div>
              ) : templates.error && !templates.data ? null : !templateItems.length ? (
                <div className="gm-empty">
                  <span className="gm-empty-icon"><FileText size={22} /></span>
                  <h3>{query ? 'No matching templates' : 'No templates yet'}</h3>
                  <p>{query ? 'Try another search term.' : 'Save reusable email templates for quick outreach.'}</p>
                  <button type="button" className="gm-pill-action is-primary" onClick={() => setEditor({ templateMode: true })}>
                    <Plus size={14} />
                    New template
                  </button>
                </div>
              ) : (
                <div className="cm-template-grid">
                  {templateItems.map((template) => (
                    <article className="cm-template-card" key={template.id}>
                      <span className="cm-template-icon"><FileText size={18} /></span>
                      <h2>{template.name}</h2>
                      <p className="cm-template-subject">{template.subject}</p>
                      <p>{mailPreview(template.body ?? '', template.body_html ?? '') || 'No message preview'}</p>
                      <span>Updated {automationDate(template.updated_at)}</span>
                      <div>
                        <Button primary onClick={() => setEditor({ source: template })}>Use template<ChevronRight size={13} /></Button>
                        <button type="button" aria-label={`Edit ${template.name}`} className="au-icon-button" onClick={() => setEditor({ templateMode: true, template })}><Pencil size={14} /></button>
                        <button type="button" aria-label={`Delete ${template.name}`} className="au-icon-button" onClick={() => confirm({ kind: 'template-delete', template })}><Trash2 size={14} /></button>
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </>
          ) : (
            <>
              {messages.error && <div className="p-4"><Message message={messages.error} error onRetry={messages.refresh} /></div>}
              {messages.loading && !messages.data ? (
                <div className="p-6"><Loading /></div>
              ) : messages.error && !messages.data ? null : selected ? (
                <EmailReader
                  key={selected.id}
                  email={selected}
                  onBack={() => setSelectedId('')}
                  onEdit={() => setEditor({ email: selected })}
                  onAction={confirm}
                />
              ) : !items.length ? (
                <div className="gm-empty">
                  <span className="gm-empty-icon"><Mail size={22} /></span>
                  <h3>{query || related ? 'No matching messages' : folder === 'all' ? 'No outgoing messages' : `No ${folder} messages`}</h3>
                  <p>{query || related ? 'Try another search or clear your filters.' : 'Compose an email or video message to send or save as a draft.'}</p>
                  <button type="button" className="gm-pill-action is-primary" onClick={() => setEditor({})}>
                    <Plus size={14} />
                    Compose
                  </button>
                </div>
              ) : (
                <div className="gm-rows" role="region" aria-label="Outgoing messages">
                  {items.map((email) => {
                    const mediaCount = extractMailMedia(email.body ?? '', email.body_html ?? '').length;
                    return (
                      <div
                        key={email.id}
                        className={`gm-row${email.status === 'draft' ? ' is-unread' : ''}`}
                        onClick={() => setSelectedId(email.id)}
                      >
                        <span className="gm-row-avatar" aria-hidden="true">
                          {email.to.slice(0, 1).toUpperCase()}
                        </span>
                        <span className="gm-row-sender">To {email.to}</span>
                        <span className="gm-row-content">
                          <button
                            type="button"
                            className="gm-row-subject hs-record-link"
                            onClick={(e) => { e.stopPropagation(); setSelectedId(email.id); }}
                          >
                            {email.subject}
                          </button>
                          <span className="gm-row-snippet">— {mailPreview(email.body ?? '', email.body_html ?? '') || 'No preview available'}</span>
                          {mediaCount > 0 && (
                            <span className="gm-video-badge">
                              <Video size={10} />
                              Video
                            </span>
                          )}
                          <Status status={email.status} />
                        </span>
                        <span className="gm-row-right">
                          <span className="gm-row-time">{automationDate(email.updated_at)}</span>
                          <span className="gm-row-hover-actions" onClick={(e) => e.stopPropagation()}>
                            {email.status === 'draft' && (
                              <>
                                <button type="button" title="Edit draft" aria-label="Edit draft" onClick={() => setEditor({ email })}>
                                  <Pencil size={13} />
                                </button>
                                <button type="button" title="Delete draft" aria-label="Delete draft" onClick={() => confirm({ kind: 'delete', email })}>
                                  <Trash2 size={13} />
                                </button>
                              </>
                            )}
                            {email.status === 'queued' && (
                              <button type="button" title="Send" aria-label="Send email" onClick={() => confirm({ kind: 'send', email })}>
                                <Send size={13} />
                              </button>
                            )}
                          </span>
                        </span>
                      </div>
                    );
                  })}
                </div>
              )}

              {!selected && !!messages.data?.total && (
                <Pagination
                  page={page}
                  size={size}
                  total={messages.data?.total ?? 0}
                  onPage={(value) => { setPage(value); setSelectedId(''); }}
                  onSize={(value) => { setSize(value); setPage(1); setSelectedId(''); }}
                />
              )}

              {folder === 'failed' && !!items.length && (
                <div className="cm-retry-bar">
                  <p>Retry applies to eligible failed messages across the workspace.</p>
                  <Button onClick={() => confirm({ kind: 'retry' })}><RotateCcw size={14} />Retry failed emails</Button>
                </div>
              )}
            </>
          )}
        </div>
      </section>

      {editor && (
        <ComposeEditor
          editor={editor}
          templates={savedTemplates}
          onClose={() => setEditor(null)}
          onSaved={(record, sendNow) => {
            const templateMode = editor.templateMode;
            setEditor(null);
            setNotice(templateMode ? 'Template saved.' : sendNow ? 'Email queued for delivery.' : 'Draft saved.');
            if (templateMode) {
              templates.refresh();
            } else {
              setFolder(sendNow ? 'all' : 'draft');
              setQuery('');
              setRelated('');
              setPage(1);
              setSelectedId(record.id);
              messages.refresh();
            }
          }}
        />
      )}

      {action && (
        <Dialog
          title={actionTitle}
          description={'email' in action ? action.email.subject : 'template' in action ? action.template.name : undefined}
          onClose={() => setAction(null)}
          busy={busy}
        >
          <div className="au-dialog-body">
            {error && <Message message={error} error />}
            <p className="au-dialog-copy">
              {action.kind === 'send'
                ? `Queue this email for delivery to ${action.email.to}?`
                : action.kind === 'approve'
                  ? `Approve this draft for ${action.email.to} and move it to the queue?`
                  : action.kind === 'retry'
                    ? 'Queue all eligible failed outgoing emails in this workspace for another delivery attempt.'
                    : action.kind === 'template-delete'
                      ? 'Delete this reusable template? Existing email drafts will remain.'
                      : 'Delete this draft? This cannot be undone.'}
            </p>
          </div>
          <div className="au-dialog-footer">
            <Button disabled={busy} onClick={() => setAction(null)}>Cancel</Button>
            <Button
              primary={action.kind !== 'delete' && action.kind !== 'template-delete'}
              className={action.kind === 'delete' || action.kind === 'template-delete' ? 'au-dialog-danger-action' : ''}
              disabled={busy}
              onClick={perform}
            >
              {busy
                ? 'Working...'
                : action.kind === 'send'
                  ? 'Queue for delivery'
                  : action.kind === 'approve'
                    ? 'Approve email'
                    : action.kind === 'retry'
                      ? 'Retry failed emails'
                      : 'Delete'}
            </Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
