package main

import (
	"fmt"
	"strings"
	"time"
)

const arrivalAlertCode = "VESSEL_ARRIVAL_ZONE_ENTERED"

type ContainerManifest struct {
	ContainerNumber string `json:"containerNumber"`
	CargoType       string `json:"cargoType"`
}

type VesselProfile struct {
	AssetID           string              `json:"assetId"`
	IMO               string              `json:"imo"`
	Name              string              `json:"name"`
	Flag              string              `json:"flag"`
	VesselType        string              `json:"vesselType"`
	CargoDescription  string              `json:"cargoDescription"`
	DocumentReference string              `json:"documentReference"`
	Containers        []ContainerManifest `json:"containers"`
}

type Workflow struct {
	ID              string              `json:"id"`
	AlertID         string              `json:"-"`
	AssetID         string              `json:"assetId"`
	VesselID        string              `json:"vesselId,omitempty"`
	IMO             string              `json:"imo,omitempty"`
	VesselName      string              `json:"vesselName,omitempty"`
	Status          string              `json:"status"`
	Stage           string              `json:"stage"`
	ETA             time.Time           `json:"eta,omitempty"`
	Latitude        float64             `json:"latitude"`
	Longitude       float64             `json:"longitude"`
	SpeedKnots      float64             `json:"speedKnots"`
	CustomsStatus   string              `json:"customsStatus,omitempty"`
	ClearanceStatus string              `json:"clearanceStatus,omitempty"`
	BerthName       string              `json:"berthName,omitempty"`
	Terminal        string              `json:"terminal,omitempty"`
	ContainerCount  int                 `json:"containerCount"`
	Containers      []ContainerProgress `json:"containers"`
	Events          []WorkflowEvent     `json:"events"`
	Error           string              `json:"error,omitempty"`
	UpdatedAt       time.Time           `json:"updatedAt"`
}

type ContainerProgress struct {
	ContainerNumber string    `json:"containerNumber"`
	CargoType       string    `json:"cargoType"`
	Status          string    `json:"status"`
	CustomsStatus   string    `json:"customsStatus"`
	ScheduledAt     time.Time `json:"scheduledAt"`
}

type WorkflowEvent struct {
	At      time.Time `json:"at"`
	Stage   string    `json:"stage"`
	Status  string    `json:"status"`
	Message string    `json:"message"`
}

func validateProfile(profile VesselProfile) error {
	profile.AssetID = strings.TrimSpace(profile.AssetID)
	profile.IMO = strings.TrimSpace(profile.IMO)
	if profile.AssetID == "" || profile.Name == "" || profile.Flag == "" || profile.VesselType == "" {
		return fmt.Errorf("assetId, name, flag, and vesselType are required")
	}
	if len(profile.IMO) != 7 {
		return fmt.Errorf("IMO must contain exactly seven digits")
	}
	for _, character := range profile.IMO {
		if character < '0' || character > '9' {
			return fmt.Errorf("IMO must contain exactly seven digits")
		}
	}
	if strings.TrimSpace(profile.CargoDescription) == "" || strings.TrimSpace(profile.DocumentReference) == "" {
		return fmt.Errorf("cargoDescription and documentReference are required")
	}
	if len(profile.Containers) == 0 {
		return fmt.Errorf("at least one container is required")
	}
	seen := make(map[string]struct{}, len(profile.Containers))
	for _, container := range profile.Containers {
		number := strings.TrimSpace(container.ContainerNumber)
		if number == "" {
			return fmt.Errorf("containerNumber is required")
		}
		switch strings.ToUpper(strings.TrimSpace(container.CargoType)) {
		case "GENERAL", "REEFER", "HAZARDOUS", "BULK":
		default:
			return fmt.Errorf("container %s has unsupported cargo type %q", number, container.CargoType)
		}
		if _, exists := seen[number]; exists {
			return fmt.Errorf("duplicate container number %s", number)
		}
		seen[number] = struct{}{}
	}
	return nil
}
