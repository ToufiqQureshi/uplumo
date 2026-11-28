import { z } from "zod";
import { apiRequest } from "@/client/lib/uplumoApi";
import type { GoogleLinkProvider } from "@/shared/google-link";

const authorizationSchema = z.object({ url: z.url() });

/** `writeAccess` (Search Console only) adds the sitemap-submit scope to the
 *  grant the user already has. The default connection stays read-only. */
export function startGoogleOAuth(
  provider: GoogleLinkProvider,
  callbackURL: string,
  writeAccess = false,
) {
  return apiRequest(
    `/api/v1/google/oauth/${provider}/start`,
    authorizationSchema,
    "POST",
    writeAccess ? { callbackURL, writeAccess: true } : { callbackURL },
  );
}
