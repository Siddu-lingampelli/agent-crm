import {
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
} from 'react';

function handleTablistKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
  if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(event.key)) return;
  const tabs = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]:not([disabled])'));
  const idx = tabs.indexOf(document.activeElement as HTMLButtonElement);
  if (idx < 0 || tabs.length === 0) return;
  event.preventDefault();
  const next = event.key === 'Home' ? 0
    : event.key === 'End' ? tabs.length - 1
    : event.key === 'ArrowRight' ? (idx + 1) % tabs.length
    : (idx - 1 + tabs.length) % tabs.length;
  tabs[next]?.click();
  tabs[next]?.focus();
}
import { Link } from 'react-router-dom';
import { animate, createTimeline, stagger, svg } from 'animejs';
import {
  Activity,
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  Bot,
  Building2,
  Check,
  CheckSquare,
  ChevronDown,
  Code2,
  Database,
  Filter,
  GitBranch,
  Home,
  LayoutDashboard,
  Layers,
  Menu,
  MoreHorizontal,
  Plus,
  RotateCcw,
  Terminal,
  Users,
  Webhook,
  Workflow,
  X,
} from 'lucide-react';
import { AsciiServerStackCanvas, AsciiTorusBgCanvas } from './AsciiHalftone';
import './HomePage.css';

type Scheme = 'muted' | 'light' | 'dark';
const year = new Date().getFullYear();

const reducedMotionQuery = '(prefers-reduced-motion: reduce)';
function subscribeMotionPreference(onChange: () => void) {
  const media = window.matchMedia(reducedMotionQuery);
  media.addEventListener('change', onChange);
  return () => media.removeEventListener('change', onChange);
}
function useMotionPreference() {
  return useSyncExternalStore(
    subscribeMotionPreference,
    () => window.matchMedia(reducedMotionQuery).matches,
    () => true
  );
}

function useElementSize<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const update = () => {
      const rect = el.getBoundingClientRect();
      setSize((prev) =>
        Math.abs(prev.width - rect.width) < 1 && Math.abs(prev.height - rect.height) < 1
          ? prev
          : { width: Math.round(rect.width), height: Math.round(rect.height) }
      );
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  return { ref, size };
}

function Brand({ inverse = false }: { inverse?: boolean }) {
  return (
    <span className={`tq-brand${inverse ? ' is-inverse' : ''}`}>
      <svg viewBox="0 0 30 30" fill="none" aria-hidden="true">
        <path
          d="M3 8h20v6H3zM9 20h20v6H9z"
          fill="currentColor"
          transform="rotate(-28 16 16)"
        />
      </svg>
      <span>torq</span>
    </span>
  );
}

function SweepButton({
  to,
  href,
  variant = 'filled',
  tone = 'default',
  size = 'medium',
  children,
  onClick,
}: {
  to?: string;
  href?: string;
  variant?: 'filled' | 'outlined';
  tone?: 'default' | 'orange' | 'purple';
  size?: 'small' | 'medium';
  children: ReactNode;
  onClick?: () => void;
}) {
  const inner = (
    <>
      <span className="tq-btn-hover-layer" aria-hidden="true">
        <span />
      </span>
      <span className="tq-btn-content">{children}</span>
    </>
  );

  if (to) {
    return (
      <Link
        to={to}
        className="tq-btn"
        data-variant={variant}
        data-tone={tone}
        data-size={size}
        onClick={onClick}
      >
        {inner}
      </Link>
    );
  }
  return (
    <a
      href={href ?? '#'}
      className="tq-btn"
      data-variant={variant}
      data-tone={tone}
      data-size={size}
      onClick={onClick}
    >
      {inner}
    </a>
  );
}

/* Crisp continuous 1px-stroked 45-degree chamfer shoulder card matching Twenty.com */
function ChamferShoulderCard({
  children,
  dark = false,
  accent = 'purple',
  className = '',
}: {
  children: ReactNode;
  dark?: boolean;
  accent?: 'orange' | 'purple';
  className?: string;
}) {
  const { ref, size } = useElementSize<HTMLDivElement>();
  const w = Math.max(size.width, 200);
  const h = Math.max(size.height, 160);
  const shoulder = w > 540 ? 156 : w > 340 ? Math.round(w * 0.28) : Math.round(w * 0.22);
  const drop = w < 380 ? 18 : 24;
  const r = 4;

  const d = useMemo(() => {
    const x1 = w - shoulder - drop;
    const x2 = w - shoulder;
    return [
      `M ${r} 0.5`,
      `H ${x1 - 2}`,
      `Q ${x1} 0.5 ${x1 + 2} 2.5`,
      `L ${x2 - 2} ${drop - 1.5}`,
      `Q ${x2} ${drop + 0.5} ${x2 + 2} ${drop + 0.5}`,
      `H ${w - r}`,
      `A ${r} ${r} 0 0 1 ${w - 0.5} ${drop + r}`,
      `V ${h - r}`,
      `A ${r} ${r} 0 0 1 ${w - r} ${h - 0.5}`,
      `H ${r}`,
      `A ${r} ${r} 0 0 1 0.5 ${h - r}`,
      `V ${r}`,
      `A ${r} ${r} 0 0 1 ${r} 0.5 Z`,
    ].join(' ');
  }, [w, h, shoulder, drop]);

  return (
    <div ref={ref} className={`tq-chamfer-card is-accent-${accent}${dark ? ' is-dark' : ''} ${className}`}>
      {size.width > 0 && (
        <svg
          className="tq-chamfer-svg"
          viewBox={`0 0 ${w} ${h}`}
          preserveAspectRatio="none"
          fill="none"
          aria-hidden="true"
        >
          <path
            d={d}
            fill={dark ? '#1c1c1c' : '#ffffff'}
            stroke={dark ? 'rgba(255,255,255,0.18)' : 'rgba(28,28,28,0.18)'}
            strokeWidth="1"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
      )}
      <div className="tq-chamfer-inner">{children}</div>
    </div>
  );
}

/* Crisp continuous 1px-stroked architectural side-notch frame */
function SideNotchFrame({
  children,
  dark = true,
  className = '',
}: {
  children: ReactNode;
  dark?: boolean;
  className?: string;
}) {
  const { ref, size } = useElementSize<HTMLDivElement>();
  const w = Math.max(size.width, 200);
  const h = Math.max(size.height, 200);
  const notchDepth = w < 640 ? 0 : 24;
  const r = 4;

  const d = useMemo(() => {
    if (notchDepth === 0) {
      return `M ${r} 0.5 H ${w - r} A ${r} ${r} 0 0 1 ${w - 0.5} ${r} V ${h - r} A ${r} ${r} 0 0 1 ${w - r} ${h - 0.5} H ${r} A ${r} ${r} 0 0 1 0.5 ${h - r} V ${r} A ${r} ${r} 0 0 1 ${r} 0.5 Z`;
    }
    const y1 = Math.round(h * 0.25);
    const y2 = y1 + 28;
    const y3 = Math.round(h * 0.72);
    const y4 = y3 + 28;
    return [
      `M ${r} 0.5`,
      `H ${w - r}`,
      `A ${r} ${r} 0 0 1 ${w - 0.5} ${r}`,
      `V ${h - r}`,
      `A ${r} ${r} 0 0 1 ${w - r} ${h - 0.5}`,
      `H ${r}`,
      `A ${r} ${r} 0 0 1 0.5 ${h - r}`,
      `V ${y4}`,
      `L ${notchDepth} ${y3}`,
      `V ${y2}`,
      `L 0.5 ${y1}`,
      `V ${r}`,
      `A ${r} ${r} 0 0 1 ${r} 0.5 Z`,
    ].join(' ');
  }, [w, h, notchDepth]);

  return (
    <div ref={ref} className={`tq-notch-frame${dark ? ' is-dark' : ''} ${className}`}>
      {size.width > 0 && (
        <svg
          className="tq-notch-svg"
          viewBox={`0 0 ${w} ${h}`}
          preserveAspectRatio="none"
          fill="none"
          aria-hidden="true"
        >
          <path
            d={d}
            fill={dark ? '#1c1c1c' : '#ffffff'}
            stroke={dark ? 'rgba(255,255,255,0.18)' : 'rgba(28,28,28,0.18)'}
            strokeWidth="1"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
      )}
      <div className="tq-notch-inner">{children}</div>
    </div>
  );
}

type SampleDeal = {
  id: string;
  company: string;
  mark: string;
  color: string;
  contact: string;
  stage: 'Discovery' | 'In conversation' | 'Proposal' | 'Won';
  pct: number;
  value: number;
};

const initialSampleDeals: SampleDeal[] = [
  { id: '1', company: 'Form Studio', mark: 'FS', color: '#1c1c1c', contact: 'Jamie Chen', stage: 'Discovery', pct: 20, value: 6000 },
  { id: '2', company: 'Northline', mark: 'NL', color: '#FF5A1F', contact: 'Sam Rivera', stage: 'In conversation', pct: 55, value: 9000 },
  { id: '3', company: 'Sonder', mark: 'SN', color: '#4a38f5', contact: 'Dana Ruiz', stage: 'Proposal', pct: 80, value: 15000 },
  { id: '4', company: 'Meridian', mark: 'MR', color: '#2a2a2a', contact: 'Alex Morgan', stage: 'Won', pct: 100, value: 32000 },
];

