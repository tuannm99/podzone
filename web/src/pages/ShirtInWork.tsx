/** A shirt as the design editor shows it: the place for the print, a motif that is chosen, and its size. */
export function ShirtInWork({ className }: { className?: string }) {
  const chosen = "#60a5fa";
  return (
    <svg aria-hidden viewBox="0 0 480 440" className={className}>
      <defs>
        <clipPath id="sun">
          <circle cx="240" cy="206" r="54" />
        </clipPath>
      </defs>
      {/* the shirt */}
      <path
        d="M178 40 88 78a24 24 0 0 0-13 14L44 178l62 26 20-42v226a16 16 0 0 0 16 16h196a16 16 0 0 0 16-16V162l20 42 62-26-31-86a24 24 0 0 0-13-14l-90-38c-10 24-34 38-62 38s-52-14-62-38Z"
        fill="#f4f1ea"
      />
      <path
        d="M178 40c10 24 34 38 62 38s52-14 62-38l-13-5c-8 17-27 27-49 27s-41-10-49-27Z"
        fill="#dcd6c8"
      />
      <path
        d="M126 162c4-16 5-30 3-44M354 162c-4-16-5-30-3-44M150 372c22 8 40 10 62 8"
        fill="none"
        stroke="#dcd6c8"
        strokeWidth="4"
        strokeLinecap="round"
      />
      {/* where it can be printed */}
      <rect
        x="164"
        y="112"
        width="152"
        height="212"
        fill="none"
        stroke="#9a937f"
        strokeWidth="1.5"
        strokeDasharray="5 5"
      />
      {/* the motif */}
      <g clipPath="url(#sun)">
        <rect x="186" y="152" width="108" height="108" fill="hsl(var(--chart-4))" />
        <rect x="186" y="196" width="108" height="64" fill="hsl(var(--chart-2))" />
        <g fill="#f4f1ea">
          <rect x="186" y="206" width="108" height="3" />
          <rect x="186" y="219" width="108" height="5" />
          <rect x="186" y="233" width="108" height="7" />
          <rect x="186" y="248" width="108" height="9" />
        </g>
      </g>
      <path
        d="M184 276c10-8 18-8 28 0s18 8 28 0 18-8 28 0 18 8 28 0"
        fill="none"
        stroke="#111a2e"
        strokeWidth="6"
        strokeLinecap="round"
      />
      {/* it is chosen */}
      <rect x="176" y="142" width="128" height="148" fill="none" stroke={chosen} strokeWidth="2" />
      <path d="M240 142v-20" stroke={chosen} strokeWidth="2" />
      <circle cx="240" cy="120" r="5" fill="#fff" stroke={chosen} strokeWidth="2" />
      {[176, 304].flatMap((x) =>
        [142, 290].map((y) => (
          <rect
            key={`${x} ${y}`}
            x={x - 5}
            y={y - 5}
            width="10"
            height="10"
            rx="2"
            fill="#fff"
            stroke={chosen}
            strokeWidth="2"
          />
        )),
      )}
      <rect x="194" y="300" width="92" height="22" rx="11" fill="#1d4ed8" />
      <text x="240" y="315" textAnchor="middle" fontSize="12" fontWeight="600" fill="#fff">
        24 × 28 cm
      </text>
    </svg>
  );
}
