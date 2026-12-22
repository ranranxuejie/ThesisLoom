export function BrandLogo({
  size = 22,
  className = "",
  alt = "",
}: {
  size?: number;
  className?: string;
  alt?: string;
}) {
  return (
    <span className={`tsl-brand-logo ${className}`.trim()} style={{ width: size, height: size }}>
      <img
        className="tsl-logo-on-dark"
        src="/thesisloom-icon-dark.svg"
        alt={alt}
        width={size}
        height={size}
        draggable={false}
      />
      <img
        className="tsl-logo-on-light"
        src="/thesisloom-icon-light.svg"
        alt={alt}
        width={size}
        height={size}
        draggable={false}
      />
    </span>
  );
}
