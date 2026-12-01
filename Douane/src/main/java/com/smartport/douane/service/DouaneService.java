package com.smartport.douane.service;

import com.smartport.douane.domain.CustomsDeclaration;
import com.smartport.douane.domain.CustomsDeclarationRepository;
import com.smartport.douane.domain.VesselRegistration;
import com.smartport.douane.domain.VesselRegistrationRepository;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Instant;
import java.util.List;

@Service
public class DouaneService {
    private final VesselRegistrationRepository vesselRepository;
    private final CustomsDeclarationRepository declarationRepository;

    public DouaneService(
            VesselRegistrationRepository vesselRepository,
            CustomsDeclarationRepository declarationRepository) {
        this.vesselRepository = vesselRepository;
        this.declarationRepository = declarationRepository;
    }

    @Transactional
    public VesselRegistration registerVessel(String imoValue, String nameValue, String flagValue, String typeValue) {
        String imo = required(imoValue, "IMO");
        if (!imo.matches("[0-9]{7}")) {
            throw new DouaneException("INVALID_IMO", "IMO must contain exactly seven digits");
        }
        String name = required(nameValue, "name");
        String flag = required(flagValue, "flag");
        String vesselType = required(typeValue, "vessel type");
        if (name.length() > 120 || flag.length() > 80 || vesselType.length() > 80) {
            throw new DouaneException("INVALID_VESSEL", "Vessel name, flag, or type exceeds the supported length");
        }
        if (vesselRepository.existsById(imo)) {
            throw new DouaneException("VESSEL_EXISTS", "A vessel with this IMO is already registered");
        }

        VesselRegistration vessel = new VesselRegistration(imo, name, flag, vesselType, Instant.now());
        try {
            return vesselRepository.saveAndFlush(vessel);
        } catch (DataIntegrityViolationException exception) {
            throw new DouaneException("VESSEL_EXISTS", "A vessel with this IMO is already registered");
        }
    }

    @Transactional
    public CustomsDeclaration submitDeclaration(
            String numberValue,
            String imoValue,
            String cargoValue,
            String documentValue) {
        String number = required(numberValue, "declaration number");
        if (number.length() > 64) {
            throw new DouaneException("INVALID_DECLARATION", "Declaration number cannot exceed 64 characters");
        }
        String imo = required(imoValue, "IMO");
        if (!imo.matches("[0-9]{7}")) {
            throw new DouaneException("INVALID_IMO", "IMO must contain exactly seven digits");
        }
        if (!vesselRepository.existsById(imo)) {
            throw new DouaneException("VESSEL_NOT_REGISTERED", "The vessel must be registered before declaring cargo");
        }
        String cargoDescription = required(cargoValue, "cargo description");
        if (cargoDescription.length() > 500) {
            throw new DouaneException("INVALID_DECLARATION", "Cargo description cannot exceed 500 characters");
        }
        String documentReference = required(documentValue, "document reference");
        if (documentReference.length() > 120) {
            throw new DouaneException("INVALID_DECLARATION", "Document reference cannot exceed 120 characters");
        }
        if (declarationRepository.existsById(number)) {
            throw new DouaneException("DECLARATION_EXISTS", "A declaration with this number already exists");
        }

        CustomsDeclaration declaration = new CustomsDeclaration(
                number, imo, cargoDescription, documentReference, Instant.now());
        try {
            return declarationRepository.saveAndFlush(declaration);
        } catch (DataIntegrityViolationException exception) {
            throw new DouaneException("DECLARATION_EXISTS", "A declaration with this number already exists");
        }
    }

    @Transactional
    public CustomsDeclaration verifyCustomsDeclaration(String numberValue) {
        CustomsDeclaration declaration = getDeclaration(numberValue);
        if (declaration.getCargoDescription().isBlank() || declaration.getDocumentReference().isBlank()) {
            throw new DouaneException("DOCUMENTS_INCOMPLETE", "Required cargo and document details are missing");
        }
        if (!vesselRepository.existsById(declaration.getVesselImo())) {
            throw new DouaneException("VESSEL_NOT_REGISTERED", "The declared vessel is not registered");
        }
        if (!"VERIFIED".equals(declaration.getCustomsStatus())) {
            declaration.markVerified(Instant.now());
            declaration = declarationRepository.save(declaration);
        }
        return declaration;
    }

    @Transactional
    public CustomsDeclaration validateCargoClearance(String numberValue) {
        CustomsDeclaration declaration = getDeclaration(numberValue);
        if (!"VERIFIED".equals(declaration.getCustomsStatus())) {
            throw new DouaneException("DECLARATION_NOT_VERIFIED", "Verify the customs declaration before clearing cargo");
        }
        if (!"CLEARED".equals(declaration.getClearanceStatus())) {
            declaration.markCleared(Instant.now());
            declaration = declarationRepository.save(declaration);
        }
        return declaration;
    }

    @Transactional(readOnly = true)
    public VesselHistory getVesselHistory(String imoValue) {
        String imo = required(imoValue, "IMO");
        if (!imo.matches("[0-9]{7}")) {
            throw new DouaneException("INVALID_IMO", "IMO must contain exactly seven digits");
        }
        VesselRegistration vessel = vesselRepository.findById(imo)
                .orElseThrow(() -> new DouaneException("VESSEL_NOT_FOUND", "No official record exists for this vessel"));
        return new VesselHistory(vessel, declarationRepository.findByVesselImoOrderBySubmittedAtDesc(imo));
    }

    private CustomsDeclaration getDeclaration(String numberValue) {
        String number = required(numberValue, "declaration number");
        return declarationRepository.findById(number)
                .orElseThrow(() -> new DouaneException("DECLARATION_NOT_FOUND", "No customs declaration exists with this number"));
    }

    private String required(String value, String field) {
        if (value == null || value.isBlank()) {
            throw new DouaneException("INVALID_INPUT", field + " is required");
        }
        return value.trim();
    }

    public record VesselHistory(VesselRegistration vessel, List<CustomsDeclaration> declarations) {
    }
}
