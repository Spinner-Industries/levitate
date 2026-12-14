"use client";

import { use, useEffect, useRef, useState } from "react";
import type { KeyboardEvent, PointerEvent } from "react";
import Link from "next/link";
import { InlineConfirm, useInlineConfirm } from "@/app/admin/inline-confirm";
import { PoseFigureLines, PoseGround, PoseIcon } from "@/app/pose-figure";
import { usePoseLoop } from "@/app/pose-figure-client";
import { api, AdminPoseEntry, GoPose, PoseLoad, PoseRequest } from "@/lib/api";
import { BOX, LOAD_KINDS } from "@/lib/pose-figure.mjs";
import {
  VIEWS,
  applyBasePose,
  clientToBox,
  copyFrame,
  copyFromMovement,
  editablePose,
  handlePoint,
  measureLengths,
  mirrorPose,
  moveJoint,
  nudgeJoint,
  paneHandles,
  poseInheritRequest,
  poseNoneRequest,
  poseRevertRequest,
  poseSaveRequest,
  setBench,
  setLoad,
  setYaw,
  swapSides,
  toggleTrace,
  turnYaw,
} from "@/lib/pose-editor.mjs";
import { BASE_POSES, basePoseGroups } from "@/lib/pose-presets.mjs";
import { POSES_HREF, isPoseDone, poseStatusLabel } from "@/lib/pose-queue.mjs";

type Pane = "side" | "front";
type Side = "right" | "left" | "both";
type Lengths = Record<string, number>[];
type MoveOptions = { mirror: boolean; side: Side; lengths: Lengths | null };

const JOINT_NAMES: Record<string, string> = { h: "head", s: "shoulder", e: "elbow", w: "hand", p: "hip", k: "knee", a: "ankle", hl: "heel", t: "toe", load: "load" };
const SIDE_NAMES: Record<string, string> = { r: "right", l: "left" };
/** A handle's name: "head", "right elbow", "elbow" for both sides together, "right dumbbell", or "bench point 2". */
function handleName(handle: string) {
  if (handle.startsWith("bench:")) return `bench point ${Number(handle.split(":")[1]) + 1}`;
  if (handle.startsWith("pair:")) {
    const base = handle.slice(5);
    return base === "load" ? "dumbbells" : JOINT_NAMES[base];
  }
  const side = SIDE_NAMES[handle[0]];
  const base = handle.slice(1);
  if (side && base === "load") return `${side} dumbbell`;
  if (side && JOINT_NAMES[base]) return `${side} ${JOINT_NAMES[base]}`;
  return JOINT_NAMES[handle] ?? handle;
}
const FRAME_NAMES = ["A", "B"];
const PANE_NAMES: Record<Pane, string> = { side: "Side", front: "Front" };
const PANE_YAW: Record<Pane, number> = { side: 0, front: 90 };
const LOAD_NAMES: Record<PoseLoad, string> = { none: "No load", barbell: "Barbell", dumbbells: "Dumbbells", single: "Single (kettlebell, cable, pad)" };
const SIDE_CHOICES: { value: Side; label: string }[] = [{ value: "left", label: "Left" }, { value: "right", label: "Right" }, { value: "both", label: "Both" }];
const BASE_POSE_GROUPS = basePoseGroups();
const GRID = Array.from({ length: BOX / 10 - 1 }, (_, i) => (i + 1) * 10);

type Selected = { frame: number; pane: Pane; handle: string } | null;

const message = (reason: unknown, fallback: string) => reason instanceof Error ? reason.message : fallback;

