import { useRef, type KeyboardEvent, type PointerEvent } from "react";
import { isUsable, PHOTO_SIZE, type Surface } from "./product";
import { useBlankText } from "./texts";

/** Around the photo, as a close-up can have corners outside of it. */
const MARGIN = 120;
const STEPS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};

/** A photo with its print areas. Their corners can be pulled. */
export function Corners({
  photo,
  surfaces,
  onChange,
}: {
  photo: string | undefined;
  surfaces: Surface[];
  onChange: (side: string, corners: Surface["corners"]) => void;
}) {
  const text = useBlankText();
  const area = useRef<SVGSVGElement>(null);
  const pulled = useRef<{ side: string; index: number } | null>(null);

  const move = (surface: Surface, index: number, x: number, y: number) => {
    const inside = (value: number) =>
      Math.round(Math.min(Math.max(value, -10 * PHOTO_SIZE), 10 * PHOTO_SIZE));
    const corners = surface.corners.map((corner, at) =>
      at === index ? { x: inside(x), y: inside(y) } : corner,
    ) as Surface["corners"];
    onChange(surface.side, corners);
  };

  function pull(event: PointerEvent) {
    const surface = surfaces.find((one) => one.side === pulled.current?.side);
    const matrix = area.current?.getScreenCTM();
    if (!surface || !pulled.current || !matrix) return;
    const at = new DOMPoint(event.clientX, event.clientY).matrixTransform(matrix.inverse());
    move(surface, pulled.current.index, at.x, at.y);
  }

  function step(event: KeyboardEvent, surface: Surface, index: number) {
    const by = STEPS[event.key];
    const corner = surface.corners[index];
    if (!by || !corner) return;
    event.preventDefault();
    const far = event.shiftKey ? 10 : 1;
    move(surface, index, corner.x + by[0] * far, corner.y + by[1] * far);
  }

  const size = PHOTO_SIZE + 2 * MARGIN;
  return (
    <svg
      ref={area}
      viewBox={`${-MARGIN} ${-MARGIN} ${size} ${size}`}
      className="aspect-square w-full touch-none select-none rounded-md border border-border bg-muted"
      onPointerMove={pull}
      onPointerUp={() => (pulled.current = null)}
      onPointerCancel={() => (pulled.current = null)}
    >
      {photo ? <image href={photo} width={PHOTO_SIZE} height={PHOTO_SIZE} /> : null}
      {surfaces.map((surface) => {
        const color = isUsable(surface.corners) ? "text-primary" : "text-destructive";
        const [first] = surface.corners;
        return (
          <g key={surface.side} className={color}>
            <polygon
              points={surface.corners.map((corner) => `${corner.x},${corner.y}`).join(" ")}
              fill="currentColor"
              fillOpacity={0.12}
              stroke="currentColor"
              strokeWidth={2}
              vectorEffect="non-scaling-stroke"
            />
            <text
              x={first.x + 24}
              y={first.y + 64}
              fill="currentColor"
              stroke="white"
              strokeWidth={10}
              paintOrder="stroke"
              fontSize={48}
              fontWeight={600}
            >
              {surface.side}
            </text>
            {surface.corners.map((corner, index) => (
              <circle
                key={index}
                cx={corner.x}
                cy={corner.y}
                r={26}
                fill="white"
                stroke="currentColor"
                strokeWidth={12}
                className="cursor-move outline-none focus-visible:fill-current"
                tabIndex={0}
                role="button"
                aria-label={text("corner", { side: surface.side, number: String(index + 1) })}
                onKeyDown={(event) => step(event, surface, index)}
                onPointerDown={(event) => {
                  pulled.current = { side: surface.side, index };
                  area.current?.setPointerCapture(event.pointerId);
                }}
              />
            ))}
          </g>
        );
      })}
    </svg>
  );
}
