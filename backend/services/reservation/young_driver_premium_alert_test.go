package reservation

import (
	"context"
	"encoding/json"
	"testing"

	emailevents "encore.app/services/notifications/events"
	"encore.dev/et"
)

// youngDriverPremiumAlertFor returns the young driver premium alert published for the reservation, or nil.
func youngDriverPremiumAlertFor(t *testing.T, reservationID int64) *emailevents.YoungDriverPremiumAlertEmailPayload {
	t.Helper()
	for _, msg := range et.Topic(emailevents.EmailRequestedTopic).PublishedMessages() {
		if msg.Type != emailevents.EmailEventYoungDriverPremiumAlert {
			continue
		}
		var payload emailevents.YoungDriverPremiumAlertEmailPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			t.Fatalf("unmarshal young driver premium alert payload: %v", err)
		}
		if payload.ReservationID == reservationID {
			return &payload
		}
	}
	return nil
}

func TestYoungDriverPremiumAlert(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name      string
		driverAge int
		acriss    string
		wantAlert bool
	}{
		{name: "alerts when a driver under 25 books a premium car", driverAge: 24, acriss: "PDAR", wantAlert: true},
		{name: "does not alert when the driver is 25", driverAge: 25, acriss: "PDAR", wantAlert: false},
		{name: "does not alert when a young driver books a non-premium car", driverAge: 21, acriss: "CDMR", wantAlert: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := validCreateReservationParams()
			params.DriverAge = tc.driverAge
			params.CarDetails.Acriss = tc.acriss

			res, err := CreateReservation(ctx, *params)
			if err != nil {
				t.Fatalf("CreateReservation: %v", err)
			}

			alert := youngDriverPremiumAlertFor(t, res.ID)
			if !tc.wantAlert {
				if alert != nil {
					t.Fatalf("expected no alert, got %+v", alert)
				}
				return
			}

			if alert == nil {
				t.Fatal("expected a young driver premium alert")
			}
			if alert.UserID != params.UserID || alert.Broker != params.Broker || alert.DriverPhone != params.DriverPhone {
				t.Errorf("alert = %+v, want the reservation's user, broker and driver phone", alert)
			}
			if alert.ReservationPDFData.DriverAge != int32(tc.driverAge) || alert.ReservationPDFData.CarDetails.Acriss != tc.acriss {
				t.Errorf("alert order data = %+v, want the driver age and car of the reservation", alert.ReservationPDFData)
			}
		})
	}
}
