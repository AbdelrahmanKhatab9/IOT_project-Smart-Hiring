export default function Skeleton({
  width = '100%',
  height = 14,
  radius,
  circle = false,
  className = '',
  style,
}) {
  return (
    <span
      className={`skeleton ${circle ? 'skeleton--circle' : ''} ${className}`.trim()}
      style={{
        width,
        height,
        borderRadius: circle ? '50%' : radius,
        ...style,
      }}
      aria-hidden="true"
    />
  );
}
