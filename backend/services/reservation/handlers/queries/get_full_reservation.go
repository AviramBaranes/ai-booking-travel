package queries

import (
	"context"
	"encoding/json"
	"errors"

	"encore.app/internal/api_errors"
	"encore.app/internal/broker"
	dbadapters "encore.app/internal/db_adapters"
	"encore.app/internal/pricing"
	"encore.app/services/reservation/db"
	"encore.dev/rlog"
)

type SelectedAddon struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Price    int    `json:"price"`
	Quantity int    `json:"quantity"`
	Period   string `json:"period" encore:"optional"`
}

// ReservationPenalty is the cancellation or no-show fee recorded on a canceled reservation.
type ReservationPenalty struct {
	Type         string  `json:"type"`
	Amount       float64 `json:"amount"`
	CurrencyCode string  `json:"currencyCode"`
	CreatedAt    string  `json:"createdAt"`
}

type GetFullReservationResponse struct {
	// Identity
	ID                    int64  `json:"id"`
	BrokerReservationID   string `json:"brokerReservationId"`
	UserID                int64  `json:"userId"`
	OfficeID              *int64 `json:"officeId,omitempty"`
	OrganizationID        *int64 `json:"organizationId,omitempty"`
	IsOrganizationOrganic *bool  `json:"isOrganizationOrganic,omitempty"`
	AdminRefID            *int64 `json:"adminRefId,omitempty"`

	// Status
	ReservationStatus string `json:"reservationStatus"`
	PaymentStatus     string `json:"paymentStatus"`

	// Broker / supplier
	Broker       string `json:"broker"`
	SupplierCode string `json:"supplierCode"`

	// Car details (flattened from JSONB)
	Model        string `json:"model"`
	CarGroup     string `json:"carGroup"`
	ImageURL     string `json:"imageUrl"`
	SupplierName string `json:"supplierName"`
	CarType      string `json:"carType"`
	Acriss       string `json:"acriss"`
	HasAC        bool   `json:"hasAC"`
	IsAutoGear   bool   `json:"isAutoGear"`
	IsElectric   bool   `json:"isElectric"`
	Seats        int    `json:"seats"`
	Bags         int    `json:"bags"`
	Doors        int    `json:"doors"`

	// Plan
	PlanInclusions []string `json:"planInclusions"`

	// Pay-at-pickup (flattened from JSONB)
	Fees           broker.Fees     `json:"fees"`
	SelectedAddons []SelectedAddon `json:"selectedAddons"`

	// Pricing
	CurrencyCode                   string  `json:"currencyCode"`
	CurrencyRate                   float64 `json:"currencyRate"`
	VatPercentage                  float64 `json:"vatPercentage"`
	PurchasePrice                  float64 `json:"purchasePrice"`
	PurchasePriceInILS             float64 `json:"purchasePriceInILS"`
	MarkupPercentage               float64 `json:"markupPercentage"`
	CarSellPriceWithBrokerERP      float64 `json:"carSellPriceWithBrokerERP"`
	CarSellPriceWithBrokerERPInILS float64 `json:"carSellPriceWithBrokerERPInILS"`
	BrokerErpPrice                 float64 `json:"brokerErpPrice"`
	BtErpPrice                     float64 `json:"btErpPrice"`
	BtErpPriceInILS                float64 `json:"btErpPriceInILS"`
	DiscountPercentage             float64 `json:"discountPercentage"`
	TotalPrice                     float64 `json:"totalPrice"`
	TotalPriceInILS                float64 `json:"totalPriceInILS"`
	Profit                         float64 `json:"profit"`
	ProfitInILS                    float64 `json:"profitInILS"`
	ProfitPercentage               float64 `json:"profitPercentage"`

	// Trip details
	FlightNumber        *string `json:"flightNumber,omitempty"`
	CountryCode         string  `json:"countryCode"`
	PickupDate          string  `json:"pickupDate"`
	DropoffDate         string  `json:"dropoffDate"`
	PickupTime          string  `json:"pickupTime"`
	DropoffTime         string  `json:"dropoffTime"`
	RentalDays          int32   `json:"rentalDays"`
	PickupLocationName  string  `json:"pickupLocationName"`
	DropoffLocationName string  `json:"dropoffLocationName"`

	// Driver
	DriverTitle     string  `json:"driverTitle"`
	DriverFirstName string  `json:"driverFirstName"`
	DriverLastName  string  `json:"driverLastName"`
	DriverAge       int32   `json:"driverAge"`
	DriverPhone     *string `json:"driverPhone,omitempty"` //absent on reservations made before the phone was collected

	// Voucher
	VoucherNumber *string `json:"voucherNumber,omitempty"`
	VoucheredAt   string  `json:"voucheredAt,omitempty"`

	// Penalty is the fee charged on a canceled reservation, absent until one is recorded. A
	// reservation carries at most one.
	Penalty *ReservationPenalty `json:"penalty,omitempty"`

	// Timestamps
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *QueryService) GetFullReservation(ctx context.Context, reservationID int64) (*GetFullReservationResponse, error) {
	reservation, err := s.query.GetReservationByID(ctx, reservationID)
	if err != nil {
		rlog.Error("failed to get full reservation", "error", err, "reservationID", reservationID)
		return nil, api_errors.ErrInternalError
	}

	response := buildReservationResponse(reservation)

	penalty, err := s.query.GetReservationPenaltyByReservationID(ctx, reservationID)
	switch {
	case err == nil:
		response.Penalty = &ReservationPenalty{
			Type:         string(penalty.PenaltyType),
			Amount:       dbadapters.NumericToFloat64(penalty.Amount),
			CurrencyCode: penalty.CurrencyCode,
			CreatedAt:    dbadapters.TimestamptzToString(penalty.CreatedAt),
		}
	case !errors.Is(err, db.ErrNoRows):
		rlog.Error("failed to get reservation penalty", "error", err, "reservationID", reservationID)
		return nil, api_errors.ErrInternalError
	}

	return response, nil
}

