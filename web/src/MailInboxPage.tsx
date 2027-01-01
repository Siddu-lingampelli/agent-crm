import './Crm.css';
import './MailGmail.css';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  Archive,
  ArrowLeft,
  ExternalLink,
  Eye,
  EyeOff,
  Film,
  Forward,
  Inbox,
  MailPlus,
  MousePointerClick,
  Pencil,
  Play,
  Plug,
  RefreshCw,
  Reply,
  Search,
  Send,
  Server,
  Trash2,
  Video,
  X,
} from 'lucide-react';
import { api, safeHttpUrl, type InboundMessage, type MailConnection, type MailConnectionCreateInput } from './api';
import { useAdminData } from './admin-data';
import { FormField, Input, Textarea } from './components';
import { CrmDialog } from './CrmUI';
import { AutomationButton as Button, AutomationDialog as Dialog, AutomationLoading as Loading, AutomationMessage as Message, AutomationPagination as Pagination } from './AutomationUI';
import { automationDate, errorMessage, useDebouncedSearch } from './automation-data';
import { extractMailMedia, sandboxEmailHTML } from './communications-data';
import { useToastActions } from './ToastContext';

type EditorState = { connection?: MailConnection } | null;
type OAuthProvider = { id: string; name: string; configured: boolean };
type Folder = 'all' | 'unread' | 'video' | 'archived';

function useOAuthConnect() {
  const [providers, setProviders] = useState<OAuthProvider[] | null>(null);
  const [busyProvider, setBusyProvider] = useState('');
  const [error, setError] = useState('');
  const loadProviders = () => {
    setError('');
    api.mail.oauthProviders().then((d) => setProviders(d.providers)).catch((err) => setError(errorMessage(err)));
  };
  useEffect(() => {
    let active = true;
    api.mail.oauthProviders()
      .then((d) => { if (active) setProviders(d.providers); })
      .catch((err) => { if (active) setError(errorMessage(err)); });
    return () => { active = false; };
  }, []);
  async function connect(provider: string) {
    if (busyProvider) return;
    setBusyProvider(provider);
    setError('');
    try {
      const res = await api.mail.oauthConnect(provider);
      const safeUrl = safeHttpUrl(res.authorization_url);
      if (!safeUrl) {
        setError('Invalid OAuth authorization URL returned by server.');
        setBusyProvider('');
        return;
      }
      window.location.assign(safeUrl);
    } catch (err) {
      setError(errorMessage(err));
      setBusyProvider('');
    }
  }
  return { providers, busyProvider, error, connect, retry: loadProviders, clearError: () => setError('') };
}

