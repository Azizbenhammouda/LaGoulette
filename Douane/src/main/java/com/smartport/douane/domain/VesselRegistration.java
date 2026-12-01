package com.smartport.douane.domain;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;

import java.time.Instant;

@Entity
@Table(name = "official_vessels")
public class VesselRegistration {
    @Id
    @Column(name = "imo", nullable = false, length = 7)
    private String imo;

    @Column(nullable = false, length = 120)
    private String name;

    @Column(nullable = false, length = 80)
    private String flag;

    @Column(name = "vessel_type", nullable = false, length = 80)
    private String vesselType;

    @Column(name = "registered_at", nullable = false)
    private Instant registeredAt;

    protected VesselRegistration() {
    }

    public VesselRegistration(String imo, String name, String flag, String vesselType, Instant registeredAt) {
        this.imo = imo;
        this.name = name;
        this.flag = flag;
        this.vesselType = vesselType;
        this.registeredAt = registeredAt;
    }

    public String getImo() {
        return imo;
    }

    public String getName() {
        return name;
    }

    public String getFlag() {
        return flag;
    }

    public String getVesselType() {
        return vesselType;
    }

    public Instant getRegisteredAt() {
        return registeredAt;
    }
}
