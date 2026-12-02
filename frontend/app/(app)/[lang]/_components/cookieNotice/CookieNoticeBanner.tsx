"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { CircleX } from "lucide-react";

const DISMISSED_COOKIE = "cookie_notice_dismissed";
const ONE_YEAR_SECONDS = 60 * 60 * 24 * 365;

function readDismissed() {
  return document.cookie
    .split("; ")
    .some((c) => c.startsWith(`${DISMISSED_COOKIE}=`));
}

// The cookie only changes through this component, which tracks that itself.
const subscribe = () => () => {};

interface CookieNoticeBannerProps {
  text: string;
  linkLabel?: string;
  linkHref?: string;
  closeLabel?: string;
}

export function CookieNoticeBanner({
  text,
  linkLabel,
  linkHref,
  closeLabel,
}: CookieNoticeBannerProps) {
  // Treated as dismissed on the server, so the banner never enters the HTML
  // and appears only once the page has hydrated.
  const dismissedEarlier = useSyncExternalStore(
    subscribe,
    readDismissed,
    () => true,
  );
  const [dismissedNow, setDismissedNow] = useState(false);

  if (dismissedEarlier || dismissedNow) return null;

  const dismiss = () => {
    document.cookie = `${DISMISSED_COOKIE}=1; path=/; max-age=${ONE_YEAR_SECONDS}; SameSite=Lax`;
    setDismissedNow(true);
  };

  return (
    <div
      role="region"
      aria-label={text}
      className="fixed inset-x-0 bottom-0 z-40 bg-navy text-white print:hidden"
    >
      {/* End padding on mobile keeps the text clear of the WhatsApp button. */}
      <div className="mx-auto flex max-w-5xl flex-col items-start gap-3 py-3 ps-5 pe-24 sm:flex-row sm:items-center sm:justify-center sm:gap-8 sm:px-5">
        <p className="type-label font-normal">
          {text}
          {linkLabel && linkHref && (
            <>
              {" "}
              <Link href={linkHref} className="underline underline-offset-2">
                {linkLabel}
              </Link>
            </>
          )}
        </p>
        {/* Without a label from the CMS the button is the icon alone, still
            named for screen readers. */}
        <button
          type="button"
          onClick={dismiss}
          aria-label={closeLabel ? undefined : "Close"}
          className={`cursor-pointer flex shrink-0 items-center gap-1.5 rounded-full border border-white py-1 type-label font-normal transition-colors hover:bg-white hover:text-black ${closeLabel ? "px-6" : "px-2"}`}
        >
          <CircleX className="size-4" aria-hidden />
          {closeLabel}
        </button>
      </div>
    </div>
  );
}
