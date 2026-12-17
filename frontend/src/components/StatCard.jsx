import Icon from './Icon';
import Skeleton from './Skeleton';
import { formatCompact, formatNumber, formatPercent, formatScore } from '../utils/format';

function formatValue(value, format) {
  if (value === null || value === undefined) return '—';
  switch (format) {
    case 'score':
      return formatScore(value);
    case 'percent':
      return formatPercent(value, 0);
    case 'compact':
      return formatCompact(value);
    case 'text':
      return value;
    default:
      return typeof value === 'number' ? formatNumber(value) : value;
  }
}

export default function StatCard({
  label,
  value,
  hint,
  icon = 'activity',
  tone = 'indigo',
  format = 'number',
  loading = false,
}) {
  return (
    <div className={`stat-card stat-card--${tone}`}>
      <div className="stat-card__top">
        <span className="stat-card__label">{label}</span>
        <span className="stat-card__icon" aria-hidden="true">
          <Icon name={icon} />
        </span>
      </div>
      {loading ? (
        <Skeleton width="58%" height={32} radius={8} />
      ) : (
        <div className="stat-card__value">{formatValue(value, format)}</div>
      )}
      {hint ? <div className="stat-card__hint">{hint}</div> : null}
    </div>
  );
}
