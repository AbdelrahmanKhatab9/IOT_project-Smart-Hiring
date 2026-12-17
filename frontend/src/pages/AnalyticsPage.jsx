import { useMemo } from 'react';
import { useOutletContext } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import DonutChart from '../components/DonutChart';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import MiniBarChart from '../components/MiniBarChart';
import ScoreBar from '../components/ScoreBar';
import Skeleton from '../components/Skeleton';
import StatCard from '../components/StatCard';
import { useApi } from '../hooks/useApi';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { getJobAnalytics, getJobStats } from '../services/analytics';
import { DECISIONS, DECISION_LABELS } from '../utils/constants';
import { formatNumber, formatPercent, formatScore, titleCase } from '../utils/format';

const LIVE_TYPES = ['STATS', 'APPLICATION_SCORED', 'DECISION_CHANGED', 'RESCORE_COMPLETED'];

const FUNNEL_STEPS = [
  { key: 'applied', label: 'Applied', tone: 'indigo' },
  { key: 'scored', label: 'Scored', tone: 'teal' },
  { key: 'shortlisted', label: 'Shortlisted', tone: 'warning' },
  { key: 'hired', label: 'Hired', tone: 'success' },
];

export default function AnalyticsPage() {
  const { job, lastEvent } = useOutletContext();
  const revision = useLiveRefresh(lastEvent, LIVE_TYPES, { delay: 700 });

  const analyticsApi = useApi(
    ({ signal }) => getJobAnalytics(job.job_id, { signal }),
    [job.job_id, revision],
  );
  const statsApi = useApi(
    ({ signal }) => getJobStats(job.job_id, { signal }),
    [job.job_id, revision],
  );

  const analytics = analyticsApi.data;
  const stats = statsApi.data;
  const loading = analyticsApi.loading && !analytics;

  const histogram = useMemo(() => {
    const entries = Object.entries(analytics?.score_histogram || {});
    return entries
      .map(([bucket, count]) => {
        const index = Number(bucket);
        const start = Number.isFinite(index) ? index * 10 : 0;
        return { label: `${start}–${start + 10}`, value: count, sort: start };
      })
      .sort((a, b) => a.sort - b.sort);
  }, [analytics?.score_histogram]);

  const skills = useMemo(() => {
    return Object.entries(analytics?.skills || {})
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count)
      .slice(0, 8);
  }, [analytics?.skills]);

  const education = useMemo(() => {
    return Object.entries(analytics?.education_mix || {})
      .map(([level, count]) => ({ label: titleCase(level), value: count }))
      .filter((item) => item.value > 0);
  }, [analytics?.education_mix]);

  const decisions = useMemo(() => {
    const source = stats?.decisions || {};
    return DECISIONS.map((key) => ({
      key,
      label: DECISION_LABELS[key],
      value: source[key] || 0,
    }));
  }, [stats?.decisions]);

  const funnel = analytics?.funnel || { applied: 0, scored: 0, shortlisted: 0, hired: 0 };
  const maxSkill = Math.max(1, ...skills.map((item) => item.count));
  const totalDecisions = decisions.reduce((sum, item) => sum + item.value, 0);

  if (analyticsApi.error) {
    return (
      <Card>
        <ErrorState error={analyticsApi.error} onRetry={() => analyticsApi.refresh()} title="Analytics unavailable" />
      </Card>
    );
  }

  if (!loading && !analytics?.funnel?.applied && !stats?.applications?.total) {
    return (
      <Card>
        <EmptyState
          icon="bar-chart"
          title="Analytics will appear after the first application"
          description="Funnel, score distribution and skill coverage are calculated from scored applications."
          action={
            <Button variant="secondary" size="sm" to={`/apply/${job.job_id}`} target="_blank" rel="noreferrer">
              Open apply page
            </Button>
          }
        />
      </Card>
    );
  }

  return (
    <div className="page-stack">
      <div className="page-heading-row">
        <div>
          <h2 className="section-title">Hiring analytics</h2>
          <p className="muted">
            Live funnel, score distribution and skill coverage for {job.title}.
          </p>
        </div>
        <Button
          variant="secondary"
          size="sm"
          icon="refresh"
          onClick={() => {
            analyticsApi.refresh({ silent: true });
            statsApi.refresh({ silent: true });
          }}
          loading={analyticsApi.refreshing || statsApi.refreshing}
        >
          Refresh
        </Button>
      </div>

      <div className="stat-grid">
        <StatCard
          label="Applications"
          value={funnel.applied || stats?.applications.total}
          hint="Total received"
          icon="users"
          tone="indigo"
          loading={loading}
        />
        <StatCard
          label="Scored"
          value={funnel.scored}
          hint={
            funnel.applied
              ? `${formatPercent((funnel.scored / funnel.applied) * 100, 0)} of applicants`
              : 'Awaiting applications'
          }
          icon="award"
          tone="teal"
          loading={loading}
        />
        <StatCard
          label="Average score"
          value={analytics?.average_score}
          format="score"
          hint={`Median ${analytics?.median_score != null ? formatScore(analytics.median_score) : '—'}`}
          icon="target"
          tone="success"
          loading={loading}
        />
        <StatCard
          label="Knocked out"
          value={stats?.knocked_out}
          hint="Missing a must-have skill"
          icon="shield"
          tone={stats?.knocked_out ? 'danger' : 'neutral'}
          loading={loading}
        />
      </div>

      <div className="analytics-grid">
        <Card title="Hiring funnel" subtitle="From application to hire">
          {loading ? (
            <div className="stack">
              {[0, 1, 2, 3].map((index) => (
                <Skeleton key={index} height={28} radius={8} />
              ))}
            </div>
          ) : (
            <div className="stack">
              {FUNNEL_STEPS.map((step) => {
                const value = funnel[step.key] || 0;
                const percent = funnel.applied ? (value / funnel.applied) * 100 : 0;
                return (
                  <div key={step.key} className="funnel-step">
                    <div className="row row--between">
                      <span className="funnel-step__label">{step.label}</span>
                      <span className="funnel-step__value">
                        {formatNumber(value)}
                        <span className="muted"> · {formatPercent(percent, 0)}</span>
                      </span>
                    </div>
                    <ScoreBar value={percent} showValue={false} tone={step.tone} />
                  </div>
                );
              })}
            </div>
          )}
        </Card>

        <Card title="Decision pipeline" subtitle="Recruiter outcomes">
          {loading ? (
            <Skeleton width="100%" height={220} radius={14} />
          ) : totalDecisions === 0 ? (
            <EmptyState compact icon="check-circle" title="No decisions yet" description="Shortlist or reject candidates to populate this chart." />
          ) : (
            <div className="stack">
              {decisions.map((item) => (
                <div key={item.key} className="decision-stat">
                  <span className={`decision-dot decision-dot--${item.key.toLowerCase()}`} />
                  <span className="decision-stat__label">{item.label}</span>
                  <span className="decision-stat__value">{formatNumber(item.value)}</span>
                  <span className="decision-stat__percent">
                    {formatPercent((item.value / Math.max(1, totalDecisions)) * 100, 0)}
                  </span>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card
          title="Score distribution"
          subtitle="How applications spread across score bands"
          className="analytics-card--wide"
        >
          {loading ? (
            <Skeleton width="100%" height={190} radius={12} />
          ) : (
            <MiniBarChart
              data={histogram}
              height={190}
              highlightMax
              ariaLabel="Score distribution"
              emptyLabel="No scored applications yet"
            />
          )}
        </Card>

        <Card title="Education mix" subtitle="Candidate degree levels">
          {loading ? (
            <Skeleton width="100%" height={190} radius={12} />
          ) : (
            <DonutChart
              data={education}
              centerLabel="Candidates"
              ariaLabel="Education mix"
              emptyLabel="No education data yet"
            />
          )}
        </Card>

        <Card title="Top skills" subtitle="Most common skills among applicants">
          {loading ? (
            <div className="stack">
              {[0, 1, 2, 3, 4].map((index) => (
                <Skeleton key={index} height={22} radius={8} />
              ))}
            </div>
          ) : skills.length === 0 ? (
            <p className="muted">No skill data yet.</p>
          ) : (
            <div className="skill-bars">
              {skills.map((item) => (
                <div key={item.name} className="skill-bars__row">
                  <span className="skill-bars__name">{item.name}</span>
                  <div className="skill-bars__track">
                    <div
                      className="skill-bars__fill"
                      style={{ width: `${(item.count / maxSkill) * 100}%` }}
                    />
                  </div>
                  <span className="skill-bars__count">{formatNumber(item.count)}</span>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>

      <div className="alert alert--info">
        <span className="alert__icon" aria-hidden="true">
          <Icon name="info" size="sm" />
        </span>
        <div className="alert__body">
          <div className="alert__title">Analytics update automatically</div>
          The numbers refresh whenever the worker scores an application or a recruiter records a
          decision. Use the live dashboard for the raw event feed.
        </div>
      </div>
    </div>
  );
}
