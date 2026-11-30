"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, RotateCcw, Search, XCircle } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { formatDuration, formatRelativeTime } from "@/lib/utils";
import {
  Button,
  Card,
  EmptyState,
  Input,
  PageHeader,
  Select,
  StatusBadge,
} from "@/components/ui";

export default function JobsPage() {
  const qc = useQueryClient();
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("");
  const [queue, setQueue] = useState("");
  const [sortBy, setSortBy] = useState("created_at");
  const [offset, setOffset] = useState(0);
  const limit = 20;

  const [showCreate, setShowCreate] = useState(false);
  const [jobType, setJobType] = useState("etl.transform");
  const [jobQueue, setJobQueue] = useState("default");
  const [priority, setPriority] = useState(10);
  const [maxRetries, setMaxRetries] = useState(3);
  const [payloadText, setPayloadText] = useState('{"source":"orders","records":[{"id":1}]}');
  const [formError, setFormError] = useState<string | null>(null);

  const { data, isLoading } = useQuery({
    queryKey: ["jobs", { search, status, queue, sortBy, offset }],
    queryFn: () =>
      api.jobs.list({ search, status, queue, sort_by: sortBy, limit, offset }),
  });

  const submitMut = useMutation({
    mutationFn: api.jobs.submit,
    onSuccess: () => {
      setShowCreate(false);
      setFormError(null);
      qc.invalidateQueries({ queryKey: ["jobs"] });
      qc.invalidateQueries({ queryKey: ["overview"] });
    },
    onError: (err) => {
      setFormError(err instanceof ApiError ? err.message : "Failed to submit job");
    },
  });

  const replayMut = useMutation({
    mutationFn: api.jobs.replay,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["jobs"] }),
  });

  const cancelMut = useMutation({
    mutationFn: api.jobs.cancel,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["jobs"] }),
  });

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    try {
      const parsed = JSON.parse(payloadText || "{}");
      submitMut.mutate({
        type: jobType,
        queue_name: jobQueue,
        priority,
        max_retries: maxRetries,
        payload: parsed,
      });
    } catch {
      setFormError("Payload must be valid JSON");
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Jobs Explorer"
        description="Search, filter, inspect, cancel, and replay background jobs."
        actions={
          <Button onClick={() => setShowCreate((v) => !v)}>
            <Plus className="h-4 w-4" /> Submit Job
          </Button>
        }
      />

      {showCreate && (
        <Card className="p-5">
          <h2 className="mb-3 text-sm font-medium text-zinc-100">Submit New Job</h2>
          <form onSubmit={handleCreate} className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Job Type</label>
              <Input value={jobType} onChange={(e) => setJobType(e.target.value)} required />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Queue</label>
              <Select
                className="w-full"
                value={jobQueue}
                onChange={(e) => setJobQueue(e.target.value)}
              >
                <option value="critical">critical</option>
                <option value="default">default</option>
                <option value="low">low</option>
              </Select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Priority (0-100)</label>
              <Input
                type="number"
                min={0}
                max={100}
                value={priority}
                onChange={(e) => setPriority(Number(e.target.value))}
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Max Retries</label>
              <Input
                type="number"
                min={0}
                max={25}
                value={maxRetries}
                onChange={(e) => setMaxRetries(Number(e.target.value))}
              />
            </div>
            <div className="sm:col-span-2">
              <label className="mb-1 block text-xs text-zinc-400">JSON Payload</label>
              <textarea
                rows={3}
                className="w-full rounded-md border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-xs text-zinc-100 focus:border-blue-500 focus:outline-none"
                value={payloadText}
                onChange={(e) => setPayloadText(e.target.value)}
              />
            </div>
            {formError && (
              <p className="sm:col-span-2 text-xs text-rose-400">{formError}</p>
            )}
            <div className="sm:col-span-2 flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => setShowCreate(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={submitMut.isPending}>
                {submitMut.isPending ? "Submitting..." : "Enqueue Job"}
              </Button>
            </div>
          </form>
        </Card>
      )}

      <Card className="p-4">
        <div className="flex flex-wrap items-center gap-3">
          <div className="relative flex-1 min-w-[200px]">
            <Search className="absolute left-2.5 top-2.5 h-3.5 w-3.5 text-zinc-500" />
            <Input
              className="pl-8"
              placeholder="Search by job ID, type, or error..."
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setOffset(0);
              }}
            />
          </div>
          <Select
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">All statuses</option>
            <option value="pending">pending</option>
            <option value="running">running</option>
            <option value="completed">completed</option>
            <option value="retrying">retrying</option>
            <option value="dead_letter">dead_letter</option>
            <option value="cancelled">cancelled</option>
          </Select>
          <Select
            value={queue}
            onChange={(e) => {
              setQueue(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">All queues</option>
            <option value="critical">critical</option>
            <option value="default">default</option>
            <option value="low">low</option>
          </Select>
          <Select value={sortBy} onChange={(e) => setSortBy(e.target.value)}>
            <option value="created_at">Newest first</option>
            <option value="priority">Priority</option>
            <option value="duration_ms">Duration</option>
          </Select>
        </div>
      </Card>

      {isLoading ? (
        <Card className="p-8 text-center text-xs text-zinc-500">Loading jobs...</Card>
      ) : !data || data.items.length === 0 ? (
        <EmptyState
          title="No matching jobs"
          description="Adjust your filters or submit a new background job."
        />
      ) : (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-zinc-800/80 bg-zinc-950/60 text-zinc-400">
                <tr>
                  <th className="px-4 py-2.5 font-medium">ID</th>
                  <th className="px-4 py-2.5 font-medium">Type</th>
                  <th className="px-4 py-2.5 font-medium">Queue</th>
                  <th className="px-4 py-2.5 font-medium">Priority</th>
                  <th className="px-4 py-2.5 font-medium">Status</th>
                  <th className="px-4 py-2.5 font-medium">Attempt</th>
                  <th className="px-4 py-2.5 font-medium">Duration</th>
                  <th className="px-4 py-2.5 font-medium">Created</th>
                  <th className="px-4 py-2.5 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-800/60">
                {data.items.map((job) => {
                  const canCancel = job.status === "pending" || job.status === "retrying";
                  const canReplay =
                    job.status === "failed" ||
                    job.status === "dead_letter" ||
                    job.status === "cancelled";
                  return (
                    <tr key={job.id} className="hover:bg-zinc-900/40">
                      <td className="px-4 py-2.5 font-mono">
                        <Link href={`/jobs/${job.id}`} className="text-blue-400 hover:underline">
                          {job.id.slice(0, 8)}
                        </Link>
                      </td>
                      <td className="px-4 py-2.5 font-mono text-zinc-200">{job.type}</td>
                      <td className="px-4 py-2.5 text-zinc-400">{job.queue_name}</td>
                      <td className="px-4 py-2.5 font-mono text-zinc-300">{job.priority}</td>
                      <td className="px-4 py-2.5">
                        <StatusBadge status={job.status} />
                      </td>
                      <td className="px-4 py-2.5 font-mono text-zinc-400">
                        {job.attempt}/{job.max_retries + 1}
                      </td>
                      <td className="px-4 py-2.5 font-mono text-zinc-400">
                        {formatDuration(job.duration_ms)}
                      </td>
                      <td className="px-4 py-2.5 text-zinc-500">
                        {formatRelativeTime(job.created_at)}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <div className="inline-flex items-center gap-1">
                          {canReplay && (
                            <Button
                              size="sm"
                              variant="secondary"
                              onClick={() => replayMut.mutate(job.id)}
                              title="Replay job"
                            >
                              <RotateCcw className="h-3 w-3" /> Replay
                            </Button>
                          )}
                          {canCancel && (
                            <Button
                              size="sm"
                              variant="danger"
                              onClick={() => cancelMut.mutate(job.id)}
                              title="Cancel job"
                            >
                              <XCircle className="h-3 w-3" /> Cancel
                            </Button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div className="flex items-center justify-between border-t border-zinc-800/80 px-4 py-3 text-xs text-zinc-400">
            <span>
              Showing {offset + 1}–{Math.min(offset + limit, data.total)} of {data.total}
            </span>
            <div className="flex gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={offset === 0}
                onClick={() => setOffset((o) => Math.max(0, o - limit))}
              >
                Previous
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={offset + limit >= data.total}
                onClick={() => setOffset((o) => o + limit)}
              >
                Next
              </Button>
            </div>
          </div>
        </Card>
      )}
    </div>
  );
}
