import { createBrowserRouter, RouterProvider, Navigate, Outlet, useRouteError, useLocation } from 'react-router-dom'
import { lazy, Suspense, useState, useEffect } from 'react'
import { api } from './api'
import { LayoutDashboard, Users, DollarSign, Contact, Building2, CheckSquare, FolderKanban, Mail, Send, Calendar as CalendarIcon, Bot, GitBranch, Plug, Key, ClipboardList, Monitor, Rocket, Settings, Zap, Loader2 } from 'lucide-react'
import { WorkspaceShell } from './WorkspaceShell'
import { AdminArea } from './AdminArea'
import { isAdminPath } from './admin-navigation'
import { ToastProvider, ToastContainer } from './ToastContext'

const CHUNK_RELOAD_KEY = 'torq:chunk-reload-at'
const CHUNK_RELOAD_COOLDOWN_MS = 15_000
const CHUNK_ERROR_RE = /fetch|import|chunk|network/i

function tryReloadForStaleChunk(): boolean {
  try {
    const last = Number(window.sessionStorage.getItem(CHUNK_RELOAD_KEY) || '0')
    const now = Date.now()
    if (now - last < CHUNK_RELOAD_COOLDOWN_MS) return false
    window.sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now))
  } catch {
    return false
  }
  window.location.reload()
  return true
}

function lazyWithRetry<T extends React.ComponentType<unknown>>(importer: () => Promise<{ default: T }>) {
  return lazy(() =>
    importer().catch(async (firstErr) => {
      if (!(firstErr instanceof Error) || !CHUNK_ERROR_RE.test(firstErr.message)) throw firstErr
      await new Promise((resolve) => window.setTimeout(resolve, 250))
      try {
        return await importer()
      } catch (retryErr) {
        if (retryErr instanceof Error && CHUNK_ERROR_RE.test(retryErr.message) && tryReloadForStaleChunk()) {
          return new Promise<{ default: T }>(() => {})
        }
        throw retryErr
      }
    }),
  )
}

if (typeof window !== 'undefined') {
  window.addEventListener('vite:preloadError', (event) => {
    if (tryReloadForStaleChunk()) event.preventDefault()
  })
}

const AdministrationPage = lazyWithRetry(() => import('./AdministrationPage').then(module => ({ default: module.AdministrationPage })))
const CompaniesPage = lazyWithRetry(() => import('./CompaniesPage').then(module => ({ default: module.CompaniesPage })))
const ContactsPage = lazyWithRetry(() => import('./ContactsPage').then(module => ({ default: module.ContactsPage })))
const LeadsPage = lazyWithRetry(() => import('./LeadsPage').then(module => ({ default: module.LeadsPage })))
const DealsPage = lazyWithRetry(() => import('./DealsPage').then(module => ({ default: module.DealsPage })))
const TasksPage = lazyWithRetry(() => import('./TasksPage').then(module => ({ default: module.TasksPage })))
const ProjectsPage = lazyWithRetry(() => import('./ProjectsPage').then(module => ({ default: module.ProjectsPage })))
const AgentConsolePage = lazyWithRetry(() => import('./AgentConsolePage').then(module => ({ default: module.AgentConsolePage })))
const WorkflowsPage = lazyWithRetry(() => import('./WorkflowsPage').then(module => ({ default: module.WorkflowsPage })))
const IntegrationsPage = lazyWithRetry(() => import('./IntegrationsPage').then(module => ({ default: module.IntegrationsPage })))
const AgentsPage = lazyWithRetry(() => import('./AgentsPage').then(module => ({ default: module.AgentsPage })))
const McpConnectionsPage = lazyWithRetry(() => import('./McpConnectionsPage').then(module => ({ default: module.McpConnectionsPage })))
const AuditPage = lazyWithRetry(() => import('./AuditPage').then(module => ({ default: module.AuditPage })))
const SystemPage = lazyWithRetry(() => import('./SystemPage').then(module => ({ default: module.SystemPage })))
const DeploymentPage = lazyWithRetry(() => import('./DeploymentPage').then(module => ({ default: module.DeploymentPage })))
const SettingsPage = lazyWithRetry(() => import('./SettingsPage').then(module => ({ default: module.SettingsPage })))
const CalendarPage = lazyWithRetry(() => import('./CalendarPage').then(module => ({ default: module.CalendarPage })))
const EmailsPage = lazyWithRetry(() => import('./EmailsPage').then(module => ({ default: module.EmailsPage })))
const MailInboxPage = lazyWithRetry(() => import('./MailInboxPage').then(module => ({ default: module.MailInboxPage })))
const WebhooksPage = lazyWithRetry(() => import('./WebhooksPage').then(module => ({ default: module.WebhooksPage })))
const LoginPage = lazyWithRetry(() => import('./LoginPage').then(module => ({ default: module.LoginPage })))
const SignupPage = lazyWithRetry(() => import('./SignupPage').then(module => ({ default: module.SignupPage })))
const HomePage = lazyWithRetry(() => import('./HomePage').then(module => ({ default: module.HomePage })))
const DashboardPage = lazyWithRetry(() => import('./DashboardPage').then(module => ({ default: module.DashboardPage })))
const NotFoundPage = lazyWithRetry(() => import('./NotFoundPage').then(module => ({ default: module.NotFoundPage })))


