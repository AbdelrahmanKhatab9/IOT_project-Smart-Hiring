import { useEffect, useMemo, useState } from 'react';
import { Link, useOutletContext, useParams } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import ScoreBar from '../components/ScoreBar';
import ScoreBreakdown from '../components/ScoreBreakdown';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import { DecisionBadge, ExtractionBadge, ProcessingBadge } from '../components/Badge';
import { useApi } from '../hooks/useApi';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useToast } from '../hooks/useToast';
import {
  addApplicationNote,
  fetchApplicationCvBlob,
  getApplication,
  getApplicationNotes,
  scoreApplication,
  setDecision,
} from '../services/applications';
import { DECISIONS, DECISION_LABELS } from '../utils/constants';
import { DECISION_REASON_PRESETS, PRIVATE_NOTE_PRESETS } from '../utils/decisionReasons';
import {
  candidateName,
  formatBytes,
  formatDateTime,
  formatRelative,
  formatScore,
  titleCase,
} from '../utils/format';

const LIVE_TYPES = ['APPLICATION_SCORED', 'DECISION_CHANGED', 'RESCORE_COMPLETED'];

export default function ApplicationDetailPage() {
  const { jobId, applicationId } = useParams();
  const { job, lastEvent } = useOutletContext();
  const toast = useToast();
  const revision = useLiveRefresh(lastEvent, LIVE_TYPES, { delay: 500 });

  const appApi = useApi(
    ({ signal }) => getApplication(jobId, applicationId, { signal }),
    [jobId, applicationId, revision],
  );
  const notesApi = useApi(
    ({ signal }) => getApplicationNotes(jobId, applicationId, { signal }),
    [jobId, applicationId, revision],
  );
  const app = appApi.data;

  const [decision, setDecisionValue] = useState('NEW');
  const [note, setNote] = useState('');
  const [saving, setSaving] = useState(false);
  const [privateNote, setPrivateNote] = useState('');
  const [noteAuthor, setNoteAuthor] = useState('Recruiter');
  const [savingPrivateNote, setSavingPrivateNote] = useState(false);
  const [rescoring, setRescoring] = useState(false);
  const [downloadingCv, setDownloadingCv] = useState(false);
  const [previewingPdf, setPreviewingPdf] = useState(false);
  const [pdfPreviewUrl, setPdfPreviewUrl] = useState('');

  useEffect(() => {
    return () => {
      if (pdfPreviewUrl) URL.revokeObjectURL(pdfPreviewUrl);
    };
  }, [pdfPreviewUrl]);

  useEffect(() => {
    if (!app) return;
    setDecisionValue(app.decision || 'NEW');
    setNote(app.decision_note || '');
  }, [app?.application_id, app?.decision, app?.decision_note]);

  const identity = useMemo(() => {
    if (!app) return {};
    return {
      name: candidateName(app, job?.blind_review),
      email: app.email,
      phone: app.phone,
      location: app.location,
    };
  }, [app, job?.blind_review]);

  const handleDecision = async (nextDecision) => {
    if (!app || saving) return;
    setSaving(true);
    try {
      await setDecision(jobId, applicationId, nextDecision, note.trim(), {
        actor: noteAuthor.trim() || 'Recruiter',
      });
      setDecisionValue(nextDecision);
      toast.success('Decision saved', `Candidate marked as ${DECISION_LABELS[nextDecision] || nextDecision}.`);
      appApi.refresh({ silent: true });
      notesApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not save decision', error.message);
    } finally {
      setSaving(false);
    }
  };

  const handleAddPrivateNote = async (event) => {
    event.preventDefault();
    if (!privateNote.trim() || savingPrivateNote) return;
    setSavingPrivateNote(true);
    try {
      await addApplicationNote(jobId, applicationId, privateNote.trim(), noteAuthor.trim() || 'Recruiter');
      setPrivateNote('');
      toast.success('Private note added', 'Saved to recruiter notes and activity history.');
      notesApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not save private note', error.message);
    } finally {
      setSavingPrivateNote(false);
    }
  };

  const handleRescore = async () => {
    if (!app || rescoring) return;
    setRescoring(true);
    try {
      await scoreApplication(jobId, applicationId);
      toast.info('Rescore queued', 'The worker will score this application again.');
      appApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not queue rescoring', error.message);
    } finally {
      setRescoring(false);
    }
  };

  const handleDownloadCv = async () => {
    if (!app || downloadingCv) return;
    setDownloadingCv(true);
    try {
      const { blob, filename } = await fetchApplicationCvBlob(jobId, applicationId);
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 4000);
      toast.success('Download started', filename);
    } catch (error) {
      toast.error('Could not download CV', error.message);
    } finally {
      setDownloadingCv(false);
    }
  };

  const handleTogglePdfPreview = async () => {
    if (pdfPreviewUrl) {
      URL.revokeObjectURL(pdfPreviewUrl);
      setPdfPreviewUrl('');
      return;
    }
    if (!app || previewingPdf) return;
    setPreviewingPdf(true);
    try {
      const { blob } = await fetchApplicationCvBlob(jobId, applicationId, { inline: true });
      setPdfPreviewUrl(URL.createObjectURL(blob));
    } catch (error) {
      toast.error('Could not preview PDF', error.message);
    } finally {
      setPreviewingPdf(false);
    }
  };

  if (appApi.loading && !app) {
    return (
      <div className="page-stack">
        <Skeleton width={160} height={14} />
        <Skeleton width="45%" height={34} />
        <div className="stat-grid">
          {[0, 1, 2, 3].map((index) => (
            <Skeleton key={index} height={92} radius={14} />
          ))}
        </div>
        <Skeleton width="100%" height={260} radius={16} />
      </div>
    );
  }

  if (appApi.error) {
    return (
      <Card>
        <ErrorState
          error={appApi.error}
          title={appApi.error.isNotFound ? 'Application not found' : undefined}
          onRetry={() => appApi.refresh()}
        />
        <div className="row" style={{ justifyContent: 'center', marginTop: 12 }}>
          <Button variant="secondary" size="sm" icon="arrow-left" to={`/admin/jobs/${jobId}/applications`}>
            Back to applications
          </Button>
        </div>
      </Card>
    );
  }

  if (!app) return null;

  const cv = app.cv;
  const fullCvText = (app.cv_text || cv?.full_text || cv?.excerpt || '').trim();
  const canDownloadCv = !job?.blind_review && Boolean(cv?.downloadable || fullCvText);
  const isPdfUpload =
    !job?.blind_review &&
    Boolean(cv?.downloadable) &&
    (cv?.file_type === 'application/pdf' || /\.pdf$/i.test(cv?.original_filename || ''));
  const decisionPresets = DECISION_REASON_PRESETS[decision] || [];
  const matched = app.matched_skills || [];
  const missing = app.missing_skills || [];

  return (
    <div className="page-stack">
      <Link to={`/admin/jobs/${jobId}/applications`} className="back-link">
        <Icon name="arrow-left" size="sm" /> Back to applications
      </Link>

      <header className="candidate-header">
        <div className="candidate-header__identity">
          <Avatar name={identity.name} hidden={job?.blind_review || !app.name} size="xl" />
          <div>
            <div className="row row--wrap" style={{ gap: 8 }}>
              <h2 className="candidate-header__name">{identity.name}</h2>
              <ProcessingBadge value={app.processing_status} />
              <DecisionBadge value={app.decision} />
              {app.knocked_out ? <span className="badge badge--danger badge--dot">Knocked out</span> : null}
            </div>
            <div className="candidate-header__meta">
              {identity.email ? <span><Icon name="mail" size="sm" />{identity.email}</span> : null}
              {identity.phone ? <span><Icon name="phone" size="sm" />{identity.phone}</span> : null}
              {identity.location ? <span><Icon name="map-pin" size="sm" />{identity.location}</span> : null}
              <span><Icon name="calendar" size="sm" />Applied {formatDateTime(app.applied_at)}</span>
            </div>
          </div>
        </div>
        <div className="candidate-header__score">
          <span className="candidate-header__score-value">
            {app.score == null ? '—' : formatScore(app.score)}
          </span>
          <span className="candidate-header__score-label">out of 100</span>
          <ScoreBar value={app.score || 0} showValue={false} />
          <Button
            variant="secondary"
            size="sm"
            icon="refresh"
            onClick={handleRescore}
            loading={rescoring}
          >
            Rescore
          </Button>
        </div>
      </header>

      <div className="detail-layout">
        <div className="page-stack page-stack--tight">
          <Card title="Score breakdown" subtitle="How the engine evaluated this candidate">
            <ScoreBreakdown breakdown={app.breakdown} score={app.score} weights={job?.weights} />
          </Card>

          <Card
            title="Skill signal"
            subtitle={`${matched.length} matched · ${missing.length} missing`}
          >
            <div className="detail-section">
              <span className="detail-section__label">Matched skills</span>
              <SkillChips skills={matched} tone="matched" emptyLabel="No matched skills yet" />
            </div>
            <div className="detail-section">
              <span className="detail-section__label">Missing required skills</span>
              <SkillChips skills={missing} tone="missing" emptyLabel="None missing" />
            </div>
            <div className="detail-section">
              <span className="detail-section__label">Declared skills</span>
              <SkillChips skills={app.skills} emptyLabel="No skills declared" />
            </div>
          </Card>

          <Card
            title="CV"
            subtitle={cv ? cv.original_filename : 'No CV document stored'}
            actions={
              <div className="row row--wrap" style={{ gap: 8 }}>
                {cv?.extraction_status ? <ExtractionBadge value={cv.extraction_status} /> : null}
                {isPdfUpload ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    icon="eye"
                    onClick={handleTogglePdfPreview}
                    loading={previewingPdf}
                  >
                    {pdfPreviewUrl ? 'Hide PDF' : 'Preview PDF'}
                  </Button>
                ) : null}
                {canDownloadCv ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    icon="download"
                    onClick={handleDownloadCv}
                    loading={downloadingCv}
                  >
                    Download CV
                  </Button>
                ) : null}
              </div>
            }
          >
            {job?.blind_review ? (
              <p className="muted">
                CV contents and file downloads are hidden while blind review is enabled for this
                role.
              </p>
            ) : (
              <>
                {cv ? (
                  <dl className="detail-list detail-list--compact">
                    <div>
                      <dt>File type</dt>
                      <dd>{cv.file_type || '—'}</dd>
                    </div>
                    <div>
                      <dt>Size</dt>
                      <dd>{cv.size_bytes ? formatBytes(cv.size_bytes) : '—'}</dd>
                    </div>
                    {cv.pages ? (
                      <div>
                        <dt>Pages</dt>
                        <dd>{cv.pages}</dd>
                      </div>
                    ) : null}
                  </dl>
                ) : null}

                {pdfPreviewUrl ? (
                  <iframe
                    title="Candidate CV PDF preview"
                    src={pdfPreviewUrl}
                    style={{
                      width: '100%',
                      height: 540,
                      border: '1px solid var(--border-subtle)',
                      borderRadius: 'var(--radius-md)',
                      marginTop: 12,
                      background: '#fff',
                    }}
                  />
                ) : null}

                {fullCvText ? (
                  <div className="stack stack--sm" style={{ marginTop: 12 }}>
                    <div className="row row--between">
                      <span className="detail-section__label">Full CV text</span>
                      <span className="muted" style={{ fontSize: '0.76rem' }}>
                        {fullCvText.length.toLocaleString()} characters
                      </span>
                    </div>
                    <pre
                      className="cv-excerpt"
                      style={{
                        maxHeight: 500,
                        overflow: 'auto',
                        whiteSpace: 'pre-wrap',
                        wordBreak: 'break-word',
                        fontFamily: 'inherit',
                        margin: 0,
                      }}
                    >
                      {fullCvText}
                    </pre>
                  </div>
                ) : (
                  <p className="muted">
                    No extracted text is available for this candidate.
                    {canDownloadCv ? ' Use Download CV above to inspect the original file.' : ''}
                  </p>
                )}
              </>
            )}
          </Card>
        </div>

        <div className="page-stack page-stack--tight">
          <Card title="Candidate profile">
            <dl className="detail-list detail-list--compact">
              <div>
                <dt>Years of experience</dt>
                <dd>{app.years_experience}</dd>
              </div>
              <div>
                <dt>Education</dt>
                <dd>{titleCase(app.education)}</dd>
              </div>
              <div>
                <dt>Processing status</dt>
                <dd><ProcessingBadge value={app.processing_status} /></dd>
              </div>
              <div>
                <dt>Scored</dt>
                <dd>{app.scored_at ? formatRelative(app.scored_at) : 'Not scored yet'}</dd>
              </div>
              <div>
                <dt>Scored job version</dt>
                <dd>{app.scored_version == null ? '—' : `v${app.scored_version}`}</dd>
              </div>
              <div>
                <dt>Application ID</dt>
                <dd className="mono">{app.application_id}</dd>
              </div>
            </dl>
          </Card>

          <Card title="Decision" subtitle="Record the outcome of this review">
            <div className="decision-options decision-options--grid">
              {DECISIONS.map((value) => (
                <button
                  key={value}
                  type="button"
                  className={`decision-chip decision-chip--${value.toLowerCase()} ${
                    decision === value ? 'is-active' : ''
                  }`.trim()}
                  onClick={() => setDecisionValue(value)}
                  aria-pressed={decision === value}
                >
                  {DECISION_LABELS[value]}
                </button>
              ))}
            </div>
            <label className="field" style={{ marginTop: 14 }}>
              <span className="field__label">Message to candidate (reason)</span>
              <textarea
                className="textarea"
                rows={4}
                value={note}
                maxLength={1000}
                onChange={(event) => setNote(event.target.value)}
                placeholder="Explain the reason for shortlisting, rejecting, or hiring (shown on the candidate's application tracker)…"
              />
              <span className="field__hint">
                Visible on the candidate&apos;s application tracker · {note.length}/1000 characters
              </span>
            </label>
            {decisionPresets.length > 0 ? (
              <div className="stack stack--sm" style={{ marginTop: 10 }}>
                <span className="detail-section__label">Quick reason templates</span>
                {decisionPresets.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    className="btn btn--ghost btn--sm"
                    style={{
                      justifyContent: 'flex-start',
                      textAlign: 'left',
                      height: 'auto',
                      padding: '5px 8px',
                      whiteSpace: 'normal',
                    }}
                    onClick={() => setNote(preset)}
                  >
                    {preset}
                  </button>
                ))}
              </div>
            ) : null}
            <div className="row row--between" style={{ marginTop: 12 }}>
              <span className="muted" style={{ fontSize: '0.78rem' }}>
                {app.decision_note ? `Saved note: ${app.decision_note}` : 'No saved note yet.'}
              </span>
              <Button
                size="sm"
                onClick={() => handleDecision(decision)}
                loading={saving}
                disabled={decision === app.decision && note === (app.decision_note || '')}
              >
                Save decision
              </Button>
            </div>
          </Card>

          <Card title="Quick actions">
            <div className="stack stack--sm">
              <Button
                variant="success"
                size="sm"
                icon="check-circle"
                onClick={() => handleDecision('HIRED')}
                loading={saving && decision === 'HIRED'}
                block
              >
                Mark as hired
              </Button>
              <Button
                variant="secondary"
                size="sm"
                icon="users"
                onClick={() => handleDecision('SHORTLISTED')}
                loading={saving && decision === 'SHORTLISTED'}
                block
              >
                Shortlist
              </Button>
              <Button
                variant="danger-ghost"
                size="sm"
                icon="close"
                onClick={() => handleDecision('REJECTED')}
                loading={saving && decision === 'REJECTED'}
                block
              >
                Reject
              </Button>
            </div>
          </Card>

          <Card
            title="Private recruiter notes & activity"
            subtitle="Internal evaluation log · never shown to candidates"
          >
            <form className="stack stack--sm" onSubmit={handleAddPrivateNote}>
              <label className="field">
                <span className="field__label">Reviewer name</span>
                <input
                  className="input input--sm"
                  type="text"
                  maxLength={80}
                  value={noteAuthor}
                  onChange={(event) => setNoteAuthor(event.target.value)}
                  placeholder="Recruiter"
                />
              </label>
              <label className="field">
                <span className="field__label">Add private note</span>
                <textarea
                  className="textarea"
                  rows={3}
                  maxLength={2000}
                  value={privateNote}
                  onChange={(event) => setPrivateNote(event.target.value)}
                  placeholder="e.g. Strong technical background. Interview scheduled."
                />
              </label>
              <div className="row" style={{ flexWrap: 'wrap', gap: 6 }}>
                {PRIVATE_NOTE_PRESETS.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    className="btn btn--ghost btn--sm"
                    onClick={() => setPrivateNote(preset)}
                  >
                    {preset}
                  </button>
                ))}
              </div>
              <div className="row row--end">
                <Button
                  type="submit"
                  size="sm"
                  loading={savingPrivateNote}
                  disabled={!privateNote.trim()}
                >
                  Add private note
                </Button>
              </div>
            </form>

            <div className="stack stack--sm" style={{ marginTop: 16 }}>
              <span className="detail-section__label">Saved private notes</span>
              {(notesApi.data?.notes || []).length === 0 ? (
                <p className="muted" style={{ margin: 0, fontSize: '0.82rem' }}>
                  No private recruiter notes yet.
                </p>
              ) : (
                (notesApi.data?.notes || []).map((entry) => (
                  <div
                    key={entry.id}
                    style={{
                      padding: '8px 10px',
                      borderRadius: 'var(--radius-sm)',
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--surface-1)',
                    }}
                  >
                    <div className="row row--between" style={{ fontSize: '0.76rem' }}>
                      <strong>{entry.author || 'Recruiter'}</strong>
                      <span className="muted">{formatDateTime(entry.created_at)}</span>
                    </div>
                    <p style={{ margin: '4px 0 0', fontSize: '0.86rem', whiteSpace: 'pre-wrap' }}>
                      {entry.content}
                    </p>
                  </div>
                ))
              )}
            </div>

            <div className="stack stack--sm" style={{ marginTop: 16 }}>
              <span className="detail-section__label">Activity history</span>
              {(notesApi.data?.activities || []).length === 0 ? (
                <p className="muted" style={{ margin: 0, fontSize: '0.82rem' }}>
                  No status changes recorded yet.
                </p>
              ) : (
                (notesApi.data?.activities || []).map((act) => (
                  <div
                    key={act.id}
                    style={{
                      fontSize: '0.8rem',
                      padding: '6px 0',
                      borderBottom: '1px solid var(--border-subtle)',
                    }}
                  >
                    <div className="row row--between">
                      <span>
                        <strong>{act.actor || 'Recruiter'}</strong>{' '}
                        {act.action === 'DECISION_CHANGED'
                          ? `changed decision${act.old_value ? ` ${act.old_value}` : ''} → ${act.new_value}`
                          : 'added a private note'}
                      </span>
                      <span className="muted">{formatDateTime(act.created_at)}</span>
                    </div>
                    {act.details ? (
                      <div className="muted" style={{ marginTop: 2 }}>{act.details}</div>
                    ) : null}
                  </div>
                ))
              )}
            </div>
          </Card>
        </div>
      </div>
    </div>
  );
}
