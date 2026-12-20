import { z } from 'zod';

export const menuItemSchema = z.object({
    name: z.string().min(1, 'Label is required').max(100, 'Label must be 100 characters or less'),
    grouping: z.string().max(100, 'Grouping must be 100 characters or less').optional().nullable(),
    link: z.string().max(255, 'URL must be 255 characters or less').optional().nullable(),
    parent_id: z.number().optional().nullable(),
    icon: z.string().max(100, 'Icon must be 100 characters or less').optional().nullable(),
    roles: z.array(z.number()).optional(),
});

export type MenuItemFormData = z.infer<typeof menuItemSchema>;
