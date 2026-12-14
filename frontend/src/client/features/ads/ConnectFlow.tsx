import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";
import { Badge } from "@/client/components/ui/badge";
import { Button } from "@/client/components/ui/button";
import { accountList, adsRequest, type AccountChoice } from "./adsApi";
import { AdsFailure } from "./AdsFailure";

const card = "rounded-xl border bg-card p-5 shadow-sm";

/**
 * Two clicks to connect: sign in with Google, then choose the account that
 * pays for the ads. Listing the accounts asks Google (1 request plus one per
 * account), so it only runs on the button.
 */
export function ConnectFlow({
  projectId,
  grant,
  onSignIn,
  signingIn,
  signInError,
  onConnected,
}: {
  projectId: string;
  grant?: string;
  onSignIn: () => void;
  signingIn: boolean;
  signInError: Error | null;
  onConnected: () => void;
}) {
  const [picked, setPicked] = useState<AccountChoice>();
  const [client, setClient] = useState("");
  const list = useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/accounts", accountList, { grant }),
    retry: false,
  });
  const connect = useMutation({
    mutationFn: () =>
      adsRequest(projectId, "/connect", z.object({ id: z.string() }), {
        grant,
        customer: picked?.manager ? client : picked?.id,
        manager: picked?.manager ? picked.id : undefined,
      }),
    retry: false,
    onSuccess: onConnected,
  });
  const ready = picked && (!picked.manager || /^\d{10}$/.test(client));
  return (
    <section className={card} aria-labelledby="ads-connect">
      <h2 id="ads-connect" className="text-lg font-semibold">
        Connect your Google Ads account
      </h2>
      <ol className="mt-3 space-y-5 text-sm">
        <li className="space-y-2">
          <p className="font-medium">1. Sign in with Google</p>
          {grant ? (
            <p className="text-muted-foreground">
              Signed in. Use the button again only to switch Google user.
            </p>
          ) : (
            <p className="text-muted-foreground">
              Use the Google user that can open the Google Ads account paying
              for this project's ads.
            </p>
          )}
          <Button
            type="button"
            variant={grant ? "outline" : "default"}
            onClick={onSignIn}
            disabled={signingIn}
          >
            Sign in with Google
          </Button>
          <AdsFailure error={signInError} />
        </li>
        {grant ? (
          <li className="space-y-3">
            <p className="font-medium">2. Choose the ad account</p>
            <Button
              type="button"
              variant="outline"
              onClick={() => list.mutate()}
              disabled={list.isPending}
            >
              {list.isPending ? "Looking…" : "Find my ad accounts"}
            </Button>
            <AdsFailure error={list.error} onReconnect={onSignIn} />
            {list.data && list.data.accounts.length === 0 ? (
              <p>No ad account is open to this Google user.</p>
            ) : null}
            <ul className="grid gap-2 md:grid-cols-2">
              {list.data?.accounts.map((item) => (
                <li key={item.id}>
                  <label
                    className={
                      "flex cursor-pointer items-start gap-3 rounded-lg border p-3 " +
                      (picked?.id === item.id
                        ? "border-primary bg-primary/5"
                        : "")
                    }
                  >
                    <input
                      type="radio"
                      name="ad-account"
                      className="mt-1"
                      checked={picked?.id === item.id}
                      onChange={() => setPicked(item)}
                    />
                    <span className="space-y-0.5">
                      <span className="block font-medium">
                        {item.descriptiveName || "Ad account"}
                      </span>
                      <span className="block text-muted-foreground">
                        {item.id}
                        {item.currencyCode ? ` · ${item.currencyCode}` : ""}
                        {item.timeZone ? ` · ${item.timeZone}` : ""}
                      </span>
                      <span className="flex gap-1">
                        {item.testAccount ? (
                          <Badge variant="info">Test account</Badge>
                        ) : null}
                        {item.manager ? (
                          <Badge variant="secondary">Manager account</Badge>
                        ) : null}
                      </span>
                    </span>
                  </label>
                </li>
              ))}
            </ul>
            {picked?.manager ? (
              <label className="block max-w-sm space-y-1">
                <span>Client ad account ID under this manager</span>
                <input
                  className="block w-full rounded-lg border bg-background px-3 py-2"
                  inputMode="numeric"
                  maxLength={10}
                  value={client}
                  onChange={(event) => setClient(event.target.value)}
                />
              </label>
            ) : null}
            {ready ? (
              <Button
                type="button"
                onClick={() => connect.mutate()}
                disabled={connect.isPending}
              >
                Connect this account
              </Button>
            ) : null}
            <AdsFailure error={connect.error} onReconnect={onSignIn} />
          </li>
        ) : null}
      </ol>
    </section>
  );
}
