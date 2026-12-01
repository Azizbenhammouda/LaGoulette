package com.smartport.douane.domain;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Index;
import jakarta.persistence.Table;

import java.time.Instant;

@Entity
@Table(
        name = "customs_declarations",
        indexes = @Index(name = "idx_declaration_vessel_imo", columnList = "vessel_imo"))
public class CustomsDeclaration {
    @Id
    @Column(name = "declaration_number", nullable = false, length = 64)
    private String declarationNumber;

    @Column(name = "vessel_imo", nullable = false, length = 7)
    private String vesselImo;

    @Column(name = "cargo_description", nullable = false, length = 500)
    private String cargoDescription;

    @Column(name = "document_reference", nullable = false, length = 120)
    private String documentReference;

    @Column(name = "customs_status", nullable = false, length = 24)
    private String customsStatus;

    @Column(name = "clearance_status", nullable = false, length = 24)
    private String clearanceStatus;

    @Column(name = "submitted_at", nullable = false)
    private Instant submittedAt;

    @Column(name = "verified_at")
    private Instant verifiedAt;

    @Column(name = "cleared_at")
    private Instant clearedAt;

    protected CustomsDeclaration() {
    }

    public CustomsDeclaration(
            String declarationNumber,
            String vesselImo,
            String cargoDescription,
            String documentReference,
            Instant submittedAt) {
        this.declarationNumber = declarationNumber;
        this.vesselImo = vesselImo;
        this.cargoDescription = cargoDescription;
        this.documentReference = documentReference;
        this.customsStatus = "SUBMITTED";
        this.clearanceStatus = "PENDING";
        this.submittedAt = submittedAt;
    }

    public String getDeclarationNumber() {
        return declarationNumber;
    }

    public String getVesselImo() {
        return vesselImo;
    }

    public String getCargoDescription() {
        return cargoDescription;
    }

    public String getDocumentReference() {
        return documentReference;
    }

    public String getCustomsStatus() {
        return customsStatus;
    }

    public String getClearanceStatus() {
        return clearanceStatus;
    }

    public Instant getSubmittedAt() {
        return submittedAt;
    }

    public Instant getVerifiedAt() {
        return verifiedAt;
    }

    public Instant getClearedAt() {
        return clearedAt;
    }

    public void markVerified(Instant verifiedAt) {
        this.customsStatus = "VERIFIED";
        this.verifiedAt = verifiedAt;
    }

    public void markCleared(Instant clearedAt) {
        this.clearanceStatus = "CLEARED";
        this.clearedAt = clearedAt;
    }
}
