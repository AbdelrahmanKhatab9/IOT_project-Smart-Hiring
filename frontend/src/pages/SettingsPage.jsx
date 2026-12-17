import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import Icon from '../components/Icon';
import PageHeader from '../components/PageHeader';
import { useApp } from '../contexts/AppContext';
import { useApi } from '../hooks/useApi';
import { useToast } from '../hooks/useToast';
import { DEFAULT_API_BASE, getApiBase } from '../services/api';
import { listJobs } from '../services/jobs';

const STATUS_LABELS = {
  online: 'Online',
  degraded: 'Degraded',
  offline: 'Offline',
  unknown: 'Unknown',
};

const STATUS_TONES = {
  ok: 'success',
  online: 'success',
  degraded: 'warning',
  down: 'danger',
  offline: 'danger',
  error: 'danger',
  unknown: 'neutral',
};

function toneFor(value) {
  return STATUS_TONES[String(value || '').toLowerCase()] || 'neutral';
}

export default function SettingsPage() {
  const toast = useToast();
  const {
    apiKey,
    apiBase,
    saveApiKey,
    saveApiBase,
    health,
    healthLoading,
    backendState,
    checkBackend,
  } = useApp();

  const [baseInput, setBaseInput] = useState(apiBase);
  const [keyInput, setKeyInput] = useState(apiKey);
  const jobsApi = useApi(({ signal }) => listJobs({ status: 'OPEN', limit: 1 }, { signal }), []);
  const sampleJobId = jobsApi.data?.items?.[0]?.job_id || 2001;

  useEffect(() => {
    setBaseInput(apiBase);
  }, [apiBase]);

  useEffect(() => {
    setKeyInput(apiKey);
  }, [apiKey]);

  const handleSave = (event) => {
    event.preventDefault();
    const resolvedBase = saveApiBase(baseInput);
    saveApiKey(keyInput);
    setBaseInput(resolvedBase);
    toast.success('Settings saved', 'The workspace will use these connection settings.');
  };

  const handleTest = async () => {
    const data = await checkBackend();
    if (data) {
      toast.success('API reachable', `Health status: ${data.status}.`);
    } else {
      toast.error('API unreachable', 'Check the API base URL and that the backend is running.');
    }
  };

  const handleReset = () => {
    setBaseInput(DEFAULT_API_BASE);
    setKeyInput('');
    saveApiBase(DEFAULT_API_BASE);
    saveApiKey('');
    toast.info('Settings reset', `API base restored to ${DEFAULT_API_BASE}.`);
  };

  const dependencies = Object.entries(health?.dependencies || {});

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Workspace"
        title="Settings"
        description="Connect the recruiter workspace to your hiring API and review dependency health."
      />

      <div className="settings-grid">
        <Card title="API connection" subtitle="Stored in this browser only">
          <form onSubmit={handleSave} className="stack">
            <label className="field">
              <span className="field__label">API base URL</span>
              <input
                className="input"
                value={baseInput}
                onChange={(event) => setBaseInput(event.target.value)}
                placeholder={DEFAULT_API_BASE}
                spellCheck={false}
                autoComplete="off"
              />
              <span className="field__hint">
                Use <code>{DEFAULT_API_BASE}</code> when the Vite dev server proxies to the backend,
                or an absolute URL such as <code>http://localhost:8080/api/v1</code>.
              </span>
            </label>

            <label className="field">
              <span className="field__label">Recruiter API key</span>
              <input
                className="input"
                type="password"
                value={keyInput}
                onChange={(event) => setKeyInput(event.target.value)}
                placeholder="dev-recruiter-key"
                autoComplete="off"
              />
              <span className="field__hint">
                Sent as <code>X-API-Key</code>. Leave empty when the backend runs with AUTH=0.
              </span>
            </label>

            <div className="row row--wrap">
              <Button type="submit" icon="check">
                Save settings
              </Button>
              <Button
                type="button"
                variant="secondary"
                icon="activity"
                onClick={handleTest}
                loading={healthLoading}
              >
                Test connection
              </Button>
              <Button type="button" variant="ghost" onClick={handleReset}>
                Reset
              </Button>
            </div>
          </form>
        </Card>

        <Card
          title="Dependency health"
          subtitle={
            health?.version
              ? `API version ${health.version}`
              : 'Live status reported by the backend'
          }
          actions={
            <Button
              variant="secondary"
              size="sm"
              icon="refresh"
              onClick={checkBackend}
              loading={healthLoading}
            >
              Re-check
            </Button>
          }
        >
          <div className="settings-status">
            <span className={`settings-status__dot settings-status__dot--${backendState}`} />
            <div>
              <div className="settings-status__label">{STATUS_LABELS[backendState] || 'Unknown'}</div>
              <div className="muted" style={{ fontSize: '0.8rem' }}>
                {getApiBase()}
              </div>
            </div>
          </div>

          {dependencies.length === 0 ? (
            <p className="muted" style={{ marginTop: 14 }}>
              No dependency details reported. The API may be offline or still starting.
            </p>
          ) : (
            <div className="dependency-list">
              {dependencies.map(([name, value]) => (
                <div key={name} className="dependency-row">
                  <span className="dependency-row__name">{name}</span>
                  <span className={`badge badge--${toneFor(value)}`}>{String(value)}</span>
                </div>
              ))}
            </div>
          )}

          <div className="alert alert--info" style={{ marginTop: 16 }}>
            <span className="alert__icon" aria-hidden="true">
              <Icon name="info" size="sm" />
            </span>
            <div className="alert__body">
              The platform degrades gracefully: when Kafka is unavailable, an in-process queue takes
              over; leaderboard reads fall back to PostgreSQL if Redis is down.
            </div>
          </div>
        </Card>
      </div>

      <Card title="Share links" subtitle="Candidate-facing routes">
        <div className="settings-links">
          <Link to={`/apply/${sampleJobId}`} className="settings-link">
            <Icon name="external" size="sm" />
            <div>
              <div className="settings-link__title">Candidate application form</div>
              <code>/apply/{sampleJobId}</code>
            </div>
          </Link>
          <Link to="/status" className="settings-link">
            <Icon name="target" size="sm" />
            <div>
              <div className="settings-link__title">Candidate status lookup</div>
              <code>/status/&lt;application_id&gt;</code>
            </div>
          </Link>
          <a href={`/dashboard/${sampleJobId}`} target="_blank" rel="noreferrer" className="settings-link">
            <Icon name="activity" size="sm" />
            <div>
              <div className="settings-link__title">Dependency-free live dashboard</div>
              <code>/dashboard/{sampleJobId}</code>
            </div>
          </a>
        </div>
        <p className="field__hint" style={{ marginTop: 12 }}>
          The dashboard and status routes are served directly by the Go API, so they remain useful
          when the React bundle is not running.
        </p>
      </Card>
    </div>
  );
}
