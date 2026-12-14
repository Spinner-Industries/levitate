type MovementListEditorProps = {
  label: string;
  values: string[];
  onChange: (values: string[]) => void;
  placeholder?: string;
};

export function MovementListEditor({
  label,
  values,
  onChange,
  placeholder,
}: MovementListEditorProps) {
  function update(index: number, value: string) {
    onChange(values.map((item, i) => (i === index ? value : item)));
  }

  function move(index: number, offset: number) {
    const next = [...values];
    const [item] = next.splice(index, 1);
    next.splice(index + offset, 0, item);
    onChange(next);
  }

  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium text-gray-700">{label}</legend>
      {values.map((value, index) => (
        <div key={index} className="flex items-center gap-2">
          <input
            aria-label={`${label} row ${index + 1}`}
            value={value}
            onChange={(event) => update(index, event.target.value)}
            placeholder={placeholder}
            className="w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500"
          />
          <button
            type="button"
            aria-label="Move up"
            disabled={index === 0}
            onClick={() => move(index, -1)}
            className="rounded border px-2 py-2 text-sm disabled:opacity-30"
          >
            ↑
          </button>
          <button
            type="button"
            aria-label="Move down"
            disabled={index === values.length - 1}
            onClick={() => move(index, 1)}
            className="rounded border px-2 py-2 text-sm disabled:opacity-30"
          >
            ↓
          </button>
          <button
            type="button"
            aria-label="Remove"
            onClick={() => onChange(values.filter((_, i) => i !== index))}
            className="rounded border border-red-200 px-2 py-2 text-sm text-red-700"
          >
            Remove
          </button>
        </div>
      ))}
      <button
        type="button"
        onClick={() => onChange([...values, ""])}
        className="rounded border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50"
      >
        Add row
      </button>
    </fieldset>
  );
}
