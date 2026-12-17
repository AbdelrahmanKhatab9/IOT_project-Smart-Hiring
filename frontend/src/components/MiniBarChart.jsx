import { useId } from 'react';
import { formatNumber } from '../utils/format';

export default function MiniBarChart({
  data = [],
  height = 160,
  variant = 'bars',
  showValues = true,
  showLabels = true,
  emptyLabel = 'No data yet',
  highlightMax = false,
  formatValue = formatNumber,
  ariaLabel = 'Chart',
}) {
  const gradientId = `spark-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`;
  const points = (Array.isArray(data) ? data : [])
    .map((item) => ({
      label: String(item?.label ?? ''),
      value: Number(item?.value),
    }))
    .filter((item) => Number.isFinite(item.value));

  if (points.length === 0) {
    return <div className="mini-chart__empty">{emptyLabel}</div>;
  }

  const description = `${ariaLabel}: ${points
    .map((item) => `${item.label} ${formatValue(item.value)}`)
    .join(', ')}`;

  if (variant === 'sparkline') {
    const max = Math.max(...points.map((item) => item.value), 1);
    const step = points.length > 1 ? 100 / (points.length - 1) : 0;
    const coords = points.map((item, index) => {
      const x = points.length === 1 ? 50 : index * step;
      const y = 30 - (item.value / max) * 26;
      return `${x.toFixed(2)},${y.toFixed(2)}`;
    });
    const line = `M${coords.join(' L')}`;
    const area = `M0,34 L${coords.join(' L')} L100,34 Z`;

    return (
      <div className="mini-chart" aria-hidden="true">
        <svg
          className="mini-chart__spark"
          viewBox="0 0 100 34"
          preserveAspectRatio="none"
          style={{ height }}
          role="img"
          aria-label={description}
        >
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="rgba(99, 102, 241, 0.26)" />
              <stop offset="100%" stopColor="rgba(99, 102, 241, 0)" />
            </linearGradient>
          </defs>
          <path d={area} fill={`url(#${gradientId})`} />
          <path
            d={line}
            className="mini-chart__spark-line"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
        {showLabels ? (
          <div className="mini-chart__spark-labels">
            <span>{points[0].label}</span>
            <span>{points[points.length - 1].label}</span>
          </div>
        ) : null}
      </div>
    );
  }

  const max = Math.max(...points.map((item) => item.value), 1);
  const plotHeight = Math.max(30, height - (showValues ? 24 : 6));
  const highest = points.reduce(
    (best, item, index) => (item.value > points[best].value ? index : best),
    0,
  );

  return (
    <div className="mini-chart" aria-hidden="true">
      <div className="mini-chart__bars" style={{ height }}>
        {points.map((item, index) => {
          const barHeight = Math.max(item.value > 0 ? 3 : 2, (item.value / max) * plotHeight);
          const isHighlight = highlightMax && index === highest && item.value > 0;
          return (
            <div className="mini-chart__column" key={`${item.label}-${index}`} title={`${item.label}: ${formatValue(item.value)}`}>
              {showValues ? (
                <span className="mini-chart__value">
                  {item.value > 0 ? formatValue(item.value) : ''}
                </span>
              ) : null}
              <div
                className={`mini-chart__bar ${item.value === 0 ? 'mini-chart__bar--muted' : ''} ${isHighlight ? 'mini-chart__bar--highlight' : ''}`.trim()}
                style={{ height: barHeight, maxWidth: 48 }}
              />
            </div>
          );
        })}
      </div>
      {showLabels ? (
        <div className="mini-chart__axis" aria-hidden="true">
          {points.map((item, index) => (
            <span className="mini-chart__label" key={`${item.label}-axis-${index}`} title={item.label}>
              {item.label}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  );
}
