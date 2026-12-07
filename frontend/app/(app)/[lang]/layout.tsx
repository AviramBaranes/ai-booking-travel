import "@/app/globals.css";
import type { Metadata } from "next";
import localFont from "next/font/local";
import { notFound } from "next/navigation";
import { Toaster } from "@/components/ui/sonner";
import { setRequestLocale } from "next-intl/server";
import { WhatsAppButton } from "./_components/WhatsAppButton";
import { GoogleAdsTag } from "./_components/GoogleAdsTag";
import { MetaPixel } from "./_components/MetaPixel";
import { CookieNotice } from "./_components/cookieNotice/CookieNotice";
import { IS_INDEXABLE, SITE_NAME, SITE_URL } from "@/shared/seo/site";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await params;

  return {
    // Without this, relative OpenGraph/Twitter image URLs resolve to nothing
    // and every share preview breaks.
    metadataBase: new URL(SITE_URL),
    title: { default: SITE_NAME, template: `%s | ${SITE_NAME}` },
    openGraph: {
      siteName: SITE_NAME,
      type: "website",
      locale: lang === "he" ? "he_IL" : "en_US",
    },
    twitter: { card: "summary_large_image" },
    // Belt-and-braces with robots.txt: keeps stage and previews out of the
    // index even if a crawler reaches them without reading robots.txt.
    robots: { index: IS_INDEXABLE, follow: IS_INDEXABLE },
  };
}

const polin = localFont({
  src: [
    { path: "../../fonts/Polin-Regular.otf", weight: "400" },
    { path: "../../fonts/Polin-Semibold.otf", weight: "600" },
    { path: "../../fonts/Polin-Bold.otf", weight: "700" },
    { path: "../../fonts/Polin-Black.otf", weight: "900" },
  ],
  variable: "--font-polin",
  display: "swap",
});

export default async function LangRootLayout({
  children,
  params,
}: Readonly<{
  children: React.ReactNode;
  params: Promise<{ lang: string }>;
}>) {
  const { lang } = await params;

  if (!["he", "en"].includes(lang)) {
    notFound();
  }

  setRequestLocale(lang);

  return (
    <html
      lang={lang}
      dir={lang === "he" ? "rtl" : "ltr"}
      className={`h-full antialiased ${polin.variable}`}
    >
      <body className={`min-h-full flex flex-col`}>
        {children}
        <WhatsAppButton lang={lang} />
        <CookieNotice lang={lang} />
        <Toaster />
        <GoogleAdsTag />
        <MetaPixel />
      </body>
    </html>
  );
}
