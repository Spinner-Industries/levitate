import type { GoMovement } from "@/lib/api";
import { FRONT, BACK } from "@/lib/muscle-map/paths.mjs";
import { diagramLabel, partShade, regionShades, shownParts } from "@/lib/muscle-map/index.mjs";

type Shade = "primary" | "secondary" | "body" | "head" | "hair";
type Side = { viewBox: string; parts: { region: string; paths: string[] }[] };

// No hooks here, so the exercise page draws the diagram with no client JS.

const FILL: Record<Shade, string> = {
  primary: "fill-blue-600",
  secondary: "fill-blue-300",
  body: "fill-gray-200",
  head: "fill-gray-300",
  hair: "fill-gray-500",
};

function Outline({ side, shades }: { side: Side; shades: Record<string, string> }) {
  return <svg viewBox={side.viewBox} className="h-full w-auto" aria-hidden="true">
    {side.parts.map((part, i) => {
      const fill = FILL[partShade(part.region, shades) as Shade];
      return <g key={`${part.region}-${i}`} className={fill} data-region={part.region}>
        {part.paths.map((d, j) => <path key={j} d={d} />)}
      </g>;
    })}
  </svg>;
}

/**
 * Front and back body outlines with the movement's primary regions solid and
 * secondary ones tinted. Draws nothing when no linked region is drawn.
 */
export function MuscleDiagram({ links, className = "" }: { links: GoMovement["muscle_links"]; className?: string }) {
  if (!shownParts(links)) return null;
  const shades = regionShades(links);
  return <figure role="img" aria-label={diagramLabel(links)} className={`flex h-64 justify-center gap-4 ${className}`}>
    <Outline side={FRONT as Side} shades={shades} />
    <Outline side={BACK as Side} shades={shades} />
  </figure>;
}
