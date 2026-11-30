import { Link, useLocation } from 'react-router-dom'

const suggestions: Array<{ name: string; href: string }> = [
  { name: 'Dashboard', href: '/dashboard' },
  { name: 'Leads', href: '/leads' },
  { name: 'Outbox', href: '/outbox' },
  { name: 'Inbox', href: '/inbox' },
]

/**
 * Rendered for any URL that does not match a route, and for API paths that the
 * server cannot serve as static assets. Previously these silently redirected
 * to /dashboard, which made a mistyped link look like it had worked.
 */
export function NotFoundPage() {
  const location = useLocation()
  const path = location.pathname + location.search

  return (
    <main className="notfound" role="main">
      <section className="notfound-card">
        <img src="/torq-mark.svg" alt="" aria-hidden="true" />
        <p className="notfound-code">404</p>
        <h1>This page could not be found.</h1>
        <p className="notfound-path">
          We could not find anything at <code>{path}</code>.
        </p>
        <p className="notfound-hint">
          The link may be outdated, or the address may contain a typo.
        </p>

        <nav className="notfound-links" aria-label="Suggested destinations">
          {suggestions.map((item) => (
            <Link key={item.href} to={item.href}>{item.name}</Link>
          ))}
        </nav>

        <div className="notfound-actions">
          <button type="button" onClick={() => window.history.back()}>Go back</button>
          <Link className="notfound-primary" to="/dashboard">Return to dashboard</Link>
        </div>
      </section>
    </main>
  )
}