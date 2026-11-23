import { useQuery } from "@tanstack/react-query";
import { Link, createFileRoute } from "@tanstack/react-router";
import { QueryError } from "@/client/components/QueryState";
import { SkeletonPage } from "@/client/components/SkeletonPresets";
import { Button } from "@/client/components/ui/button";
import {
  formatAmount,
  formatPaidOn,
  receiptQueryOptions,
} from "@/client/features/billing/receipts/receiptsApi";
import { SUPPORT_EMAIL } from "@/client/lib/support";

export const Route = createFileRoute("/_app/billing_/receipts/$paymentId")({
  component: ReceiptPage,
});

// Printing shows only the receipt sheet, without the app around it. A zero
// page margin also drops the browser's date, title and URL from the PDF.
const printCss = `@page { size: A4; margin: 0; }
@media print {
  body * { visibility: hidden; }
  #receipt, #receipt * { visibility: visible; }
  #receipt { position: absolute; inset: 0 auto auto 0; width: 100%; border-radius: 0; box-shadow: none; }
  #receipt { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  #receipt-sheet { padding: 16mm 18mm; }
}`;

function ReceiptPage() {
  const { paymentId } = Route.useParams();
  const receipt = useQuery(receiptQueryOptions(paymentId));

  if (receipt.isPending) return <SkeletonPage />;
  if (receipt.isError)
    return (
      <div className="mx-auto max-w-2xl space-y-4 px-4 py-6">
        <QueryError
          error={receipt.error}
          fallback="We couldn't load this receipt."
          onRetry={() => void receipt.refetch()}
          isRetrying={receipt.isFetching}
        />
        <Button variant="ghost" render={<Link to="/billing" />}>
          Back to billing
        </Button>
      </div>
    );

  const r = receipt.data;
  const b = r.billedTo;
  const paidOn = formatPaidOn(r.paidAt);
  const amount = formatAmount(r.amount, r.currency);
  return (
    <div className="mx-auto max-w-3xl space-y-4 px-4 py-6 pb-24">
      <style>{printCss}</style>
      <div className="flex flex-wrap justify-between gap-2">
        <Button variant="ghost" render={<Link to="/billing" />}>
          Back to billing
        </Button>
        <Button onClick={() => window.print()}>Download PDF</Button>
      </div>
      {!b.name ? (
        <p className="text-sm text-muted-foreground">
          Add your name or company and address under Billing details on the
          billing page to show them on this receipt.
        </p>
      ) : null}
      <article
        id="receipt"
        className="overflow-hidden rounded-md bg-white text-sm text-neutral-900 shadow"
      >
        <div className="h-1 bg-neutral-900" />
        <div id="receipt-sheet" className="space-y-10 p-6 sm:p-12">
          <header className="flex items-start justify-between gap-4">
            <div className="space-y-4">
              <h1 className="text-3xl font-semibold tracking-tight">Receipt</h1>
              <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1">
                <dt className="text-neutral-500">Receipt number</dt>
                <dd className="font-medium">{r.receiptNo}</dd>
                <dt className="text-neutral-500">Date paid</dt>
                <dd>{paidOn}</dd>
                <dt className="text-neutral-500">Payment method</dt>
                <dd>Razorpay</dd>
                <dt className="text-neutral-500">Payment ID</dt>
                <dd className="font-mono text-xs leading-5 break-all">
                  {r.paymentId}
                </dd>
              </dl>
            </div>
            <img src="/logo.svg" alt="Uplumo" className="size-12" />
          </header>

          <section className="grid grid-cols-2 gap-6">
            <div>
              <p className="font-semibold">Uplumo</p>
              <p>uplumo.com</p>
              <p>{SUPPORT_EMAIL}</p>
            </div>
            {b.name ? (
              <div>
                <p className="font-semibold">Bill to</p>
                <p>{b.name}</p>
                {b.address ? (
                  <p className="whitespace-pre-line">{b.address}</p>
                ) : null}
                {b.country ? <p>{b.country}</p> : null}
                {b.taxId ? (
                  <p>
                    Tax ID: <span className="font-mono">{b.taxId}</span>
                  </p>
                ) : null}
              </div>
            ) : null}
          </section>

          <section className="space-y-2">
            <p className="text-2xl font-semibold tabular-nums">
              {amount} paid on {paidOn}
            </p>
            <p className="text-neutral-600">Thank you for your business!</p>
          </section>

          <section>
            <table className="w-full tabular-nums">
              <thead>
                <tr className="border-b border-neutral-900 text-left text-xs text-neutral-500">
                  <th className="pb-2 font-normal">Description</th>
                  <th className="w-16 pb-2 text-right font-normal">Qty</th>
                  <th className="w-28 pb-2 text-right font-normal">
                    Unit price
                  </th>
                  <th className="w-28 pb-2 text-right font-normal">Amount</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td className="py-3 font-medium">{r.item}</td>
                  <td className="py-3 text-right">1</td>
                  <td className="py-3 text-right">{amount}</td>
                  <td className="py-3 text-right">{amount}</td>
                </tr>
              </tbody>
            </table>
            <dl className="ml-auto w-full max-w-xs tabular-nums [&>div]:flex [&>div]:justify-between [&>div]:border-t [&>div]:border-neutral-200 [&>div]:py-2">
              <div>
                <dt>Subtotal</dt>
                <dd>{amount}</dd>
              </div>
              <div>
                <dt>Total</dt>
                <dd>{amount}</dd>
              </div>
              <div className="font-semibold">
                <dt>Amount paid</dt>
                <dd>{amount}</dd>
              </div>
              {r.refunded > 0 ? (
                <>
                  <div>
                    <dt>Refunded</dt>
                    <dd>−{formatAmount(r.refunded, r.currency)}</dd>
                  </div>
                  <div className="font-semibold">
                    <dt>Net amount</dt>
                    <dd>{formatAmount(r.amount - r.refunded, r.currency)}</dd>
                  </div>
                </>
              ) : null}
            </dl>
          </section>

          <footer className="space-y-4 border-t border-neutral-200 pt-6 text-xs text-neutral-500">
            <div className="space-y-1">
              {r.currency === "INR" ? (
                <p>
                  This is a payment receipt, not a tax invoice. The supplier is
                  not registered under GST, so no GST has been charged.
                </p>
              ) : null}
              <p>
                This is a computer-generated receipt and does not need a
                signature. Questions? Write to {SUPPORT_EMAIL}.
              </p>
            </div>
            <p className="text-neutral-900">
              {r.receiptNo} · {amount} paid on {paidOn}
            </p>
          </footer>
        </div>
      </article>
    </div>
  );
}
