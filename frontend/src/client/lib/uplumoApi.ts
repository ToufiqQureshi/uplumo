import { z } from "zod";

/**
 * A failed call to the Uplumo Go API. `status` is the HTTP status (0 when
 * the response was not the JSON the contract promises) and `code` the
 * server's error code. `message` is always safe to show to the user.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

let recentFailure: { pagePath: string; requestId?: string } | undefined;

/** Only the page path and server request ID; never response bodies or query strings. */
export function getRecentApiFailure() {
  return recentFailure ? { ...recentFailure } : undefined;
}

const errorBodySchema = z.object({
  error: z.object({ code: z.string(), message: z.string() }),
});

const pendingPostKeys = new Map<string, { key: string; expiresAt: number }>();

async function postIdempotencyKey(
  path: string,
  requestBody: string | undefined,
) {
  const request = new TextEncoder().encode(`${path}\n${requestBody ?? ""}`);
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", request));
  const scope = `${path}\n${Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("")}`;
  const now = Date.now();
  for (const [key, value] of pendingPostKeys) {
    if (value.expiresAt <= now) pendingPostKeys.delete(key);
  }
  const pending = pendingPostKeys.get(scope);
  if (pending) {
    pending.expiresAt = now + 60_000;
    return { key: pending.key, scope };
  }
  const key = crypto.randomUUID();
  pendingPostKeys.set(scope, { key, expiresAt: now + 60_000 });
  return { key, scope };
}

// Errors whose server message is written for the customer and must not be
// replaced by the generic wording for their status: paid data paused by the
// daily safety limit, a workspace that used its credits for the day, and the
// customer's own website failing (502) when Uplumo publishes to it.
const CUSTOMER_FACING_CODES = new Set([
  "usage_paused",
  "daily_credit_limit",
  "plan_limits_exceeded",
  "site_unreachable",
  "site_error",
  // A fixed "<data> is temporarily unavailable" line from our own handlers,
  // never the provider's raw error.
  "provider_error",
  "duplicate_request",
  // Search Console checks and sitemap submits: the server states the limit.
  "gsc_busy",
  "gsc_inspection_quota",
  "gsc_submit_rate_limited",
  "gsc_write_scope_required",
  "gsc_write_scope_owner",
  "gsc_submit_forbidden",
  "gsc_sitemap_rejected",
  // A Google connection that expired or was revoked, or an account that lost
  // access to the chosen property: the server says which and what to do.
  "gsc_reconnect_required",
  "gsc_property_access",
  "ga4_reconnect_required",
  "ga4_property_inaccessible",
]);

// Statuses whose server message is not meant for the user, or that need the
// same wording whatever the endpoint.
function messageForStatus(
  status: number,
  code: string,
  serverMessage: string | undefined,
) {
  if (CUSTOMER_FACING_CODES.has(code) && serverMessage) return serverMessage;
  if (status === 401) return "Your session has ended. Sign in again.";
  if (status === 429) return "Too many requests. Wait a minute and try again.";
  if (status >= 500) return "Something went wrong on our side. Try again.";
  return serverMessage || "The request failed. Try again.";
}

/**
 * Calls the Go API on the same origin with the session cookie and validates
 * the JSON response against `schema`. Throws `ApiError` for an error status
 * or a response that does not match the contract.
 */
type CreditsUsedListener = (credits: number) => void;
const creditsUsedListeners = new Set<CreditsUsedListener>();

/**
 * Calls listener with the credits a request charged, so the screen can tell the
 * customer what an action cost them. The server sends them in X-Credits-Used.
 */
export function onCreditsUsed(listener: CreditsUsedListener) {
  creditsUsedListeners.add(listener);
  return () => {
    creditsUsedListeners.delete(listener);
  };
}

function announceCreditsUsed(response: Response) {
  const credits = Number(response.headers.get("X-Credits-Used"));
  if (!Number.isInteger(credits) || credits <= 0) return;
  for (const listener of creditsUsedListeners) listener(credits);
}

export async function apiRequest<T>(
  path: string,
  schema: z.ZodType<T>,
  method: "GET" | "POST" | "DELETE" = "GET",
  jsonBody?: unknown,
  /** cachedOnly: answer from cache or fail with 409 refresh_required; never buy. */
  options: { cachedOnly?: boolean } = {},
): Promise<T> {
  if (method === "GET" && jsonBody !== undefined) {
    throw new TypeError("GET requests cannot include a JSON body");
  }
  const requestBody =
    method !== "GET" && jsonBody !== undefined
      ? JSON.stringify(jsonBody)
      : undefined;
  const idempotency =
    method === "POST" ? await postIdempotencyKey(path, requestBody) : undefined;
  const response = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: {
      Accept: "application/json",
      ...(idempotency ? { "Idempotency-Key": idempotency.key } : {}),
      ...(options.cachedOnly ? { "X-Cached-Only": "1" } : {}),
      ...(requestBody === undefined
        ? {}
        : { "Content-Type": "application/json" }),
    },
    ...(requestBody === undefined ? {} : { body: requestBody }),
  });
  // Credits are charged even when the answer then fails to parse.
  announceCreditsUsed(response);
  // A proxy error page or an empty body is not JSON: treat it as no body.
  const body: unknown = await response.json().catch(() => undefined);

  if (!response.ok) {
    const requestId =
      response.headers.get("X-Request-Id")?.slice(0, 128) || undefined;
    if (typeof window !== "undefined" && !path.startsWith("/api/v1/support/")) {
      recentFailure = { pagePath: window.location.pathname, requestId };
    }
    const parsed = errorBodySchema.safeParse(body);
    const code = parsed.success ? parsed.data.error.code : "unknown";
    if (idempotency && response.status < 500 && code !== "duplicate_request") {
      pendingPostKeys.delete(idempotency.scope);
    }
    throw new ApiError(
      response.status,
      code,
      messageForStatus(response.status, code, parsed.data?.error.message),
      requestId,
    );
  }

  const parsed = schema.safeParse(body);
  if (!parsed.success) {
    throw new ApiError(
      0,
      "invalid_response",
      "We got an unexpected answer from the server. Reload the page and try again.",
    );
  }
  if (idempotency) pendingPostKeys.delete(idempotency.scope);
  return parsed.data;
}

/**
 * Retry network failures and 5xx twice. A 4xx or a response that breaks the
 * contract fails the same way on every retry.
 */
export function shouldRetryApiError(failureCount: number, error: unknown) {
  const retryable = !(error instanceof ApiError) || error.status >= 500;
  return retryable && failureCount < 2;
}
