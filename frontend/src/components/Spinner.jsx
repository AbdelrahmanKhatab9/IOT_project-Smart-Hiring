export default function Spinner({ size = 'md', label = 'Loading' }) {
  const sizeClass = size === 'md' ? '' : ` spinner--${size}`;
  return (
    <svg
      className={`spinner${sizeClass}`}
      viewBox="0 0 24 24"
      fill="none"
      role="status"
      aria-label={label}
    >
      <circle className="spinner__track" cx="12" cy="12" r="9" strokeWidth="3" />
      <path className="spinner__head" d="M21 12a9 9 0 0 0-9-9" strokeWidth="3" />
    </svg>
  );
}
