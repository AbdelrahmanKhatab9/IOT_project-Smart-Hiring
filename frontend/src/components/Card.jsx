export default function Card({
  as: Tag = 'section',
  title,
  subtitle,
  actions,
  footer,
  children,
  className = '',
  bodyClassName = '',
  flush = false,
  ...rest
}) {
  const hasHeader = title || subtitle || actions;
  return (
    <Tag className={`card ${className}`.trim()} {...rest}>
      {hasHeader ? (
        <div className="card__header">
          <div className="card__titles">
            {title ? <h2 className="card__title">{title}</h2> : null}
            {subtitle ? <p className="card__subtitle">{subtitle}</p> : null}
          </div>
          {actions ? <div className="card__actions">{actions}</div> : null}
        </div>
      ) : null}
      <div className={`card__body ${flush ? 'card__body--flush' : ''} ${bodyClassName}`.trim()}>
        {children}
      </div>
      {footer ? <div className="card__footer">{footer}</div> : null}
    </Tag>
  );
}
