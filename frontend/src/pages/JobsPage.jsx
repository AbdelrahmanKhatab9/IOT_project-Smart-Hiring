import { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import ConfirmDialog from '../components/ConfirmDialog';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import JobForm from '../components/JobForm';
import { JobStatusBadge } from '../components/Badge';
import Modal from '../components/Modal';
import PageHeader from '../components/PageHeader';
import Pagination from '../components/Pagination';
import SearchInput from '../components/SearchInput';
import SkillChips from '../components/SkillChips';
import Table from '../components/Table';
import { useDebounce } from '../hooks/useDebounce';
import { useApi } from '../hooks/useApi';
import { useToast } from '../hooks/useToast';
import { createJob, deleteJob, listJobs } from '../services/jobs';
import { emitJobsChanged } from '../utils/events';
import { formatNumber, formatRelative } from '../utils/format';

const PAGE_SIZE = 10;

export default function JobsPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const [searchParams, setSearchParams] = useSearchParams();
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('ALL');
  const [page, setPage] = useState(1);
  const debouncedSearch = useDebounce(search, 300);

  const [createOpen, setCreateOpen] = useState(searchParams.get('new') === '1');
  const [saving, setSaving] = useState(false);
  const [createError, setCreateError] = useState(null);
  const [pendingDelete, setPendingDelete] = useState(null);
  const [deleting, setDeleting] = useState(false);

  const jobsApi = useApi(
    ({ signal }) =>
      listJobs(
        {
          search: debouncedSearch.trim() || undefined,
          status: status === 'ALL' ? undefined : status,
          limit: PAGE_SIZE,
          offset: (page - 1) * PAGE_SIZE,
        },
        { signal },
      ),
    [debouncedSearch, status, page],
  );

  useEffect(() => {
    if (searchParams.get('new') === '1') setCreateOpen(true);
  }, [searchParams]);

  useEffect(() => {
    setPage(1);
  }, [debouncedSearch, status]);

  const openCreate = () => {
    setCreateError(null);
    setCreateOpen(true);
    const next = new URLSearchParams(searchParams);
    next.set('new', '1');
    setSearchParams(next, { replace: true });
  };

  const closeCreate = () => {
    if (saving) return;
    setCreateOpen(false);
    setCreateError(null);
    const next = new URLSearchParams(searchParams);
    next.delete('new');
    setSearchParams(next, { replace: true });
  };

  const handleCreate = async (payload) => {
    setSaving(true);
    setCreateError(null);
    try {
      const result = await createJob(payload);
      const jobId = result?.job_id ?? result?.job?.job_id;
      toast.success('Job created', `${payload.title} is ready for applications.`);
      emitJobsChanged();
      setCreateOpen(false);
      const next = new URLSearchParams(searchParams);
      next.delete('new');
      setSearchParams(next, { replace: true });
      if (jobId) {
        navigate(`/admin/jobs/${jobId}`);
      } else {
        jobsApi.refresh({ silent: true });
      }
    } catch (error) {
      setCreateError(error);
      toast.error('Could not create job', error.message);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    if (!pendingDelete) return;
    setDeleting(true);
    try {
      await deleteJob(pendingDelete.job_id);
      toast.success('Job deleted', `${pendingDelete.title} was removed.`);
      setPendingDelete(null);
      emitJobsChanged();
      jobsApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not delete job', error.message);
    } finally {
      setDeleting(false);
    }
  };

  const jobs = jobsApi.data?.jobs || [];
  const total = jobsApi.data?.total ?? 0;
  const hasFilters = Boolean(debouncedSearch.trim()) || status !== 'ALL';

  const columns = [
    {
      key: 'title',
      header: 'Role',
      render: (job) => (
        <>
          <div className="table__cell-main">{job.title}</div>
          <div className="table__cell-sub">
            {job.location || 'Location flexible'}
            {job.remote ? ' · Remote' : ''}
          </div>
        </>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      width: 100,
      render: (job) => <JobStatusBadge value={job.status} />,
    },
    {
      key: 'applications',
      header: 'Applicants',
      width: 105,
      align: 'right',
      render: (job) => (
        <span className="table__num">{formatNumber(job.applications_count)}</span>
      ),
    },
    {
      key: 'skills',
      header: 'Required skills',
      render: (job) => (
        <SkillChips
          skills={job.required_skills}
          showWeight
          max={3}
          emptyLabel="Not configured"
        />
      ),
    },
    {
      key: 'review',
      header: 'Review',
      width: 110,
      render: (job) =>
        job.blind_review ? (
          <span className="badge badge--indigo">
            <Icon name="eye-off" size="sm" /> Blind
          </span>
        ) : (
          <span className="muted" style={{ fontSize: '0.78rem' }}>Standard</span>
        ),
    },
    {
      key: 'updated_at',
      header: 'Updated',
      width: 120,
      render: (job) => (
        <span className="muted" style={{ fontSize: '0.8rem' }}>
          {formatRelative(job.updated_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: '',
      width: 110,
      align: 'right',
      render: (job) => (
        <span className="table__actions" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          <Button
            type="button"
            variant="danger-ghost"
            size="sm"
            icon="trash"
            aria-label={`Delete ${job.title}`}
            onClick={(event) => {
              event.stopPropagation();
              setPendingDelete(job);
            }}
          />
          <Icon name="chevron-right" size="sm" className="muted" />
        </span>
      ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Roles"
        title="Jobs"
        description="Create roles, tune their requirements and open the live leaderboard."
        actions={
          <>
            <Button
              variant="secondary"
              icon="refresh"
              onClick={() => jobsApi.refresh({ silent: true })}
              loading={jobsApi.refreshing}
            >
              Refresh
            </Button>
            <Button icon="plus" onClick={openCreate}>
              New job
            </Button>
          </>
        }
      />

      <Card flush>
        <div className="table-toolbar">
          <SearchInput
            value={search}
            onChange={setSearch}
            placeholder="Search roles by title…"
            label="Search jobs"
          />
          <div className="table-toolbar__filters">
            <label className="field field--inline">
              <span className="field__label">Status</span>
              <select
                className="select select--sm"
                value={status}
                onChange={(event) => setStatus(event.target.value)}
                aria-label="Filter by job status"
              >
                <option value="ALL">All statuses</option>
                <option value="OPEN">Open</option>
                <option value="CLOSED">Closed</option>
              </select>
            </label>
            {hasFilters ? (
              <Button
                variant="ghost"
                size="sm"
                icon="close"
                onClick={() => {
                  setSearch('');
                  setStatus('ALL');
                }}
              >
                Clear
              </Button>
            ) : null}
            <span className="table-toolbar__count">
              {formatNumber(total)} {total === 1 ? 'role' : 'roles'}
            </span>
          </div>
        </div>

        {jobsApi.error ? (
          <ErrorState
            error={jobsApi.error}
            onRetry={() => jobsApi.refresh()}
            title={jobsApi.error.isNetworkError ? 'Backend not reachable' : undefined}
          />
        ) : (
          <>
            <Table
              columns={columns}
              rows={jobs}
              rowKey="job_id"
              loading={jobsApi.loading}
              onRowClick={(job) => navigate(`/admin/jobs/${job.job_id}`)}
              ariaLabel="Jobs"
              minWidth={780}
              empty={
                hasFilters ? (
                  <EmptyState
                    icon="search"
                    title="No roles match those filters"
                    description="Try a different title or clear the status filter."
                    action={
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => {
                          setSearch('');
                          setStatus('ALL');
                        }}
                      >
                        Clear filters
                      </Button>
                    }
                  />
                ) : (
                  <EmptyState
                    icon="briefcase"
                    title="Create your first job"
                    description="Define required skills and scoring weights once — Shortlist ranks every applicant automatically."
                    action={
                      <Button icon="plus" onClick={openCreate}>
                        Create a job
                      </Button>
                    }
                  />
                )
              }
            />
            <Pagination
              page={page}
              pageSize={PAGE_SIZE}
              total={total}
              itemLabel="roles"
              onChange={setPage}
              disabled={jobsApi.loading}
            />
          </>
        )}
      </Card>

      <Modal
        open={createOpen}
        onClose={closeCreate}
        title="Create a job"
        description="Set the role, requirements and how candidate signals are weighted."
        size="lg"
        dismissible={!saving}
        showClose={!saving}
      >
        <JobForm
          mode="create"
          onSubmit={handleCreate}
          onCancel={closeCreate}
          submitting={saving}
          error={createError}
        />
      </Modal>

      <ConfirmDialog
        open={Boolean(pendingDelete)}
        title="Delete this job?"
        confirmLabel="Delete job"
        loading={deleting}
        onConfirm={handleDelete}
        onCancel={() => !deleting && setPendingDelete(null)}
      >
        <strong>{pendingDelete?.title}</strong> and all of its applications will be permanently
        deleted.
      </ConfirmDialog>
    </div>
  );
}
