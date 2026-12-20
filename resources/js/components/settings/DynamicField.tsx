import InputError from '@/components/input-error';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { type FieldDefinition } from '@/types/setting';
import { Eye, EyeOff, Lock } from 'lucide-react';
import { useState } from 'react';

interface DynamicFieldProps {
    field: FieldDefinition;
    value: string;
    onChange: (value: string) => void;
    error?: string;
    hasSecret?: boolean;
}

export function DynamicField({ field, value, onChange, error, hasSecret = false }: DynamicFieldProps) {
    const [showSecret, setShowSecret] = useState(false);

    switch (field.type) {
        case 'checkbox': {
            const checked = value === '1' || value === 'true';
            return (
                <div className="space-y-2">
                    <div className="flex items-center justify-between rounded-lg border p-4">
                        <div className="space-y-0.5">
                            <Label htmlFor={field.name} className="text-base">
                                {field.label}
                            </Label>
                            <p className="text-xs text-muted-foreground">
                                {checked ? 'Enabled' : 'Disabled'}
                            </p>
                        </div>
                        <Switch
                            id={field.name}
                            checked={checked}
                            onCheckedChange={(next) => onChange(next ? '1' : '0')}
                        />
                    </div>
                    <InputError message={error} />
                </div>
            );
        }

        case 'textarea':
            return (
                <div className="space-y-2">
                    <Label htmlFor={field.name}>{field.label}</Label>
                    <Textarea
                        id={field.name}
                        rows={4}
                        value={value}
                        onChange={(e) => onChange(e.target.value)}
                    />
                    <InputError message={error} />
                </div>
            );

        case 'select2_from_array': {
            const options = field.options ?? {};
            return (
                <div className="space-y-2">
                    <Label htmlFor={field.name}>{field.label}</Label>
                    <Select value={value || undefined} onValueChange={onChange}>
                        <SelectTrigger id={field.name}>
                            <SelectValue placeholder="Select an option..." />
                        </SelectTrigger>
                        <SelectContent>
                            {Object.entries(options).map(([optKey, optLabel]) => (
                                <SelectItem key={optKey} value={optKey}>
                                    {optLabel}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                    <InputError message={error} />
                </div>
            );
        }

        case 'secret':
            return (
                <div className="space-y-2">
                    <Label htmlFor={field.name} className="flex items-center gap-1.5">
                        <Lock className="h-3.5 w-3.5 text-muted-foreground" />
                        {field.label}
                    </Label>
                    <div className="relative">
                        <Input
                            id={field.name}
                            type={showSecret ? 'text' : 'password'}
                            value={value}
                            onChange={(e) => onChange(e.target.value)}
                            placeholder={
                                hasSecret
                                    ? 'Encrypted value stored — leave blank to keep current value'
                                    : 'Enter secret value'
                            }
                            className="pr-10"
                            autoComplete="new-password"
                        />
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="absolute right-0 top-0 h-full px-3 text-muted-foreground hover:text-foreground"
                            onClick={() => setShowSecret((prev) => !prev)}
                            tabIndex={-1}
                        >
                            {showSecret ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                        </Button>
                    </div>
                    {hasSecret && (
                        <p className="text-xs text-muted-foreground">
                            Protected with ML-KEM-1024 + AES-256-GCM encryption. Leave blank to keep the existing secret.
                        </p>
                    )}
                    <InputError message={error} />
                </div>
            );

        case 'email':
            return (
                <div className="space-y-2">
                    <Label htmlFor={field.name}>{field.label}</Label>
                    <Input
                        id={field.name}
                        type="email"
                        value={value}
                        onChange={(e) => onChange(e.target.value)}
                    />
                    <InputError message={error} />
                </div>
            );

        default:
            return (
                <div className="space-y-2">
                    <Label htmlFor={field.name}>{field.label}</Label>
                    <Input
                        id={field.name}
                        type="text"
                        value={value}
                        onChange={(e) => onChange(e.target.value)}
                    />
                    <InputError message={error} />
                </div>
            );
    }
}
