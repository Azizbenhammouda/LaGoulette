package com.smartport.douane.soap;

import jakarta.xml.bind.annotation.XmlAccessType;
import jakarta.xml.bind.annotation.XmlAccessorType;
import jakarta.xml.bind.annotation.XmlElement;
import jakarta.xml.bind.annotation.XmlRootElement;

import java.util.ArrayList;
import java.util.List;

public final class SoapMessages {
    private SoapMessages() {
    }

    @XmlRootElement(name = "RegisterVesselRequest", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class RegisterVesselRequest {
        public String imo;
        public String name;
        public String flag;
        public String vesselType;
    }

    @XmlRootElement(name = "RegisterVesselResponse", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class RegisterVesselResponse {
        public boolean registered;
        public String code;
        public String message;
        public VesselRecord vessel;
    }

    @XmlRootElement(name = "SubmitCustomsDeclarationRequest", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class SubmitCustomsDeclarationRequest {
        public String declarationNumber;
        public String vesselIMO;
        public String cargoDescription;
        public String documentReference;
    }

    @XmlRootElement(name = "SubmitCustomsDeclarationResponse", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class SubmitCustomsDeclarationResponse {
        public boolean accepted;
        public String code;
        public String message;
        public DeclarationRecord declaration;
    }

    @XmlRootElement(name = "VerifyCustomsDeclarationRequest", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class VerifyCustomsDeclarationRequest {
        public String declarationNumber;
    }

    @XmlRootElement(name = "VerifyCustomsDeclarationResponse", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class VerifyCustomsDeclarationResponse {
        public boolean verified;
        public String code;
        public String message;
        public DeclarationRecord declaration;
    }

    @XmlRootElement(name = "ValidateCargoClearanceRequest", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class ValidateCargoClearanceRequest {
        public String declarationNumber;
    }

    @XmlRootElement(name = "ValidateCargoClearanceResponse", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class ValidateCargoClearanceResponse {
        public boolean cleared;
        public String code;
        public String message;
        public DeclarationRecord declaration;
    }

    @XmlRootElement(name = "GetVesselHistoryRequest", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class GetVesselHistoryRequest {
        public String imo;
    }

    @XmlRootElement(name = "GetVesselHistoryResponse", namespace = DouaneNamespace.URI)
    @XmlAccessorType(XmlAccessType.FIELD)
    public static class GetVesselHistoryResponse {
        public boolean found;
        public String code;
        public String message;
        public VesselRecord vessel;
        @XmlElement(name = "declaration")
        public List<DeclarationRecord> declarations = new ArrayList<>();
    }

    @XmlAccessorType(XmlAccessType.FIELD)
    public static class VesselRecord {
        public String imo;
        public String name;
        public String flag;
        public String vesselType;
        public String registeredAt;
    }

    @XmlAccessorType(XmlAccessType.FIELD)
    public static class DeclarationRecord {
        public String declarationNumber;
        public String vesselIMO;
        public String cargoDescription;
        public String documentReference;
        public String customsStatus;
        public String clearanceStatus;
        public String submittedAt;
        public String verifiedAt;
        public String clearedAt;
    }
}
