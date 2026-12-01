package com.smartport.douane.soap;

import com.smartport.douane.domain.CustomsDeclaration;
import com.smartport.douane.domain.VesselRegistration;
import com.smartport.douane.service.DouaneException;
import com.smartport.douane.service.DouaneService;
import com.smartport.douane.service.DouaneService.VesselHistory;
import org.springframework.ws.server.endpoint.annotation.Endpoint;
import org.springframework.ws.server.endpoint.annotation.PayloadRoot;
import org.springframework.ws.server.endpoint.annotation.RequestPayload;
import org.springframework.ws.server.endpoint.annotation.ResponsePayload;

import java.time.format.DateTimeFormatter;

@Endpoint
public class DouaneEndpoint {
    private final DouaneService service;

    public DouaneEndpoint(DouaneService service) {
        this.service = service;
    }

    @PayloadRoot(namespace = DouaneNamespace.URI, localPart = "RegisterVesselRequest")
    @ResponsePayload
    public SoapMessages.RegisterVesselResponse registerVessel(
            @RequestPayload SoapMessages.RegisterVesselRequest request) {
        SoapMessages.RegisterVesselResponse response = new SoapMessages.RegisterVesselResponse();
        try {
            VesselRegistration vessel = service.registerVessel(
                    request.imo, request.name, request.flag, request.vesselType);
            response.registered = true;
            response.code = "OK";
            response.message = "Official vessel registration created";
            response.vessel = toVesselRecord(vessel);
        } catch (DouaneException exception) {
            response.code = exception.getCode();
            response.message = exception.getMessage();
        }
        return response;
    }

    @PayloadRoot(namespace = DouaneNamespace.URI, localPart = "SubmitCustomsDeclarationRequest")
    @ResponsePayload
    public SoapMessages.SubmitCustomsDeclarationResponse submitCustomsDeclaration(
            @RequestPayload SoapMessages.SubmitCustomsDeclarationRequest request) {
        SoapMessages.SubmitCustomsDeclarationResponse response = new SoapMessages.SubmitCustomsDeclarationResponse();
        try {
            CustomsDeclaration declaration = service.submitDeclaration(
                    request.declarationNumber,
                    request.vesselIMO,
                    request.cargoDescription,
                    request.documentReference);
            response.accepted = true;
            response.code = "OK";
            response.message = "Customs declaration submitted";
            response.declaration = toDeclarationRecord(declaration);
        } catch (DouaneException exception) {
            response.code = exception.getCode();
            response.message = exception.getMessage();
        }
        return response;
    }

    @PayloadRoot(namespace = DouaneNamespace.URI, localPart = "VerifyCustomsDeclarationRequest")
    @ResponsePayload
    public SoapMessages.VerifyCustomsDeclarationResponse verifyCustomsDeclaration(
            @RequestPayload SoapMessages.VerifyCustomsDeclarationRequest request) {
        SoapMessages.VerifyCustomsDeclarationResponse response = new SoapMessages.VerifyCustomsDeclarationResponse();
        try {
            CustomsDeclaration declaration = service.verifyCustomsDeclaration(request.declarationNumber);
            response.verified = true;
            response.code = "OK";
            response.message = "Customs declaration and required documentation verified";
            response.declaration = toDeclarationRecord(declaration);
        } catch (DouaneException exception) {
            response.code = exception.getCode();
            response.message = exception.getMessage();
        }
        return response;
    }

    @PayloadRoot(namespace = DouaneNamespace.URI, localPart = "ValidateCargoClearanceRequest")
    @ResponsePayload
    public SoapMessages.ValidateCargoClearanceResponse validateCargoClearance(
            @RequestPayload SoapMessages.ValidateCargoClearanceRequest request) {
        SoapMessages.ValidateCargoClearanceResponse response = new SoapMessages.ValidateCargoClearanceResponse();
        try {
            CustomsDeclaration declaration = service.validateCargoClearance(request.declarationNumber);
            response.cleared = true;
            response.code = "OK";
            response.message = "Cargo clearance validated";
            response.declaration = toDeclarationRecord(declaration);
        } catch (DouaneException exception) {
            response.code = exception.getCode();
            response.message = exception.getMessage();
        }
        return response;
    }

    @PayloadRoot(namespace = DouaneNamespace.URI, localPart = "GetVesselHistoryRequest")
    @ResponsePayload
    public SoapMessages.GetVesselHistoryResponse getVesselHistory(
            @RequestPayload SoapMessages.GetVesselHistoryRequest request) {
        SoapMessages.GetVesselHistoryResponse response = new SoapMessages.GetVesselHistoryResponse();
        try {
            VesselHistory history = service.getVesselHistory(request.imo);
            response.found = true;
            response.code = "OK";
            response.message = "Official vessel history retrieved";
            response.vessel = toVesselRecord(history.vessel());
            response.declarations = history.declarations().stream().map(this::toDeclarationRecord).toList();
        } catch (DouaneException exception) {
            response.code = exception.getCode();
            response.message = exception.getMessage();
        }
        return response;
    }

    private SoapMessages.VesselRecord toVesselRecord(VesselRegistration vessel) {
        SoapMessages.VesselRecord record = new SoapMessages.VesselRecord();
        record.imo = vessel.getImo();
        record.name = vessel.getName();
        record.flag = vessel.getFlag();
        record.vesselType = vessel.getVesselType();
        record.registeredAt = DateTimeFormatter.ISO_INSTANT.format(vessel.getRegisteredAt());
        return record;
    }

    private SoapMessages.DeclarationRecord toDeclarationRecord(CustomsDeclaration declaration) {
        SoapMessages.DeclarationRecord record = new SoapMessages.DeclarationRecord();
        record.declarationNumber = declaration.getDeclarationNumber();
        record.vesselIMO = declaration.getVesselImo();
        record.cargoDescription = declaration.getCargoDescription();
        record.documentReference = declaration.getDocumentReference();
        record.customsStatus = declaration.getCustomsStatus();
        record.clearanceStatus = declaration.getClearanceStatus();
        record.submittedAt = DateTimeFormatter.ISO_INSTANT.format(declaration.getSubmittedAt());
        record.verifiedAt = formatInstant(declaration.getVerifiedAt());
        record.clearedAt = formatInstant(declaration.getClearedAt());
        return record;
    }

    private String formatInstant(java.time.Instant value) {
        return value == null ? null : DateTimeFormatter.ISO_INSTANT.format(value);
    }
}
