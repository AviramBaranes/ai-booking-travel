import { IS_INDEXABLE } from "@/shared/seo/site";

/**
 * The site's one Meta Pixel ("AI Booking Travel Pixel" in Events Manager),
 * shared by every Facebook and Instagram campaign.
 */
export const META_PIXEL_ID = process.env.NEXT_PUBLIC_META_PIXEL_ID?.trim() ?? "";

/**
 * Like Google Ads, only production reports to Meta, so stage and local
 * bookings never show up in the campaigns' data.
 */
export const META_PIXEL_ENABLED = IS_INDEXABLE && META_PIXEL_ID !== "";

const CATEGORY = "car_rental";

type Fbq = {
  (...args: unknown[]): void;
  callMethod?: (...args: unknown[]) => void;
  queue: unknown[];
  push: Fbq;
  loaded: boolean;
  version: string;
};

declare global {
  interface Window {
    fbq?: Fbq;
    _fbq?: Fbq;
  }
}

/**
 * Meta's base code, run on the first call instead of from a <script> tag, so
 * an event a page sends while hydrating can never reach `fbq` before `init`.
 * The stub queues calls until fbevents.js loads and replays them.
 */
function install() {
  const fbq = function (...args: unknown[]) {
    if (fbq.callMethod) fbq.callMethod(...args);
    else fbq.queue.push(args);
  } as Fbq;
  fbq.push = fbq;
  fbq.loaded = true;
  fbq.version = "2.0";
  fbq.queue = [];
  window.fbq = fbq;
  window._fbq ??= fbq;

  const script = document.createElement("script");
  script.async = true;
  script.src = "https://connect.facebook.net/en_US/fbevents.js";
  document.head.appendChild(script);

  fbq("init", META_PIXEL_ID);
}

function fbq(...args: unknown[]) {
  if (!META_PIXEL_ENABLED || typeof window === "undefined") return;
  if (!window.fbq) install();
  window.fbq!(...args);
}

export function trackPageView() {
  fbq("track", "PageView");
}

const SEARCH_SUBMITTED_KEY = "meta_pixel_search_submitted";

/**
 * The search form leaves the page with a full navigation, which can cancel a
 * request sent on the way out, so the form only leaves a note and the results
 * page sends Search once it has loaded.
 */
export function markSearchSubmitted() {
  if (!META_PIXEL_ENABLED) return;
  sessionStorage.setItem(SEARCH_SUBMITTED_KEY, "1");
}

/** Sends Search if the search form led here. */
export function trackSubmittedSearch() {
  if (!META_PIXEL_ENABLED) return;
  if (sessionStorage.getItem(SEARCH_SUBMITTED_KEY) === null) return;
  sessionStorage.removeItem(SEARCH_SUBMITTED_KEY);
  fbq("track", "Search", {
    search_string: CATEGORY,
    content_category: CATEGORY,
  });
}

export function trackViewContent(contentName: string) {
  fbq("track", "ViewContent", {
    content_name: contentName,
    content_category: CATEGORY,
  });
}

export function trackInitiateCheckout({
  value,
  currency,
}: {
  value: number;
  currency: string;
}) {
  fbq("track", "InitiateCheckout", {
    content_category: CATEGORY,
    num_items: 1,
    value,
    currency,
  });
}

export function trackWhatsAppClick() {
  fbq("trackCustom", "WhatsAppClick", { content_category: CATEGORY });
}

/**
 * Reports a paid booking. The event id is derived from the reservation, so a
 * Conversions API event sent for the same reservation is counted once.
 */
export function trackPurchase({
  reservationId,
  value,
  currency,
}: {
  reservationId: number;
  value: number;
  currency: string;
}) {
  fbq(
    "track",
    "Purchase",
    {
      value,
      currency,
      content_type: "product",
      content_ids: [String(reservationId)],
    },
    { eventID: `purchase-${reservationId}` },
  );
}