func buildReservationResponse(reservation db.Reservation) *GetFullReservationResponse {
	var carDetails broker.CarDetails
	_ = json.Unmarshal(reservation.CarDetails, &carDetails)

	var payAtPickup struct {
		Fees           broker.Fees     `json:"fees"`
		SelectedAddons []SelectedAddon `json:"selectedAddons"`
	}
	_ = json.Unmarshal(reservation.PayAtPickup, &payAtPickup)

	selectedAddons := payAtPickup.SelectedAddons
	if selectedAddons == nil {
		selectedAddons = []SelectedAddon{}
	}

	price := pricing.NewWithReservation(reservation).Details()

	// Profit is net of the discount and taken as a share of what the customer actually paid, the
	// same measure the profit report states.
	var profitPercentage float64
	if price.TotalPrice.Value > 0 {
		profitPercentage = price.TotalProfit.Value / price.TotalPrice.Value * 100
	}

	return &GetFullReservationResponse{
		ID:                             reservation.ID,
		BrokerReservationID:            reservation.BrokerReservationID,
		UserID:                         reservation.UserID,
		OfficeID:                       reservation.OfficeID,
		OrganizationID:                 reservation.OrganizationID,
		IsOrganizationOrganic:          reservation.IsOrganizationOrganic,
		AdminRefID:                     reservation.AdminRefID,
		ReservationStatus:              string(reservation.ReservationStatus),
		PaymentStatus:                  string(reservation.PaymentStatus),
		Broker:                         string(reservation.Broker),
		SupplierCode:                   reservation.SupplierCode,
		Model:                          carDetails.Model,
		CarGroup:                       carDetails.CarGroup,
		ImageURL:                       carDetails.ImageURL,
		SupplierName:                   carDetails.SupplierName,
		CarType:                        carDetails.CarType,
		Acriss:                         carDetails.Acriss,
		HasAC:                          carDetails.HasAC,
		IsAutoGear:                     carDetails.IsAutoGear,
		IsElectric:                     carDetails.IsElectric,
		Seats:                          carDetails.Seats,
		Bags:                           carDetails.Bags,
		Doors:                          carDetails.Doors,
		PlanInclusions:                 reservation.PlanInclusions,
		Fees:                           payAtPickup.Fees,
		SelectedAddons:                 selectedAddons,
		CurrencyCode:                   reservation.CurrencyCode,
		CurrencyRate:                   price.CurrencyRate,
		VatPercentage:                  dbadapters.NumericToFloat64(reservation.VatPercentage),
		PurchasePrice:                  price.CarCost.Value,
		PurchasePriceInILS:             price.CarCost.ILS,
		MarkupPercentage:               price.MarkupPercentage,
		CarSellPriceWithBrokerERP:      price.CarWithBrokerErpWithMarkup.Value,
		CarSellPriceWithBrokerERPInILS: price.CarWithBrokerErpWithMarkup.ILS,
		BrokerErpPrice:                 price.BrokerErpCost.Value,
		BtErpPrice:                     price.BtErpPrice.Value,
		BtErpPriceInILS:                price.BtErpPrice.ILS,
		DiscountPercentage:             price.DiscountPercentage,
		TotalPrice:                     price.TotalPrice.Value,
		TotalPriceInILS:                price.TotalPrice.ILS,
		Profit:                         price.TotalProfit.Value,
		ProfitInILS:                    price.TotalProfit.ILS,
		ProfitPercentage:               profitPercentage,
		FlightNumber:                   reservation.FlightNumber,
		CountryCode:                    reservation.CountryCode,
		PickupDate:                     dbadapters.DateToString(reservation.PickupDate),
		DropoffDate:                    dbadapters.DateToString(reservation.DropoffDate),
		PickupTime:                     reservation.PickupTime,
		DropoffTime:                    reservation.DropoffTime,
		RentalDays:                     reservation.RentalDays,
		PickupLocationName:             reservation.PickupLocationName,
		DropoffLocationName:            reservation.DropoffLocationName,
		DriverTitle:                    reservation.DriverTitle,
		DriverFirstName:                reservation.DriverFirstName,
		DriverLastName:                 reservation.DriverLastName,
		DriverAge:                      reservation.DriverAge,
		DriverPhone:                    reservation.DriverPhone,
		VoucherNumber:                  reservation.VoucherNumber,
		VoucheredAt:                    dbadapters.TimestamptzToString(reservation.VoucheredAt),
		CreatedAt:                      dbadapters.TimestamptzToString(reservation.CreatedAt),
		UpdatedAt:                      dbadapters.TimestamptzToString(reservation.UpdatedAt),
	}
}
