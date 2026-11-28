import {
  beforeEach,
  describe,
  expect,
  it,
  vi,
  type MockInstance,
} from "vitest";
import { z } from "zod";
import {
  ApiError,
  apiRequest,
  getRecentApiFailure,
  onCreditsUsed,
  shouldRetryApiError,
} from "./uplumoApi";

const schema = z.object({ plan: z.enum(["free", "pro"]) });

it("keeps only the originating page path and server request ID for support", async () => {
  vi.stubGlobal("window", {
    location: {
      pathname: "/billing",
      search: "?token=private",
      hash: "#secret",
    },
  });
  const failed = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(
      Response.json(
        { error: { code: "internal", message: "Unavailable" } },
        { status: 500, headers: { "X-Request-Id": "request-123" } },
      ),
    );
  try {
    await expect(
      apiRequest("/api/v1/billing/usage", schema),
    ).rejects.toMatchObject({ requestId: "request-123" });
    expect(getRecentApiFailure()).toEqual({
      pagePath: "/billing",
      requestId: "request-123",
    });
    failed.mockResolvedValue(
      Response.json(
        { error: { code: "internal", message: "Unavailable" } },
        { status: 500, headers: { "X-Request-Id": "support-retry" } },
      ),
    );
    await expect(
      apiRequest("/api/v1/support/reports", schema),
    ).rejects.toBeInstanceOf(ApiError);
    expect(getRecentApiFailure()?.requestId).toBe("request-123");
  } finally {
    vi.unstubAllGlobals();
  }
});
// restoreMocks undoes the spy after each test, so each test spies again.
let fetchMock: MockInstance<typeof fetch>;

