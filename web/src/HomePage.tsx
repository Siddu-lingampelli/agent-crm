import {
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { Link } from 'react-router-dom';
import { animate, createTimeline, stagger, svg } from 'animejs';
import {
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
  Search,
  Server,
  ShieldCheck,
  Sparkles,
  Star,
  Terminal,
  Users,
  Webhook,
  Workflow,
  X,
} from 'lucide-react';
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
      <span>
        torq<span>.</span>
      </span>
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

function ChamferShoulderCard({
  children,
  dark = false,
  className = '',
}: {
  children: ReactNode;
  dark?: boolean;
  className?: string;
}) {
  return (
    <div className={`tq-chamfer-card${dark ? ' is-dark' : ''} ${className}`}>
      <div className="tq-chamfer-shoulder-tab" aria-hidden="true" />
      <div className="tq-chamfer-inner">{children}</div>
    </div>
  );
}

function SideNotchFrame({
  children,
  dark = true,
  className = '',
}: {
  children: ReactNode;
  dark?: boolean;
  className?: string;
}) {
  return (
    <div className={`tq-notch-frame${dark ? ' is-dark' : ''} ${className}`}>
      <div className="tq-notch-inner">{children}</div>
    </div>
  );
}

type HeroRecord = {
  id: string;
  company: string;
  mark: string;
  color: string;
  domain: string;
  owner: string;
  stage: string;
  icp: boolean;
  value: string;
};

const heroCompanies: HeroRecord[] = [
  { id: '1', company: 'Anthropic', mark: 'A', color: '#1c1c1c', domain: 'anthropic.com', owner: 'Alex Morgan', stage: 'Proposal', icp: true, value: '$24,000' },
  { id: '2', company: 'Figma', mark: 'F', color: '#FF5A1F', domain: 'figma.com', owner: 'Jamie Chen', stage: 'Discovery', icp: true, value: '$18,500' },
  { id: '3', company: 'Stripe', mark: 'S', color: '#4a38f5', domain: 'stripe.com', owner: 'Sam Rivera', stage: 'Negotiation', icp: true, value: '$42,000' },
  { id: '4', company: 'Notion', mark: 'N', color: '#2a2a2a', domain: 'notion.so', owner: 'Taylor Ellis', stage: 'Qualified', icp: false, value: '$12,000' },
  { id: '5', company: 'Linear', mark: 'L', color: '#4a38f5', domain: 'linear.app', owner: 'Alex Morgan', stage: 'Proposal', icp: true, value: '$15,200' },
  { id: '6', company: 'Vercel', mark: 'V', color: '#1c1c1c', domain: 'vercel.com', owner: 'Jamie Chen', stage: 'Closed Won', icp: true, value: '$36,000' },
];

const promptIdeas = [
  'Add an ICP score column & alert MCP agent on >$20k deals',
  'Create a webhook trigger when a deal moves to Proposal',
  'Summarize last 3 email threads for Studio North',
];

function HeroProductShowcase({ reduce }: { reduce: boolean }) {
  const [activeNav, setActiveNav] = useState<'Companies' | 'Opportunities' | 'Workflows'>('Companies');
  const [icpOnly, setIcpOnly] = useState(false);
  const [overlayTab, setOverlayTab] = useState<'ai' | 'editor'>('ai');
  const [promptIndex, setPromptIndex] = useState(0);
  const [pulseSeed, setPulseSeed] = useState(0);
  const wfRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setPromptIndex((prev) => (prev + 1) % promptIdeas.length);
    }, 3600);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (activeNav !== 'Workflows' || reduce || !wfRef.current) return;
    const nodes = wfRef.current.querySelectorAll('.tq-wf-node');
    const paths = wfRef.current.querySelectorAll('.tq-wf-draw-path');
    animate(nodes, {
      translateY: [12, 0],
      opacity: [0, 1],
      duration: 420,
      delay: stagger(110),
      ease: 'outExpo',
    });
    if (paths.length > 0) {
      animate(svg.createDrawable(paths), {
        draw: ['0 0', '0 1'],
        duration: 550,
        delay: stagger(160, { start: 120 }),
        ease: 'outQuad',
      });
    }
  }, [activeNav, pulseSeed, reduce]);

  const visibleRows = icpOnly ? heroCompanies.filter((r) => r.icp) : heroCompanies;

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
            <span>torq.internal / workspace / {activeNav.toLowerCase()}</span>
          </div>
          <div className="tq-chrome-actions">
            <span className="tq-chrome-pill">SINGLE BINARY</span>
          </div>
        </div>

        <div className="tq-app-body">
          <aside className="tq-app-sidebar" aria-label="Preview workspace navigation">
            <div className="tq-sidebar-ws">
              <span className="tq-ws-avatar">T</span>
              <div>
                <strong>TORQ Studio</strong>
                <small>Self-hosted</small>
              </div>
              <ChevronDown size={13} aria-hidden="true" />
            </div>

            <div className="tq-sidebar-group">
              <span className="tq-sidebar-label">FAVORITES</span>
              <button type="button" className="tq-sidebar-item" onClick={() => setActiveNav('Opportunities')}>
                <LayoutDashboard size={14} />
                <span>Sales Dashboard</span>
              </button>
            </div>

            <div className="tq-sidebar-group">
              <span className="tq-sidebar-label">WORKSPACE</span>
              <button
                type="button"
                className={`tq-sidebar-item${activeNav === 'Companies' ? ' is-active' : ''}`}
                onClick={() => setActiveNav('Companies')}
              >
                <Building2 size={14} />
                <span>Companies</span>
              </button>
              <button
                type="button"
                className={`tq-sidebar-item${activeNav === 'Opportunities' ? ' is-active' : ''}`}
                onClick={() => setActiveNav('Opportunities')}
              >
                <Layers size={14} />
                <span>Opportunities</span>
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
              <Link to="/agent-console" className="tq-sidebar-item">
                <Bot size={14} />
                <span>Agent Console</span>
              </Link>
              <Link to="/contacts" className="tq-sidebar-item">
                <Users size={14} />
                <span>People</span>
              </Link>
            </div>
          </aside>

          <div className="tq-app-main">
            <div className="tq-app-toolbar">
              <div className="tq-toolbar-left">
                <span className="tq-toolbar-title">
                  {activeNav === 'Companies'
                    ? 'All Companies'
                    : activeNav === 'Opportunities'
                      ? 'Active Pipeline'
                      : 'Agent Workflows'}
                </span>
                <span className="tq-toolbar-count">{visibleRows.length}</span>
              </div>
              <div className="tq-toolbar-right">
                <button
                  type="button"
                  className={`tq-filter-chip${icpOnly ? ' is-selected' : ''}`}
                  onClick={() => setIcpOnly((v) => !v)}
                >
                  <Filter size={12} />
                  <span>{icpOnly ? 'ICP: True ×' : 'Filter ICP'}</span>
                </button>
                <Link to="/dashboard" className="tq-new-record-btn">
                  <Plus size={12} />
                  <span>New Record</span>
                </Link>
              </div>
            </div>

            {activeNav === 'Workflows' ? (
              <div className="tq-hero-workflow-mini" ref={wfRef} key={pulseSeed}>
                <div className="tq-wf-node">
                  <span className="tq-wf-tag is-orange">TRIGGER</span>
                  <strong>Deal Stage → Proposal</strong>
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
                  <span className="tq-wf-tag is-purple">MCP AGENT</span>
                  <strong>Enrich &amp; Draft Follow-up</strong>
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
                  <span className="tq-wf-tag is-dark">AUDIT LOG</span>
                  <strong>Signed Webhook 200 OK</strong>
                </div>
              </div>
            ) : (
              <div className="tq-table-wrap">
                <table className="tq-hero-table">
                  <thead>
                    <tr className="tq-anim-table-head">
                      <th>Company</th>
                      <th>Domain</th>
                      <th>Owner</th>
                      <th>{activeNav === 'Opportunities' ? 'Value' : 'Stage'}</th>
                      <th>ICP</th>
                    </tr>
                  </thead>
                  <tbody>
                    {visibleRows.map((row, index) => (
                      <tr
                        key={row.id + (icpOnly ? '-icp' : '')}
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
                        <td className="tq-mono-muted">{row.domain}</td>
                        <td>{row.owner}</td>
                        <td>
                          <span className="tq-stage-pill">
                            {activeNav === 'Opportunities' ? row.value : row.stage}
                          </span>
                        </td>
                        <td>
                          <span className={`tq-icp-pill${row.icp ? ' is-true' : ''}`}>
                            {row.icp ? 'True' : 'Eval'}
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

      {/* Overlapping Floating Copilot / Editor */}
      <div className="tq-floating-copilot" data-hero-copilot>
        <div className="tq-copilot-bar">
          <div className="tq-copilot-tabs" role="tablist" aria-label="AI or Code editor view">
            <button
              type="button"
              role="tab"
              aria-selected={overlayTab === 'ai'}
              onClick={() => setOverlayTab('ai')}
            >
              <Sparkles size={12} />
              <span>AI Chat</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={overlayTab === 'editor'}
              onClick={() => setOverlayTab('editor')}
            >
              <Code2 size={12} />
              <span>Editor</span>
            </button>
          </div>
          <div className="tq-copilot-meta">
            <span className="tq-diff-plus">+ 1795</span>
            <span className="tq-diff-minus">- 112</span>
            <span className="tq-repo-path">~/torq/agent-app</span>
          </div>
        </div>

        {overlayTab === 'ai' ? (
          <div className="tq-copilot-body">
            <div className="tq-copilot-prompt">
              <span className="tq-anim-object-icon">
                <Bot size={13} />
              </span>
              <span key={promptIndex} className="tq-anim-prompt-swap">
                {promptIdeas[promptIndex]}
              </span>
              <span className="tq-caret" aria-hidden="true" />
            </div>
            <div className="tq-copilot-reply">
              <span className="tq-thinking-dots" aria-hidden="true">
                <span />
                <span />
                <span />
              </span>
              <code>mcp.deals.watch(&quot;Proposal&quot;) → active · audit #9041</code>
            </div>
          </div>
        ) : (
          <pre className="tq-copilot-code">
            <code>{`export const onProposal = defineWebhook({
  event: "deal.stage_changed",
  when: (d) => d.stage === "proposal",
  run: (ctx) => ctx.mcp.notify("ops-agent"),
});`}</code>
          </pre>
        )}
      </div>
    </div>
  );
}

const architectureSteps = [
  {
    num: '01',
    title: 'Begin with production-grade building blocks',
    copy: 'Contacts, companies, deals, tasks, projects, IMAP/SMTP, and CalDAV ship inside one self-hosted binary.',
    diagram: [
      { label: 'CORE ENTITIES', accent: 'orange', items: ['Companies', 'Contacts', 'Opportunities', 'Projects'] },
      { label: 'PERSISTENCE', accent: 'purple', items: ['Embedded SQLite', 'FTS5 Full-Text', 'Zero Runtime Deps'] },
      { label: 'COMMS SYNC', accent: 'orange', items: ['IMAP / SMTP', 'CalDAV Events', 'Timeline Match'] },
    ],
  },
  {
    num: '02',
    title: 'Continue iteration without friction',
    copy: 'Extend schemas, trigger signed webhooks, and wire AI copilots with typed REST & MCP tool endpoints.',
    diagram: [
      { label: 'MCP TOOLS', accent: 'purple', items: ['upsert_contact', 'advance_stage', 'log_activity'] },
      { label: 'WORKFLOWS', accent: 'orange', items: ['Stage Triggers', 'Delayed Steps', 'HTTP Actions'] },
      { label: 'DEVELOPER SDK', accent: 'purple', items: ['REST API v1', 'Scoped API Keys', 'Typed Payloads'] },
    ],
  },
  {
    num: '03',
    title: 'Stay in control with self-hosted software',
    copy: 'Every human edit and AI agent mutation is captured in an immutable audit log on your own infrastructure.',
    diagram: [
      { label: 'SECURITY', accent: 'orange', items: ['Role Permissions', 'Field Controls', 'Session Auth'] },
      { label: 'AUDIT TRAIL', accent: 'purple', items: ['Actor Context', 'Before / After', 'Webhook Receipts'] },
      { label: 'DEPLOYMENT', accent: 'orange', items: ['Single Binary', 'Docker / K8s', 'Own Your Data'] },
    ],
  },
];

function ArchitectureShowcase({ reduce }: { reduce: boolean }) {
  const [step, setStep] = useState(0);
  const colsRef = useRef<HTMLDivElement>(null);
  const current = architectureSteps[step];

  useEffect(() => {
    if (reduce || !colsRef.current) return;
    const cols = colsRef.current.querySelectorAll('.tq-arch-col');
    animate(cols, {
      translateY: [14, 0],
      opacity: [0, 1],
      duration: 420,
      delay: stagger(75),
      ease: 'outExpo',
    });
  }, [step, reduce]);

  return (
    <div className="tq-arch-layout">
      <SideNotchFrame dark className="tq-arch-canvas">
        <div className="tq-arch-canvas-head">
          <span className="tq-mono-tag">SYSTEM TOPOLOGY · STEP {current.num}</span>
          <span className="tq-live-badge">
            <span className="tq-live-dot" />
            TORQ ENGINE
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
      </SideNotchFrame>

      <div className="tq-arch-steps" role="tablist" aria-label="Architecture steps">
        {architectureSteps.map((item, idx) => (
          <button
            key={item.num}
            type="button"
            role="tab"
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

const initialKanban = [
  {
    stage: 'Identified',
    count: 2,
    dot: '#4a38f5',
    cards: [
      { company: 'GitHub', mark: 'GH', amount: '$6,562', owner: 'Chris W.', code: 'OPP-1' },
      { company: 'Figma', mark: 'FG', amount: '$12,400', owner: 'Dylan F.', code: 'OPP-2' },
    ],
  },
  {
    stage: 'Proposal',
    count: 2,
    dot: '#FF5A1F',
    cards: [
      { company: 'Airbnb', mark: 'AB', amount: '$18,900', owner: 'Brian C.', code: 'OPP-8' },
      { company: 'Notion', mark: 'NT', amount: '$9,650', owner: 'Ivan Z.', code: 'OPP-9' },
    ],
  },
  {
    stage: 'Negotiation',
    count: 1,
    dot: '#1c1c1c',
    cards: [{ company: 'Stripe', mark: 'ST', amount: '$34,000', owner: 'Patrick C.', code: 'OPP-12' }],
  },
];

const gtmTasks = [
  { id: 't1', label: 'Send Studio North SLA & architecture brief', tag: 'Today' },
  { id: 't2', label: 'Approve MCP agent scope for Inbound Sync', tag: 'Workflow' },
  { id: 't3', label: 'Verify CalDAV team availability link', tag: 'Calendar' },
];

function GtmExperienceSection({ reduce }: { reduce: boolean }) {
  const [checkedTasks, setCheckedTasks] = useState<string[]>(['t3']);

  const toggleTask = (id: string, buttonEl: HTMLButtonElement) => {
    const willCheck = !checkedTasks.includes(id);
    setCheckedTasks((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
    if (willCheck && !reduce) {
      const particles = buttonEl.querySelectorAll('.tq-confetti-dot');
      animate(particles, {
        translateX: (_el, i) => [0, Math.cos(((i ?? 0) / particles.length) * Math.PI * 2) * 26],
        translateY: (_el, i) => [0, Math.sin(((i ?? 0) / particles.length) * Math.PI * 2) * 20],
        scale: [0.5, 1.15, 0],
        opacity: [1, 1, 0],
        duration: 580,
        ease: 'outExpo',
      });
    }
  };

  return (
    <div className="tq-gtm-stack">
      {/* Card 1: Kanban */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-purple">
          <div className="tq-gtm-mockup">
            <div className="tq-mockup-head">
              <span>
                <LayoutDashboard size={13} />
                All opportunities <strong>5</strong>
              </span>
              <Link to="/deals" className="tq-mockup-link">
                Open pipeline <ArrowUpRight size={13} />
              </Link>
            </div>
            <div className="tq-kanban-grid">
              {initialKanban.map((lane) => (
                <div className="tq-kanban-lane" key={lane.stage}>
                  <div className="tq-lane-head">
                    <span className="tq-lane-dot" style={{ backgroundColor: lane.dot }} />
                    <span>{lane.stage}</span>
                    <small>{lane.count}</small>
                  </div>
                  {lane.cards.map((card) => (
                    <div className="tq-kanban-card" key={card.code}>
                      <div className="tq-kc-top">
                        <span className="tq-kc-mark">{card.mark}</span>
                        <span>{card.company}</span>
                        <MoreHorizontal size={12} />
                      </div>
                      <strong>{card.amount}</strong>
                      <div className="tq-kc-foot">
                        <span>{card.owner}</span>
                        <code>{card.code}</code>
                      </div>
                    </div>
                  ))}
                </div>
              ))}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>Familiar, modern interface</h3>
          <p>
            Fast keyboard navigation, clean Kanban stages, and zero clutter so sales reps actually enjoy updating
            opportunities.
          </p>
        </div>
      </article>

      {/* Card 2: Live Data & AI */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-orange">
          <div className="tq-gtm-mockup tq-mockup-enrichment">
            <div className="tq-float-pill is-orange">AI Enriched</div>
            <div className="tq-float-pill is-purple">MCP Synced</div>
            <div className="tq-float-pill is-dark">Audit #4812</div>
            <div className="tq-mockup-head">
              <span>
                <Search size={13} />
                Live Contact &amp; Deal Context
              </span>
              <Link to="/contacts" className="tq-mockup-link">
                Open contacts <ArrowUpRight size={13} />
              </Link>
            </div>
            <div className="tq-enrichment-rows">
              {[
                { name: 'Alex Morgan', role: 'Founder · Studio North', status: 'IMAP Thread Matched' },
                { name: 'Jamie Chen', role: 'VP Design · Form Studio', status: 'CalDAV Meeting Booked' },
                { name: 'Sam Rivera', role: 'Ops · Arbor & Co.', status: 'Webhook Enriched' },
              ].map((person) => (
                <div className="tq-enrich-row" key={person.name}>
                  <div>
                    <strong>{person.name}</strong>
                    <small>{person.role}</small>
                  </div>
                  <span className="tq-enrich-status">{person.status}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>Live data and AI built in</h3>
          <p>
            Sync emails and calendars automatically, match contacts via FTS5, and let AI agents enrich records with
            full attribution.
          </p>
        </div>
      </article>

      {/* Card 3: Fast Path to Action */}
      <article className="tq-gtm-card" data-reveal>
        <div className="tq-gtm-visual tq-grad-hybrid">
          <div className="tq-gtm-mockup">
            <div className="tq-mockup-head">
              <span>
                <CheckSquare size={13} />
                Next Steps &amp; Automated Handoffs
              </span>
              <Link to="/workflows" className="tq-mockup-link">
                Open workflows <ArrowUpRight size={13} />
              </Link>
            </div>
            <div className="tq-gtm-checklist">
              {gtmTasks.map((task) => {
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
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>
        <div className="tq-gtm-copy">
          <h3>Fast path to action</h3>
          <p>
            Turn every stage transition into an instant follow-up task, webhook call, or agent workflow with zero
            manual data entry.
          </p>
        </div>
      </article>
    </div>
  );
}

const quotes = [
  {
    quote:
      'The flexibility is what made the difference. Our deal stages and agent automations evolve weekly—with TORQ we adapt them in minutes instead of waiting on a vendor.',
    author: 'Olivier Reinaud',
    role: 'Co-founder · NetZero Ops',
  },
  {
    quote:
      'Running a single self-hosted binary with SQLite and native MCP tools meant our engineering team wired Claude and internal webhooks on day one.',
    author: 'Maya Lin',
    role: 'Head of Revenue Systems · Northline',
  },
  {
    quote:
      'Every contact timeline, email thread, and agent mutation is auditable in one place. We replaced three fragile spreadsheets and a legacy SaaS CRM.',
    author: 'Daniel Park',
    role: 'VP Operations · Studio North',
  },
];

function TestimonialCarousel({ reduce }: { reduce: boolean }) {
  const [index, setIndex] = useState(0);
  const quoteRef = useRef<HTMLDivElement>(null);
  const current = quotes[index];

  useEffect(() => {
    if (reduce || !quoteRef.current) return;
    animate(quoteRef.current, {
      translateY: [10, 0],
      opacity: [0, 1],
      duration: 420,
      ease: 'outExpo',
    });
  }, [index, reduce]);

  return (
    <div className="tq-testimonial-wrap" data-reveal>
      <div className="tq-testimonial-controls">
        <span className="tq-mono-counter">
          {index + 1} <span>/</span> {quotes.length}
        </span>
        <div className="tq-pager-btns">
          <button
            type="button"
            aria-label="Previous testimonial"
            onClick={() => setIndex((prev) => (prev - 1 + quotes.length) % quotes.length)}
          >
            <ArrowLeft size={15} />
          </button>
          <button
            type="button"
            aria-label="Next testimonial"
            onClick={() => setIndex((prev) => (prev + 1) % quotes.length)}
          >
            <ArrowRight size={15} />
          </button>
        </div>
      </div>

      <div className="tq-quote-card" ref={quoteRef}>
        <blockquote>{current.quote}</blockquote>
        <div className="tq-quote-author">
          <span className="tq-author-avatar">
            {current.author
              .split(' ')
              .map((p) => p[0])
              .join('')}
          </span>
          <div>
            <strong>{current.author}</strong>
            <small>{current.role}</small>
          </div>
        </div>
      </div>
    </div>
  );
}

const faqs = [
  {
    q: 'Which records does TORQ support?',
    a: 'Companies, contacts, leads, opportunities (deals), tasks, projects, emails, and calendar events—all linked in one unified timeline.',
  },
  {
    q: 'Is TORQ completely self-hosted?',
    a: 'Yes. TORQ ships as a single self-hosted binary with embedded SQLite + FTS5 search, keeping every customer record and audit log inside your own infrastructure.',
  },
  {
    q: 'Does TORQ work with AI agents and MCP?',
    a: 'Yes. Configure scoped API keys and connect MCP-compatible assistants or internal agents to read and update CRM records with full audit attribution.',
  },
  {
    q: 'Can I customize pipelines, webhooks, and workflows?',
    a: 'Yes. Define custom deal stages with weighted probabilities, configure signed outbound webhooks, and build automated multi-step workflows inside the workspace.',
  },
  {
    q: 'How do I access my workspace?',
    a: 'Click Open workspace or Log in to sign in with your instance credentials, or register an account if signup is enabled.',
  },
];

export function HomePage() {
  const [headerScheme, setHeaderScheme] = useState<Scheme>('muted');
  const [elevated, setElevated] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [openFaq, setOpenFaq] = useState<number | null>(0);
  const reduce = useMotionPreference();
  const menuRef = useRef<HTMLButtonElement>(null);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'TORQ — Self-hosted AI & Agent CRM';
    return () => {
      document.title = previousTitle;
    };
  }, []);

  // Hero entrance choreography + scroll reveals using Anime.js v5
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
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .map((entry) => entry.target as HTMLElement);
        if (visible.length > 0) {
          animate(visible, {
            translateY: [22, 0],
            opacity: [0, 1],
            duration: 580,
            delay: stagger(80),
            ease: 'outExpo',
          });
          visible.forEach((el) => observer.unobserve(el));
        }
      },
      { threshold: 0.12, rootMargin: '0px 0px -40px 0px' }
    );
    revealEls.forEach((el) => observer.observe(el));

    return () => {
      tl.revert();
      observer.disconnect();
    };
  }, [reduce]);

  // Adaptive header scheme tracking scroll
  useEffect(() => {
    const onScroll = () => {
      setElevated(window.scrollY > 12);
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
            <a href="#tq-value">Product</a>
            <a href="#tq-architecture">Architecture</a>
            <a href="#tq-gtm">GTM</a>
            <a href="#tq-cases">Customers</a>
            <a href="#tq-faq">FAQ</a>
          </nav>

          <div className="tq-header-actions">
            <Link to="/agent-console" className="tq-stat-pill" aria-label="Agent Console and MCP">
              <Star size={12} />
              <span>MCP v1</span>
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
            ['Product', '#tq-value'],
            ['Architecture', '#tq-architecture'],
            ['GTM Experience', '#tq-gtm'],
            ['Use Cases', '#tq-cases'],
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
        <section className="tq-section" data-menu-surface="" data-rhythm="hero" data-scheme="muted">
          <div className="tq-container">
            <div className="tq-hero-header">
              <div className="tq-hero-kicker" data-hero-item>
                <span className="tq-orange-dot" aria-hidden="true" />
                <span>SELF-HOSTED · SINGLE BINARY · MCP READY</span>
              </div>
              <h1 data-hero-item>
                Build your Self-Hosted CRM at <span>AI Speed</span>
              </h1>
              <p data-hero-item>
                TORQ gives engineering and revenue teams a single-binary CRM with live AI-agent tools, custom
                workflows, and complete infrastructure ownership.
              </p>
              <div className="tq-hero-ctas" data-hero-item>
                <SweepButton to="/dashboard" variant="filled" tone="orange">
                  Open workspace
                </SweepButton>
                <SweepButton href="#tq-gtm" variant="outlined" tone="purple">
                  Explore live demo
                </SweepButton>
              </div>
            </div>

            <HeroProductShowcase reduce={reduce} />
          </div>
        </section>

        {/* Section 2: Standards Bar + Dark Notched Core Frame */}
        <section
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="light"
          aria-label="Core capabilities and runtime stack"
        >
          <div className="tq-container">
            <div className="tq-logo-strip" data-reveal>
              <span className="tq-logo-kicker">BUILT ON OPEN STANDARDS</span>
              <div className="tq-logo-row">
                <span>SQLite + FTS5</span>
                <span>MCP Protocol</span>
                <span>IMAP / SMTP</span>
                <span>CalDAV</span>
                <span>Webhooks</span>
                <span>REST API</span>
                <span className="tq-logo-more">+ single binary</span>
              </div>
            </div>

            <div data-reveal>
              <SideNotchFrame dark className="tq-featured-dark-slab">
                <div className="tq-slab-grid">
                  <div className="tq-slab-left">
                    <span className="tq-mono-tag">TORQ CORE ENGINE</span>
                    <h2>One binary. Zero runtime dependencies. Instant full-text CRM search.</h2>
                    <p>
                      Run contacts, deals, projects, inbox sync, and AI-agent automations on your own server without
                      third-party SaaS lock-in.
                    </p>
                  </div>
                  <div className="tq-slab-metrics">
                    <div>
                      <code className="is-orange">&lt; 2ms</code>
                      <span>FTS5 entity lookup across all records</span>
                    </div>
                    <div>
                      <code className="is-purple">100%</code>
                      <span>Audited human &amp; MCP agent mutations</span>
                    </div>
                    <div>
                      <code className="is-white">0</code>
                      <span>External databases or brokers required</span>
                    </div>
                  </div>
                </div>
              </SideNotchFrame>
            </div>
          </div>
        </section>

        {/* Section 3: The Problem */}
        <section className="tq-section" data-menu-surface="" data-rhythm="section" data-scheme="light">
          <div className="tq-container tq-problem-wrap" data-reveal>
            <div className="tq-eyebrow-row">
              <span className="tq-accent-square is-orange" aria-hidden="true" />
              <span>The Problem.</span>
            </div>
            <h2 className="tq-display-md">
              A custom CRM gives your org an edge, but building one comes with tradeoffs
            </h2>

            <div className="tq-problem-grid">
              <div className="tq-problem-row">
                <h3>The Giant Monolith</h3>
                <p>
                  Legacy SaaS CRMs lock your customer data behind per-seat tiers, slow rate limits, rigid schemas, and
                  black-box automation rules.
                </p>
              </div>
              <div className="tq-problem-row">
                <h3>The In-house Burden</h3>
                <p>
                  Rolling your own starts fast, then stalls on auth, IMAP sync, audit logging, permissions, and brittle
                  agent glue code.
                </p>
              </div>
            </div>
          </div>
        </section>

        {/* Section 4: Value Prop + 3 Chamfered Shoulder Cards */}
        <section
          id="tq-value"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="section"
          data-scheme="light"
        >
          <div className="tq-container">
            <div data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-purple" aria-hidden="true" />
                <span>Stop settling for trade-offs.</span>
              </div>
              <h2 className="tq-display-md">
                Assemble, iterate and adapt a robust CRM, that&apos;s quick to flex
              </h2>
            </div>

            <div className="tq-shoulder-stack">
              <div data-reveal>
                <ChamferShoulderCard>
                  <div className="tq-shoulder-top">
                    <span className="tq-card-pill is-orange">CORE RECORDS</span>
                    <h3>Production grade quality</h3>
                    <p>
                      Contacts, companies, deals, tasks, projects, and email sync ship ready with permissions, auth, and
                      audit logging baked in.
                    </p>
                  </div>
                  <div className="tq-shoulder-preview">
                    <div className="tq-mini-record-row">
                      <Database size={14} className="is-orange" />
                      <span>Company → 14 Contacts · 4 Deals · 2 Projects</span>
                      <code>FTS5</code>
                    </div>
                    <div className="tq-mini-record-row">
                      <ShieldCheck size={14} className="is-purple" />
                      <span>Role-scoped permissions &amp; immutable audit trail</span>
                      <code>LIVE</code>
                    </div>
                  </div>
                  <footer className="tq-card-footer">
                    <span>CORE</span>
                    <span>/</span>
                    <span>MODULAR MONOLITH</span>
                    <Link to="/dashboard" className="tq-card-arrow" aria-label="Open CRM core">
                      <ArrowUpRight size={14} />
                    </Link>
                  </footer>
                </ChamferShoulderCard>
              </div>

              <div data-reveal>
                <ChamferShoulderCard>
                  <div className="tq-shoulder-top">
                    <span className="tq-card-pill is-purple">AGENT TOOLS</span>
                    <h3>AI for rapid iterations</h3>
                    <p>
                      Connect Claude, Cursor, or custom internal agents via scoped API keys and inspect every tool call
                      in the Agent Console.
                    </p>
                  </div>
                  <div className="tq-shoulder-preview">
                    <div className="tq-mini-record-row">
                      <Terminal size={14} className="is-purple" />
                      <span>mcp.deals.advance_stage(&quot;Studio North&quot;, &quot;proposal&quot;)</span>
                      <code>200 OK</code>
                    </div>
                    <div className="tq-mini-record-row">
                      <Bot size={14} className="is-orange" />
                      <span>Every agent write tagged with actor &amp; diff</span>
                      <code>AUDITED</code>
                    </div>
                  </div>
                  <footer className="tq-card-footer">
                    <span>MCP</span>
                    <span>/</span>
                    <span>AI AGENT READY</span>
                    <Link to="/agent-console" className="tq-card-arrow" aria-label="Open Agent Console">
                      <ArrowUpRight size={14} />
                    </Link>
                  </footer>
                </ChamferShoulderCard>
              </div>

              <div data-reveal>
                <ChamferShoulderCard>
                  <div className="tq-shoulder-top">
                    <span className="tq-card-pill is-orange">INFRASTRUCTURE</span>
                    <h3>Control without drag</h3>
                    <p>
                      Deploy anywhere as a single binary or container. Keep your customer relationships, email history,
                      and webhooks under your roof.
                    </p>
                  </div>
                  <div className="tq-shoulder-preview">
                    <div className="tq-mini-record-row">
                      <Server size={14} className="is-orange" />
                      <span>Single Go binary + embedded SQLite storage</span>
                      <code>SELF-HOSTED</code>
                    </div>
                    <div className="tq-mini-record-row">
                      <Webhook size={14} className="is-purple" />
                      <span>Signed webhooks &amp; REST API v1</span>
                      <code>OPEN</code>
                    </div>
                  </div>
                  <footer className="tq-card-footer">
                    <span>OWNERSHIP</span>
                    <span>/</span>
                    <span>ZERO LOCK-IN</span>
                    <Link to="/webhooks" className="tq-card-arrow" aria-label="Open Webhooks">
                      <ArrowUpRight size={14} />
                    </Link>
                  </footer>
                </ChamferShoulderCard>
              </div>
            </div>
          </div>
        </section>

        {/* Section 5: 01 / 02 / 03 Architecture Showcase */}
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

        {/* Section 6: GTM Team Experience */}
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
                <span>Skip the clunky UX that always comes with custom.</span>
              </div>
              <h2 className="tq-display-md">Make your GTM team happy with a CRM they&apos;ll love</h2>
            </div>
            <GtmExperienceSection reduce={reduce} />
          </div>
        </section>

        {/* Section 7: Production Blueprints */}
        <section
          id="tq-cases"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="flush"
          data-scheme="muted"
        >
          <div className="tq-container tq-cases-pad">
            <div data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-purple" aria-hidden="true" />
                <span>In production.</span>
              </div>
              <h2 className="tq-display-md">Dev teams power company-wide change with TORQ</h2>
            </div>

            <div className="tq-cases-grid">
              {[
                {
                  brand: 'Agent Console',
                  accent: 'orange',
                  title: 'Ship an agent-ready CRM',
                  copy: 'Expose typed CRM operations over MCP with scoped keys and real-time execution traces.',
                  to: '/agent-console',
                  cta: 'Open Agent Console',
                },
                {
                  brand: 'Self-Hosted Core',
                  accent: 'purple',
                  title: 'Own your CRM end to end',
                  copy: 'Replace fragmented spreadsheets and SaaS seat taxes with a single fast workspace.',
                  to: '/dashboard',
                  cta: 'Open workspace',
                },
                {
                  brand: 'Workflows & Webhooks',
                  accent: 'orange',
                  title: 'Grow with a flexible foundation',
                  copy: 'Connect billing, onboarding, and notifications cleanly using signed webhooks and workflows.',
                  to: '/workflows',
                  cta: 'Explore workflows',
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
                        <ArrowRight size={14} />
                      </Link>
                    </footer>
                  </ChamferShoulderCard>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* Section 8: Paginated Testimonial Slider */}
        <section className="tq-section" data-menu-surface="" data-rhythm="spacious" data-scheme="muted">
          <div className="tq-container">
            <TestimonialCarousel reduce={reduce} />
          </div>
        </section>

        {/* Section 9: Final Dark Band — CTA + FAQ */}
        <section
          id="tq-faq"
          className="tq-section"
          data-menu-surface=""
          data-rhythm="spacious"
          data-scheme="dark"
        >
          <div className="tq-container">
            <div className="tq-dark-cta" data-reveal>
              <div className="tq-eyebrow-row">
                <span className="tq-accent-square is-orange" aria-hidden="true" />
                <span>Any Questions?</span>
              </div>
              <h2 className="tq-display-lg">Stop fighting custom. Start building, with TORQ</h2>
              <div className="tq-hero-ctas">
                <SweepButton to="/dashboard" variant="filled" tone="orange">
                  Open workspace
                </SweepButton>
                <SweepButton to="/signup" variant="outlined" tone="purple">
                  Create account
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
                        <span>{item.q}</span>
                        <Plus size={18} aria-hidden="true" />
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
              <p>Self-hosted CRM, workflow automation, and MCP tools for modern teams.</p>
            </div>

            <div>
              <h4>Workspace</h4>
              <ul>
                <li><Link to="/dashboard">Dashboard</Link></li>
                <li><Link to="/deals">Deals Pipeline</Link></li>
                <li><Link to="/contacts">Contacts</Link></li>
                <li><Link to="/companies">Companies</Link></li>
                <li><Link to="/tasks">Tasks</Link></li>
              </ul>
            </div>

            <div>
              <h4>Automation</h4>
              <ul>
                <li><Link to="/agent-console">Agent Console</Link></li>
                <li><Link to="/workflows">Workflows</Link></li>
                <li><Link to="/webhooks">Webhooks</Link></li>
                <li><Link to="/audit">Audit Log</Link></li>
              </ul>
            </div>

            <div>
              <h4>Access</h4>
              <ul>
                <li><Link to="/login">Log in</Link></li>
                <li><Link to="/signup">Create account</Link></li>
                <li><a href="#tq-faq">FAQ</a></li>
                <li>
                  <a href="#tq-top">
                    <Home size={12} /> Back to top
                  </a>
                </li>
              </ul>
            </div>
          </div>

          <div className="tq-footer-bottom">
            <span>&copy; {year} — TORQ</span>
            <span>Single-binary self-hosted CRM</span>
            <span className="tq-footer-links">
              <Link to="/system">System Health</Link>
              <GitBranch size={13} aria-hidden="true" />
            </span>
          </div>
        </div>
      </footer>
    </div>
  );
}
