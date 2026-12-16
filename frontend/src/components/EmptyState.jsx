import Icon from './Icon';

export default function EmptyState({
  icon = 'sparkles',
  tone = 'indigo',
  title,
  description,
  action,
  secondaryAction,
  compact = false,
  children,
}) {
  return (
    <div className={`empty-state ${compact ? 'empty-state--compact' : ''}`.trim()}>
      <span className={`empty-state__icon empty-state__icon--${tone}`} aria-hidden="true">
        <Icon name={icon} />
      </span>
      <h3>{title}</h3>
      {description ? <p>{description}</p> : null}
      {children}
      {action || secondaryAction ? (
        <div className="empty-state__actions">
          {action}
          {secondaryAction}
        </div>
      ) : null}
    </div>
  );
}
