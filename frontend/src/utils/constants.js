export const EDUCATION_LEVELS = ['NONE', 'HIGH_SCHOOL', 'BACHELOR', 'MASTER', 'PHD'];

export const DECISIONS = ['NEW', 'SHORTLISTED', 'REJECTED', 'HIRED'];

export const DECISION_LABELS = {
  NEW: 'New',
  SHORTLISTED: 'Shortlisted',
  REJECTED: 'Rejected',
  HIRED: 'Hired',
};

export const PROCESSING_STATUSES = ['QUEUED', 'SCORED', 'FAILED'];

export const PROCESSING_LABELS = {
  QUEUED: 'Queued',
  SCORED: 'Scored',
  FAILED: 'Failed',
};

export const DEFAULT_WEIGHTS = {
  skills: 0.5,
  experience: 0.2,
  education: 0.1,
  text_similarity: 0.2,
};

export const WEIGHT_FIELDS = [
  { key: 'skills', label: 'Skills', description: 'Weighted must-have and required skill coverage' },
  { key: 'experience', label: 'Experience', description: 'Years relative to the role minimum' },
  { key: 'education', label: 'Education', description: 'Degree level against the requirement' },
  { key: 'text_similarity', label: 'CV similarity', description: 'Language overlap with the job description' },
];

export const SKILL_SUGGESTIONS = [
  'go',
  'python',
  'javascript',
  'react',
  'sql',
  'kafka',
  'redis',
  'docker',
  'kubernetes',
  'aws',
  'postgresql',
  'typescript',
];

export const STORAGE_KEYS = {
  apiKey: 'smart-hiring.api-key',
  apiBase: 'smart-hiring.api-base',
  adminSession: 'smart-hiring.admin-session',
};

export const JOB_STATUSES = ['OPEN', 'CLOSED'];
