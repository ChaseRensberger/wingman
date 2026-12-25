import { Spinner } from "#components/core/spinner";

export function SpinnerShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Spinner</h2>
      <div className="flex items-center gap-3">
        <Spinner />
        <span>Loading results</span>
      </div>
    </section>
  );
}
