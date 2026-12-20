export interface BaseModel {
    id: number | string;
    created_at: string;
    updated_at: string;
    deleted_at: string | null;
}
