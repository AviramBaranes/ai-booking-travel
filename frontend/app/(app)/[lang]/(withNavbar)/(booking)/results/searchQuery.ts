import { availability } from "@/shared/client";

export interface SearchQuery {
  pickupLocationId: number;
  dropoffLocationId: number;
  pickupDate: string; // yyyy-MM-dd
  dropoffDate: string; // yyyy-MM-dd
  pickupTime: string;
  dropoffTime: string;
  driverAge: number;
  couponCode?: string;
}

export function toSearchRequest(
  query: SearchQuery,
): availability.SearchAvailabilityParams {
  return {
    PickupLocationID: query.pickupLocationId,
    DropoffLocationID: query.dropoffLocationId,
    PickupDate: query.pickupDate,
    DropoffDate: query.dropoffDate,
    PickupTime: query.pickupTime,
    DropoffTime: query.dropoffTime,
    DriverAge: query.driverAge,
    CouponCode: query.couponCode ?? "",
  };
}

export function searchRequestToParams(
  request: availability.SearchAvailabilityParams,
): string {
  const params = new URLSearchParams({
    pl: String(request.PickupLocationID),
    dl: String(request.DropoffLocationID),
    pd: request.PickupDate,
    pt: request.PickupTime,
    dd: request.DropoffDate,
    dt: request.DropoffTime,
    da: String(request.DriverAge),
  });

  if (request.CouponCode) {
    params.set("cc", request.CouponCode);
  }

  return params.toString();
}

// The query is parsed on the server and handed to the client, so its dates
// stay yyyy-MM-dd strings: a Date would be read in two different timezones.

// A yyyy-MM-dd calendar date as local midnight, for display. Not
// `new Date("yyyy-MM-dd")`, which is UTC midnight: the previous day west of UTC.
export function toLocalDate(value: string): Date {
  const [year, month, day] = value.split("-").map(Number);
  return new Date(year, month - 1, day);
}

function isCalendarDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const [, month, day] = value.split("-").map(Number);
  const date = toLocalDate(value);
  return date.getMonth() === month - 1 && date.getDate() === day;
}

export function parseSearchQuery(params: URLSearchParams): SearchQuery | null {
  const pl = params.get("pl");
  const dl = params.get("dl");
  const pd = params.get("pd");
  const pt = params.get("pt");
  const dd = params.get("dd");
  const dt = params.get("dt");
  const da = params.get("da");

  if (!pl || !dl || !pd || !pt || !dd || !dt || !da) return null;

  const pickupLocationId = parseInt(pl, 10);
  const dropoffLocationId = parseInt(dl, 10);
  const driverAge = parseInt(da, 10);
  if (
    isNaN(pickupLocationId) ||
    isNaN(dropoffLocationId) ||
    isNaN(driverAge) ||
    !isCalendarDate(pd) ||
    !isCalendarDate(dd)
  ) {
    return null;
  }

  return {
    pickupLocationId,
    dropoffLocationId,
    pickupDate: pd,
    dropoffDate: dd,
    pickupTime: pt,
    dropoffTime: dt,
    driverAge,
    couponCode: params.get("cc") ?? undefined,
  };
}