function respond(status: number, body: string) {
  fetchMock.mockResolvedValue(
    new Response(body, {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

function errorBody(code: string, message: string) {
  return JSON.stringify({ error: { code, message } });
}

async function rejection(promise: Promise<unknown>): Promise<ApiError> {
  const error = await promise.catch((reason: unknown) => reason);
  if (!(error instanceof ApiError)) {
    throw new Error(`expected an ApiError, got ${String(error)}`);
  }
  return error;
}

describe("apiRequest", () => {
  beforeEach(() => {
    fetchMock = vi.spyOn(globalThis, "fetch");
    respond(200, JSON.stringify({ plan: "pro" }));
  });

  it("returns the validated body and sends the session cookie", async () => {
    await expect(apiRequest("/api/v1/billing/status", schema)).resolves.toEqual(
      { plan: "pro" },
    );
    expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({
      credentials: "same-origin",
    });
  });

  it("sends JSON bodies with POST and omits them for GET", async () => {
    await apiRequest("/api/v1/test", schema, "POST", { enabled: true });
    expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({
      method: "POST",
      body: JSON.stringify({ enabled: true }),
    });
    expect(
      new Headers(fetchMock.mock.calls[0]?.[1]?.headers).get("Idempotency-Key"),
    ).toMatch(/.+/u);
  });

  it("asks for cached data only when the customer did not ask to buy", async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(Response.json({ plan: "pro" })),
    );
    await apiRequest("/api/v1/test", schema, "POST", {}, { cachedOnly: true });
    await apiRequest("/api/v1/test", schema, "POST", {});
    const header = (call: number) =>
      new Headers(fetchMock.mock.calls[call]?.[1]?.headers).get(
        "X-Cached-Only",
      );
    expect(header(0)).toBe("1");
    expect(header(1)).toBeNull();
  });

  it("reuses POST keys after failures and rotates them after success", async () => {
    fetchMock
      .mockResolvedValueOnce(
        Response.json(
          { error: { code: "internal", message: "Try again." } },
          { status: 500 },
        ),
      )
      .mockResolvedValueOnce(
        Response.json(
          {
            error: {
              code: "duplicate_request",
              message: "Already submitted.",
            },
          },
          { status: 409 },
        ),
      )
      .mockResolvedValueOnce(Response.json({ plan: "pro" }))
      .mockResolvedValueOnce(Response.json({ plan: "pro" }));
    const post = () => apiRequest("/api/v1/paid", schema, "POST", { q: "x" });

    await expect(post()).rejects.toMatchObject({ status: 500 });
    await expect(post()).rejects.toMatchObject({ status: 409 });
    await post();
    await post();

    const keys = fetchMock.mock.calls.map(([, init]) =>
      new Headers(init?.headers).get("Idempotency-Key"),
    );
    expect(keys[0]).toBe(keys[1]);
    expect(keys[1]).toBe(keys[2]);
    expect(keys[3]).not.toBe(keys[2]);
  });

  it("rejects a GET with a JSON body before fetching", async () => {
    await expect(
      apiRequest("/api/v1/test", schema, "GET", { enabled: true }),
    ).rejects.toThrow("GET requests cannot include a JSON body");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("retains a paid POST key until its successful body validates", async () => {
    fetchMock
      .mockResolvedValueOnce(Response.json({ plan: "unknown" }))
      .mockResolvedValueOnce(Response.json({ plan: "pro" }))
      .mockResolvedValueOnce(Response.json({ plan: "pro" }));
    const post = () =>
      apiRequest("/api/v1/paid-malformed", schema, "POST", { q: "x" });
    await expect(post()).rejects.toMatchObject({ code: "invalid_response" });
    await post();
    await post();
    const keys = fetchMock.mock.calls.map(([, init]) =>
      new Headers(init?.headers).get("Idempotency-Key"),
    );
    expect(keys[0]).toBe(keys[1]);
    expect(keys[2]).not.toBe(keys[1]);
  });

  it("rejects a 200 whose body breaks the contract", async () => {
    respond(200, JSON.stringify({ plan: "enterprise" }));
    const error = await rejection(apiRequest("/x", schema));
    expect(error.code).toBe("invalid_response");
  });

  it.each([
    {
      name: "a 404 shows the server's message",
      status: 404,
      body: errorBody("not_found", "Project not found."),
      code: "not_found",
      message: "Project not found.",
    },
    {
      name: "a 401 asks the user to sign in, whatever the server says",
      status: 401,
      body: errorBody("unauthenticated", "missing session cookie"),
      code: "unauthenticated",
      message: "Your session has ended. Sign in again.",
    },
    {
      name: "a 401 Search Console reconnect keeps the server's message",
      status: 401,
      body: errorBody(
        "gsc_reconnect_required",
        "The Search Console connection has expired or was revoked.",
      ),
      code: "gsc_reconnect_required",
      message: "The Search Console connection has expired or was revoked.",
    },
    {
      name: "a 401 Analytics reconnect keeps the server's message",
      status: 401,
      body: errorBody(
        "ga4_reconnect_required",
        "The Google Analytics connection has expired or was revoked.",
      ),
      code: "ga4_reconnect_required",
      message: "The Google Analytics connection has expired or was revoked.",
    },
    {
      name: "a 502 Analytics reconnect is not hidden as a server fault",
      status: 502,
      body: errorBody(
        "ga4_reconnect_required",
        "The Google Analytics connection has expired or was revoked.",
      ),
      code: "ga4_reconnect_required",
      message: "The Google Analytics connection has expired or was revoked.",
    },
    {
      name: "a 403 lost property access keeps the server's message",
      status: 403,
      body: errorBody(
        "gsc_property_access",
        "Your Google account no longer has access to this Search Console property.",
      ),
      code: "gsc_property_access",
      message:
        "Your Google account no longer has access to this Search Console property.",
    },
    {
      name: "a 429 asks the user to wait",
      status: 429,
      body: errorBody("rate_limited", "slow down"),
      code: "rate_limited",
      message: "Too many requests. Wait a minute and try again.",
    },
    {
      name: "a 500 hides server internals",
      status: 500,
      body: errorBody("internal", "pq: relation does not exist"),
      code: "internal",
      message: "Something went wrong on our side. Try again.",
    },
    {
      name: "a 503 usage pause keeps its customer message",
      status: 503,
      body: errorBody("usage_paused", "Live data is paused for a short while."),
      code: "usage_paused",
      message: "Live data is paused for a short while.",
    },
    {
      name: "a 429 daily credit limit keeps its customer message",
      status: 429,
      body: errorBody("daily_credit_limit", "You have used today's share."),
      code: "daily_credit_limit",
      message: "You have used today's share.",
    },
    {
      name: "a 402 out-of-credits keeps its customer message",
      status: 402,
      body: errorBody(
        "insufficient_credits",
        "You have used this month's credits.",
      ),
      code: "insufficient_credits",
      message: "You have used this month's credits.",
    },
    {
      name: "a 502 data provider outage says the data is unavailable",
      status: 502,
      body: errorBody(
        "provider_error",
        "Keyword data is temporarily unavailable. Please try again.",
      ),
      code: "provider_error",
      message: "Keyword data is temporarily unavailable. Please try again.",
    },
    {
      name: "a 502 HTML page from a proxy still becomes an ApiError",
      status: 502,
      body: "<html>Bad gateway</html>",
      code: "unknown",
      message: "Something went wrong on our side. Try again.",
    },
    {
      name: "a 400 with an empty message falls back to generic text",
      status: 400,
      body: errorBody("bad_request", ""),
      code: "bad_request",
      message: "The request failed. Try again.",
    },
  ])("$name", async ({ status, body, code, message }) => {
    respond(status, body);
    const error = await rejection(apiRequest("/x", schema));
    expect(error).toMatchObject({ status, code, message });
  });
});

describe("shouldRetryApiError", () => {
  it.each([
    { error: new TypeError("Failed to fetch"), failures: 0, retry: true },
    { error: new TypeError("Failed to fetch"), failures: 2, retry: false },
    { error: new ApiError(503, "unavailable", "x"), failures: 1, retry: true },
    {
      error: new ApiError(401, "unauthenticated", "x"),
      failures: 0,
      retry: false,
    },
    {
      error: new ApiError(429, "rate_limited", "x"),
      failures: 0,
      retry: false,
    },
    {
      error: new ApiError(0, "invalid_response", "x"),
      failures: 0,
      retry: false,
    },
  ])(
    "$error.message after $failures failures -> $retry",
    ({ error, failures, retry }) => {
      expect(shouldRetryApiError(failures, error)).toBe(retry);
    },
  );
});

describe("credits used", () => {
  beforeEach(() => {
    fetchMock = vi.spyOn(globalThis, "fetch");
  });

  function respondWithCredits(header: string | null) {
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ plan: "pro" }), {
        status: 200,
        headers: {
          "Content-Type": "application/json",
          ...(header === null ? {} : { "X-Credits-Used": header }),
        },
      }),
    );
  }

  it("tells listeners how many credits the request charged", async () => {
    const listener = vi.fn();
    const stop = onCreditsUsed(listener);
    respondWithCredits("63");
    await apiRequest("/api/v1/x", schema);
    stop();
    expect(listener).toHaveBeenCalledExactlyOnceWith(63);
  });

  it("stays quiet for a free request or a header that is not a whole number", async () => {
    const listener = vi.fn();
    const stop = onCreditsUsed(listener);
    for (const header of [null, "0", "-4", "1.5", "lots"]) {
      respondWithCredits(header);
      await apiRequest("/api/v1/x", schema);
    }
    stop();
    expect(listener).not.toHaveBeenCalled();
  });

  it("stops telling a listener that was removed", async () => {
    const listener = vi.fn();
    onCreditsUsed(listener)();
    respondWithCredits("10");
    await apiRequest("/api/v1/x", schema);
    expect(listener).not.toHaveBeenCalled();
  });
});
