import { titleCase } from '../utils/format';

export default function Badge({ tone = 'neutral', dot = false, children, className = '', size }) {
  const classes = [
    'badge',
    `badge--${tone}`,
    dot ? 'badge--dot' : '',
    size === 'lg' ? 'badge--lg' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');
  return (
    <span className={classes}>
      {dot ? <span className="badge__dot" aria-hidden="true" /> : null}
      {children}
    </span>
  );
}

const PROCESSING_STYLES = {
  QUEUED: ['warning', 'Queued'],
  SCORED: ['success', 'Scored'],
  FAILED: ['danger', 'Failed'],
};

const DECISION_STYLES = {
  NEW: ['neutral', 'New'],
  SHORTLISTED: ['indigo', 'Shortlisted'],
  REJECTED: ['danger', 'Rejected'],
  HIRED: ['success', 'Hired'],
};

const JOB_STYLES = {
  OPEN: ['success', 'Open'],
  CLOSED: ['neutral', 'Closed'],
};

const EXTRACTION_STYLES = {
  SUCCESS: ['success', 'Extracted'],
  FAILED: ['danger', 'Extraction failed'],
  PENDING: ['warning', 'Extraction pending'],
  QUEUED: ['warning', 'Extraction queued'],
};

export function ProcessingBadge({ value, dot = true }) {
  const [tone, label] = PROCESSING_STYLES[value] || ['neutral', titleCase(value || 'Unknown')];
  return <Badge tone={tone} dot={dot}>{label}</Badge>;
}

export function DecisionBadge({ value, dot = false }) {
  const [tone, label] = DECISION_STYLES[value] || ['neutral', titleCase(value || 'New')];
  return <Badge tone={tone} dot={dot}>{label}</Badge>;
}

export function JobStatusBadge({ value, dot = true }) {
  const [tone, label] = JOB_STYLES[value] || ['neutral', titleCase(value || 'Unknown')];
  return <Badge tone={tone} dot={dot}>{label}</Badge>;
}

export function ExtractionBadge({ value }) {
  if (!value) return <Badge tone="neutral">No CV data</Badge>;
  const [tone, label] = EXTRACTION_STYLES[value] || ['neutral', titleCase(value)];
  return <Badge tone={tone}>{label}</Badge>;
}
