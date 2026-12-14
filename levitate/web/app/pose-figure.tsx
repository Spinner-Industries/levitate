import type { GoPose, GoPoseV1 } from "@/lib/api";
import { BOX, GROUND, benchParts, figureParts, interpolateFrame, liftPose, squareBounds, traceLine } from "@/lib/pose-figure.mjs";

type Point = [number, number];
type Frame = Record<string, [number, number, number]>;
type Ring = { cx: number; cy: number; rx: number; ry: number };

const points = (line: Point[]) => line.map(([x, y]) => `${x},${y}`).join(" ");

// No hooks here, so server components can draw a figure with no client JS;
// the animated loop is in pose-figure-client.tsx.

/**
 * The technical figure (ADR 055) at position t between frame A (0) and frame
 * B (1), projected at yaw (ADR 065; the pose's own unless given), as SVG in
 * the 160 box: hairlines in currentColor, the far limbs dashed, the load an
 * accent, and each trace a dashed path with a marker. A pose's bench or
 * platform is drawn behind the figure, muted. A v1 pose is lifted first.
 */
export function PoseFigureLines({ pose, t, yaw, traces = true, bench = true, strokeWidth = 1.4 }: { pose: GoPose | GoPoseV1; t: number; yaw?: number; traces?: boolean; bench?: boolean; strokeWidth?: number }) {
  const figure = liftPose(pose) as GoPose;
  const view = yaw ?? figure.yaw ?? 0;
  const [a, b] = figure.frames as Frame[];
  const frame = interpolateFrame(a, b, t) as Frame;
  const parts = figureParts(frame, { load: figure.load, yaw: view });
  const support = bench ? benchParts(figure.bench, view) as { pads: Point[][]; edges: Point[][]; legs: Point[][] } | null : null;
  const load = parts.load as { bar: Point[] | null; rings: Ring[] } | null;
  return <g fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round" strokeWidth={strokeWidth}>
    {support && <g opacity={0.4}>
      {support.legs.map((leg, i) => <polyline key={`leg-${i}`} points={points(leg)} />)}
      {support.edges.map((edge, i) => <polyline key={`edge-${i}`} points={points(edge)} />)}
      {support.pads.map((pad, i) => <polyline key={`pad-${i}`} points={points(pad)} strokeWidth={strokeWidth * 2.6} />)}
    </g>}
    {traces && figure.trace.map((trace) => {
      const line = traceLine(figure, trace, view) as Point[] | null;
      if (!line) return null;
      const at: Point = [line[0][0] + (line[1][0] - line[0][0]) * t, line[0][1] + (line[1][1] - line[0][1]) * t];
      return <g key={trace} className="text-blue-500" stroke="currentColor" strokeWidth={0.8}>
        <polyline points={points(line)} strokeDasharray="2 3" opacity={0.6} />
        <circle cx={at[0]} cy={at[1]} r={1.6} fill="currentColor" />
      </g>;
    })}
    {parts.far.map((line, i) => <polyline key={`far-${i}`} points={points(line as Point[])} strokeDasharray="3 2.5" opacity={0.45} />)}
    {parts.near.map((line, i) => <polyline key={`near-${i}`} points={points(line as Point[])} />)}
    <polyline points={points(parts.neck as Point[])} />
    <circle cx={parts.head.cx} cy={parts.head.cy} r={parts.head.r} />
    {(parts.joints as Point[]).map(([x, y], i) => <circle key={`joint-${i}`} cx={x} cy={y} r={1.6} className="fill-white" />)}
    {load && <g className="text-blue-600" stroke="currentColor" strokeWidth={1.8}>
      {load.bar && <polyline points={points(load.bar)} />}
      {load.rings.map((ring, i) => <ellipse key={`ring-${i}`} cx={ring.cx} cy={ring.cy} rx={ring.rx} ry={ring.ry} />)}
    </g>}
  </g>;
}

/** The ground the figure stands on, across the box. */
export function PoseGround() {
  return <line x1={0} x2={BOX} y1={GROUND} y2={GROUND} stroke="currentColor" strokeWidth={0.8} opacity={0.5} />;
}

/** The static bottom frame (B) at yaw (the pose's own unless given), cropped to the figure — without its bench — so it fills a small box. */
export function PoseIcon({ pose, yaw, size = 40, label = "Exercise figure", className = "" }: { pose: GoPose | GoPoseV1; yaw?: number; size?: number; label?: string; className?: string }) {
  const figure = liftPose(pose) as GoPose;
  const view = yaw ?? figure.yaw ?? 0;
  const b = squareBounds([figure.frames[1]], 3, { yaw: view, load: figure.load });
  // Thicken the hairlines as the crop scales the figure down.
  const strokeWidth = Math.max(1.4, (b.width / size) * 1.2);
  return <svg viewBox={`${b.x} ${b.y} ${b.width} ${b.height}`} width={size} height={size} className={className} role="img" aria-label={label}>
    <PoseFigureLines pose={figure} t={1} yaw={view} traces={false} bench={false} strokeWidth={strokeWidth} />
  </svg>;
}
