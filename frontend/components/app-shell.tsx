"use client";

import React, { useEffect } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  CalendarClock,
  Cpu,
  GitBranch,
  Layers,
  LayoutDashboard,
  ListChecks,
  LogOut,
  Settings,
  Zap,
} from "lucide-react";
import { api, getToken, setToken } from "@/lib/api";
import { useKestrelWebSocket } from "@/hooks/use-kestrel-ws";
import { cn } from "@/lib/utils";

const navItems = [
  { href: "/", label: "Overview", icon: LayoutDashboard },
  { href: "/jobs", label: "Jobs Explorer", icon: ListChecks },
  { href: "/workflows", label: "Workflows", icon: GitBranch },
  { href: "/workers", label: "Workers", icon: Cpu },
  { href: "/queues", label: "Queues", icon: Layers },
  { href: "/scheduler", label: "Scheduler", icon: CalendarClock },
  { href: "/observability", label: "Observability", icon: Activity },
  { href: "/settings", label: "Settings", icon: Settings },
];

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const token = getToken();
  const isLoginPage = pathname === "/login";

  const { data: user, isError } = useQuery({
    queryKey: ["me"],
    queryFn: api.auth.me,
    enabled: !isLoginPage && !!token,
    retry: false,
  });

  const { connected } = useKestrelWebSocket(!isLoginPage && !!token);

  useEffect(() => {
    if (!isLoginPage && (!token || isError)) {
      router.replace("/login");
    }
  }, [isLoginPage, token, isError, router]);

  if (isLoginPage) {
    return <>{children}</>;
  }

  return (
    <div className="flex min-h-screen bg-[#09090b] text-zinc-100">
      <aside className="hidden w-60 shrink-0 flex-col border-r border-zinc-800/80 bg-[#0c0c0f] md:flex">
        <div className="flex h-14 items-center justify-between border-b border-zinc-800/80 px-4">
          <Link href="/" className="flex items-center gap-2 font-semibold tracking-tight">
            <span className="flex h-7 w-7 items-center justify-center rounded-md bg-blue-600/20 text-blue-400 border border-blue-500/30">
              <Zap className="h-4 w-4" />
            </span>
            <span>Kestrel</span>
          </Link>
          <span
            title={connected ? "WebSocket connected" : "Reconnecting..."}
            className={cn(
              "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-mono",
              connected
                ? "bg-emerald-500/10 text-emerald-400"
                : "bg-zinc-800 text-zinc-400"
            )}
          >
            <span
              className={cn(
                "h-1.5 w-1.5 rounded-full",
                connected ? "bg-emerald-400" : "bg-zinc-500"
              )}
            />
            {connected ? "Live" : "Poll"}
          </span>
        </div>

        <nav className="flex-1 space-y-1 p-3">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active =
              item.href === "/"
                ? pathname === "/"
                : pathname.startsWith(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-2.5 rounded-md px-3 py-2 text-sm transition-colors",
                  active
                    ? "bg-zinc-800/80 text-zinc-100 font-medium"
                    : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="border-t border-zinc-800/80 p-3">
          <div className="flex items-center justify-between rounded-md bg-zinc-900/60 px-3 py-2">
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-zinc-200">
                {user?.name || "Operator"}
              </p>
              <p className="truncate text-[11px] text-zinc-500">
                {user?.email || "Authenticated"}
              </p>
            </div>
            <button
              onClick={() => {
                setToken(null);
                router.replace("/login");
              }}
              title="Sign out"
              className="rounded p-1 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </aside>

      <main className="flex-1 overflow-x-hidden">
        <div className="mx-auto max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
          {children}
        </div>
      </main>
    </div>
  );
}
