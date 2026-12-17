import { useEffect, useMemo, useState } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Icon from '../components/Icon';
import LiveIndicator from '../components/LiveIndicator';
import Skeleton from '../components/Skeleton';
import { useApp } from '../contexts/AppContext';
import { useApi } from '../hooks/useApi';
import { listJobs } from '../services/jobs';
import { EVENTS } from '../utils/events';
import { formatNumber } from '../utils/format';

const NAV_ITEMS = [
  { to: '/admin', label: 'Dashboard', icon: 'dashboard', end: true },
  { to: '/admin/jobs', label: 'Jobs', icon: 'briefcase', end: true },
  { to: '/admin/applications', label: 'All applications', icon: 'users', end: true },
  { to: '/', label: 'Candidate portal', icon: 'external', end: true },
];

const API_LABELS = {
  online: 'API online',
  degraded: 'API degraded',
  offline: 'API offline',
  unknown: 'Checking API',
};

function routeTitle(pathname) {
  if (pathname === '/admin') return 'Admin Dashboard';
  if (pathname === '/admin/jobs') return 'Manage Jobs';
  if (pathname === '/admin/applications') return 'All Applications';
  if (pathname === '/admin/settings') return 'Settings';
  if (pathname.startsWith('/admin/jobs/')) return 'Job workspace';
  return 'Shortlist Admin';
}

function NavItem({ item, onNavigate }) {
  return (
    <NavLink
      to={item.to}
      end={item.end}
      onClick={onNavigate}
      className={({ isActive }) =>
        `nav-item ${isActive ? 'nav-item--active' : ''}`.trim()
      }
    >
      <Icon name={item.icon} />
      <span>{item.label}</span>
    </NavLink>
  );
}

