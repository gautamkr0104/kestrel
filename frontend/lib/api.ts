import type {
  APIKey,
  AuditLog,
  ExecutionAttempt,
  Job,
  JobEvent,
  OverviewStats,
  Paginated,
  Queue,
  Schedule,
  User,
  Worker,
  Workflow,
  WorkflowStep,
} from "./types";

const API_BASE =
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1";

const TOKEN_KEY = "kestrel_token";

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string | null) {
  if (typeof window === "undefined") return;
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const token = getToken();
  const headers = new Headers(init.headers);
  if (!headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json");
  }
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers,
  });

  if (!res.ok) {
    let code = "http_error";
    let msg = res.statusText;
    try {
      const data = await res.json();
      if (data?.error) {
        code = data.error.code || code;
        msg = data.error.message || msg;
      }
    } catch {
      // ignore non-JSON error
    }
    if (res.status === 401 && typeof window !== "undefined") {
      setToken(null);
    }
    throw new ApiError(res.status, code, msg);
  }

  return res.json() as Promise<T>;
}

export const api = {
  auth: {
    register: (body: { email: string; name: string; password: string }) =>
      request<{ token: string; user: User }>("/auth/register", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    login: (body: { email: string; password: string }) =>
      request<{ token: string; user: User }>("/auth/login", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    me: () => request<User>("/auth/me"),
  },
  overview: () => request<OverviewStats>("/overview"),
  jobs: {
    list: (params: Record<string, string | number | undefined>) => {
      const sp = new URLSearchParams();
      Object.entries(params).forEach(([k, v]) => {
        if (v !== undefined && v !== "") sp.set(k, String(v));
      });
      return request<Paginated<Job>>(`/jobs?${sp.toString()}`);
    },
    get: (id: string) =>
      request<{ job: Job; attempts: ExecutionAttempt[]; events: JobEvent[] }>(
        `/jobs/${id}`
      ),
    submit: (body: {
      type: string;
      queue_name: string;
      payload: Record<string, unknown>;
      priority?: number;
      max_retries?: number;
      timeout_sec?: number;
      idempotency_key?: string;
    }) =>
      request<{ job: Job; deduplicated: boolean }>("/jobs", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    cancel: (id: string) =>
      request<Job>(`/jobs/${id}/cancel`, { method: "POST" }),
    replay: (id: string) =>
      request<Job>(`/jobs/${id}/replay`, { method: "POST" }),
  },
  workflows: {
    list: (limit = 25, offset = 0) =>
      request<Paginated<Workflow>>(`/workflows?limit=${limit}&offset=${offset}`),
    get: (id: string) => request<Workflow>(`/workflows/${id}`),
    create: (body: {
      name: string;
      description: string;
      steps: WorkflowStep[];
    }) =>
      request<Workflow>("/workflows", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    retry: (id: string) =>
      request<Workflow>(`/workflows/${id}/retry`, { method: "POST" }),
  },
  workers: {
    list: () => request<{ items: Worker[] }>("/workers"),
  },
  queues: {
    list: () => request<{ items: Queue[] }>("/queues"),
    upsert: (body: {
      name: string;
      description: string;
      priority_weight: number;
      max_concurrency: number;
    }) =>
      request<Queue>("/queues", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    pause: (name: string) =>
      request<{ name: string; paused: boolean }>(`/queues/${name}/pause`, {
        method: "POST",
      }),
    resume: (name: string) =>
      request<{ name: string; paused: boolean }>(`/queues/${name}/resume`, {
        method: "POST",
      }),
  },
  schedules: {
    list: () => request<{ items: Schedule[] }>("/schedules"),
    create: (body: {
      name: string;
      description: string;
      cron_expr: string;
      timezone: string;
      job_type: string;
      queue_name: string;
      payload: Record<string, unknown>;
      priority: number;
      max_retries: number;
    }) =>
      request<Schedule>("/schedules", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    toggle: (id: string, enabled: boolean) =>
      request<{ id: string; enabled: boolean }>(`/schedules/${id}/toggle`, {
        method: "POST",
        body: JSON.stringify({ enabled }),
      }),
    delete: (id: string) =>
      request<{ deleted: boolean }>(`/schedules/${id}`, { method: "DELETE" }),
  },
  apiKeys: {
    list: () => request<{ items: APIKey[] }>("/api-keys"),
    create: (body: { name: string; expires_in_days?: number }) =>
      request<{ api_key: APIKey; raw_key: string }>("/api-keys", {
        method: "POST",
        body: JSON.stringify(body),
      }),
    revoke: (id: string) =>
      request<{ revoked: boolean }>(`/api-keys/${id}`, { method: "DELETE" }),
  },
  auditLogs: {
    list: () => request<{ items: AuditLog[] }>("/audit-logs"),
  },
};
