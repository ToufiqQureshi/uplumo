function host(value: string | null | undefined) {
  if (!value?.trim()) return null;
  try {
    const raw = value.trim();
    const url = new URL(raw.includes("://") ? raw : `https://${raw}`);
    if (url.protocol !== "https:" && url.protocol !== "http:") return null;
    return url.hostname
      .toLowerCase()
      .replace(/^www\./, "")
      .replace(/\.$/, "");
  } catch {
    return null;
  }
}

export function siteFixTarget(
  projectDomain: string | null | undefined,
  siteUrl: string,
  siteName: string,
  siteId: string,
) {
  const projectHost = host(projectDomain);
  const connectedHost = host(siteUrl);
  return {
    label: siteUrl || siteName || siteId,
    matches: projectHost !== null && projectHost === connectedHost,
  };
}
