import { useEffect, useRef } from "react";
import { nameOfColor, nameOfPlace } from "../names";
import { t } from "../texts";
import { cn } from "./cn";
import { useDesk } from "./context";

/** Shows what `Stage` draws, and the lines and handles above it. The colors are in `stage.css`. */
export function StageView({ className }: { className?: string }) {
  const { editor, stage } = useDesk();
  const frame = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => stage.start(frame.current!, canvas.current!), [stage]);

  const side = nameOfPlace(editor.sideName.value);
  const failure = stage.failure.value;
  return (
    <div className={cn("relative flex min-h-0 min-w-0 flex-col", className)}>
      <div
        ref={frame}
        className={cn(
          "stage",
          stage.hand.value && "stage--hand",
          !stage.hand.value && stage.tool.value !== "move" && "stage--draw",
          stage.overLayer.value && "stage--over",
        )}
      >
        <canvas
          ref={canvas}
          className="stage__layer"
          role="img"
          aria-label={t("The design on the {side} in {color}", {
            side,
            color: nameOfColor(editor.colorName.value),
          })}
        />
        <Overlay />
        {stage.mode.value === "product" && editor.template.value && !stage.surface.value && (
          <p className="absolute inset-x-0 bottom-0 bg-background p-2 text-center text-sm">
            {t("This photo does not show the {side}.", { side })}
          </p>
        )}
      </div>
      {failure && (
        <p role="alert" className="bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {failure}
        </p>
      )}
    </div>
  );
}

// Each part draws itself again only when its own lines change, as some change with every frame.
function Overlay() {
  return (
    <svg className="stage__layer" aria-hidden>
      <Area />
      <Guides />
      <Hovered />
      <Cropped />
      <Selected />
      <Snaps />
      <Drawn />
      <PenLine />
      <Net />
      <Pointer />
      <Marquee />
      <Badge />
      <Rulers />
    </svg>
  );
}

function Area() {
  const { area, grid } = useDesk().stage.overlay.value;
  return (
    <>
      {grid && <path className="stage__grid" d={grid} />}
      <polygon className="stage__area" points={area} />
    </>
  );
}

function Guides() {
  return useDesk().stage.guideLines.value.map((guide, index) => (
    <g key={index}>
      <line className="stage__guide" {...guide} />
      <line className="stage__guide-grip" data-guide={index} {...guide} />
    </g>
  ));
}

function Snaps() {
  return useDesk().stage.snapped.value.map((snap, index) => (
    <line key={index} className="stage__snap" {...snap} />
  ));
}

/** What a click would select. */
function Hovered() {
  return useDesk().stage.hovered.value.map((points, index) => (
    <polygon key={index} className="stage__hovered" points={points} />
  ));
}

/** A line or an area that the design does not show yet. */
function Drawn() {
  const line = useDesk().stage.line.value;
  if (!line) return null;
  if (line.shape) return <polygon className="stage__lasso" points={line.shape} />;
  return (
    <polyline
      className="stage__line"
      points={line.path}
      strokeWidth={line.width}
      strokeOpacity={line.opacity}
      style={{ stroke: line.color }}
    />
  );
}

/** The size of the brush, and where a copy comes from. */
function Pointer() {
  const { stage } = useDesk();
  const source = stage.source.value;
  const cross = source && `M${source.x - 9} ${source.y}h18M${source.x} ${source.y - 9}v18`;
  const cursor = stage.cursor.value;
  const circle = cursor && { r: cursor.radius, cx: cursor.x, cy: cursor.y };
  return (
    <>
      {cross && <path className="stage__cursor stage__cursor--back" d={cross} />}
      {cross && <path className="stage__cursor" d={cross} />}
      {circle && <circle className="stage__cursor stage__cursor--back" {...circle} />}
      {circle && <circle className="stage__cursor" {...circle} />}
    </>
  );
}

function Marquee() {
  const marquee = useDesk().stage.marquee.value;
  return marquee ? <rect className="stage__marquee" {...marquee} /> : null;
}

/** The numbers of what is being dragged. */
function Badge() {
  const badge = useDesk().stage.badge.value;
  if (!badge) return null;
  const width = badge.text.length * 7 + 14;
  return (
    <g transform={`translate(${badge.x} ${badge.y})`}>
      <rect className="stage__badge" x={-width / 2} y="-11" width={width} height="20" rx="4" />
      <text className="stage__badge-text" y="3">
        {badge.text}
      </text>
    </g>
  );
}

