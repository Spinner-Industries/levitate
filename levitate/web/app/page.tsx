import Link from "next/link";

export default function Home() {
  return (
    <div className="space-y-6">
      <h1 className="text-4xl font-bold">Exercise Encyclopedia</h1>
      <p className="text-lg text-gray-600">
        Browse, contribute to, and moderate the Levitate community movement
        library.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        <Link
          href="/exercises"
          className="rounded-lg border border-gray-200 p-6 hover:bg-gray-50 transition-colors"
        >
          <h2 className="text-xl font-semibold">Browse Exercises</h2>
          <p className="mt-1 text-gray-500 text-sm">
            Search and filter approved exercise configurations.
          </p>
        </Link>
        <Link
          href="/movements"
          className="rounded-lg border border-gray-200 p-6 hover:bg-gray-50 transition-colors"
        >
          <h2 className="text-xl font-semibold">Browse Movements</h2>
          <p className="mt-1 text-gray-500 text-sm">
            Explore movement instructions and muscles.
          </p>
        </Link>
      </div>
    </div>
  );
}
