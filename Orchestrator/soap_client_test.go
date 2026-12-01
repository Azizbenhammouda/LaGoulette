package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSOAPClientPerformsIdempotentCustomsWorkflow(t *testing.T) {
	var operations []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if req.Header.Get("Content-Type") != "text/xml; charset=utf-8" {
			t.Errorf("unexpected SOAP content type %q", req.Header.Get("Content-Type"))
		}
		xmlBody := string(body)
		var response string
		switch {
		case strings.Contains(xmlBody, "RegisterVesselRequest"):
			operations = append(operations, "register")
			if !strings.Contains(xmlBody, "A&amp;B Vessel") {
				t.Errorf("vessel name was not XML-escaped: %s", xmlBody)
			}
			response = `<RegisterVesselResponse><registered>false</registered><code>VESSEL_EXISTS</code><message>Existing</message></RegisterVesselResponse>`
		case strings.Contains(xmlBody, "SubmitCustomsDeclarationRequest"):
			operations = append(operations, "submit")
			response = `<SubmitCustomsDeclarationResponse><accepted>false</accepted><code>DECLARATION_EXISTS</code><message>Existing</message></SubmitCustomsDeclarationResponse>`
		case strings.Contains(xmlBody, "VerifyCustomsDeclarationRequest"):
			operations = append(operations, "verify")
			response = `<VerifyCustomsDeclarationResponse><verified>true</verified><code>OK</code><message>Verified</message></VerifyCustomsDeclarationResponse>`
		case strings.Contains(xmlBody, "ValidateCargoClearanceRequest"):
			operations = append(operations, "clear")
			response = `<ValidateCargoClearanceResponse><cleared>true</cleared><code>OK</code><message>Cleared</message></ValidateCargoClearanceResponse>`
		default:
			http.Error(w, "unknown SOAP operation", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		_, _ = fmt.Fprintf(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body>%s</soap:Body></soap:Envelope>`, response)
	}))
	defer server.Close()

	client := NewSOAPClient(server.URL)
	profile := testVesselProfile()
	profile.Name = "A&B Vessel"
	ctx := context.Background()
	if err := client.RegisterVessel(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if err := client.SubmitDeclaration(ctx, profile, "ARR-1234567"); err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyDeclaration(ctx, "ARR-1234567"); err != nil {
		t.Fatal(err)
	}
	if err := client.ClearCargo(ctx, "ARR-1234567"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(operations, ",") != "register,submit,verify,clear" {
		t.Fatalf("unexpected SOAP operation order: %v", operations)
	}
}

func TestSOAPClientSurfacesCustomsRejection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><d:VerifyCustomsDeclarationResponse xmlns:d="https://smartport.example.com/douane"><verified>false</verified><code>DOCUMENTS_INCOMPLETE</code><message>Missing documents</message></d:VerifyCustomsDeclarationResponse></soap:Body></soap:Envelope>`)
	}))
	defer server.Close()
	err := NewSOAPClient(server.URL).VerifyDeclaration(context.Background(), "ARR-1234567")
	if err == nil || !strings.Contains(err.Error(), "DOCUMENTS_INCOMPLETE") {
		t.Fatalf("expected customs rejection to be returned, got %v", err)
	}
}
