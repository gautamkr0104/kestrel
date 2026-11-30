"use client";

import React from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, RotateCcw, XCircle } from "lucide-react";
import { api } from "@/lib/api";
import { formatDuration, formatRelativeTime } from "@/lib/utils";
import { Button, Card, PageHeader, StatusBadge } from "@/components/ui";

export default function JobDetailsPage() {
  const { id } = useParams<{ id: string }>();
  const qc = useQueryClient();

  const { data, isLoading } = useQuery({
    queryKey: ["job", id],
    queryFn: () => api.jobs.get(id),
    enabled: !!id,
  });

  const replayMut = useMutation({
    mutationFn: () => api.jobs.replay(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["job", id] }),
  });

  const cancelMut = useMutation({
    mutationFn: () => api.jobs.cancel(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["job", id] }),
  });

  if (isLoading || !data) {
    return (
      <div className="p-8 text-center text-xs text-zinc-500">
        Loading job execution details...
      </div>
    );
  }

  const { job, attempts, events } = data;
  const canCancel = job.status === "pending" || job.status === "retrying";
  const canReplay =
    job.status === "failed" ||
    job.status === "dead_letter" ||
    job.status === "cancelled";

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2 text-xs text-zinc-400">
        <Link href="/jobs" className="inline-flex items-center gap-1 hover:text-zinc-200">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Jobs
        </Link>
      </div>

      <PageHeader
        title={`Job ${job.id.slice(0, 8)} — ${job.type}`}
        description={`Queue: ${job.queue_name} • Priority: ${job.priority} • Worker: ${job.worker_id || "unassigned"}`}
        actions={
          <>
            <StatusBadge status={job.status} />
            {canReplay && (
              <Button size="sm" variant="secondary" onClick={() => replayMut.mutate()}>
                <RotateCcw className="h-3.5 w-3.5" /> Replay
              </Button>
            )}
            {canCancel && (
              <Button size="sm" variant="danger" onClick={() => cancelMut.mutate()}>
                <XCircle className="h-3.5 w-3.5" /> Cancel
              </Button>
            )}
          </>
        }
      />

      {job.last_error && (
        <Card className="border-rose-500/30 bg-rose-500/5 p-4">
          <p className="text-xs font-medium text-rose-400">Latest Error</p>
          <p className="mt-1 font-mono text-xs text-rose-300">{job.last_error}</p>
        </Card>
      )}

      <div className="grid gap-4 md:grid-cols-2">
        <Card className="p-4">
          <h2 className="mb-2 text-xs font-medium uppercase tracking-wider text-zinc-400">
            Payload
          </h2>
          <pre className="overflow-x-auto rounded bg-zinc-950 p-3 font-mono text-xs text-zinc-200">
            {JSON.stringify(job.payload, null, 2)}
          </pre>
        </Card>
        <Card className="p-4">
          <h2 className="mb-2 text-xs font-medium uppercase tracking-wider text-zinc-400">
            Result / Output
          </h2>
          <pre className="overflow-x-auto rounded bg-zinc-950 p-3 font-mono text-xs text-zinc-200">
            {job.result ? JSON.stringify(job.result, null, 2) : "// No output recorded"}
          </pre>
        </Card>
      </div>

      <Card className="p-5">
        <h2 className="mb-4 text-sm font-medium text-zinc-100">
          Execution Attempts & Logs ({attempts.length})
        </h2>
        <div className="space-y-3">
          {attempts.map((att) => (
            <div
              key={att.id}
              className="rounded-md border border-zinc-800 bg-zinc-950 p-3"
            >
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="flex items-center gap-2">
                  <span className="font-mono font-semibold text-zinc-200">
                    Attempt #{att.attempt_num}
                  </span>
                  <StatusBadge status={att.status} />
                  {att.worker_id && (
                    <span className="font-mono text-zinc-500">{att.worker_id}</span>
                  )}
                </div>
                <span className="font-mono text-zinc-400">
                  {formatDuration(att.duration_ms)}
                </span>
              </div>
              {att.error && (
                <p className="mt-2 font-mono text-xs text-rose-400">{att.error}</p>
              )}
              {att.logs && (
                <pre className="mt-2 whitespace-pre-wrap rounded bg-zinc-900/80 p-2.5 font-mono text-[11px] text-zinc-300">
                  {att.logs}
                </pre>
              )}
            </div>
          ))}
          {attempts.length === 0 && (
            <p className="text-xs text-zinc-500">No execution attempts yet.</p>
          )}
        </div>
      </Card>

      <Card className="p-5">
        <h2 className="mb-4 text-sm font-medium text-zinc-100">Event Timeline</h2>
        <div className="space-y-2.5">
          {events.map((ev) => (
            <div
              key={ev.id}
              className="flex items-start justify-between border-l-2 border-zinc-800 pl-3 text-xs"
            >
              <div>
                <span className="font-mono text-blue-400">{ev.event_type}</span>
                <p className="mt-0.5 text-zinc-300">{ev.message}</p>
              </div>
              <span className="shrink-0 font-mono text-zinc-500">
                {formatRelativeTime(ev.created_at)}
              </span>
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
