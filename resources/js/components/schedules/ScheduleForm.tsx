import InputError from '@/components/input-error';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { index as schedulesIndex, store as scheduleStore, update as scheduleUpdate } from '@/routes/schedules';
import { scheduleSchema } from '@/schemas/schedule';
import { type DataSource, type Schedule } from '@/types/backup';
import { Link, router } from '@inertiajs/react';
import { Loader2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';

const DAYS = [
    { value: 1, label: 'Monday' },
    { value: 2, label: 'Tuesday' },
    { value: 3, label: 'Wednesday' },
    { value: 4, label: 'Thursday' },
    { value: 5, label: 'Friday' },
    { value: 6, label: 'Saturday' },
    { value: 7, label: 'Sunday' },
];

interface ScheduleFormProps {
    schedule?: Schedule;
    dataSources: DataSource[];
}

export function ScheduleForm({ schedule, dataSources }: ScheduleFormProps) {
    const isEdit = Boolean(schedule);
    const [name, setName] = useState(schedule?.name ?? '');
    const [description, setDescription] = useState(schedule?.description ?? '');
    const [hour, setHour] = useState(String(schedule?.hour ?? 2));
    const [minute, setMinute] = useState(String(schedule?.minute ?? 0));
    const [daysOfWeek, setDaysOfWeek] = useState<number[]>(schedule?.days_of_week ?? [1, 2, 3, 4, 5, 6, 7]);
    const [isActive, setIsActive] = useState(schedule?.is_active ?? true);
    const [selectedSources, setSelectedSources] = useState<string[]>(
        (schedule?.data_sources ?? []).map((ds) => ds.id),
    );
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [submitting, setSubmitting] = useState(false);

    const toggleDay = (day: number) => {
        setDaysOfWeek((prev) =>
            prev.includes(day) ? prev.filter((d) => d !== day) : [...prev, day].sort((a, b) => a - b),
        );
    };

    const toggleSource = (id: string) => {
        setSelectedSources((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
    };

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        const parsed = scheduleSchema.safeParse({
            name,
            description,
            hour,
            minute,
            days_of_week: daysOfWeek,
            is_active: isActive,
            data_source_ids: selectedSources,
        });
        if (!parsed.success) {
            const fe: Record<string, string> = {};
            for (const issue of parsed.error.issues) {
                fe[String(issue.path[0] ?? 'form')] = issue.message;
            }
            setErrors(fe);
            return;
        }
        setErrors({});
        setSubmitting(true);
        const target = isEdit && schedule ? scheduleUpdate(schedule.id).url : scheduleStore.url();
        router[isEdit ? 'put' : 'post'](target, parsed.data, {
            onError: (serverErrors) => setErrors(serverErrors as Record<string, string>),
            onFinish: () => setSubmitting(false),
        });
    };

    return (
        <form onSubmit={handleSubmit} className="space-y-6">
            <Card>
                <CardHeader>
                    <CardTitle>Schedule Details</CardTitle>
                    <CardDescription>All schedule times run in UTC.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    <div className="space-y-2">
                        <Label htmlFor="name">Name</Label>
                        <Input
                            id="name"
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                            placeholder="Nightly Production Backup"
                        />
                        <InputError message={errors.name} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="description">Description</Label>
                        <Textarea
                            id="description"
                            value={description}
                            onChange={(e) => setDescription(e.target.value)}
                            rows={2}
                        />
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-2">
                            <Label htmlFor="hour">Hour (UTC 0–23)</Label>
                            <Input
                                id="hour"
                                type="number"
                                min={0}
                                max={23}
                                value={hour}
                                onChange={(e) => setHour(e.target.value)}
                            />
                            <InputError message={errors.hour} />
                        </div>
                        <div className="space-y-2">
                            <Label htmlFor="minute">Minute (0–59)</Label>
                            <Input
                                id="minute"
                                type="number"
                                min={0}
                                max={59}
                                value={minute}
                                onChange={(e) => setMinute(e.target.value)}
                            />
                            <InputError message={errors.minute} />
                        </div>
                    </div>

                    <div className="space-y-2">
                        <Label>Days of Week</Label>
                        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                            {DAYS.map((day) => (
                                <label
                                    key={day.value}
                                    className="flex cursor-pointer items-center gap-2 rounded-md border p-2 text-sm"
                                >
                                    <Checkbox
                                        checked={daysOfWeek.includes(day.value)}
                                        onCheckedChange={() => toggleDay(day.value)}
                                    />
                                    {day.label}
                                </label>
                            ))}
                        </div>
                        <InputError message={errors.days_of_week} />
                    </div>

                    <div className="flex items-center justify-between rounded-lg border p-3">
                        <div>
                            <Label htmlFor="is_active">Active</Label>
                            <p className="text-xs text-muted-foreground">
                                Pause or resume automatic backup dispatching.
                            </p>
                        </div>
                        <Switch id="is_active" checked={isActive} onCheckedChange={setIsActive} />
                    </div>
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Data Sources</CardTitle>
                    <CardDescription>Select one or more active databases to back up.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-2">
                    <div className="grid gap-2 sm:grid-cols-2">
                        {dataSources.map((ds) => (
                            <label
                                key={ds.id}
                                className="flex cursor-pointer items-center gap-2 rounded-md border p-3 text-sm"
                            >
                                <Checkbox
                                    checked={selectedSources.includes(ds.id)}
                                    onCheckedChange={() => toggleSource(ds.id)}
                                />
                                <div className="min-w-0">
                                    <div className="truncate font-medium">{ds.name}</div>
                                    <div className="truncate font-mono text-xs text-muted-foreground">
                                        {ds.host}/{ds.database}
                                    </div>
                                </div>
                            </label>
                        ))}
                    </div>
                    <InputError message={errors.data_source_ids} />
                </CardContent>
            </Card>

            <div className="flex items-center justify-end gap-2">
                <Button type="button" variant="ghost" asChild>
                    <Link href={schedulesIndex().url}>Cancel</Link>
                </Button>
                <Button type="submit" disabled={submitting}>
                    {submitting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                    {isEdit ? 'Update Schedule' : 'Create Schedule'}
                </Button>
            </div>
        </form>
    );
}
