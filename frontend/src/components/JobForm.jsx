import { useId, useMemo, useState } from 'react';
import Button from './Button';
import Icon from './Icon';
import {
  DEFAULT_WEIGHTS,
  EDUCATION_LEVELS,
  SKILL_SUGGESTIONS,
  WEIGHT_FIELDS,
} from '../utils/constants';
import { errorMessage } from '../services/api';
import { formatPercent, titleCase } from '../utils/format';

function toLocalInput(value) {
  const date = value ? new Date(value) : null;
  if (!date || Number.isNaN(date.getTime())) return '';
  const offset = date.getTimezoneOffset() * 60000;
  return new Date(date.getTime() - offset).toISOString().slice(0, 16);
}

function buildState(job) {
  return {
    title: job?.title || '',
    description: job?.description || '',
    location: job?.location || '',
    remote: Boolean(job?.remote),
    requiredSkills:
      job?.required_skills?.length > 0
        ? job.required_skills.map((skill) => ({
            name: skill.name || '',
            weight: skill.weight ?? 3,
            must_have: Boolean(skill.must_have),
          }))
        : [{ name: '', weight: 5, must_have: true }],
    niceToHave: (job?.nice_to_have_skills || []).join(', '),
    minYears: job?.min_years_experience ?? 0,
    minEducation: job?.min_education || 'BACHELOR',
    weights: { ...DEFAULT_WEIGHTS, ...(job?.weights || {}) },
    topN: job?.top_n ?? 10,
    blindReview: Boolean(job?.blind_review),
    closesAt: toLocalInput(job?.closes_at),
  };
}

