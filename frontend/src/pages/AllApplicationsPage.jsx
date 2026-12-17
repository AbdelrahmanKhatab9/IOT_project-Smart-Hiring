import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Pagination from '../components/Pagination';
import PageHeader from '../components/PageHeader';
import QuickDecisionButtons, { useQuickDecision } from '../components/QuickDecisionButtons';
import ScoreBar from '../components/ScoreBar';
import SearchInput from '../components/SearchInput';
import SkillChips from '../components/SkillChips';
import Table from '../components/Table';
import { DecisionBadge, ProcessingBadge } from '../components/Badge';
import { useApi } from '../hooks/useApi';
import { useDebounce } from '../hooks/useDebounce';
import { useToast } from '../hooks/useToast';
import { listAllApplications } from '../services/applications';
import { DECISIONS, DECISION_LABELS, PROCESSING_LABELS, PROCESSING_STATUSES } from '../utils/constants';
import { candidateName, formatNumber, formatRelative, formatScore, titleCase } from '../utils/format';

const PAGE_SIZE_OPTIONS = [10, 25, 50];

export default function AllApplicationsPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const [search, setSearch] = useState('');
  const [decision, setDecision] = useState('');
  const [processing, setProcessing] = useState('');
  const [includeKnockedOut, setIncludeKnockedOut] = useState(true);
  const [sort, setSort] = useState('applied_at');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const debouncedSearch = useDebounce(search, 300);

  useEffect(() => {
    setPage(1);
  }, [debouncedSearch, decision, processing, includeKnockedOut, sort, pageSize]);

  const appsApi = useApi(
    ({ signal }) =>
      listAllApplications(
        {
          search: debouncedSearch.trim() || undefined,
          decision: decision || undefined,
          processing_status: processing || undefined,
          include_knocked_out: includeKnockedOut,
          sort,
          order: 'desc',
          limit: pageSize,
          offset: (page - 1) * pageSize,
        },
        { signal },
      ),
    [debouncedSearch, decision, processing, includeKnockedOut, sort, page, pageSize],
    { keepPreviousData: true },
  );

  const { busyId, trigger, decisionModal } = useQuickDecision(appsApi, toast);

  const items = appsApi.data?.items || [];
  const total = appsApi.data?.total || 0;
  const hasFilters = Boolean(debouncedSearch.trim() || decision || processing || !includeKnockedOut);

  const columns = useMemo(
    () => [
      {
        key: 'candidate',
        header: 'Candidate',
        render: (app) => {
          const masked = !app.name;
          return (
            <div className="candidate-cell">
              <span className="candidate-cell__avatar">
                <Avatar name={app.name || 'Candidate'} hidden={masked} size="sm" />
              </span>
              <div className="candidate-cell__body">
                <div className="candidate-cell__name">
                  {candidateName(app, masked)}
                  {app.knocked_out ? <span className="badge badge--danger badge--dot">Knocked out</span> : null}
                </div>
                <div className="candidate-cell__meta">
                  {masked
                    ? 'Identity hidden for blind review'
                    : [app.email, app.location].filter(Boolean).join(' · ') || app.application_id}
                </div>
              </div>
            </div>
          );
        },
      },
      {
        key: 'job',
        header: 'Role',
        width: 155,
        render: (app) => (
          <Link
            to={`/admin/jobs/${app.job_id}`}
            onClick={(event) => event.stopPropagation()}
            className="table__link"
          >
            <div className="table__cell-main">{app.job_title || `Job #${app.job_id}`}</div>
            <div className="table__cell-sub">#{app.job_id}</div>
          </Link>
        ),
      },
      {
        key: 'score',
        header: 'Score',
        width: 95,
        render: (app) => (
          <div className="stack stack--sm">
            <span className="table__num">
              {app.score == null ? <span className="muted">—</span> : formatScore(app.score)}
            </span>
            <ScoreBar value={app.score ?? 0} showValue={false} size="sm" />
          </div>
        ),
      },
      {
        key: 'skills',
        header: 'Skills',
        width: 165,
        render: (app) => <SkillChips skills={app.skills} max={2} emptyLabel="None" />,
      },
      {
        key: 'status',
        header: 'Pipeline',
        width: 95,
        render: (app) => <ProcessingBadge value={app.processing_status} />,
      },
      {
        key: 'decision',
        header: 'Decision',
        width: 95,
        render: (app) => <DecisionBadge value={app.decision} />,
      },
      {
        key: 'applied_at',
        header: 'Applied',
        width: 115,
        render: (app) => (
          <span className="muted" style={{ fontSize: '0.8rem' }}>
            {formatRelative(app.applied_at)} · {titleCase(app.education)}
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
            onDecision={(row, nextDecision) => trigger(row, nextDecision)}
          />
        ),
      },
    ],
    [busyId, trigger],
  );

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Admin"
        title="All applications"
        description="Review every candidate submission across all roles, scores, and hiring stages."
        actions={
          <Button
            variant="secondary"
            icon="refresh"
            onClick={() => appsApi.refresh({ silent: true })}
            loading={appsApi.refreshing}
          >
            Refresh
          </Button>
        }
      />

      <Card flush>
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
                {DECISIONS.map((item) => (
                  <option key={item} value={item}>
                    {DECISION_LABELS[item]}
                  </option>
                ))}
              </select>
            </label>
            <label className="field field--inline">
              <span className="field__label">Status</span>
              <select
                className="select select--sm"
                value={processing}
                onChange={(event) => setProcessing(event.target.value)}
                aria-label="Filter by processing status"
              >
                <option value="">All statuses</option>
                {PROCESSING_STATUSES.map((item) => (
                  <option key={item} value={item}>
                    {PROCESSING_LABELS[item]}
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
                <option value="applied_at">Newest first</option>
                <option value="score">Highest score</option>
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
            <span className="table-toolbar__count">
              {formatNumber(total)} {total === 1 ? 'application' : 'applications'}
            </span>
          </div>
        </div>

        {appsApi.error ? (
          <ErrorState error={appsApi.error} onRetry={() => appsApi.refresh()} />
        ) : (
          <>
            <Table
              columns={columns}
              rows={items}
              rowKey="application_id"
              loading={appsApi.loading}
              onRowClick={(app) => navigate(`/admin/jobs/${app.job_id}/applications/${app.application_id}`)}
              ariaLabel="All applications"
              minWidth={740}
              empty={
                <EmptyState
                  icon="users"
                  title={hasFilters ? 'No applications match those filters' : 'No applications yet'}
                  description={
                    hasFilters
                      ? 'Adjust your filters to see more submissions.'
                      : 'Candidates who submit through the public job board will appear here.'
                  }
                  action={
                    hasFilters ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => {
                          setSearch('');
                          setDecision('');
                          setProcessing('');
                          setIncludeKnockedOut(true);
                        }}
                      >
                        Reset filters
                      </Button>
                    ) : (
                      <Button to="/admin/jobs" size="sm">
                        Manage jobs
                      </Button>
                    )
                  }
                />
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
