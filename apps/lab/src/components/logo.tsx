/** Marai X mark (placeholder): indigo rounded square with an X. Swap for the real brand asset. */
export const Logo = ({ size = 26 }: { size?: number }) => (
  <svg aria-hidden width={size} height={size} viewBox="0 0 24 24" fill="none">
    <rect width="24" height="24" rx="7" fill="var(--accent)" />
    <path d="m8 8 8 8m0-8-8 8" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" />
  </svg>
);
