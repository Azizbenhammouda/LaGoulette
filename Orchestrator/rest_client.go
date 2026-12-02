package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type PortVessel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IMO        string `json:"imo"`
	Flag       string `json:"flag"`
	VesselType string `json:"vessel_type"`
	Status     bool   `json:"status"`
}

type PortBerth struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Terminal string `json:"terminal"`
	Status   string `json:"status"`
}

type PortContainer struct {
	ID              string `json:"id"`
	ContainerNumber string `json:"container_number"`
	VesselID        string `json:"vessel_id"`
	CargoType       string `json:"cargo_type"`
	Status          string `json:"status"`
}

type RESTClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewRESTClient(baseURL string) *RESTClient {
	return &RESTClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *RESTClient) RegisterVessel(ctx context.Context, profile VesselProfile) (PortVessel, error) {
	payload := map[string]string{
		"imo":         profile.IMO,
		"name":        profile.Name,
		"flag":        profile.Flag,
		"vessel_type": profile.VesselType,
	}
	var vessel PortVessel
	err := c.doJSON(ctx, http.MethodPost, "/api/vessels", payload, &vessel)
	if err == nil {
		return vessel, nil
	}
	if !hasHTTPStatus(err, http.StatusConflict) {
		return PortVessel{}, err
	}
	var vessels []PortVessel
	if err := c.doJSON(ctx, http.MethodGet, "/api/vessels", nil, &vessels); err != nil {
		return PortVessel{}, fmt.Errorf("find previously registered vessel: %w", err)
	}
	for _, existing := range vessels {
		if existing.IMO == profile.IMO {
			return existing, nil
		}
	}
	return PortVessel{}, fmt.Errorf("REST service reported IMO %s already exists but did not return it", profile.IMO)
}

func (c *RESTClient) AllocateBerth(ctx context.Context, config Config) (PortBerth, error) {
	var available []PortBerth
	if err := c.doJSON(ctx, http.MethodGet, "/api/berths/available", nil, &available); err != nil {
		return PortBerth{}, fmt.Errorf("list available berths: %w", err)
	}
	if len(available) == 0 && config.DemoMode {
		// Existing berths are all occupied, so the default name may already be taken:
		// try Berth-A1, Berth-A1-2, Berth-A1-3, ... until one can be created.
		for attempt := 1; attempt <= 50; attempt++ {
			name := config.DefaultBerthName
			if attempt > 1 {
				name = fmt.Sprintf("%s-%d", config.DefaultBerthName, attempt)
			}
			createErr := c.doJSON(ctx, http.MethodPost, "/api/berths", map[string]string{
				"name":     name,
				"terminal": config.DefaultTerminal,
			}, nil)
			if createErr == nil {
				break
			}
			if !hasHTTPStatus(createErr, http.StatusConflict) {
				return PortBerth{}, fmt.Errorf("create demo berth: %w", createErr)
			}
		}
		if err := c.doJSON(ctx, http.MethodGet, "/api/berths/available", nil, &available); err != nil {
			return PortBerth{}, fmt.Errorf("reload available berths: %w", err)
		}
	}
	if len(available) == 0 {
		return PortBerth{}, fmt.Errorf("no available berths")
	}
	var reserved PortBerth
	if err := c.doJSON(ctx, http.MethodPost, "/api/berth-reservations", map[string]string{
		"name": available[0].Name,
	}, &reserved); err != nil {
		return PortBerth{}, fmt.Errorf("reserve berth %s: %w", available[0].Name, err)
	}
	return reserved, nil
}

func (c *RESTClient) ScheduleContainers(
	ctx context.Context,
	vesselID string,
	manifest []ContainerManifest,
) ([]PortContainer, error) {
	query := url.Values{}
	query.Set("vessel_id", vesselID)
	path := "/api/containers?" + query.Encode()
	var existing []PortContainer
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &existing); err != nil {
		return nil, fmt.Errorf("list vessel containers: %w", err)
	}
	byNumber := make(map[string]PortContainer, len(existing))
	for _, container := range existing {
		byNumber[container.ContainerNumber] = container
	}
	result := make([]PortContainer, 0, len(manifest))
	for _, item := range manifest {
		if container, ok := byNumber[item.ContainerNumber]; ok {
			result = append(result, container)
			continue
		}
		var container PortContainer
		err := c.doJSON(ctx, http.MethodPost, "/api/containers", map[string]string{
			"container_number": item.ContainerNumber,
			"vessel_id":        vesselID,
			"cargo_type":       strings.ToUpper(item.CargoType),
		}, &container)
		if err != nil {
			return nil, fmt.Errorf("schedule container %s: %w", item.ContainerNumber, err)
		}
		result = append(result, container)
	}
	return result, nil
}

func (c *RESTClient) doJSON(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode REST request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("create REST request: %w", err)
	}
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read REST response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &httpStatusError{status: response.StatusCode, body: strings.TrimSpace(string(responseBody))}
	}
	if output == nil || response.StatusCode == http.StatusNoContent || len(responseBody) == 0 {
		return nil
	}
	if err := json.Unmarshal(responseBody, output); err != nil {
		return fmt.Errorf("decode REST response from %s: %w", path, err)
	}
	return nil
}

type httpStatusError struct {
	status int
	body   string
}

func (e *httpStatusError) Error() string {
	if e.body == "" {
		return fmt.Sprintf("upstream returned HTTP %d", e.status)
	}
	return fmt.Sprintf("upstream returned HTTP %d: %s", e.status, e.body)
}

func hasHTTPStatus(err error, status int) bool {
	if httpErr, ok := err.(*httpStatusError); ok {
		return httpErr.status == status
	}
	return false
}
