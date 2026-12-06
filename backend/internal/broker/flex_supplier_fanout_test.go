package broker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// flexTestSuppliers are the Flex supplier names of the codes the tests use. AL and A4 are both
// Alamo; QQ is a code flexSupplierMap doesn't know.
var flexTestSuppliers = map[string]string{"AL": "Alamo", "A4": "Alamo", "CE": "Centauro", "SX": "SIXT", "QQ": "Unknown"}

func flexTestParams() SearchAvailabilityParams {
	return SearchAvailabilityParams{
		CountryCode:          "GR",
		PickupLocation:       "583",
		DropoffLocation:      "583",
		PickupDate:           "2027-01-14",
		PickupTime:           "10:00",
		DropoffDate:          "2027-01-21",
		DropoffTime:          "10:00",
		DriverAge:            30,
		IsRestrictionApplied: true,
	}
}

func flexTestLocation(id string, codes []string) string {
	var suppliers strings.Builder
	for _, c := range codes {
		fmt.Fprintf(&suppliers, "<SupplierDetails><Supplier>%s</Supplier><LocationType>T</LocationType></SupplierDetails>", c)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<Horizon_GetFullLocationDetails xmlns="http://Horizon.org/">
  <ReturnCode>0</ReturnCode><ErrorMessage>Success</ErrorMessage><Count>1</Count>
  <LocationSet><FullLocationDetails>
    <LocationID>%s</LocationID><LocationName>Athens International Airport</LocationName><LocationIATA>ATH</LocationIATA>
    <SupplierDetails>%s</SupplierDetails>
  </FullLocationDetails></LocationSet>
</Horizon_GetFullLocationDetails>`, id, suppliers.String())
}

// flexTestCars answers CarAvailability with one car for each code, named after its code.
func flexTestCars(codes ...string) string {
	var cars, details strings.Builder
	for _, code := range codes {
		supplier := flexTestSuppliers[code]
		fmt.Fprintf(&cars, `<Car><Status>Available</Status><Name>Car %s</Name><Code>MCMR</Code><Currency>EUR</Currency>
      <Costs><Cost><Product>Inclusive</Product><Price>193.07</Price></Cost></Costs>
      <SupplierCode>%s</SupplierCode><Supplier>%s</Supplier><ERP>17.78</ERP></Car>`, code, code, supplier)
		fmt.Fprintf(&details, "<Details><Supplier>%s</Supplier></Details>", supplier)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<Horizon_CarAvailability xmlns="http://Horizon.org/">
  <ReturnCode>0</ReturnCode><ErrorMessage>Success</ErrorMessage><Count>%d</Count>
  <CarSet>%s</CarSet>
  <SupplierInfo>%s</SupplierInfo>
</Horizon_CarAvailability>`, len(codes), cars.String(), details.String())
}

const flexTestUnableToProcess = `<?xml version="1.0" encoding="utf-8"?>
<Horizon_CarAvailability xmlns="http://Horizon.org/">
  <ReturnCode>1</ReturnCode><ErrorMessage>Horizon XML Error - Unable to Process</ErrorMessage><Count>0</Count>
</Horizon_CarAvailability>`

