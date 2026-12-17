import { Link, useOutletContext } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import { DecisionBadge } from '../components/Badge';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import ScoreBar from '../components/ScoreBar';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import StatCard from '../components/StatCard';
import { DECISIONS, DECISION_LABELS, WEIGHT_FIELDS } from '../utils/constants';
import { useApi } from '../hooks/useApi';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { getJobStats } from '../services/analytics';
import { getLeaderboard } from '../services/applications';
import {
  candidateName,
  formatDate,
  formatNumber,
  formatPercent,
  formatRelative,
  formatScore,
  titleCase,
} from '../utils/format';

const LIVE_TYPES = [
  'STATS',
  'APPLICATION_SCORED',
  'TOP_CHANGED',
  'DECISION_CHANGED',
  'RESCORE_COMPLETED',
  'JOB_CLOSED',
];

export default function JobOverviewPage() {
  const { job, streamStatus, lastEvent } = useOutletContext();
  const revision = useLiveRefresh(lastEvent, LIVE_TYPES, { delay: 500 });

  const statsApi = useApi(
    ({ signal }) => getJobStats(job.job_id, { signal }),
    [job.job_id, revision],
  );
  const boardApi = useApi(
    ({ signal }) => getLeaderboard(job.job_id, { limit: 5 }, { signal }),
    [job.job_id, revision],
  );

  const stats = statsApi.data;
  const applications = stats?.applications || {
    total: job.applications_count,
    queued: 0,
    scored: 0,
    failed: 0,
  };
  const completion =
    applications.total > 0 ? (applications.scored / applications.total) * 100 : 0;
  const decisions = stats?.decisions || { NEW: 0, SHORTLISTED: 0, REJECTED: 0, HIRED: 0 };
  const decidedTotal = DECISIONS.reduce((sum, key) => sum + (decisions[key] || 0), 0);
  const top = boardApi.data?.items || [];
  const updatedAt = stats?.updated_at || boardApi.data?.updated_at;

  return (
    <div className="page-stack">
      <div className="live-strip" aria-live="polite">
        <span className="live-strip__left">
          <Icon name="activity" size="sm" />
          {streamStatus === 'live' ? 'Live job feed connected' : 'Live updates reconnecting'}
        </span>
        {updatedAt ? <span className="live-strip__right">Updated {formatRelative(updatedAt)}</span> : null}
      </div>

      <div className="stat-grid">
        <StatCard
          label="Applications"
          value={applications.total}
          hint={`${formatNumber(decidedTotal)} reviewed`}
          icon="users"
          tone="indigo"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Awaiting scoring"
          value={applications.queued}
          hint={applications.queued ? 'Worker queue in progress' : 'Queue is clear'}
          icon="clock"
          tone="warning"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Scored"
          value={applications.scored}
          hint={`${formatPercent(completion, 0)} complete${stats?.average_score != null ? ` · avg ${formatScore(stats.average_score)}` : ''}`}
          icon="award"
          tone="success"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Knocked out"
          value={stats?.knocked_out}
          hint="Missing a must-have skill"
          icon="shield"
          tone={stats?.knocked_out ? 'danger' : 'neutral'}
          loading={statsApi.loading && !stats}
        />
      </div>

      <div className="overview-grid">
        <div className="page-stack page-stack--tight">
          <Card
            title="Scoring progress"
            subtitle="Worker throughput and recruiter decisions for this role"
            actions={
              statsApi.refreshing ? (
                <span className="muted" style={{ fontSize: '0.75rem' }}>Updating…</span>
              ) : null
            }
          >
            {statsApi.error ? (
              <ErrorState error={statsApi.error} compact onRetry={() => statsApi.refresh()} />
            ) : statsApi.loading && !stats ? (
              <div className="stack">
                <Skeleton width="100%" height={12} />
                <Skeleton width="70%" height={12} />
                <Skeleton width="88%" height={12} />
              </div>
            ) : (
              <>
                <div className="progress-line">
                  <div className="row row--between">
                    <span className="progress-line__label">Scored by the engine</span>
                    <span className="progress-line__value">{formatPercent(completion, 1)}</span>
                  </div>
                  <div className="progress" role="progressbar" aria-valuenow={Math.round(completion)} aria-valuemin={0} aria-valuemax={100} aria-label="Scoring completion">
                    <div className="progress__bar progress__bar--success" style={{ width: `${Math.min(100, completion)}%` }} />
                  </div>
                  <div className="processing-counters">
                    <span><strong>{formatNumber(applications.scored)}</strong> scored</span>
                    <span><strong>{formatNumber(applications.queued)}</strong> queued</span>
                    <span className={applications.failed ? 'text-danger' : ''}>
                      <strong>{formatNumber(applications.failed)}</strong> failed
                    </span>
                    {stats?.knocked_out ? (
                      <span><strong>{formatNumber(stats.knocked_out)}</strong> knocked out</span>
                    ) : null}
                  </div>
                </div>

                <div className="decision-block">
                  <div className="row row--between">
                    <span className="progress-line__label">Decision pipeline</span>
                    <span className="muted" style={{ fontSize: '0.78rem' }}>
                      {formatNumber(decidedTotal)} in pipeline
                    </span>
                  </div>
                  <div
                    className="decision-split"
                    role="img"
                    aria-label={DECISIONS.map((key) => `${DECISION_LABELS[key]}: ${decisions[key] || 0}`).join(', ')}
                  >
                    {DECISIONS.map((key) =>
                      decisions[key] > 0 ? (
                        <span
                          key={key}
                          className={`decision-split__part decision-split__part--${key.toLowerCase()}`}
                          style={{ width: `${((decisions[key] || 0) / Math.max(1, decidedTotal)) * 100}%` }}
                          title={`${DECISION_LABELS[key]}: ${decisions[key]}`}
                        />
                      ) : null,
                    )}
                  </div>
                  <div className="decision-legend">
                    {DECISIONS.map((key) => (
                      <span key={key} className="decision-legend__item">
                        <span className={`decision-dot decision-dot--${key.toLowerCase()}`} />
                        {DECISION_LABELS[key]}
                        <strong>{formatNumber(decisions[key] || 0)}</strong>
                      </span>
                    ))}
                  </div>
                </div>
              </>
            )}
          </Card>

          <Card
            title="Top candidates"
            subtitle="Live ranking from the current scores"
            actions={
              <Button variant="ghost" size="sm" iconRight="arrow-right" to={`/admin/jobs/${job.job_id}/leaderboard`}>
                Full leaderboard
              </Button>
            }
            flush
          >
            {boardApi.error ? (
              <ErrorState error={boardApi.error} compact onRetry={() => boardApi.refresh()} />
            ) : boardApi.loading && !boardApi.data ? (
              <div className="top-list">
                {[0, 1, 2, 3, 4].map((index) => (
                  <div className="top-row" key={index}>
                    <Skeleton circle width={30} height={30} />
                    <Skeleton width="38%" height={13} />
                    <Skeleton width="18%" height={13} />
                  </div>
                ))}
              </div>
            ) : top.length === 0 ? (
              <EmptyState
                compact
                icon="trophy"
                title="No scored candidates yet"
                description="The top five will appear as soon as the worker scores the first applications."
                action={
                  <Button variant="secondary" size="sm" to={`/apply/${job.job_id}`} target="_blank" rel="noreferrer">
                    Open apply page
                  </Button>
                }
              />
            ) : (
              <div className="top-list">
                {top.map((item) => (
                  <Link
                    key={item.application_id}
                    to={`/admin/jobs/${job.job_id}/applications/${item.application_id}`}
                    className="top-row top-row--link"
                  >
                    <span className={`rank-medal rank-medal--${item.rank <= 3 ? item.rank : 'plain'}`}>
                      {item.rank}
                    </span>
                    <Avatar name={item.name} hidden={job.blind_review || !item.name} size="sm" />
                    <div className="top-row__identity">
                      <span className="top-row__name">{candidateName(item, job.blind_review)}</span>
                      <span className="top-row__sub">
                        {item.years_experience} yrs · {titleCase(item.education)}
                      </span>
                    </div>
                    <div className="top-row__score">
                      <span>{formatScore(item.score)}</span>
                      <ScoreBar value={item.score || 0} showValue={false} size="sm" />
                    </div>
                    <DecisionBadge value={item.decision} />
                  </Link>
                ))}
              </div>
            )}
          </Card>
        </div>

        <div className="page-stack page-stack--tight">
          <Card title="Role requirements" subtitle="What the scoring engine evaluates">
            <p className="role-description">{job.description}</p>
            <div className="detail-section">
              <span className="detail-section__label">Required skills</span>
              <SkillChips skills={job.required_skills} showWeight emptyLabel="None configured" />
            </div>
            <div className="detail-section">
              <span className="detail-section__label">Nice to have</span>
              <SkillChips skills={job.nice_to_have_skills} tone="nice" emptyLabel="None configured" />
            </div>
            <dl className="detail-list">
              <div>
                <dt>Minimum experience</dt>
                <dd>{job.min_years_experience} years</dd>
              </div>
              <div>
                <dt>Minimum education</dt>
                <dd>{titleCase(job.min_education)}</dd>
              </div>
              <div>
                <dt>Leaderboard size</dt>
                <dd>Top {job.top_n}</dd>
              </div>
              <div>
                <dt>Blind review</dt>
                <dd>{job.blind_review ? 'Enabled' : 'Disabled'}</dd>
              </div>
              <div>
                <dt>Closes</dt>
                <dd>{job.closes_at ? formatDate(job.closes_at) : 'No deadline'}</dd>
              </div>
              <div>
                <dt>Job version</dt>
                <dd>v{job.version}</dd>
              </div>
            </dl>
          </Card>

          <Card title="Scoring weights" subtitle="How the final score is composed">
            <div className="weight-list">
              {WEIGHT_FIELDS.map((field) => (
                <ScoreBar
                  key={field.key}
                  label={field.label}
                  value={(job.weights?.[field.key] || 0) * 100}
                />
              ))}
            </div>
            <p className="field__hint" style={{ marginTop: 12 }}>
              Weighted components are combined into a single 0–100 score. Must-have skill gaps
              knock a candidate out of the main leaderboard.
            </p>
          </Card>
        </div>
      </div>
    </div>
  );
}
