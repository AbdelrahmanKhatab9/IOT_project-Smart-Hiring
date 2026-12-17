import { useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import ErrorState from '../components/ErrorState';
import FileDropzone from '../components/FileDropzone';
import Icon from '../components/Icon';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import { useApi } from '../hooks/useApi';
import { useToast } from '../hooks/useToast';
import {
  clearSavedCandidateProfile,
  getSavedCandidateProfile,
  saveCandidateProfile,
  saveRecentApplication,
  submitApplication,
} from '../services/applications';
import { getPublicJob } from '../services/jobs';
import { EDUCATION_LEVELS } from '../utils/constants';
import { formatDate, safeArray, titleCase } from '../utils/format';

const EMPTY_FORM = {
  name: '',
  email: '',
  phone: '',
  location: '',
  years_experience: '',
  education: 'BACHELOR',
  skills: '',
  cv_text: '',
};

function validate(values, file) {
  const errors = {};
  if (!values.name.trim()) errors.name = 'Your full name is required.';
  if (!values.email.trim()) {
    errors.email = 'Your email is required.';
  } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(values.email.trim())) {
    errors.email = 'Enter a valid email address.';
  }
  const years = Number(values.years_experience || 0);
  if (!Number.isFinite(years) || years < 0 || years > 60) {
    errors.years_experience = 'Enter a number between 0 and 60.';
  }
  if (!file && !values.cv_text.trim()) {
    errors.cv = 'Upload a CV or paste your CV text.';
  }
  return errors;
}

