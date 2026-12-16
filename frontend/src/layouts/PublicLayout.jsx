import { Link, NavLink, Outlet, useLocation } from 'react-router-dom';
import Icon from '../components/Icon';
import { useApp } from '../contexts/AppContext';
import { getRecentApplications } from '../services/applications';

export default function PublicLayout() {
  const year = new Date().getFullYear();
  const { isAdmin } = useApp();
  useLocation();
  const recentCount = getRecentApplications().length;

  return (
    <div className="public-shell">
      <a className="skip-link" href="#public-main">
        Skip to content
      </a>
      <header className="public-header">
        <div className="public-header__inner">
          <Link to="/" className="brand brand--public">
            <span className="brand__mark" aria-hidden="true">
              S
            </span>
            <span className="brand__text">
              <span className="brand__name">Shortlist</span>
              <span className="brand__tagline">Open roles & candidate portal</span>
            </span>
          </Link>
          <nav className="row row--wrap" aria-label="Candidate navigation" style={{ gap: 10 }}>
            <NavLink
              to="/"
              end
              className={({ isActive }) =>
                `public-header__recruiter ${isActive ? 'public-header__recruiter--active' : ''}`.trim()
              }
            >
              <Icon name="briefcase" size="sm" />
              <span>Browse jobs</span>
            </NavLink>
            <NavLink
              to="/status"
              className={({ isActive }) =>
                `public-header__recruiter ${isActive ? 'public-header__recruiter--active' : ''}`.trim()
              }
            >
              <Icon name="search" size="sm" />
              <span>{recentCount > 0 ? `Track status (${recentCount})` : 'Track status'}</span>
            </NavLink>
            <Link to={isAdmin ? '/admin' : '/admin/login'} className="public-header__recruiter">
              <Icon name="lock" size="sm" />
              <span>{isAdmin ? 'Admin console' : 'Admin login'}</span>
              <Icon name="arrow-right" size="sm" />
            </Link>
          </nav>
        </div>
      </header>
      <main className="public-main" id="public-main">
        <Outlet />
      </main>
      <footer className="public-footer">
        <div className="public-footer__inner">
          <span>© {year} Shortlist · Smart Hiring Platform</span>
          <span className="public-footer__note">
            <Icon name="shield" size="sm" /> Applications are scored consistently and reviewed on merit.
          </span>
        </div>
      </footer>
    </div>
  );
}
