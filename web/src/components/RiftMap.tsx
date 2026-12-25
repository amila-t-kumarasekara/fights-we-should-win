import type { ReactNode } from "react";

// Our own schematic of Summoner's Rift (no Riot map art). Game units run
// 0..15000 on both axes with blue base bottom-left; the SVG is 1000x1000.
export const S = 1000;
const U = 15000;
export const px = (x: number) => (x / U) * S;
export const py = (y: number) => S - (y / U) * S;

const P = (x: number, y: number) => `${px(x)},${py(y)}`;

export const DRAGON = { x: 9866, y: 4414 };
export const BARON = { x: 5007, y: 10471 };

export function RiftMap({ children, label = true }: { children?: ReactNode; label?: boolean }) {
  return (
    <svg viewBox={`0 0 ${S} ${S}`} role="img" aria-label="Schematic map of Summoner's Rift">
      <rect x={0} y={0} width={S} height={S} rx={18} fill="var(--map-bg)" />
      {/* jungle quadrants */}
      <polygon points={[P(2200, 2600), P(2200, 12400), P(7100, 7700)].join(" ")} fill="var(--map-jungle)" />
      <polygon points={[P(2600, 2200), P(12400, 2200), P(7700, 7100)].join(" ")} fill="var(--map-jungle)" />
      <polygon points={[P(12800, 12400), P(12800, 2600), P(7900, 7300)].join(" ")} fill="var(--map-jungle)" />
      <polygon points={[P(12400, 12800), P(2600, 12800), P(7300, 7900)].join(" ")} fill="var(--map-jungle)" />
      {/* river */}
      <line x1={px(1300)} y1={py(13500)} x2={px(13500)} y2={py(1300)} stroke="var(--map-river)" strokeWidth={85} strokeLinecap="round" />
      {/* lanes */}
      <g stroke="var(--map-lane)" strokeWidth={48} strokeLinecap="round" strokeLinejoin="round" fill="none">
        <polyline points={[P(1100, 2400), P(1100, 13900), P(12600, 13900)].join(" ")} />
        <polyline points={[P(2400, 1100), P(13900, 1100), P(13900, 12600)].join(" ")} />
        <line x1={px(2600)} y1={py(2600)} x2={px(12400)} y2={py(12400)} />
      </g>
      {/* pits */}
      <circle cx={px(DRAGON.x)} cy={py(DRAGON.y)} r={52} fill="var(--map-river)" stroke="var(--ink-3)" strokeDasharray="4 4" />
      <circle cx={px(BARON.x)} cy={py(BARON.y)} r={52} fill="var(--map-river)" stroke="var(--ink-3)" strokeDasharray="4 4" />
      {/* bases */}
      <path d={`M0,${S - 18} Q0,${S} 18,${S} L${px(4300)},${S} A${px(4300)},${px(4300)} 0 0 0 0,${py(4300)} Z`} fill="color-mix(in srgb, var(--blue) 22%, transparent)" />
      <path d={`M${S},18 Q${S},0 ${S - 18},0 L${px(10700)},0 A${px(4300)},${px(4300)} 0 0 0 ${S},${py(10700)} Z`} fill="color-mix(in srgb, var(--red) 22%, transparent)" />
      {label && (
        <g fontSize={22} fill="var(--ink-3)" fontWeight={600} textAnchor="middle" style={{ pointerEvents: "none" }}>
          <text x={px(DRAGON.x)} y={py(DRAGON.y) + 84}>Dragon</text>
          <text x={px(BARON.x)} y={py(BARON.y) - 66}>Baron</text>
          <text x={px(1700)} y={py(1300)} textAnchor="start" fill="var(--blue)">BLUE</text>
          <text x={px(13300)} y={py(13900)} textAnchor="end" fill="var(--red)">RED</text>
        </g>
      )}
      {children}
    </svg>
  );
}
