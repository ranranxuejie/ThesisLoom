import { useId } from "react";

export type ThesisLoomLogoVariant = "solid" | "transparent";

export function ThesisLoomLogo({
  variant = "solid",
  size = 40,
  className = "",
}: {
  variant?: ThesisLoomLogoVariant;
  size?: number;
  className?: string;
}) {
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, "");
  const bgId = `tl-bg-${uid}`;
  const glowId = `tl-glow-${uid}`;
  const inkId = `tl-ink-${uid}`;
  const armId = `tl-arm-${uid}`;
  const solid = variant === "solid";

  return (
    <svg
      className={className}
      width={size}
      height={size}
      viewBox="0 0 128 128"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <linearGradient id={bgId} x1="0" y1="0" x2="128" y2="128" gradientUnits="userSpaceOnUse">
          <stop offset="0%" style={{ stopColor: "var(--login-indigo-950)" }} />
          <stop offset="52%" style={{ stopColor: "var(--login-indigo-900)" }} />
          <stop offset="100%" style={{ stopColor: "var(--login-indigo-600)" }} />
        </linearGradient>
        <radialGradient id={glowId} cx="25%" cy="18%" r="70%">
          <stop offset="0%" style={{ stopColor: "var(--login-white)", stopOpacity: 0.16 }} />
          <stop offset="100%" style={{ stopColor: "var(--login-white)", stopOpacity: 0 }} />
        </radialGradient>
        <linearGradient id={inkId} x1="-45" y1="-45" x2="45" y2="45" gradientUnits="userSpaceOnUse">
          <stop offset="0%" style={{ stopColor: "var(--login-indigo-950)" }} />
          <stop offset="55%" style={{ stopColor: "var(--login-indigo-800)" }} />
          <stop offset="100%" style={{ stopColor: "var(--login-indigo-600)" }} />
        </linearGradient>
        <g id={armId}>
          <path d="M -24.5,-21 L -32.5,-21 A 6.5,6.5 0 0,0 -32.5,-8 L -24.5,-8 Z" />
          <path d="M -4.5,-21 L 32.5,-21 A 6.5,6.5 0 0,1 32.5,-8 L -4.5,-8 Z" />
        </g>
      </defs>

      {solid && (
        <>
          <rect width="128" height="128" rx="28" fill={`url(#${bgId})`} />
          <rect width="128" height="128" rx="28" fill={`url(#${glowId})`} />
          <rect
            x="0.75"
            y="0.75"
            width="126.5"
            height="126.5"
            rx="27.25"
            stroke="var(--login-white)"
            strokeOpacity="0.14"
            strokeWidth="1.5"
          />
        </>
      )}

      <g
        transform={solid ? "translate(64 64) rotate(45)" : "translate(64 64) scale(1.22) rotate(45)"}
        fill={solid ? "var(--login-white)" : `url(#${inkId})`}
      >
        <use href={`#${armId}`} />
        <use href={`#${armId}`} transform="rotate(90)" />
        <use href={`#${armId}`} transform="rotate(180)" />
        <use href={`#${armId}`} transform="rotate(270)" />
      </g>
    </svg>
  );
}
