import { z } from 'zod';

export const dataSourceSchema = z.object({
    name: z.string().min(2, 'Name must be at least 2 characters.'),
    host: z.string().min(1, 'Host is required.'),
    port: z.coerce.number().int().min(1).max(65535),
    database: z.string().min(1, 'Database name is required.'),
    username: z.string().min(1, 'Username is required.'),
    password: z.string().optional(),
    is_active: z.boolean().default(true),
    skipped_tables: z.string().optional(),
    structure_only: z.string().optional(),
});

export type DataSourceFormValues = z.infer<typeof dataSourceSchema>;
