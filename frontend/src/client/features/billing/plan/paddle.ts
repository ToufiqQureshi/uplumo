import type { CheckoutOutcome } from "./razorpay";

const PADDLE_SCRIPT = "https://cdn.paddle.com/paddle/v2/paddle.js";

/** The part of a Paddle.js event we read. */
interface PaddleEvent {
  name?: string;
}

interface PaddleJs {
  Initialize: (options: {
    token: string;
    eventCallback: (event: PaddleEvent) => void;
  }) => void;
  Checkout: {
    open: (options: {
      transactionId: string;
      settings: {
        displayMode: "overlay";
        theme: "light";
        allowLogout: boolean;
      };
    }) => void;
    close: () => void;
  };
}

declare global {
  interface Window {
    Paddle?: PaddleJs;
  }
}

// Paddle.js is initialized once per page; its single event callback hands
// events to the checkout that is open now.
let initialized = false;
let onEvent: ((event: PaddleEvent) => void) | null = null;

function loadPaddle(token: string): Promise<PaddleJs> {
  const ready = (paddle: PaddleJs) => {
    if (!initialized) {
      paddle.Initialize({ token, eventCallback: (event) => onEvent?.(event) });
      initialized = true;
    }
    return paddle;
  };
  if (window.Paddle) return Promise.resolve(ready(window.Paddle));
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = PADDLE_SCRIPT;
    script.async = true;
    script.addEventListener("load", () => {
      if (window.Paddle) resolve(ready(window.Paddle));
      else reject(new Error("Paddle didn't start. Reload and try again."));
    });
    script.addEventListener("error", () => {
      // Drop the failed tag so the next attempt loads the script again.
      script.remove();
      reject(
        new Error(
          "Couldn't load Paddle. Check your connection or ad blocker and try again.",
        ),
      );
    });
    document.head.appendChild(script);
  });
}

/**
 * Opens Paddle Checkout for a transaction the server created at the catalog
 * price; Paddle adds tax for the customer's country. Paddle keeps its window
 * open after a failed attempt so the customer can retry there; a failure is
 * reported only if they then close it without paying. Browser success is
 * only a hint: the signed webhook grants the plan or pack.
 */
export async function openPaddleCheckout(session: {
  transactionId: string;
  clientToken: string;
}): Promise<CheckoutOutcome> {
  const paddle = await loadPaddle(session.clientToken);
  return new Promise((resolve) => {
    let failed = false;
    onEvent = (event) => {
      if (event.name === "checkout.payment.failed") failed = true;
      if (event.name === "checkout.error") {
        // The checkout could not open or run; nothing was paid.
        onEvent = null;
        resolve({
          status: "failed",
          reason: "Paddle couldn't open the checkout.",
        });
        paddle.Checkout.close();
      } else if (event.name === "checkout.completed") {
        onEvent = null;
        resolve({ status: "paid" });
        paddle.Checkout.close();
      } else if (event.name === "checkout.closed") {
        onEvent = null;
        resolve(
          failed
            ? { status: "failed", reason: "The payment was not completed." }
            : { status: "closed" },
        );
      }
    };
    paddle.Checkout.open({
      transactionId: session.transactionId,
      settings: { displayMode: "overlay", theme: "light", allowLogout: false },
    });
  });
}

/**
 * Paddle's emails (a renewal that failed, a card to update) link to the
 * billing page with `_ptxn`; Paddle.js opens that checkout by itself once
 * it is initialized.
 */
export function openPaddleLinkCheckout(clientToken: string): void {
  if (!clientToken) return;
  if (!new URLSearchParams(window.location.search).has("_ptxn")) return;
  void loadPaddle(clientToken).catch(() => {
    // The page still works; the customer can follow the email link again.
  });
}
