import { useQuery } from "@tanstack/react-query";
import { Link, createFileRoute } from "@tanstack/react-router";
import { QueryError } from "@/client/components/QueryState";
import { SkeletonPage } from "@/client/components/SkeletonPresets";
import { Button } from "@/client/components/ui/button";
import {
  formatAmount,
  formatPaidOn,
  receiptQueryOptions,
  refundStatus,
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
  #receipt { position: absolute; inset: 0 auto auto 0; width: 100%; padding: 18mm; border-radius: 0; box-shadow: none; }
  #receipt { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
}`;

const label =
  "text-[11px] font-medium uppercase tracking-wider text-neutral-500";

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
  const status = refundStatus(r);
  const total = formatAmount(r.amount - r.refunded, r.currency);
  return (
    <div className="mx-auto max-w-2xl space-y-4 px-4 py-6 pb-24">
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
        <div className="h-1.5 bg-[#C6FF3D]" />
        <div className="space-y-8 p-6 sm:p-10">
          <header className="flex flex-wrap items-start justify-between gap-4">
            <div className="flex items-center gap-2.5">
              <img src="/logo.svg" alt="" className="size-9" />
              <span className="text-xl font-semibold tracking-tight">
                Uplumo
              </span>
            </div>
            <div className="text-right">
              <p className="text-lg font-semibold">Payment receipt</p>
              <p className="font-mono text-xs text-neutral-500">
                {r.receiptNo}
              </p>
            </div>
          </header>

          <section className="flex flex-wrap items-end justify-between gap-4 rounded-md bg-neutral-50 p-5">
            <div>
              <p className={label}>
                {r.refunded > 0 ? "Amount after refund" : "Amount paid"}
              </p>
              <p className="mt-1 text-3xl font-semibold tabular-nums">
                {total}
              </p>
            </div>
            <span
              className={`rounded-full px-3 py-1 text-xs font-semibold uppercase tracking-wider ${
                status === "Paid"
                  ? "bg-emerald-100 text-emerald-800"
                  : "bg-amber-100 text-amber-800"
              }`}
            >
              {status}
            </span>
          </section>

          <section className="grid gap-6 sm:grid-cols-2">
            <div>
              <p className={`mb-1.5 ${label}`}>From</p>
              <p className="font-semibold">Uplumo</p>
              <p>uplumo.com</p>
              <p>{SUPPORT_EMAIL}</p>
            </div>
            {b.name ? (
              <div>
                <p className={`mb-1.5 ${label}`}>Billed to</p>
                <p className="font-semibold">{b.name}</p>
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

          <dl className="grid gap-4 border-y border-neutral-200 py-4 sm:grid-cols-3">
            <div>
              <dt className={label}>Paid on</dt>
              <dd className="mt-0.5">{formatPaidOn(r.paidAt)}</dd>
            </div>
            <div>
              <dt className={label}>Payment method</dt>
              <dd className="mt-0.5">Razorpay</dd>
            </div>
            <div>
              <dt className={label}>Payment ID</dt>
              <dd className="mt-0.5 font-mono break-all">{r.paymentId}</dd>
            </div>
          </dl>

          <table className="w-full">
            <thead>
              <tr className="border-b border-neutral-900 text-left">
                <th className={`pb-2 ${label}`}>Description</th>
                <th className={`pb-2 text-right ${label}`}>Amount</th>
              </tr>
            </thead>
            <tbody>
              <tr className="border-b border-neutral-200">
                <td className="py-3">{r.item}</td>
                <td className="py-3 text-right tabular-nums">
                  {formatAmount(r.amount, r.currency)}
                </td>
              </tr>
            </tbody>
          </table>

          <dl className="ml-auto w-full max-w-64 space-y-2 tabular-nums">
            <div className="flex justify-between">
              <dt className="text-neutral-500">Subtotal</dt>
              <dd>{formatAmount(r.amount, r.currency)}</dd>
            </div>
            {r.refunded > 0 ? (
              <div className="flex justify-between">
                <dt className="text-neutral-500">Refunded</dt>
                <dd>−{formatAmount(r.refunded, r.currency)}</dd>
              </div>
            ) : null}
            <div className="flex justify-between border-t border-neutral-900 pt-2 text-base font-semibold">
              <dt>Total paid</dt>
              <dd>{total}</dd>
            </div>
          </dl>

          <footer className="space-y-1 border-t border-neutral-200 pt-4 text-xs text-neutral-500">
            {r.currency === "INR" ? (
              <p>
                This is a payment receipt, not a tax invoice. The supplier is
                not registered under GST, so no GST has been charged.
              </p>
            ) : null}
            <p>
              This is a computer-generated receipt and does not need a
              signature.
            </p>
            <p>
              Thank you for your payment. Questions about this receipt? Write to{" "}
              {SUPPORT_EMAIL}.
            </p>
          </footer>
        </div>
      </article>
    </div>
  );
}
