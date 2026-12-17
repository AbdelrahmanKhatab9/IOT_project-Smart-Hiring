import { useCallback, useEffect, useMemo, useState } from 'react';
import { Outlet, useNavigate, useParams } from 'react-router-dom';
import Button from '../components/Button';
import ConfirmDialog from '../components/ConfirmDialog';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import JobForm from '../components/JobForm';
import { JobStatusBadge } from '../components/Badge';
import LiveIndicator from '../components/LiveIndicator';
import Modal from '../components/Modal';
import Skeleton from '../components/Skeleton';
import Tabs from '../components/Tabs';
import { useApp } from '../contexts/AppContext';
import { useApi } from '../hooks/useApi';
import { useSSE } from '../hooks/useSSE';
import { useToast } from '../hooks/useToast';
import { closeJob, deleteJob, getJob, reopenJob, rescoreJob, updateJob } from '../services/jobs';
import { emitJobsChanged } from '../utils/events';
import { formatDate, formatNumber } from '../utils/format';

export default function JobLayout() {
  const { jobId } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const { setActiveJob, setStreamStatus } = useApp();

  const jobApi = useApi(({ signal }) => getJob(jobId, { signal }), [jobId]);
  const job = jobApi.data;

  const [editOpen, setEditOpen] = useState(false);
  const [editSaving, setEditSaving] = useState(false);
  const [editError, setEditError] = useState(null);
  const [closeOpen, setCloseOpen] = useState(false);
  const [rescoreOpen, setRescoreOpen] = useState(false);
  const [reopenOpen, setReopenOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [action, setAction] = useState('');

  const { status: streamStatus, lastEvent } = useSSE(jobId, { enabled: Boolean(job) });

  useEffect(() => {
    if (job) {
      setActiveJob({ job_id: job.job_id, title: job.title });
    }
    return () => setActiveJob(null);
  }, [job?.job_id, job?.title, job, setActiveJob]);

  useEffect(() => {
    setStreamStatus(streamStatus);
    return () => setStreamStatus('idle');
  }, [streamStatus, setStreamStatus]);

  useEffect(() => {
    if (!lastEvent) return;
    if (
      [
        'APPLICATION_SCORED',
        'TOP_CHANGED',
        'DECISION_CHANGED',
        'JOB_CLOSED',
        'JOB_UPDATED',
        'RESCORE_COMPLETED',
      ].includes(lastEvent.type)
    ) {
      jobApi.refresh({ silent: true });
      emitJobsChanged();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lastEvent]);

  const refreshJob = useCallback(
    (options) => {
      jobApi.refresh(options);
      emitJobsChanged();
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );

  const handleEdit = async (payload) => {
    setEditSaving(true);
    setEditError(null);
    try {
      await updateJob(job.job_id, payload);
      toast.success('Job updated', 'The new requirements will apply to future scoring.');
      setEditOpen(false);
      refreshJob({ silent: true });
    } catch (error) {
      setEditError(error);
      toast.error('Could not update job', error.message);
    } finally {
      setEditSaving(false);
    }
  };

  const handleStatusChange = async (nextStatus) => {
    setAction('status');
    try {
      if (nextStatus === 'CLOSED') {
        await closeJob(job.job_id);
        toast.success('Job closed', 'New applications are no longer accepted.');
        setCloseOpen(false);
      } else {
        await reopenJob(job.job_id);
        toast.success('Job reopened', 'Candidates can apply again.');
        setReopenOpen(false);
      }
      refreshJob({ silent: true });
    } catch (error) {
      toast.error(
        nextStatus === 'CLOSED' ? 'Could not close job' : 'Could not reopen job',
        error.message,
      );
    } finally {
      setAction('');
    }
  };

  const handleRescore = async () => {
    setAction('rescore');
    try {
      await rescoreJob(job.job_id);
      toast.info('Rescoring queued', 'Every application will be scored with the current job version.');
      setRescoreOpen(false);
      jobApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not start rescoring', error.message);
    } finally {
      setAction('');
    }
  };

  const handleDeleteJob = async () => {
    setAction('delete');
    try {
      await deleteJob(job.job_id);
      toast.success('Job deleted', `${job.title} was permanently removed.`);
      emitJobsChanged();
      setDeleteOpen(false);
      navigate('/admin/jobs', { replace: true });
    } catch (error) {
      toast.error('Could not delete job', error.message);
    } finally {
      setAction('');
    }
  };

  const copyApplyLink = async () => {
    const link = `${window.location.origin}/apply/${job.job_id}`;
    try {
      await navigator.clipboard.writeText(link);
      toast.success('Apply link copied', 'Share it with candidates to collect applications.');
    } catch {
      toast.warning('Could not copy automatically', link);
    }
  };

  const outletContext = useMemo(
    () => ({ job, refreshJob, streamStatus, lastEvent }),
    [job, refreshJob, streamStatus, lastEvent],
  );

  if (jobApi.loading && !job) {
    return (
      <div className="page-stack" aria-busy="true">
        <div className="row" style={{ gap: 10 }}>
          <Skeleton width={130} height={14} />
        </div>
        <Skeleton width="46%" height={34} />
        <div className="row row--wrap">
          <Skeleton width={90} height={24} />
          <Skeleton width={140} height={24} />
          <Skeleton width={110} height={24} />
        </div>
        <Skeleton width="100%" height={44} radius={10} />
        <div className="stat-grid">
          {[0, 1, 2, 3].map((index) => (
            <Skeleton key={index} height={120} radius={16} />
          ))}
        </div>
        <Skeleton width="100%" height={280} radius={16} />
      </div>
    );
  }

  if (jobApi.error || !job) {
    return (
      <div className="page-stack">
        <Button variant="ghost" size="sm" icon="arrow-left" to="/admin/jobs">
          All jobs
        </Button>
        <ErrorState
          error={jobApi.error}
          title={jobApi.error?.isNotFound ? 'Job not found' : undefined}
          description={
            jobApi.error?.isNotFound
              ? 'This role may have been deleted, or the link is incorrect.'
              : undefined
          }
          onRetry={() => jobApi.refresh()}
          action={
            <Button variant="secondary" size="sm" to="/admin/jobs">
              Back to jobs
            </Button>
          }
        />
      </div>
    );
  }

  return (
    <div className="page-stack">
      <Button variant="ghost" size="sm" icon="arrow-left" to="/admin/jobs" className="back-link">
        All jobs
      </Button>

      <header className="job-header">
        <div className="job-header__main">
          <div className="job-header__badges">
            <JobStatusBadge value={job.status} />
            {job.blind_review ? (
              <span className="badge badge--indigo">
                <Icon name="eye-off" size="sm" /> Blind review
              </span>
            ) : null}
            <span className="job-header__id">Job #{job.job_id}</span>
            <LiveIndicator status={streamStatus} />
          </div>
          <h1 className="job-header__title">{job.title}</h1>
          <div className="job-header__meta">
            <span>
              <Icon name="map-pin" size="sm" />
              {job.location || 'Location flexible'}
              {job.remote ? ' · Remote' : ''}
            </span>
            <span>
              <Icon name="users" size="sm" />
              {formatNumber(job.applications_count)} applications
            </span>
            <span>
              <Icon name="calendar" size="sm" />
              Created {formatDate(job.created_at)}
            </span>
            <span>
              <Icon name="trophy" size="sm" />
              Leaderboard top {job.top_n}
            </span>
          </div>
        </div>
        <div className="job-header__actions">
          <Button variant="secondary" size="sm" icon="link" onClick={copyApplyLink}>
            Apply link
          </Button>
          <Button variant="secondary" size="sm" icon="external" to={`/apply/${job.job_id}`} target="_blank" rel="noreferrer">
            Candidate view
          </Button>
          <Button variant="secondary" size="sm" icon="activity" to={`/dashboard/${job.job_id}`} target="_blank" rel="noreferrer">
            Live TV
          </Button>
          <Button
            variant="secondary"
            size="sm"
            icon="sliders"
            onClick={() => {
              setEditError(null);
              setEditOpen(true);
            }}
          >
            Edit
          </Button>
          <Button
            variant="secondary"
            size="sm"
            icon="refresh"
            onClick={() => setRescoreOpen(true)}
            disabled={job.status === 'CLOSED'}
          >
            Rescore
          </Button>
          {job.status === 'OPEN' ? (
            <Button
              variant="danger-ghost"
              size="sm"
              icon="lock"
              onClick={() => setCloseOpen(true)}
            >
              Close job
            </Button>
          ) : (
            <Button
              variant="success-ghost"
              size="sm"
              icon="unlock"
              onClick={() => setReopenOpen(true)}
            >
              Reopen
            </Button>
          )}
          <Button
            variant="danger-ghost"
            size="sm"
            icon="trash"
            onClick={() => setDeleteOpen(true)}
          >
            Delete
          </Button>
        </div>
      </header>

      <Tabs
        ariaLabel="Job sections"
        items={[
          {
            to: `/admin/jobs/${job.job_id}`,
            end: true,
            label: 'Overview',
            icon: 'dashboard',
          },
          {
            to: `/admin/jobs/${job.job_id}/leaderboard`,
            label: 'Leaderboard',
            icon: 'trophy',
          },
          {
            to: `/admin/jobs/${job.job_id}/applications`,
            label: 'Applications',
            icon: 'users',
            badge: job.applications_count,
          },
          {
            to: `/admin/jobs/${job.job_id}/analytics`,
            label: 'Analytics',
            icon: 'bar-chart',
          },
        ]}
      />

      {job.status === 'CLOSED' ? (
        <div className="alert alert--warning job-closed-banner" role="status">
          <span className="alert__icon" aria-hidden="true">
            <Icon name="lock" size="sm" />
          </span>
          <div className="alert__body">
            <div className="alert__title">This role is closed</div>
            The leaderboard and application history remain available. Reopen the role to accept new
            candidates or decisions.
          </div>
        </div>
      ) : null}

      <Outlet context={outletContext} />

      <Modal
        open={editOpen}
        onClose={editSaving ? undefined : () => setEditOpen(false)}
        title="Edit job"
        description="Changes create a new job version. Rescore applications to apply the new rules."
        size="lg"
        dismissible={!editSaving}
        showClose={!editSaving}
      >
        <JobForm
          mode="edit"
          initialJob={job}
          onSubmit={handleEdit}
          onCancel={() => setEditOpen(false)}
          submitting={editSaving}
          error={editError}
        />
      </Modal>

      <ConfirmDialog
        open={closeOpen}
        title="Close this job?"
        confirmLabel="Close job"
        loading={action === 'status'}
        onConfirm={() => handleStatusChange('CLOSED')}
        onCancel={() => setCloseOpen(false)}
      >
        <strong>{job.title}</strong> will stop accepting new applications. Existing scores,
        decisions and analytics stay intact, and you can reopen it later.
      </ConfirmDialog>

      <ConfirmDialog
        open={reopenOpen}
        title="Reopen this job?"
        confirmLabel="Reopen job"
        tone="success"
        loading={action === 'status'}
        onConfirm={() => handleStatusChange('OPEN')}
        onCancel={() => setReopenOpen(false)}
      >
        <strong>{job.title}</strong> will accept new applications again and rejoin the open roles
        list.
      </ConfirmDialog>

      <ConfirmDialog
        open={rescoreOpen}
        title="Rescore every application?"
        confirmLabel="Start rescoring"
        tone="primary"
        loading={action === 'rescore'}
        onConfirm={handleRescore}
        onCancel={() => setRescoreOpen(false)}
      >
        All {formatNumber(job.applications_count)} applications for <strong>{job.title}</strong> will
        be queued for scoring against the current requirements. This can replace existing scores.
      </ConfirmDialog>

      <ConfirmDialog
        open={deleteOpen}
        title="Delete this job permanently?"
        confirmLabel="Delete job"
        loading={action === 'delete'}
        onConfirm={handleDeleteJob}
        onCancel={() => setDeleteOpen(false)}
      >
        <strong>{job.title}</strong> and all {formatNumber(job.applications_count)} associated
        applications will be permanently removed. This cannot be undone.
      </ConfirmDialog>
    </div>
  );
}
