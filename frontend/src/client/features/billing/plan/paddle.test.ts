// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type Listener = (event: { name: string }) => void;

/** A Paddle.js stand-in: `script` plays the customer's actions once opened. */
function installPaddle(script: (emit: Listener) => void) {
  let callback: Listener | null = null;
  const paddle = {
    Initialize: vi.fn((options: { eventCallback: Listener }) => {
      callback = options.eventCallback;
    }),
    Checkout: {
      open: vi.fn(() => script((event) => callback?.(event))),
      close: vi.fn(),
    },
  };
  Object.assign(window, { Paddle: paddle });
  return paddle;
}

const session = { transactionId: "txn_fake", clientToken: "test_token" };

describe("openPaddleCheckout", () => {
  beforeEach(() => {
    vi.resetModules();
  });
  afterEach(() => {
    delete window.Paddle;
  });

  it("reports a completed payment and closes the window", async () => {
    const paddle = installPaddle((emit) =>
      emit({ name: "checkout.completed" }),
    );
    const { openPaddleCheckout } = await import("./paddle");
    await expect(openPaddleCheckout(session)).resolves.toEqual({
      status: "paid",
    });
    expect(paddle.Initialize).toHaveBeenCalledWith(
      expect.objectContaining({ token: "test_token" }),
    );
    expect(paddle.Checkout.open).toHaveBeenCalledWith(
      expect.objectContaining({ transactionId: "txn_fake" }),
    );
    expect(paddle.Checkout.close).toHaveBeenCalled();
  });

  it("reports a window closed without paying", async () => {
    installPaddle((emit) => emit({ name: "checkout.closed" }));
    const { openPaddleCheckout } = await import("./paddle");
    await expect(openPaddleCheckout(session)).resolves.toEqual({
      status: "closed",
    });
  });

  it("reports a failure only when the customer then closes the window", async () => {
    installPaddle((emit) => {
      emit({ name: "checkout.payment.failed" });
      emit({ name: "checkout.closed" });
    });
    const { openPaddleCheckout } = await import("./paddle");
    await expect(openPaddleCheckout(session)).resolves.toMatchObject({
      status: "failed",
    });
  });

  it("reports a checkout that could not run instead of waiting forever", async () => {
    const paddle = installPaddle((emit) => emit({ name: "checkout.error" }));
    const { openPaddleCheckout } = await import("./paddle");
    await expect(openPaddleCheckout(session)).resolves.toMatchObject({
      status: "failed",
    });
    expect(paddle.Checkout.close).toHaveBeenCalled();
  });

  it("a retry that succeeds after a failure is paid", async () => {
    installPaddle((emit) => {
      emit({ name: "checkout.payment.failed" });
      emit({ name: "checkout.completed" });
    });
    const { openPaddleCheckout } = await import("./paddle");
    await expect(openPaddleCheckout(session)).resolves.toEqual({
      status: "paid",
    });
  });

  it("initializes Paddle.js once for every checkout", async () => {
    const paddle = installPaddle((emit) => emit({ name: "checkout.closed" }));
    const { openPaddleCheckout } = await import("./paddle");
    await openPaddleCheckout(session);
    await openPaddleCheckout(session);
    expect(paddle.Initialize).toHaveBeenCalledTimes(1);
    expect(paddle.Checkout.open).toHaveBeenCalledTimes(2);
  });
});

describe("openPaddleLinkCheckout", () => {
  afterEach(() => {
    delete window.Paddle;
    window.history.replaceState(null, "", "/");
  });

  it("starts Paddle.js only for a Paddle email link", async () => {
    vi.resetModules();
    const paddle = installPaddle(() => {});
    const { openPaddleLinkCheckout } = await import("./paddle");
    openPaddleLinkCheckout("test_token");
    expect(paddle.Initialize).not.toHaveBeenCalled();
    window.history.replaceState(null, "", "/billing/plan?_ptxn=txn_1");
    openPaddleLinkCheckout("");
    expect(paddle.Initialize).not.toHaveBeenCalled();
    openPaddleLinkCheckout("test_token");
    await Promise.resolve();
    expect(paddle.Initialize).toHaveBeenCalledTimes(1);
  });
});
