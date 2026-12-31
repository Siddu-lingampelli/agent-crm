import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Link, NavLink, useLocation } from 'react-router-dom';
import {
  ScrollText,
  ArrowDownLeft,
  ArrowUpRight,
  ChevronDown,
  CircleAlert,
  Eye,
  Loader2,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  ShieldCheck,
  Sparkles,
  X,
} from 'lucide-react';
import { api, ApiError, type SearchResult } from './api';
import { recordUrl } from './dashboard-data';
import { ReleasesDialog, type ReleaseSnapshot } from './ReleasesDialog';
import { useToastActions } from './ToastContext';
import './Workspace.css';

type NavigationItem = { name: string; href: string; icon: ReactNode };

export function WorkspaceShell({ children, navigation, adminNavigation }: { children: ReactNode; navigation: NavigationItem[]; adminNavigation: NavigationItem[] }) {
  const location = useLocation();
  const { error: toastError } = useToastActions();
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(() => {
    try { return window.localStorage.getItem('torq-sidebar-collapsed') === 'true'; } catch { return false; }
  });
  const [eyeProtection, setEyeProtection] = useState<boolean>(() => {
    try { return window.localStorage.getItem('torq-eye-protection') === 'true'; } catch { return false; }
  });
  const [eyeIntensity, setEyeIntensity] = useState<number>(() => {
    try {
      const saved = Number(window.localStorage.getItem('torq-eye-intensity'));
      return Number.isFinite(saved) && saved >= 10 && saved <= 70 ? saved : 30;
    } catch { return 30; }
  });
  const [profileMenuOpen, setProfileMenuOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState('');
  const [user, setUser] = useState<{ name?: string; email?: string } | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const [error, setError] = useState('');
  const [releaseSnapshot, setReleaseSnapshot] = useState<ReleaseSnapshot | null>(null);
  const [releasesOpen, setReleasesOpen] = useState(false);
  const [adminUpdateAvailable, setAdminUpdateAvailable] = useState(false);
  const [isAdmin, setIsAdmin] = useState(false);
  const [dismissedRelease, setDismissedRelease] = useState<string>(() => {
    try { return window.localStorage.getItem('torq-dismissed-release') ?? ''; } catch { return ''; }
  });
  const dialog = useRef<HTMLDialogElement>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const sidebar = useRef<HTMLElement>(null);
  const profileMenuRef = useRef<HTMLDivElement>(null);
  const profileTriggerRef = useRef<HTMLButtonElement>(null);
  const profileDropdownRef = useRef<HTMLDivElement>(null);
  const previouslyOpen = useRef(false);
  const pages = [...navigation, ...adminNavigation];
  const current = pages.find(page => page.href === location.pathname)?.name ?? 'Workspace';
  const accountName = user?.name || user?.email?.split('@')[0] || 'Your account';
  const initials = accountName.slice(0, 2).toUpperCase();
  const groups = [
    { label: '', items: navigation.filter(item => item.href === '/dashboard') },
    { label: 'CRM', items: navigation.filter(item => ['/leads', '/deals', '/contacts', '/companies'].includes(item.href)) },
    { label: 'WORK', items: navigation.filter(item => ['/tasks', '/projects', '/inbox', '/outbox', '/calendar'].includes(item.href)) },
    { label: 'AUTOMATION', items: adminNavigation.filter(item => ['/workflows', '/integrations', '/agent-console'].includes(item.href)) },
  ];
  const tools = adminNavigation.filter(item => !['/settings', '/workflows', '/integrations', '/agent-console'].includes(item.href));
  const matchingPages = pages.filter(page => `${page.name}${page.href === '/audit' ? ' activity' : ''}`.toLowerCase().includes(query.toLowerCase().trim()));

  useEffect(() => {
    let active = true;
    api.get<{ name?: string; email?: string }>('/auth/me').then(data => { if (active) setUser(data); }).catch(() => { });
    return () => { active = false; };
  }, []);
  useEffect(() => {
    let active = true;
    const loadReleases = () => {
      api.get<ReleaseSnapshot>('/releases').then(data => { if (active) setReleaseSnapshot(data); }).catch(() => { });
    };
    let stopSummaryPoll = false;
    const loadSummary = () => {
      if (stopSummaryPoll) return;
      api.get<{ update_available?: boolean }>('/admin/deployment/status', { params: { summary: 1 } })
        .then(data => {
          if (!active) return;
          setIsAdmin(true);
          setAdminUpdateAvailable(Boolean(data.update_available));
        })
        .catch((err) => {
          if (!active) return;
          setAdminUpdateAvailable(false);
          if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
            stopSummaryPoll = true;
          }
        });
    };
    loadReleases();
    loadSummary();
    const releaseTimer = window.setInterval(loadReleases, 30 * 60 * 1000);
    const summaryTimer = window.setInterval(loadSummary, 5 * 60 * 1000);
    return () => {
      active = false;
      window.clearInterval(releaseTimer);
      window.clearInterval(summaryTimer);
    };
  }, []);
  useEffect(() => {
    const title = document.title; document.title = `${current} — TORQ`;
    return () => { document.title = title; };
  }, [current]);
  useEffect(() => {
    setProfileMenuOpen(false);
  }, [location.pathname]);
  useEffect(() => {
    if (!profileMenuOpen) return;
    const onPointerDown = (event: MouseEvent) => {
      if (profileMenuRef.current && !profileMenuRef.current.contains(event.target as Node)) {
        setProfileMenuOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        setProfileMenuOpen(false);
        profileTriggerRef.current?.focus();
        return;
      }
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Home' || event.key === 'End') {
        const items = Array.from(profileDropdownRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([disabled])') ?? []);
        if (!items.length) return;
        event.preventDefault();
        const idx = items.indexOf(document.activeElement as HTMLElement);
        const next = event.key === 'Home' ? 0
          : event.key === 'End' ? items.length - 1
          : event.key === 'ArrowDown' ? (idx + 1) % items.length
          : (idx - 1 + items.length) % items.length;
        items[next]?.focus();
      }
    };
    window.addEventListener('mousedown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [profileMenuOpen]);
  useEffect(() => {
    if (query.trim().length < 2) return;
    let active = true;
    const timeout = window.setTimeout(() => {
      api.search(query.trim(), 8).then(data => { if (active) { setResults(data.results ?? []); setSearchError(''); } })
        .catch(() => { if (active) { setSearchError('Could not search records. Page navigation is still available.'); setResults([]); } })
        .finally(() => { if (active) setSearching(false); });
    }, 220);
    return () => { active = false; window.clearTimeout(timeout); };
  }, [query]);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        if (dialog.current?.open) {
          dialog.current.close();
          return;
        }
        setQuery(''); setResults([]); setSearchError(''); setSearching(false);
        if (!sidebarOpen && !document.querySelector('[role="dialog"][aria-modal="true"], dialog[open]')) {
          dialog.current?.showModal();
          window.requestAnimationFrame(() => searchInput.current?.focus());
        }
      }
      if (event.key === 'Escape' && sidebarOpen) setSidebarOpen(false);
      if (event.key === 'Tab' && sidebarOpen && !dialog.current?.open) {
        const elements = Array.from(sidebar.current?.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), summary') ?? []).filter(element => element.getClientRects().length > 0);
        const first = elements[0], last = elements[elements.length - 1];
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
      }
    };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, [sidebarOpen]);
  useEffect(() => {
    if (sidebarOpen) closeButton.current?.focus();
    else if (previouslyOpen.current) menuButton.current?.focus();
    previouslyOpen.current = sidebarOpen;
  }, [sidebarOpen]);
  useEffect(() => {
    const desktop = window.matchMedia('(min-width: 901px)');
    const onResize = () => { if (desktop.matches) setSidebarOpen(false); };
    desktop.addEventListener('change', onResize); return () => desktop.removeEventListener('change', onResize);
  }, []);
  const navigateAway = () => { setSidebarOpen(false); setProfileMenuOpen(false); dialog.current?.close(); };
  const toggleSidebar = () => setSidebarCollapsed(collapsed => {
    const next = !collapsed;
    try { window.localStorage.setItem('torq-sidebar-collapsed', String(next)); } catch { /* Keep the in-memory preference. */ }
    return next;
  });
  const toggleEyeProtection = () => setEyeProtection(enabled => {
    const next = !enabled;
    try { window.localStorage.setItem('torq-eye-protection', String(next)); } catch { /* Keep the in-memory preference. */ }
    return next;
  });
  const updateEyeIntensity = (value: number) => {
    const clamped = Math.min(70, Math.max(10, value));
    setEyeIntensity(clamped);
    try { window.localStorage.setItem('torq-eye-intensity', String(clamped)); } catch { /* Keep the in-memory preference. */ }
  };
  const openSearch = () => {
    if (dialog.current?.open) return;
    setQuery(''); setResults([]); setSearching(false); setSearchError('');
    dialog.current?.showModal();
    window.requestAnimationFrame(() => searchInput.current?.focus());
  };
  const signOut = async () => {
    setSigningOut(true); setError('');
    try { await api.post('/auth/logout', {}); window.location.assign('/login'); }
    catch {
      const msg = 'Could not sign out. Please try again.';
      setError(msg);
      toastError(msg);
      setSigningOut(false);
    }
  };
  const hasUpdateBadge = adminUpdateAvailable || Boolean(releaseSnapshot?.update_available && isAdmin);
  const announcementRelease = releaseSnapshot?.latest_release ?? null;
  const showAnnouncement = Boolean(announcementRelease && announcementRelease.tag_name !== dismissedRelease);
  const dismissAnnouncement = () => {
    if (!announcementRelease) return;
    setDismissedRelease(announcementRelease.tag_name);
    try { window.localStorage.setItem('torq-dismissed-release', announcementRelease.tag_name); } catch { /* Storage may be unavailable. */ }
  };
  const navLink = (item: NavigationItem) => (
    <NavLink key={item.href} to={item.href} title={item.name} onClick={navigateAway} className={({ isActive }) => `ws-nav-link${isActive ? ' is-active' : ''}`}>
      {item.icon}
      <span>{item.name}</span>
      {item.href === '/deployment' && hasUpdateBadge && <span className="ws-nav-badge" aria-label="Update available">New</span>}
    </NavLink>
  );

  return <div className={`workspace${sidebarCollapsed ? ' is-collapsed' : ''}${eyeProtection ? ' is-eye-protection' : ''}`}>
    {eyeProtection && <div className="ws-eye-overlay" style={{ opacity: eyeIntensity / 100 }} aria-hidden="true" />}
    <a className="ws-skip" href="#workspace-content">Skip to content</a>
    {sidebarOpen && <button type="button" className="ws-backdrop" aria-label="Close navigation" onClick={() => setSidebarOpen(false)} />}
    <aside ref={sidebar} id="workspace-navigation" className={`ws-sidebar${sidebarOpen ? ' is-open' : ''}`} aria-label="Workspace navigation">
      <div className="ws-brand-row">
        <Link to="/dashboard" className="ws-brand" aria-label="TORQ dashboard" onClick={navigateAway}>
          <svg viewBox="0 0 32 32" fill="none" aria-hidden="true"><path d="M3 7h20v6H3zM9 19h20v6H9z" fill="currentColor" transform="rotate(-28 16 16)" /></svg>
          <span className="ws-brand-text">torq</span>
        </Link>
        <span className="ws-edition">CRM</span>
        <button
          type="button"
          className="ws-collapse"
          onClick={toggleSidebar}
          aria-label={sidebarCollapsed ? 'Expand navigation' : 'Collapse navigation'}
          title={sidebarCollapsed ? 'Expand navigation' : 'Collapse navigation'}
          aria-expanded={!sidebarCollapsed}
        >
          {sidebarCollapsed ? <PanelLeftOpen size={16} /> : <PanelLeftClose size={16} />}
        </button>
        <button ref={closeButton} type="button" className="ws-icon-button ws-close" onClick={() => setSidebarOpen(false)} aria-label="Close navigation"><X size={18} /></button>
      </div>
      <div className="ws-workspace-label" aria-label="Current workspace">
        <span className="ws-workspace-symbol">T</span>
        <div className="ws-workspace-meta">
          <strong>Your workspace</strong>
          <small>Production · TORQ</small>
        </div>
      </div>
      <nav className="ws-nav" aria-label="Main navigation">
        {groups.map((group, index) => (
          <div className="ws-nav-group" key={group.label || index}>
            {group.label && <span className="ws-nav-label">{group.label}</span>}
            {group.items.map(navLink)}
          </div>
        ))}
        <details className="ws-tools" open={tools.some(item => item.href === location.pathname) || undefined}>
          <summary title="Administration">
            <ShieldCheck size={15} />
            <span>Administration</span>
            {hasUpdateBadge && <span className="ws-nav-dot" aria-label="Update available" />}
            <ChevronDown size={13} />
          </summary>
          <div>{tools.map(item => navLink(item.href === '/admin' ? { ...item, name: 'Overview' } : item))}</div>
        </details>
      </nav>
      <div className="ws-sidebar-bottom">
        <div className="ws-user">
          <span className="ws-avatar">{initials}</span>
          <div className="ws-user-meta">
            <strong>{accountName}</strong>
            <small>{user?.email || 'TORQ account'}</small>
          </div>
          <button type="button" className="ws-icon-button ws-signout-btn" aria-label="Sign out" title="Sign out" disabled={signingOut} onClick={signOut}>
            <LogOut size={15} />
          </button>
        </div>
        {error && <p className="ws-signout-error" role="alert">{error}</p>}
      </div>
    </aside>
    <div className="ws-body">
      <header className="ws-header">
        <div className="ws-header-left">
          <button ref={menuButton} type="button" className="ws-icon-button ws-menu" aria-label="Open navigation" aria-expanded={sidebarOpen} aria-controls="workspace-navigation" onClick={() => setSidebarOpen(true)}>
            <Menu size={19} />
          </button>
          <nav className="ws-breadcrumb" aria-label="Breadcrumb">
            <Link to="/dashboard" className="ws-breadcrumb-root">TORQ</Link>
            <span className="ws-breadcrumb-sep" aria-hidden="true">/</span>
            <span className="ws-breadcrumb-current">{current}</span>
          </nav>
        </div>
        <div className="ws-header-center">
          <button type="button" className="ws-search" aria-label="Search CRM records and pages" onClick={openSearch}>
            <Search size={14} />
            <span>Search records, pages...</span>
            <kbd>Ctrl K</kbd>
          </button>
        </div>
        <div className="ws-header-actions">
          <div className={`ws-eye-control${eyeProtection ? ' is-active' : ''}`}>
            <button
              type="button"
              className={`ws-header-nav-btn ws-header-eye${eyeProtection ? ' is-active' : ''}`}
              aria-pressed={eyeProtection}
              aria-label="Toggle eye protection"
              title={eyeProtection ? `Eye protection on (${eyeIntensity}% warm orange)` : 'Enable eye protection'}
              onClick={toggleEyeProtection}
            >
              <Eye size={15} />
              <span className="ws-header-nav-label">Eye care</span>
            </button>
            {eyeProtection && (
              <div className="ws-eye-slider-wrap">
                <input
                  type="range"
                  className="ws-eye-slider"
                  min={10}
                  max={70}
                  step={5}
                  value={eyeIntensity}
                  aria-label="Eye protection intensity"
                  title={`Warm tint: ${eyeIntensity}%`}
                  onChange={event => updateEyeIntensity(Number(event.target.value))}
                />
                <span className="ws-eye-value">{eyeIntensity}%</span>
              </div>
            )}
          </div>
          <NavLink className={({ isActive }) => `ws-header-nav-btn${isActive ? ' is-active' : ''}`} to="/audit" aria-label="Audit log" title="Audit log">
            <ScrollText size={15} />
            <span className="ws-header-nav-label">Audit</span>
          </NavLink>
          <NavLink className={({ isActive }) => `ws-header-nav-btn ws-header-settings${isActive ? ' is-active' : ''}`} to="/settings" aria-label="Settings" title="Workspace settings">
            <Settings size={15} />
            <span className="ws-header-nav-label">Settings</span>
          </NavLink>
          <div className="ws-profile-wrap" ref={profileMenuRef}>
            <button
              ref={profileTriggerRef}
              type="button"
              className={`ws-profile-trigger${profileMenuOpen ? ' is-open' : ''}`}
              aria-label="Account menu"
              aria-expanded={profileMenuOpen}
              aria-haspopup="menu"
              onClick={() => setProfileMenuOpen(open => !open)}
            >
              <span className="ws-avatar ws-avatar-sm">{initials}</span>
              <span className="ws-profile-name">{accountName}</span>
              <ChevronDown size={13} className="ws-profile-chevron" />
            </button>
            {profileMenuOpen && (
              <div ref={profileDropdownRef} className="ws-profile-menu" role="menu" aria-label="Account options">
                <div className="ws-profile-menu-head">
                  <strong>{accountName}</strong>
                  <small>{user?.email || 'TORQ account'}</small>
                </div>
                <Link to="/settings" role="menuitem" className="ws-profile-menu-item" onClick={navigateAway}>
                  <Settings size={14} />
                  <span>Workspace settings</span>
                </Link>
                <Link to="/audit" role="menuitem" className="ws-profile-menu-item" onClick={navigateAway}>
                  <ScrollText size={14} />
                  <span>Audit log</span>
                </Link>
                <button type="button" role="menuitem" className="ws-profile-menu-item" onClick={() => { setProfileMenuOpen(false); setReleasesOpen(true); }}>
                  <Sparkles size={14} />
                  <span>What&apos;s new</span>
                </button>
                <div className="ws-profile-menu-sep" />
                <button type="button" role="menuitem" className="ws-profile-menu-item ws-profile-menu-danger" disabled={signingOut} onClick={signOut}>
                  <LogOut size={14} />
                  <span>{signingOut ? 'Signing out...' : 'Sign out'}</span>
                </button>
              </div>
            )}
          </div>
        </div>
      </header>
      <main id="workspace-content" tabIndex={-1} className="ws-content">
        {showAnnouncement && announcementRelease && (
          <div className="ws-release-banner" role="region" aria-label="Release announcement">
            <Sparkles size={15} style={{ color: 'var(--color-orange)', flexShrink: 0 }} aria-hidden="true" />
            <span className="ws-release-banner-text">
              <strong>{releaseSnapshot?.update_available ? 'Update available:' : 'New release:'}</strong>{' '}
              {announcementRelease.name || announcementRelease.tag_name}
            </span>
            <div className="ws-release-banner-actions">
              <button type="button" className="ws-release-banner-btn" onClick={() => setReleasesOpen(true)}>
                What&apos;s new
              </button>
              {isAdmin && releaseSnapshot?.update_available && (
                <Link to="/deployment" className="ws-release-banner-link">
                  View update
                </Link>
              )}
              <button type="button" className="ws-icon-button" aria-label="Dismiss announcement" onClick={dismissAnnouncement}>
                <X size={14} aria-hidden="true" />
              </button>
            </div>
          </div>
        )}
        {children}
      </main>
    </div>
    <ReleasesDialog open={releasesOpen} onClose={() => setReleasesOpen(false)} snapshot={releaseSnapshot} />
    <dialog ref={dialog} className="ws-command" aria-labelledby="ws-command-title" onClick={event => { if (event.target === event.currentTarget) dialog.current?.close(); }}>
      <div className="ws-command-heading"><Search size={18} /><h2 id="ws-command-title">Search your CRM</h2><button type="button" className="ws-icon-button" aria-label="Close search" onClick={() => dialog.current?.close()}><X size={18} /></button></div>
      <input ref={searchInput} value={query} onChange={event => { const value = event.target.value; setQuery(value); setResults([]); setSearchError(''); setSearching(value.trim().length >= 2); }} placeholder="Search contacts, companies, deals, and pages..." aria-label="Search CRM" />
      <div className="ws-command-results"><span className="ws-result-label">PAGES</span>{matchingPages.slice(0, query ? 20 : 6).map(page => <Link key={page.href} to={page.href} onClick={navigateAway}>{page.icon}<span>{page.name}</span><ArrowDownLeft size={12} /></Link>)}
        {query.trim().length >= 2 && <><span className="ws-result-label">RECORDS</span>{searching ? <p className="ws-search-status" role="status"><Loader2 size={14} className="loading-spinner" />Searching your workspace...</p> : searchError ? <p className="ws-search-status" role="alert"><CircleAlert size={14} />{searchError}</p> : results.length === 0 ? <p className="ws-search-status">No matching records.</p> : results.map(result => <Link key={`${result.entity_type}-${result.entity_id}`} to={recordUrl(result.entity_type, result.entity_id) || '/dashboard'} onClick={navigateAway}><Search size={14} /><span>{result.title}<small>{result.subtitle || result.entity_type}</small></span><ArrowUpRight size={13} /></Link>)}</>}
        {query && matchingPages.length === 0 && query.trim().length < 2 && <p className="ws-search-status">Type at least two characters to search records.</p>}
      </div><div className="ws-command-footer"><span>Tab to navigate · Enter to open</span><span>Esc to close</span></div>
    </dialog>
  </div>;
}