const navigation: Array<{ name: string; href: string; icon: React.ReactNode }> = [
  { name: 'Dashboard', href: '/dashboard', icon: <LayoutDashboard className="w-5 h-5" /> },
  { name: 'Leads', href: '/leads', icon: <Users className="w-5 h-5" /> },
  { name: 'Deals', href: '/deals', icon: <DollarSign className="w-5 h-5" /> },
  { name: 'Contacts', href: '/contacts', icon: <Contact className="w-5 h-5" /> },
  { name: 'Companies', href: '/companies', icon: <Building2 className="w-5 h-5" /> },
  { name: 'Tasks', href: '/tasks', icon: <CheckSquare className="w-5 h-5" /> },
  { name: 'Projects', href: '/projects', icon: <FolderKanban className="w-5 h-5" /> },
  { name: 'Inbox', href: '/inbox', icon: <Mail className="w-5 h-5" /> },
  { name: 'Outbox', href: '/outbox', icon: <Send className="w-5 h-5" /> },
  { name: 'Calendar', href: '/calendar', icon: <CalendarIcon className="w-5 h-5" /> },
]

const adminNavigation: Array<{ name: string; href: string; icon: React.ReactNode }> = [
  { name: 'Administration', href: '/admin', icon: <Settings className="w-5 h-5" /> },
  { name: 'Agent Console', href: '/agent-console', icon: <Bot className="w-5 h-5" /> },
  { name: 'Workflows', href: '/workflows', icon: <GitBranch className="w-5 h-5" /> },
  { name: 'Integrations', href: '/integrations', icon: <Plug className="w-5 h-5" /> },
  { name: 'Webhooks', href: '/webhooks', icon: <Zap className="w-5 h-5" /> },
  { name: 'Agents & API', href: '/agents', icon: <Key className="w-5 h-5" /> },
  { name: 'MCP connections', href: '/mcp-connections', icon: <Plug className="w-5 h-5" /> },
  { name: 'Audit Log', href: '/audit', icon: <ClipboardList className="w-5 h-5" /> },
  { name: 'System & Health', href: '/system', icon: <Monitor className="w-5 h-5" /> },
  { name: 'Deployment', href: '/deployment', icon: <Rocket className="w-5 h-5" /> },
  { name: 'Settings', href: '/settings', icon: <Settings className="w-5 h-5" /> },
]

function LegacyActivityRedirect() {
  const location = useLocation();
  return <Navigate to={{ pathname: '/audit', search: location.search, hash: location.hash }} replace />;
}

