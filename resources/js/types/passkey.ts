export interface Passkey {
    id: string;
    user_id: number;
    name: string;
    backup_eligible: boolean;
    synced: boolean;
    last_used_at: string | null;
    created_at: string;
    updated_at: string;
}
