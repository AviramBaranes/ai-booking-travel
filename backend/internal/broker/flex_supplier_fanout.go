package broker

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"time"

	"encore.dev/rlog"
)

// A CarAvailability call without a SupplierCode asks every supplier at the location, but Flex asks
// them only a few at a time. The suppliers at the back of its queue run out the call's Timeout, so
// it takes over 30 seconds and loses their cars, while each of them answers in 3 to 5 seconds
// asked on its own. So a search asks the pickup location's suppliers one by one, in parallel.
// Flex refuses a comma-separated list of codes.
const (
	// flexMaxConcurrentSuppliers bounds one search's parallel CarAvailability calls.
	flexMaxConcurrentSuppliers = 16
	// flexSupplierTimeout is how long a search waits for one supplier before going on without it.
	flexSupplierTimeout = 10 * time.Second
	// flexSupplierTimeoutParam is the time Flex gives one supplier, kept under flexSupplierTimeout
	// so Flex answers before we hang up.
	flexSupplierTimeoutParam = "Timeout=8000"
	// flexAllSuppliersTimeoutParam is the time Flex gives the suppliers of a call asking them all.
	flexAllSuppliersTimeoutParam = "Timeout=25000"
	// flexSupplierCodesTTL is how long a location's supplier codes are reused.
	flexSupplierCodesTTL = 24 * time.Hour
)

// flexSupplierCodesCache holds each Flex location's supplier codes, keyed by location ID. It is
// package-level because a new Flex is built for every search.
var flexSupplierCodesCache = struct {
	mu    sync.Mutex
	codes map[string]flexCachedSupplierCodes
}{codes: map[string]flexCachedSupplierCodes{}}

type flexCachedSupplierCodes struct {
	codes   []string
	expires time.Time
}

// carAvailability asks Flex for the cars of every supplier at the pickup location that the search
// can sell, one supplier per call. When the location's suppliers can't be read, it asks all of
// them in one call.
func (f *Flex) carAvailability(p SearchAvailabilityParams) (*flexCarAvailabilityResponse, error) {
	codes, err := f.locationSupplierCodes(p.PickupLocation)
	if err != nil || len(codes) == 0 {
		rlog.Warn("no flex suppliers read for the pickup location, asking all suppliers in one call",
			"pickup_location", p.PickupLocation, "error", err)
		return f.queryCarAvailability(context.Background(), p, "", flexAllSuppliersTimeoutParam)
	}

	codes = flexSellableSupplierCodes(codes, p)
	if len(codes) == 0 {
		return &flexCarAvailabilityResponse{}, nil
	}

	return f.carAvailabilityBySupplier(p, codes)
}

// carAvailabilityBySupplier runs one CarAvailability call per supplier code and merges their cars
// and supplier details. A supplier that fails or runs out its time is left out; the search fails
// only when every supplier does.
func (f *Flex) carAvailabilityBySupplier(p SearchAvailabilityParams, codes []string) (*flexCarAvailabilityResponse, error) {
	start := time.Now()
	results := make([]*flexCarAvailabilityResponse, len(codes))
	errs := make([]error, len(codes))
	sem := make(chan struct{}, flexMaxConcurrentSuppliers)

	var wg sync.WaitGroup
	for i, code := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			ctx, cancel := context.WithTimeout(context.Background(), f.supplierTimeout)
			defer cancel()
			results[i], errs[i] = f.queryCarAvailability(ctx, p, code, flexSupplierTimeoutParam)
		}()
	}
	wg.Wait()

	merged := &flexCarAvailabilityResponse{}
	seenDetails := make(map[string]bool)
	failed := make(map[string]string)
	var firstErr error
	for i, r := range results {
		if errs[i] != nil {
			failed[codes[i]] = errs[i].Error()
			if firstErr == nil {
				firstErr = errs[i]
			}
			continue
		}

		merged.Cars = append(merged.Cars, r.Cars...)
		// Codes of one supplier, such as AL and A4 for Alamo, each return its details.
		for _, d := range r.SupplierDetails {
			if !seenDetails[d.Supplier] {
				seenDetails[d.Supplier] = true
				merged.SupplierDetails = append(merged.SupplierDetails, d)
			}
		}
	}
	merged.Count = len(merged.Cars)

	rlog.Info("flex availability by supplier",
		"pickup_location", p.PickupLocation, "suppliers", len(codes), "cars", merged.Count,
		"failed", failed, "duration_ms", time.Since(start).Milliseconds())

	if len(failed) == len(codes) {
		return nil, fmt.Errorf("flex CarAvailability failed for all %d suppliers: %w", len(codes), firstErr)
	}

	return merged, nil
}

