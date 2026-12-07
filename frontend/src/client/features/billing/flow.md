# Billing (customer side): flow

The server picks the currency from the visitor's country (`checkoutCurrency`): India pays in rupees through Razorpay, everyone else in US dollars through Paddle, with tax added at checkout (dollar prices show "+ tax"). The checkout answer names its `provider`.

1. **Plan:** `plan/UpgradeButton.tsx` posts `/api/v1/billing/checkout` (`billing.CheckoutPlan`), which hands back the workspace's unpaid checkout for the same plan and currency, or creates one: a Razorpay subscription (`plan/razorpay.ts` opens Razorpay Checkout) or a Paddle transaction (`plan/paddle.ts` opens Paddle Checkout).
2. **Top-up / extra website:** `credits/TopUpsCard.tsx` posts `/api/v1/billing/topups/checkout`, which reuses a pending order or creates one (a Razorpay order or a Paddle transaction), then opens that provider's checkout.
3. Checkout ends in one of three outcomes (`CheckoutOutcome`):
   - `paid`: the provider's window reported success (Razorpay's handler, Paddle's `checkout.completed`). The plan button polls `/api/v1/billing/status` (`waitForPaidPlan`); the top-up card polls `/api/v1/billing/topups/{id}`. The grant itself comes only from the signed webhook (`/webhooks/razorpay` or `/webhooks/paddle`).
   - `failed`: at least one attempt failed and the customer closed the window without a successful retry. The button or card shows "Payment didn't go through" and **Try again**. On the plan button, billing status is refreshed once, so a late bank confirmation shows without a reload.
   - `closed`: closed before any attempt. Nothing is shown.
4. **Try again** repeats step 1 or 2. The server hands back the same unpaid subscription, order or transaction, so it never starts a second payable one.
5. **Paddle email links:** Paddle's emails (a failed renewal, a card to update) open `/billing/plan?_ptxn=...`; `BillingPlanPage` starts Paddle.js with `paddleClientToken` from the status, and Paddle opens that checkout.

## Paid calls per click

None to DataForSEO or OpenRouter. One provider create call at most (Razorpay subscription or order, or Paddle transaction), and none when an unpaid one is reused. A dollar checkout first reads the Paddle price to check it still equals the catalog. Razorpay and Paddle API calls are free; nothing is retried automatically (`retry: false`).

## Payments and receipts

1. The Billing page shows **Payments and receipts** to owners and admins (`receipts/PaymentsCard.tsx`) when the workspace has at least one Razorpay payment. It reads `GET /api/v1/billing/payments` (`billing.Service.Payments`) from `go_billing_payments`, newest first. Paddle payments are not listed: Paddle sells them as the merchant of record and emails its own invoice.
2. **View receipt** opens `/billing/receipts/$paymentId`, which reads `GET /api/v1/billing/payments/{id}/receipt`. A payment of another workspace answers 404. **Download PDF** opens the browser's print dialog; the print styles show only the receipt.
3. **Billing details** (name, address, country, tax ID) are read from `GET /api/v1/billing/details` and saved with `POST /api/v1/billing/details` into `go_billing_details`. Every receipt, old ones included, shows the current details.

Paid calls: none. Everything is read from Uplumo's own database; no provider is called.
