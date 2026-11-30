"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { formatRelativeTime } from "@/lib/utils";
import {
  Button,
  Card,
  EmptyState,
  Input,
  PageHeader,
  Select,
  StatusBadge,
} from "@/components/ui";

export default function SchedulerPage() {
  const qc = useQueryClient();
  const [showCreate, setShowCreate] = useState(false);
  const [name, setName] = useState("hourly-metrics-rollup");
  const [cronExpr, setCronExpr] = useState("0 * * * *");
  const [timezone, setTimezone] = useState("UTC");
  const [jobType, setJobType] = useState("report.generate");
  const [queueName, setQueueName] = useState("default");
  const [error, setError] = useState<string | null>(null);

  const { data } = useQuery({
    queryKey: ["schedules"],
    queryFn: api.schedules.list,
  });

  const createMut = useMutation({
    mutationFn: api.schedules.create,
    onSuccess: () => {
      setShowCreate(false);
      setError(null);
      qc.invalidateQueries({ queryKey: ["schedules"] });
    },
    onError: (err) => {
      setError(err instanceof ApiError ? err.message : "Failed to create schedule");
    },
  });

  const toggleMut = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.schedules.toggle(id, enabled),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["schedules"] }),
  });

  const deleteMut = useMutation({
    mutationFn: api.schedules.delete,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["schedules"] }),
  });

  const schedules = data?.items ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Scheduler & Cron"
        description="Timezone-aware recurring schedules with distributed deduplication."
        actions={
          <Button onClick={() => setShowCreate((v) => !v)}>
            <Plus className="h-4 w-4" /> New Schedule
          </Button>
        }
      />

      {showCreate && (
        <Card className="p-5">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              createMut.mutate({
                name,
                description: "Recurring scheduled job",
                cron_expr: cronExpr,
                timezone,
                job_type: jobType,
                queue_name: queueName,
                payload: { scheduled: true },
                priority: 10,
                max_retries: 3,
              });
            }}
            className="grid gap-4 sm:grid-cols-3"
          >
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Name</label>
              <Input value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Cron Expression</label>
              <Input
                value={cronExpr}
                onChange={(e) => setCronExpr(e.target.value)}
                placeholder="*/5 * * * *"
                required
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Timezone (IANA)</label>
              <Input
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
                placeholder="UTC"
                required
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Job Type</label>
              <Input
                value={jobType}
                onChange={(e) => setJobType(e.target.value)}
                required
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Queue</label>
              <Select
                className="w-full"
                value={queueName}
                onChange={(e) => setQueueName(e.target.value)}
              >
                <option value="critical">critical</option>
                <option value="default">default</option>
                <option value="low">low</option>
              </Select>
            </div>
            <div className="flex items-end gap-2">
              <Button type="submit" disabled={createMut.isPending}>
                Create Schedule
              </Button>
              <Button
                type="button"
                variant="secondary"
                onClick={() => setShowCreate(false)}
              >
                Cancel
              </Button>
            </div>
            {error && <p className="sm:col-span-3 text-xs text-rose-400">{error}</p>}
          </form>
        </Card>
      )}

      {schedules.length === 0 ? (
        <EmptyState
          title="No recurring schedules"
          description="Create a timezone-aware cron schedule to trigger jobs automatically."
        />
      ) : (
        <Card className="overflow-hidden">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-zinc-800/80 bg-zinc-950/60 text-zinc-400">
              <tr>
                <th className="px-4 py-2.5 font-medium">Name</th>
                <th className="px-4 py-2.5 font-medium">Cron</th>
                <th className="px-4 py-2.5 font-medium">Timezone</th>
                <th className="px-4 py-2.5 font-medium">Job Type</th>
                <th className="px-4 py-2.5 font-medium">Status</th>
                <th className="px-4 py-2.5 font-medium">Next Run</th>
                <th className="px-4 py-2.5 font-medium">Last Job</th>
                <th className="px-4 py-2.5 font-medium text-right">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-800/60">
              {schedules.map((s) => (
                <tr key={s.id} className="hover:bg-zinc-900/40">
                  <td className="px-4 py-3 font-medium text-zinc-100">{s.name}</td>
                  <td className="px-4 py-3 font-mono text-blue-400">{s.cron_expr}</td>
                  <td className="px-4 py-3 text-zinc-400">{s.timezone}</td>
                  <td className="px-4 py-3 font-mono text-zinc-300">{s.job_type}</td>
                  <td className="px-4 py-3">
                    <StatusBadge status={s.enabled ? "active" : "cancelled"} />
                  </td>
                  <td className="px-4 py-3 text-zinc-300">
                    {formatRelativeTime(s.next_run_at)}
                  </td>
                  <td className="px-4 py-3 font-mono">
                    {s.last_job_id ? (
                      <Link
                        href={`/jobs/${s.last_job_id}`}
                        className="text-blue-400 hover:underline"
                      >
                        {s.last_job_id.slice(0, 8)}
                      </Link>
                    ) : (
                      "—"
                    )}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <div className="inline-flex items-center gap-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() =>
                          toggleMut.mutate({ id: s.id, enabled: !s.enabled })
                        }
                      >
                        {s.enabled ? "Disable" : "Enable"}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => deleteMut.mutate(s.id)}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-rose-400" />
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
    </div>
  );
}
