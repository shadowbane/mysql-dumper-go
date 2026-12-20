import { z } from 'zod';

export const scheduleSchema = z.object({
    name: z.string().min(2, 'Name must be at least 2 characters.'),
    description: z.string().optional(),
    hour: z.coerce.number().int().min(0).max(23),
    minute: z.coerce.number().int().min(0).max(59),
    days_of_week: z.array(z.number().int().min(1).max(7)).min(1, 'Select at least one day.'),
    is_active: z.boolean().default(true),
    data_source_ids: z.array(z.string()).min(1, 'Select at least one data source.'),
});

export type ScheduleFormValues = z.infer<typeof scheduleSchema>;
