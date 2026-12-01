package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const douaneNamespace = "https://smartport.example.com/douane"

type SOAPClient struct {
	endpoint   string
	httpClient *http.Client
}

func NewSOAPClient(endpoint string) *SOAPClient {
	return &SOAPClient{
		endpoint: strings.TrimRight(endpoint, "/"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *SOAPClient) RegisterVessel(ctx context.Context, profile VesselProfile) error {
	response, err := c.call(ctx, "RegisterVesselRequest", []soapField{
		{name: "imo", value: profile.IMO},
		{name: "name", value: profile.Name},
		{name: "flag", value: profile.Flag},
		{name: "vesselType", value: profile.VesselType},
	})
	if err != nil {
		return err
	}
	result := response.Body.RegisterVessel
	if result.Registered || result.Code == "VESSEL_EXISTS" {
		return nil
	}
	return soapResultError("register vessel", result.Code, result.Message)
}

func (c *SOAPClient) SubmitDeclaration(ctx context.Context, profile VesselProfile, number string) error {
	response, err := c.call(ctx, "SubmitCustomsDeclarationRequest", []soapField{
		{name: "declarationNumber", value: number},
		{name: "vesselIMO", value: profile.IMO},
		{name: "cargoDescription", value: profile.CargoDescription},
		{name: "documentReference", value: profile.DocumentReference},
	})
	if err != nil {
		return err
	}
	result := response.Body.SubmitDeclaration
	if result.Accepted || result.Code == "DECLARATION_EXISTS" {
		return nil
	}
	return soapResultError("submit customs declaration", result.Code, result.Message)
}

func (c *SOAPClient) VerifyDeclaration(ctx context.Context, number string) error {
	response, err := c.call(ctx, "VerifyCustomsDeclarationRequest", []soapField{
		{name: "declarationNumber", value: number},
	})
	if err != nil {
		return err
	}
	result := response.Body.VerifyDeclaration
	if !result.Verified {
		return soapResultError("verify customs declaration", result.Code, result.Message)
	}
	return nil
}

func (c *SOAPClient) ClearCargo(ctx context.Context, number string) error {
	response, err := c.call(ctx, "ValidateCargoClearanceRequest", []soapField{
		{name: "declarationNumber", value: number},
	})
	if err != nil {
		return err
	}
	result := response.Body.ValidateClearance
	if !result.Cleared {
		return soapResultError("validate cargo clearance", result.Code, result.Message)
	}
	return nil
}

func (c *SOAPClient) call(ctx context.Context, operation string, fields []soapField) (*soapEnvelope, error) {
	payload, err := soapRequest(operation, fields)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create SOAP %s request: %w", operation, err)
	}
	request.Header.Set("Content-Type", "text/xml; charset=utf-8")
	request.Header.Set("Accept", "text/xml")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("SOAP %s request: %w", operation, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read SOAP %s response: %w", operation, err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("SOAP %s returned HTTP %d: %s", operation, response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var envelope soapEnvelope
	if err := xml.Unmarshal(responseBody, &envelope); err != nil {
		return nil, fmt.Errorf("decode SOAP %s response: %w", operation, err)
	}
	if envelope.Body.Fault.FaultString != "" {
		return nil, fmt.Errorf("SOAP %s fault: %s", operation, envelope.Body.Fault.FaultString)
	}
	return &envelope, nil
}

func soapRequest(operation string, fields []soapField) ([]byte, error) {
	var body bytes.Buffer
	if _, err := body.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">` +
		`<soap:Header/><soap:Body><d:` + operation + ` xmlns:d="` + douaneNamespace + `">`); err != nil {
		return nil, err
	}
	for _, field := range fields {
		if _, err := body.WriteString("<d:" + field.name + ">"); err != nil {
			return nil, err
		}
		if err := xml.EscapeText(&body, []byte(field.value)); err != nil {
			return nil, err
		}
		if _, err := body.WriteString("</d:" + field.name + ">"); err != nil {
			return nil, err
		}
	}
	if _, err := body.WriteString(`</d:` + operation + `></soap:Body></soap:Envelope>`); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}

func soapResultError(operation, code, message string) error {
	code = strings.TrimSpace(code)
	message = strings.TrimSpace(message)
	if code == "" {
		code = "UNKNOWN"
	}
	if message == "" {
		message = "SOAP service rejected the operation"
	}
	return fmt.Errorf("%s failed [%s]: %s", operation, code, message)
}

type soapField struct {
	name  string
	value string
}

type soapEnvelope struct {
	Body struct {
		RegisterVessel struct {
			Registered bool   `xml:"registered"`
			Code       string `xml:"code"`
			Message    string `xml:"message"`
		} `xml:"RegisterVesselResponse"`
		SubmitDeclaration struct {
			Accepted bool   `xml:"accepted"`
			Code     string `xml:"code"`
			Message  string `xml:"message"`
		} `xml:"SubmitCustomsDeclarationResponse"`
		VerifyDeclaration struct {
			Verified bool   `xml:"verified"`
			Code     string `xml:"code"`
			Message  string `xml:"message"`
		} `xml:"VerifyCustomsDeclarationResponse"`
		ValidateClearance struct {
			Cleared bool   `xml:"cleared"`
			Code    string `xml:"code"`
			Message string `xml:"message"`
		} `xml:"ValidateCargoClearanceResponse"`
		Fault struct {
			FaultString string `xml:"faultstring"`
		} `xml:"Fault"`
	} `xml:"Body"`
}
