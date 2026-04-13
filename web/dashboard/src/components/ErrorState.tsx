"use client";

type ErrorStateProps = {
  title?: string;
  description?: string;
  onRetry?: () => void;
};

export function ErrorState({
  title = "Unable to load dashboard data",
  description = "The WorkerGraph API is unavailable right now. Retry when the backend is healthy again.",
  onRetry,
}: ErrorStateProps) {
  return (
    <div className="panel flex flex-col items-start gap-4 p-6">
      <div>
        <p className="text-xs font-semibold uppercase tracking-[0.2em] text-rose-300">API degraded</p>
        <h2 className="mt-2 text-xl font-semibold text-white">{title}</h2>
        <p className="mt-2 max-w-2xl text-sm text-slate-400">{description}</p>
      </div>
      {onRetry ? (
        <button type="button" onClick={onRetry} className="btn-secondary">
          Retry request
        </button>
      ) : null}
    </div>
  );
}
