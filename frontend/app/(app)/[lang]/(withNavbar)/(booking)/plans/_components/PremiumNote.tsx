import { availability } from "@/shared/client";
import { useTranslations } from "next-intl";
import { CAR_GROUPS_FILTERS } from "../../_components/_constants/carGroupsFilters";

const PREMIUM_ACRISS_CODES = new Set(
  CAR_GROUPS_FILTERS.find((g) => g.name === "Premium")?.acrissCodes ?? [],
);

export function PremiumNote({
  vehicle,
}: {
  vehicle: availability.AvailableVehicle;
}) {
  const t = useTranslations("booking.plansPage");

  if (!PREMIUM_ACRISS_CODES.has(vehicle.carDetails.acriss)) {
    return null;
  }

  return (
    <div className="border border-warning bg-warning/15 p-6 mb-4 rounded-lg">
      <h6 className="type-h6 text-black">{t("premiumCreditCardsNote")}</h6>
    </div>
  );
}