function DashboardLayout({ children }: { children?: React.ReactNode }) {
  const { pathname } = useLocation()
  const content = children ?? <Outlet />
  return <WorkspaceShell navigation={navigation} adminNavigation={adminNavigation}><Suspense fallback={<div className="ws-route-loading" role="status"><Loader2 className="loading-spinner" size={20} />Loading workspace...</div>}>{isAdminPath(pathname) ? <AdminArea>{content}</AdminArea> : content}</Suspense></WorkspaceShell>
}

// Protected route wrapper - checks if user is authenticated
function ProtectedRoute({ children }: { children?: React.ReactNode }) {
  const [authChecked, setAuthChecked] = useState(false);
  const [isAuthenticated, setIsAuthenticated] = useState(false);

  useEffect(() => {
    let active = true;
    // Check authentication status by trying to fetch a protected endpoint
    async function checkAuth() {
      try {
        await api.get('/auth/me');
        if (active) setIsAuthenticated(true);
      } catch {
        if (active) setIsAuthenticated(false);
      } finally {
        if (active) setAuthChecked(true);
      }
    }
    checkAuth();
    return () => { active = false; };
  }, []);

  if (!authChecked) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-white">
        <Loader2 className="loading-spinner w-8 h-8 text-black" />
      </div>
    );
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: window.location.pathname + window.location.search + window.location.hash }} />;
  }

  return <>{children ?? <Outlet />}</>;
}

const routes = [
  {
    path: '/',
    element: <HomePage />,
  },
  { path: '/administration', element: <Navigate to="/admin" replace /> },
  { path: '/activity', element: <LegacyActivityRedirect /> },
  { path: '/login', element: <LoginPage /> },
  { path: '/signup', element: <SignupPage /> },
  {
    element: <ProtectedRoute><DashboardLayout /></ProtectedRoute>,
    children: [
      { path: '/admin', element: <AdministrationPage /> },
      { path: '/dashboard', element: <DashboardPage /> },
      { path: '/leads', element: <LeadsPage /> },
      { path: '/deals', element: <DealsPage /> },
      { path: '/contacts', element: <ContactsPage /> },
      { path: '/companies', element: <CompaniesPage /> },
      { path: '/tasks', element: <TasksPage /> },
      { path: '/projects', element: <ProjectsPage /> },
      { path: '/inbox', element: <MailInboxPage /> },
      { path: '/outbox', element: <EmailsPage /> },
      { path: '/calendar', element: <CalendarPage /> },
      { path: '/agent-console', element: <AgentConsolePage /> },
      { path: '/workflows', element: <WorkflowsPage /> },
      { path: '/integrations', element: <IntegrationsPage /> },
      { path: '/webhooks', element: <WebhooksPage /> },
      { path: '/agents', element: <AgentsPage /> },
      { path: '/mcp-connections', element: <McpConnectionsPage /> },
      { path: '/audit', element: <AuditPage /> },
      { path: '/system', element: <SystemPage /> },
      { path: '/deployment', element: <DeploymentPage /> },
      { path: '/settings', element: <SettingsPage /> },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
]

function RouteError() {
  const error = useRouteError()
  const message = error instanceof Error ? error.message : ''
  const unavailable = CHUNK_ERROR_RE.test(message)
  useEffect(() => {
    console.error('[TORQ route error]', error)
  }, [error])
  return <div className="ws-route-error" role="alert"><img src="/torq-mark.svg" alt="" /><h1>{unavailable ? 'This page could not be loaded.' : 'Something interrupted this page.'}</h1><p>Refresh the page to reconnect to your workspace.</p>{message && <p className="text-xs text-muted">{message.slice(0, 180)}</p>}<button onClick={() => window.location.reload()}>Refresh page</button><a href="/dashboard">Return to dashboard</a></div>
}

const router = createBrowserRouter(routes.map(route => ({ ...route, errorElement: <RouteError /> })))

export default function App() {
  return (
    <ToastProvider>
      <Suspense fallback={<div className="ws-route-loading" role="status"><Loader2 className="loading-spinner" size={20} />Loading TORQ...</div>}>
        <RouterProvider router={router} />
        <ToastContainer />
      </Suspense>
    </ToastProvider>
  )
}
