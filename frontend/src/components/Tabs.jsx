import { NavLink } from 'react-router-dom';
import Icon from './Icon';

export default function Tabs({ items, ariaLabel = 'Sections', className = '' }) {
  return (
    <nav className={`tabs ${className}`.trim()} aria-label={ariaLabel}>
      <div className="tabs__list">
        {items.map((item) => {
          const content = (
            <>
              {item.icon ? <Icon name={item.icon} /> : null}
              <span>{item.label}</span>
              {item.badge !== undefined && item.badge !== null ? (
                <span className="tabs__badge">{item.badge}</span>
              ) : null}
            </>
          );
          if (item.to) {
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  `tabs__link ${isActive ? 'tabs__link--active' : ''}`.trim()
                }
              >
                {content}
              </NavLink>
            );
          }
          return (
            <button
              key={item.label}
              type="button"
              className={`tabs__link ${item.active ? 'tabs__link--active' : ''}`.trim()}
              onClick={item.onClick}
              aria-current={item.active ? 'page' : undefined}
            >
              {content}
            </button>
          );
        })}
      </div>
    </nav>
  );
}
