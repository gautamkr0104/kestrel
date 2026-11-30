"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { Cpu } from "lucide-react";
import { api } from "@/lib/api";
import { formatRelativeTime } from "@/lib/utils";
import { Card, EmptyState, PageHeader, StatusBadge } from "@/components/ui";

export default function WorkersPage() {
  const { data, isLoading } = useQuery({
    queryKey: ["workers"],
    queryFn: api.workers.list,
  });

  const workers = data?.items ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Worker Monitoring"
        description="Live distributed worker nodes, heartbeats, queue subscriptions, and slot utilization."
      />

      {isLoading ? (
        <Card className="p-8 text-center text-xs text-zinc-500">
          Loading worker fleet...
        </Card>
      ) : workers.length === 0 ? (
        <EmptyState
          title="No workers registered"
          description="Start one or more Kestrel worker processes to begin claiming and executing jobs."
        />
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {workers.map((w) => {
            const pct =
              w.concurrency > 0
                ? Math.min(100, Math.round((w.active_jobs / w.concurrency) * 100))
                : 0;
            return (
              <Card key={w.id} className="p-5 space-y-3">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-2.5">
                    <span className="flex h-8 w-8 items-center justify-center rounded-md bg-zinc-900 border border-zinc-800 text-blue-400">
                      <Cpu className="h-4 w-4" />
                    </span>
                    <div>
                      <p className="font-mono text-xs font-semibold text-zinc-100">
                        {w.id}
                      </p>
                      <p className="text-[11px] text-zinc-500">
                        Host: {w.hostname} • v{w.version}
                      </p>
                    </div>
                  </div>
                  <StatusBadge status={w.status} />
                </div>

                <div className="space-y-1">
                  <div className="flex justify-between text-xs text-zinc-400">
                    <span>Concurrency Utilization</span>
                    <span className="font-mono text-zinc-200">
                      {w.active_jobs} / {w.concurrency} ({pct}%)
                    </span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-zinc-800">
                    <div
                      className="h-full bg-blue-500 transition-all"
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-[11px] text-zinc-400">
                  <div className="flex flex-wrap gap-1.5">
                    {w.queues.map((q) => (
                      <span
                        key={q}
                        className="rounded border border-zinc-800 bg-zinc-950 px-2 py-0.5 font-mono text-zinc-300"
                      >
                        {q}
                      </span>
                    ))}
                  </div>
                  <span>Heartbeat {formatRelativeTime(w.last_heartbeat_at)}</span>
                </div>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
