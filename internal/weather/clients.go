package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

var (
	// ErrZipcodeNotFound is returned when ViaCEP does not know the zipcode.
	ErrZipcodeNotFound = errors.New("can not find zipcode")

	zipcodeRe = regexp.MustCompile(`^\d{8}$`)
	tracer    = otel.Tracer("weather")
)

// ValidZipcode reports whether s is exactly 8 digits.
func ValidZipcode(s string) bool { return zipcodeRe.MatchString(s) }

// Client queries ViaCEP and WeatherAPI.
type Client struct {
	HTTP          *http.Client
	ViaCEPURL     string
	WeatherAPIURL string
	WeatherAPIKey string
}

// NewClient builds a Client whose HTTP transport is traced by otelhttp.
func NewClient(weatherAPIKey string) *Client {
	return &Client{
		HTTP:          &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)},
		ViaCEPURL:     "https://viacep.com.br",
		WeatherAPIURL: "https://api.weatherapi.com",
		WeatherAPIKey: weatherAPIKey,
	}
}

func (c *Client) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d from %s", resp.StatusCode, req.URL.Host)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// City resolves a zipcode to a city name. Wrapped in a manual span.
func (c *Client) City(ctx context.Context, zipcode string) (string, error) {
	ctx, span := tracer.Start(ctx, "viacep.lookup")
	defer span.End()
	span.SetAttributes(attribute.String("zipcode", zipcode))

	var body struct {
		City string `json:"localidade"`
		Erro any    `json:"erro"` // bool or "true" depending on API version
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/ws/%s/json/", c.ViaCEPURL, zipcode), &body); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}
	if body.Erro != nil || body.City == "" {
		span.SetStatus(codes.Error, ErrZipcodeNotFound.Error())
		return "", ErrZipcodeNotFound
	}
	span.SetAttributes(attribute.String("city", body.City))
	return body.City, nil
}

// TempC returns the current temperature in Celsius for city. Wrapped in a manual span.
func (c *Client) TempC(ctx context.Context, city string) (float64, error) {
	ctx, span := tracer.Start(ctx, "weatherapi.lookup")
	defer span.End()
	span.SetAttributes(attribute.String("city", city))

	q := url.Values{"key": {c.WeatherAPIKey}, "q": {city}, "aqi": {"no"}}
	var body struct {
		Current struct {
			TempC float64 `json:"temp_c"`
		} `json:"current"`
	}
	if err := c.getJSON(ctx, c.WeatherAPIURL+"/v1/current.json?"+q.Encode(), &body); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return 0, err
	}
	span.SetAttributes(attribute.Float64("temp_c", body.Current.TempC))
	return body.Current.TempC, nil
}
