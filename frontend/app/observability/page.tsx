"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { api } from "@/lib/api";
import { Card, PageHeader, StatusBadge } from "@/components/ui";

export default function ObservabilityPage() {
  const { data: stats } = useQuery({
    queryKey: ["overview"],
    queryFn: api.overview,
  });

  const { data: workersData } = useQuery({
    queryKey: ["workers"],
    queryFn: api.workers.list,
  });

  const workers = workersData?.items ?? [];
  const totalSlots = workers.reduce((acc, w) => acc + w.concurrency, 0);
  const usedSlots = workers.reduce((acc, w) => acc + w.active_jobs, 0);
  const utilization =
    totalSlots > 0 ? Math.round((usedSlots / totalSlots) * 100) : 0;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Observability & Telemetry"
        description="Throughput, latency distributions, failure rates, and cluster health."
      />

      <div className="grid gap-4 sm:grid-cols-3">
        <Card className="p-4">
          <p className="text-xs text-zinc-400">System Health</p>
          <div className="mt-2 flex items-center justify-between">
            <span className="text-lg font-semibold text-zinc-100">Operational</span>
            <StatusBadge status="active" />
          </div>
        </Card>
        <Card className="p-4">
          <p className="text-xs text-zinc-400">Cluster Worker Utilization</p>
          <p className="mt-2 font-mono text-2xl font-semibold text-zinc-100">
            {utilization}%{" "}
            <span className="text-xs font-normal text-zinc-500">
              ({usedSlots}/{totalSlots} slots)
            </span>
          </p>
        </Card>
        <Card className="p-4">
          <p className="text-xs text-zinc-400">Dead-Letter / Retrying</p>
          <p className="mt-2 font-mono text-2xl font-semibold text-amber-400">
            {(stats?.dead_letter_jobs ?? 0) + (stats?.retrying_jobs ?? 0)}
          </p>
        </Card>
      </div>

      <div className="grid gap-5 lg:grid-cols-2">
        <Card className="p-5">
          <h2 className="mb-3 text-sm font-medium text-zinc-100">
            Throughput (Jobs / Hour)
          </h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={stats?.trends ?? []}>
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
                <Bar dataKey="completed" fill="#10b981" name="Completed" />
                <Bar dataKey="failed" fill="#f43f5e" name="Failed" />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>

        <Card className="p-5">
          <h2 className="mb-3 text-sm font-medium text-zinc-100">
            Average Execution Latency (ms)
          </h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={stats?.trends ?? []}>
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
                <Line
                  type="monotone"
                  dataKey="avg_ms"
                  stroke="#3b82f6"
                  strokeWidth={2}
                  dot={false}
                  name="Avg Duration (ms)"
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </Card>
      </div>
    </div>
  );
}
