"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pause, Play, Plus } from "lucide-react";
import { api } from "@/lib/api";
import { Button, Card, Input, PageHeader, StatusBadge } from "@/components/ui";

export default function QueuesPage() {
  const qc = useQueryClient();
  const [showNew, setShowNew] = useState(false);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [weight, setWeight] = useState(25);
  const [maxConc, setMaxConc] = useState(50);

  const { data } = useQuery({
    queryKey: ["queues"],
    queryFn: api.queues.list,
  });

  const pauseMut = useMutation({
    mutationFn: api.queues.pause,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["queues"] }),
  });

  const resumeMut = useMutation({
    mutationFn: api.queues.resume,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["queues"] }),
  });

  const upsertMut = useMutation({
    mutationFn: api.queues.upsert,
    onSuccess: () => {
      setShowNew(false);
      setName("");
      setDescription("");
      qc.invalidateQueries({ queryKey: ["queues"] });
    },
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Queue Management"
        description="Monitor queue depth, priority weights, failures, and pause or resume worker claiming."
        actions={
          <Button onClick={() => setShowNew((v) => !v)}>
            <Plus className="h-4 w-4" /> New Queue
          </Button>
        }
      />

      {showNew && (
        <Card className="p-5">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              upsertMut.mutate({
                name,
                description,
                priority_weight: weight,
                max_concurrency: maxConc,
              });
            }}
            className="grid gap-4 sm:grid-cols-4 items-end"
          >
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Queue Name</label>
              <Input
                required
                placeholder="billing"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Description</label>
              <Input
                placeholder="Payment & invoice jobs"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Priority Weight</label>
              <Input
                type="number"
                min={1}
                max={100}
                value={weight}
                onChange={(e) => setWeight(Number(e.target.value))}
              />
            </div>
            <div className="flex gap-2">
              <Button type="submit" disabled={upsertMut.isPending}>
                Save Queue
              </Button>
              <Button
                type="button"
                variant="secondary"
                onClick={() => setShowNew(false)}
              >
                Cancel
              </Button>
            </div>
          </form>
        </Card>
      )}

      <Card className="overflow-hidden">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-zinc-800/80 bg-zinc-950/60 text-zinc-400">
            <tr>
              <th className="px-4 py-2.5 font-medium">Queue</th>
              <th className="px-4 py-2.5 font-medium">Status</th>
              <th className="px-4 py-2.5 font-medium">Priority Weight</th>
              <th className="px-4 py-2.5 font-medium">Depth</th>
              <th className="px-4 py-2.5 font-medium">Running</th>
              <th className="px-4 py-2.5 font-medium">Failed / DLQ</th>
              <th className="px-4 py-2.5 font-medium text-right">Controls</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-zinc-800/60">
            {data?.items.map((q) => (
              <tr key={q.name} className="hover:bg-zinc-900/40">
                <td className="px-4 py-3">
                  <p className="font-mono font-medium text-zinc-100">{q.name}</p>
                  <p className="text-[11px] text-zinc-500">{q.description}</p>
                </td>
                <td className="px-4 py-3">
                  <StatusBadge status={q.paused ? "draining" : "active"} />
                </td>
                <td className="px-4 py-3 font-mono text-zinc-300">{q.priority_weight}</td>
                <td className="px-4 py-3 font-mono text-zinc-100">{q.depth}</td>
                <td className="px-4 py-3 font-mono text-blue-400">{q.running_count}</td>
                <td className="px-4 py-3 font-mono text-rose-400">{q.failed_count}</td>
                <td className="px-4 py-3 text-right">
                  {q.paused ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => resumeMut.mutate(q.name)}
                    >
                      <Play className="h-3 w-3" /> Resume
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={() => pauseMut.mutate(q.name)}
                    >
                      <Pause className="h-3 w-3" /> Pause
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </div>
  );
}