function ConnectionEditor({ editor, onClose, onSaved }: { editor: NonNullable<EditorState>; onClose: () => void; onSaved: () => void }) {
  const [fields, setFields] = useState({
    name: editor.connection?.name ?? '',
    email_address: editor.connection?.email_address ?? '',
    imap_host: editor.connection?.imap_host ?? '',
    imap_port: String(editor.connection?.imap_port ?? 993),
    use_tls: editor.connection?.use_tls ?? true,
    username: editor.connection?.username ?? '',
    password: '',
    mailbox: editor.connection?.mailbox ?? 'INBOX',
    poll_interval_seconds: String(editor.connection?.poll_interval_seconds ?? 60),
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const update = (key: keyof typeof fields, value: string | boolean) => {
    setFields((p) => ({ ...p, [key]: value }));
    setErrors((p) => ({ ...p, [key]: '' }));
  };

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (saving) return;
    const validation: Record<string, string> = {};
    if (!fields.name.trim()) validation.name = 'Enter a name.';
    if (!fields.email_address.trim() || !fields.email_address.includes('@')) validation.email_address = 'Enter a valid email address.';
    if (!fields.imap_host.trim()) validation.imap_host = 'Enter the IMAP host.';
    if (!editor.connection && !fields.password) validation.password = 'Enter the IMAP password.';
    const port = Number(fields.imap_port);
    if (!Number.isInteger(port) || port < 1 || port > 65535) validation.imap_port = 'Enter a valid port.';
    const interval = Number(fields.poll_interval_seconds);
    if (!Number.isInteger(interval) || interval < 15) validation.poll_interval_seconds = 'Minimum 15 seconds.';
    setErrors(validation);
    if (Object.keys(validation).length) return;
    setSaving(true);
    setError('');
    try {
      const base = {
        name: fields.name.trim(),
        email_address: fields.email_address.trim(),
        imap_host: fields.imap_host.trim(),
        imap_port: port,
        use_tls: fields.use_tls,
        username: fields.username.trim(),
        mailbox: fields.mailbox.trim() || 'INBOX',
        poll_interval_seconds: interval,
      };
      if (editor.connection) {
        const data: Parameters<typeof api.mail.updateConnection>[1] = { ...base };
        if (fields.password) data.password = fields.password;
        await api.mail.updateConnection(editor.connection.id, data);
      } else {
        const data: MailConnectionCreateInput = { ...base, password: fields.password };
        await api.mail.createConnection(data);
      }
      onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog isOpen onClose={onClose} title={editor.connection ? 'Edit Mailbox' : 'Connect Mailbox (IMAP)'} variant="drawer" busy={saving}>
      <form className="hs-drawer-form" onSubmit={save}>
        <div className="hs-drawer-body">
          {error && <Message message={error} error />}
          <FormField label="Account label" error={errors.name} required>
            <Input value={fields.name} onChange={(e) => update('name', e.target.value)} placeholder="Work inbox" disabled={saving} />
          </FormField>
          <FormField label="Email address" error={errors.email_address} required>
            <Input value={fields.email_address} onChange={(e) => update('email_address', e.target.value)} placeholder="me@company.com" disabled={saving} />
          </FormField>
          <FormField label="IMAP host" error={errors.imap_host} required>
            <Input value={fields.imap_host} onChange={(e) => update('imap_host', e.target.value)} placeholder="imap.gmail.com" disabled={saving} />
          </FormField>
          <div className="hs-drawer-inline-pair">
            <FormField label="Port" error={errors.imap_port} required>
              <Input value={fields.imap_port} onChange={(e) => update('imap_port', e.target.value)} inputMode="numeric" disabled={saving} />
            </FormField>
            <FormField label="Poll (sec)" error={errors.poll_interval_seconds} required>
              <Input value={fields.poll_interval_seconds} onChange={(e) => update('poll_interval_seconds', e.target.value)} inputMode="numeric" disabled={saving} />
            </FormField>
          </div>
          <FormField label="Password / App Password" error={errors.password} required={!editor.connection} helpText={editor.connection ? 'Leave blank to keep stored password.' : 'Encrypted at rest with AES-256-GCM.'}>
            <Input type="password" value={fields.password} onChange={(e) => update('password', e.target.value)} autoComplete="new-password" disabled={saving} />
          </FormField>

          <details className="hs-drawer-more">
            <summary>Advanced IMAP settings</summary>
            <div className="hs-drawer-more-fields">
              <FormField label="Username">
                <Input value={fields.username} onChange={(e) => update('username', e.target.value)} placeholder="Defaults to email address" disabled={saving} />
              </FormField>
              <FormField label="Mailbox folder">
                <Input value={fields.mailbox} onChange={(e) => update('mailbox', e.target.value)} placeholder="INBOX" disabled={saving} />
              </FormField>
              <label className="flex items-center gap-2 cursor-pointer text-sm">
                <input type="checkbox" checked={fields.use_tls} onChange={(e) => update('use_tls', e.target.checked)} disabled={saving} style={{ accentColor: 'var(--color-orange)' }} />
                <span>Use TLS (recommended for port 993)</span>
              </label>
            </div>
          </details>
        </div>
        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Saving...' : editor.connection ? 'Save' : 'Connect'}
          </button>
          <button type="button" className="hs-btn-secondary" onClick={onClose} disabled={saving}>
            Cancel
          </button>
        </div>
      </form>
    </CrmDialog>
  );
}

function QuickComposeDrawer({
  initialTo = '',
  initialSubject = '',
  onClose,
  onCreated,
}: {
  initialTo?: string;
  initialSubject?: string;
  onClose: () => void;
  onCreated: () => void;
}) {
  const { success, error: toastError } = useToastActions();
  const [to, setTo] = useState(initialTo);
  const [subject, setSubject] = useState(initialSubject);
  const [body, setBody] = useState('');
  const [videoUrl, setVideoUrl] = useState('');
  const [draftId, setDraftId] = useState('');
  const [approvedDraftId, setApprovedDraftId] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);

  async function submit(sendNow: boolean) {
    if (saving) return;
    const nextErrors: Record<string, string> = {};
    if (!to.trim()) nextErrors.to = 'Enter a recipient.';
    if (!subject.trim()) nextErrors.subject = 'Enter a subject.';
    if (!body.trim() && !videoUrl.trim()) nextErrors.body = 'Write a message or add a video link.';
    if (videoUrl.trim() && !safeHttpUrl(videoUrl.trim())) nextErrors.videoUrl = 'Enter a valid http:// or https:// link.';
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) {
      window.requestAnimationFrame(() => document.querySelector<HTMLElement>('dialog[open] [aria-invalid="true"]')?.focus());
      return;
    }
    setSaving(true);
    try {
      if (sendNow && approvedDraftId) {
        await api.emails.send(approvedDraftId);
        success('Email queued for delivery.');
      } else {
        const fullBody = videoUrl.trim()
          ? `${body.trim()}\n\nVideo message: ${videoUrl.trim()}`.trim()
          : body.trim();
        const payload = { to: to.trim(), subject: subject.trim(), body: fullBody };
        const created = draftId
          ? await api.emails.update(draftId, payload)
          : await api.emails.create(payload);
        setDraftId(created.id);
        if (sendNow) {
          await api.emails.approve(created.id);
          setApprovedDraftId(created.id);
          await api.emails.send(created.id);
          success('Email queued for delivery.');
        } else {
          success('Saved to Outbox drafts.');
        }
      }
      onCreated();
      onClose();
    } catch (err) {
      toastError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <CrmDialog isOpen onClose={onClose} title="New Message" variant="drawer" busy={saving}>
      <form className="hs-drawer-form" noValidate onSubmit={(e) => { e.preventDefault(); void submit(true); }}>
        <div className="hs-drawer-body">
          <FormField label="To" error={errors.to} required>
            <Input value={to} onChange={(e) => { setTo(e.target.value); setErrors((p) => ({ ...p, to: '' })); }} placeholder="recipient@company.com" disabled={saving || Boolean(approvedDraftId)} />
          </FormField>
          <FormField label="Subject" error={errors.subject} required>
            <Input value={subject} onChange={(e) => { setSubject(e.target.value); setErrors((p) => ({ ...p, subject: '' })); }} placeholder="Subject" disabled={saving || Boolean(approvedDraftId)} />
          </FormField>
          <FormField label="Message" error={errors.body} required>
            <Textarea value={body} onChange={(e) => { setBody(e.target.value); setErrors((p) => ({ ...p, body: '' })); }} placeholder="Write your message..." rows={7} disabled={saving || Boolean(approvedDraftId)} />
          </FormField>
          <FormField label="Video mail link (optional)" error={errors.videoUrl} helpText="Paste a Loom, YouTube, Vimeo, or MP4 link.">
            <Input value={videoUrl} onChange={(e) => { setVideoUrl(e.target.value); setErrors((p) => ({ ...p, videoUrl: '' })); }} placeholder="https://www.loom.com/share/..." disabled={saving || Boolean(approvedDraftId)} />
          </FormField>
        </div>
        <div className="hs-drawer-footer">
          <button type="submit" className="hs-btn-create" disabled={saving}>
            {saving ? 'Sending...' : approvedDraftId ? 'Retry send' : 'Send'}
          </button>
          {!approvedDraftId && (
            <button type="button" className="hs-btn-secondary" onClick={() => void submit(false)} disabled={saving}>
              Save draft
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

function InboundReader({
  message,
  onBack,
  onChanged,
  onReplySent,
}: {
  message: InboundMessage;
  onBack: () => void;
  onChanged: () => void;
  onReplySent: () => void;
}) {
  const { success, error: toastError } = useToastActions();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [replyMode, setReplyMode] = useState<'none' | 'reply' | 'forward'>('none');
  const [replyTo, setReplyTo] = useState(message.from_addr);
  const [replyText, setReplyText] = useState('');
  const [replyDraftId, setReplyDraftId] = useState('');
  const [approvedReplyId, setApprovedReplyId] = useState('');
  const [activeMediaUrl, setActiveMediaUrl] = useState<string | null>(null);

  const mediaItems = useMemo(
    () => extractMailMedia(message.body_text || '', message.body_html || ''),
    [message.body_text, message.body_html],
  );

  async function patch(data: Parameters<typeof api.inbox.update>[1]) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await api.inbox.update(message.id, data);
      onChanged();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function sendReply(sendNow: boolean) {
    if (!replyTo.trim() || !replyText.trim()) {
      toastError('Enter a recipient and reply message.');
      return;
    }
    setBusy(true);
    try {
      if (sendNow && approvedReplyId) {
        await api.emails.send(approvedReplyId);
        success('Reply queued for delivery.');
      } else {
        const prefix = replyMode === 'forward' ? 'Fwd: ' : 'Re: ';
        const subject = message.subject?.startsWith(prefix) ? message.subject : `${prefix}${message.subject || '(no subject)'}`;
        const payload = {
          to: replyTo.trim(),
          subject,
          body: replyText.trim(),
          related_type: message.related_type || undefined,
          related_id: message.related_id || undefined,
        };
        const created = replyDraftId
          ? await api.emails.update(replyDraftId, payload)
          : await api.emails.create(payload);
        setReplyDraftId(created.id);
        if (sendNow) {
          await api.emails.approve(created.id);
          setApprovedReplyId(created.id);
          await api.emails.send(created.id);
          success('Reply queued for delivery.');
        } else {
          success('Reply saved as draft in Outbox.');
        }
      }
      setReplyMode('none');
      setReplyText('');
      setReplyDraftId('');
      setApprovedReplyId('');
      onReplySent();
    } catch (err) {
      toastError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="gm-reader" aria-label="Message reading pane">
      <div className="gm-reader-toolbar">
        <button type="button" className="gm-pill-action" onClick={onBack}>
          <ArrowLeft size={14} />
          Back to inbox
        </button>
        <div className="gm-reader-tools">
          <button
            type="button"
            className="gm-pill-action"
            onClick={() => void patch({ is_read: !message.is_read })}
            disabled={busy}
          >
            {message.is_read ? <EyeOff size={14} /> : <Eye size={14} />}
            {message.is_read ? 'Mark unread' : 'Mark read'}
          </button>
          <button
            type="button"
            className="gm-pill-action"
            onClick={() => void patch({ is_archived: !message.is_archived })}
            disabled={busy}
          >
            <Archive size={14} />
            {message.is_archived ? 'Unarchive' : 'Archive'}
          </button>
          <button
            type="button"
            className="gm-pill-action is-primary"
            onClick={() => {
              setReplyMode('reply');
              setReplyTo(message.from_addr);
              setReplyText('');
              setReplyDraftId('');
              setApprovedReplyId('');
            }}
          >
            <Reply size={14} />
            Reply
          </button>
        </div>
      </div>

      {error && <div className="p-4"><Message message={error} error /></div>}

      <div className="gm-reader-header">
        <div className="gm-reader-subject-row">
          <h2 className="gm-reader-subject">{message.subject || '(no subject)'}</h2>
          {mediaItems.length > 0 && (
            <span className="gm-video-badge">
              <Video size={11} />
              {mediaItems.length} {mediaItems.length === 1 ? 'video / media' : 'videos / media'}
            </span>
          )}
          {message.related_id && (
            <span className="gm-crm-badge">
              <MousePointerClick size={11} />
              {message.related_type}
            </span>
          )}
        </div>

        <div className="gm-reader-sender-row">
          <span className="gm-reader-avatar" aria-hidden="true">
            {(message.from_name || message.from_addr).slice(0, 1).toUpperCase()}
          </span>
          <div className="gm-reader-sender-meta">
            <strong>{message.from_name || message.from_addr}</strong>
            <span>
              {message.from_name ? `<${message.from_addr}> · ` : ''}To {message.to_addr}
            </span>
          </div>
          <time className="gm-reader-date" dateTime={message.received_at}>
            {automationDate(message.received_at)}
          </time>
        </div>
      </div>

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
                      <a
                        href={safeLink}
                        target="_blank"
                        rel="noreferrer"
                        className="gm-media-btn is-ghost"
                      >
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

      <div className="gm-reader-body">
        {message.body_html ? (
          <iframe title="Message HTML preview" sandbox="" referrerPolicy="no-referrer" srcDoc={sandboxEmailHTML(message.body_html)} />
        ) : (
          <pre>{message.body_text || 'This message has no readable body.'}</pre>
        )}
      </div>

      {replyMode === 'none' ? (
        <div className="gm-reply-bar">
          <button
            type="button"
            className="hs-btn-secondary"
            onClick={() => {
              setReplyMode('reply');
              setReplyTo(message.from_addr);
              setReplyText('');
              setReplyDraftId('');
              setApprovedReplyId('');
            }}
          >
            <Reply size={14} style={{ marginRight: 6 }} />
            Reply
          </button>
          <button
            type="button"
            className="hs-btn-secondary"
            onClick={() => {
              setReplyMode('forward');
              setReplyTo('');
              setReplyDraftId('');
              setApprovedReplyId('');
              setReplyText(`\n\n---------- Forwarded message ---------\nFrom: ${message.from_addr}\nSubject: ${message.subject}\n\n${message.body_text || message.snippet || ''}`);
            }}
          >
            <Forward size={14} style={{ marginRight: 6 }} />
            Forward
          </button>
        </div>
      ) : (
        <div className="gm-reply-box">
          <div className="gm-reply-box-head">
            <span>{replyMode === 'forward' ? 'Forward message' : `Reply to ${message.from_addr}`}</span>
            <button type="button" className="gm-search-clear" onClick={() => setReplyMode('none')} aria-label="Close reply">
              <X size={14} />
            </button>
          </div>
          {replyMode === 'forward' && (
            <div style={{ padding: '8px 14px', borderBottom: '1px solid var(--surface-border)' }}>
              <Input aria-label="Forward recipient email" value={replyTo} onChange={(e) => setReplyTo(e.target.value)} placeholder="Forward to email..." />
            </div>
          )}
          <textarea
            rows={5}
            aria-label={replyMode === 'forward' ? 'Forward message body' : `Reply to ${message.from_addr}`}
            value={replyText}
            onChange={(e) => setReplyText(e.target.value)}
            placeholder="Write your reply..."
          />
          <div className="gm-reply-box-foot">
            <button type="button" className="hs-btn-create" onClick={() => void sendReply(true)} disabled={busy}>
              <Send size={13} />
              {busy ? 'Sending...' : 'Send'}
            </button>
            <button type="button" className="hs-btn-secondary" onClick={() => void sendReply(false)} disabled={busy}>
              Save draft
            </button>
            <button type="button" className="hs-btn-secondary" onClick={() => setReplyMode('none')} disabled={busy}>
              Discard
            </button>
          </div>
        </div>
      )}
    </section>
  );
}

export function MailInboxPage() {
  const [folder, setFolder] = useState<Folder>('all');
  const [query, setQuery] = useState('');
  const search = useDebouncedSearch(query);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [selectedId, setSelectedId] = useState('');
  const [editor, setEditor] = useState<EditorState>(null);
  const [composeOpen, setComposeOpen] = useState(false);
  const oauth = useOAuthConnect();
  const [deleting, setDeleting] = useState<MailConnection | null>(null);
  const [showConnections, setShowConnections] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [searchParams, setSearchParams] = useSearchParams();
  const searchInputRef = useRef<HTMLInputElement>(null);
  const syncTimersRef = useRef<number[]>([]);

  useEffect(() => () => {
    syncTimersRef.current.forEach((id) => window.clearTimeout(id));
    syncTimersRef.current = [];
  }, []);

  function scheduleSyncRefresh() {
    syncTimersRef.current.forEach((id) => window.clearTimeout(id));
    syncTimersRef.current = [2500, 6000].map((delay) =>
      window.setTimeout(() => {
        messages.refresh();
        connections.refresh();
      }, delay),
    );
  }

  const connections = useAdminData(() => api.mail.listConnections(), 'mail-connections');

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

  useEffect(() => {
    const connected = searchParams.get('mail_connected');
    const mailError = searchParams.get('mail_error');
    if (connected || mailError) {
      if (connected) {
        setNotice(`Connected ${connected}. Syncing inbox…`);
        connections.refresh();
        messages.refresh();
        api.mail.sync().catch(() => {});
        scheduleSyncRefresh();
      }
      if (mailError) setError(`Mail connect failed: ${mailError}`);
      setSearchParams((prev) => {
        const next = new URLSearchParams(prev);
        next.delete('mail_connected');
        next.delete('mail_error');
        return next;
      }, { replace: true });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams]);

  const isRead = folder === 'unread' ? false : undefined;
  const isArchived = folder === 'archived';
  const messages = useAdminData(
    () => api.inbox.list({ q: search || undefined, is_read: isRead, is_archived: isArchived, limit: size, offset: (page - 1) * size }),
    `inbox:${search}:${folder}:${page}:${size}`,
  );
  const rawItems = useMemo(() => messages.data?.items ?? [], [messages.data?.items]);
  const items = useMemo(
    () =>
      folder === 'video'
        ? rawItems.filter((m) => extractMailMedia(m.body_text || '', m.body_html || '').length > 0)
        : rawItems,
    [rawItems, folder],
  );
  const conns = connections.data?.items ?? [];
  const oauthProviders = oauth.providers ?? [];
  const selected = items.find((m) => m.id === selectedId);

  useEffect(() => {
    if (selectedId && !messages.loading && !selected) setSelectedId('');
  }, [selectedId, messages.loading, selected]);

  async function syncNow() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await api.mail.sync();
      setNotice('Inbox sync started — checking for new messages…');
      messages.refresh();
      connections.refresh();
      scheduleSyncRefresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function toggleReadRow(m: InboundMessage) {
    if (busy) return;
    setBusy(true);
    try {
      await api.inbox.update(m.id, { is_read: !m.is_read });
      messages.refresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function toggleArchiveRow(m: InboundMessage) {
    if (busy) return;
    setBusy(true);
    try {
      await api.inbox.update(m.id, { is_archived: !m.is_archived });
      messages.refresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function testConn(id: string) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await api.mail.testConnection(id);
      setNotice('IMAP login and mailbox select succeeded.');
      connections.refresh();
    } catch (err) {
      setError(errorMessage(err));
      connections.refresh();
    } finally {
      setBusy(false);
    }
  }

  async function toggleConn(c: MailConnection) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await api.mail.updateConnection(c.id, { enabled: !c.enabled });
      connections.refresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function removeConn() {
    if (!deleting || busy) return;
    setBusy(true);
    setError('');
    try {
      await api.mail.deleteConnection(deleting.id);
      setDeleting(null);
      setNotice('Inbox connection removed.');
      connections.refresh();
      messages.refresh();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="gm-mail-page">
      <header className="gm-topbar">
        <div className="gm-topbar-left">
          <h1 className="gm-title">Inbox</h1>
          <div className="gm-search-pill">
            <Search size={15} />
            <input
              ref={searchInputRef}
              type="search"
              value={query}
              onChange={(e) => { setQuery(e.target.value); setPage(1); setSelectedId(''); }}
              placeholder="Search in mail ( / )"
              aria-label="Search inbox"
            />
            {query && (
              <button type="button" className="gm-search-clear" aria-label="Clear search" onClick={() => { setQuery(''); setPage(1); }}>
                <X size={13} />
              </button>
            )}
          </div>
        </div>

        <div className="gm-topbar-actions">
          <button type="button" className="gm-icon-btn" title="Refresh" aria-label="Refresh inbox" onClick={() => { messages.refresh(); connections.refresh(); }}>
            <RefreshCw size={15} className={messages.loading ? 'au-spin' : ''} />
          </button>
          <button type="button" className="gm-pill-action" onClick={syncNow} disabled={busy}>
            <RefreshCw size={14} className={busy ? 'au-spin' : ''} />
            Sync now
          </button>
          {conns.length > 0 && (
            <button type="button" className="gm-pill-action" onClick={() => setShowConnections((v) => !v)}>
              <Server size={14} />
              {showConnections ? 'Hide mailboxes' : `Mailboxes (${conns.length})`}
            </button>
          )}
          <button type="button" className="gm-pill-action" onClick={() => setEditor({})}>
            <MailPlus size={14} />
            Connect IMAP
          </button>
        </div>
      </header>

      {notice && <Message message={notice} onClose={() => setNotice('')} />}
      {error && <Message message={error} error onClose={() => setError('')} />}
      {oauth.error && <Message message={oauth.error} error onRetry={oauth.retry} onClose={oauth.clearError} />}
      {!showConnections && conns.some((c) => c.last_error) && (
        <Message
          message={`Mailbox sync error: ${conns.find((c) => c.last_error)?.last_error ?? ''}`}
          error
          onClose={() => setShowConnections(true)}
        />
      )}

      {conns.length > 0 && showConnections && (
        <section className="au-panel cm-connections-panel" aria-label="Connected inboxes">
          <header className="cm-connections-header">
            <div><h2>Connected mailboxes</h2><p>Accounts that sync inbound mail and video messages into your workspace.</p></div>
            <span>{conns.length} {conns.length === 1 ? 'mailbox' : 'mailboxes'}</span>
          </header>
          <div className="cm-mail-connections">
            {conns.map((c) => (
              <div className="cm-connection-row" key={c.id}>
                <span className="cm-connection-icon"><Server size={16} /></span>
                <div className="cm-connection-info">
                  <strong>{c.name}</strong>
                  <span>{c.email_address} · {c.imap_host}:{c.imap_port} · {c.mailbox}</span>
                  <small>
                    {c.enabled ? 'Enabled' : 'Disabled'} · poll {c.poll_interval_seconds}s · {c.last_sync_at ? `last sync ${automationDate(c.last_sync_at)}` : 'never synced'}
                    {c.last_error ? ` · error: ${c.last_error}` : ''}
                  </small>
                </div>
                <div className="cm-connection-actions">
                  <span className="cm-auth-badge">{c.auth_mode === 'oauth' ? `OAuth · ${c.oauth_provider ?? ''}` : 'Password'}</span>
                  <Button onClick={() => void testConn(c.id)} disabled={busy}><Plug size={14} />Test</Button>
                  <Button onClick={() => void toggleConn(c)} disabled={busy}>{c.enabled ? 'Disable' : 'Enable'}</Button>
                  <Button onClick={() => setEditor({ connection: c })} disabled={busy}>Edit</Button>
                  <button type="button" className="au-icon-button" aria-label={`Delete ${c.name}`} onClick={() => setDeleting(c)}><Trash2 size={15} /></button>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      <section className="gm-shell">
        <aside className="gm-rail">
          <button type="button" className="gm-compose-btn" onClick={() => setComposeOpen(true)}>
            <Pencil size={16} />
            Compose
          </button>

          <nav className="gm-nav" aria-label="Inbox folders">
            {[
              { id: 'all', label: 'Inbox', icon: Inbox },
              { id: 'unread', label: 'Unread', icon: Eye },
              { id: 'video', label: 'Video & media', icon: Video },
              { id: 'archived', label: 'Archived', icon: Archive },
            ].map((f) => (
              <button
                key={f.id}
                type="button"
                className={folder === f.id ? 'is-active' : undefined}
                aria-pressed={folder === f.id}
                onClick={() => { setFolder(f.id as Folder); setPage(1); setSelectedId(''); }}
              >
                <f.icon size={16} />
                <span>{f.label}</span>
                {folder === f.id && <small>{messages.data?.total ?? '—'}</small>}
              </button>
            ))}
          </nav>

          <div className="gm-rail-footer">
            <span className="gm-rail-label">Mailboxes</span>
            {conns.length ? (
              conns.slice(0, 3).map((c) => (
                <div key={c.id} className="gm-mailbox-chip" title={c.email_address || c.name}>
                  <span className={`gm-mailbox-dot${c.enabled ? '' : ' is-off'}`} />
                  <span className="truncate">{c.email_address || c.name || 'Connected mailbox'}</span>
                </div>
              ))
            ) : (
              <button type="button" className="gm-pill-action" onClick={() => setEditor({})}>
                <MailPlus size={13} />
                Connect inbox
              </button>
            )}
          </div>
        </aside>

        <div className="gm-main">
          {!selected && (
            <div className="gm-list-toolbar">
              <div className="gm-list-tabs">
                {[
                  { id: 'all', label: 'All mail' },
                  { id: 'unread', label: 'Unread' },
                  { id: 'video', label: 'Video mail' },
                  { id: 'archived', label: 'Archived' },
                ].map((chip) => (
                  <button
                    key={chip.id}
                    type="button"
                    aria-pressed={folder === chip.id}
                    className={`gm-chip-filter${folder === chip.id ? ' is-active' : ''}`}
                    onClick={() => { setFolder(chip.id as Folder); setPage(1); }}
                  >
                    {chip.label}
                  </button>
                ))}
              </div>
              <div className="gm-list-meta">
                <span>{items.length} of {messages.data?.total ?? 0}{folder === 'video' ? ' (on this page)' : ''}</span>
              </div>
            </div>
          )}

          {messages.error && <div className="p-4"><Message message={messages.error} error onRetry={messages.refresh} /></div>}

          {messages.loading && !messages.data ? (
            <div className="p-6"><Loading /></div>
          ) : messages.error && !messages.data ? null : selected ? (
            <InboundReader
              key={selected.id}
              message={selected}
              onBack={() => setSelectedId('')}
              onChanged={() => messages.refresh()}
              onReplySent={() => messages.refresh()}
            />
          ) : !items.length ? (
            <div className="gm-empty">
              <span className="gm-empty-icon"><Inbox size={22} /></span>
              <h3>
                {query
                  ? 'No matching messages'
                  : folder === 'video'
                    ? 'No video mails found on this page'
                    : conns.length
                      ? 'Your inbox is clean'
                      : 'Connect your inbox to receive mail & video messages'}
              </h3>
              <p>
                {query
                  ? 'Try another search term or clear your filter.'
                  : conns.length
                    ? 'Run "Sync now" to fetch recent emails, Looms, and meeting threads.'
                    : oauthProviders.some((p) => p.configured)
                      ? 'Connect Gmail with one click or link an IMAP mailbox.'
                      : 'Connect your Gmail or custom IMAP mailbox to start receiving mail and video replies.'}
              </p>
              {!conns.length && (
                <div className="gm-oauth-grid">
                  {oauthProviders.map((p) => (
                    p.configured ? (
                      <button
                        key={p.id}
                        type="button"
                        className="gm-oauth-card"
                        disabled={!!oauth.busyProvider}
                        onClick={() => void oauth.connect(p.id)}
                      >
                        <strong className="flex items-center gap-2 text-sm">
                          <span className={`cm-oauth-mark is-${p.id}`} aria-hidden="true">{p.name.slice(0, 1)}</span>
                          {p.name}
                        </strong>
                        <span className="text-xs text-muted">One-click OAuth connection</span>
                      </button>
                    ) : (
                      <Link
                        key={p.id}
                        to="/settings#google-gmail"
                        className="gm-oauth-card"
                        style={{ textDecoration: 'none', color: 'inherit' }}
                      >
                        <strong className="flex items-center gap-2 text-sm">
                          <span className={`cm-oauth-mark is-${p.id}`} aria-hidden="true">{p.name.slice(0, 1)}</span>
                          {p.name}
                        </strong>
                        <span className="text-xs text-muted">Configure Client ID &amp; Secret in Settings →</span>
                      </Link>
                    )
                  ))}
                  <button type="button" className="gm-oauth-card" onClick={() => setEditor({})}>
                    <strong className="flex items-center gap-2 text-sm">
                      <span className="cm-oauth-mark is-imap" aria-hidden="true">@</span>
                      Manual IMAP
                    </strong>
                    <span className="text-xs text-muted">Connect Gmail App Password or custom IMAP server</span>
                  </button>
                </div>
              )}
            </div>
          ) : (
            <div className="gm-rows" role="region" aria-label="Inbound messages">
              {items.map((m) => {
                const mediaCount = extractMailMedia(m.body_text || '', m.body_html || '').length;
                return (
                  <div
                    key={m.id}
                    role="button"
                    tabIndex={0}
                    className={`gm-row${m.is_read ? '' : ' is-unread'}`}
                    onClick={() => setSelectedId(m.id)}
                    onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); setSelectedId(m.id); } }}
                  >
                    <span className="gm-row-avatar" aria-hidden="true">
                      {(m.from_name || m.from_addr).slice(0, 1).toUpperCase()}
                    </span>
                    <span className="gm-row-sender">{m.from_name || m.from_addr}</span>
                    <span className="gm-row-content">
                      <button
                        type="button"
                        className="gm-row-subject hs-record-link"
                        onClick={(e) => { e.stopPropagation(); setSelectedId(m.id); }}
                      >
                        {m.subject || '(no subject)'}
                      </button>
                      <span className="gm-row-snippet">— {m.snippet || 'No preview'}</span>
                      {mediaCount > 0 && (
                        <span className="gm-video-badge">
                          <Video size={10} />
                          Video
                        </span>
                      )}
                      {m.related_id && (
                        <span className="gm-crm-badge">
                          {m.related_type}
                        </span>
                      )}
                    </span>
                    <span className="gm-row-right">
                      <span className="gm-row-time">{automationDate(m.received_at)}</span>
                      <span className="gm-row-hover-actions" onClick={(e) => e.stopPropagation()}>
                        <button
                          type="button"
                          title={m.is_read ? 'Mark unread' : 'Mark read'}
                          aria-label={m.is_read ? 'Mark unread' : 'Mark read'}
                          onClick={() => void toggleReadRow(m)}
                        >
                          {m.is_read ? <EyeOff size={13} /> : <Eye size={13} />}
                        </button>
                        <button
                          type="button"
                          title={m.is_archived ? 'Unarchive' : 'Archive'}
                          aria-label={m.is_archived ? 'Unarchive' : 'Archive'}
                          onClick={() => void toggleArchiveRow(m)}
                        >
                          <Archive size={13} />
                        </button>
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
              total={messages.data.total}
              onPage={(v) => { setPage(v); setSelectedId(''); }}
              onSize={(v) => { setSize(v); setPage(1); setSelectedId(''); }}
            />
          )}
        </div>
      </section>

      {editor && (
        <ConnectionEditor
          editor={editor}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            setNotice('Inbox connection saved.');
            connections.refresh();
            messages.refresh();
          }}
        />
      )}

      {composeOpen && (
        <QuickComposeDrawer
          onClose={() => setComposeOpen(false)}
          onCreated={() => messages.refresh()}
        />
      )}

      {deleting && (
        <Dialog title="Delete inbox connection?" description={deleting.name} onClose={() => setDeleting(null)} busy={busy}>
          <div className="au-dialog-body">
            <p className="au-dialog-copy">This removes the connection and all ingested messages from this workspace. Stored credentials are deleted.</p>
            {error && <Message message={error} error onClose={() => setError('')} />}
          </div>
          <div className="au-dialog-footer">
            <Button disabled={busy} onClick={() => setDeleting(null)}>Cancel</Button>
            <Button className="au-dialog-danger-action" disabled={busy} onClick={removeConn}>{busy ? 'Deleting...' : 'Delete connection'}</Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
