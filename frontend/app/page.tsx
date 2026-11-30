"use client";

import React from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { ArrowRight } from "lucide-react";
import { api } from "@/lib/api";
import { formatDuration, formatRelativeTime } from "@/lib/utils";
import { Card, PageHeader, StatusBadge } from "@/components/ui";

export default function OverviewPage() {
  const { data: stats, isLoading } = useQuery({
    queryKey: ["overview"],
    queryFn: api.overview,
  });

  const { data: recentJobs } = useQuery({
    queryKey: ["jobs", "recent"],
    queryFn: () => api.jobs.list({ limit: 8, offset: 0 }),
  });

  const metrics = [
    { label: "Total Jobs", value: stats?.total_jobs ?? 0 },
    { label: "Successful", value: stats?.completed_jobs ?? 0, tone: "text-emerald-400" },
    { label: "Failed / DLQ", value: (stats?.failed_jobs ?? 0) + (stats?.dead_letter_jobs ?? 0), tone: "text-rose-400" },
    { label: "Running", value: stats?.running_jobs ?? 0, tone: "text-blue-400" },
    { label: "Active Workers", value: stats?.active_workers ?? 0 },
    { label: "Queue Depth", value: stats?.queue_depth ?? 0 },
    { label: "Success Rate", value: `${(stats?.success_rate ?? 0).toFixed(1)}%` },
    { label: "Avg Duration", value: formatDuration(Math.round(stats?.avg_duration_ms ?? 0)) },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Platform Overview"
        description="Real-time cluster throughput, worker capacity, and job execution health."
        actions={
          <Link
            href="/jobs"
            className="inline-flex items-center gap-1.5 rounded-md border border-zinc-700/80 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-800"
          >
            Explore Jobs <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        }
      />

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {metrics.map((m) => (
          <Card key={m.label} className="p-4">
            <p className="text-xs font-medium text-zinc-400">{m.label}</p>
            <p className={`mt-1.5 font-mono text-2xl font-semibold ${m.tone ?? "text-zinc-100"}`}>
              {isLoading ? "—" : m.value}
            </p>
          </Card>
        ))}
      </div>

      <Card className="p-5">
        <div className="mb-4 flex items-center justify-between">
          <div>
            <h2 className="text-sm font-medium text-zinc-100">
              Execution Trends (24h)
            </h2>
            <p className="text-xs text-zinc-500">
              Hourly completed vs failed jobs across all queues
            </p>
          </div>
        </div>
        <div className="h-64 w-full">
          {stats?.trends && stats.trends.length > 0 ? (
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={stats.trends}>
                <CartesianGrid strokeDasharray="3 3" stroke="#27272a" />
                <XAxis dataKey="bucket" stroke="#71717a" fontSize={11} />
                <YAxis stroke="#71717a" fontSize={11} />
                <Tooltip
                  contentStyle={{
                    backgroundColor: "#111114",
                    borderColor: "#27272a",
                    fontSize: "12px",
                  }}
                />
                <Area
                  type="monotone"
                  dataKey="completed"
                  stroke="#10b981"
                  fill="#10b981"
                  fillOpacity={0.15}
                  name="Completed"
                />
                <Area
                  type="monotone"
                  dataKey="failed"
                  stroke="#f43f5e"
                  fill="#f43f5e"
                  fillOpacity={0.15}
                  name="Failed"
                />
              </AreaChart>
            </ResponsiveContainer>
          ) : (
            <div className="flex h-full items-center justify-center text-xs text-zinc-500">
              No execution history in the last 24 hours yet. Submit a job to see live trends.
            </div>
          )}
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="border-b border-zinc-800/80 px-5 py-3.5">
          <h2 className="text-sm font-medium text-zinc-100">Recent Jobs</h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-zinc-800/80 bg-zinc-950/60 text-zinc-400">
              <tr>
                <th className="px-4 py-2.5 font-medium">Job ID</th>
                <th className="px-4 py-2.5 font-medium">Type</th>
                <th className="px-4 py-2.5 font-medium">Queue</th>
                <th className="px-4 py-2.5 font-medium">Status</th>
                <th className="px-4 py-2.5 font-medium">Attempt</th>
                <th className="px-4 py-2.5 font-medium">Duration</th>
                <th className="px-4 py-2.5 font-medium">Created</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-800/60">
              {recentJobs?.items.map((job) => (
                <tr key={job.id} className="hover:bg-zinc-900/40">
                  <td className="px-4 py-2.5 font-mono">
                    <Link href={`/jobs/${job.id}`} className="text-blue-400 hover:underline">
                      {job.id.slice(0, 8)}
                    </Link>
                  </td>
                  <td className="px-4 py-2.5 font-mono text-zinc-200">{job.type}</td>
                  <td className="px-4 py-2.5 text-zinc-400">{job.queue_name}</td>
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
                </tr>
              ))}
              {(!recentJobs || recentJobs.items.length === 0) && (
                <tr>
                  <td colSpan={7} className="px-4 py-8 text-center text-zinc-500">
                    No jobs submitted yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
