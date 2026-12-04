import { useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { AlertCircle, ArrowRight, Eye, EyeOff, Loader2 } from 'lucide-react';
import { api, ApiError } from './api';
import { AuthShell } from './AuthShell';
import './LoginPage.css';

export function LoginPage() {
  const location = useLocation();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const errorRef = useRef<HTMLDivElement>(null);

  const requestedPath =
    typeof location.state?.from === 'string'
      ? location.state.from
      : location.state?.from?.pathname;
  const from =
    typeof requestedPath === 'string' &&
    requestedPath.startsWith('/') &&
    !requestedPath.startsWith('//') &&
    !requestedPath.includes('\\') &&
    requestedPath !== '/login'
      ? requestedPath
      : '/dashboard';

  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'Sign in - TORQ';
    return () => {
      document.title = previousTitle;
    };
  }, []);

  useEffect(() => {
    if (error) errorRef.current?.focus();
  }, [error]);

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (loading) return;
    setError(null);
    setLoading(true);
    try {
      await api.post('/auth/login', { email: email.trim(), password });
      window.location.assign(from);
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 401
          ? 'Email or password is incorrect.'
          : err instanceof ApiError && err.status === 400
            ? err.message
            : 'Could not sign in. Please try again.'
      );
      setLoading(false);
    }
  };

  return (
    <AuthShell
      mode="login"
      skipHref="#tl-form"
      skipLabel="Skip to sign in"
      editorialEyebrow="TORQ CRM · INFRASTRUCTURE YOU CONTROL"
      editorialHeadlineSerif="Contacts, deals,"
      editorialHeadlineRest="and follow-ups in one place."
      editorialCopy="Self-hosted CRM shared cleanly between your team and authenticated MCP agents on your own database."
    >
      <div className="tl-form-wrap">
        <span className="tl-eyebrow">
          <span className="tl-eyebrow-dot" aria-hidden="true" />
          <span>WORKSPACE ACCESS</span>
        </span>
        <h1>
          Sign in
          <span className="tl-caret" aria-hidden="true" />
        </h1>
        <p className="tl-description">Use your workspace account to continue.</p>

        {error && (
          <div className="tl-error" ref={errorRef} tabIndex={-1} id="tl-error" role="alert">
            <AlertCircle size={17} />
            <span>{error}</span>
          </div>
        )}

        <form
          id="tl-form"
          onSubmit={handleSubmit}
          className="tl-form"
          aria-label="Sign in to TORQ"
          aria-busy={loading}
          aria-describedby={error ? 'tl-error' : undefined}
        >
          <div className="tl-field">
            <label htmlFor="tl-email">Email address</label>
            <input
              id="tl-email"
              type="email"
              name="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              placeholder="you@company.com"
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              required
              disabled={loading}
            />
          </div>

          <div className="tl-field">
            <label htmlFor="tl-password">Password</label>
            <div className="tl-password">
              <input
                id="tl-password"
                type={showPassword ? 'text' : 'password'}
                name="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder="Enter your password"
                autoComplete="current-password"
                required
                disabled={loading}
              />
              <button
                type="button"
                className="tl-password-toggle"
                onClick={() => setShowPassword((value) => !value)}
                aria-label={showPassword ? 'Hide password' : 'Show password'}
                aria-pressed={showPassword}
                disabled={loading}
              >
                {showPassword ? <EyeOff size={18} /> : <Eye size={18} />}
              </button>
            </div>
          </div>

          <button type="submit" className="tl-submit" disabled={loading}>
            <span>{loading ? 'Signing in...' : 'Sign in'}</span>
            {loading ? <Loader2 size={17} className="tl-spinner" /> : <ArrowRight size={17} />}
          </button>
        </form>

        <p className="tl-help">Need access? Contact your workspace administrator.</p>
        <p className="tl-signup">
          Don't have an account?{' '}
          <Link to="/signup" className="tl-signup-link">
            Create one
          </Link>
        </p>
      </div>
    </AuthShell>
  );
}
