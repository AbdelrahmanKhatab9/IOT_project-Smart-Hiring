import { useMemo } from 'react';
import { Link, useOutletContext, useSearchParams } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import ScoreBar from '../components/ScoreBar';
import ScoreBreakdown from '../components/ScoreBreakdown';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import { DecisionBadge } from '../components/Badge';
import { useApi } from '../hooks/useApi';
import { compareApplications } from '../services/applications';
import { candidateName, formatScore, titleCase } from '../utils/format';

export default function CandidateComparePage() {
  const { job } = useOutletContext();
  const [searchParams] = useSearchParams();

  const ids = useMemo(() => {
    const raw = searchParams.get('ids') || '';
    return raw
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
      .slice(0, 5);
  }, [searchParams]);

  const compareApi = useApi(
    ({ signal }) => compareApplications(job.job_id, ids, { signal }),
    [job.job_id, ids.join(',')],
    { enabled: ids.length >= 2 },
  );

  const candidates = compareApi.data?.candidates || [];
  const topScore = useMemo(() => {
    const scores = candidates.map((c) => c.score).filter((v) => typeof v === 'number');
    return scores.length > 0 ? Math.max(...scores) : null;
  }, [candidates]);

  if (ids.length < 2) {
    return (
      <Card>
        <EmptyState
          icon="users"
          title="Select at least 2 candidates to compare"
          description="Use the checkboxes on the Leaderboard or Applications tab to pick 2 to 5 candidates for a side-by-side comparison."
          action={
            <div className="row">
              <Button variant="primary" size="sm" to={`/admin/jobs/${job.job_id}/leaderboard`}>
                Open Leaderboard
              </Button>
              <Button variant="secondary" size="sm" to={`/admin/jobs/${job.job_id}/applications`}>
                Open Applications
              </Button>
            </div>
          }
        />
      </Card>
    );
  }

  if (compareApi.loading && !compareApi.data) {
    return (
      <Card>
        <div className="stack stack--md">
          <Skeleton width="40%" height={24} />
          <Skeleton width="100%" height={260} radius={12} />
        </div>
      </Card>
    );
  }

  if (compareApi.error) {
    return (
      <Card>
        <ErrorState error={compareApi.error} onRetry={() => compareApi.refresh()} />
      </Card>
    );
  }

  const data = compareApi.data;
  const colTemplate = `180px repeat(${candidates.length}, minmax(220px, 1fr))`;

  return (
    <div className="page-stack">
      <div className="row row--between">
        <div>
          <h2 style={{ margin: 0 }}>Side-by-side candidate comparison</h2>
          <p className="muted" style={{ margin: '4px 0 0' }}>
            Comparing {candidates.length} candidates against {data.job_title || job.title} requirements
            (min {data.min_years_experience} yrs · {titleCase(data.min_education)}).
          </p>
        </div>
        <Button variant="ghost" size="sm" icon="arrow-left" to={`/admin/jobs/${job.job_id}/leaderboard`}>
          Back to leaderboard
        </Button>
      </div>

      <Card flush>
        <div style={{ overflowX: 'auto', padding: 'var(--space-4)' }}>
          <div style={{ display: 'grid', gridTemplateColumns: colTemplate, gap: 16, minWidth: 640 }}>
            <div className="detail-section__label" style={{ alignSelf: 'center' }}>Candidate</div>
            {candidates.map((cand) => (
              <div
                key={cand.application_id}
                style={{
                  padding: 12,
                  borderRadius: 'var(--radius-md)',
                  border:
                    topScore != null && cand.score === topScore
                      ? '2px solid var(--accent)'
                      : '1px solid var(--border-subtle)',
                  background: 'var(--surface-1)',
                }}
              >
                <div className="row" style={{ gap: 10, alignItems: 'center' }}>
                  <Avatar name={cand.name} hidden={data.blind_review || !cand.name} />
                  <div className="grow">
                    <Link
                      to={`/admin/jobs/${job.job_id}/applications/${cand.application_id}`}
                      style={{ fontWeight: 700, textDecoration: 'none', color: 'inherit' }}
                    >
                      {candidateName(cand, data.blind_review)}
                    </Link>
                    <div className="muted mono" style={{ fontSize: '0.74rem' }}>
                      {cand.application_id}
                    </div>
                  </div>
                </div>
                <div className="row" style={{ marginTop: 10, gap: 8, flexWrap: 'wrap' }}>
                  <DecisionBadge value={cand.decision} />
                  {cand.knocked_out ? (
                    <span className="badge badge--danger">Knocked out</span>
                  ) : null}
                  {topScore != null && cand.score === topScore ? (
                    <span className="badge badge--success">Highest ATS</span>
                  ) : null}
                </div>
              </div>
            ))}

            <div className="detail-section__label">Overall ATS Score</div>
            {candidates.map((cand) => (
              <div key={`${cand.application_id}-score`}>
                <div style={{ fontSize: '1.45rem', fontWeight: 700, marginBottom: 6 }}>
                  {formatScore(cand.score)} <span className="muted" style={{ fontSize: '0.85rem' }}>/ 100</span>
                </div>
                <ScoreBar value={cand.score || 0} showValue={false} size="sm" />
              </div>
            ))}

            <div className="detail-section__label">Experience</div>
            {candidates.map((cand) => {
              const meetsExp = cand.years_experience >= data.min_years_experience;
              return (
                <div key={`${cand.application_id}-exp`}>
                  <strong>{cand.years_experience} yrs</strong>{' '}
                  <span className="muted" style={{ fontSize: '0.8rem' }}>
                    ({meetsExp ? 'meets requirement' : `below ${data.min_years_experience} yrs`})
                  </span>
                </div>
              );
            })}

            <div className="detail-section__label">Education</div>
            {candidates.map((cand) => (
              <div key={`${cand.application_id}-edu`}>
                <strong>{titleCase(cand.education)}</strong>
              </div>
            ))}

            <div className="detail-section__label">Required skills matched</div>
            {candidates.map((cand) => (
              <div key={`${cand.application_id}-matched`}>
                <SkillChips
                  skills={cand.matched_skills}
                  tone="matched"
                  emptyLabel="None matched"
                />
              </div>
            ))}

            <div className="detail-section__label">Missing required skills</div>
            {candidates.map((cand) => (
              <div key={`${cand.application_id}-missing`}>
                <SkillChips
                  skills={cand.missing_skills}
                  tone="missing"
                  emptyLabel="All required skills matched"
                />
              </div>
            ))}

            <div className="detail-section__label">Scoring breakdown</div>
            {candidates.map((cand) => (
              <div key={`${cand.application_id}-breakdown`}>
                <ScoreBreakdown breakdown={cand.breakdown} />
              </div>
            ))}
          </div>
        </div>
      </Card>
    </div>
  );
}
