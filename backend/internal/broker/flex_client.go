package broker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Flex is a struct that implements the Broker interface for the Flex car rental service
type Flex struct {
	httpClient      *http.Client
	baseURL         string
	supplierTimeout time.Duration
	countriesCache  []flexCountry
	erpDayCharge    float64
}

const defaultTimeout = 5 * time.Minute

// flexTransport keeps enough idle connections for a search's parallel supplier calls, where the
// default transport keeps two per host and reconnects for the rest on every search.
var flexTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = flexMaxConcurrentSuppliers
	return t
}()

// NewFlexWithErpCfg creates a new instance of the Flex broker with a default HTTP client and timeout, and allows setting the ERP day charge configuration.
func NewFlexWithErpCfg(erpDayCharge float64) *Flex {
	f := NewFlex()
	f.erpDayCharge = erpDayCharge
	return f
}

// NewFlex creates a new instance of the Flex broker with a default HTTP client and timeout.
func NewFlex() *Flex {
	return &Flex{
		httpClient:      &http.Client{Timeout: defaultTimeout, Transport: flexTransport},
		baseURL:         flexBaseURL,
		supplierTimeout: flexSupplierTimeout,
	}
}

// Name returns the name of the broker
func (f *Flex) Name() Name {
	return BrokerFlex
}

// postForm sends a POST request to the specified endpoint of the Flex broker with the given form data.
func (f *Flex) postForm(ep string, form url.Values) ([]byte, error) {
	return f.postFormContext(context.Background(), ep, form)
}

// postFormContext is postForm, abandoned when ctx ends.
func (f *Flex) postFormContext(ctx context.Context, ep string, form url.Values) ([]byte, error) {
	form.Set("AgentCode", secrets.flexAgentCode)
	form.Set("Password", secrets.flexPassword)

	url := f.baseURL + "/" + ep
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("flex %s create request: %w", ep, err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json,application/xml,application/xml;q=0.9,*/*;q=0.8")

	res, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("flex %s do request: %w", ep, err)
	}

	defer res.Body.Close()

	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("flex %s read response: %w", ep, err)
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("flex %s unexpected status %d: %s", ep, res.StatusCode, string(b))
	}

	return b, nil
}