const sampleMcpTools = [
  'companies.list — List companies with pagination and filters',
  'leads.convert — Convert a lead to contact, company, and deal',
  'deals.update — Update deal stage, probability, and close date',
  'workflows.execute — Run a workflow and inspect per-step status',
];

function HeroProductShowcase({ reduce }: { reduce: boolean }) {
  const [activeNav, setActiveNav] = useState<'Workspace' | 'Pipeline' | 'Workflows'>('Workspace');
  const [openOnly, setOpenOnly] = useState(false);
  const [overlayTab, setOverlayTab] = useState<'mcp' | 'rest'>('mcp');
  const [toolIdx, setToolIdx] = useState(0);
  const [pulseSeed, setPulseSeed] = useState(0);
  const wfRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (reduce) return;
    const timer = window.setInterval(() => {
      setToolIdx((prev) => (prev + 1) % sampleMcpTools.length);
    }, 3200);
    return () => window.clearInterval(timer);
  }, [reduce]);

  useEffect(() => {
    if (activeNav !== 'Workflows' || reduce || !wfRef.current) return;
    const nodes = wfRef.current.querySelectorAll('.tq-wf-node');
    const paths = wfRef.current.querySelectorAll('.tq-wf-draw-path');
    const anims: Array<{ revert: () => void }> = [];
    anims.push(animate(nodes, {
      translateY: [12, 0],
      opacity: [0, 1],
      duration: 420,
      delay: stagger(110),
      ease: 'outExpo',
    }));
    if (paths.length > 0) {
      anims.push(animate(svg.createDrawable(paths), {
        draw: ['0 0', '0 1'],
        duration: 560,
        delay: stagger(150, { start: 100 }),
        ease: 'outQuad',
      }));
    }
    return () => anims.forEach((a) => a.revert());
  }, [activeNav, pulseSeed, reduce]);

  const visibleRows = openOnly
    ? initialSampleDeals.filter((r) => r.stage !== 'Won')
    : initialSampleDeals;

  return (
    <div className="tq-hero-frame" data-hero-item>
      <div className="tq-app-window">
        <div className="tq-app-chrome">
          <div className="tq-chrome-dots" aria-hidden="true">
            <span />
            <span />
            <span />
          </div>
          <div className="tq-chrome-url">
            <span className="tq-chrome-dot-live" aria-hidden="true" />
            <span>{activeNav === 'Workspace' ? 'Workspace' : `Workspace / ${activeNav}`} (Sample preview)</span>
          </div>
          <div className="tq-chrome-actions">
            <span className="tq-chrome-pill">SAMPLE DATA</span>
          </div>
        </div>

        <div className="tq-app-body">
          <aside className="tq-app-sidebar" aria-label="Sample workspace navigation">
            <div className="tq-sidebar-ws">
              <span className="tq-ws-avatar">T</span>
              <div>
                <strong>TORQ Workspace</strong>
                <small>Self-hosted</small>
              </div>
              <ChevronDown size={13} aria-hidden="true" />
            </div>

            <div className="tq-sidebar-group">
              <span className="tq-sidebar-label">VIEWS</span>
              <button
                type="button"
                className={`tq-sidebar-item${activeNav === 'Workspace' ? ' is-active' : ''}`}
                onClick={() => setActiveNav('Workspace')}
              >
                <LayoutDashboard size={14} />
                <span>Sales Pipeline</span>
              </button>
              <button
                type="button"
                className={`tq-sidebar-item${activeNav === 'Pipeline' ? ' is-active' : ''}`}
                onClick={() => setActiveNav('Pipeline')}
              >
                <Layers size={14} />
                <span>Stage Weights</span>
              </button>
              <button
                type="button"
                className={`tq-sidebar-item tq-anim-sidebar-flash${activeNav === 'Workflows' ? ' is-active' : ''}`}
                onClick={() => {
                  setActiveNav('Workflows');
                  setPulseSeed((n) => n + 1);
                }}
              >
                <Workflow size={14} />
                <span>Workflows</span>
                <span className="tq-sidebar-badge">MCP</span>
              </button>
            </div>

            <div className="tq-sidebar-group">
              <span className="tq-sidebar-label">OPEN IN APP</span>
              <Link to="/contacts" className="tq-sidebar-item">
                <Users size={14} />
                <span>Contacts</span>
              </Link>
              <Link to="/companies" className="tq-sidebar-item">
                <Building2 size={14} />
                <span>Companies</span>
              </Link>
              <Link to="/agent-console" className="tq-sidebar-item">
                <Bot size={14} />
                <span>Agent Console</span>
              </Link>
            </div>
          </aside>

          <div className="tq-app-main">
            <div className="tq-app-toolbar">
              <div className="tq-toolbar-left">
                <span className="tq-toolbar-title">
                  {activeNav === 'Workspace'
                    ? 'Sample Deals'
                    : activeNav === 'Pipeline'
                      ? 'Weighted by Stage Probability'
                      : 'Won-Deal Follow-up Workflow'}
                </span>
                <span className="tq-toolbar-count">{visibleRows.length}</span>
              </div>
              <div className="tq-toolbar-right">
                {activeNav !== 'Workflows' && (
                  <button
                    type="button"
                    className={`tq-filter-chip${openOnly ? ' is-selected' : ''}`}
                    onClick={() => setOpenOnly((v) => !v)}
                  >
                    <Filter size={12} />
                    <span>{openOnly ? 'Open only ×' : 'Open deals'}</span>
                  </button>
                )}
                <Link to="/deals" className="tq-new-record-btn">
                  <Plus size={12} />
                  <span>Open Pipeline</span>
                </Link>
              </div>
            </div>

            {activeNav === 'Workflows' ? (
              <div className="tq-hero-workflow-mini" ref={wfRef} key={pulseSeed}>
                <div className="tq-wf-node">
                  <span className="tq-wf-tag is-orange">TRIGGER</span>
                  <strong>Deal reaches Won stage</strong>
                </div>
                <svg className="tq-wf-connector" viewBox="0 0 80 28" aria-hidden="true">
                  <path
                    className="tq-wf-draw-path"
                    d="M0 14 H72 M66 8 L74 14 L66 20"
                    fill="none"
                    stroke="#FF5A1F"
                    strokeWidth="1.75"
                  />
                </svg>
                <div className="tq-wf-node">
                  <span className="tq-wf-tag is-purple">CONDITION</span>
                  <strong>Deal value above $10,000</strong>
                </div>
                <svg className="tq-wf-connector" viewBox="0 0 80 28" aria-hidden="true">
                  <path
                    className="tq-wf-draw-path"
                    d="M0 14 H72 M66 8 L74 14 L66 20"
                    fill="none"
                    stroke="#4a38f5"
                    strokeWidth="1.75"
                  />
                </svg>
                <div className="tq-wf-node">
                  <span className="tq-wf-tag is-dark">MCP + WEBHOOK</span>
                  <strong>Create task &amp; POST payload</strong>
                </div>
              </div>
            ) : (
              <div className="tq-table-wrap">
                <table className="tq-hero-table">
                  <thead>
                    <tr className="tq-anim-table-head">
                      <th>Company</th>
                      <th>Contact</th>
                      <th>Stage</th>
                      <th>{activeNav === 'Pipeline' ? 'Probability' : 'Value'}</th>
                      <th>Weight</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visibleRows.map((row, index) => (
                      <tr
                        key={row.id + (openOnly ? '-open' : '')}
                        className="tq-anim-table-row"
                        style={{ animationDelay: `${index * 55}ms` }}
                      >
                        <td>
                          <span className="tq-row-entity">
                            <span className="tq-row-mark" style={{ backgroundColor: row.color }}>
                              {row.mark}
                            </span>
                            <strong>{row.company}</strong>
                          </span>
                        </td>
                        <td>{row.contact}</td>
                        <td>
                          <span className="tq-stage-pill">{row.stage}</span>
                        </td>
                        <td className="tq-mono-muted">
                          {activeNav === 'Pipeline'
                            ? `${row.pct}%`
                            : `$${row.value.toLocaleString('en-US')}`}
                        </td>
                        <td>
                          <span className={`tq-icp-pill${row.pct >= 80 ? ' is-true' : ''}`}>
                            {row.pct}%
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Overlapping Floating MCP / REST API Panel */}
      <div className="tq-floating-copilot" data-hero-copilot>
        <div className="tq-copilot-bar">
          <div className="tq-copilot-tabs" role="tablist" aria-orientation="horizontal" aria-label="MCP or REST API view" onKeyDown={handleTablistKeyDown}>
            <button
              type="button"
              role="tab"
              tabIndex={overlayTab === 'mcp' ? 0 : -1}
              aria-selected={overlayTab === 'mcp'}
              onClick={() => setOverlayTab('mcp')}
            >
              <Bot size={12} />
              <span>MCP Endpoint</span>
            </button>
            <button
              type="button"
              role="tab"
              tabIndex={overlayTab === 'rest' ? 0 : -1}
              aria-selected={overlayTab === 'rest'}
              onClick={() => setOverlayTab('rest')}
            >
              <Code2 size={12} />
              <span>REST /api/v1</span>
            </button>
          </div>
          <div className="tq-copilot-meta">
            <span className="tq-diff-plus">92 MCP Tools</span>
            <span className="tq-repo-path">Streamable HTTP</span>
          </div>
        </div>

        {overlayTab === 'mcp' ? (
          <div className="tq-copilot-body">
            <div className="tq-copilot-prompt">
              <span className="tq-anim-object-icon">
                <Terminal size={13} />
              </span>
              <span key={toolIdx} className="tq-anim-prompt-swap">
                {sampleMcpTools[toolIdx]}
              </span>
              <span className="tq-caret" aria-hidden="true" />
            </div>
            <div className="tq-copilot-reply">
              <span className="tq-thinking-dots" aria-hidden="true">
                <span />
                <span />
                <span />
              </span>
              <code>Per-agent API keys · OAuth clients · Full audit log</code>
            </div>
          </div>
        ) : (
          <pre className="tq-copilot-code">
            <code>{`GET  /api/v1/companies
POST /api/v1/contacts/create
GET  /api/v1/deals
POST /api/v1/workflows/execute`}</code>
          </pre>
        )}
      </div>

      {/* Subtle Autonomous Purple Agent Cursor touring workspace UI */}
      {!reduce && (
        <div className="tq-demo-cursor" aria-hidden="true">
          <span className="tq-demo-cursor-ring" />
          <svg width="17" height="20" viewBox="0 0 17 20" fill="none">
            <path
              d="M1.2 1.2L6.6 17.6L9.1 10.6L15.8 8.3L1.2 1.2Z"
              fill="#4a38f5"
              stroke="#ffffff"
              strokeWidth="1.5"
              strokeLinejoin="round"
            />
          </svg>
          <span className="tq-demo-cursor-pill">MCP Agent</span>
        </div>
      )}
    </div>
  );
}

const monthlySampleRevenue = [
  { month: 'Jan', val: 42 },
  { month: 'Feb', val: 55 },
  { month: 'Mar', val: 48 },
  { month: 'Apr', val: 67 },
  { month: 'May', val: 74 },
  { month: 'Jun', val: 92 },
];

function DarkEngineSlab({ reduce }: { reduce: boolean }) {
  const slabRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!slabRef.current || reduce) return;
    const bars = slabRef.current.querySelectorAll<HTMLElement>('.tq-slab-bar-fill');
    const anims: Array<{ revert: () => void }> = [];
    const obs = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          anims.push(animate(bars, {
            scaleY: [0, 1],
            duration: 680,
            delay: stagger(75),
            ease: 'outExpo',
          }));
          obs.disconnect();
        }
      },
      { threshold: 0.25 }
    );
    obs.observe(slabRef.current);
    return () => {
      obs.disconnect();
      anims.forEach((a) => a.revert());
    };
  }, [reduce]);

  return (
    <div ref={slabRef} data-reveal>
      <SideNotchFrame dark className="tq-featured-dark-slab">
        <div className="tq-slab-grid">
          <div className="tq-slab-left">
            <span className="tq-mono-tag">SIX PARTS OF ONE WORKSPACE</span>
            <h2>Nothing here is a silo. Every view reads the same records.</h2>
            <p>
              The dashboard reads the deals the pipeline wrote, the tasks the workflows created, and the records the
              REST API and MCP endpoint return.
            </p>
            <div className="tq-slab-chart-box" aria-label="Sample monthly won revenue chart">
              <div className="tq-slab-chart-head">
                <span>REPORTING · WON REVENUE (SAMPLE)</span>
                <code>Jan – Jun</code>
              </div>
              <div className="tq-slab-bars">
                {monthlySampleRevenue.map((item, idx) => (
                  <div className="tq-slab-bar-col" key={item.month}>
                    <div className="tq-slab-bar-track">
                      <span
                        className={`tq-slab-bar-fill${idx === monthlySampleRevenue.length - 1 ? ' is-orange' : ''}`}
                        style={{ height: `${Math.round((item.val / 92) * 100)}%` }}
                      />
                    </div>
                    <small>{item.month}</small>
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="tq-slab-metrics">
            <div>
              <code className="is-orange">Go + SQLite</code>
              <span>Single binary + WAL &amp; FTS5 search (Postgres supported)</span>
            </div>
            <div>
              <code className="is-purple">92 Tools</code>
              <span>MCP Streamable HTTP + JSON REST under /api/v1</span>
            </div>
            <div>
              <code className="is-white">Argon2id</code>
              <span>Session cookies, CSRF, AES-256-GCM &amp; SSRF guards</span>
            </div>
          </div>
        </div>
      </SideNotchFrame>
    </div>
  );
}

function ShoulderCardRecordsPreview({ reduce }: { reduce: boolean }) {
  const [mode, setMode] = useState<'fts' | 'convert' | 'stages'>('fts');
  const [paused, setPaused] = useState(false);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (reduce || paused) return;
    const order: Array<'fts' | 'convert' | 'stages'> = ['fts', 'convert', 'stages'];
    const id = window.setInterval(() => {
      setMode((curr) => order[(order.indexOf(curr) + 1) % order.length]!);
    }, 4400);
    return () => window.clearInterval(id);
  }, [paused, reduce]);

  useEffect(() => {
    if (!panelRef.current || reduce) return;
    const anims: Array<{ revert: () => void }> = [];
    const items = panelRef.current.querySelectorAll('.tq-cw-anim');
    if (items.length > 0) {
      anims.push(animate(items, {
        translateY: [10, 0],
        opacity: [0, 1],
        duration: 420,
        delay: stagger(65),
        ease: 'outExpo',
      }));
    }
    const fills = panelRef.current.querySelectorAll('.tq-cw-bar-fill');
    if (fills.length > 0) {
      anims.push(animate(fills, {
        scaleX: [0, 1],
        duration: 620,
        delay: stagger(80),
        ease: 'outExpo',
      }));
    }
    return () => anims.forEach((a) => a.revert());
  }, [mode, reduce]);

  return (
    <div
      className="tq-cw-widget"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
    >
      <div className="tq-cw-tab-bar" role="tablist" aria-orientation="horizontal" aria-label="Records and pipeline preview" onKeyDown={handleTablistKeyDown}>
        {[
          { id: 'fts' as const, label: 'FTS5 Search' },
          { id: 'convert' as const, label: 'Lead Convert' },
          { id: 'stages' as const, label: 'Stage Weights' },
        ].map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            tabIndex={mode === t.id ? 0 : -1}
            aria-selected={mode === t.id}
            onClick={() => {
              setPaused(true);
              setMode(t.id);
            }}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div ref={panelRef} className="tq-cw-stage" key={mode}>
        {mode === 'fts' && (
          <>
            <div className="tq-cw-search-bar tq-cw-anim">
              <span className="tq-cw-dot-purple" aria-hidden="true" />
              <code>SELECT * FROM fts5_index MATCH ...</code>
            </div>
            <div className="tq-cw-rows">
              <div className="tq-cw-row tq-cw-anim">
                <Database size={13} className="is-orange" />
                <span>Companies · Domain, industry &amp; size band</span>
                <code>/companies</code>
              </div>
              <div className="tq-cw-row tq-cw-anim">
                <Users size={13} className="is-purple" />
                <span>Contacts · Roles &amp; shared timeline notes</span>
                <code>/contacts</code>
              </div>
              <div className="tq-cw-row tq-cw-anim">
                <CheckSquare size={13} className="is-orange" />
                <span>Tasks &amp; Projects · Linked full-text search</span>
                <code>/tasks</code>
              </div>
            </div>
          </>
        )}

        {mode === 'convert' && (
          <div className="tq-cw-convert-flow">
            <div className="tq-cw-convert-source tq-cw-anim">
              <span className="tq-wf-tag is-orange">SINGLE-STEP CONVERT</span>
              <strong>Qualified Lead Record</strong>
            </div>
            <div className="tq-cw-convert-targets">
              <div className="tq-cw-target-pill tq-cw-anim">
                <span className="tq-cw-dot-purple" aria-hidden="true" />
                <span>Contact</span>
              </div>
              <div className="tq-cw-target-pill tq-cw-anim">
                <span className="tq-cw-dot-orange" aria-hidden="true" />
                <span>Company</span>
              </div>
              <div className="tq-cw-target-pill tq-cw-anim">
                <span className="tq-cw-dot-purple" aria-hidden="true" />
                <span>Deal + Stage</span>
              </div>
            </div>
          </div>
        )}

        {mode === 'stages' && (
          <div className="tq-cw-rows">
            {[
              { name: 'Discovery', pct: 20, tone: 'purple' },
              { name: 'Qualified', pct: 45, tone: 'purple' },
              { name: 'Proposal', pct: 75, tone: 'orange' },
              { name: 'Closed Won', pct: 100, tone: 'orange' },
            ].map((st) => (
              <div className="tq-cw-stage-row tq-cw-anim" key={st.name}>
                <span>{st.name}</span>
                <div className="tq-tool-bar-track">
                  <span
                    className={`tq-cw-bar-fill tq-tool-bar-fill is-${st.tone}`}
                    style={{ width: `${st.pct}%` }}
                  />
                </div>
                <code>{st.pct}%</code>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function ShoulderCardWorkflowPreview({ reduce }: { reduce: boolean }) {
  const wrapRef = useRef<HTMLDivElement>(null);
  const [activeStep, setActiveStep] = useState(0);

  useEffect(() => {
    if (reduce) return;
    const id = window.setInterval(() => {
      setActiveStep((s) => (s + 1) % 3);
    }, 1800);
    return () => window.clearInterval(id);
  }, [reduce]);

  useEffect(() => {
    if (!wrapRef.current || reduce) return;
    const paths = wrapRef.current.querySelectorAll('.tq-card-wf-path');
    const dots = wrapRef.current.querySelectorAll('.tq-card-wf-pulse');
    const anims: Array<{ revert: () => void }> = [];
    const obs = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          if (paths.length > 0) {
            anims.push(animate(svg.createDrawable(paths), {
              draw: ['0 0', '0 1'],
              duration: 720,
              delay: stagger(160),
              ease: 'outExpo',
            }));
          }
          dots.forEach((dot, idx) => {
            const targetPath = paths[idx];
            if (targetPath) {
              anims.push(animate(dot, {
                ...svg.createMotionPath(targetPath),
                duration: 2000,
                delay: idx * 380,
                loop: true,
                ease: 'linear',
              }));
            }
          });
          obs.disconnect();
        }
      },
      { threshold: 0.25 }
    );
    obs.observe(wrapRef.current);
    return () => {
      obs.disconnect();
      anims.forEach((a) => a.revert());
    };
  }, [reduce]);

  const nodes = [
    { tag: 'TRIGGER', tone: 'is-orange', title: 'Deal → Won / Webhook' },
    { tag: 'CONDITION', tone: 'is-purple', title: 'Step guard & delay' },
    { tag: 'MCP + HMAC', tone: 'is-purple', title: 'Tool + Signed payload' },
  ];

  return (
    <div ref={wrapRef} className="tq-cw-widget is-dark">
      <div className="tq-cw-dark-head">
        <span>WORKFLOW RUN ENGINE</span>
        <code>OAuth + Audit logged</code>
      </div>

      <div className="tq-cw-wf-chain">
        {nodes.map((node, idx) => (
          <div className="tq-cw-wf-unit" key={node.tag}>
            <button
              type="button"
              className={`tq-card-wf-node${activeStep === idx ? ' is-live' : ''}`}
              onClick={() => setActiveStep(idx)}
            >
              <span className={`tq-wf-tag ${node.tone}`}>{node.tag}</span>
              <strong>{node.title}</strong>
            </button>
            {idx < nodes.length - 1 && (
              <svg className="tq-card-wf-svg" viewBox="0 0 64 20" aria-hidden="true">
                <path
                  className="tq-card-wf-path"
                  d="M 2 10 H 58 M 53 5 L 59 10 L 53 15"
                  fill="none"
                  stroke={idx === 0 ? '#695be8' : '#FF5A1F'}
                  strokeWidth="1.5"
                />
                <circle
                  className="tq-card-wf-pulse"
                  r="3"
                  fill={idx === 0 ? '#FF5A1F' : '#a399ff'}
                />
              </svg>
            )}
          </div>
        ))}
      </div>

      <div className="tq-cw-links-row">
        <Link to="/mcp-connections" className="tq-cw-mini-link">
          <Terminal size={12} />
          <span>/mcp-connections</span>
        </Link>
        <Link to="/webhooks" className="tq-cw-mini-link">
          <Webhook size={12} />
          <span>/webhooks (HMAC)</span>
        </Link>
      </div>
    </div>
  );
}

function ShoulderCardOpsPreview({ reduce }: { reduce: boolean }) {
  const [view, setView] = useState<'reporting' | 'ops'>('reporting');
  const stageRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!stageRef.current || reduce) return;
    const anims: Array<{ revert: () => void }> = [];
    const curve = stageRef.current.querySelector('.tq-ops-sparkline-path');
    if (curve) {
      anims.push(animate(svg.createDrawable(curve), {
        draw: ['0 0', '0 1'],
        duration: 850,
        ease: 'outExpo',
      }));
    }
    const items = stageRef.current.querySelectorAll('.tq-ops-anim');
    if (items.length > 0) {
      anims.push(animate(items, {
        translateY: [8, 0],
        opacity: [0, 1],
        duration: 420,
        delay: stagger(70),
        ease: 'outExpo',
      }));
    }
    return () => anims.forEach((a) => a.revert());
  }, [view, reduce]);

  return (
    <div className="tq-cw-widget">
      <div className="tq-cw-tab-bar" role="tablist" aria-orientation="horizontal" aria-label="Reporting and operations views" onKeyDown={handleTablistKeyDown}>
        <button
          type="button"
          role="tab"
          tabIndex={view === 'reporting' ? 0 : -1}
          aria-selected={view === 'reporting'}
          onClick={() => setView('reporting')}
        >
          Server Reporting
        </button>
        <button
          type="button"
          role="tab"
          tabIndex={view === 'ops' ? 0 : -1}
          aria-selected={view === 'ops'}
          onClick={() => setView('ops')}
        >
          Audit &amp; Health
        </button>
      </div>

      <div ref={stageRef} className="tq-cw-stage" key={view}>
        {view === 'reporting' ? (
          <>
            <div className="tq-ops-spark-wrap tq-ops-anim">
              <div className="tq-ops-spark-head">
                <span>MONTHLY WON REVENUE CURVE</span>
                <code>No spreadsheets</code>
              </div>
              <svg className="tq-ops-sparkline" viewBox="0 0 280 56" aria-hidden="true">
                <path
                  className="tq-ops-sparkline-path"
                  d="M 6 46 C 48 42, 62 34, 96 36 C 130 38, 154 20, 188 22 C 222 24, 242 10, 274 6"
                  fill="none"
                  stroke="#4a38f5"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                />
                <circle cx="274" cy="6" r="4" fill="#FF5A1F" />
              </svg>
            </div>
            <div className="tq-cw-rows">
              <div className="tq-cw-row tq-ops-anim">
                <Activity size={13} className="is-purple" />
                <span>Pipeline split by stage &amp; win probability</span>
                <code>/dashboard</code>
              </div>
              <div className="tq-cw-row tq-ops-anim">
                <Layers size={13} className="is-orange" />
                <span>Win rate tracked directly on SQLite / Postgres</span>
                <code>/deals</code>
              </div>
            </div>
          </>
        ) : (
          <div className="tq-cw-rows">
            {[
              { label: 'Request Audit Log · Every mutation recorded', route: '/audit', tone: 'orange' },
              { label: 'Health, Queue & Memory · Live probe', route: '/system', tone: 'purple' },
              { label: 'Schema Inspection & Backup · Export / restore', route: '/admin', tone: 'purple' },
            ].map((row) => (
              <div className="tq-cw-row tq-ops-anim" key={row.route}>
                <span className={`tq-cw-dot-${row.tone}`} aria-hidden="true" />
                <span>{row.label}</span>
                <code>{row.route}</code>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

const architectureSteps = [
  {
    num: '01',
    title: '01 · Core Records & Pipeline',
    copy: 'Companies, contacts, leads, deals, tasks, and projects share one database. Leads convert into contact, company, and deal in one step.',
    diagram: [
      { label: '01 · RECORDS', accent: 'orange', items: ['Companies & Contacts', 'Leads → Convert', 'FTS5 Global Search'] },
      { label: '02 · PIPELINE', accent: 'purple', items: ['Custom Stages', 'Stage Probability', 'Board & Table Views'] },
      { label: '03 · FOLLOW-UPS', accent: 'orange', items: ['Priority & Due Date', 'Today & Overdue', 'Linked to Entities'] },
    ],
  },
  {
    num: '02',
    title: '02 · Reporting & Automation',
    copy: 'Won revenue, pipeline value, and win rate compute on your server from live records while workflows run manual, scheduled, event, or webhook triggers.',
    diagram: [
      { label: '04 · REPORTING', accent: 'purple', items: ['Won Revenue / Month', 'Value by Stage', 'Win Rate Metrics'] },
      { label: '05 · TRIGGERS', accent: 'orange', items: ['Manual & Schedule', 'Entity Events', 'Inbound Webhooks'] },
      { label: '05 · STEPS', accent: 'purple', items: ['Action & Condition', 'Delay & Webhook', 'MCP Tool Call'] },
    ],
  },
  {
    num: '03',
    title: '03 · Platform & Operations',
    copy: 'Every record is reachable via JSON REST under /api/v1 and 92 MCP tools. Every request is audit-logged, with health metrics and backup import/export.',
    diagram: [
      { label: '06 · PLATFORM', accent: 'orange', items: ['REST /api/v1 JSON', 'MCP Streamable HTTP', 'HMAC Webhooks'] },
      { label: '07 · OPERATIONS', accent: 'purple', items: ['Request Audit Log', 'Health & Job Metrics', 'Schema Inspection'] },
      { label: 'SELF-HOSTING', accent: 'orange', items: ['Go Binary + Client', 'SQLite or Postgres', 'Backup Download'] },
    ],
  },
];

function ArchitectureShowcase({ reduce }: { reduce: boolean }) {
  const [step, setStep] = useState(0);
  const colsRef = useRef<HTMLDivElement>(null);
  const signalRef = useRef<SVGSVGElement>(null);
  const current = architectureSteps[step];

  useEffect(() => {
    if (reduce || !colsRef.current) return;
    const anims: Array<{ revert: () => void }> = [];
    const cols = colsRef.current.querySelectorAll('.tq-arch-col');
    anims.push(animate(cols, {
      translateY: [14, 0],
      opacity: [0, 1],
      duration: 420,
      delay: stagger(75),
      ease: 'outExpo',
    }));

    if (signalRef.current) {
      const busPath = signalRef.current.querySelector('.tq-arch-bus-path');
      const pulseDot = signalRef.current.querySelector('.tq-arch-bus-dot');
      if (busPath) {
        anims.push(animate(svg.createDrawable(busPath), {
          draw: ['0 0', '0 1'],
          duration: 600,
          ease: 'outExpo',
        }));
      }
      if (busPath && pulseDot) {
        anims.push(animate(pulseDot, {
          ...svg.createMotionPath(busPath),
          duration: 2800,
          loop: true,
          ease: 'linear',
        }));
      }
    }
    return () => anims.forEach((a) => a.revert());
  }, [step, reduce]);

  return (
    <div className="tq-arch-layout">
      <SideNotchFrame dark className="tq-arch-canvas">
        <div className="tq-arch-canvas-head">
          <span className="tq-mono-tag">SEVEN PARTS OF ONE WORKSPACE · VIEW {current.num}</span>
          <span className="tq-live-badge">
            <span className="tq-live-dot" />
            GO + SQLITE / POSTGRES
          </span>
        </div>

        <div className="tq-arch-columns" ref={colsRef} key={current.num}>
          {current.diagram.map((col) => (
            <div className="tq-arch-col" key={col.label}>
              <span className="tq-arch-col-title">{col.label}</span>
              <div className="tq-arch-nodes">
                {col.items.map((item) => (
                  <div className="tq-arch-node" key={item}>
                    <span className={`tq-node-dot is-${col.accent}`} />
                    <span>{item}</span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>

        <svg ref={signalRef} className="tq-arch-bus-svg" viewBox="0 0 600 22" aria-hidden="true">
          <path
            className="tq-arch-bus-path"
            d="M 24 11 H 576"
            fill="none"
            stroke="rgba(255,255,255,0.22)"
            strokeWidth="1.5"
            strokeDasharray="4 4"
          />
          <circle className="tq-arch-bus-dot" r="4" fill="#FF5A1F" />
        </svg>
      </SideNotchFrame>

      <div className="tq-arch-steps" role="tablist" aria-orientation="horizontal" aria-label="Workspace architecture chapters" onKeyDown={handleTablistKeyDown}>
        {architectureSteps.map((item, idx) => (
          <button
            key={item.num}
            type="button"
            role="tab"
            tabIndex={step === idx ? 0 : -1}
            aria-selected={step === idx}
            className={`tq-arch-step${step === idx ? ' is-active' : ''}`}
            onClick={() => setStep(idx)}
          >
            <span className="tq-step-num">{item.num}</span>
            <h3>{item.title}</h3>
            <p>{item.copy}</p>
          </button>
        ))}
      </div>
    </div>
  );
}

const stageOrder: SampleDeal['stage'][] = ['Discovery', 'In conversation', 'Proposal', 'Won'];
const stageMeta: Record<SampleDeal['stage'], { dot: string; pct: number }> = {
  Discovery: { dot: '#4a38f5', pct: 20 },
  'In conversation': { dot: '#FF5A1F', pct: 55 },
  Proposal: { dot: '#695be8', pct: 80 },
  Won: { dot: '#1c1c1c', pct: 100 },
};

const sampleTasks = [
  { id: 't1', label: 'Send the Studio North proposal', tag: 'Today · High' },
  { id: 't2', label: 'Introduce Jamie to the delivery team', tag: 'Today · Normal' },
  { id: 't3', label: 'Review the Arbor & Co. partnership terms', tag: 'Tomorrow · High' },
];

function GtmExperienceSection({ reduce }: { reduce: boolean }) {
  const [deals, setDeals] = useState<SampleDeal[]>(initialSampleDeals);
  const [checkedTasks, setCheckedTasks] = useState<string[]>(['t2']);
  const [activeAuditIdx, setActiveAuditIdx] = useState(0);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setActiveAuditIdx((prev) => (prev + 1) % 3);
    }, 2600);
    return () => window.clearInterval(timer);
  }, []);

  const advanceDeal = (id: string) => {
    setDeals((prev) =>
      prev.map((d) => {
        if (d.id !== id) return d;
        const nextIdx = (stageOrder.indexOf(d.stage) + 1) % stageOrder.length;
        const nextStage = stageOrder[nextIdx] ?? 'Discovery';
        return { ...d, stage: nextStage, pct: stageMeta[nextStage].pct };
      })
    );
  };

  const toggleTask = (id: string, buttonEl: HTMLButtonElement) => {
    const willCheck = !checkedTasks.includes(id);
    setCheckedTasks((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
    if (willCheck && !reduce) {
      const particles = buttonEl.querySelectorAll('.tq-confetti-dot');
      animate(particles, {
        translateX: (_el, i) => [0, Math.cos(((i ?? 0) / particles.length) * Math.PI * 2) * 28],
        translateY: (_el, i) => [0, Math.sin(((i ?? 0) / particles.length) * Math.PI * 2) * 22],
        scale: [0.5, 1.2, 0],
        opacity: [1, 1, 0],
        duration: 600,
        ease: 'outExpo',
      });
    }
  };

  const weightedTotal = deals
    .filter((d) => d.stage !== 'Won')
    .reduce((sum, d) => sum + Math.round(d.value * (d.pct / 100)), 0);

  return (
    <div className="tq-gtm-stack">
      {/* Card 1: Interactive Pipeline Kanban */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-purple">
          <div className="tq-gtm-mockup">
            <div className="tq-mockup-head">
              <span>
                <LayoutDashboard size={13} />
                Default pipeline · Weighted open: <strong>${weightedTotal.toLocaleString('en-US')}</strong>
              </span>
              <div className="tq-mockup-head-actions">
                <button
                  type="button"
                  className="tq-reset-btn"
                  onClick={() => setDeals(initialSampleDeals)}
                  title="Reset sample board"
                >
                  <RotateCcw size={12} />
                  <span>Reset</span>
                </button>
                <Link to="/deals" className="tq-mockup-link">
                  Open the pipeline <ArrowUpRight size={13} />
                </Link>
              </div>
            </div>
            <div className="tq-kanban-grid tq-kanban-four">
              {stageOrder.map((stageName) => {
                const cards = deals.filter((d) => d.stage === stageName);
                const meta = stageMeta[stageName];
                return (
                  <div className="tq-kanban-lane" key={stageName}>
                    <div className="tq-lane-head">
                      <span className="tq-lane-dot" style={{ backgroundColor: meta.dot }} />
                      <span>{stageName}</span>
                      <small>{cards.length}</small>
                    </div>
                    {cards.map((card) => (
                      <div className="tq-kanban-card" key={card.id}>
                        <div className="tq-kc-top">
                          <span className="tq-kc-mark">{card.mark}</span>
                          <span>{card.company}</span>
                          <MoreHorizontal size={12} />
                        </div>
                        <strong>${card.value.toLocaleString('en-US')}</strong>
                        <div className="tq-kc-foot">
                          <span>{card.contact}</span>
                          <button
                            type="button"
                            className="tq-move-stage-btn"
                            onClick={() => advanceDeal(card.id)}
                          >
                            Move <ArrowRight size={10} />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                );
              })}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>See every opportunity, by stage and by value</h3>
          <p>
            Click <strong>Move</strong> on any sample deal above to watch weighted pipeline value recalculate live.
            Multiple pipelines with custom stages—viewable as a board or table over the same records.
          </p>
        </div>
      </article>

      {/* Card 2: Platform & Operations (REST, MCP, Audit Log) */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-orange">
          <div className="tq-gtm-mockup tq-mockup-enrichment">
            <div className="tq-float-pill is-orange">REST /api/v1</div>
            <div className="tq-float-pill is-purple">92 MCP Tools</div>
            <div className="tq-float-pill is-dark">Audit Logged</div>
            <div className="tq-mockup-head">
              <span>
                <Activity size={13} />
                Operations · Request &amp; Actor Audit Log (Sample)
              </span>
              <Link to="/audit" className="tq-mockup-link">
                Open the audit log <ArrowUpRight size={13} />
              </Link>
            </div>
            <div className="tq-enrichment-rows">
              {[
                { action: 'contacts — Contact updated', actor: 'Session actor', status: 'Recorded' },
                { action: 'deals — deals.create', actor: 'API key actor', status: 'MCP Tool' },
                { action: 'webhooks — Delivery succeeded', actor: 'deal.updated (HMAC)', status: '200 OK' },
              ].map((ev, idx) => (
                <div
                  className={`tq-enrich-row${activeAuditIdx === idx ? ' is-highlighted' : ''}`}
                  key={ev.action}
                >
                  <div>
                    <strong>{ev.action}</strong>
                    <small>{ev.actor}</small>
                  </div>
                  <span className="tq-enrich-status">{ev.status}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>Built to be connected to. Run with your eyes open.</h3>
          <p>
            Expose every record over JSON REST and MCP with rotatable per-agent API keys, inspect request audit logs,
            monitor health/queue/memory metrics, and export or restore backups.
          </p>
        </div>
      </article>

      {/* Card 3: Follow-ups & Tasks */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-hybrid">
          <div className="tq-gtm-mockup">
            <div className="tq-mockup-head">
              <span>
                <CheckSquare size={13} />
                Tasks · Today, overdue, upcoming &amp; undated (Sample)
              </span>
              <Link to="/tasks" className="tq-mockup-link">
                Open tasks <ArrowUpRight size={13} />
              </Link>
            </div>
            <div className="tq-gtm-checklist">
              {sampleTasks.map((task) => {
                const done = checkedTasks.includes(task.id);
                return (
                  <button
                    key={task.id}
                    type="button"
                    className={`tq-check-row${done ? ' is-done' : ''}`}
                    onClick={(e) => toggleTask(task.id, e.currentTarget)}
                  >
                    <span className="tq-checkbox-box" aria-hidden="true">
                      {done && <Check size={12} />}
                    </span>
                    <span className="tq-check-label">{task.label}</span>
                    <span className="tq-check-tag">{task.tag}</span>
                    <span className="tq-confetti-anchor" aria-hidden="true">
                      <span className="tq-confetti-dot is-orange" />
                      <span className="tq-confetti-dot is-purple" />
                      <span className="tq-confetti-dot is-orange" />
                      <span className="tq-confetti-dot is-purple" />
                      <span className="tq-confetti-dot is-dark" />
                      <span className="tq-confetti-dot is-orange" />
                      <span className="tq-confetti-dot is-purple" />
                      <span className="tq-confetti-dot is-orange" />
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>Nothing slips. Assign it, date it, close it.</h3>
          <p>
            Tasks belong to the workspace so everyone sees what is next—linked to the deal, contact, project, or
            calendar event they belong to.
          </p>
        </div>
      </article>
    </div>
  );
}

const launchSteps = [
  {
    eyebrow: '01 · Deploy the image',
    statement:
      'Dockerfile and Compose files ship with the repository. Run the Go server and compiled web client alongside SQLite or Postgres on hardware you own.',
    title: 'TORQ Core Container',
    detail: 'Single Go binary + React client',
  },
  {
    eyebrow: '02 · Create the owner account',
    statement:
      'Set the owner email and Argon2id-protected password before the first run, then invite your team and issue scoped per-agent API keys.',
    title: 'Owner & RBAC Setup',
    detail: 'Session cookies + scoped MCP keys',
  },
  {
    eyebrow: '03 · Open your workspace',
    statement:
      'Configure your pipeline stages with custom probabilities, connect IMAP/SMTP mailboxes, and automate follow-ups with workflows and HMAC webhooks.',
    title: 'Live CRM Workspace',
    detail: 'Contacts, deals, tasks & audit log',
  },
];

function SelfHostCrosshairShowcase({ reduce }: { reduce: boolean }) {
  const [step, setStep] = useState(0);
  const statementRef = useRef<HTMLParagraphElement>(null);
  const current = launchSteps[step] ?? launchSteps[0]!;

  useEffect(() => {
    if (reduce || !statementRef.current) return;
    const anim = animate(statementRef.current, {
      translateY: [10, 0],
      opacity: [0, 1],
      duration: 420,
      ease: 'outExpo',
    });
    return () => {
      anim.revert();
    };
  }, [step, reduce]);

  return (
    <div className="tq-crosshair-grid" data-reveal>
      <div className="tq-crosshair-left">
        <AsciiServerStackCanvas reduce={reduce} activeTier={step} />
        <div className="tq-crosshair-counter">
          {step + 1}
          <span>/</span>
          {launchSteps.length}
        </div>
      </div>

      <div className="tq-crosshair-divider" aria-hidden="true">
        <span className="tq-crosshair-plus is-top">+</span>
        <span className="tq-crosshair-line" />
        <span className="tq-crosshair-plus is-bottom">+</span>
      </div>

      <div className="tq-crosshair-right">
        <div className="tq-eyebrow-row">
          <span className="tq-accent-square is-purple" aria-hidden="true" />
          <span>{current.eyebrow}</span>
        </div>

        <p ref={statementRef} className="tq-crosshair-statement">
          {current.statement}
        </p>

        <div className="tq-crosshair-bottom">
          <div className="tq-pager-btns">
            <button
              type="button"
              aria-label="Previous step"
              onClick={() =>
                setStep((prev) => (prev - 1 + launchSteps.length) % launchSteps.length)
              }
            >
              <ArrowLeft size={15} />
            </button>
            <button
              type="button"
              aria-label="Next step"
              onClick={() => setStep((prev) => (prev + 1) % launchSteps.length)}
            >
              <ArrowRight size={15} />
            </button>
          </div>

          <div className="tq-crosshair-meta">
            <strong>{current.title}</strong>
            <small>{current.detail}</small>
          </div>
        </div>
      </div>
    </div>
  );
}

const faqs = [
  {
    q: 'Where does my data live?',
    a: 'On the machine you run it on. TORQ stores its records in its own database and serves them from your own deployment, so nothing is sent to a third party unless you configure a webhook that does it.',
  },
  {
    q: 'What does it take to run it?',
    a: 'The project ships a Dockerfile and a Compose file, so the usual path is a single container plus a database. The repository documents the environment variables each piece needs.',
  },
  {
    q: 'Can agents use the same workspace a person does?',
    a: 'Yes. The REST API is JSON in and out, and the MCP endpoint lets an authenticated agent read and write the same records. Per-agent API keys can be rotated and revoked without disturbing the rest.',
  },
  {
    q: 'Can I keep using my existing pipeline stages?',
    a: 'Stages are configurable. Each one has a position, a category and a probability, so weighted totals match how you sell rather than forcing a fixed funnel.',
  },
  {
    q: 'Is there a hosted option?',
    a: 'TORQ is built to run on infrastructure you control. The public site describes self-hosting only, and the repository is the deployment guide.',
  },
];

export function HomePage() {
  const [headerScheme, setHeaderScheme] = useState<Scheme>('muted');
  const [elevated, setElevated] = useState(false);
  const [scrollProgress, setScrollProgress] = useState(0);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [openFaq, setOpenFaq] = useState<number | null>(0);
  const reduce = useMotionPreference();
  const menuRef = useRef<HTMLButtonElement>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const heroSectionRef = useRef<HTMLElement>(null);
  const pointerRafRef = useRef<number>(0);

  useEffect(() => () => {
    if (pointerRafRef.current) window.cancelAnimationFrame(pointerRafRef.current);
  }, []);

  const handleHeroPointerMove = (e: React.PointerEvent<HTMLElement>) => {
    if (reduce || e.pointerType !== 'mouse' || !heroSectionRef.current) return;
    const target = heroSectionRef.current;
    const rect = target.getBoundingClientRect();
    const x = Math.round(e.clientX - rect.left);
    const y = Math.round(e.clientY - rect.top);
    if (pointerRafRef.current) window.cancelAnimationFrame(pointerRafRef.current);
    pointerRafRef.current = window.requestAnimationFrame(() => {
      target.style.setProperty('--hero-mx', `${x}px`);
      target.style.setProperty('--hero-my', `${y}px`);
      target.setAttribute('data-pointer-active', 'true');
    });
  };

  const handleHeroPointerLeave = () => {
    if (pointerRafRef.current) window.cancelAnimationFrame(pointerRafRef.current);
    heroSectionRef.current?.setAttribute('data-pointer-active', 'false');
  };

  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'TORQ — Self-hosted CRM';
    return () => {
      document.title = previousTitle;
    };
  }, []);

  useEffect(() => {
    if (!rootRef.current) return;
    if (reduce) {
      rootRef.current
        .querySelectorAll<HTMLElement>('[data-hero-item], [data-hero-copilot], [data-reveal]')
        .forEach((el) => {
          el.style.opacity = '1';
          el.style.transform = 'none';
        });
      return;
    }

    const heroItems = rootRef.current.querySelectorAll('[data-hero-item]');
    const copilot = rootRef.current.querySelector('[data-hero-copilot]');

    const tl = createTimeline({ defaults: { ease: 'outExpo' } });
    tl.add(heroItems, {
      translateY: [20, 0],
      opacity: [0, 1],
      duration: 620,
      delay: stagger(75),
    });
    if (copilot) {
      tl.add(
        copilot,
        {
          translateY: [18, 0],
          opacity: [0, 1],
          duration: 520,
        },
        '-=260'
      );
    }

    const revealEls = Array.from(rootRef.current.querySelectorAll<HTMLElement>('[data-reveal]'));
    const revealAnims: Array<{ revert: () => void }> = [];
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .map((entry) => entry.target as HTMLElement);
        if (visible.length > 0) {
          revealAnims.push(animate(visible, {
            translateY: [22, 0],
            opacity: [0, 1],
            duration: 580,
            delay: stagger(80),
            ease: 'outExpo',
          }));
          visible.forEach((el) => observer.unobserve(el));
        }
      },
      { threshold: 0.1, rootMargin: '0px 0px -40px 0px' }
    );
    revealEls.forEach((el) => observer.observe(el));

    return () => {
      tl.revert();
      observer.disconnect();
      revealAnims.forEach((a) => a.revert());
    };
  }, [reduce]);

  useEffect(() => {
    const onScroll = () => {
      setElevated(window.scrollY > 12);
      const maxScroll = document.documentElement.scrollHeight - window.innerHeight;
      setScrollProgress(maxScroll > 0 ? Math.min(1, Math.max(0, window.scrollY / maxScroll)) : 0);

      const sections = document.querySelectorAll<HTMLElement>('.torq-home [data-menu-surface]');
      const headerHeight = 72;
      let active: Scheme = 'muted';
      sections.forEach((sec) => {
        const rect = sec.getBoundingClientRect();
        if (rect.top <= headerHeight && rect.bottom > headerHeight) {
          const scheme = sec.getAttribute('data-scheme') as Scheme | null;
          if (scheme) active = scheme;
        }
      });
      setHeaderScheme(active);
    };

    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    if (!mobileOpen) return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === 'Escape') {
        setMobileOpen(false);
        menuRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [mobileOpen]);

  return (
    <div ref={rootRef} className={`torq-home${reduce ? ' is-reduced-motion' : ''}`} id="tq-top">
      <a href="#tq-main" className="tq-skip-link">
        Skip to content
      </a>

      {/* Scroll Progress Indicator */}
      <div className="tq-scroll-progress" aria-hidden="true">
        <span style={{ transform: `scaleX(${reduce ? 0 : scrollProgress})` }} />
      </div>

      {/* Adaptive Sticky Header */}
      <header
        className="tq-header"
        data-scheme={headerScheme}
        data-elevated={elevated ? 'true' : undefined}
      >
        <div className="tq-container tq-header-inner">
          <Link to="/" className="tq-brand-link" aria-label="TORQ home">
            <Brand inverse={headerScheme === 'dark'} />
          </Link>

          <nav className="tq-desktop-nav" aria-label="Primary navigation">
            <a href="#tq-capabilities">Product</a>
            <a href="#tq-architecture">Workspace</a>
            <a href="#tq-gtm">Workflows</a>
            <a href="#tq-self-hosting">Self-hosting</a>
            <a href="#tq-faq">FAQ</a>
          </nav>

          <div className="tq-header-actions">
            <Link to="/mcp-connections" className="tq-stat-pill" aria-label="MCP connections">
              <Bot size={12} />
              <span>MCP · 92 tools</span>
            </Link>
            <Link to="/login" className="tq-login-link">
              Log in
            </Link>
            <SweepButton to="/dashboard" size="small" variant="filled" tone="orange">
              Open workspace
            </SweepButton>
            <button
              ref={menuRef}
              type="button"
              className="tq-menu-toggle"
              aria-label={mobileOpen ? 'Close menu' : 'Open menu'}
              aria-expanded={mobileOpen}
              aria-controls="tq-mobile-nav"
              onClick={() => setMobileOpen((v) => !v)}
            >
              {mobileOpen ? <X size={19} /> : <Menu size={19} />}
            </button>
          </div>
        </div>

        <nav
          id="tq-mobile-nav"
          className={`tq-mobile-nav${mobileOpen ? ' is-open' : ''}`}
          aria-label="Mobile navigation"
          inert={!mobileOpen}
        >
          {[
            ['Product', '#tq-capabilities'],
            ['Workspace', '#tq-architecture'],
            ['Workflows', '#tq-gtm'],
            ['Self-hosting', '#tq-self-hosting'],
            ['FAQ', '#tq-faq'],
          ].map(([label, href]) => (
            <a key={href} href={href} onClick={() => setMobileOpen(false)}>
              <span>{label}</span>
              <ArrowUpRight size={15} />
            </a>
          ))}
          <div className="tq-mobile-cta-row">
            <SweepButton to="/login" variant="outlined" onClick={() => setMobileOpen(false)}>
              Log in
            </SweepButton>
            <SweepButton to="/dashboard" variant="filled" tone="orange" onClick={() => setMobileOpen(false)}>
              Open workspace
            </SweepButton>
          </div>
        </nav>
      </header>

      <main id="tq-main" tabIndex={-1}>
        {/* Section 1: Hero */}
        <section
          ref={heroSectionRef}
          className="tq-section tq-hero-stage"
          data-menu-surface=""
          data-rhythm="hero"
          data-scheme="muted"
          onPointerMove={handleHeroPointerMove}
          onPointerLeave={handleHeroPointerLeave}
        >
          <div className="tq-hero-cursor-field" aria-hidden="true" />
          <div className="tq-container">
            <div className="tq-hero-header">
              <div className="tq-hero-kicker" data-hero-item>
                <span className="tq-orange-dot" aria-hidden="true" />
                <span>SELF-HOSTED CRM · DOCKER COMPOSE · REST &amp; MCP</span>
              </div>
              <h1 data-hero-item>
                Your pipeline, on your own servers.
                {!reduce && <span className="tq-hero-caret" aria-hidden="true" />}
              </h1>
              <p data-hero-item>
                TORQ runs on infrastructure you control. Contacts, companies, deals, tasks, calendar and email in one
                workspace — with a REST API, an MCP endpoint for agents, webhooks and workflows for everything else.
              </p>
              <div className="tq-hero-ctas" data-hero-item>
                <SweepButton to="/dashboard" variant="filled" tone="orange">
                  Open workspace
                </SweepButton>
                <SweepButton href="#tq-capabilities" variant="outlined" tone="purple">
                  See the product
                </SweepButton>
              </div>
            </div>

            <HeroProductShowcase reduce={reduce} />
          </div>
        </section>

        {/* Section 2: What TORQ Manages + Dark Side-Notched Engine Frame */}
        <section
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="light"
          aria-label="What TORQ manages and architecture"
        >
          <div className="tq-container">
            <div className="tq-logo-strip" data-reveal>
              <span className="tq-logo-kicker">WHAT TORQ MANAGES</span>
              <div className="tq-logo-row">
                <span>Contacts.</span>
                <span>Deals.</span>
                <span>Tasks.</span>
                <span>Calendar &amp; Email.</span>
                <span>Workflows.</span>
                <span className="tq-logo-more">Your infrastructure.</span>
              </div>
            </div>

            <DarkEngineSlab reduce={reduce} />
          </div>
        </section>

        {/* Section 3: Architecture Comparison */}
        <section className="tq-section" data-menu-surface="" data-rhythm="section" data-scheme="light">
          <div className="tq-container tq-problem-wrap" data-reveal>
            <div className="tq-eyebrow-row">
              <span className="tq-accent-square is-orange" aria-hidden="true" />
              <span>Why TORQ.</span>
            </div>
            <h2 className="tq-display-md">
              Six parts of one workspace, on the same records—without vendor lock-in
            </h2>

            <div className="tq-problem-grid">
              <div className="tq-problem-row">
                <h3>Your infrastructure</h3>
                <p>
                  TORQ stores its records in its own database (SQLite by default, with a Postgres option) and serves them
                  from your own deployment—nothing leaves unless you configure a webhook.
                </p>
              </div>
              <div className="tq-problem-row">
                <h3>Shared by people &amp; agents</h3>
                <p>
                  Authenticated AI agents read and write the same entities people do via MCP and /api/v1, with
                  rotatable per-agent API keys and every request recorded in the audit log.
                </p>
              </div>
            </div>
          </div>
        </section>

        {/* Section 4: Core Capabilities (3 Crisp 1px-Stroked Chamfer Cards) */}
        <section
          id="tq-capabilities"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="light"
        >
          <div className="tq-container">
            <div data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-purple" aria-hidden="true" />
                <span>Core workspace</span>
              </div>
              <h2 className="tq-display-md">
                Records, pipeline, follow-ups, reporting, automation, and operations
              </h2>
            </div>

            <div className="tq-shoulder-stack">
              <div data-reveal>
                <ChamferShoulderCard accent="orange">
                  <div className="tq-chamfer-split">
                    <div className="tq-chamfer-col-copy">
                      <div className="tq-shoulder-top">
                        <span className="tq-card-pill is-orange">01 · RECORDS &amp; 02 · PIPELINE</span>
                        <h3>Companies, contacts, leads, and weighted stages</h3>
                        <p>
                          Store company domains, industry, and size bands; link contacts with roles and notes; convert
                          leads into a contact, company, and deal in one step; and track multiple configurable
                          pipelines.
                        </p>
                      </div>
                      <footer className="tq-card-footer">
                        <span>RECORDS</span>
                        <span>/</span>
                        <span>PIPELINE</span>
                        <Link to="/deals" className="tq-card-arrow" aria-label="Open pipeline">
                          <ArrowUpRight size={14} />
                        </Link>
                      </footer>
                    </div>
                    <ShoulderCardRecordsPreview reduce={reduce} />
                  </div>
                </ChamferShoulderCard>
              </div>

              <div data-reveal>
                <ChamferShoulderCard accent="purple">
                  <div className="tq-chamfer-split">
                    <div className="tq-chamfer-col-copy">
                      <div className="tq-shoulder-top">
                        <span className="tq-card-pill is-purple">05 · AUTOMATION &amp; 06 · PLATFORM</span>
                        <h3>Workflows, JSON REST API, MCP, and webhooks</h3>
                        <p>
                          Chain manual, scheduled, event, or webhook triggers with action, condition, delay, webhook,
                          and MCP steps. Every run is logged, and failed steps show exactly where they stopped.
                        </p>
                      </div>
                      <footer className="tq-card-footer">
                        <span>AUTOMATION</span>
                        <span>/</span>
                        <span>PLATFORM</span>
                        <Link to="/workflows" className="tq-card-arrow" aria-label="Open workflows">
                          <ArrowUpRight size={14} />
                        </Link>
                      </footer>
                    </div>
                    <ShoulderCardWorkflowPreview reduce={reduce} />
                  </div>
                </ChamferShoulderCard>
              </div>

              <div data-reveal>
                <ChamferShoulderCard accent="orange">
                  <div className="tq-chamfer-split">
                    <div className="tq-chamfer-col-copy">
                      <div className="tq-shoulder-top">
                        <span className="tq-card-pill is-orange">04 · REPORTING &amp; 07 · OPERATIONS</span>
                        <h3>Live server reporting and full operational visibility</h3>
                        <p>
                          Track won revenue by month, pipeline split by stage, and win rate without spreadsheets—plus
                          request audit logs, health/queue/memory metrics, schema inspection, and backup
                          download/restore.
                        </p>
                      </div>
                      <footer className="tq-card-footer">
                        <span>REPORTING</span>
                        <span>/</span>
                        <span>OPERATIONS</span>
                        <Link to="/audit" className="tq-card-arrow" aria-label="Open audit log">
                          <ArrowUpRight size={14} />
                        </Link>
                      </footer>
                    </div>
                    <ShoulderCardOpsPreview reduce={reduce} />
                  </div>
                </ChamferShoulderCard>
              </div>
            </div>
          </div>
        </section>

        {/* Section 5: Seven-Part Architecture Interactive Showcase */}
        <section
          id="tq-architecture"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="muted"
        >
          <div className="tq-container" data-reveal>
            <ArchitectureShowcase reduce={reduce} />
          </div>
        </section>

        {/* Section 6: Interactive Product Previews (Pipeline, Audit, Tasks) */}
        <section
          id="tq-gtm"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="light"
        >
          <div className="tq-container">
            <div data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-orange" aria-hidden="true" />
                <span>Inside the workspace</span>
              </div>
              <h2 className="tq-display-md">Pipeline, tasks, reporting, and platform controls in one place</h2>
            </div>
            <GtmExperienceSection reduce={reduce} />
          </div>
        </section>

        {/* Section 7: Self-Hosting Stack (3 Chamfered Nodes) */}
        <section
          id="tq-self-hosting"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="flush"
          data-scheme="muted"
        >
          <div className="tq-container tq-cases-pad">
            <div data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-purple" aria-hidden="true" />
                <span>Self-hosting</span>
              </div>
              <h2 className="tq-display-md">Deploy it on your own infrastructure</h2>
            </div>

            <div className="tq-cases-grid">
              {[
                {
                  brand: '01 · TORQ CORE',
                  accent: 'orange',
                  title: 'Go binary & web client',
                  copy: 'The compiled Go server and React workspace client ship together in a single container image with Dockerfile and Compose config.',
                  to: '/system',
                  cta: 'System & Health',
                },
                {
                  brand: '02 · DATABASE',
                  accent: 'purple',
                  title: 'SQLite or Postgres',
                  copy: 'Embedded SQLite with WAL and FTS5 by default, with a Postgres deployment configuration included in the repository.',
                  to: '/admin',
                  cta: 'Administration',
                },
                {
                  brand: '03 · REVERSE PROXY',
                  accent: 'orange',
                  title: 'Optional TLS termination',
                  copy: 'Run behind Nginx or your existing ingress for TLS termination, then create your owner account and start your first pipeline.',
                  to: '/login',
                  cta: 'Sign in to workspace',
                },
              ].map((item) => (
                <div data-reveal key={item.title}>
                  <ChamferShoulderCard>
                    <div className="tq-case-body">
                      <span className={`tq-case-brand is-${item.accent}`}>{item.brand}</span>
                      <h3>{item.title}</h3>
                      <p>{item.copy}</p>
                    </div>
                    <footer className="tq-card-footer">
                      <Link to={item.to} className="tq-case-link">
                        <span>{item.cta}</span>
                        <ArrowUpRight size={14} />
                      </Link>
                    </footer>
                  </ChamferShoulderCard>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* Section 8: ASCII Halftone Hourglass + Crosshair Split Self-Host Showcase */}
        <section className="tq-section tq-crosshair-section" data-menu-surface="" data-rhythm="spacious" data-scheme="light">
          <div className="tq-container">
            <SelfHostCrosshairShowcase reduce={reduce} />
          </div>
        </section>

        {/* Section 9: Final Dark Band — Halftone Torus Backdrop + CTA + FAQ */}
        <section
          id="tq-faq"
          className="tq-section tq-dark-band"
          data-menu-surface=""
          data-rhythm="spacious"
          data-scheme="dark"
        >
          <AsciiTorusBgCanvas reduce={reduce} />
          <div className="tq-container tq-dark-band-inner">
            <div className="tq-dark-cta" data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-purple" aria-hidden="true" />
                <span>Any Questions?</span>
              </div>
              <h2 className="tq-display-lg">
                <span className="tq-serif">Stop fighting lock-in.</span>
                <br />
                Start building, with TORQ
              </h2>
              <div className="tq-hero-ctas">
                <SweepButton to="/dashboard" variant="filled" tone="orange">
                  Open workspace
                </SweepButton>
                <SweepButton to="/login" variant="outlined" tone="purple">
                  Already deployed? Log in
                </SweepButton>
              </div>
            </div>

            <div className="tq-faq-list" data-reveal>
              {faqs.map((item, idx) => {
                const open = openFaq === idx;
                return (
                  <article className="tq-faq-item" key={item.q} data-open={open ? 'true' : undefined}>
                    <h3>
                      <button
                        type="button"
                        aria-expanded={open}
                        aria-controls={`tq-faq-ans-${idx}`}
                        onClick={() => setOpenFaq(open ? null : idx)}
                      >
                        <span className="tq-faq-q-left">
                          <span className="tq-faq-bullet" aria-hidden="true" />
                          <span>{item.q}</span>
                        </span>
                        <span className="tq-faq-plus-box" aria-hidden="true">
                          <Plus size={15} />
                        </span>
                      </button>
                    </h3>
                    <div
                      id={`tq-faq-ans-${idx}`}
                      className="tq-faq-panel"
                      data-open={open ? 'true' : undefined}
                      inert={!open}
                    >
                      <div>
                        <p>{item.a}</p>
                      </div>
                    </div>
                  </article>
                );
              })}
            </div>
          </div>
        </section>
      </main>

      {/* Dark Footer */}
      <footer className="tq-footer" data-menu-surface="" data-scheme="dark">
        <div className="tq-container">
          <div className="tq-footer-grid">
            <div className="tq-footer-brand">
              <Link to="/" aria-label="TORQ home">
                <Brand inverse />
              </Link>
              <p>Contacts, deals and tasks for sales teams who run their own tools.</p>
            </div>

            <div>
              <h4>Product</h4>
              <ul>
                <li><a href="#tq-capabilities">Overview</a></li>
                <li><a href="#tq-gtm">Pipeline</a></li>
                <li><a href="#tq-architecture">Workspace</a></li>
                <li><a href="#tq-self-hosting">Self-hosting</a></li>
              </ul>
            </div>

            <div>
              <h4>Platform</h4>
              <ul>
                <li><Link to="/mcp-connections">MCP connections</Link></li>
                <li><Link to="/agent-console">Agent console</Link></li>
                <li><Link to="/webhooks">Webhooks</Link></li>
                <li><Link to="/workflows">Workflows</Link></li>
              </ul>
            </div>

            <div>
              <h4>Workspace</h4>
              <ul>
                <li><Link to="/dashboard">Dashboard</Link></li>
                <li><Link to="/contacts">Contacts</Link></li>
                <li><Link to="/deals">Deals</Link></li>
                <li><Link to="/tasks">Tasks</Link></li>
                <li>
                  <a href="#tq-top">
                    <Home size={12} /> Back to top
                  </a>
                </li>
              </ul>
            </div>
          </div>

          <div className="tq-footer-bottom">
            <span>&copy; {year} TORQ</span>
            <span>Self-hosted CRM</span>
            <span className="tq-footer-links">
              <Link to="/audit">Audit Log</Link>
              <GitBranch size={13} aria-hidden="true" />
            </span>
          </div>
        </div>
      </footer>
    </div>
  );
}