// flexTestServer serves a Flex whose location 583 holds the given supplier codes, or fails the
// lookup when codes is nil, and answers each CarAvailability with respond. It returns the
// CarAvailability forms it received and how many supplier lookups it served.
func flexTestServer(t *testing.T, codes []string, respond func(ctx context.Context, supplierCode string) string) (*Flex, func() []url.Values, func() int) {
	t.Helper()

	c := &flexSupplierCodesCache
	c.mu.Lock()
	saved := c.codes
	c.codes = map[string]flexCachedSupplierCodes{}
	c.mu.Unlock()
	t.Cleanup(func() {
		c.mu.Lock()
		c.codes = saved
		c.mu.Unlock()
	})

	var (
		mu      sync.Mutex
		forms   []url.Values
		lookups int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch path.Base(r.URL.Path) {
		case "GetFullLocationDetails":
			mu.Lock()
			lookups++
			mu.Unlock()
			if codes == nil {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, flexTestLocation(r.PostForm.Get("LocationID"), codes))
		case "CarAvailability":
			mu.Lock()
			forms = append(forms, r.PostForm)
			mu.Unlock()
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, respond(r.Context(), r.PostForm.Get("SupplierCode")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	f := NewFlex()
	f.baseURL = srv.URL
	return f,
		func() []url.Values { mu.Lock(); defer mu.Unlock(); return slices.Clone(forms) },
		func() int { mu.Lock(); defer mu.Unlock(); return lookups }
}

func flexTestSupplierCodes(forms []url.Values) []string {
	codes := make([]string, 0, len(forms))
	for _, f := range forms {
		codes = append(codes, f.Get("SupplierCode"))
	}
	slices.Sort(codes)
	return codes
}

func flexTestSupplierNames(resp *AvailabilityResponse) []string {
	names := make([]string, 0, len(resp.SuppliersInfo))
	for _, s := range resp.SuppliersInfo {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	return names
}

func TestFlexSearchAvailabilityBySupplier(t *testing.T) {
	carsOf := func(_ context.Context, code string) string { return flexTestCars(code) }
	allCodes := []string{"AL", "A4", "CE", "SX", "QQ"}

	t.Run("asks each sellable supplier at the pickup location once and merges their cars", func(t *testing.T) {
		f, forms, _ := flexTestServer(t, allCodes, carsOf)

		resp, err := f.SearchAvailability(flexTestParams())
		if err != nil {
			t.Fatalf("SearchAvailability: %v", err)
		}

		// SIXT is restricted for customers and QQ is unknown, so neither is asked.
		if got, want := flexTestSupplierCodes(forms()), []string{"A4", "AL", "CE"}; !slices.Equal(got, want) {
			t.Errorf("asked suppliers = %v, want %v", got, want)
		}
		for _, form := range forms() {
			if form.Get("AdditionalParameters") != flexSupplierTimeoutParam || form.Get("PickupLocationID") != "583" || form.Get("PickupDate") != "14/01/2027" {
				t.Errorf("form = %v", form)
			}
		}
		if len(resp.AvailableVehicles) != 3 {
			t.Errorf("vehicles = %d, want one for each supplier asked", len(resp.AvailableVehicles))
		}
		// AL and A4 both return Alamo's details, which are kept once.
		if got, want := flexTestSupplierNames(resp), []string{"Alamo", "Centauro"}; !slices.Equal(got, want) {
			t.Errorf("suppliers info = %v, want %v", got, want)
		}
	})

	t.Run("asks a restricted supplier when no restriction applies", func(t *testing.T) {
		f, forms, _ := flexTestServer(t, allCodes, carsOf)
		p := flexTestParams()
		p.IsRestrictionApplied = false

		if _, err := f.SearchAvailability(p); err != nil {
			t.Fatalf("SearchAvailability: %v", err)
		}
		if got, want := flexTestSupplierCodes(forms()), []string{"A4", "AL", "CE", "SX"}; !slices.Equal(got, want) {
			t.Errorf("asked suppliers = %v, want %v", got, want)
		}
	})

	t.Run("one supplier failing leaves the others", func(t *testing.T) {
		f, _, _ := flexTestServer(t, allCodes, func(_ context.Context, code string) string {
			if code == "CE" {
				return flexTestUnableToProcess
			}
			return flexTestCars(code)
		})

		resp, err := f.SearchAvailability(flexTestParams())
		if err != nil || len(resp.AvailableVehicles) != 2 {
			t.Errorf("vehicles = %d, err = %v, want Alamo's two", len(resp.AvailableVehicles), err)
		}
	})

	t.Run("fails when every supplier fails", func(t *testing.T) {
		f, _, _ := flexTestServer(t, allCodes, func(context.Context, string) string { return flexTestUnableToProcess })

		if _, err := f.SearchAvailability(flexTestParams()); err == nil || !strings.Contains(err.Error(), "Unable to Process") {
			t.Errorf("err = %v, want Flex's error", err)
		}
	})

	t.Run("goes on without a supplier that runs out its time", func(t *testing.T) {
		f, _, _ := flexTestServer(t, allCodes, func(ctx context.Context, code string) string {
			if code == "CE" {
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
				}
			}
			return flexTestCars(code)
		})
		f.supplierTimeout = 100 * time.Millisecond

		start := time.Now()
		resp, err := f.SearchAvailability(flexTestParams())
		if err != nil || len(resp.AvailableVehicles) != 2 {
			t.Errorf("vehicles = %d, err = %v, want Alamo's two", len(resp.AvailableVehicles), err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("search took %s, want it to stop waiting for Centauro", elapsed)
		}
	})

	t.Run("asks all suppliers in one call when the location's suppliers can't be read", func(t *testing.T) {
		f, forms, _ := flexTestServer(t, nil, func(_ context.Context, code string) string {
			if code != "" {
				t.Errorf("asked supplier %q, want every supplier in one call", code)
			}
			return flexTestCars("AL", "CE")
		})

		resp, err := f.SearchAvailability(flexTestParams())
		if err != nil || len(resp.AvailableVehicles) != 2 {
			t.Fatalf("vehicles = %d, err = %v", len(resp.AvailableVehicles), err)
		}
		if got := forms(); len(got) != 1 || got[0].Get("AdditionalParameters") != flexAllSuppliersTimeoutParam {
			t.Errorf("forms = %v, want one call with %s", got, flexAllSuppliersTimeoutParam)
		}
	})

	t.Run("returns nothing without asking when no supplier at the location is sellable", func(t *testing.T) {
		f, forms, _ := flexTestServer(t, []string{"SX", "QQ"}, carsOf)

		resp, err := f.SearchAvailability(flexTestParams())
		if err != nil || len(resp.AvailableVehicles) != 0 || len(forms()) != 0 {
			t.Errorf("vehicles = %d, requests = %d, err = %v", len(resp.AvailableVehicles), len(forms()), err)
		}
	})

	t.Run("reads a location's suppliers once a day", func(t *testing.T) {
		f, _, lookups := flexTestServer(t, allCodes, carsOf)

		for range 2 {
			if _, err := f.SearchAvailability(flexTestParams()); err != nil {
				t.Fatalf("SearchAvailability: %v", err)
			}
		}
		if lookups() != 1 {
			t.Errorf("lookups = %d after two searches, want 1", lookups())
		}

		c := &flexSupplierCodesCache
		c.mu.Lock()
		entry := c.codes["583"]
		entry.expires = time.Now().Add(-time.Second)
		c.codes["583"] = entry
		c.mu.Unlock()

		if _, err := f.SearchAvailability(flexTestParams()); err != nil {
			t.Fatalf("SearchAvailability: %v", err)
		}
		if lookups() != 2 {
			t.Errorf("lookups = %d once the codes expired, want 2", lookups())
		}
	})
}
