import Button from './Button';
import Icon from './Icon';

function presentationFor(error) {
  if (error?.isNetworkError) {
    return {
      icon: 'wifi',
      title: 'Backend not reachable',
      description:
        'The recruiter API did not respond. Start the backend on port 8080, or update the API URL in Settings.',
    };
  }
  if (error?.isUnauthorized) {
    return {
      icon: 'lock',
      title: 'Recruiter API key required',
      description:
        'This workspace is protected. Add a valid X-API-Key in Settings and retry the request.',
    };
  }
  if (error?.isNotFound) {
    return {
      icon: 'search',
      title: 'Not found',
      description: 'The record you are looking for does not exist or may have been removed.',
    };
  }
  return {
    icon: 'alert-triangle',
    title: 'Something went wrong',
    description: error?.message || 'The request could not be completed.',
  };
}

export default function ErrorState({
  error,
  title,
  description,
  onRetry,
  retryLabel = 'Try again',
  compact = false,
  action,
}) {
  const presentation = presentationFor(error);
  const details = Array.isArray(error?.details) ? error.details : [];
  return (
    <div className={`empty-state ${compact ? 'empty-state--compact' : ''}`.trim()} role="alert">
      <span className="empty-state__icon empty-state__icon--danger" aria-hidden="true">
        <Icon name={presentation.icon} />
      </span>
      <h3>{title || presentation.title}</h3>
      <p>{description || presentation.description}</p>
      {details.length > 0 ? (
        <ul className="alert__details" style={{ textAlign: 'left' }}>
          {details.map((detail, index) => (
            <li key={index}>{detail}</li>
          ))}
        </ul>
      ) : null}
      {error?.code && !error?.isNetworkError ? (
        <span className="mono muted" style={{ fontSize: '0.72rem' }}>
          {error.code}
          {error.status ? ` · HTTP ${error.status}` : ''}
        </span>
      ) : null}
      <div className="empty-state__actions">
        {onRetry ? (
          <Button variant="secondary" size="sm" icon="refresh" onClick={() => onRetry()}>
            {retryLabel}
          </Button>
        ) : null}
        {action}
      </div>
    </div>
  );
}
