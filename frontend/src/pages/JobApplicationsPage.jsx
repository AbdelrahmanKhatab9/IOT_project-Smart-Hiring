import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useOutletContext } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import Pagination from '../components/Pagination';
import QuickDecisionButtons, { useQuickDecision } from '../components/QuickDecisionButtons';
import ScoreBar from '../components/ScoreBar';
import SearchInput from '../components/SearchInput';
import SkillChips from '../components/SkillChips';
import Table from '../components/Table';
import { DecisionBadge, ProcessingBadge } from '../components/Badge';
import { useApi } from '../hooks/useApi';
import { useDebounce } from '../hooks/useDebounce';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useToast } from '../hooks/useToast';
import { listApplications } from '../services/applications';
import { DECISIONS, DECISION_LABELS, PROCESSING_LABELS, PROCESSING_STATUSES } from '../utils/constants';
import { candidateName, formatNumber, formatRelative, formatScore, titleCase } from '../utils/format';

const PAGE_SIZE_OPTIONS = [10, 25, 50];
const LIVE_TYPES = ['APPLICATION_SCORED', 'DECISION_CHANGED', 'RESCORE_COMPLETED', 'STATS', 'JOB_CLOSED'];

export default function JobApplicationsPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const { job, lastEvent } = useOutletContext();
  const revision = useLiveRefresh(lastEvent, LIVE_TYPES, { delay: 600 });

  const [search, setSearch] = useState('');
  const [decision, setDecision] = useState('');
  const [processing, setProcessing] = useState('');
  const [includeKnockedOut, setIncludeKnockedOut] = useState(false);
  const [sort, setSort] = useState('score');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [selectedIds, setSelectedIds] = useState([]);
  const debouncedSearch = useDebounce(search, 300);

  const toggleCompareId = (appId) => {
    setSelectedIds((prev) => {
      if (prev.includes(appId)) return prev.filter((id) => id !== appId);
      if (prev.length >= 5) {
        toast.warning('Compare limit reached', 'You can compare up to 5 candidates at a time.');
        return prev;
      }
      return [...prev, appId];
    });
  };

  useEffect(() => {
    setPage(1);
  }, [debouncedSearch, decision, processing, includeKnockedOut, sort, pageSize]);

  const appsApi = useApi(
    ({ signal }) =>
      listApplications(
        job.job_id,
        {
          search: debouncedSearch.trim() || undefined,
          decision: decision || undefined,
          processing_status: processing || undefined,
          include_knocked_out: includeKnockedOut,
          sort,
          order: sort === 'applied_at' ? 'desc' : 'desc',
          limit: pageSize,
          offset: (page - 1) * pageSize,
        },
        { signal },
      ),
    [job.job_id, debouncedSearch, decision, processing, includeKnockedOut, sort, page, pageSize, revision],
    { keepPreviousData: true },
  );

  const { busyId, trigger, decisionModal } = useQuickDecision(appsApi, toast);

  const items = appsApi.data?.items || [];
  const total = appsApi.data?.total || 0;
  const hasFilters = Boolean(
    debouncedSearch.trim() || decision || processing || includeKnockedOut,
  );

  const columns = useMemo(
    () => [
      {
        key: 'compare',
        header: 'Cmp',
        width: 48,
        render: (app) => (
          <div onClick={(event) => event.stopPropagation()}>
            <input
              type="checkbox"
              checked={selectedIds.includes(app.application_id)}
              onChange={() => toggleCompareId(app.application_id)}
              aria-label={`Select ${candidateName(app, job.blind_review)} to compare`}
            />
          </div>
        ),
      },
      {
        key: 'candidate',
        header: 'Candidate',
        render: (app) => (
          <div className="candidate-cell">
            <span className="candidate-cell__avatar">
              <Avatar name={app.name || 'Candidate'} hidden={job.blind_review || !app.name} size="sm" />
            </span>
            <div className="candidate-cell__body">
              <div className="candidate-cell__name">
                {candidateName(app, job.blind_review)}
                {app.knocked_out ? <span className="badge badge--danger badge--dot">Knocked out</span> : null}
              </div>
              <div className="candidate-cell__meta">
                {job.blind_review
                  ? 'Identity hidden for blind review'
                  : [app.email, app.location].filter(Boolean).join(' · ') || 'No contact details'}
              </div>
            </div>
          </div>
        ),
      },
      {
        key: 'score',
        header: 'Score',
        width: 140,
        render: (app) => (
          <div className="stack stack--sm">
            <span className="table__num">
              {app.score == null ? <span className="muted">—</span> : formatScore(app.score)}
            </span>
            <ScoreBar value={app.score || 0} showValue={false} size="sm" />
          </div>
        ),
      },
      {
        key: 'skills',
        header: 'Skill signal',
        render: (app) => (
          <div className="stack stack--sm">
            {app.matched_skills?.length ? (
              <SkillChips skills={app.matched_skills} tone="matched" max={3} emptyLabel="No matches" />
            ) : (
              <span className="muted" style={{ fontSize: '0.78rem' }}>
                {app.processing_status === 'QUEUED' ? 'Awaiting scoring' : 'No matched skills'}
              </span>
            )}
            {app.missing_skills?.length ? (
              <span className="muted" style={{ fontSize: '0.74rem' }}>
                Missing: {app.missing_skills.slice(0, 3).join(', ')}
                {app.missing_skills.length > 3 ? ` +${app.missing_skills.length - 3}` : ''}
              </span>
            ) : null}
          </div>
        ),
      },
      {
        key: 'processing',
        header: 'Status',
        width: 120,
        render: (app) => <ProcessingBadge value={app.processing_status} />,
      },
      {
        key: 'decision',
        header: 'Decision',
        width: 120,
        render: (app) => <DecisionBadge value={app.decision} />,
      },
      {
        key: 'applied',
        header: 'Applied',
        width: 110,
        render: (app) => (
          <span className="muted" style={{ fontSize: '0.8rem' }}>
            {formatRelative(app.applied_at)}
          </span>
        ),
      },
      {
        key: 'actions',
        header: 'Quick actions',
        width: 110,
        align: 'right',
        render: (app) => (
          <QuickDecisionButtons
            app={app}
            busyId={busyId}
            disabled={job.status === 'CLOSED'}
            onDecision={(row, nextDecision) => trigger(row, nextDecision, job.job_id)}
          />
        ),
      },
    ],
    [job.blind_review, job.job_id, job.status, busyId, trigger, selectedIds],
  );

  return (
    <div className="page-stack">
      <div className="table-toolbar table-toolbar--stacked">
        <SearchInput
          value={search}
          onChange={setSearch}
          placeholder="Search name, email, or reference code…"
          label="Search applications"
        />
        <div className="table-toolbar__filters">
          <label className="field field--inline">
            <span className="field__label">Decision</span>
            <select
              className="select select--sm"
              value={decision}
              onChange={(event) => setDecision(event.target.value)}
              aria-label="Filter by decision"
            >
              <option value="">All decisions</option>
              {DECISIONS.map((value) => (
                <option key={value} value={value}>
                  {DECISION_LABELS[value]}
                </option>
              ))}
            </select>
          </label>
          <label className="field field--inline">
            <span className="field__label">Processing</span>
            <select
              className="select select--sm"
              value={processing}
              onChange={(event) => setProcessing(event.target.value)}
              aria-label="Filter by processing status"
            >
              <option value="">All statuses</option>
              {PROCESSING_STATUSES.map((value) => (
                <option key={value} value={value}>
                  {PROCESSING_LABELS[value] || titleCase(value)}
                </option>
              ))}
            </select>
          </label>
          <label className="field field--inline">
            <span className="field__label">Sort</span>
            <select
              className="select select--sm"
              value={sort}
              onChange={(event) => setSort(event.target.value)}
              aria-label="Sort applications"
            >
              <option value="score">Score</option>
              <option value="applied_at">Newest first</option>
              <option value="name">Name</option>
            </select>
          </label>
          <label className="field field--inline">
            <span className="field__label">Rows</span>
            <select
              className="select select--sm"
              value={pageSize}
              onChange={(event) => setPageSize(Number(event.target.value))}
              aria-label="Rows per page"
            >
              {PAGE_SIZE_OPTIONS.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </select>
          </label>
          <label className="toggle">
            <input
              type="checkbox"
              checked={includeKnockedOut}
              onChange={(event) => setIncludeKnockedOut(event.target.checked)}
            />
            <span className="toggle__track" aria-hidden="true" />
            <span>Include knocked out</span>
          </label>
          {selectedIds.length > 0 ? (
            <Button
              variant={selectedIds.length >= 2 ? 'primary' : 'secondary'}
              size="sm"
              icon="users"
              disabled={selectedIds.length < 2}
              to={`/admin/jobs/${job.job_id}/compare?ids=${encodeURIComponent(selectedIds.join(','))}`}
            >
              Compare ({selectedIds.length})
            </Button>
          ) : null}
          {hasFilters ? (
            <Button
              variant="ghost"
              size="sm"
              icon="close"
              onClick={() => {
                setSearch('');
                setDecision('');
                setProcessing('');
                setIncludeKnockedOut(false);
              }}
            >
              Clear
            </Button>
          ) : null}
          <span className="table-toolbar__count">
            {formatNumber(total)} {total === 1 ? 'application' : 'applications'}
          </span>
        </div>
      </div>

      <Card
        flush
        title={`${formatNumber(total)} ${total === 1 ? 'application' : 'applications'}`}
        subtitle="Use the leaderboard for ranking, or open a candidate to review their CV and set a decision."
        actions={
          <Button
            variant="secondary"
            size="sm"
            icon="upload"
            to={`/apply/${job.job_id}`}
            target="_blank"
            rel="noreferrer"
          >
            Open apply page
          </Button>
        }
      >
        {appsApi.error ? (
          <ErrorState error={appsApi.error} onRetry={() => appsApi.refresh()} />
        ) : (
          <>
            <Table
              columns={columns}
              rows={items}
              rowKey="application_id"
              loading={appsApi.loading}
              onRowClick={(app) => navigate(`/admin/jobs/${job.job_id}/applications/${app.application_id}`)}
              ariaLabel="Applications"
              minWidth={740}
              empty={
                hasFilters ? (
                  <EmptyState
                    icon="search"
                    title="No applications match those filters"
                    description="Try a broader search or clear the filters."
                    action={
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => {
                          setSearch('');
                          setDecision('');
                          setProcessing('');
                          setIncludeKnockedOut(false);
                        }}
                      >
                        Clear filters
                      </Button>
                    }
                  />
                ) : (
                  <EmptyState
                    icon="users"
                    title="No applications yet"
                    description="Share the apply link to start collecting candidates."
                    action={
                      <Button variant="secondary" size="sm" to={`/apply/${job.job_id}`} target="_blank" rel="noreferrer">
                        Open apply page
                      </Button>
                    }
                  />
                )
              }
            />
            <Pagination
              page={page}
              pageSize={pageSize}
              total={total}
              itemLabel="applications"
              onChange={setPage}
              disabled={appsApi.loading || appsApi.refreshing}
            />
          </>
        )}
      </Card>
      {decisionModal}
    </div>
  );
}
