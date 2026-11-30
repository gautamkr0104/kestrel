"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Plus, Trash2 } from "lucide-react";
import { api } from "@/lib/api";
import { formatRelativeTime } from "@/lib/utils";
import { Button, Card, Input, PageHeader } from "@/components/ui";

export default function SettingsPage() {
  const qc = useQueryClient();
  const [keyName, setKeyName] = useState("");
  const [createdRawKey, setCreatedRawKey] = useState<string | null>(null);

  const { data: user } = useQuery({
    queryKey: ["me"],
    queryFn: api.auth.me,
  });

  const { data: keysData } = useQuery({
    queryKey: ["api-keys"],
    queryFn: api.apiKeys.list,
  });

  const { data: auditData } = useQuery({
    queryKey: ["audit-logs"],
    queryFn: api.auditLogs.list,
  });

  const createMut = useMutation({
    mutationFn: api.apiKeys.create,
    onSuccess: (res) => {
      setCreatedRawKey(res.raw_key);
      setKeyName("");
      qc.invalidateQueries({ queryKey: ["api-keys"] });
    },
  });

  const revokeMut = useMutation({
    mutationFn: api.apiKeys.revoke,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["api-keys"] }),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Settings & API Keys"
        description="Manage programmatic API keys, operator identity, and security audit logs."
      />

      <Card className="p-5">
        <h2 className="text-sm font-medium text-zinc-100">Operator Profile</h2>
        <div className="mt-3 grid gap-4 sm:grid-cols-3 text-xs">
          <div>
            <p className="text-zinc-500">Name</p>
            <p className="mt-1 font-medium text-zinc-200">{user?.name || "—"}</p>
          </div>
          <div>
            <p className="text-zinc-500">Email</p>
            <p className="mt-1 font-mono text-zinc-200">{user?.email || "—"}</p>
          </div>
          <div>
            <p className="text-zinc-500">Role</p>
            <p className="mt-1 font-mono uppercase text-blue-400">
              {user?.role || "—"}
            </p>
          </div>
        </div>
      </Card>

      <Card className="p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="flex items-center gap-2 text-sm font-medium text-zinc-100">
              <KeyRound className="h-4 w-4 text-blue-400" /> API Keys
            </h2>
            <p className="text-xs text-zinc-500">
              Authenticate CLI tools and services using the X-API-Key header.
            </p>
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (keyName.trim()) createMut.mutate({ name: keyName.trim() });
            }}
            className="flex items-center gap-2"
          >
            <Input
              placeholder="ci-pipeline-key"
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              className="w-48"
              required
            />
            <Button type="submit" size="sm" disabled={createMut.isPending}>
              <Plus className="h-3.5 w-3.5" /> Create Key
            </Button>
          </form>
        </div>

        {createdRawKey && (
          <div className="rounded-md border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs">
            <p className="font-medium text-emerald-400">
              Copy your new API key now — it will not be shown again:
            </p>
            <p className="mt-1 select-all font-mono text-zinc-100">
              {createdRawKey}
            </p>
          </div>
        )}

        <div className="divide-y divide-zinc-800/60">
          {keysData?.items.map((k) => (
            <div
              key={k.id}
              className="flex items-center justify-between py-2.5 text-xs"
            >
              <div>
                <p className="font-medium text-zinc-200">{k.name}</p>
                <p className="font-mono text-[11px] text-zinc-500">
                  {k.key_prefix}•••••••• • Created {formatRelativeTime(k.created_at)}
                </p>
              </div>
              {k.revoked_at ? (
                <span className="font-mono text-zinc-500">Revoked</span>
              ) : (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => revokeMut.mutate(k.id)}
                >
                  <Trash2 className="h-3.5 w-3.5 text-rose-400" />
                </Button>
              )}
            </div>
          ))}
          {(!keysData || keysData.items.length === 0) && (
            <p className="py-4 text-xs text-zinc-500">No API keys created yet.</p>
          )}
        </div>
      </Card>

      <Card className="p-5">
        <h2 className="mb-3 text-sm font-medium text-zinc-100">
          Recent Security Audit Logs
        </h2>
        <div className="space-y-2 text-xs">
          {auditData?.items.slice(0, 15).map((l) => (
            <div
              key={l.id}
              className="flex items-center justify-between border-b border-zinc-800/40 pb-2"
            >
              <div>
                <span className="font-mono text-blue-400">{l.action}</span>
                <span className="ml-2 text-zinc-400">
                  {l.resource_type} ({l.resource_id.slice(0, 8)})
                </span>
              </div>
              <span className="font-mono text-zinc-500">
                {l.ip_address} • {formatRelativeTime(l.created_at)}
              </span>
            </div>
          ))}
          {(!auditData || auditData.items.length === 0) && (
            <p className="text-zinc-500">No audit events recorded yet.</p>
          )}
        </div>
      </Card>
    </div>
  );
}
