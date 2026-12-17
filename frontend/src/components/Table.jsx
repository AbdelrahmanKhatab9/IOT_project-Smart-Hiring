import Skeleton from './Skeleton';

export default function Table({
  columns,
  rows = [],
  rowKey = 'id',
  loading = false,
  empty = null,
  onRowClick,
  ariaLabel = 'Data table',
  className = '',
  rowClassName,
  minWidth,
}) {
  const showSkeleton = loading && rows.length === 0;
  const resolveKey = (row, index) => {
    if (typeof rowKey === 'function') return rowKey(row, index);
    return row?.[rowKey] ?? index;
  };

  return (
    <div className={`table-wrap ${className}`.trim()}>
      <table
        className={`table ${onRowClick ? 'table--interactive' : ''}`.trim()}
        aria-label={ariaLabel}
        style={minWidth ? { minWidth } : undefined}
      >
        <thead>
          <tr>
            {columns.map((column) => (
              <th
                key={column.key}
                scope="col"
                style={{ width: column.width, textAlign: column.align }}
                className={column.className}
              >
                {column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {showSkeleton
            ? Array.from({ length: 5 }).map((_, rowIndex) => (
                <tr key={`skeleton-${rowIndex}`} className="table__skeleton-row">
                  {columns.map((column) => (
                    <td key={column.key}>
                      <Skeleton width={column.key === 'actions' ? 60 : '72%'} height={12} />
                      {rowIndex % 2 === 0 && column.key === columns[0].key ? (
                        <Skeleton width="45%" height={9} style={{ marginTop: 6 }} />
                      ) : null}
                    </td>
                  ))}
                </tr>
              ))
            : rows.map((row, index) => (
                <tr
                  key={resolveKey(row, index)}
                  className={rowClassName ? rowClassName(row) : undefined}
                  onClick={onRowClick ? () => onRowClick(row) : undefined}
                  tabIndex={onRowClick ? 0 : undefined}
                  onKeyDown={
                    onRowClick
                      ? (event) => {
                          if (event.key === 'Enter' || event.key === ' ') {
                            event.preventDefault();
                            onRowClick(row);
                          }
                        }
                      : undefined
                  }
                  aria-label={onRowClick ? 'Open row details' : undefined}
                >
                  {columns.map((column) => (
                    <td
                      key={column.key}
                      style={{ textAlign: column.align }}
                      className={column.className}
                    >
                      {column.render ? column.render(row, index) : row[column.key]}
                    </td>
                  ))}
                </tr>
              ))}
        </tbody>
      </table>
      {!showSkeleton && rows.length === 0 && empty ? empty : null}
    </div>
  );
}
