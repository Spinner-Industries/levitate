"use client";

import { KeyboardEvent as ReactKeyboardEvent, PointerEvent as ReactPointerEvent, useEffect, useRef, useState } from "react";

export const MIN_COLUMN_WIDTH = 80;
export const MAX_COLUMN_WIDTH = 720;
const KEYBOARD_STEP = 16;
const KEYBOARD_LARGE_STEP = 64;

export function useColumnWidths(storageKey: string) {
  const widthKey = `${storageKey}:widths`;
  const [widths, setWidths] = useState<Record<string, number>>({});
  const widthsRef = useRef(widths);
  const listenersRef = useRef<{
    move: (event: PointerEvent) => void;
    stop: () => void;
  } | null>(null);

  useEffect(() => {
    widthsRef.current = widths;
  }, [widths]);

  useEffect(() => {
    const saved = localStorage.getItem(widthKey);
    if (!saved) return;
    try {
      const parsed = JSON.parse(saved) as Record<string, number>;
      setWidths(
        Object.fromEntries(
          Object.entries(parsed).map(([key, width]) => [
            key,
            Math.min(MAX_COLUMN_WIDTH, Math.max(MIN_COLUMN_WIDTH, width)),
          ])
        )
      );
    } catch {
      localStorage.removeItem(widthKey);
    }
  }, [widthKey]);

  useEffect(
    () => () => {
      if (!listenersRef.current) return;
      window.removeEventListener("pointermove", listenersRef.current.move);
      window.removeEventListener("pointerup", listenersRef.current.stop);
      window.removeEventListener("pointercancel", listenersRef.current.stop);
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
    },
    []
  );

  function startResize(
    event: ReactPointerEvent<HTMLButtonElement>,
    columnKey: string,
    measuredWidth: number
  ) {
    event.preventDefault();
    event.stopPropagation();
    const startX = event.clientX;
    const startWidth = widthsRef.current[columnKey] ?? measuredWidth;

    document.body.style.cursor = "col-resize";
    document.body.style.userSelect = "none";

    function move(moveEvent: PointerEvent) {
      const nextWidth = Math.min(
        MAX_COLUMN_WIDTH,
        Math.max(MIN_COLUMN_WIDTH, startWidth + moveEvent.clientX - startX)
      );
      setWidths((current) => {
        const next = { ...current, [columnKey]: nextWidth };
        widthsRef.current = next;
        return next;
      });
    }

    function stop() {
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
      localStorage.setItem(widthKey, JSON.stringify(widthsRef.current));
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
      listenersRef.current = null;
    }

    listenersRef.current = { move, stop };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
  }

  // The keyboard alternative to dragging (WCAG 2.1.1, 2.5.7): arrows nudge
  // the width, Shift+arrow nudges further, Home/End jump to the limits.
  function resizeWithKeyboard(
    event: ReactKeyboardEvent<HTMLButtonElement>,
    columnKey: string,
    measuredWidth: number
  ) {
    const step = event.shiftKey ? KEYBOARD_LARGE_STEP : KEYBOARD_STEP;
    const startWidth = widthsRef.current[columnKey] ?? measuredWidth;
    const target = {
      ArrowRight: startWidth + step,
      ArrowLeft: startWidth - step,
      Home: MIN_COLUMN_WIDTH,
      End: MAX_COLUMN_WIDTH,
    }[event.key];
    if (target === undefined) return;
    event.preventDefault();
    event.stopPropagation();
    const nextWidth = Math.min(MAX_COLUMN_WIDTH, Math.max(MIN_COLUMN_WIDTH, Math.round(target)));
    const next = { ...widthsRef.current, [columnKey]: nextWidth };
    widthsRef.current = next;
    setWidths(next);
    localStorage.setItem(widthKey, JSON.stringify(next));
  }

  function resetWidths() {
    setWidths({});
    widthsRef.current = {};
    localStorage.removeItem(widthKey);
  }

  return { widths, startResize, resizeWithKeyboard, resetWidths };
}
