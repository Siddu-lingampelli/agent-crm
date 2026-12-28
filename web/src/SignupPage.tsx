import { useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { AlertCircle, ArrowRight, Eye, EyeOff, Loader2 } from 'lucide-react';
import { api, ApiError, safeInternalPath } from './api';
import { AuthShell } from './AuthShell';
import './LoginPage.css';

export function SignupPage() {
  const location = useLocation();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invalidField, setInvalidField] = useState<'name' | 'email' | 'password' | null>(null);
  const errorRef = useRef<HTMLDivElement>(null);

  const requestedPath =
    typeof location.state?.from === 'string'
      ? location.state.from
      : location.state?.from?.pathname || new URLSearchParams(location.search).get('next');
  const from = safeInternalPath(requestedPath, '/dashboard');

  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'Create account - TORQ';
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
    if (!name.trim()) {
      setInvalidField('name');
      setError('Name is required');
      return;
    }
    if (!email.trim()) {
      setInvalidField('email');
      setError('Email is required');
      return;
    }
    if (password.length < 8) {
      setInvalidField('password');
      setError('Password must be at least 8 characters');
      return;
    }
    setInvalidField(null);
    setError(null);
    setLoading(true);
    try {
      await api.post('/auth/register', { name: name.trim(), email: email.trim(), password });
      window.location.assign(from);
    } catch (err) {
      setError(
        err instanceof ApiError && [400, 403, 409, 429].includes(err.status)
          ? err.message
          : 'Could not create account. Please try again.'
      );
      setLoading(false);
    }
  };

  return (
    <AuthShell
      mode="signup"
      skipHref="#tl-form"
      skipLabel="Skip to sign up"
      editorialEyebrow="SELF-HOSTED DEPLOYMENT · OWNER SETUP"
      editorialHeadlineSerif="Create your"
      editorialHeadlineRest="workspace on your stack."
      editorialCopy="Set up your account on your self-hosted Go + SQLite deployment with full REST & MCP access."
    >
      <div className="tl-form-wrap">
        <span className="tl-eyebrow">
          <span className="tl-eyebrow-dot" aria-hidden="true" />
          <span>CREATE ACCOUNT</span>
        </span>
        <h1>
          Sign up
          <span className="tl-caret" aria-hidden="true" />
        </h1>
        <p className="tl-description">Enter your details to create a workspace account.</p>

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
          noValidate
          aria-label="Sign up for TORQ"
          aria-busy={loading}
          aria-describedby={error ? 'tl-error' : undefined}
        >
          <div className="tl-field">
            <label htmlFor="tl-name">Full name</label>
            <input
              id="tl-name"
              type="text"
              name="name"
              value={name}
              onChange={(event) => { setName(event.target.value); if (invalidField === 'name') setInvalidField(null); }}
              aria-invalid={invalidField === 'name' || undefined}
              placeholder="Your name"
              autoComplete="name"
              autoCapitalize="words"
              spellCheck={false}
              required
              disabled={loading}
            />
          </div>

          <div className="tl-field">
            <label htmlFor="tl-email">Email address</label>
            <input
              id="tl-email"
              type="email"
              name="email"
              value={email}
              onChange={(event) => { setEmail(event.target.value); if (invalidField === 'email') setInvalidField(null); }}
              aria-invalid={invalidField === 'email' || undefined}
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
                onChange={(event) => { setPassword(event.target.value); if (invalidField === 'password') setInvalidField(null); }}
                aria-invalid={invalidField === 'password' || undefined}
                placeholder="At least 8 characters"
                autoComplete="new-password"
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
            <span>{loading ? 'Creating account...' : 'Create account'}</span>
            {loading ? <Loader2 size={17} className="tl-spinner" /> : <ArrowRight size={17} />}
          </button>
        </form>

        <p className="tl-help">
          Already have an account?{' '}
          <Link to="/login" className="tl-signup-link">
            Sign in
          </Link>
        </p>
      </div>
    </AuthShell>
  );
}