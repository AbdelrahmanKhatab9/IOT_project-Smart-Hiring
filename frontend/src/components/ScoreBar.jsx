import { clamp, formatScore, scoreTone } from '../utils/format';

export default function ScoreBar({
  value = 0,
  label,
  showValue = true,
  tone,
  size = 'md',
  className = '',
}) {
  const numeric = Number(value);
  const safeValue = Number.isFinite(numeric) ? clamp(numeric, 0, 100) : 0;
  const resolvedTone = tone || scoreTone(safeValue);
  return (
    <div
      className={`score-bar score-bar--${resolvedTone} ${size === 'sm' ? 'score-bar--sm' : ''} ${className}`.trim()}
      role="progressbar"
      aria-valuenow={Math.round(safeValue)}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label={label || 'Score'}
    >
      {label || showValue ? (
        <div className="score-bar__meta">
          {label ? <span className="score-bar__label">{label}</span> : <span />}
          {showValue ? (
            <span className="score-bar__value">{formatScore(safeValue)}%</span>
          ) : null}
        </div>
      ) : null}
      <div className="score-bar__track">
        <div className="score-bar__fill" style={{ width: `${safeValue}%` }} />
      </div>
    </div>
  );
}
