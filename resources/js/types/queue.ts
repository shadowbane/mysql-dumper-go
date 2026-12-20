export type WorkerHealth = 'active' | 'stale' | 'paused' | 'unknown';

export interface WorkerHeartbeat {
    hostname: string;
    pid: number;
    go_version: string;
    queues?: string[];
    last_seen_at: string;
    last_job_name?: string;
    last_job_status?: string;
    last_ping_ms?: number | null;
    last_ping_at?: string | null;
}

export interface QueueOverview {
    name: string;
    label: string;
    description: string;
    paused: boolean;
    health: WorkerHealth;
    sizes: QueueSizes;
    last_seen_at?: string | null;
    last_ping_ms?: number | null;
}

export interface QueueSizes {
    supported: boolean;
    pending: number;
    delayed: number;
    reserved: number;
    total: number;
    oldest_pending: string | null;
}

export interface WorkflowSummary {
    pending: number;
    running: number;
    waiting: number;
    overdue: number;
    failed: number;
}

export interface RecentJob {
    id: string;
    name: string;
    connection: string;
    queue: string;
    status: string;
    attempt: number;
    duration_ms: number;
    error?: string;
    hostname: string;
    pid: number;
    finished_at: string;
}

export interface ThroughputPoint {
    minute: string;
    processed: number;
    failed: number;
}

export interface JobMetric {
    name: string;
    processed: number;
    failed: number;
    avg_runtime_ms: number;
    max_runtime_ms: number;
    last_run_at: string;
}

export interface QueueMetrics {
    jobs_past_hour: number;
    failed_past_hour: number;
    jobs_per_minute: number;
    avg_runtime_ms: number;
    max_runtime_ms: number;
    throughput: ThroughputPoint[];
    job_metrics: JobMetric[];
}

export interface WorkflowRunRow {
    id: string;
    workflow: string;
    status: string;
    error?: string;
    created_at: string;
    finished_at?: string | null;
    wake_at?: string | null;
    duration_ms?: number | null;
    attributes?: Record<string, string>;
}

export interface QueueStatusSnapshot {
    connection: string;
    queue_name: string;
    connection_ok: boolean;
    connection_error?: string;
    paused: boolean;
    all_paused: boolean;
    last_restart_at?: string;
    sizes: QueueSizes;
    queues: QueueOverview[];
    failed_count: number;
    worker: WorkerHeartbeat | null;
    worker_health: WorkerHealth;
    heartbeat_interval_seconds: number;
    workers: WorkerHeartbeat[];
    metrics: QueueMetrics;
    recent_jobs: RecentJob[];
    recent_workflows: WorkflowRunRow[];
    workflows: WorkflowSummary;
    checked_at: string;
}

export interface FailedJobRow {
    id: string;
    name: string;
    connection: string;
    queue: string;
    error: string;
    failed_at: string;
}
