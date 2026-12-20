import { BaseModel } from '@/types/base-model';

export interface Setting extends BaseModel {
    key: string;
    name: string;
    description: string | null;
    value: string | null;
    field: string;
    is_active: boolean;
    active?: boolean;
    is_open: boolean;
    has_secret?: boolean;
}

export interface FieldDefinition {
    name: string;
    label: string;
    type: 'text' | 'email' | 'textarea' | 'checkbox' | 'secret' | 'select2_from_array';
    options?: Record<string, string>;
    // Note: class_func and callback are resolved server-side and converted to options
    // These are kept for documentation purposes only
    class_func?: {
        class: string;
        order_by?: string;
        order_dir?: string;
        pluck_value?: string;
        pluck_key?: string;
    };
    callback?: string;
}

export interface SettingWithField extends Setting {
    field_definition: FieldDefinition;
}

export interface SettingGroup {
    value: string;
    label: string;
}
