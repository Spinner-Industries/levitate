"use client";

import { useEffect, useState } from "react";
import type { GoPose, GoPoseV1 } from "@/lib/api";
import { BOX, easeLoop } from "@/lib/pose-figure.mjs";
import { PoseFigureLines, PoseGround } from "@/app/pose-figure";

/** The A → B → A eased position (0–1) while playing; 1 (frame B) when not. */
export function usePoseLoop(playing: boolean): number {
  const [t, setT] = useState(playing ? 0 : 1);
  useEffect(() => {
    if (!playing) {
      setT(1);
      return;
    }
    let frame = 0;
    const start = performance.now();
    const tick = (now: number) => {
      setT(easeLoop(now - start));
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [playing]);
  return t;
}

/** A pose as a self-contained figure at yaw (the pose's own unless given): looping while animate is set, else frame B. */
export function PoseFigure({ pose, yaw, animate = false, className = "" }: { pose: GoPose | GoPoseV1; yaw?: number; animate?: boolean; className?: string }) {
  const t = usePoseLoop(animate);
  return <svg viewBox={`0 0 ${BOX} ${BOX}`} className={className} role="img" aria-label="Exercise figure">
    <PoseGround />
    <PoseFigureLines pose={pose} t={t} yaw={yaw} />
  </svg>;
}
