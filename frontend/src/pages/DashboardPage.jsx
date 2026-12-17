import { useEffect } from 'react';
import { Link } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import DonutChart from '../components/DonutChart';
import EmptyState from '../components/EmptyState';
import Icon from '../components/Icon';
import { JobStatusBadge } from '../components/Badge';
import PageHeader from '../components/PageHeader';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import StatCard from '../components/StatCard';
import { useApi } from '../hooks/useApi';
import { getGlobalStats } from '../services/analytics';
import { listJobs } from '../services/jobs';
import { EVENTS } from '../utils/events';
import { formatDuration, formatNumber, formatPercent, formatRelative } from '../utils/format';

export default function DashboardPage() {
  const statsApi = useApi(({ signal }) => getGlobalStats({ signal }), []);
  const jobsApi = useApi(({ signal }) => listJobs({ limit: 4 }, { signal }), []);

  const stats = statsApi.data;
  const jobs = jobsApi.data?.jobs || [];
  const totalApplications = stats?.applications || 0;
  const completion =
    totalApplications > 0 && stats ? (stats.scored / totalApplications) * 100 : 0;

  const refreshAll = () => {
    statsApi.refresh({ silent: true });
    jobsApi.refresh({ silent: true });
  };

  useEffect(() => {
    const onRefresh = () => refreshAll();
    const onVisibility = () => {
      if (document.visibilityState === 'visible') refreshAll();
    };
    window.addEventListener(EVENTS.jobsChanged, onRefresh);
    document.addEventListener('visibilitychange', onVisibility);
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') refreshAll();
    }, 15000);
    return () => {
      window.removeEventListener(EVENTS.jobsChanged, onRefresh);
      document.removeEventListener('visibilitychange', onVisibility);
      window.clearInterval(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const healthData = [
    { label: 'Scored', value: stats?.scored || 0, color: '#059669' },
    { label: 'Queued', value: stats?.queued || 0, color: '#d97706' },
    { label: 'Failed', value: stats?.failed || 0, color: '#dc2626' },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Overview"
        title="Hiring at a glance"
        description="A live view of your roles, incoming applications and the scoring engine."
        actions={
          <>
            <Button
              variant="secondary"
              icon="refresh"
              onClick={refreshAll}
              loading={statsApi.refreshing || jobsApi.refreshing}
            >
              Refresh
            </Button>
            <Button to="/admin/jobs?new=1" icon="plus">
              New job
            </Button>
          </>
        }
      />

      <section className="hero" aria-labelledby="hero-title">
        <div className="hero__content">
          <span className="hero__eyebrow">
            <Icon name="sparkles" size="sm" />
            Scoring engine
          </span>
          <h2 id="hero-title">Every CV ranked the moment it lands.</h2>
          <p>
            Shortlist scores skills, experience, education and CV similarity, then streams the
            leaderboard to your team in real time.
          </p>
          <div className="hero__actions">
            <Button to="/admin/jobs" variant="secondary" icon="briefcase">
              Browse roles
            </Button>
            <Button to="/admin/jobs?new=1" variant="primary" icon="plus">
              Create a role
            </Button>
          </div>
        </div>
        <div className="hero__panel">
          <div className="hero__metric">
            <span className="hero__metric-value">{formatPercent(completion, 0)}</span>
            <span className="hero__metric-label">of applications scored</span>
            <div className="hero__progress" role="progressbar" aria-valuenow={Math.round(completion)} aria-valuemin={0} aria-valuemax={100} aria-label="Scoring completion">
              <span style={{ width: `${Math.min(100, Math.max(0, completion))}%` }} />
            </div>
          </div>
          <div className="hero__split">
            <div>
              <span className="hero__split-value">{formatNumber(stats?.scored)}</span>
              <span className="hero__split-label">Scored</span>
            </div>
            <div>
              <span className="hero__split-value">{formatNumber(stats?.queued)}</span>
              <span className="hero__split-label">In queue</span>
            </div>
            <div>
              <span className="hero__split-value">{formatDuration(stats?.uptime_seconds)}</span>
              <span className="hero__split-label">API uptime</span>
            </div>
          </div>
        </div>
      </section>

      {statsApi.error || jobsApi.error ? (
        <div className="alert alert--danger" role="alert">
          <span className="alert__icon" aria-hidden="true">
            <Icon name={statsApi.error?.isNetworkError || jobsApi.error?.isNetworkError ? 'wifi' : 'alert-triangle'} size="sm" />
          </span>
          <div className="alert__body">
            <div className="alert__title">
              {statsApi.error?.isNetworkError || jobsApi.error?.isNetworkError
                ? 'Backend not reachable'
                : 'Some dashboard data could not load'}
            </div>
            {statsApi.error?.message || jobsApi.error?.message}
          </div>
          <Button variant="secondary" size="sm" icon="refresh" onClick={refreshAll}>
            Retry
          </Button>
        </div>
      ) : null}

      <div className="stat-grid">
        <StatCard
          label="Open roles"
          value={stats?.open_jobs}
          hint={stats ? `${formatNumber(stats.jobs)} roles in total` : 'Waiting for the API'}
          icon="briefcase"
          tone="indigo"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Applications"
          value={stats?.applications}
          hint={stats ? `${formatNumber(stats.queued)} awaiting scoring` : 'Waiting for the API'}
          icon="users"
          tone="teal"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Scored"
          value={stats?.scored}
          hint={stats ? `${formatPercent(completion, 0)} of the pipeline` : 'Waiting for the API'}
          icon="award"
          tone="success"
          loading={statsApi.loading && !stats}
        />
        <StatCard
          label="Scoring failures"
          value={stats?.failed}
          hint={stats?.failed ? 'Review failed CV extractions' : 'No failed applications'}
          icon="alert-triangle"
          tone={stats?.failed ? 'danger' : 'neutral'}
          loading={statsApi.loading && !stats}
        />
      </div>

      <div className="dashboard-grid">
        <div className="page-stack page-stack--tight">
          <div className="section-title">
            <div>
              <h2>Recent roles</h2>
              <p>The latest jobs in your workspace.</p>
            </div>
            <Button variant="ghost" size="sm" to="/admin/jobs" iconRight="arrow-right">
              All jobs
            </Button>
          </div>

          {jobsApi.loading && !jobsApi.data ? (
            <div className="job-grid">
              {[0, 1, 2, 3].map((index) => (
                <div className="job-card job-card--skeleton" key={index}>
                  <Skeleton width={60} height={22} />
                  <Skeleton width="75%" height={20} />
                  <Skeleton width="55%" height={12} />
                  <Skeleton width="100%" height={26} />
                  <Skeleton width="40%" height={12} />
                </div>
              ))}
            </div>
          ) : jobs.length === 0 ? (
            <Card>
              <EmptyState
                icon="briefcase"
                title="Your first role starts here"
                description="Create a job with the skills that matter. Applications will be scored and ranked automatically."
                action={
                  <Button to="/admin/jobs?new=1" icon="plus">
                    Create a job
                  </Button>
                }
              />
            </Card>
          ) : (
            <div className="job-grid">
              {jobs.map((job) => (
                <Link to={`/admin/jobs/${job.job_id}`} className="job-card" key={job.job_id}>
                  <div className="job-card__top">
                    <JobStatusBadge value={job.status} />
                    <span className="job-card__updated">{formatRelative(job.updated_at)}</span>
                  </div>
                  <h3 className="job-card__title">{job.title}</h3>
                  <p className="job-card__meta">
                    <Icon name="map-pin" size="sm" />
                    {job.location || 'Location flexible'}
                    {job.remote ? ' · Remote' : ''}
                  </p>
                  <SkillChips
                    skills={job.required_skills.map((skill) => skill.name)}
                    max={3}
                    emptyLabel="No required skills yet"
                  />
                  <div className="job-card__footer">
                    <span>
                      <Icon name="users" size="sm" /> {formatNumber(job.applications_count)} applicants
                    </span>
                    <span className="job-card__open">
                      Open <Icon name="arrow-right" size="sm" />
                    </span>
                  </div>
                </Link>
              ))}
            </div>
          )}
        </div>

        <div className="page-stack page-stack--tight">
          <Card
            title="Scoring health"
            subtitle="Across every role in this workspace"
            actions={statsApi.refreshing ? <span className="muted" style={{ fontSize: '0.75rem' }}>Refreshing…</span> : null}
          >
            {statsApi.loading && !stats ? (
              <div className="row" style={{ gap: 20 }}>
                <Skeleton circle width={148} height={148} />
                <div className="grow stack stack--sm">
                  <Skeleton width="80%" height={12} />
                  <Skeleton width="65%" height={12} />
                  <Skeleton width="72%" height={12} />
                </div>
              </div>
            ) : (
              <DonutChart
                data={healthData}
                centerLabel="applications"
                centerValue={formatNumber(totalApplications)}
                emptyLabel="No applications yet"
                ariaLabel="Scoring status distribution"
              />
            )}
            <div className="health-note">
              <Icon name="activity" size="sm" />
              {totalApplications > 0
                ? `${formatNumber(stats?.queued || 0)} applications are waiting for the worker.`
                : 'Apply to a role to see scoring activity here.'}
            </div>
          </Card>

          <Card title="Quick actions" subtitle="Move faster between the essentials">
            <div className="quick-actions">
              <Link to="/admin/jobs?new=1" className="quick-action">
                <span className="quick-action__icon quick-action__icon--indigo">
                  <Icon name="plus" />
                </span>
                <span className="quick-action__body">
                  <strong>Create a role</strong>
                  <span>Set requirements and scoring weights.</span>
                </span>
                <Icon name="chevron-right" size="sm" />
              </Link>
              <Link to="/admin/jobs" className="quick-action">
                <span className="quick-action__icon quick-action__icon--teal">
                  <Icon name="briefcase" />
                </span>
                <span className="quick-action__body">
                  <strong>Manage jobs</strong>
                  <span>Edit requirements, close roles, rescore.</span>
                </span>
                <Icon name="chevron-right" size="sm" />
              </Link>
              <Link to="/admin/settings" className="quick-action">
                <span className="quick-action__icon quick-action__icon--amber">
                  <Icon name="shield" />
                </span>
                <span className="quick-action__body">
                  <strong>API & access</strong>
                  <span>Set your key and verify the backend.</span>
                </span>
                <Icon name="chevron-right" size="sm" />
              </Link>
            </div>
          </Card>
        </div>
      </div>
    </div>
  );
}
