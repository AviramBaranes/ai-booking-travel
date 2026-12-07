"use client";

import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";
import {
  META_PIXEL_ENABLED,
  META_PIXEL_ID,
  trackPageView,
  trackWhatsAppClick,
} from "@/shared/analytics/metaPixel";

const WHATSAPP_HOSTS = ["wa.me", "api.whatsapp.com", "web.whatsapp.com"];

function isWhatsAppLink(target: EventTarget | null) {
  const link = target instanceof Element ? target.closest("a[href]") : null;
  if (!(link instanceof HTMLAnchorElement)) return false;
  return WHATSAPP_HOSTS.includes(link.hostname);
}

export function MetaPixel() {
  const pathname = usePathname();
  const lastPathname = useRef<string | null>(null);

  // Client-side navigations load no new page, so PageView is sent per path.
  useEffect(() => {
    if (lastPathname.current === pathname) return;
    lastPathname.current = pathname;
    trackPageView();
  }, [pathname]);

  // One listener for every WhatsApp link, including those written in the CMS.
  useEffect(() => {
    if (!META_PIXEL_ENABLED) return;
    const onClick = (e: MouseEvent) => {
      if (isWhatsAppLink(e.target)) trackWhatsAppClick();
    };
    document.addEventListener("click", onClick, true);
    return () => document.removeEventListener("click", onClick, true);
  }, []);

  if (!META_PIXEL_ENABLED) return null;

  return (
    <noscript>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        height="1"
        width="1"
        style={{ display: "none" }}
        alt=""
        src={`https://www.facebook.com/tr?id=${META_PIXEL_ID}&ev=PageView&noscript=1`}
      />
    </noscript>
  );
}
