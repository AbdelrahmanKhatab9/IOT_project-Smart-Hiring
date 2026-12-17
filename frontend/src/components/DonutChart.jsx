import { formatNumber, formatPercent } from '../utils/format';

export const DONUT_COLORS = [
  '#6366f1',
  '#14b8a6',
  '#f59e0b',
  '#ec4899',
  '#0ea5e9',
  '#8b5cf6',
  '#f43f5e',
];

export default function DonutChart({
  data = [],
  size = 148,
  thickness = 18,
  centerLabel = 'Total',
  centerValue,
  emptyLabel = 'No data yet',
  ariaLabel = 'Distribution',
}) {
  const entries = (Array.isArray(data) ? data : []).map((item, index) => ({
    label: String(item?.label ?? ''),
    value: Math.max(0, Number(item?.value) || 0),
    color: item?.color || DONUT_COLORS[index % DONUT_COLORS.length],
  }));
  const total = entries.reduce((sum, item) => sum + item.value, 0);
  const radius = (size - thickness) / 2;
  const circumference = 2 * Math.PI * radius;
  let cursor = 0;

  return (
    <div className="donut">
      <div className="donut__figure" style={{ width: size, height: size }}>
        <svg
          width={size}
          height={size}
          viewBox={`0 0 ${size} ${size}`}
          role="img"
          aria-label={`${ariaLabel}: ${
            total > 0
              ? entries.map((item) => `${item.label} ${item.value}`).join(', ')
              : emptyLabel
          }`}
        >
          <circle
            cx={size / 2}
            cy={size / 2}
            r={radius}
            fill="none"
            stroke="var(--slate-100)"
            strokeWidth={thickness}
          />
          {total > 0 ? (
            <g transform={`rotate(-90 ${size / 2} ${size / 2})`}>
              {entries
                .filter((item) => item.value > 0)
                .map((item) => {
                  const arc = (item.value / total) * circumference;
                  const dash = Math.max(0, arc - 1.5);
                  const offset = cursor;
                  cursor += arc;
                  return (
                    <circle
                      key={item.label}
                      cx={size / 2}
                      cy={size / 2}
                      r={radius}
                      fill="none"
                      stroke={item.color}
                      strokeWidth={thickness}
                      strokeDasharray={`${dash} ${circumference}`}
                      strokeDashoffset={-offset}
                      strokeLinecap="butt"
                    >
                      <title>{`${item.label}: ${item.value}`}</title>
                    </circle>
                  );
                })}
            </g>
          ) : null}
        </svg>
        <div className="donut__center">
          <span className="donut__center-value">
            {centerValue ?? (total > 0 ? formatNumber(total) : '0')}
          </span>
          <span className="donut__center-label">{centerLabel}</span>
        </div>
      </div>
      <div className="donut__legend">
        {entries.length === 0 ? (
          <span className="skills__empty">{emptyLabel}</span>
        ) : (
          entries.map((item) => (
            <div className="donut__legend-item" key={item.label}>
              <span
                className="donut__swatch"
                style={{ background: item.color }}
                aria-hidden="true"
              />
              <span className="donut__legend-label" title={item.label}>
                {item.label}
              </span>
              <span className="donut__legend-value">
                {formatNumber(item.value)}
                {total > 0 ? (
                  <span className="muted" style={{ fontWeight: 500, marginLeft: 5 }}>
                    {formatPercent((item.value / total) * 100)}
                  </span>
                ) : null}
              </span>
            </div>
          ))
        )}
      </div>
    </div>
  );
}
