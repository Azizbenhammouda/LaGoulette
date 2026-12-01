package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type DashboardVessel struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	ImoNumber        string               `json:"imoNumber"`
	Flag             string               `json:"flag"`
	VesselType       string               `json:"vesselType"`
	Status           string               `json:"status"`
	Eta              string               `json:"eta"`
	Berth            *DashboardBerth      `json:"berth"`
	Containers       []DashboardContainer `json:"containers"`
	ContainerCount   int                  `json:"containerCount"`
	CustomsClearance string               `json:"customsClearance"`
	Trucks           []DashboardTruck     `json:"trucks"`
	Alerts           []DashboardAlert     `json:"alerts"`
}

type DashboardBerth struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Terminal string `json:"terminal"`
	Status   string `json:"status"`
}

type DashboardContainer struct {
	ID              string `json:"id"`
	ContainerNumber string `json:"containerNumber"`
	CargoType       string `json:"cargoType"`
	Status          string `json:"status"`
	CustomsStatus   string `json:"customsStatus"`
}

type DashboardTruck struct {
	ID          string `json:"id"`
	ContainerID string `json:"containerId"`
	TruckPlate  string `json:"truckPlate"`
	DriverName  string `json:"driverName"`
	ScheduledAt string `json:"scheduledAt"`
	Status      string `json:"status"`
}

type DashboardAlert struct {
	ID        string  `json:"id"`
	VesselID  *string `json:"vesselId"`
	Message   string  `json:"message"`
	Severity  string  `json:"severity"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"createdAt"`
}

type GraphQLClient struct {
	queryURL string
	syncURL  string
	client   *http.Client
}

func NewGraphQLClient(queryURL, syncURL string) *GraphQLClient {
	return &GraphQLClient{
		queryURL: queryURL,
		syncURL:  syncURL,
		client:   &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *GraphQLClient) SyncVessel(ctx context.Context, vessel DashboardVessel) error {
	if err := c.postJSON(ctx, c.syncURL, vessel, nil); err != nil {
		return fmt.Errorf("publish vessel to GraphQL service: %w", err)
	}
	result, err := c.QueryVessel(ctx, vessel.ID)
	if err != nil {
		return fmt.Errorf("verify vessel through GraphQL: %w", err)
	}
	if result.ID != vessel.ID || result.ImoNumber != vessel.ImoNumber ||
		result.Berth == nil || result.ContainerCount != len(vessel.Containers) {
		return fmt.Errorf("GraphQL returned an incomplete consolidated vessel profile")
	}
	return nil
}

func (c *GraphQLClient) QueryVessel(ctx context.Context, id string) (DashboardVessel, error) {
	const query = `query VesselProfile($id: ID!) {
		vessel(id: $id) {
			id name imoNumber flag vesselType status eta
			berth { id name terminal status }
			containerCount customsClearance
			containers { id containerNumber cargoType status customsStatus }
			trucks { id containerId truckPlate driverName scheduledAt status }
			alerts { id vesselId message severity status createdAt }
		}
	}`
	requestBody := map[string]any{
		"query": query,
		"variables": map[string]string{
			"id": id,
		},
	}
	var response struct {
		Data struct {
			Vessel *DashboardVessel `json:"vessel"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := c.postJSON(ctx, c.queryURL, requestBody, &response); err != nil {
		return DashboardVessel{}, err
	}
	if len(response.Errors) > 0 {
		messages := make([]string, 0, len(response.Errors))
		for _, graphError := range response.Errors {
			messages = append(messages, graphError.Message)
		}
		return DashboardVessel{}, fmt.Errorf("GraphQL query errors: %s", strings.Join(messages, "; "))
	}
	if response.Data.Vessel == nil {
		return DashboardVessel{}, fmt.Errorf("GraphQL has no vessel with ID %q", id)
	}
	return *response.Data.Vessel, nil
}

func (c *GraphQLClient) postJSON(ctx context.Context, endpoint string, input, output any) error {
	encoded, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode GraphQL request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create GraphQL request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return fmt.Errorf("POST %s: %w", endpoint, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read GraphQL response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("GraphQL endpoint returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	if output != nil && len(responseBody) > 0 {
		if err := json.Unmarshal(responseBody, output); err != nil {
			return fmt.Errorf("decode GraphQL response: %w", err)
		}
	}
	return nil
}
