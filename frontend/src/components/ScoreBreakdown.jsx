import { DEFAULT_WEIGHTS, WEIGHT_FIELDS } from '../utils/constants';
import { formatPercent, formatScore } from '../utils/format';
import ScoreBar from './ScoreBar';

export default function ScoreBreakdown({ breakdown, score, weights: fallbackWeights, compact = false }) {
  if (!breakdown) {
    return (
      <div className="alert alert--info">
        <div className="alert__body">
          <div className="alert__title">Breakdown not available yet</div>
          The candidate has not been scored, or the scoring service has not returned component
          details.
        </div>
      </div>
    );
  }

  const weights = breakdown.weights || fallbackWeights || DEFAULT_WEIGHTS;
  const finalScore = breakdown.final_score ?? score ?? 0;

  return (
    <div className="score-breakdown">
      <div className="score-breakdown__summary">
        <div>
          <div className="score-breakdown__summary-label">Final score</div>
          <div className="score-breakdown__summary-hint">
            Weighted across skills, experience, education and CV similarity
          </div>
        </div>
        <div className="score-breakdown__final">
          {formatScore(finalScore)}
          <small>/100</small>
        </div>
      </div>

      <div className="score-breakdown__list">
        {WEIGHT_FIELDS.map((field) => {
          const rawValue = Number(breakdown[field.key] ?? 0);
          const percent = Math.max(0, Math.min(1, rawValue)) * 100;
          const weight = Number(weights?.[field.key] ?? 0);
          const contribution = (rawValue * weight * 100).toFixed(1);
          return (
            <div key={field.key} className="score-breakdown__item">
              <div className="score-breakdown__meta">
                <span className="score-breakdown__name">{field.label}</span>
                <span className="score-breakdown__weight">
                  {formatPercent(weight * 100)} weight
                </span>
              </div>
              <ScoreBar value={percent} showValue={false} size="sm" />
              <div className="score-breakdown__values">
                <span>
                  Match <strong>{formatPercent(percent)}</strong>
                  {!compact ? <> · contributes {contribution} pts</> : null}
                </span>
                <span>{field.description}</span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