// queryCarAvailability runs one CarAvailability call, for one supplier code or, with an empty code,
// for every supplier at the location.
func (f *Flex) queryCarAvailability(ctx context.Context, p SearchAvailabilityParams, supplierCode, timeoutParam string) (*flexCarAvailabilityResponse, error) {
	form := url.Values{}
	form.Set("SIPP", "")
	form.Set("SupplierCode", supplierCode)

	productID := "1"
	// if p.CountryCode == "US" || p.CountryCode == "CA" {
	// 	productID = "1,3" // Include both "Inclusive" and "Gold" products for US and CA markets
	// }
	form.Set("ProductID", productID)
	form.Set("Language", "UK")
	form.Set("AdditionalParameters", timeoutParam)
	form.Set("PickupLocationID", p.PickupLocation)
	form.Set("DropoffLocationID", p.DropoffLocation)
	form.Set("PickupDate", formatDate(p.PickupDate))
	form.Set("DropoffDate", formatDate(p.DropoffDate))
	form.Set("PickUpTime", p.PickupTime)
	form.Set("DropoffTime", p.DropoffTime)
	form.Set("DriversAge", strconv.Itoa(p.DriverAge))

	body, err := f.postFormContext(ctx, "CarAvailability", form)
	if err != nil {
		return nil, err
	}

	var resp flexCarAvailabilityResponse
	if err := xml.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("flex CarAvailability unmarshal response: %w", err)
	}

	if resp.ReturnCode != 0 {
		return nil, fmt.Errorf("CarAvailability API returned error code %d with message: %s", resp.ReturnCode, resp.ErrorMessage)
	}

	return &resp, nil
}

// flexSellableSupplierCodes keeps the codes whose cars a search can sell. Cars of a code missing
// from flexSupplierMap, or of a supplier restricted for the search, are dropped from the results,
// so they are not asked for.
func flexSellableSupplierCodes(codes []string, p SearchAvailabilityParams) []string {
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		s, ok := flexSupplierMap[code]
		if !ok || checkRestriction(p, s.name) {
			continue
		}
		out = append(out, code)
	}
	return out
}

// locationSupplierCodes returns the codes of the suppliers Flex has at a location, reusing them
// for flexSupplierCodesTTL.
func (f *Flex) locationSupplierCodes(locationID string) ([]string, error) {
	c := &flexSupplierCodesCache
	c.mu.Lock()
	cached, ok := c.codes[locationID]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.codes, nil
	}

	codes, err := f.fetchLocationSupplierCodes(locationID)
	if err != nil || len(codes) == 0 {
		return nil, err
	}

	c.mu.Lock()
	c.codes[locationID] = flexCachedSupplierCodes{codes: codes, expires: time.Now().Add(flexSupplierCodesTTL)}
	c.mu.Unlock()
	return codes, nil
}

// fetchLocationSupplierCodes reads a location's supplier codes from GetFullLocationDetails.
func (f *Flex) fetchLocationSupplierCodes(locationID string) ([]string, error) {
	form := url.Values{}
	form.Set("Language", "")
	form.Set("AdditionalParameters", "")
	form.Set("LocationID", locationID)
	form.Set("Supplier", "")
	form.Set("IATA", "")
	form.Set("State", "")
	form.Set("Area", "")
	form.Set("Country", "")

	body, err := f.postForm("GetFullLocationDetails", form)
	if err != nil {
		return nil, err
	}

	var resp flexLocationSuppliersResponse
	if err := xml.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("flex GetFullLocationDetails unmarshal response location=%s: %w", locationID, err)
	}
	if resp.ReturnCode != 0 {
		return nil, fmt.Errorf("GetFullLocationDetails location=%s returned error code %d with message: %s", locationID, resp.ReturnCode, resp.ErrorMessage)
	}

	seen := make(map[string]bool)
	var codes []string
	for _, loc := range resp.Locations {
		if loc.ID != locationID {
			continue
		}
		for _, code := range loc.Suppliers {
			if code != "" && !seen[code] {
				seen[code] = true
				codes = append(codes, code)
			}
		}
	}

	return codes, nil
}
