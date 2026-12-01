package graph

import (
	"fmt"
	"strings"

	"portAnalytics/graph/model"
)

func (r *Resolver) UpsertWorkflowVessel(input *model.Vessel) error {
	if input == nil || strings.TrimSpace(input.ID) == "" ||
		strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.ImoNumber) == "" {
		return fmt.Errorf("workflow vessel id, name, and IMO are required")
	}

	vessel := cloneWorkflowVessel(input)
	r.mu.Lock()
	defer r.mu.Unlock()

	vessels := append([]*model.Vessel(nil), r.vessels...)
	found := false
	for index, existing := range vessels {
		if existing.ID == vessel.ID || existing.ImoNumber == vessel.ImoNumber {
			vessels[index] = vessel
			found = true
			break
		}
	}
	if !found {
		vessels = append(vessels, vessel)
	}
	r.vessels = vessels

	if vessel.Berth != nil {
		berths := append([]*model.Berth(nil), r.berths...)
		found = false
		for index, existing := range berths {
			if existing.ID == vessel.Berth.ID {
				berths[index] = cloneBerth(vessel.Berth)
				found = true
				break
			}
		}
		if !found {
			berths = append(berths, cloneBerth(vessel.Berth))
		}
		r.berths = berths
	}

	containers := cloneContainerMap(r.containers)
	containers[vessel.ID] = append([]*model.Container(nil), vessel.Containers...)
	r.containers = containers

	trucks := cloneTruckMap(r.trucks)
	for _, container := range vessel.Containers {
		trucks[container.ID] = nil
	}
	for _, appointment := range vessel.Trucks {
		trucks[appointment.ContainerID] = append(trucks[appointment.ContainerID], appointment)
	}
	r.trucks = trucks

	alerts := cloneAlertMap(r.alerts)
	alerts[vessel.ID] = append([]*model.OperationalAlert(nil), vessel.Alerts...)
	r.alerts = alerts
	return nil
}

func cloneWorkflowVessel(input *model.Vessel) *model.Vessel {
	vessel := *input
	if input.Flag != nil {
		value := *input.Flag
		vessel.Flag = &value
	}
	if input.VesselType != nil {
		value := *input.VesselType
		vessel.VesselType = &value
	}
	if input.Eta != nil {
		value := *input.Eta
		vessel.Eta = &value
	}
	if input.Departure != nil {
		value := *input.Departure
		vessel.Departure = &value
	}
	if input.Berth != nil {
		vessel.Berth = cloneBerth(input.Berth)
	}
	vessel.Containers = make([]*model.Container, 0, len(input.Containers))
	for _, container := range input.Containers {
		if container == nil {
			continue
		}
		copy := *container
		vessel.Containers = append(vessel.Containers, &copy)
	}
	vessel.Trucks = make([]*model.TruckAppointment, 0, len(input.Trucks))
	for _, truck := range input.Trucks {
		if truck == nil {
			continue
		}
		copy := *truck
		vessel.Trucks = append(vessel.Trucks, &copy)
	}
	vessel.Alerts = make([]*model.OperationalAlert, 0, len(input.Alerts))
	for _, alert := range input.Alerts {
		if alert == nil {
			continue
		}
		copy := *alert
		if alert.VesselID != nil {
			value := *alert.VesselID
			copy.VesselID = &value
		}
		vessel.Alerts = append(vessel.Alerts, &copy)
	}
	return &vessel
}

func cloneBerth(input *model.Berth) *model.Berth {
	if input == nil {
		return nil
	}
	copy := *input
	return &copy
}

func cloneContainerMap(input map[string][]*model.Container) map[string][]*model.Container {
	result := make(map[string][]*model.Container, len(input))
	for key, containers := range input {
		result[key] = containers
	}
	return result
}

func cloneTruckMap(input map[string][]*model.TruckAppointment) map[string][]*model.TruckAppointment {
	result := make(map[string][]*model.TruckAppointment, len(input))
	for key, appointments := range input {
		result[key] = appointments
	}
	return result
}

func cloneAlertMap(input map[string][]*model.OperationalAlert) map[string][]*model.OperationalAlert {
	result := make(map[string][]*model.OperationalAlert, len(input))
	for key, alerts := range input {
		result[key] = alerts
	}
	return result
}
