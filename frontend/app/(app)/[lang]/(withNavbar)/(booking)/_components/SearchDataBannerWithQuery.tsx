"use client";

import { SearchDataBanner } from "@/shared/components/booking/SearchDataBanner";
import { useSearchRequest } from "../_hooks/useSearchRequest";
import { toLocalDate } from "../results/searchQuery";

export function SearchDataBannerWithQuery() {
  const { searchRequest, query } = useSearchRequest();

  return (
    <SearchDataBanner
      searchRequest={searchRequest}
      pickUpLocationId={query.pickupLocationId}
      dropOffLocationId={query.dropoffLocationId}
      pickUpTime={query.pickupTime}
      dropOffTime={query.dropoffTime}
      pickUpDate={toLocalDate(query.pickupDate)}
      dropOffDate={toLocalDate(query.dropoffDate)}
      driverAge={query.driverAge}
      couponCode={query.couponCode}
      showButton
      fromCache
    />
  );
}