/** One frame in one pane: the figure from the side (x, y) or the front (z, y), with a handle on every joint. */
function PaneEditor({ pose, frame, pane, selected, options, onSelect, onChange }: {
  pose: GoPose;
  frame: number;
  pane: Pane;
  selected: Selected;
  options: MoveOptions;
  onSelect: (selected: Selected) => void;
  onChange: (pose: GoPose) => void;
}) {
  const svg = useRef<SVGSVGElement>(null);
  const [dragging, setDragging] = useState<string | null>(null);
  const handles = paneHandles(pose, frame, pane) as { handle: string; point: [number, number] }[];
  const active = selected?.frame === frame && selected.pane === pane ? selected.handle : null;

  function startDrag(event: PointerEvent<SVGCircleElement>, handle: string) {
    event.preventDefault();
    svg.current?.setPointerCapture(event.pointerId);
    svg.current?.focus();
    setDragging(handle);
    onSelect({ frame, pane, handle });
  }

  function drag(event: PointerEvent<SVGSVGElement>) {
    if (!dragging || !svg.current) return;
    onChange(moveJoint(pose, frame, dragging, pane, clientToBox(event.clientX, event.clientY, svg.current.getBoundingClientRect()), options));
  }

  function nudge(event: KeyboardEvent<SVGSVGElement>) {
    if (event.key === "Escape") return onSelect(null);
    if (!active) return;
    const next = nudgeJoint(pose, frame, active, pane, event.key, event.shiftKey, options);
    if (!next) return;
    event.preventDefault();
    onChange(next);
  }

  return <figure className="space-y-1">
    <figcaption className="text-xs text-gray-500">{PANE_NAMES[pane]} {pane === "side" ? "(drag sets x, y)" : "(drag sets z, y; the right side is on the left)"}</figcaption>
    <svg
      ref={svg}
      viewBox={`0 0 ${BOX} ${BOX}`}
      tabIndex={0}
      aria-label={`Frame ${FRAME_NAMES[frame]} ${pane} editor${active ? `, ${handleName(active)} selected` : ""}`}
      className="aspect-square w-full touch-none select-none rounded border bg-white text-gray-900 outline-none focus:ring-2 focus:ring-blue-500"
      onPointerMove={drag}
      onPointerUp={() => setDragging(null)}
      onPointerCancel={() => setDragging(null)}
      onKeyDown={nudge}
    >
      <g stroke="currentColor" strokeWidth={0.3} opacity={0.12}>
        {GRID.map((v) => <line key={`x${v}`} x1={v} x2={v} y1={0} y2={BOX} />)}
        {GRID.map((v) => <line key={`y${v}`} y1={v} y2={v} x1={0} x2={BOX} />)}
      </g>
      <PoseGround />
      <PoseFigureLines pose={pose} t={frame} yaw={PANE_YAW[pane]} traces={false} />
      {handles.map(({ handle, point: [x, y] }) => {
        const isActive = handle === active;
        const idle = handle.startsWith("bench:") ? "fill-transparent stroke-amber-500" : /^l./.test(handle) && handle !== "load" ? "fill-transparent stroke-purple-400" : "fill-transparent stroke-blue-400";
        return <g key={handle} className="cursor-grab">
          <circle cx={x} cy={y} r={2.8} className={isActive ? "fill-blue-600 stroke-blue-600" : idle} strokeWidth={0.8} />
          <circle cx={x} cy={y} r={6} fill="transparent" onPointerDown={(event) => startDrag(event, handle)}>
            <title>{handleName(handle)}</title>
          </circle>
        </g>;
      })}
    </svg>
  </figure>;
}

/** A frame (A or B): a small figure at the pose's default view, then its side and front panes. */
function FrameEditor({ pose, frame, selected, options, onSelect, onChange, onReplace }: {
  pose: GoPose;
  frame: number;
  selected: Selected;
  options: MoveOptions;
  onSelect: (selected: Selected) => void;
  onChange: (pose: GoPose) => void;
  onReplace: (pose: GoPose) => void;
}) {
  return <section className="space-y-2 rounded border p-2">
    <header className="flex items-center justify-between gap-2 text-sm font-medium text-gray-700">
      <span className="flex items-center gap-2">
        <svg viewBox={`0 0 ${BOX} ${BOX}`} width={32} height={32} role="img" aria-label={`Frame ${FRAME_NAMES[frame]} at the default view`} className="rounded border bg-white text-gray-900">
          <PoseGround />
          <PoseFigureLines pose={pose} t={frame} traces={false} strokeWidth={3} />
        </svg>
        Frame {FRAME_NAMES[frame]}
      </span>
      <button type="button" onClick={() => onReplace(copyFrame(pose, frame))} className="rounded border px-2 py-0.5 text-xs">Copy to {FRAME_NAMES[1 - frame]}</button>
    </header>
    <div className="grid grid-cols-2 gap-2">
      <PaneEditor pose={pose} frame={frame} pane="side" selected={selected} options={options} onSelect={onSelect} onChange={onChange} />
      <PaneEditor pose={pose} frame={frame} pane="front" selected={selected} options={options} onSelect={onSelect} onChange={onChange} />
    </div>
  </section>;
}

