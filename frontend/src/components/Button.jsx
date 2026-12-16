import { forwardRef } from 'react';
import { Link } from 'react-router-dom';
import Icon from './Icon';
import Spinner from './Spinner';

const Button = forwardRef(function Button(
  {
    children,
    variant = 'primary',
    size = 'md',
    className = '',
    loading = false,
    disabled = false,
    icon,
    iconRight,
    to,
    href,
    type = 'button',
    block = false,
    ...rest
  },
  ref,
) {
  const classes = [
    'btn',
    `btn--${variant}`,
    size !== 'md' ? `btn--${size}` : '',
    block ? 'btn--block' : '',
    children == null ? 'btn--icon' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  const iconNode = loading ? (
    <Spinner size="sm" />
  ) : icon ? (
    typeof icon === 'string' ? <Icon name={icon} /> : icon
  ) : null;

  const content = (
    <>
      {iconNode}
      {children != null ? <span>{children}</span> : null}
      {iconRight
        ? typeof iconRight === 'string'
          ? <Icon name={iconRight} />
          : iconRight
        : null}
    </>
  );

  if (to) {
    return (
      <Link
        ref={ref}
        to={to}
        className={classes}
        aria-disabled={disabled || loading || undefined}
        onClick={(event) => {
          if (disabled || loading) event.preventDefault();
        }}
        {...rest}
      >
        {content}
      </Link>
    );
  }

  if (href) {
    return (
      <a
        ref={ref}
        href={href}
        className={classes}
        aria-disabled={disabled || loading || undefined}
        {...rest}
      >
        {content}
      </a>
    );
  }

  return (
    <button ref={ref} type={type} className={classes} disabled={disabled || loading} {...rest}>
      {content}
    </button>
  );
});

export default Button;
