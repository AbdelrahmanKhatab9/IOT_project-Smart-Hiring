import Icon from './Icon';
import { formatNumber } from '../utils/format';

function buildPages(page, pageCount) {
  if (pageCount <= 7) {
    return Array.from({ length: pageCount }, (_, index) => index + 1);
  }
  const pages = new Set([1, pageCount, page - 1, page, page + 1]);
  if (page <= 4) [2, 3, 4, 5].forEach((value) => pages.add(value));
  if (page >= pageCount - 3) {
    [pageCount - 1, pageCount - 2, pageCount - 3, pageCount - 4].forEach((value) =>
      pages.add(value),
    );
  }
  const sorted = [...pages].filter((value) => value >= 1 && value <= pageCount).sort((a, b) => a - b);
  const output = [];
  sorted.forEach((value, index) => {
    if (index > 0 && value - sorted[index - 1] > 1) output.push('ellipsis');
    output.push(value);
  });
  return output;
}

export default function Pagination({
  page,
  pageSize,
  total,
  onChange,
  disabled = false,
  itemLabel = 'items',
}) {
  const pageCount = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  const safePage = Math.min(Math.max(1, page), pageCount);
  const start = total === 0 ? 0 : (safePage - 1) * pageSize + 1;
  const end = Math.min(safePage * pageSize, total);

  if (total === 0) return null;

  return (
    <nav className="pagination" aria-label="Pagination">
      <span className="pagination__summary">
        Showing {formatNumber(start)}–{formatNumber(end)} of {formatNumber(total)} {itemLabel}
      </span>
      <div className="pagination__pages">
        <button
          type="button"
          className="pagination__button"
          onClick={() => onChange(safePage - 1)}
          disabled={disabled || safePage <= 1}
          aria-label="Previous page"
        >
          <Icon name="chevron-left" size="sm" />
        </button>
        {buildPages(safePage, pageCount).map((value, index) =>
          value === 'ellipsis' ? (
            <span key={`ellipsis-${index}`} className="pagination__ellipsis" aria-hidden="true">
              …
            </span>
          ) : (
            <button
              key={value}
              type="button"
              className="pagination__button"
              aria-current={value === safePage ? 'page' : undefined}
              aria-label={`Page ${value}`}
              onClick={() => onChange(value)}
              disabled={disabled}
            >
              {value}
            </button>
          ),
        )}
        <button
          type="button"
          className="pagination__button"
          onClick={() => onChange(safePage + 1)}
          disabled={disabled || safePage >= pageCount}
          aria-label="Next page"
        >
          <Icon name="chevron-right" size="sm" />
        </button>
      </div>
    </nav>
  );
}
