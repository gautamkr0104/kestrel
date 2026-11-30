"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { GitBranch, Plus, RotateCcw, Trash2 } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import type { WorkflowStep } from "@/lib/types";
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

const defaultSteps: WorkflowStep[] = [
  {
    step_key: "extract",
    name: "Extract Data",
    job_type: "etl.transform",
    queue_name: "default",
    payload: { source: "warehouse" },
    depends_on: [],
    max_retries: 2,
    timeout_sec: 120,
  },
  {
    step_key: "validate",
    name: "Compute Checksum",
    job_type: "compute.hash",
    queue_name: "default",
    payload: { stage: "validate" },
    depends_on: ["extract"],
    max_retries: 2,
    timeout_sec: 120,
  },
  {
    step_key: "notify",
    name: "Send Completion Alert",
    job_type: "notification.send",
    queue_name: "critical",
    payload: { recipient: "ops@kestrel.dev", subject: "ETL Pipeline Done" },
    depends_on: ["validate"],
    max_retries: 3,
    timeout_sec: 60,
  },
];

export default function WorkflowsPage() {
  const qc = useQueryClient();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [showBuilder, setShowBuilder] = useState(false);
  const [name, setName] = useState("nightly-etl-pipeline");
  const [description, setDescription] = useState("Multi-step DAG pipeline");
  const [steps, setSteps] = useState<WorkflowStep[]>(defaultSteps);
  const [formError, setFormError] = useState<string | null>(null);

  const { data: listData } = useQuery({
    queryKey: ["workflows"],
    queryFn: () => api.workflows.list(25, 0),
  });

  const activeId = selectedId || listData?.items[0]?.id || null;

  const { data: selectedWorkflow } = useQuery({
    queryKey: ["workflow", activeId],
    queryFn: () => api.workflows.get(activeId!),
    enabled: !!activeId,
  });

  const createMut = useMutation({
    mutationFn: api.workflows.create,
    onSuccess: (wf) => {
      setShowBuilder(false);
      setSelectedId(wf.id);
      setFormError(null);
      qc.invalidateQueries({ queryKey: ["workflows"] });
    },
    onError: (err) => {
      setFormError(err instanceof ApiError ? err.message : "Failed to create workflow");
    },
  });

  const retryMut = useMutation({
    mutationFn: api.workflows.retry,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["workflows"] });
      qc.invalidateQueries({ queryKey: ["workflow", activeId] });
    },
  });

  const addStep = () => {
    const idx = steps.length + 1;
    setSteps([
      ...steps,
      {
        step_key: `step_${idx}`,
        name: `Step ${idx}`,
        job_type: "compute.hash",
        queue_name: "default",
        payload: {},
        depends_on: steps.length > 0 ? [steps[steps.length - 1].step_key] : [],
        max_retries: 2,
        timeout_sec: 120,
      },
    ]);
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title="Workflow Builder & DAGs"
        description="Define multi-step directed acyclic graphs and monitor dependency execution."
        actions={
          <Button onClick={() => setShowBuilder((v) => !v)}>
            <Plus className="h-4 w-4" /> New Workflow
          </Button>
        }
      />

      {showBuilder && (
        <Card className="p-5 space-y-4">
          <h2 className="text-sm font-medium text-zinc-100">Create DAG Workflow</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Workflow Name</label>
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Description</label>
              <Input value={description} onChange={(e) => setDescription(e.target.value)} />
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-zinc-400">Steps ({steps.length})</span>
              <Button size="sm" variant="secondary" type="button" onClick={addStep}>
                <Plus className="h-3 w-3" /> Add Step
              </Button>
            </div>
            {steps.map((s, i) => (
              <div
                key={i}
                className="grid gap-2 rounded-md border border-zinc-800 bg-zinc-950 p-3 sm:grid-cols-5 items-center"
              >
                <Input
                  placeholder="step_key"
                  value={s.step_key}
                  onChange={(e) => {
                    const copy = [...steps];
                    copy[i] = { ...s, step_key: e.target.value };
                    setSteps(copy);
                  }}
                />
                <Input
                  placeholder="Step Name"
                  value={s.name}
                  onChange={(e) => {
                    const copy = [...steps];
                    copy[i] = { ...s, name: e.target.value };
                    setSteps(copy);
                  }}
                />
                <Input
                  placeholder="job_type"
                  value={s.job_type}
                  onChange={(e) => {
                    const copy = [...steps];
                    copy[i] = { ...s, job_type: e.target.value };
                    setSteps(copy);
                  }}
                />
                <Input
                  placeholder="depends_on (csv)"
                  value={s.depends_on.join(",")}
                  onChange={(e) => {
                    const copy = [...steps];
                    copy[i] = {
                      ...s,
                      depends_on: e.target.value
                        .split(",")
                        .map((x) => x.trim())
                        .filter(Boolean),
                    };
                    setSteps(copy);
                  }}
                />
                <div className="flex items-center gap-2">
                  <Select
                    className="flex-1"
                    value={s.queue_name}
                    onChange={(e) => {
                      const copy = [...steps];
                      copy[i] = { ...s, queue_name: e.target.value };
                      setSteps(copy);
                    }}
                  >
                    <option value="critical">critical</option>
                    <option value="default">default</option>
                    <option value="low">low</option>
                  </Select>
                  <Button
                    size="sm"
                    variant="ghost"
                    type="button"
                    onClick={() => setSteps(steps.filter((_, idx) => idx !== i))}
                  >
                    <Trash2 className="h-3.5 w-3.5 text-rose-400" />
                  </Button>
                </div>
              </div>
            ))}
          </div>

          {formError && <p className="text-xs text-rose-400">{formError}</p>}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setShowBuilder(false)}>
              Cancel
            </Button>
            <Button
              disabled={createMut.isPending}
              onClick={() => createMut.mutate({ name, description, steps })}
            >
              {createMut.isPending ? "Launching..." : "Launch Workflow"}
            </Button>
          </div>
        </Card>
      )}

      <div className="grid gap-5 lg:grid-cols-3">
        <Card className="p-4 lg:col-span-1">
          <h2 className="mb-3 text-sm font-medium text-zinc-100">Workflows</h2>
          <div className="space-y-2">
            {listData?.items.map((wf) => (
              <button
                key={wf.id}
                onClick={() => setSelectedId(wf.id)}
                className={`w-full rounded-md border p-3 text-left transition-colors ${
                  activeId === wf.id
                    ? "border-blue-500/50 bg-blue-500/5"
                    : "border-zinc-800/80 bg-zinc-950/60 hover:bg-zinc-900"
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-xs font-medium text-zinc-100">
                    {wf.name}
                  </span>
                  <StatusBadge status={wf.status} />
                </div>
                <p className="mt-1 text-[11px] text-zinc-500">
                  {formatRelativeTime(wf.created_at)}
                </p>
              </button>
            ))}
            {(!listData || listData.items.length === 0) && (
              <p className="py-6 text-center text-xs text-zinc-500">
                No workflows created yet.
              </p>
            )}
          </div>
        </Card>

        <Card className="p-5 lg:col-span-2">
          {!selectedWorkflow ? (
            <EmptyState
              title="Select a workflow"
              description="Choose a workflow on the left or create a new DAG to inspect step dependencies."
            />
          ) : (
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h2 className="flex items-center gap-2 text-base font-semibold text-zinc-100">
                    <GitBranch className="h-4 w-4 text-blue-400" />
                    {selectedWorkflow.name}
                  </h2>
                  <p className="text-xs text-zinc-400">{selectedWorkflow.description}</p>
                </div>
                <div className="flex items-center gap-2">
                  <StatusBadge status={selectedWorkflow.status} />
                  {selectedWorkflow.status === "failed" && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => retryMut.mutate(selectedWorkflow.id)}
                    >
                      <RotateCcw className="h-3.5 w-3.5" /> Retry Failed Steps
                    </Button>
                  )}
                </div>
              </div>

              <div className="space-y-2.5">
                {selectedWorkflow.steps?.map((step) => (
                  <div
                    key={step.step_key}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-zinc-800 bg-zinc-950 p-3.5"
                  >
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-xs font-semibold text-zinc-100">
                          {step.step_key}
                        </span>
                        <span className="text-xs text-zinc-400">— {step.name}</span>
                      </div>
                      <p className="mt-1 font-mono text-[11px] text-zinc-500">
                        type: {step.job_type} • queue: {step.queue_name}
                        {step.depends_on.length > 0 &&
                          ` • depends_on: [${step.depends_on.join(", ")}]`}
                      </p>
                      {step.error && (
                        <p className="mt-1 font-mono text-xs text-rose-400">{step.error}</p>
                      )}
                    </div>
                    <div className="flex items-center gap-2">
                      {step.job_id && (
                        <Link
                          href={`/jobs/${step.job_id}`}
                          className="font-mono text-[11px] text-blue-400 hover:underline"
                        >
                          Job {step.job_id.slice(0, 8)}
                        </Link>
                      )}
                      <StatusBadge status={step.status || "pending"} />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}
