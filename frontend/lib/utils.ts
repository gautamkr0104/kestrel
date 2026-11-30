import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatDuration(ms?: number | null): string {
  if (ms === undefined || ms === null) return "—";
  if (ms < 1000) return `${ms}ms`;
  const sec = ms / 1000;
  if (sec < 60) return `${sec.toFixed(2)}s`;
  const min = Math.floor(sec / 60);
  const rem = Math.round(sec % 60);
  return `${min}m ${rem}s`;
}

export function formatRelativeTime(iso?: string | null): string {
  if (!iso) return "—";
  const diffSec = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
  if (diffSec < 0) {
    const ahead = Math.abs(diffSec);
    if (ahead < 60) return `in ${ahead}s`;
    if (ahead < 3600) return `in ${Math.floor(ahead / 60)}m`;
    return `in ${Math.floor(ahead / 3600)}h`;
  }
  if (diffSec < 5) return "just now";
  if (diffSec < 60) return `${diffSec}s ago`;
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}m ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}h ago`;
  return new Date(iso).toLocaleDateString();
}

export function statusColor(status: string): string {
  switch (status) {
    case "completed":
    case "active":
      return "bg-emerald-500/10 text-emerald-400 border-emerald-500/20";
    case "running":
    case "queued":
      return "bg-blue-500/10 text-blue-400 border-blue-500/20";
    case "pending":
      return "bg-zinc-500/10 text-zinc-300 border-zinc-500/20";
    case "retrying":
    case "draining":
      return "bg-amber-500/10 text-amber-400 border-amber-500/20";
    case "failed":
    case "dead_letter":
    case "offline":
      return "bg-rose-500/10 text-rose-400 border-rose-500/20";
    case "cancelled":
    case "skipped":
      return "bg-zinc-700/20 text-zinc-400 border-zinc-700/40";
    default:
      return "bg-zinc-800 text-zinc-300 border-zinc-700";
  }
}
