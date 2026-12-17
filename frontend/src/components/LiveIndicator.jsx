const LABELS = {
  live: 'Live',
  connecting: 'Connecting',
  reconnecting: 'Reconnecting',
  offline: 'Disconnected',
  idle: 'Offline',
};

export default function LiveIndicator({ status = 'idle', label, className = '' }) {
  const resolved = status === 'connected' ? 'live' : status;
  const text = label || LABELS[resolved] || 'Offline';
  return (
    <span
      className={`live-indicator live-indicator--${resolved} ${className}`.trim()}
      title={
        resolved === 'live'
          ? 'Receiving live score and decision updates'
          : resolved === 'reconnecting'
            ? 'Attempting to reconnect to the live stream'
            : 'Live updates are not connected'
      }
    >
      <span className="live-indicator__dot" aria-hidden="true" />
      {text}
    </span>
  );
}