export default function ApplyPage() {
  const { jobId } = useParams();
  const toast = useToast();
  const jobApi = useApi(({ signal }) => getPublicJob(jobId, { signal }), [jobId]);
  const job = jobApi.data;

  const [values, setValues] = useState(() => {
    const saved = getSavedCandidateProfile();
    return saved ? { ...EMPTY_FORM, ...saved } : EMPTY_FORM;
  });
  const [hasSavedProfile, setHasSavedProfile] = useState(() => {
    const saved = getSavedCandidateProfile();
    return Boolean(saved?.name || saved?.email);
  });
  const [file, setFile] = useState(null);
  const [errors, setErrors] = useState({});
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState(null);
  const [result, setResult] = useState(null);

  const requiredSkills = job?.required_skills || [];
  const niceSkills = job?.nice_to_have_skills || [];
  const jobSkillSuggestions = useMemo(() => {
    const seen = new Set();
    const out = [];
    for (const entry of [...requiredSkills, ...niceSkills]) {
      const name = (typeof entry === 'string' ? entry : entry?.name || '').trim();
      const key = name.toLowerCase();
      if (name && !seen.has(key)) {
        seen.add(key);
        out.push(name);
      }
    }
    return out;
  }, [requiredSkills, niceSkills]);
  const selectedSkillsSet = useMemo(
    () => new Set(safeArray(values.skills).map((item) => item.toLowerCase())),
    [values.skills],
  );
  const toggleSkill = (skillName) => {
    const current = safeArray(values.skills);
    const key = skillName.toLowerCase();
    const next = current.some((item) => item.toLowerCase() === key)
      ? current.filter((item) => item.toLowerCase() !== key)
      : [...current, skillName];
    setValues((prev) => ({ ...prev, skills: next.join(', ') }));
  };
  const closed = Boolean(
    job?.status === 'CLOSED' ||
      (job?.closes_at && new Date(job.closes_at).getTime() <= Date.now()),
  );

  const update = (key) => (event) => {
    const value = event?.target ? event.target.value : event;
    setValues((current) => ({ ...current, [key]: value }));
    setErrors((current) => ({ ...current, [key]: undefined }));
  };

  const handleSubmit = async (event) => {
    event.preventDefault();
    if (submitting) return;

    const nextErrors = validate(values, file);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;

    setSubmitting(true);
    setSubmitError(null);
    try {
      const formData = new FormData();
      formData.append('name', values.name.trim());
      formData.append('email', values.email.trim());
      formData.append('phone', values.phone.trim());
      formData.append('location', values.location.trim());
      formData.append('years_experience', String(Number(values.years_experience || 0)));
      formData.append('education', values.education);
      formData.append('cv_text', values.cv_text.trim());
      safeArray(values.skills).forEach((skill) => formData.append('skills', skill));
      if (file) formData.append('cv', file, file.name);

      const response = await submitApplication(jobId, formData);
      saveCandidateProfile(values);
      setHasSavedProfile(true);
      saveRecentApplication({
        application_id: response?.application_id,
        job_id: response?.job_id ?? Number(jobId),
        job_title: job?.title || '',
        name: values.name.trim(),
        email: values.email.trim().toLowerCase(),
        applied_at: new Date().toISOString(),
      });
      setResult(response);
      toast.success('Application received', 'The scoring engine is reviewing your profile.');
    } catch (error) {
      setSubmitError(error);
      toast.error('Could not submit application', error.message);
    } finally {
      setSubmitting(false);
    }
  };

  const meta = useMemo(() => {
    if (!job) return [];
    return [
      job.location ? { icon: 'map-pin', label: job.location } : null,
      job.remote ? { icon: 'wifi', label: 'Remote' } : null,
      { icon: 'calendar', label: job.closes_at ? `Closes ${formatDate(job.closes_at)}` : 'No deadline' },
    ].filter(Boolean);
  }, [job]);

  if (jobApi.loading && !job) {
    return (
      <div className="public-page">
        <Skeleton width="55%" height={34} />
        <Skeleton width="38%" height={16} />
        <div className="public-apply-grid">
          <Skeleton width="100%" height={280} radius={16} />
          <Skeleton width="100%" height={420} radius={16} />
        </div>
      </div>
    );
  }

  if (jobApi.error) {
    return (
      <div className="public-page">
        <Card>
          <ErrorState
            error={jobApi.error}
            title={jobApi.error.isNotFound ? 'Job not found' : undefined}
            onRetry={() => jobApi.refresh()}
          />
        </Card>
      </div>
    );
  }

  if (!job) return null;

  if (result) {
    return (
      <div className="public-page public-page--narrow">
        <Card className="apply-success">
          <span className="apply-success__icon" aria-hidden="true">
            <Icon name="check-circle" size="xl" />
          </span>
          <h1>Application submitted</h1>
          <p>
            Thanks, {values.name.trim() || 'candidate'}. Your application for <strong>{job.title}</strong>{' '}
            is queued for scoring.
          </p>
          <div className="apply-success__id">
            <span className="field__label">Reference code</span>
            <code>{result.application_id}</code>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={async () => {
                try {
                  await navigator.clipboard?.writeText(result.application_id);
                  toast.success('Copied', 'Reference code copied to clipboard.');
                } catch {
                  toast.info('Reference code', result.application_id);
                }
              }}
            >
              Copy ID
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              icon="link"
              onClick={async () => {
                const url = `${window.location.origin}/status/${encodeURIComponent(result.application_id)}`;
                try {
                  await navigator.clipboard?.writeText(url);
                  toast.success('Copied', 'Direct status link copied to clipboard.');
                } catch {
                  toast.info('Status link', url);
                }
              }}
            >
              Copy link
            </Button>
          </div>
          <p className="muted">
            Keep this reference code handy, or check anytime using your email address.
          </p>
          <div className="row row--wrap" style={{ justifyContent: 'center' }}>
            <Button icon="target" to={`/status/${result.application_id}`}>
              Check my status
            </Button>
            <Button
              variant="secondary"
              icon="plus"
              onClick={() => {
                setResult(null);
                setValues(EMPTY_FORM);
                setFile(null);
                setErrors({});
              }}
            >
              Submit another application
            </Button>
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className="public-page">
      <Link to="/" className="back-link">
        <Icon name="arrow-left" size="sm" /> Browse open jobs
      </Link>

      <header className="apply-hero">
        <div>
          <span className="hero__eyebrow">Now hiring</span>
          <h1>{job.title}</h1>
          <div className="apply-hero__meta">
            {meta.map((item) => (
              <span key={item.label}>
                <Icon name={item.icon} size="sm" /> {item.label}
              </span>
            ))}
          </div>
        </div>
        <div className="apply-hero__badge">
          <Icon name={closed ? 'lock' : 'zap'} />
          <span>{closed ? 'Applications closed' : 'Open for applications'}</span>
        </div>
      </header>

      <div className="public-apply-grid">
        <aside className="page-stack page-stack--tight">
          <Card title="About the role">
            <p className="role-description">{job.description}</p>
          </Card>
          <Card title="What we are looking for">
            <div className="detail-section">
              <span className="detail-section__label">Required skills</span>
              <SkillChips skills={requiredSkills} showWeight emptyLabel="No required skills listed" />
            </div>
            <div className="detail-section">
              <span className="detail-section__label">Nice to have</span>
              <SkillChips skills={niceSkills} tone="nice" emptyLabel="None listed" />
            </div>
            <dl className="detail-list detail-list--compact">
              <div>
                <dt>Minimum experience</dt>
                <dd>{job.min_years_experience} years</dd>
              </div>
              <div>
                <dt>Minimum education</dt>
                <dd>{titleCase(job.min_education)}</dd>
              </div>
            </dl>
          </Card>
          <div className="alert alert--info">
            <span className="alert__icon" aria-hidden="true">
              <Icon name="shield" size="sm" />
            </span>
            <div className="alert__body">
              Applications are scored consistently on skills, experience, education and CV
              relevance. Reviewers see the same ranking for every candidate.
            </div>
          </div>
        </aside>

        <Card
          title="Apply for this role"
          subtitle="Takes about two minutes. Upload a PDF, DOCX or TXT CV, or paste your CV text."
        >
          {closed ? (
            <div className="alert alert--warning">
              <span className="alert__icon" aria-hidden="true">
                <Icon name="lock" size="sm" />
              </span>
              <div className="alert__body">
                <div className="alert__title">This role is closed</div>
                New applications are not being accepted right now. Check back later or contact the
                hiring team.
              </div>
            </div>
          ) : (
            <form onSubmit={handleSubmit} noValidate className="stack">
              {submitError ? (
                <div className="alert alert--danger" role="alert">
                  <span className="alert__icon" aria-hidden="true">
                    <Icon name="alert-triangle" size="sm" />
                  </span>
                  <div className="alert__body">
                    <div className="alert__title">Could not submit application</div>
                    {submitError.isClosed
                      ? 'This role closed while you were applying. Please try again later.'
                      : submitError.message}
                  </div>
                </div>
              ) : null}

              {hasSavedProfile ? (
                <div className="row row--between row--wrap" style={{ fontSize: '0.85rem' }}>
                  <span className="muted">
                    Pre-filled with your details from this device for faster applying.
                  </span>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      clearSavedCandidateProfile();
                      setValues(EMPTY_FORM);
                      setHasSavedProfile(false);
                    }}
                  >
                    Clear saved info
                  </Button>
                </div>
              ) : null}

              <div className="form-grid form-grid--2">
                <label className="field field--full">
                  <span className="field__label">
                    Full name <span className="field__required">*</span>
                  </span>
                  <input
                    className="input"
                    value={values.name}
                    onChange={update('name')}
                    autoComplete="name"
                    placeholder="Ada Lovelace"
                    aria-invalid={Boolean(errors.name)}
                  />
                  {errors.name ? <span className="field__error">{errors.name}</span> : null}
                </label>

                <label className="field">
                  <span className="field__label">
                    Email <span className="field__required">*</span>
                  </span>
                  <input
                    className="input"
                    type="email"
                    value={values.email}
                    onChange={update('email')}
                    autoComplete="email"
                    placeholder="ada@example.com"
                    aria-invalid={Boolean(errors.email)}
                  />
                  {errors.email ? <span className="field__error">{errors.email}</span> : null}
                </label>

                <label className="field">
                  <span className="field__label">Phone</span>
                  <input
                    className="input"
                    value={values.phone}
                    onChange={update('phone')}
                    autoComplete="tel"
                    placeholder="+20 100 000 0000"
                  />
                </label>

                <label className="field">
                  <span className="field__label">Location</span>
                  <input
                    className="input"
                    value={values.location}
                    onChange={update('location')}
                    autoComplete="address-level2"
                    placeholder="Cairo"
                  />
                </label>

                <label className="field">
                  <span className="field__label">Years of experience</span>
                  <input
                    className="input"
                    type="number"
                    min="0"
                    max="60"
                    step="0.5"
                    value={values.years_experience}
                    onChange={update('years_experience')}
                    aria-invalid={Boolean(errors.years_experience)}
                  />
                  {errors.years_experience ? (
                    <span className="field__error">{errors.years_experience}</span>
                  ) : null}
                </label>

                <label className="field field--full">
                  <span className="field__label">Highest education</span>
                  <select className="select" value={values.education} onChange={update('education')}>
                    {EDUCATION_LEVELS.map((level) => (
                      <option key={level} value={level}>
                        {titleCase(level)}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="field field--full">
                  <span className="field__label">Skills</span>
                  <input
                    className="input"
                    value={values.skills}
                    onChange={update('skills')}
                    placeholder="Go, PostgreSQL, Kafka, React"
                  />
                  {jobSkillSuggestions.length > 0 ? (
                    <div className="row row--wrap" style={{ gap: 6, marginTop: 4 }}>
                      <span className="muted" style={{ fontSize: '0.78rem' }}>
                        Quick add:
                      </span>
                      {jobSkillSuggestions.map((skill) => {
                        const active = selectedSkillsSet.has(skill.toLowerCase());
                        return (
                          <button
                            key={skill}
                            type="button"
                            className={`btn btn--sm ${active ? 'btn--secondary' : 'btn--ghost'}`}
                            style={{ padding: '2px 8px', minHeight: 'auto', fontSize: '0.78rem' }}
                            onClick={() => toggleSkill(skill)}
                          >
                            {active ? `✓ ${skill}` : `+ ${skill}`}
                          </button>
                        );
                      })}
                    </div>
                  ) : null}
                  <span className="field__hint">
                    Comma separated. We also extract skills automatically from your CV.
                  </span>
                </label>

                <div className="field field--full">
                  <span className="field__label">Your CV</span>
                  <FileDropzone
                    file={file}
                    onFile={(next) => {
                      setFile(next);
                      setErrors((current) => ({ ...current, cv: undefined }));
                    }}
                    disabled={submitting}
                  />
                  {errors.cv ? <span className="field__error">{errors.cv}</span> : null}
                </div>

                <label className="field field--full">
                  <span className="field__label">Or paste your CV text</span>
                  <textarea
                    className="textarea"
                    rows={7}
                    value={values.cv_text}
                    onChange={update('cv_text')}
                    placeholder="Paste your experience, projects and education here if you do not have a file."
                  />
                  <span className="field__hint">
                    {file
                      ? 'Your uploaded file is used first. Text is a fallback if extraction fails.'
                      : 'Used only when no file is uploaded.'}
                  </span>
                </label>
              </div>

              <div className="form-actions">
                <Button
                  type="submit"
                  icon="upload"
                  loading={submitting}
                  disabled={submitting}
                >
                  Submit application
                </Button>
                <span className="field__hint">
                  By applying you agree to have your CV processed for this role.
                </span>
              </div>
            </form>
          )}
        </Card>
      </div>
    </div>
  );
}
