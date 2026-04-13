export function cn(...classes: Array<string | false | null | undefined>) {
  return classes.filter(Boolean).join(" ");
}

function toDate(value?: string | null) {
  if (!value) {
    return null;
  }

  const parsed = new Date(value);

  if (Number.isNaN(parsed.getTime()) || parsed.getUTCFullYear() < 1971) {
    return null;
  }

  return parsed;
}

export function formatNumber(value?: number | null) {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }

  return new Intl.NumberFormat("en-US", {
    notation: Math.abs(value) >= 1000 ? "compact" : "standard",
    maximumFractionDigits: 1,
  }).format(value);
}

export function formatPercent(value?: number | null, maximumFractionDigits = 0) {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }

  return new Intl.NumberFormat("en-US", {
    style: "percent",
    maximumFractionDigits,
  }).format(value);
}

export function formatDuration(value?: number | null) {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "—";
  }

  let remaining = Math.max(0, Math.round(value));
  const days = Math.floor(remaining / 86_400);
  remaining -= days * 86_400;
  const hours = Math.floor(remaining / 3_600);
  remaining -= hours * 3_600;
  const minutes = Math.floor(remaining / 60);

  const parts = [
    days ? `${days}d` : null,
    hours ? `${hours}h` : null,
    minutes ? `${minutes}m` : null,
    !days && !hours && !minutes ? `${remaining}s` : null,
  ].filter(Boolean);

  return parts.slice(0, 2).join(" ");
}

export function formatDateTime(value?: string | null) {
  const parsed = toDate(value);

  if (!parsed) {
    return "—";
  }

  return new Intl.DateTimeFormat("en-US", {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(parsed);
}

export function formatRelativeTime(value?: string | null) {
  const parsed = toDate(value);

  if (!parsed) {
    return "—";
  }

  const diffMs = parsed.getTime() - Date.now();
  const absMs = Math.abs(diffMs);
  const formatter = new Intl.RelativeTimeFormat("en-US", { numeric: "auto" });

  if (absMs < 60_000) {
    return formatter.format(Math.round(diffMs / 1_000), "second");
  }

  if (absMs < 3_600_000) {
    return formatter.format(Math.round(diffMs / 60_000), "minute");
  }

  if (absMs < 86_400_000) {
    return formatter.format(Math.round(diffMs / 3_600_000), "hour");
  }

  return formatter.format(Math.round(diffMs / 86_400_000), "day");
}

export function riskTone(value: number) {
  if (value > 70) {
    return "bg-rose-500";
  }

  if (value >= 30) {
    return "bg-amber-400";
  }

  return "bg-emerald-400";
}

export function occupancyTone(value: number) {
  if (value > 0.8) {
    return "bg-rose-500";
  }

  if (value >= 0.5) {
    return "bg-amber-400";
  }

  return "bg-emerald-400";
}
