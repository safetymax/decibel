/* tslint:disable */
/* eslint-disable */

/**
 * One device's Olm identity (Curve25519 + Ed25519) and its one-time keys.
 */
export class Device {
    free(): void;
    [Symbol.dispose](): void;
    curve25519(): string;
    ed25519(): string;
    /**
     * Accept the first (pre-key) message of a new session. Returns the session; read `plaintext` once.
     */
    inbound(their_curve: string, prekey_body: string): Inbound;
    mark_published(): void;
    constructor();
    /**
     * Make a fallback key (used when one-time keys run out); returns JSON {"id","key"}.
     */
    new_fallback_key(): string;
    /**
     * Make n new one-time keys; returns JSON [{"id","key"}] of all unpublished keys.
     */
    new_one_time_keys(n: number): string;
    /**
     * Start a session to another device with its identity key and one of its one-time (or fallback) keys.
     */
    outbound(their_curve: string, their_one_time_key: string): OlmSession;
    /**
     * Encrypted snapshot (store it; the key stays in the vault).
     */
    pickle(key: Uint8Array | number[]): string;
    /**
     * Restore from `pickle()` output with the same 32-byte key.
     */
    static restore(pickle: string, key: Uint8Array | number[]): Device;
    /**
     * Sign with the device's Ed25519 key (base64 signature).
     */
    sign(message: string): string;
}

export class Inbound {
    private constructor();
    free(): void;
    [Symbol.dispose](): void;
    /**
     * Take the session out (only once).
     */
    session(): OlmSession;
    readonly plaintext: string;
}

/**
 * A double-ratchet session with one other device.
 */
export class OlmSession {
    private constructor();
    free(): void;
    [Symbol.dispose](): void;
    decrypt(msg_type: number, body: string): string;
    /**
     * Encrypt; returns JSON {"type": 0 (pre-key) | 1 (normal), "body": base64}.
     */
    encrypt(plaintext: string): string;
    id(): string;
    /**
     * Does this pre-key message belong to this session (avoids making a second session)?
     */
    matches(their_curve: string, prekey_body: string): boolean;
    pickle(key: Uint8Array | number[]): string;
    static restore(pickle: string, key: Uint8Array | number[]): OlmSession;
}

/**
 * Verify a device Ed25519 signature (base64 key and signature).
 */
export function verify_ed25519(key: string, message: string, signature: string): boolean;

export type InitInput = RequestInfo | URL | Response | BufferSource | WebAssembly.Module;

export interface InitOutput {
    readonly memory: WebAssembly.Memory;
    readonly __wbg_device_free: (a: number, b: number) => void;
    readonly __wbg_inbound_free: (a: number, b: number) => void;
    readonly __wbg_olmsession_free: (a: number, b: number) => void;
    readonly device_curve25519: (a: number, b: number) => void;
    readonly device_ed25519: (a: number, b: number) => void;
    readonly device_inbound: (a: number, b: number, c: number, d: number, e: number, f: number) => void;
    readonly device_mark_published: (a: number) => void;
    readonly device_new: () => number;
    readonly device_new_fallback_key: (a: number, b: number) => void;
    readonly device_new_one_time_keys: (a: number, b: number, c: number) => void;
    readonly device_outbound: (a: number, b: number, c: number, d: number, e: number, f: number) => void;
    readonly device_pickle: (a: number, b: number, c: number, d: number) => void;
    readonly device_restore: (a: number, b: number, c: number, d: number, e: number) => void;
    readonly device_sign: (a: number, b: number, c: number, d: number) => void;
    readonly inbound_plaintext: (a: number, b: number) => void;
    readonly inbound_session: (a: number, b: number) => void;
    readonly olmsession_decrypt: (a: number, b: number, c: number, d: number, e: number) => void;
    readonly olmsession_encrypt: (a: number, b: number, c: number, d: number) => void;
    readonly olmsession_id: (a: number, b: number) => void;
    readonly olmsession_matches: (a: number, b: number, c: number, d: number, e: number) => number;
    readonly olmsession_pickle: (a: number, b: number, c: number, d: number) => void;
    readonly olmsession_restore: (a: number, b: number, c: number, d: number, e: number) => void;
    readonly verify_ed25519: (a: number, b: number, c: number, d: number, e: number, f: number) => number;
    readonly __wbindgen_export: (a: number) => void;
    readonly __wbindgen_export2: () => number;
    readonly __wbindgen_externrefs: WebAssembly.Table;
    readonly __wbindgen_add_to_stack_pointer: (a: number) => number;
    readonly __wbindgen_export3: (a: number, b: number, c: number) => void;
    readonly __wbindgen_export4: (a: number, b: number) => number;
    readonly __wbindgen_export5: (a: number, b: number, c: number, d: number) => number;
    readonly __wbindgen_export6: (a: number) => void;
    readonly __wbindgen_start: () => void;
}

export type SyncInitInput = BufferSource | WebAssembly.Module;

/**
 * Instantiates the given `module`, which can either be bytes or
 * a precompiled `WebAssembly.Module`.
 *
 * @param {{ module: SyncInitInput }} module - Passing `SyncInitInput` directly is deprecated.
 *
 * @returns {InitOutput}
 */
export function initSync(module: { module: SyncInitInput } | SyncInitInput): InitOutput;

/**
 * If `module_or_path` is {RequestInfo} or {URL}, makes a request and
 * for everything else, calls `WebAssembly.instantiate` directly.
 *
 * @param {{ module_or_path: InitInput | Promise<InitInput> }} module_or_path - Passing `InitInput` directly is deprecated.
 *
 * @returns {Promise<InitOutput>}
 */
export default function __wbg_init (module_or_path?: { module_or_path: InitInput | Promise<InitInput> } | InitInput | Promise<InitInput>): Promise<InitOutput>;
