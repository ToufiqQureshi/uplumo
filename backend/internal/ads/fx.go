package ads

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ecbURL is the European Central Bank's daily reference rates: free, no key.
const ecbURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

const ratesKey = "ads:ecb-rates"

// ErrRatesUnavailable means a currency cannot be converted right now.
var ErrRatesUnavailable = errors.New("exchange rates are unavailable")

// FX converts the USD spend limit into an ad account's currency with the ECB
// daily reference rates, cached for 24 hours in Redis.
type FX struct {
	Redis *redis.Client
	HTTP  *http.Client
	URL   string
}

// perUSD is how many units of currency one US dollar buys.
func (f FX) perUSD(ctx context.Context, currency string) (float64, error) {
	rates, err := f.rates(ctx)
	if err != nil {
		return 0, err
	}
	usd, target := rates["USD"], rates[currency]
	if usd <= 0 || target <= 0 {
		return 0, fmt.Errorf("%w for %s", ErrRatesUnavailable, currency)
	}
	return target / usd, nil
}

func (f FX) rates(ctx context.Context) (map[string]float64, error) {
	if f.Redis != nil {
		if raw, err := f.Redis.Get(ctx, ratesKey).Bytes(); err == nil {
			var cached map[string]float64
			if json.Unmarshal(raw, &cached) == nil && len(cached) > 0 {
				return cached, nil
			}
		}
	}
	rates, err := f.fetch(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRatesUnavailable, err)
	}
	if f.Redis != nil {
		if raw, err := json.Marshal(rates); err == nil {
			f.Redis.Set(ctx, ratesKey, raw, 24*time.Hour)
		}
	}
	return rates, nil
}

func (f FX) fetch(ctx context.Context) (map[string]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	url := f.URL
	if url == "" {
		url = ecbURL
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := f.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ECB HTTP %d", response.StatusCode)
	}
	var doc struct {
		Cubes []struct {
			Currency string `xml:"currency,attr"`
			Rate     string `xml:"rate,attr"`
		} `xml:"Cube>Cube>Cube"`
	}
	if err := xml.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, err
	}
	rates := map[string]float64{"EUR": 1}
	for _, cube := range doc.Cubes {
		if rate, err := strconv.ParseFloat(cube.Rate, 64); err == nil && rate > 0 {
			rates[cube.Currency] = rate
		}
	}
	if rates["USD"] <= 0 {
		return nil, errors.New("ECB rates lack USD")
	}
	return rates, nil
}
