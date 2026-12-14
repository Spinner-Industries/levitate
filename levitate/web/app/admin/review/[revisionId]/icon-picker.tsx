import type { GoPoseV1 } from "@/lib/api";
import { PoseIcon } from "@/app/pose-figure";
import { equipmentSrc, iconLabel, parseIcon, patternPose, pickerGroups } from "@/lib/movement-icon.mjs";

type IconPickerProps = {
  value: string;
  onChange: (value: string) => void;
};

// The curated icon grid (#2265) in place of the free-text SF Symbol field:
// equipment SVGs, movement-pattern figures and a short symbol list. Symbols
// can't be drawn on the web, so they show as their names.
export function IconPicker({ value, onChange }: IconPickerProps) {
  return (
    <div className="space-y-3">
      {pickerGroups(value).map((group) => (
        <div key={group.title}>
          <div className="mb-1 text-xs font-semibold uppercase text-gray-500">{group.title}</div>
          <div className="flex flex-wrap gap-2">
            {group.values.map((option) => {
              const selected = option === value.trim();
              return (
                <button
                  key={option}
                  type="button"
                  onClick={() => onChange(option)}
                  aria-pressed={selected}
                  aria-label={iconLabel(option)}
                  title={iconLabel(option)}
                  className={`flex h-12 min-w-12 items-center justify-center rounded-md border px-1 text-gray-700 ${
                    selected ? "border-blue-600 bg-blue-50" : "border-gray-200 bg-gray-50 hover:bg-gray-100"
                  }`}
                >
                  <IconGlyph value={option} />
                </button>
              );
            })}
          </div>
        </div>
      ))}
    </div>
  );
}

function IconGlyph({ value }: { value: string }) {
  const icon = parseIcon(value);
  if (icon.kind === "equipment") {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={equipmentSrc(icon.name)} alt="" width={28} height={28} />;
  }
  if (icon.kind === "pattern") {
    return <PoseIcon pose={patternPose(icon.name) as GoPoseV1} size={36} label={iconLabel(value)} />;
  }
  return <span className="max-w-32 truncate text-[10px]">{icon.name || "—"}</span>;
}
