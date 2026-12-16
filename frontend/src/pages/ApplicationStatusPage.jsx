import { useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import ScoreBreakdown from '../components/ScoreBreakdown';
import Skeleton from '../components/Skeleton';
import { DecisionBadge, ProcessingBadge } from '../components/Badge';
import { useApi } from '../hooks/useApi';
import { useToast } from '../hooks/useToast';
import {
  getApplicationStatus,
  getRecentApplications,
  lookupApplicationsByEmail,
} from '../services/applications';
import { DECISION_LABELS } from '../utils/constants';
import { formatDateTime, formatRelative, formatScore, titleCase } from '../utils/format';

const STATUS_HINTS = {
  QUEUED: 'Your application is waiting for the scoring worker. This usually takes a few seconds.',
  SCORED: 'Your application has been scored and is available to the hiring team.',
  FAILED: 'We could not score your application automatically. The hiring team can still review it.',
};

export default function ApplicationStatusPage() {
  const { applicationId } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const [lookup, setLookup] = useState(applicationId || '');
  const [emailResults, setEmailResults] = useState(null);
  const [emailLoading, setEmailLoading] = useState(false);
  const [emailError, setEmailError] = useState('');
  const [recentApps] = useState(() => getRecentApplications());

  useEffect(() => {
    setLookup(applicationId || '');
    setEmailResults(null);
    setEmailError('');
  }, [applicationId]);

  const statusApi = useApi(
    ({ signal }) => getApplicationStatus(applicationId, { signal }),
    [applicationId],
    { enabled: Boolean(applicationId) },
  );
  const status = statusApi.data;

  useEffect(() => {
    if (status?.processing_status !== 'QUEUED') return undefined;
    const timer = window.setInterval(() => {
      statusApi.refresh({ silent: true });
    }, 1500);
    return () => window.clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [applicationId, status?.processing_status]);

  const handleLookup = async (event) => {
    event.preventDefault();
    const value = lookup.trim();
    if (!value) return;
    setEmailError('');
    if (value.includes('@')) {
      setEmailLoading(true);
      setEmailResults(null);
      try {
        const res = await lookupApplicationsByEmail(value);
        const list = res?.applications || [];
        if (list.length === 1) {
          navigate(`/status/${encodeURIComponent(list[0].application_id)}`);
          return;
        }
        setEmailResults(res);
      } catch (err) {
        setEmailError(err?.message || 'Unable to look up applications for that email.');
      } finally {
        setEmailLoading(false);
      }
      return;
    }
    setEmailResults(null);
    navigate(`/status/${encodeURIComponent(value)}`);
  };

  const lookupCard = (
    <Card
      title="Track your application"
      subtitle="Enter the email you applied with or your short reference code (APP-…)"
    >
      <form onSubmit={handleLookup} className="stack">
        <label className="field">
          <span className="field__label">Email or reference code</span>
          <input
            className="input"
            value={lookup}
            onChange={(event) => {
              setLookup(event.target.value);
              if (emailError) setEmailError('');
            }}
            placeholder="you@example.com or APP-7K4M9P2X"
            spellCheck={false}
            autoComplete="email"
          />
          <span className="field__hint">
            No need to memorize an ID — look up all your submissions with your email address, or
            paste a reference code.
          </span>
        </label>
        <div className="row">
          <Button
            type="submit"
            icon="search"
            loading={emailLoading}
            disabled={!lookup.trim() || emailLoading}
          >
            Find application
          </Button>
        </div>
      </form>

      {emailError ? (
        <p className="field__error" role="alert" style={{ marginTop: 'var(--space-3)' }}>
          {emailError}
        </p>
      ) : null}

      {emailResults ? (
        <div className="stack" style={{ marginTop: 'var(--space-4)' }}>
          <div className="row row--between">
            <span className="field__label">
              Applications for <span className="mono">{emailResults.email}</span>
            </span>
            <span className="muted">{emailResults.applications.length} found</span>
          </div>
          {emailResults.applications.length === 0 ? (
            <p className="muted">No applications found for that email address.</p>
          ) : (
            <div className="stack">
              {emailResults.applications.map((item) => (
                <div
                  key={item.application_id}
                  className="row row--between row--wrap"
                  style={{
                    padding: 'var(--space-3)',
                    border: '1px solid var(--border-subtle)',
                    borderRadius: 'var(--radius-md)',
                  }}
                >
                  <div className="stack" style={{ gap: 'var(--space-1)' }}>
                    <strong>{item.job_title || `Job #${item.job_id}`}</strong>
                    <div className="row row--wrap" style={{ gap: 'var(--space-2)' }}>
                      <code className="mono">{item.application_id}</code>
                      <ProcessingBadge value={item.processing_status} />
                      <DecisionBadge value={item.decision} />
                      {item.score != null ? (
                        <span className="muted">Score {formatScore(item.score)}</span>
                      ) : null}
                    </div>
                    {item.decision_note ? (
                      <span className="muted" style={{ fontSize: '0.84rem' }}>
                        Hiring team note: {item.decision_note}
                      </span>
                    ) : null}
                  </div>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => navigate(`/status/${encodeURIComponent(item.application_id)}`)}
                  >
                    View status
                  </Button>
                </div>
              ))}
            </div>
          )}
        </div>
      ) : null}

      {!emailResults && recentApps.length > 0 ? (
        <div className="stack" style={{ marginTop: 'var(--space-4)' }}>
          <span className="field__label">Recent applications on this device</span>
          <div className="stack">
            {recentApps.slice(0, 5).map((item) => (
              <div
                key={item.application_id}
                className="row row--between row--wrap"
                style={{
                  padding: 'var(--space-3)',
                  border: '1px solid var(--border-subtle)',
                  borderRadius: 'var(--radius-md)',
                }}
              >
                <div className="stack" style={{ gap: 'var(--space-1)' }}>
                  <strong>{item.job_title || `Job #${item.job_id}`}</strong>
                  <div className="row row--wrap" style={{ gap: 'var(--space-2)' }}>
                    <code className="mono">{item.application_id}</code>
                    {item.applied_at ? (
                      <span className="muted">Applied {formatRelative(item.applied_at)}</span>
                    ) : null}
                  </div>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => navigate(`/status/${encodeURIComponent(item.application_id)}`)}
                >
                  Open
                </Button>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </Card>
  );

  if (!applicationId) {
    return (
      <div className="public-page public-page--narrow">
        <header className="status-hero">
          <span className="hero__eyebrow">Candidate portal</span>
          <h1>Application status</h1>
          <p className="muted">
            Check how your application is progressing through scoring and review.
          </p>
        </header>
        {lookupCard}
      </div>
    );
  }

  if (statusApi.loading && !status) {
    return (
      <div className="public-page public-page--narrow">
        <Skeleton width="50%" height={32} />
        <Skeleton width="100%" height={160} radius={16} />
        <Skeleton width="100%" height={220} radius={16} />
      </div>
    );
  }

  if (statusApi.error) {
    return (
      <div className="public-page public-page--narrow">
        <Card>
          <ErrorState
            error={statusApi.error}
            title={statusApi.error.isNotFound ? 'Application not found' : undefined}
            description={
              statusApi.error.isNotFound
                ? 'Double-check the reference code (e.g. APP-7K4M9P2X) or search by your email address below.'
                : undefined
            }
            onRetry={() => statusApi.refresh()}
          />
        </Card>
        {lookupCard}
      </div>
    );
  }

  if (!status) return null;

  const scored = status.processing_status === 'SCORED' || status.score != null;
  const reviewed = status.decision && status.decision !== 'NEW';

  return (
    <div className="public-page public-page--narrow">
      <header className="status-hero">
        <span className="hero__eyebrow">Application status</span>
        <h1>{status.application_id}</h1>
        <div className="row row--wrap" style={{ marginTop: 10 }}>
          <ProcessingBadge value={status.processing_status} />
          <DecisionBadge value={status.decision} />
        </div>
      </header>

      <Card>
        <div className="status-timeline">
          <div className="status-step status-step--done">
            <span className="status-step__dot" aria-hidden="true">
              <Icon name="check" size="sm" />
            </span>
            <div>
              <div className="status-step__title">Application received</div>
              <div className="status-step__meta">{formatDateTime(status.applied_at)}</div>
            </div>
          </div>
          <div className={`status-step ${scored ? 'status-step--done' : 'status-step--current'}`}>
            <span className="status-step__dot" aria-hidden="true">
              <Icon name={scored ? 'check' : 'clock'} size="sm" />
            </span>
            <div>
              <div className="status-step__title">Scored by the engine</div>
              <div className="status-step__meta">
                {scored
                  ? status.scored_at
                    ? formatDateTime(status.scored_at)
                    : 'Completed'
                  : 'In progress'}
              </div>
            </div>
          </div>
          <div className={`status-step ${reviewed ? 'status-step--done' : ''}`}>
            <span className="status-step__dot" aria-hidden="true">
              <Icon name={reviewed ? 'check' : 'users'} size="sm" />
            </span>
            <div>
              <div className="status-step__title">Recruiter review</div>
              <div className="status-step__meta">
                {reviewed ? DECISION_LABELS[status.decision] || titleCase(status.decision) : 'Pending'}
              </div>
            </div>
          </div>
        </div>

        <p className="status-hint">{STATUS_HINTS[status.processing_status] || 'Your application is being processed.'}</p>

        {status.decision_note ? (
          <div
            className={`alert ${
              status.decision === 'REJECTED'
                ? 'alert--warning'
                : status.decision === 'HIRED' || status.decision === 'SHORTLISTED'
                  ? 'alert--info'
                  : 'alert--info'
            }`}
            style={{ marginTop: 14 }}
          >
            <span className="alert__icon" aria-hidden="true">
              <Icon name="mail" size="sm" />
            </span>
            <div className="alert__body">
              <div className="alert__title">
                Message from the hiring team (
                {DECISION_LABELS[status.decision] || titleCase(status.decision)})
              </div>
              <p style={{ margin: '4px 0 0', whiteSpace: 'pre-wrap' }}>{status.decision_note}</p>
            </div>
          </div>
        ) : null}
      </Card>

      {status.score != null ? (
        <Card title="Your score" subtitle="Generated from skills, experience, education and CV relevance">
          <div className="status-score">
            <span className="status-score__value">{formatScore(status.score)}</span>
            <span className="status-score__label">out of 100</span>
          </div>
          <ScoreBreakdown breakdown={status.breakdown} score={status.score} />
        </Card>
      ) : (
        <Card title="Scoring pending">
          <p className="muted">
            Your score will appear here as soon as the engine finishes. You can refresh this page
            safely.
          </p>
        </Card>
      )}

      <Card title="Application details">
        <dl className="detail-list detail-list--compact">
          <div>
            <dt>Reference code</dt>
            <dd className="mono">{status.application_id}</dd>
          </div>
          {status.job_title ? (
            <div>
              <dt>Position</dt>
              <dd>{status.job_title}</dd>
            </div>
          ) : null}
          <div>
            <dt>Job ID</dt>
            <dd className="mono">{status.job_id}</dd>
          </div>
          <div>
            <dt>Submitted</dt>
            <dd>{formatDateTime(status.applied_at)}</dd>
          </div>
          <div>
            <dt>Last update</dt>
            <dd>{status.scored_at ? formatRelative(status.scored_at) : 'Awaiting scoring'}</dd>
          </div>
        </dl>
      </Card>

      <div className="row row--wrap" style={{ justifyContent: 'center' }}>
        <Button variant="secondary" icon="refresh" onClick={() => statusApi.refresh()}>
          Refresh status
        </Button>
        <Button
          variant="ghost"
          icon="link"
          onClick={async () => {
            const url = `${window.location.origin}/status/${encodeURIComponent(status.application_id)}`;
            try {
              await navigator.clipboard?.writeText(url);
              toast.success('Copied', 'Status tracking link copied to clipboard.');
            } catch {
              toast.info('Status link', url);
            }
          }}
        >
          Copy tracking link
        </Button>
        <Button variant="ghost" icon="search" onClick={() => navigate('/status')}>
          Track another application
        </Button>
      </div>
    </div>
  );
}
