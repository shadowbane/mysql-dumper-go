export interface WorkerHeartbeat {
    hostname: string;
    pid: number;
    go_version: string;
    last_seen_at: string;
    last_job_name?: string;
    last_job_status?: string;
    last_ping_ms?: number | null;
    last_ping_at?: string | null;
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

export interface QueueStatusSnapshot {
    connection: string;
    queue_name: string;
    connection_ok: boolean;
    connection_error?: string;
    paused: boolean;
    all_paused: boolean;
    last_restart_at?: string;
    sizes: QueueSizes;
    failed_count: number;
    worker: WorkerHeartbeat | null;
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
