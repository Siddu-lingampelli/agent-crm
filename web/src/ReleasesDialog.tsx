import './AdminPro.css';
import { useEffect, useRef, type ReactNode } from 'react';
import { ArrowUpRight, Sparkles, X } from 'lucide-react';
import { safeHttpUrl } from './api';
import { adminDate } from './admin-data';

export interface ReleaseSection {
  title: string;
  items: string[];
}

export interface GitHubRelease {
  tag_name: string;
  name: string;
  body?: string;
  sections?: ReleaseSection[];
  url: string;
  prerelease: boolean;
  published_at: string;
}

export interface ChangelogEntry {
  version: string;
  date?: string;
  heading: string;
  sections: ReleaseSection[];
}

export interface ReleaseSnapshot {
  current_version: string;
  github_repo: string;
  latest_release?: GitHubRelease | null;
  releases: GitHubRelease[];
  changelog: ChangelogEntry[];
  update_available: boolean;
  last_checked_at?: string;
  check_error?: string;
}

// Render simple **bold** and `code` spans as React nodes without raw HTML injection.
function renderInline(text: string): ReactNode[] {
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return <strong key={idx}>{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return <code key={idx}>{part.slice(1, -1)}</code>;
    }
    return part;
  });
}

function sectionTone(title: string): string {
  const t = title.toLowerCase();
  if (t.includes('breaking')) return 'is-breaking';
  if (t.includes('security')) return 'is-security';
  if (t.includes('fix')) return 'is-fixed';
  if (t.includes('change') || t.includes('perf') || t.includes('improve')) return 'is-changed';
  return 'is-added';
}

export function ReleaseNotesSections({ sections }: { sections?: ReleaseSection[] }) {
  if (!sections || sections.length === 0) return null;
  return (
    <div className="ap-notes-groups">
      {sections.map((section) => (
        <div key={section.title} className={`ap-notes-group ${sectionTone(section.title)}`}>
          <h4>{section.title}</h4>
          <ul>
            {section.items.map((item, idx) => (
              <li key={idx}>{renderInline(item)}</li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}

export function ReleasesDialog({
  open,
  onClose,
  snapshot,
  loading,
}: {
  open: boolean;
  onClose: () => void;
  snapshot: ReleaseSnapshot | null;
  loading?: boolean;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const openerRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open) {
      openerRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      if (!dialog.open) dialog.showModal();
    } else if (dialog.open) {
      dialog.close();
      openerRef.current?.focus();
      openerRef.current = null;
    }
  }, [open]);

  const releases = snapshot?.releases ?? [];
  const changelog = snapshot?.changelog ?? [];

  return (
    <dialog
      ref={dialogRef}
      className="ap-releases-dialog"
      aria-labelledby="torq-whats-new-title"
      onCancel={(e) => { e.preventDefault(); onClose(); }}
      onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}
    >
      <div className="ap-releases-head">
        <div>
          <h2 id="torq-whats-new-title">
            <Sparkles size={17} style={{ color: 'var(--color-orange)' }} aria-hidden="true" />
            What&apos;s New in TORQ CRM
          </h2>
          <p>
            Running version <code>{snapshot?.current_version || '—'}</code>
            {snapshot?.last_checked_at ? ` · Checked ${adminDate(snapshot.last_checked_at)}` : ''}
          </p>
        </div>
        <button type="button" className="ap-releases-close" onClick={onClose} aria-label="Close What's New">
          <X size={18} aria-hidden="true" />
        </button>
      </div>

      <div className="ap-releases-body">
        {loading && !snapshot ? (
          <p className="ap-releases-empty">Loading release notes…</p>
        ) : (
          <>
            {snapshot?.check_error && (
              <div className="ap-alert-error" role="status">{snapshot.check_error}</div>
            )}

            {releases.length > 0 ? (
              <section className="ap-releases-section">
                <h3>Published GitHub Releases</h3>
                {releases.map((rel) => {
                  const safeUrl = safeHttpUrl(rel.url);
                  return (
                    <article key={rel.tag_name} className="ap-release-card">
                      <div className="ap-release-card-head">
                        <div>
                          <strong>{rel.name || rel.tag_name}</strong>
                          <span className="ap-release-tag">{rel.tag_name}</span>
                          {rel.prerelease && <span className="ap-release-pre">Pre-release</span>}
                        </div>
                        <div className="ap-release-meta">
                          {rel.published_at && <time dateTime={rel.published_at}>{adminDate(rel.published_at)}</time>}
                          {safeUrl && (
                            <a href={safeUrl} target="_blank" rel="noreferrer noopener" className="ap-panel-link">
                              GitHub <ArrowUpRight size={12} aria-hidden="true" />
                            </a>
                          )}
                        </div>
                      </div>
                      {rel.sections?.length ? (
                        <ReleaseNotesSections sections={rel.sections} />
                      ) : rel.body ? (
                        <p className="ap-release-plain">{rel.body}</p>
                      ) : (
                        <p className="ap-releases-empty">No release notes provided.</p>
                      )}
                    </article>
                  );
                })}
              </section>
            ) : (
              <p className="ap-releases-note">
                No GitHub Releases have been published yet for{' '}
                <code>{snapshot?.github_repo || 'this repository'}</code>. Showing changelog notes bundled with this build.
              </p>
            )}

            {changelog.length > 0 && (
              <section className="ap-releases-section">
                <h3>Changelog</h3>
                {changelog.map((entry) => (
                  <article key={entry.heading} className="ap-release-card">
                    <div className="ap-release-card-head">
                      <div>
                        <strong>{entry.version}</strong>
                        {entry.date && <span className="ap-release-meta">{entry.date}</span>}
                      </div>
                    </div>
                    <ReleaseNotesSections sections={entry.sections} />
                  </article>
                ))}
              </section>
            )}
          </>
        )}
      </div>

      <div className="ap-releases-foot">
        <button type="button" className="ap-btn ap-btn-primary" onClick={onClose}>
          Close
        </button>
      </div>
    </dialog>
  );
}