export default function AppLayout() {
  const location = useLocation();
  const navigate = useNavigate();
  const {
    activeJob,
    adminUser,
    logoutAdmin,
    backendState,
    health,
    healthLoading,
    checkBackend,
    apiKey,
    streamStatus,
  } = useApp();
  const [sidebarOpen, setSidebarOpen] = useState(false);

  const jobsApi = useApi(({ signal }) => listJobs({ status: 'OPEN', limit: 7 }, { signal }), []);

  useEffect(() => {
    setSidebarOpen(false);
    window.scrollTo({ top: 0, behavior: 'auto' });
  }, [location.pathname]);

  useEffect(() => {
    const refresh = () => jobsApi.refresh({ silent: true });
    const onVisibility = () => {
      if (document.visibilityState === 'visible') refresh();
    };
    window.addEventListener(EVENTS.jobsChanged, refresh);
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      window.removeEventListener(EVENTS.jobsChanged, refresh);
      document.removeEventListener('visibilitychange', onVisibility);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    document.body.style.overflow = sidebarOpen ? 'hidden' : '';
    return () => {
      document.body.style.overflow = '';
    };
  }, [sidebarOpen]);

  const title = activeJob?.title || routeTitle(location.pathname);
  const openJobs = jobsApi.data?.jobs || [];
  const settingsActive = location.pathname === '/admin/settings';

  const apiStatus = useMemo(() => {
    const label = API_LABELS[backendState] || 'API status';
    const failed = health
      ? Object.entries(health.dependencies || {})
          .filter(([, value]) => String(value).toLowerCase() !== 'ok')
          .map(([name]) => name)
      : [];
    const detail =
      backendState === 'online'
        ? 'All reported dependencies are healthy.'
        : backendState === 'degraded'
          ? failed.length > 0
            ? `Degraded dependencies: ${failed.join(', ')}`
            : 'The API is responding with a degraded status.'
          : 'The recruiter API is not reachable.';
    return { label, detail };
  }, [backendState, health]);

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        Skip to content
      </a>

      <button
        type="button"
        className={`sidebar-overlay ${sidebarOpen ? 'sidebar-overlay--visible' : ''}`}
        aria-label="Close navigation"
        tabIndex={sidebarOpen ? 0 : -1}
        onClick={() => setSidebarOpen(false)}
      />

      <aside className={`sidebar ${sidebarOpen ? 'sidebar--open' : ''}`} aria-label="Primary navigation">
        <div className="sidebar__brand">
          <Link to="/admin" className="brand" onClick={() => setSidebarOpen(false)}>
            <span className="brand__mark" aria-hidden="true">
              S
            </span>
            <span className="brand__text">
              <span className="brand__name">Shortlist</span>
              <span className="brand__tagline">Admin workspace</span>
            </span>
          </Link>
          <button
            type="button"
            className="sidebar__close btn btn--ghost btn--sm btn--icon"
            onClick={() => setSidebarOpen(false)}
            aria-label="Close navigation"
          >
            <Icon name="close" size="sm" />
          </button>
        </div>

        <div className="sidebar__scroll">
          <nav aria-label="Workspace">
            <p className="nav-label">Workspace</p>
            <div className="nav-group">
              {NAV_ITEMS.map((item) => (
                <NavItem key={item.to} item={item} onNavigate={() => setSidebarOpen(false)} />
              ))}
            </div>
          </nav>

          <div className="sidebar__section">
            <div className="nav-label-row">
              <p className="nav-label">Open roles</p>
              <Link to="/admin/jobs?new=1" className="sidebar__add" aria-label="Create a new job">
                <Icon name="plus" size="sm" />
              </Link>
            </div>
            {jobsApi.loading && !jobsApi.data ? (
              <div className="sidebar__loading" aria-hidden="true">
                {[0, 1, 2].map((index) => (
                  <Skeleton key={index} height={34} radius={8} />
                ))}
              </div>
            ) : openJobs.length === 0 ? (
              <div className="sidebar__empty">
                <p>No open roles yet.</p>
                <Link to="/admin/jobs?new=1">Create your first job</Link>
              </div>
            ) : (
              <div className="job-switcher">
                {openJobs.map((job) => (
                  <NavLink
                    key={job.job_id}
                    to={`/admin/jobs/${job.job_id}`}
                    onClick={() => setSidebarOpen(false)}
                    className={({ isActive }) =>
                      `job-switch ${isActive ? 'job-switch--active' : ''}`.trim()
                    }
                  >
                    <span className="job-switch__dot" aria-hidden="true" />
                    <span className="job-switch__body">
                      <span className="job-switch__title">{job.title}</span>
                      <span className="job-switch__meta">
                        {formatNumber(job.applications_count)} applications
                      </span>
                    </span>
                    <Icon name="chevron-right" size="sm" className="job-switch__chevron" />
                  </NavLink>
                ))}
              </div>
            )}
          </div>
        </div>

        <div className="sidebar__footer">
          <NavLink
            to="/admin/settings"
            onClick={() => setSidebarOpen(false)}
            className={({ isActive }) =>
              `nav-item ${isActive ? 'nav-item--active' : ''}`.trim()
            }
          >
            <Icon name="settings" />
            <span>Settings</span>
            {apiKey ? <span className="nav-item__flag">Key set</span> : null}
          </NavLink>
          <button
            type="button"
            className="nav-item"
            onClick={() => {
              logoutAdmin();
              navigate('/admin/login', { replace: true });
            }}
            style={{ width: '100%', textAlign: 'left', background: 'none', border: 'none', cursor: 'pointer' }}
          >
            <Icon name="log-out" />
            <span>Sign out</span>
          </button>
          <button
            type="button"
            className="sidebar__health"
            onClick={checkBackend}
            title={apiStatus.detail}
          >
            <span className={`api-status__dot ${backendState === 'online' ? 'api-status__dot--online' : ''}`} />
            <span>{API_LABELS[backendState] || 'API status'}</span>
            <span className="sidebar__health-version">
              {health?.version ? `v${health.version}` : 'health check'}
            </span>
          </button>
        </div>
      </aside>

      <div className="app-main">
        <header className="topbar">
          <div className="topbar__left">
            <button
              type="button"
              className="menu-button btn btn--ghost btn--icon"
              onClick={() => setSidebarOpen(true)}
              aria-label="Open navigation"
              aria-expanded={sidebarOpen}
            >
              <Icon name="menu" />
            </button>
            <div className="topbar__titles">
              <span className="topbar__eyebrow">
                {activeJob ? 'Active role' : 'Recruiter workspace'}
              </span>
              <h1 className="topbar__title" title={title}>
                {title}
              </h1>
            </div>
          </div>

          <div className="topbar__right">
            {activeJob && streamStatus !== 'idle' ? (
              <LiveIndicator status={streamStatus} className="topbar__live" />
            ) : null}
            <button
              type="button"
              className={`api-status api-status--${backendState}`}
              onClick={checkBackend}
              title={apiStatus.detail}
              aria-label={`${apiStatus.label}. ${apiStatus.detail} Click to re-check.`}
            >
              <span className="api-status__dot" aria-hidden="true" />
              <span className="api-status__text">
                {healthLoading ? 'Checking…' : apiStatus.label}
              </span>
            </button>
            <Link
              to="/admin/settings"
              className={`topbar__icon-button ${settingsActive ? 'topbar__icon-button--active' : ''}`}
              aria-label="Open settings"
              title="Settings"
            >
              <Icon name="settings" />
            </Link>
            <span className="topbar__avatar" title={adminUser?.username || 'Admin'}>
              <Avatar name={adminUser?.username || 'Admin'} size="sm" />
            </span>
          </div>
        </header>

        <main className="page-main" id="main-content">
          <div className="page-content">
            <Outlet />
          </div>
        </main>
      </div>
    </div>
  );
}
