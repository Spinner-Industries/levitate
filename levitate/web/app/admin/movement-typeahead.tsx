"use client";

import { GoMovement } from "@/lib/api";

export default function MovementTypeahead({
  id,
  movements,
  movementId,
  movementName,
  excludeId,
  onChange,
}: {
  id: string;
  movements: GoMovement[];
  movementId: string;
  movementName: string;
  excludeId?: string;
  onChange: (movementId: string, movementName: string) => void;
}) {
  const selectedMovement = movements.find((movement) => movement.id === movementId);
  const filteredMovements = movements.filter((movement) =>
    movement.id !== excludeId && movement.name.toLowerCase().includes(movementName.toLowerCase()),
  );

  return <div>
    <input id={id} value={movementName} onChange={(event) => onChange("", event.target.value)} className="mt-1 w-full rounded-md border border-gray-300 px-3 py-2 text-sm focus:border-gray-500 focus:outline-none focus:ring-2 focus:ring-gray-500" autoComplete="off" placeholder="Search movements…" />
    {movementName && !selectedMovement && filteredMovements.length > 0 && <ul className="mt-1 max-h-48 overflow-y-auto rounded-md border bg-white text-sm shadow">
      {filteredMovements.slice(0, 10).map((movement) => <li key={movement.id}><button type="button" onClick={() => onChange(movement.id, movement.name)} className="w-full px-3 py-2 text-left hover:bg-gray-50">{movement.name}</button></li>)}
    </ul>}
    {selectedMovement && <p className="mt-1 text-xs text-gray-500">Matched: <span className="font-medium">{selectedMovement.name}</span> <button type="button" onClick={() => onChange("", "")} className="ml-1 text-red-500">✕</button></p>}
  </div>;
}
