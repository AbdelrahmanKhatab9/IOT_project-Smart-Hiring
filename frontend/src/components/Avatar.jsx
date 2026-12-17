import Icon from './Icon';
import { initials } from '../utils/format';

function hueFor(value = '') {
  let hash = 0;
  for (let index = 0; index < value.length; index += 1) {
    hash = value.charCodeAt(index) + ((hash << 5) - hash);
  }
  return Math.abs(hash) % 360;
}

export default function Avatar({ name, size = 'md', hidden = false, className = '' }) {
  const sizeClass = size === 'md' ? '' : `avatar--${size}`;
  if (hidden) {
    return (
      <span className={`avatar avatar--muted ${sizeClass} ${className}`.trim()} aria-hidden="true">
        <Icon name="lock" size="sm" />
      </span>
    );
  }
  return (
    <span
      className={`avatar ${sizeClass} ${className}`.trim()}
      style={{ '--avatar-hue': hueFor(name || 'candidate') }}
      aria-hidden="true"
      title={name || undefined}
    >
      {initials(name)}
    </span>
  );
}
