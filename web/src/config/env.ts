export interface Env {
  readonly isDev: boolean;
  /** One-way socket delay for latency checks; always 0 in builds. */
  readonly netDelayMs: number;
  /** JSON socket frames, readable in devtools; always binary in builds. */
  readonly wsJson: boolean;
}

export interface RawEnv {
  readonly VITE_NET_DELAY_MS?: string | undefined;
  readonly VITE_WS_JSON?: string | undefined;
  readonly DEV: boolean;
}

/** The client is served by the server's own origin: the Vite proxy in development, nginx under make up. */
export function parseEnv(raw: RawEnv): Env {
  const netDelayMs = raw.DEV ? parseDelay(raw.VITE_NET_DELAY_MS) : 0;
  const wsJson = raw.DEV && parseFlag('VITE_WS_JSON', raw.VITE_WS_JSON);
  return { isDev: raw.DEV, netDelayMs, wsJson };
}

function parseDelay(raw: string | undefined): number {
  const text = (raw ?? '').trim();
  if (text === '') {
    return 0;
  }
  const ms = Number(text);
  if (!Number.isInteger(ms) || ms < 0 || ms > 5000) {
    throw new Error(
      `VITE_NET_DELAY_MS must be a whole number of milliseconds up to 5000, got ${text}`,
    );
  }
  return ms;
}

function parseFlag(name: string, raw: string | undefined): boolean {
  const text = (raw ?? '').trim();
  if (text === '' || text === '0' || text === 'false') {
    return false;
  }
  if (text === '1' || text === 'true') {
    return true;
  }
  throw new Error(`${name} must be 1, true, 0 or false, got ${text}`);
}

export const env: Env = parseEnv(import.meta.env);
