import InputError from '@/components/input-error';
import TurnstileWidget, { type TurnstileHandle } from '@/components/turnstile-widget';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import AuthLayout from '@/layouts/auth-layout';
import { passkeyErrorMessage, passkeysSupported, requestPasskey } from '@/lib/passkeys';
import {
    passkeyOptions,
    passkeyVerify,
    requestToken,
    resendToken,
    resetEmail,
    verifyToken,
} from '@/routes/login';
import { Head, router, useForm, usePage } from '@inertiajs/react';
import { ArrowLeft, Fingerprint, KeyRound, Mail, RefreshCw } from 'lucide-react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

interface LoginProps {
    status?: string | null;
    turnstileSiteKey?: string | null;
    pendingEmail?: string | null;
    pendingRemember?: boolean;
    resendCooldown?: number;
    passkeysEnabled?: boolean;
}

export default function Login({
    status,
    turnstileSiteKey = null,
    pendingEmail = null,
    pendingRemember = false,
    resendCooldown = 0,
    passkeysEnabled = true,
}: LoginProps) {
    const pageErrors = (usePage().props.errors ?? {}) as Record<string, string>;
    const hasPendingEmail = Boolean(pendingEmail);

    const turnstileRef = useRef<TurnstileHandle>(null);
    const [cooldown, setCooldown] = useState<number>(resendCooldown || 0);
    const [resending, setResending] = useState(false);
    const [resetting, setResetting] = useState(false);

    const [webAuthnSupported, setWebAuthnSupported] = useState(false);
    const [passkeyBusy, setPasskeyBusy] = useState(false);
    const [passkeyError, setPasskeyError] = useState<string | null>(null);

    const requestForm = useForm({
        email: pendingEmail ?? '',
        remember: pendingRemember,
        turnstile_token: '',
    });

    const verifyForm = useForm({
        email: pendingEmail ?? '',
        token: '',
        remember: pendingRemember,
    });

    useEffect(() => {
        setWebAuthnSupported(passkeysSupported());
    }, []);

    useEffect(() => {
        setCooldown(resendCooldown || 0);
    }, [resendCooldown, status]);

    useEffect(() => {
        if (cooldown <= 0) return;
        const timer = window.setInterval(() => {
            setCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
        }, 1000);
        return () => window.clearInterval(timer);
    }, [cooldown]);

    useEffect(() => {
        if (pendingEmail) {
            verifyForm.setData('email', pendingEmail);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [pendingEmail]);

    const handleRequestSubmit = (e: FormEvent) => {
        e.preventDefault();
        setPasskeyError(null);
        requestForm.post(requestToken.url(), {
            preserveScroll: true,
            onFinish: () => {
                turnstileRef.current?.reset();
                requestForm.setData('turnstile_token', '');
            },
        });
    };

    const handleVerifySubmit = (e: FormEvent) => {
        e.preventDefault();
        verifyForm.post(verifyToken.url(), {
            preserveScroll: true,
        });
    };

    const handleResend = () => {
        if (cooldown > 0 || resending) return;
        setResending(true);
        router.post(
            resendToken.url(),
            { email: pendingEmail ?? requestForm.data.email },
            {
                preserveScroll: true,
                onFinish: () => setResending(false),
            },
        );
    };

    const handleResetEmail = () => {
        setResetting(true);
        router.post(
            resetEmail.url(),
            {},
            {
                preserveScroll: true,
                onFinish: () => setResetting(false),
            },
        );
    };

    const handlePasskeySignIn = async () => {
        setPasskeyError(null);
        setPasskeyBusy(true);
        try {
            const credential = await requestPasskey(passkeyOptions.url());
            router.post(
                passkeyVerify.url(),
                {
                    credential,
                    remember: requestForm.data.remember,
                },
                {
                    preserveScroll: true,
                    onError: (errs) => {
                        setPasskeyError(errs.passkey ?? 'Passkey verification failed. Try again.');
                    },
                    onFinish: () => setPasskeyBusy(false),
                },
            );
        } catch (err) {
            setPasskeyBusy(false);
            const msg = passkeyErrorMessage(err);
            if (msg) setPasskeyError(msg);
        }
    };

    const turnstileRequired = Boolean(turnstileSiteKey);
    const canSubmitEmail =
        !requestForm.processing && (!turnstileRequired || Boolean(requestForm.data.turnstile_token));

    const sanitizeTokenInput = (raw: string) =>
        raw
            .toUpperCase()
            .replace(/[^A-Z0-9]/g, '')
            .slice(0, 8);

    return (
        <AuthLayout
            title={hasPendingEmail ? 'Check your email' : 'Sign in to your account'}
            description={
                hasPendingEmail
                    ? `Enter the 8-character sign-in code sent to ${pendingEmail}`
                    : 'Enter your email for a one-time sign-in code, or use a passkey'
            }
        >
            <Head title="Sign in" />

            {status && (
                <div className="mb-4 rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-center text-sm font-medium text-emerald-700 dark:border-emerald-900/50 dark:bg-emerald-950/30 dark:text-emerald-300">
                    {status}
                </div>
            )}

            {hasPendingEmail ? (
                <form onSubmit={handleVerifySubmit} className="flex flex-col gap-5">
                    <div className="grid gap-2">
                        <Label htmlFor="token">8-Character Sign-In Code</Label>
                        <Input
                            id="token"
                            type="text"
                            inputMode="text"
                            autoComplete="one-time-code"
                            autoFocus
                            required
                            maxLength={8}
                            value={verifyForm.data.token}
                            onChange={(e) => verifyForm.setData('token', sanitizeTokenInput(e.target.value))}
                            placeholder="ABCD1234"
                            className="h-12 text-center font-mono text-xl font-semibold tracking-[0.28em] uppercase"
                        />
                        <InputError message={verifyForm.errors.token || pageErrors.token} />
                    </div>

                    <Button
                        type="submit"
                        className="w-full"
                        disabled={verifyForm.processing || verifyForm.data.token.length < 8}
                        data-test="verify-token-button"
                    >
                        {verifyForm.processing ? <Spinner /> : <KeyRound className="mr-2 h-4 w-4" />}
                        Verify & Sign in
                    </Button>

                    <div className="flex items-center justify-between gap-2 pt-1 text-sm">
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={handleResetEmail}
                            disabled={resetting}
                            className="px-2 text-muted-foreground"
                        >
                            <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                            Change email
                        </Button>

                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={handleResend}
                            disabled={cooldown > 0 || resending}
                            className="px-2"
                        >
                            {resending ? (
                                <Spinner className="mr-1.5" />
                            ) : (
                                <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
                            )}
                            {cooldown > 0 ? `Resend in ${cooldown}s` : 'Resend code'}
                        </Button>
                    </div>
                </form>
            ) : (
                <div className="flex flex-col gap-6">
                    <form onSubmit={handleRequestSubmit} className="flex flex-col gap-5">
                        <div className="grid gap-2">
                            <Label htmlFor="email">Email address</Label>
                            <Input
                                id="email"
                                type="email"
                                name="email"
                                required
                                autoFocus
                                autoComplete="username webauthn"
                                value={requestForm.data.email}
                                onChange={(e) => requestForm.setData('email', e.target.value)}
                                placeholder="email@example.com"
                            />
                            <InputError message={requestForm.errors.email || pageErrors.email} />
                        </div>

                        <div className="flex items-center space-x-2.5">
                            <Checkbox
                                id="remember"
                                checked={requestForm.data.remember}
                                onCheckedChange={(checked) =>
                                    requestForm.setData('remember', checked === true)
                                }
                            />
                            <Label htmlFor="remember" className="font-normal">
                                Keep me signed in
                            </Label>
                        </div>

                        {turnstileSiteKey && (
                            <div className="grid gap-1.5">
                                <TurnstileWidget
                                    ref={turnstileRef}
                                    siteKey={turnstileSiteKey}
                                    action="login"
                                    onToken={(token) => requestForm.setData('turnstile_token', token)}
                                />
                                <InputError
                                    message={requestForm.errors.turnstile_token || pageErrors.turnstile_token}
                                />
                            </div>
                        )}

                        <Button
                            type="submit"
                            className="w-full"
                            disabled={!canSubmitEmail}
                            data-test="request-token-button"
                        >
                            {requestForm.processing ? <Spinner /> : <Mail className="mr-2 h-4 w-4" />}
                            Send sign-in code
                        </Button>
                    </form>

                    {passkeysEnabled && webAuthnSupported && (
                        <>
                            <div className="relative flex items-center justify-center">
                                <div className="absolute inset-0 flex items-center">
                                    <span className="w-full border-t" />
                                </div>
                                <span className="relative bg-background px-3 text-xs uppercase text-muted-foreground">
                                    or
                                </span>
                            </div>

                            <div className="grid gap-2">
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="w-full"
                                    onClick={handlePasskeySignIn}
                                    disabled={passkeyBusy}
                                    data-test="passkey-login-button"
                                >
                                    {passkeyBusy ? (
                                        <Spinner />
                                    ) : (
                                        <Fingerprint className="mr-2 h-4 w-4" />
                                    )}
                                    Sign in with Passkey
                                </Button>
                                <InputError message={passkeyError || pageErrors.passkey} />
                            </div>
                        </>
                    )}
                </div>
            )}
        </AuthLayout>
    );
}
