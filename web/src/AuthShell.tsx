import { useEffect, useRef, useSyncExternalStore, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft, ArrowUpRight, Check, Database, Layers, ShieldCheck, Terminal } from 'lucide-react';
import { AsciiTorusBgCanvas } from './AsciiHalftone';

const reducedMotionQuery = '(prefers-reduced-motion: reduce)';
function subscribeMotionPreference(onChange: () => void) {
  const mql = window.matchMedia(reducedMotionQuery);
  mql.addEventListener('change', onChange);
  return () => mql.removeEventListener('change', onChange);
}
function getReducedMotionSnapshot() {
  return typeof window !== 'undefined' && window.matchMedia(reducedMotionQuery).matches;
}

interface AuthShellProps {
  mode: 'login' | 'signup';
  skipHref: string;
  skipLabel: string;
  editorialEyebrow: string;
  editorialHeadlineSerif: string;
  editorialHeadlineRest: string;
  editorialCopy: string;
  children: ReactNode;
}

/**
 * Shared authentication shell matching TORQ's homepage visual language:
 * charcoal dark infra showcase paired with a chamfered light workspace card.
 */
export function AuthShell({
  mode,
  skipHref,
  skipLabel,
  editorialEyebrow,
  editorialHeadlineSerif,
  editorialHeadlineRest,
  editorialCopy,
  children,
}: AuthShellProps) {
  const mainRef = useRef<HTMLElement>(null);
  const rafRef = useRef<number>(0);
  const reduce = useSyncExternalStore(subscribeMotionPreference, getReducedMotionSnapshot, () => false);

  useEffect(() => () => {
    if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
  }, []);

  const handlePointerMove = (e: React.PointerEvent<HTMLElement>) => {
    if (reduce || e.pointerType !== 'mouse' || !mainRef.current) return;
    const target = mainRef.current;
    const rect = target.getBoundingClientRect();
    const x = Math.round(e.clientX - rect.left);
    const y = Math.round(e.clientY - rect.top);
    if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
    rafRef.current = window.requestAnimationFrame(() => {
      target.style.setProperty('--auth-mx', `${x}px`);
      target.style.setProperty('--auth-my', `${y}px`);
      target.setAttribute('data-pointer-active', 'true');
    });
  };

  const handlePointerLeave = () => {
    if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
    mainRef.current?.setAttribute('data-pointer-active', 'false');
  };

  return (
    <div className="torq-login">
      <a className="tl-skip" href={skipHref}>
        {skipLabel}
      </a>

      <header className="tl-header">
        <Link to="/" className="tl-brand" aria-label="TORQ home">
          <svg viewBox="0 0 30 30" fill="none" aria-hidden="true">
            <path d="M3 8h20v6H3zM9 20h20v6H9z" fill="currentColor" transform="rotate(-28 16 16)" />
          </svg>
          <span>torq</span>
        </Link>

        <div className="tl-header-actions">
          <Link to="/" className="tl-back">
            <ArrowLeft size={14} />
            <span>Back to home</span>
          </Link>
          <Link
            to={mode === 'login' ? '/signup' : '/login'}
            className="tl-header-switch"
          >
            <span>{mode === 'login' ? 'Create account' : 'Sign in'}</span>
            <ArrowUpRight size={13} />
          </Link>
        </div>
      </header>

      <div className="tl-layout">
        <aside className="tl-editorial" aria-label="TORQ Workspace overview">
          <AsciiTorusBgCanvas reduce={reduce} />

          <div className="tl-editorial-inner">
            <div className="tl-editorial-copy">
              <div className="tl-eyebrow-row">
                <span className="tl-square is-purple" aria-hidden="true" />
                <span>{editorialEyebrow}</span>
              </div>
              <h2>
                <span className="tl-serif">{editorialHeadlineSerif}</span>
                <br />
                {editorialHeadlineRest}
              </h2>
              <p>{editorialCopy}</p>
            </div>

            <div className="tl-infra-card" aria-label="Included self-hosted capabilities">
              <div className="tl-infra-head">
                <span className="tl-infra-dot" aria-hidden="true" />
                <span>TORQ · SELF-HOSTED CORE</span>
                <code>/api/v1 + MCP</code>
              </div>

              <div className="tl-infra-rows">
                <div className="tl-infra-row">
                  <Database size={14} className="is-orange" />
                  <span>SQLite (WAL + FTS5) or Postgres storage</span>
                  <Check size={13} className="is-check" aria-hidden="true" />
                </div>
                <div className="tl-infra-row">
                  <Layers size={14} className="is-purple" />
                  <span>Contacts, companies, weighted deals &amp; tasks</span>
                  <Check size={13} className="is-check" aria-hidden="true" />
                </div>
                <div className="tl-infra-row">
                  <Terminal size={14} className="is-orange" />
                  <span>92 MCP tools · OAuth + scoped API keys</span>
                  <Check size={13} className="is-check" aria-hidden="true" />
                </div>
                <div className="tl-infra-row">
                  <ShieldCheck size={14} className="is-purple" />
                  <span>Argon2id passwords, HttpOnly sessions &amp; CSRF</span>
                  <Check size={13} className="is-check" aria-hidden="true" />
                </div>
              </div>
            </div>

            <div className="tl-editorial-footer">
              <span>Your workspace, on your infrastructure.</span>
              <Link to="/" className="tl-infra-link">
                <span>Product architecture</span>
                <ArrowUpRight size={14} />
              </Link>
            </div>
          </div>
        </aside>

        <div className="tl-crosshair-divider" aria-hidden="true">
          <span className="tl-crosshair-plus">+</span>
          <span className="tl-crosshair-line" />
          <span className="tl-crosshair-plus">+</span>
        </div>

        <main
          ref={mainRef}
          className="tl-main"
          onPointerMove={handlePointerMove}
          onPointerLeave={handlePointerLeave}
        >
          <div className="tl-cursor-field" aria-hidden="true" />

          <div className="tl-main-content">
            <div className="tl-card">
              <div className="tl-mode-tabs" role="navigation" aria-label="Authentication mode">
                <Link
                  to="/login"
                  className={mode === 'login' ? 'is-active' : ''}
                  aria-current={mode === 'login' ? 'page' : undefined}
                >
                  Sign in
                </Link>
                <Link
                  to="/signup"
                  className={mode === 'signup' ? 'is-active' : ''}
                  aria-current={mode === 'signup' ? 'page' : undefined}
                >
                  Create account
                </Link>
              </div>

              {children}
            </div>
          </div>

          <footer className="tl-footer">
            <span>TORQ SELF-HOSTED CRM</span>
            <Link to="/">
              <span>View homepage</span>
              <ArrowUpRight size={13} />
            </Link>
          </footer>
        </main>
      </div>
    </div>
  );
}