export default function AdminPoseEditorPage({ params }: { params: Promise<{ kind: string; id: string }> }) {
  const { kind, id } = use(params);
  const [entry, setEntry] = useState<AdminPoseEntry | null>(null);
  const [pose, setPose] = useState<GoPose | null>(null);
  const [lengths, setLengths] = useState<Lengths>([]);
  const [selected, setSelected] = useState<Selected>(null);
  const [mirror, setMirror] = useState(true);
  const [lock, setLock] = useState(true);
  const [side, setSide] = useState<Side>("both");
  const [view, setView] = useState(0);
  const [playing, setPlaying] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const turning = useRef<{ x: number; yaw: number } | null>(null);
  const confirmAction = useInlineConfirm();
  const t = usePoseLoop(playing);

  useEffect(() => {
    if (kind !== "movement" && kind !== "family") {
      setError("Unknown pose kind.");
      return;
    }
    api.getAdminPose(kind, id).then(load).catch((reason) => setError(message(reason, "Failed to load pose.")));
  }, [kind, id]);

  /** A pose replaced whole: its limb lengths are measured again. */
  function replace(next: GoPose) {
    setPose(next);
    setLengths(measureLengths(next) as Lengths);
  }

  function load(next: AdminPoseEntry) {
    const editable = editablePose(next) as GoPose;
    setEntry(next);
    replace(editable);
    setView(editable.yaw);
  }

  async function send(build: () => PoseRequest, done: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      load(await api.sendPoseRequest(build()));
      setNotice(done);
    } catch (reason) {
      setError(message(reason, "Could not save the pose."));
    } finally {
      setBusy(false);
    }
  }

  async function copyMovement() {
    if (!entry?.movement_id || !pose) return;
    setError("");
    setNotice("");
    try {
      const movement = await api.getAdminPose("movement", entry.movement_id);
      const source = movement.pose ?? movement.resolved_pose;
      if (!source) throw new Error(`${movement.name} has no pose to copy.`);
      replace(copyFromMovement(pose, source));
      setNotice(`Copied ${movement.name}'s pose. Save to keep it.`);
    } catch (reason) {
      setError(message(reason, "Could not load the movement's pose."));
    }
  }

  function startFrom(id: string) {
    const base = BASE_POSES.find((candidate) => candidate.id === id);
    const next = pose && applyBasePose(pose, id);
    if (!base || !next) return;
    replace(next);
    setSelected(null);
    setError("");
    setNotice(`Both frames set to ${base.name}. Move frame B's joints to draw the movement.`);
  }

  function lockLengths(on: boolean) {
    setLock(on);
    if (on && pose) setLengths(measureLengths(pose) as Lengths);
  }

  function startTurn(event: PointerEvent<SVGSVGElement>) {
    event.currentTarget.setPointerCapture(event.pointerId);
    turning.current = { x: event.clientX, yaw: view };
  }

  function turn(event: PointerEvent<SVGSVGElement>) {
    if (!turning.current) return;
    setView(turnYaw(turning.current.yaw, event.clientX - turning.current.x, event.currentTarget.getBoundingClientRect().width));
  }

  if (error && !entry) return <p className="text-red-600">{error}</p>;
  if (!entry || !pose) return <div className="h-40 animate-pulse rounded-lg bg-gray-100" />;

  const saved = editablePose(entry);
  const dirty = JSON.stringify(saved) !== JSON.stringify(pose);
  const options: MoveOptions = { mirror, side, lengths: lock ? lengths : null };
  const selectedPoint = selected && handlePoint(pose, selected.frame, selected.handle, selected.pane) as [number, number] | undefined;
  return <div className="max-w-6xl space-y-6">
    <div className="flex gap-4 text-sm">
      <Link href={POSES_HREF} className="text-blue-700 hover:underline">← Pose queue</Link>
      {entry.kind === "family" && entry.movement_id && <Link href={`/admin/poses/movement/${entry.movement_id}`} className="text-blue-700 hover:underline">{entry.movement_name ?? "Movement"} pose</Link>}
    </div>
    <div className="flex flex-wrap items-start gap-3">
      <div className="flex-1">
        <h1 className="text-3xl font-bold">{entry.name}</h1>
        <p className="mt-1 text-sm text-gray-500">
          {entry.kind === "family" ? `Exercise family · ${entry.inherits ? `inherits ${entry.movement_name ?? "its movement"}'s pose` : entry.pose_status === "none" ? "no figure" : entry.pose ? "own pose" : "no figure until reviewed"}` : "Movement pattern"}
        </p>
      </div>
      <span className={`rounded px-2 py-1 text-xs font-medium ${isPoseDone(entry) ? "bg-green-100 text-green-800" : "bg-amber-100 text-amber-800"}`}>{poseStatusLabel(entry.pose_status)}</span>
    </div>

    <div className="flex flex-wrap items-center gap-4 text-sm">
      <label className="flex items-center gap-1.5">
        <input type="checkbox" checked={mirror} onChange={(event) => setMirror(event.target.checked)} /> Mirror left and right
      </label>
      <label className="flex items-center gap-1.5">
        <input type="checkbox" checked={lock} onChange={(event) => lockLengths(event.target.checked)} /> Lock limb lengths
      </label>
      <div role="group" aria-label="Where the sides overlap in the side pane, move" className="flex items-center gap-1">
        <span className="text-gray-600">Overlapping sides move:</span>
        {SIDE_CHOICES.map((choice) => <button key={choice.value} type="button" aria-pressed={side === choice.value} onClick={() => setSide(choice.value)} className={`h-7 rounded border px-2 text-xs ${side === choice.value ? "border-blue-700 bg-blue-50 text-blue-800" : ""}`}>{choice.label}</button>)}
      </div>
    </div>

    <div className="grid gap-4 lg:grid-cols-[1fr_1fr_minmax(0,0.8fr)]">
      <FrameEditor pose={pose} frame={0} selected={selected} options={options} onSelect={setSelected} onChange={setPose} onReplace={replace} />
      <FrameEditor pose={pose} frame={1} selected={selected} options={options} onSelect={setSelected} onChange={setPose} onReplace={replace} />
      <figure className="space-y-2">
        <figcaption className="flex items-center justify-between text-sm font-medium text-gray-700">
          Preview · {view}°
          <button type="button" onClick={() => setPlaying(!playing)} className="rounded border px-2 py-0.5 text-xs">{playing ? "Pause" : "Play"}</button>
        </figcaption>
        <svg
          viewBox={`0 0 ${BOX} ${BOX}`}
          role="img"
          aria-label={`Pose preview at ${view}°; drag sideways to turn`}
          className="aspect-square w-full cursor-ew-resize touch-none select-none rounded border bg-white text-gray-900"
          onPointerDown={startTurn}
          onPointerMove={turn}
          onPointerUp={() => { turning.current = null; }}
          onPointerCancel={() => { turning.current = null; }}
        >
          <PoseGround />
          <PoseFigureLines pose={pose} t={t} yaw={view} />
        </svg>
        <div className="flex flex-wrap gap-1">
          {VIEWS.map((option) => <button key={option.yaw} type="button" aria-pressed={view === option.yaw} onClick={() => setView(option.yaw)} className={`h-7 rounded border px-2 text-xs ${view === option.yaw ? "border-blue-700 bg-blue-50 text-blue-800" : ""}`}>{option.label}</button>)}
        </div>
        <button type="button" disabled={view === pose.yaw} onClick={() => setPose(setYaw(pose, view))} className="h-8 rounded border px-3 text-xs disabled:opacity-50">
          {view === pose.yaw ? `Default view: ${pose.yaw}°` : "Use as default view"}
        </button>
      </figure>
    </div>

    <div className="flex flex-wrap items-center gap-2 text-sm">
      <select aria-label="Start from a base pose" value="" onChange={(event) => startFrom(event.target.value)} className="h-9 rounded border bg-white px-2">
        <option value="" disabled>Start from a base pose…</option>
        {BASE_POSE_GROUPS.map(({ group, poses }) => {
          const choices = poses.map((base) => <option key={base.id} value={base.id}>{base.label}</option>);
          return group ? <optgroup key={group} label={group}>{choices}</optgroup> : choices;
        })}
      </select>
      <button type="button" onClick={() => replace(mirrorPose(pose))} className="h-9 rounded border px-3">Flip front–back</button>
      <button type="button" onClick={() => replace(swapSides(pose))} className="h-9 rounded border px-3">Swap left and right</button>
      <button type="button" onClick={() => { setSelected(null); setPose(setBench(pose, "bench")); }} className="h-9 rounded border px-3">{pose.bench ? "Reset to flat bench" : "Add bench"}</button>
      <button type="button" onClick={() => { setSelected(null); setPose(setBench(pose, "platform")); }} className="h-9 rounded border px-3">{pose.bench ? "Reset to platform" : "Add platform"}</button>
      {pose.bench && <button type="button" onClick={() => { setSelected(null); setPose(setBench(pose, null)); }} className="h-9 rounded border px-3">Remove bench</button>}
    </div>

    <div className="flex flex-wrap items-center gap-4 text-sm">
      <label className="flex items-center gap-1.5">
        Load
        <select value={pose.load} onChange={(event) => setPose(setLoad(pose, event.target.value as PoseLoad))} className="h-8 rounded border bg-white px-2">
          {(LOAD_KINDS as PoseLoad[]).map((load) => <option key={load} value={load}>{LOAD_NAMES[load]}</option>)}
        </select>
      </label>
      <label className="flex items-center gap-1.5">
        <input type="checkbox" checked={pose.trace.includes("load")} disabled={pose.load === "none"} onChange={() => setPose(toggleTrace(pose, "load"))} /> Trace load
      </label>
      <label className="flex items-center gap-1.5">
        <input type="checkbox" checked={pose.trace.includes("hip")} onChange={() => setPose(toggleTrace(pose, "hip"))} /> Trace hip
      </label>
      <span className="text-gray-500">
        {selected && selectedPoint
          ? `${selected.handle.startsWith("bench:") ? "" : `Frame ${FRAME_NAMES[selected.frame]} `}${handleName(selected.handle)} at ${selectedPoint[0]}, ${selectedPoint[1]} in the ${selected.pane} pane — arrow keys nudge, shift for 5`
          : "Drag a joint, or click one and use the arrow keys."}
      </span>
    </div>

    <div className="flex flex-wrap items-center gap-2">
      <button type="button" disabled={busy} onClick={() => void send(() => poseSaveRequest(entry, pose), "Saved as reviewed.")} className="h-9 rounded bg-blue-700 px-3 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-50">Save as reviewed</button>
      {entry.kind === "family" && !entry.pose && !entry.inherits && entry.movement_pose && <span className="flex items-center gap-2">
        <PoseIcon pose={entry.movement_pose} size={36} label={`${entry.movement_name ?? "Movement"}'s figure`} className="shrink-0 rounded border text-gray-900" />
        <button type="button" disabled={busy} onClick={() => void send(() => poseInheritRequest(entry), "Now uses the movement's figure.")} className="h-9 rounded border border-blue-700 px-3 text-sm text-blue-700">Use the movement&apos;s figure</button>
      </span>}
      {(entry.pose_status !== "none" || entry.inherits) && <button type="button" disabled={busy} onClick={() => confirmAction.ask(entry.kind === "family" ? "Show no figure for this family, not even its movement's?" : "Show no figure for this movement?", "No figure", () => send(() => poseNoneRequest(entry), "Marked as no figure."))} className="h-9 rounded border px-3 text-sm">No figure</button>}
      {dirty && <button type="button" disabled={busy} onClick={() => replace(saved)} className="h-9 rounded border px-3 text-sm">Discard changes</button>}
      {entry.kind === "family" && entry.movement_id && <button type="button" disabled={busy} onClick={() => void copyMovement()} className="h-9 rounded border px-3 text-sm">Copy from movement</button>}
      {entry.generated_pose && <button type="button" disabled={busy} onClick={() => confirmAction.ask("Replace this pose with the generated one and mark it generated?", "Revert", () => send(() => poseRevertRequest(entry), "Reverted to the generated pose."))} className="h-9 rounded border px-3 text-sm">Revert to generated</button>}
      {entry.kind === "family" && entry.pose && <button type="button" disabled={busy} onClick={() => confirmAction.ask(`Delete this family's pose so it shows ${entry.movement_name ?? "its movement"}'s?`, "Inherit", () => send(() => poseInheritRequest(entry), "Now inherits the movement's pose."))} className="h-9 rounded border border-red-700 px-3 text-sm text-red-700">Inherit from movement</button>}
      {dirty && <span className="text-sm text-amber-700">Unsaved changes</span>}
    </div>
    <InlineConfirm state={confirmAction} />
    {error && <p role="alert" className="text-sm text-red-600">{error}</p>}
    {notice && <p className="text-sm text-green-700">{notice}</p>}

    <details>
      <summary className="cursor-pointer text-sm text-gray-600">Pose JSON</summary>
      <pre className="mt-2 overflow-x-auto rounded bg-gray-50 p-3 text-xs">{JSON.stringify(pose)}</pre>
    </details>
  </div>;
}