function splitList(value) {
  return String(value || '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

export default function JobForm({
  initialJob,
  mode = 'create',
  onSubmit,
  onCancel,
  submitting = false,
  error = null,
}) {
  const uid = useId();
  const fieldId = (name) => `${uid}-${name}`;
  const [form, setForm] = useState(() => buildState(initialJob));
  const [errors, setErrors] = useState({});
  const [skillError, setSkillError] = useState('');

  const weightSum = useMemo(
    () =>
      WEIGHT_FIELDS.reduce((sum, field) => sum + (Number(form.weights[field.key]) || 0), 0),
    [form.weights],
  );
  const weightsBalanced = Math.abs(weightSum - 1) <= 0.01;

  const patch = (updates) => setForm((current) => ({ ...current, ...updates }));

  const patchWeight = (key, value) =>
    setForm((current) => ({
      ...current,
      weights: { ...current.weights, [key]: value },
    }));

  const patchSkill = (index, updates) =>
    setForm((current) => ({
      ...current,
      requiredSkills: current.requiredSkills.map((skill, skillIndex) =>
        skillIndex === index ? { ...skill, ...updates } : skill,
      ),
    }));

  const addSkill = (name = '') => {
    setForm((current) => {
      if (name && current.requiredSkills.some((skill) => skill.name.toLowerCase() === name.toLowerCase())) {
        return current;
      }
      return {
        ...current,
        requiredSkills: [...current.requiredSkills, { name, weight: 3, must_have: false }],
      };
    });
  };

  const removeSkill = (index) => {
    setForm((current) => ({
      ...current,
      requiredSkills:
        current.requiredSkills.length <= 1
          ? current.requiredSkills
          : current.requiredSkills.filter((_, skillIndex) => skillIndex !== index),
    }));
  };

  const normalizeWeights = () => {
    const keys = WEIGHT_FIELDS.map((field) => field.key);
    const values = keys.map((key) => Math.max(0, Number(form.weights[key]) || 0));
    const total = values.reduce((sum, value) => sum + value, 0);
    if (total <= 0) {
      patch({ weights: { ...DEFAULT_WEIGHTS } });
      return;
    }
    const normalized = values.map((value) => Number((value / total).toFixed(2)));
    const diff = Number((1 - normalized.reduce((sum, value) => sum + value, 0)).toFixed(2));
    normalized[0] = Number((normalized[0] + diff).toFixed(2));
    patch({
      weights: keys.reduce((acc, key, index) => {
        acc[key] = normalized[index];
        return acc;
      }, {}),
    });
  };

  const validate = () => {
    const next = {};
    if (!form.title.trim()) next.title = 'Give the role a title.';
    if (!form.description.trim()) next.description = 'Describe the role so CV similarity can work.';
    if (form.requiredSkills.length === 0) next.requiredSkills = 'Add at least one required skill.';
    const namedSkills = form.requiredSkills.filter((skill) => skill.name.trim());
    if (namedSkills.length === 0) next.requiredSkills = 'Add at least one required skill.';
    if (form.requiredSkills.some((skill) => !skill.name.trim() && Number(skill.weight) > 0)) {
      next.requiredSkills = 'Every skill row needs a name, or remove the empty row.';
    }
    if (form.requiredSkills.some((skill) => !(Number(skill.weight) > 0))) {
      next.requiredSkills = 'Skill weights must be greater than zero.';
    }
    if (!weightsBalanced) next.weights = 'Scoring weights must add up to 1.00.';
    const topN = Number(form.topN);
    if (!Number.isInteger(topN) || topN < 1 || topN > 100) {
      next.topN = 'Top N must be a whole number from 1 to 100.';
    }
    if (Number(form.minYears) < 0 || !Number.isFinite(Number(form.minYears))) {
      next.minYears = 'Minimum experience cannot be negative.';
    }
    if (form.closesAt && new Date(form.closesAt).getTime() < Date.now()) {
      next.closesAt = 'The closing date should be in the future.';
    }
    setErrors(next);
    if (Object.keys(next).length > 0) {
      setSkillError(next.requiredSkills || '');
      return false;
    }
    setSkillError('');
    return true;
  };

  const handleSubmit = (event) => {
    event.preventDefault();
    if (!validate()) return;
    const payload = {
      ...(mode === 'edit' && initialJob?.job_id ? { job_id: initialJob.job_id } : {}),
      title: form.title.trim(),
      description: form.description.trim(),
      location: form.location.trim(),
      remote: form.remote,
      required_skills: form.requiredSkills
        .filter((skill) => skill.name.trim())
        .map((skill) => ({
          name: skill.name.trim(),
          weight: Math.max(0, Number(skill.weight) || 1),
          must_have: Boolean(skill.must_have),
        })),
      nice_to_have_skills: splitList(form.niceToHave),
      min_years_experience: Math.max(0, Number(form.minYears) || 0),
      min_education: form.minEducation,
      weights: WEIGHT_FIELDS.reduce((acc, field) => {
        acc[field.key] = Number(form.weights[field.key]) || 0;
        return acc;
      }, {}),
      top_n: Number(form.topN),
      blind_review: form.blindReview,
      closes_at: form.closesAt ? new Date(form.closesAt).toISOString() : null,
    };
    onSubmit?.(payload);
  };

  return (
    <form onSubmit={handleSubmit} noValidate>
      {error ? (
        <div className="alert alert--danger" style={{ marginBottom: 16 }} role="alert">
          <span className="alert__icon" aria-hidden="true">
            <Icon name="alert-triangle" size="sm" />
          </span>
          <div className="alert__body">
            <div className="alert__title">Could not save this role</div>
            {errorMessage(error)}
            {error?.details?.length ? (
              <ul className="alert__details">
                {error.details.map((detail, index) => (
                  <li key={index}>{detail}</li>
                ))}
              </ul>
            ) : null}
          </div>
        </div>
      ) : null}

      <section className="form-section">
        <h3 className="form-section__title">
          <Icon name="briefcase" size="sm" /> Role basics
        </h3>
        <div className="form-grid form-grid--2">
          <div className="field field--full">
            <label className="field__label" htmlFor={fieldId('title')}>
              Job title <span className="field__required">*</span>
            </label>
            <input
              id={fieldId('title')}
              className="input"
              value={form.title}
              onChange={(event) => patch({ title: event.target.value })}
              placeholder="Senior Backend Engineer"
              aria-invalid={Boolean(errors.title)}
              aria-describedby={errors.title ? fieldId('title-error') : undefined}
              data-autofocus
            />
            {errors.title ? (
              <span className="field__error" id={fieldId('title-error')}>
                {errors.title}
              </span>
            ) : null}
          </div>

          <div className="field field--full">
            <label className="field__label" htmlFor={fieldId('description')}>
              Description <span className="field__required">*</span>
            </label>
            <textarea
              id={fieldId('description')}
              className="textarea"
              rows={4}
              value={form.description}
              onChange={(event) => patch({ description: event.target.value })}
              placeholder="Build high-throughput event pipelines with Kafka and Redis…"
              aria-invalid={Boolean(errors.description)}
            />
            <span className="field__hint">
              The description feeds CV text similarity, so include the technologies and outcomes that
              matter.
            </span>
            {errors.description ? <span className="field__error">{errors.description}</span> : null}
          </div>

          <div className="field">
            <label className="field__label" htmlFor={fieldId('location')}>
              Location
            </label>
            <input
              id={fieldId('location')}
              className="input"
              value={form.location}
              onChange={(event) => patch({ location: event.target.value })}
              placeholder="Cairo"
            />
          </div>

          <div className="field">
            <span className="field__label">Work arrangement</span>
            <label className="check-row" htmlFor={fieldId('remote')}>
              <input
                id={fieldId('remote')}
                type="checkbox"
                checked={form.remote}
                onChange={(event) => patch({ remote: event.target.checked })}
              />
              <span className="check-row__text">
                <strong>Remote friendly</strong>
                Candidates can work from anywhere.
              </span>
            </label>
          </div>
        </div>
      </section>

      <section className="form-section">
        <h3 className="form-section__title">
          <Icon name="target" size="sm" /> Requirements
        </h3>
        <div className="form-grid form-grid--2">
          <div className="field">
            <label className="field__label" htmlFor={fieldId('min-years')}>
              Minimum years of experience
            </label>
            <input
              id={fieldId('min-years')}
              className="input"
              type="number"
              min="0"
              step="1"
              value={form.minYears}
              onChange={(event) => patch({ minYears: event.target.value })}
              aria-invalid={Boolean(errors.minYears)}
            />
            {errors.minYears ? <span className="field__error">{errors.minYears}</span> : null}
            <span className="field__hint">Candidates below the minimum are still scored, not rejected.</span>
          </div>

          <div className="field">
            <label className="field__label" htmlFor={fieldId('min-education')}>
              Minimum education
            </label>
            <select
              id={fieldId('min-education')}
              className="select"
              value={form.minEducation}
              onChange={(event) => patch({ minEducation: event.target.value })}
            >
              {EDUCATION_LEVELS.map((level) => (
                <option key={level} value={level}>
                  {level === 'HIGH_SCHOOL' ? 'High school' : titleCase(level)}
                </option>
              ))}
            </select>
          </div>

          <div className="field field--full">
            <span className="field__label">
              Required skills <span className="field__required">*</span>
            </span>
            <div className="skill-editor">
              <div className="skill-editor__head" aria-hidden="true">
                <span>Skill</span>
                <span>Weight</span>
                <span>Must-have</span>
                <span />
              </div>
              {form.requiredSkills.map((skill, index) => (
                <div className="skill-editor__row" key={index}>
                  <input
                    className="input"
                    value={skill.name}
                    onChange={(event) => patchSkill(index, { name: event.target.value })}
                    placeholder="e.g. go"
                    aria-label={`Required skill ${index + 1} name`}
                  />
                  <input
                    className="input"
                    type="number"
                    min="0.1"
                    step="0.5"
                    value={skill.weight}
                    onChange={(event) => patchSkill(index, { weight: event.target.value })}
                    aria-label={`Required skill ${index + 1} weight`}
                  />
                  <label className="check-inline">
                    <input
                      type="checkbox"
                      checked={skill.must_have}
                      onChange={(event) => patchSkill(index, { must_have: event.target.checked })}
                    />
                    <span>Must-have</span>
                  </label>
                  <button
                    type="button"
                    className="btn btn--ghost btn--sm btn--icon"
                    onClick={() => removeSkill(index)}
                    disabled={form.requiredSkills.length <= 1}
                    aria-label={`Remove skill ${skill.name || index + 1}`}
                  >
                    <Icon name="trash" size="sm" />
                  </button>
                </div>
              ))}
            </div>
            <div className="row row--wrap" style={{ marginTop: 8 }}>
              <Button variant="secondary" size="sm" icon="plus" onClick={() => addSkill()}>
                Add skill
              </Button>
              <span className="field__hint">
                Must-have gaps knock candidates out of the main leaderboard.
              </span>
            </div>
            {errors.requiredSkills || skillError ? (
              <span className="field__error">{errors.requiredSkills || skillError}</span>
            ) : null}
            <div className="row row--wrap" style={{ marginTop: 10 }}>
              <span className="field__hint">Quick add:</span>
              {SKILL_SUGGESTIONS.slice(0, 8).map((suggestion) => (
                <button
                  key={suggestion}
                  type="button"
                  className="skill skill--more"
                  onClick={() => addSkill(suggestion)}
                  aria-label={`Add ${suggestion} as a required skill`}
                >
                  + {suggestion}
                </button>
              ))}
            </div>
          </div>

          <div className="field field--full">
            <label className="field__label" htmlFor={fieldId('nice')}>
              Nice-to-have skills
            </label>
            <input
              id={fieldId('nice')}
              className="input"
              value={form.niceToHave}
              onChange={(event) => patch({ niceToHave: event.target.value })}
              placeholder="docker, kubernetes, terraform"
            />
            <span className="field__hint">Comma separated. These enrich the CV similarity signal.</span>
          </div>
        </div>
      </section>

      <section className="form-section">
        <h3 className="form-section__title">
          <Icon name="sliders" size="sm" /> Scoring weights
        </h3>
        <div className="weight-sum">
          <span className="weight-sum__label">Weight total</span>
          <span className={`badge ${weightsBalanced ? 'badge--success' : 'badge--warning'}`}>
            {formatPercent(weightSum * 100, 0)} {weightsBalanced ? '· balanced' : '· must equal 100%'}
          </span>
          <Button
            variant="ghost"
            size="sm"
            icon="refresh"
            onClick={normalizeWeights}
            type="button"
          >
            Auto-balance
          </Button>
        </div>
        <div className="form-grid form-grid--2" style={{ marginTop: 12 }}>
          {WEIGHT_FIELDS.map((field) => (
            <div className="field" key={field.key}>
              <label className="field__label" htmlFor={fieldId(`weight-${field.key}`)}>
                {field.label}
              </label>
              <div className="input-group">
                <input
                  id={fieldId(`weight-${field.key}`)}
                  className="input"
                  type="number"
                  min="0"
                  max="1"
                  step="0.05"
                  value={form.weights[field.key]}
                  onChange={(event) => patchWeight(field.key, event.target.value)}
                  aria-describedby={fieldId(`weight-${field.key}-hint`)}
                />
                <span className="input-group__suffix">of 1.00</span>
              </div>
              <span className="field__hint" id={fieldId(`weight-${field.key}-hint`)}>
                {field.description}
              </span>
            </div>
          ))}
        </div>
        {errors.weights ? <span className="field__error">{errors.weights}</span> : null}
      </section>

      <section className="form-section">
        <h3 className="form-section__title">
          <Icon name="shield" size="sm" /> Review settings
        </h3>
        <div className="form-grid form-grid--2">
          <div className="field">
            <label className="field__label" htmlFor={fieldId('top-n')}>
              Leaderboard size (Top N)
            </label>
            <input
              id={fieldId('top-n')}
              className="input"
              type="number"
              min="1"
              max="100"
              value={form.topN}
              onChange={(event) => patch({ topN: event.target.value })}
              aria-invalid={Boolean(errors.topN)}
            />
            {errors.topN ? <span className="field__error">{errors.topN}</span> : null}
          </div>
          <div className="field">
            <label className="field__label" htmlFor={fieldId('closes-at')}>
              Closes at
            </label>
            <input
              id={fieldId('closes-at')}
              className="input"
              type="datetime-local"
              value={form.closesAt}
              onChange={(event) => patch({ closesAt: event.target.value })}
              aria-invalid={Boolean(errors.closesAt)}
            />
            {errors.closesAt ? <span className="field__error">{errors.closesAt}</span> : null}
            <span className="field__hint">Optional. Closing is also available from the job header.</span>
          </div>
          <div className="field field--full">
            <label className="check-row" htmlFor={fieldId('blind')}>
              <input
                id={fieldId('blind')}
                type="checkbox"
                checked={form.blindReview}
                onChange={(event) => patch({ blindReview: event.target.checked })}
              />
              <span className="check-row__text">
                <strong>Enable blind review</strong>
                Hide candidate names, email, phone and location in recruiter views while ranking on
                merit.
              </span>
            </label>
          </div>
        </div>
      </section>

      <div className="form-actions">
        <Button variant="secondary" onClick={onCancel} disabled={submitting} type="button">
          Cancel
        </Button>
        <Button type="submit" loading={submitting} icon={mode === 'edit' ? 'check' : 'plus'}>
          {mode === 'edit' ? 'Save changes' : 'Create job'}
        </Button>
      </div>
    </form>
  );
}