/** The whole picture, while it is cropped. */
function Cropped() {
  const { stage } = useDesk();
  const cropped = stage.cropped.value;
  if (!cropped) return null;
  return (
    <g transform={cropped.transform}>
      {cropped.url && (
        <image
          className="stage__whole"
          width="1"
          height="1"
          preserveAspectRatio="none"
          crossOrigin="anonymous"
          href={cropped.url}
        />
      )}
      <rect className="stage__whole-frame" width="1" height="1" />
    </g>
  );
}

function Selected() {
  const { stage } = useDesk();
  const box = stage.selected.value;
  if (!box) return null;
  return (
    <>
      {box.images.map((points, index) => (
        <polygon key={index} className="stage__image" points={points} />
      ))}
      <polygon className="stage__frame" points={box.frame} />
      {box.turns && (
        <>
          <line
            className="stage__stem"
            x1={box.top.x}
            y1={box.top.y}
            x2={box.turn.x}
            y2={box.turn.y}
          />
          <circle
            className="stage__handle stage__handle-turn"
            data-handle="turn"
            r="7"
            cx={box.turn.x}
            cy={box.turn.y}
          />
        </>
      )}
      {box.handles.map((handle) => (
        <g key={handle.name} style={{ cursor: handle.cursor }}>
          <circle
            className="stage__grip"
            data-handle={handle.name}
            r="11"
            cx={handle.x}
            cy={handle.y}
          />
          <circle
            className="stage__handle"
            data-handle={handle.name}
            r="6"
            cx={handle.x}
            cy={handle.y}
          />
        </g>
      ))}
    </>
  );
}

function PenLine() {
  const { stage } = useDesk();
  const path = stage.penLine.value;
  if (!path) return null;
  return (
    <>
      <polyline className="stage__path stage__path--back" points={path.line} />
      <polyline className="stage__path" points={path.line} />
      {path.dots.map((dot) => (
        <g key={dot.name}>
          {dot.handles.map((end) => (
            <g key={end.name}>
              <line className="stage__stem" x1={dot.x} y1={dot.y} x2={end.x} y2={end.y} />
              <circle
                className="stage__handle stage__handle-end"
                r="5"
                data-node={end.name}
                cx={end.x}
                cy={end.y}
              />
            </g>
          ))}
          <rect
            className="stage__handle stage__handle-node"
            width="10"
            height="10"
            data-node={dot.name}
            x={dot.x - 5}
            y={dot.y - 5}
          />
        </g>
      ))}
    </>
  );
}

/** The points of a warp. */
function Net() {
  const { stage } = useDesk();
  const net = stage.net.value;
  if (!net) return null;
  return (
    <>
      {net.lines.map((points, index) => (
        <polyline key={index} className="stage__net" points={points} />
      ))}
      {net.dots.map((dot) => (
        <circle
          key={dot.index}
          className={cn("stage__handle stage__handle-node", !dot.corner && "stage__handle-end")}
          r={dot.corner ? 7 : 5}
          data-control={dot.index}
          cx={dot.x}
          cy={dot.y}
        />
      ))}
    </>
  );
}

function Rulers() {
  const { stage } = useDesk();
  const rulers = stage.rulers.value;
  if (!rulers) return null;
  return (
    <>
      <rect className="stage__ruler" data-ruler="y" width={rulers.width} height="20" />
      <rect className="stage__ruler" data-ruler="x" width="20" height={rulers.height} />
      {rulers.x.map((tick) => (
        <g key={tick.mm}>
          <line className="stage__tick" x1={tick.at} x2={tick.at} y1="12" y2="20" />
          <text className="stage__number" x={tick.at + 2} y="11">
            {tick.mm}
          </text>
        </g>
      ))}
      {rulers.y.map((tick) => (
        <g key={tick.mm}>
          <line className="stage__tick" x1="12" x2="20" y1={tick.at} y2={tick.at} />
          <text className="stage__number" transform={`translate(11 ${tick.at - 2}) rotate(-90)`}>
            {tick.mm}
          </text>
        </g>
      ))}
    </>
  );
}
