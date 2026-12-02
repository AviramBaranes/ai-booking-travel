package notifications

import (
	"context"
	"errors"
	"strings"
	"testing"

	"encore.app/internal/broker"
	"encore.app/services/accounts"
	emailevents "encore.app/services/notifications/events"
	"encore.dev/et"
)

func TestYoungDriverPremiumAlertEmail(t *testing.T) {
	ctx := context.Background()

	officeID := int64(77)
	payload := emailevents.YoungDriverPremiumAlertEmailPayload{
		ReservationID: 601,
		UserID:        42,
		OfficeID:      &officeID,
		Broker:        "flex",
		DriverPhone:   "+972501234567",
		ReservationPDFData: emailevents.ReservationPDFData{
			BrokerReservationID: "BR-601",
			CarDetails: broker.CarDetails{
				Model:        "BMW 5 Series",
				CarGroup:     "Premium",
				SupplierName: "Hertz",
				Acriss:       "PDAR",
			},
			CurrencyCode:        "€",
			TotalPrice:          1234,
			PickupLocationName:  "Athens Airport",
			DropoffLocationName: "Athens Airport",
			PickupDate:          "01/05/2027",
			DropoffDate:         "05/05/2027",
			PickupTime:          "10:00",
			DropoffTime:         "10:00",
			RentalDays:          4,
			DriverTitle:         "Mr",
			DriverFirstName:     "Noam",
			DriverLastName:      "Katz",
			DriverAge:           22,
		},
	}
	wantSubject := "נהג צעיר הזמין רכב פרימיום - הזמנה 601 - Mr Noam Katz"

	mockAccounts := func() {
		et.MockEndpoint(accounts.ListAdminsEmails, func(_ context.Context) (*accounts.ListAdminsEmailsResponse, error) {
			return &accounts.ListAdminsEmailsResponse{Emails: []string{"admin1@test.com", "admin2@test.com"}}, nil
		})
		et.MockEndpoint(accounts.GetAccountsLookup, func(_ context.Context, _ accounts.GetAccountsLookupParams) (*accounts.GetAccountsLookupResponse, error) {
			return &accounts.GetAccountsLookupResponse{
				Users:   []accounts.AccountName{{ID: 42, Name: "Dana Levy"}},
				Offices: []accounts.AccountName{{ID: officeID, Name: "Jerusalem Office"}},
			}, nil
		})
	}

	t.Run("sends the order and driver details to all admins with the order summary attached", func(t *testing.T) {
		mockAccounts()
		fake := &fakeEmailSender{}
		s := &Service{reservationsEmailSender: fake, pdfConverter: &fakePDFConverter{}}

		if err := s.HandleEmailEvent(ctx, makeEmailEvent(t, emailevents.EmailEventYoungDriverPremiumAlert, payload)); err != nil {
			t.Fatalf("HandleEmailEvent: %v", err)
		}

		recipients, err := fake.msg.GetRecipients()
		if err != nil {
			t.Fatalf("GetRecipients: %v", err)
		}
		if len(recipients) != 2 || recipients[0] != "<admin1@test.com>" || recipients[1] != "<admin2@test.com>" {
			t.Errorf("recipients = %v, want both admins", recipients)
		}

		if got := decodeSubject(t, fake.msg); got != wantSubject {
			t.Errorf("subject = %q, want %q", got, wantSubject)
		}

		body := renderBody(t, fake.msg)
		for _, want := range []string{
			"601",
			"BR-601",
			"42 - Dana Levy",
			"77 - Jerusalem Office",
			"BMW 5 Series",
			"PDAR",
			"Athens Airport",
			"01/05/2027 10:00",
			"Mr Noam Katz",
			"22",
			"972501234567", // html/template escapes the leading "+"
			"1234 €",
			"סיכום ההזמנה מצורף",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("body does not contain %q", want)
			}
		}

		if got := len(fake.msg.GetAttachments()); got != 1 {
			t.Errorf("attachments = %d, want 1", got)
		}
	})

	t.Run("still sends the alert without the order summary when the pdf fails", func(t *testing.T) {
		mockAccounts()
		fake := &fakeEmailSender{}
		s := &Service{reservationsEmailSender: fake, pdfConverter: &fakePDFConverter{err: errors.New("gotenberg down")}}

		if err := s.HandleEmailEvent(ctx, makeEmailEvent(t, emailevents.EmailEventYoungDriverPremiumAlert, payload)); err != nil {
			t.Fatalf("HandleEmailEvent: %v", err)
		}

		if fake.msg == nil {
			t.Fatal("expected the alert to be sent")
		}
		if got := len(fake.msg.GetAttachments()); got != 0 {
			t.Errorf("attachments = %d, want 0", got)
		}
		if body := renderBody(t, fake.msg); strings.Contains(body, "סיכום ההזמנה מצורף") {
			t.Error("body says the order summary is attached, but it is not")
		}
	})

	t.Run("returns error and does not send when listing admins fails", func(t *testing.T) {
		et.MockEndpoint(accounts.ListAdminsEmails, func(_ context.Context) (*accounts.ListAdminsEmailsResponse, error) {
			return nil, errors.New("db down")
		})
		fake := &fakeEmailSender{}
		s := &Service{reservationsEmailSender: fake, pdfConverter: &fakePDFConverter{}}

		if err := s.HandleEmailEvent(ctx, makeEmailEvent(t, emailevents.EmailEventYoungDriverPremiumAlert, payload)); err == nil {
			t.Fatal("expected error, got nil")
		}
		if fake.msg != nil {
			t.Error("email should not have been sent")
		}
	})
}
