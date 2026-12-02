// Package upstream implements the clients Port-Analytics uses to read from the
// services that own the data: Port-Management (REST), the orchestrator (HTTP),
// Douane (SOAP) and Port-Monitoring (gRPC alert stream).
package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"portAnalytics/graph"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

func getJSON(ctx context.Context, url string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	response, err := httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d %s", url, response.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode %s: %w", url, err)
	}
	return nil
}

/* ---------- Port-Management (REST) ---------- */

type PortManagement struct{ baseURL string }

func NewPortManagement(baseURL string) *PortManagement {
	return &PortManagement{baseURL: strings.TrimRight(baseURL, "/")}
}

func (p *PortManagement) Vessels(ctx context.Context) ([]graph.PortVessel, error) {
	var out []graph.PortVessel
	return out, getJSON(ctx, p.baseURL+"/api/vessels", &out)
}

func (p *PortManagement) Berths(ctx context.Context) ([]graph.PortBerth, error) {
	var out []graph.PortBerth
	return out, getJSON(ctx, p.baseURL+"/api/berths", &out)
}

func (p *PortManagement) Containers(ctx context.Context) ([]graph.PortContainer, error) {
	var out []graph.PortContainer
	return out, getJSON(ctx, p.baseURL+"/api/containers", &out)
}

func (p *PortManagement) Trucks(ctx context.Context) ([]graph.PortTruck, error) {
	var out []graph.PortTruck
	return out, getJSON(ctx, p.baseURL+"/api/truck-appointments", &out)
}

/* ---------- Orchestrator (workflow records) ---------- */

type Orchestrator struct{ baseURL string }

func NewOrchestrator(baseURL string) *Orchestrator {
	return &Orchestrator{baseURL: strings.TrimRight(baseURL, "/")}
}

func (o *Orchestrator) Workflows(ctx context.Context) ([]graph.WorkflowRecord, error) {
	var out []graph.WorkflowRecord
	return out, getJSON(ctx, o.baseURL+"/api/workflows", &out)
}

/* ---------- Douane (SOAP) ---------- */

const douaneNamespace = "https://smartport.example.com/douane"

type Douane struct{ endpoint string }

func NewDouane(endpoint string) *Douane {
	return &Douane{endpoint: strings.TrimRight(endpoint, "/")}
}

type vesselHistoryEnvelope struct {
	Body struct {
		Fault *struct {
			String string `xml:"faultstring"`
		} `xml:"Fault"`
		Response struct {
			Found        bool   `xml:"found"`
			Code         string `xml:"code"`
			Message      string `xml:"message"`
			Declarations []struct {
				CustomsStatus   string    `xml:"customsStatus"`
				ClearanceStatus string    `xml:"clearanceStatus"`
				SubmittedAt     time.Time `xml:"submittedAt"`
			} `xml:"declaration"`
		} `xml:"GetVesselHistoryResponse"`
	} `xml:"Body"`
}

// VesselCustoms calls GetVesselHistory and reports the latest declaration's state.
func (d *Douane) VesselCustoms(ctx context.Context, imo string) (graph.CustomsRecord, error) {
	var imoXML bytes.Buffer
	if err := xml.EscapeText(&imoXML, []byte(imo)); err != nil {
		return graph.CustomsRecord{}, err
	}
	envelope := `<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" xmlns:d="` + douaneNamespace + `">` +
		`<soapenv:Body><d:GetVesselHistoryRequest><d:imo>` + imoXML.String() + `</d:imo></d:GetVesselHistoryRequest></soapenv:Body></soapenv:Envelope>`
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, strings.NewReader(envelope))
	if err != nil {
		return graph.CustomsRecord{}, err
	}
	request.Header.Set("Content-Type", "text/xml; charset=utf-8")
	request.Header.Set("SOAPAction", `""`)
	response, err := httpClient.Do(request)
	if err != nil {
		return graph.CustomsRecord{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return graph.CustomsRecord{}, err
	}
	var parsed vesselHistoryEnvelope
	if err := xml.Unmarshal(body, &parsed); err != nil {
		return graph.CustomsRecord{}, fmt.Errorf("decode SOAP response (HTTP %d): %w", response.StatusCode, err)
	}
	if parsed.Body.Fault != nil {
		return graph.CustomsRecord{}, fmt.Errorf("SOAP fault: %s", parsed.Body.Fault.String)
	}
	result := parsed.Body.Response
	if !result.Found {
		// Business outcomes (VESSEL_NOT_FOUND, INVALID_IMO, ...): customs has no record.
		return graph.CustomsRecord{}, nil
	}
	record := graph.CustomsRecord{Found: true, HasDeclaration: len(result.Declarations) > 0}
	if record.HasDeclaration {
		declarations := result.Declarations
		sort.Slice(declarations, func(i, j int) bool { return declarations[i].SubmittedAt.After(declarations[j].SubmittedAt) })
		record.CustomsStatus = declarations[0].CustomsStatus
		record.ClearanceStatus = declarations[0].ClearanceStatus
	}
	return record, nil
}
