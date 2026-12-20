import {
    browserSupportsWebAuthn,
    browserSupportsWebAuthnAutofill,
    startAuthentication,
    startRegistration,
    type PublicKeyCredentialCreationOptionsJSON,
    type PublicKeyCredentialRequestOptionsJSON,
} from '@simplewebauthn/browser';

export class PasskeyRequestError extends Error {
    constructor(
        message: string,
        public readonly errors: Record<string, string[]> = {},
    ) {
        super(message);
    }
}

function xsrfToken(): string {
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}

async function postJson<T>(url: string, body: Record<string, unknown> = {}): Promise<T> {
    const response = await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
            'X-XSRF-TOKEN': xsrfToken(),
        },
        body: JSON.stringify(body),
    });

    if (response.status === 422) {
        const json = await response.json();
        throw new PasskeyRequestError(json.message ?? 'Check the details and try again.', json.errors ?? {});
    }

    if (response.status === 429) {
        throw new PasskeyRequestError('Too many attempts. Wait a minute and try again.');
    }

    if (!response.ok) {
        let msg = 'Something went wrong. Try again.';
        try {
            const json = await response.json();
            if (json?.message) msg = json.message;
        } catch {
            // ignore non-json error bodies
        }
        throw new PasskeyRequestError(msg);
    }

    return response.json();
}

export const passkeysSupported = (): boolean => browserSupportsWebAuthn();

export const passkeyAutofillSupported = (): Promise<boolean> => browserSupportsWebAuthnAutofill();

export async function requestPasskey(optionsUrl: string, autofill = false): Promise<string> {
    const optionsJSON = await postJson<PublicKeyCredentialRequestOptionsJSON>(optionsUrl);
    const credential = await startAuthentication({ optionsJSON, useBrowserAutofill: autofill });
    return JSON.stringify(credential);
}

export async function createPasskey(optionsUrl: string, body: Record<string, unknown> = {}): Promise<string> {
    const optionsJSON = await postJson<PublicKeyCredentialCreationOptionsJSON>(optionsUrl, body);
    const credential = await startRegistration({ optionsJSON });
    return JSON.stringify(credential);
}

export function passkeyErrorMessage(error: unknown): string | null {
    if (error instanceof PasskeyRequestError) {
        const first = Object.values(error.errors)[0]?.[0];
        return first ?? error.message;
    }

    if (error instanceof Error) {
        if (error.name === 'NotAllowedError' || error.name === 'AbortError') {
            return null;
        }
        if (error.name === 'InvalidStateError') {
            return 'This device already has a passkey for your account.';
        }
    }

    return 'Your browser could not use a passkey. Try again.';
}
