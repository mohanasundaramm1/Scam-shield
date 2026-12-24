/** Marai X mark (lab placeholder): an X in a rounded square. Swap for the real brand asset. */
export const Logo = ({ size = 24 }: { size?: number }) => (
  <svg aria-hidden width={size} height={size} viewBox="0 0 24 24" fill="none">
    <rect x="1.5" y="1.5" width="21" height="21" rx="6" fill="#181b27" stroke="rgba(255,255,255,0.16)" />
    <path d="m7.5 7.5 9 9m0-9-9 9" stroke="#f8fafc" strokeWidth="2" strokeLinecap="round" />
  </svg>
);
