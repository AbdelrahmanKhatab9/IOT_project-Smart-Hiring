import Icon from './Icon';

export default function SearchInput({
  value,
  onChange,
  placeholder = 'Search…',
  label = 'Search',
  className = '',
  disabled = false,
  ...rest
}) {
  return (
    <div className={`search-input ${className}`.trim()}>
      <span className="search-input__icon" aria-hidden="true">
        <Icon name="search" size="sm" />
      </span>
      <input
        type="search"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        aria-label={label}
        disabled={disabled}
        {...rest}
      />
      {value ? (
        <button
          type="button"
          className="search-input__clear"
          onClick={() => onChange('')}
          aria-label="Clear search"
        >
          <Icon name="close" size="sm" />
        </button>
      ) : null}
    </div>
  );
}
