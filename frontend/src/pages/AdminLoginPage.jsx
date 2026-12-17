import { useState } from 'react';
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import Icon from '../components/Icon';
import { useApp } from '../contexts/AppContext';
import { useToast } from '../hooks/useToast';

export default function AdminLoginPage() {
  const { isAdmin, loginAdmin } = useApp();
  const navigate = useNavigate();
  const location = useLocation();
  const toast = useToast();

  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  if (isAdmin) {
    return <Navigate to={location.state?.from || '/admin'} replace />;
  }

  const handleSubmit = async (event) => {
    event.preventDefault();
    setSubmitting(true);
    setError('');
    try {
      await loginAdmin({ username: username.trim(), password });
      toast.success('Signed in', 'Welcome to the Admin workspace.');
      navigate(location.state?.from || '/admin', { replace: true });
    } catch (err) {
      setError(err?.message || 'Invalid admin username or password.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="public-page public-page--narrow">
      <Link to="/" className="back-link">
        <Icon name="arrow-left" size="sm" /> Back to open jobs
      </Link>

      <Card
        title="Admin sign in"
        subtitle="Manage job postings, review every candidate application, and control hiring decisions."
      >
        <form className="stack stack--md" onSubmit={handleSubmit}>
          {error ? (
            <div className="alert alert--danger" role="alert">
              <span className="alert__icon" aria-hidden="true">
                <Icon name="alert-triangle" size="sm" />
              </span>
              <div className="alert__body">{error}</div>
            </div>
          ) : null}

          <label className="field">
            <span className="field__label">Username</span>
            <input
              className="input"
              type="text"
              autoComplete="username"
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              placeholder="admin"
              required
            />
          </label>

          <label className="field">
            <span className="field__label">Password or API key</span>
            <input
              className="input"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder="Enter admin password"
              required
            />
          </label>

          <div className="alert" role="note">
            <span className="alert__icon" aria-hidden="true">
              <Icon name="info" size="sm" />
            </span>
            <div className="alert__body">
              Local default credentials: <code>admin</code> / <code>admin123</code>
            </div>
          </div>

          <div className="row row--between">
            <Button variant="secondary" to="/">
              Continue as candidate
            </Button>
            <Button type="submit" icon="lock" loading={submitting}>
              Sign in as Admin
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
