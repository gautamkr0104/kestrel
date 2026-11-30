export interface User {
  id: string;
  email: string;
  name: string;
  role: string;
  is_active: boolean;
  created_at: string;
}

export interface APIKey {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  last_used_at?: string | null;
  expires_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
}

export interface ExecutionTrend {
  bucket: string;
  completed: number;
  failed: number;
  total: number;
  avg_ms: number;
}

export interface OverviewStats {
  total_jobs: number;
  pending_jobs: number;
  running_jobs: number;
  completed_jobs: number;
  failed_jobs: number;
  retrying_jobs: number;
  dead_letter_jobs: number;
  cancelled_jobs: number;
  active_workers: number;
  queue_depth: number;
  success_rate: number;
  avg_duration_ms: number;
  trends: ExecutionTrend[];
}

export interface Job {
  id: string;
  type: string;
  queue_name: string;
  payload: Record<string, unknown>;
  result?: Record<string, unknown>;
  status: string;
  priority: number;
  idempotency_key?: string;
  workflow_id?: string;
  workflow_step_key?: string;
  schedule_id?: string;
  worker_id?: string;
  attempt: number;
  max_retries: number;
  timeout_sec: number;
  scheduled_at: string;
  next_retry_at?: string;
  lease_expires_at?: string;
  started_at?: string;
  completed_at?: string;
  duration_ms?: number;
  last_error?: string;
  created_at: string;
  updated_at: string;
}

export interface ExecutionAttempt {
  id: string;
  job_id: string;
  attempt_num: number;
  worker_id?: string;
  status: string;
  logs: string;
  error?: string;
  output?: Record<string, unknown>;
  started_at: string;
  finished_at?: string;
  duration_ms?: number;
}

export interface JobEvent {
  id: string;
  job_id: string;
  event_type: string;
  old_status?: string;
  new_status?: string;
  message: string;
  created_at: string;
}

export interface WorkflowStep {
  id?: string;
  step_key: string;
  name: string;
  job_type: string;
  queue_name: string;
  payload: Record<string, unknown>;
  depends_on: string[];
  max_retries: number;
  timeout_sec: number;
  status?: string;
  job_id?: string;
  error?: string;
  started_at?: string;
  completed_at?: string;
}

export interface Workflow {
  id: string;
  name: string;
  description: string;
  status: string;
  steps?: WorkflowStep[];
  started_at?: string;
  completed_at?: string;
  created_at: string;
  updated_at: string;
}

export interface Worker {
  id: string;
  hostname: string;
  queues: string[];
  concurrency: number;
  active_jobs: number;
  status: string;
  version: string;
  last_heartbeat_at: string;
  registered_at: string;
}

export interface Queue {
  name: string;
  description: string;
  priority_weight: number;
  max_concurrency: number;
  paused: boolean;
  depth: number;
  running_count: number;
  failed_count: number;
}

export interface Schedule {
  id: string;
  name: string;
  description: string;
  cron_expr: string;
  timezone: string;
  job_type: string;
  queue_name: string;
  payload: Record<string, unknown>;
  priority: number;
  max_retries: number;
  timeout_sec: number;
  enabled: boolean;
  last_run_at?: string;
  next_run_at: string;
  last_job_id?: string;
}

export interface AuditLog {
  id: string;
  actor_type: string;
  action: string;
  resource_type: string;
  resource_id: string;
  ip_address: string;
  created_at: string;
}

export interface Paginated<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}
