import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import SearchInput from '../components/SearchInput';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import { useApi } from '../hooks/useApi';
import { useDebounce } from '../hooks/useDebounce';
import { listPublicJobs } from '../services/jobs';
import { formatDate, formatNumber, titleCase } from '../utils/format';

export default function PublicJobsPage() {
  const [search, setSearch] = useState('');
  const [workMode, setWorkMode] = useState('ALL');
  const debouncedSearch = useDebounce(search, 250);

  const jobsApi = useApi(
    ({ signal }) =>
      listPublicJobs(
        {
          search: debouncedSearch.trim() || undefined,
          limit: 50,
        },
        { signal },
      ),
    [debouncedSearch],
  );

  const jobs = jobsApi.data?.jobs || [];
  const filteredJobs = useMemo(() => {
    if (workMode === 'REMOTE') return jobs.filter((job) => job.remote);
    if (workMode === 'ONSITE') return jobs.filter((job) => !job.remote);
    return jobs;
  }, [jobs, workMode]);

  return (
    <div className="public-page">
      <section className="hero" aria-labelledby="careers-hero-title">
        <div className="hero__content">
          <span className="hero__eyebrow">
            <Icon name="sparkles" size="sm" />
            Open positions
          </span>
          <h1 id="careers-hero-title">Find your next role and apply in minutes.</h1>
          <p>
            Browse active openings, upload your CV once, and track live scoring and hiring updates
            with your email or reference code.
          </p>
          <div className="hero__actions">
            <Button to="/status" variant="secondary" icon="target">
              Track application
            </Button>
          </div>
        </div>
        <div className="hero__panel">
          <div className="hero__metric">
            <span className="hero__metric-value">{formatNumber(filteredJobs.length)}</span>
            <span className="hero__metric-label">
              {filteredJobs.length === 1 ? 'open position available' : 'open positions available'}
            </span>
          </div>
          <div className="hero__split">
            <div>
              <span className="hero__split-value">
                {formatNumber(jobs.filter((job) => job.remote).length)}
              </span>
              <span className="hero__split-label">Remote roles</span>
            </div>
            <div>
              <span className="hero__split-value">
                {formatNumber(jobs.filter((job) => !job.remote).length)}
              </span>
              <span className="hero__split-label">On-site roles</span>
            </div>
          </div>
        </div>
      </section>

      <Card>
        <div className="table-toolbar" style={{ padding: 0, borderBottom: 'none' }}>
          <SearchInput
            value={search}
            onChange={setSearch}
            placeholder="Search by job title, skill, or location…"
            label="Search open jobs"
          />
          <div className="table-toolbar__filters">
            <label className="field field--inline">
              <span className="field__label">Work type</span>
              <select
                className="select select--sm"
                value={workMode}
                onChange={(event) => setWorkMode(event.target.value)}
                aria-label="Filter by remote or on-site"
              >
                <option value="ALL">All locations</option>
                <option value="REMOTE">Remote only</option>
                <option value="ONSITE">On-site only</option>
              </select>
            </label>
            <Button
              variant="secondary"
              size="sm"
              icon="refresh"
              onClick={() => jobsApi.refresh({ silent: true })}
              loading={jobsApi.refreshing}
            >
              Refresh
            </Button>
          </div>
        </div>
      </Card>

      {jobsApi.error ? (
        <Card>
          <ErrorState error={jobsApi.error} onRetry={() => jobsApi.refresh()} />
        </Card>
      ) : jobsApi.loading && !jobsApi.data ? (
        <div className="job-grid">
          {[0, 1, 2, 3].map((index) => (
            <div className="job-card job-card--skeleton" key={index}>
              <Skeleton width={80} height={22} />
              <Skeleton width="75%" height={20} />
              <Skeleton width="55%" height={12} />
              <Skeleton width="100%" height={28} />
            </div>
          ))}
        </div>
      ) : filteredJobs.length === 0 ? (
        <Card>
          <EmptyState
            icon="briefcase"
            title={search || workMode !== 'ALL' ? 'No matching open positions' : 'No open positions right now'}
            description={
              search || workMode !== 'ALL'
                ? 'Try clearing your search or work type filter.'
                : 'Check back soon, or ask an administrator to publish a role.'
            }
            action={
              search || workMode !== 'ALL' ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    setSearch('');
                    setWorkMode('ALL');
                  }}
                >
                  Reset filters
                </Button>
              ) : null
            }
          />
        </Card>
      ) : (
        <div className="job-grid">
          {filteredJobs.map((job) => (
            <article className="job-card" key={job.job_id}>
              <div className="job-card__top">
                <span className="badge badge--success badge--dot">Open</span>
                <span className="job-card__updated">
                  {job.closes_at ? `Closes ${formatDate(job.closes_at)}` : 'Open until filled'}
                </span>
              </div>
              <h2 className="job-card__title">{job.title}</h2>
              <p className="job-card__meta">
                <Icon name="map-pin" size="sm" />
                {job.location || 'Location flexible'}
                {job.remote ? ' · Remote' : ''}
                {job.min_years_experience > 0 ? ` · ${job.min_years_experience}+ yrs` : ''}
                {job.min_education && job.min_education !== 'NONE'
                  ? ` · ${titleCase(job.min_education)}`
                  : ''}
              </p>
              {job.description ? (
                <p className="muted" style={{ fontSize: '0.86rem', margin: '0 0 10px' }}>
                  {job.description.length > 130
                    ? `${job.description.slice(0, 129)}…`
                    : job.description}
                </p>
              ) : null}
              <SkillChips
                skills={job.required_skills.map((skill) => skill.name)}
                max={4}
                emptyLabel="General role"
              />
              <div className="job-card__footer" style={{ marginTop: 14 }}>
                <span className="muted" style={{ fontSize: '0.78rem' }}>
                  Role #{job.job_id}
                </span>
                <Link to={`/apply/${job.job_id}`} className="btn btn--primary btn--sm">
                  Apply now <Icon name="arrow-right" size="sm" />
                </Link>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
