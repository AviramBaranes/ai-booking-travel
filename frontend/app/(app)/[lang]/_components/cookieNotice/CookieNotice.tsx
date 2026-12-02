import { getCachedPayload } from "@/shared/server/cms";
import { CookieNoticeBanner } from "./CookieNoticeBanner";

async function getCookieNoticeContent(lang: string) {
  const payload = await getCachedPayload();
  const settings = await payload.findGlobal({
    slug: "site-settings",
    locale: lang === "en" ? "en" : "he",
    draft: false,
    depth: 1,
    select: {
      cookieNoticeText: true,
      cookieNoticeLinkLabel: true,
      cookieNoticeLinkPage: true,
      cookieNoticeCloseLabel: true,
    },
  });

  return settings;
}

export async function CookieNotice({ lang }: { lang: string }) {
  // Every page renders this layout, so a failure here (e.g. the columns not
  // yet added in Neon) must hide the notice rather than break the site.
  const settings = await getCookieNoticeContent(lang).catch((err) => {
    console.error("cookie notice: failed to load site settings", err);
    return null;
  });

  const text = settings?.cookieNoticeText?.trim();
  if (!text) return null;

  const page = settings?.cookieNoticeLinkPage;
  const slug = typeof page === "object" ? page?.slug : null;

  return (
    <CookieNoticeBanner
      text={text}
      linkLabel={settings?.cookieNoticeLinkLabel ?? undefined}
      linkHref={slug ? `/${lang}/${slug}` : undefined}
      closeLabel={settings?.cookieNoticeCloseLabel?.trim() || undefined}
    />
  );
}
