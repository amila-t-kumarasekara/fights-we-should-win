import type { ReactNode } from "react";

// Our own schematic of Summoner's Rift (no Riot map art). Game units run
// 0..14870 on both axes with blue base bottom-left; SVG uses 0..1000, y down.
export const MAP = 14870;
export const sx = (x: number) => (x / MAP) * 1000;
export const sy = (y: number) => 1000 - (y / MAP) * 1000;

const DRAGON = { x: sx(9866), y: sy(4414) };
const BARON = { x: sx(5007), y: sy(10471) };

export default function MapSchematic({ children, labels = true }: { children?: ReactNode; labels?: boolean }) {
  const lane = "#253041";
  return (
    // Explicit size so the map keeps map units when nested inside a zoomed SVG.
    <svg viewBox="0 0 1000 1000" x={0} y={0} width={1000} height={1000} role="img" aria-label="Schematic map of Summoner's Rift">
      <defs>
        <linearGradient id="bgGrad" x1="0" y1="1" x2="1" y2="0">
          <stop offset="0" stopColor="#0f1722" />
          <stop offset="0.5" stopColor="#111a26" />
          <stop offset="1" stopColor="#1a1417" />
        </linearGradient>
      </defs>
      <rect x="0" y="0" width="1000" height="1000" rx="18" fill="url(#bgGrad)" stroke="#263142" />
      {/* river along the top-left → bottom-right diagonal */}
      <polygon points="0,90 90,0 1000,910 910,1000" fill="#13283a" opacity="0.85" />
      {/* lanes */}
      <path d="M 70 930 L 70 70 L 930 70" stroke={lane} strokeWidth="56" fill="none" strokeLinejoin="round" />
      <path d="M 70 930 L 930 930 L 930 70" stroke={lane} strokeWidth="56" fill="none" strokeLinejoin="round" />
      <path d="M 90 910 L 910 90" stroke={lane} strokeWidth="56" fill="none" />
      {/* bases */}
      <path d="M 0 700 A 300 300 0 0 1 300 1000 L 0 1000 Z" fill="rgba(76,154,255,0.13)" />
      <path d="M 700 0 A 300 300 0 0 0 1000 300 L 1000 0 Z" fill="rgba(255,95,95,0.13)" />
      <circle cx="40" cy="960" r="26" fill="rgba(76,154,255,0.5)" />
      <circle cx="960" cy="40" r="26" fill="rgba(255,95,95,0.5)" />
      {/* objective pits */}
      <circle cx={DRAGON.x} cy={DRAGON.y} r="58" fill="#1d2b22" stroke="#3a5a45" strokeDasharray="4 4" />
      <circle cx={BARON.x} cy={BARON.y} r="58" fill="#261d2e" stroke="#5a3f68" strokeDasharray="4 4" />
      {labels && (
        <g fill="#5b6778" fontSize="22" fontWeight="600" textAnchor="middle" style={{ pointerEvents: "none" }}>
          <text x={DRAGON.x} y={DRAGON.y + 88}>Dragon</text>
          <text x={BARON.x} y={BARON.y - 72}>Baron</text>
          <text x="150" y="985" fill="#4c9aff" opacity="0.7">Blue base</text>
          <text x="850" y="30" fill="#ff5f5f" opacity="0.7">Red base</text>
          <text x="38" y="500" transform="rotate(-90 38 500)">Top lane</text>
          <text x="500" y="968">Bot lane</text>
        </g>
      )}
      {children}
    </svg>
  );
}
