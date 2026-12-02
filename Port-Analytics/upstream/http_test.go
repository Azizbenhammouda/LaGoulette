package upstream

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const historyResponse = `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Header/><SOAP-ENV:Body>
<ns2:GetVesselHistoryResponse xmlns:ns2="https://smartport.example.com/douane">
<ns2:found>true</ns2:found><ns2:code>OK</ns2:code><ns2:message>ok</ns2:message>
<ns2:vessel><ns2:imo>1234567</ns2:imo><ns2:name>MSC-042</ns2:name><ns2:flag>Panama</ns2:flag><ns2:vesselType>Container Ship</ns2:vesselType><ns2:registeredAt>2026-12-01T08:00:00Z</ns2:registeredAt></ns2:vessel>
<ns2:declaration><ns2:declarationNumber>OLD</ns2:declarationNumber><ns2:customsStatus>SUBMITTED</ns2:customsStatus><ns2:clearanceStatus>PENDING</ns2:clearanceStatus><ns2:submittedAt>2026-12-01T08:00:00Z</ns2:submittedAt></ns2:declaration>
<ns2:declaration><ns2:declarationNumber>NEW</ns2:declarationNumber><ns2:customsStatus>VERIFIED</ns2:customsStatus><ns2:clearanceStatus>CLEARED</ns2:clearanceStatus><ns2:submittedAt>2026-12-01T09:00:00Z</ns2:submittedAt></ns2:declaration>
</ns2:GetVesselHistoryResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`

const notFoundResponse = `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body>
<ns2:GetVesselHistoryResponse xmlns:ns2="https://smartport.example.com/douane"><ns2:found>false</ns2:found><ns2:code>VESSEL_NOT_FOUND</ns2:code><ns2:message>none</ns2:message></ns2:GetVesselHistoryResponse>
</SOAP-ENV:Body></SOAP-ENV:Envelope>`

func TestDouaneReportsLatestDeclaration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "<d:imo>1234567</d:imo>") {
			t.Errorf("unexpected SOAP request: %s", body)
		}
		w.Header().Set("Content-Type", "text/xml")
		_, _ = io.WriteString(w, historyResponse)
	}))
	defer server.Close()

	record, err := NewDouane(server.URL).VesselCustoms(context.Background(), "1234567")
	if err != nil {
		t.Fatal(err)
	}
	if !record.Found || !record.HasDeclaration || record.ClearanceStatus != "CLEARED" || record.CustomsStatus != "VERIFIED" {
		t.Fatalf("expected latest declaration to be cleared: %+v", record)
	}
}

func TestDouaneUnknownVesselIsNotAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, notFoundResponse)
	}))
	defer server.Close()

	record, err := NewDouane(server.URL).VesselCustoms(context.Background(), "7654321")
	if err != nil || record.Found {
		t.Fatalf("expected empty record without error, got %+v, %v", record, err)
	}
}
