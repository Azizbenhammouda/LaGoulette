package com.smartport.douane;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

@SpringBootTest(
        webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = {
                "spring.datasource.url=jdbc:h2:mem:douane-test;DB_CLOSE_DELAY=-1",
                "spring.jpa.hibernate.ddl-auto=create-drop"
        })
class DouaneSoapIntegrationTest {
    private static final String NAMESPACE = "https://smartport.example.com/douane";

    @Value("${local.server.port}")
    private int port;

    private final HttpClient httpClient = HttpClient.newHttpClient();

    @Test
    void publishesWsdlAndSupportsRegulatoryWorkflow() throws Exception {
        HttpResponse<String> wsdl = httpClient.send(
                HttpRequest.newBuilder(URI.create(endpoint() + "/douane.wsdl")).GET().build(),
                HttpResponse.BodyHandlers.ofString());
        assertEquals(200, wsdl.statusCode());
        assertTrue(wsdl.body().contains("RegisterVesselRequest"));
        assertTrue(wsdl.body().contains("SubmitCustomsDeclarationRequest"));
        assertTrue(wsdl.body().contains("VerifyCustomsDeclarationRequest"));
        assertTrue(wsdl.body().contains("ValidateCargoClearanceRequest"));
        assertTrue(wsdl.body().contains("GetVesselHistoryRequest"));

        String invalidVesselResponse = postSoap("""
                <d:RegisterVesselRequest xmlns:d="%s">
                    <d:imo>1234</d:imo>
                    <d:name>Invalid Vessel</d:name>
                    <d:flag>Tunisia</d:flag>
                    <d:vesselType>Container Ship</d:vesselType>
                </d:RegisterVesselRequest>
                """.formatted(NAMESPACE));
        assertTrue(invalidVesselResponse.contains("<ns2:registered>false</ns2:registered>"), invalidVesselResponse);
        assertTrue(invalidVesselResponse.contains("INVALID_IMO"), invalidVesselResponse);

        String registerResponse = postSoap("""
                <d:RegisterVesselRequest xmlns:d="%s">
                    <d:imo>1234567</d:imo>
                    <d:name>Test Vessel</d:name>
                    <d:flag>Tunisia</d:flag>
                    <d:vesselType>Container Ship</d:vesselType>
                </d:RegisterVesselRequest>
                """.formatted(NAMESPACE));
        assertTrue(registerResponse.contains("<ns2:registered>true</ns2:registered>"), registerResponse);

        String duplicateResponse = postSoap("""
                <d:RegisterVesselRequest xmlns:d="%s">
                    <d:imo>1234567</d:imo>
                    <d:name>Duplicate</d:name>
                    <d:flag>Tunisia</d:flag>
                    <d:vesselType>Container Ship</d:vesselType>
                </d:RegisterVesselRequest>
                """.formatted(NAMESPACE));
        assertTrue(duplicateResponse.contains("<ns2:registered>false</ns2:registered>"), duplicateResponse);
        assertTrue(duplicateResponse.contains("VESSEL_EXISTS"), duplicateResponse);

        String submitResponse = postSoap("""
                <d:SubmitCustomsDeclarationRequest xmlns:d="%s">
                    <d:declarationNumber>DECL-2026-001</d:declarationNumber>
                    <d:vesselIMO>1234567</d:vesselIMO>
                    <d:cargoDescription>General cargo</d:cargoDescription>
                    <d:documentReference>DOC-001</d:documentReference>
                </d:SubmitCustomsDeclarationRequest>
                """.formatted(NAMESPACE));
        assertTrue(submitResponse.contains("<ns2:accepted>true</ns2:accepted>"), submitResponse);
        assertTrue(submitResponse.contains("SUBMITTED"), submitResponse);

        String prematureClearanceResponse = postSoap("""
                <d:ValidateCargoClearanceRequest xmlns:d="%s">
                    <d:declarationNumber>DECL-2026-001</d:declarationNumber>
                </d:ValidateCargoClearanceRequest>
                """.formatted(NAMESPACE));
        assertTrue(prematureClearanceResponse.contains("<ns2:cleared>false</ns2:cleared>"), prematureClearanceResponse);
        assertTrue(prematureClearanceResponse.contains("DECLARATION_NOT_VERIFIED"), prematureClearanceResponse);

        String verifyResponse = postSoap("""
                <d:VerifyCustomsDeclarationRequest xmlns:d="%s">
                    <d:declarationNumber>DECL-2026-001</d:declarationNumber>
                </d:VerifyCustomsDeclarationRequest>
                """.formatted(NAMESPACE));
        assertTrue(verifyResponse.contains("<ns2:verified>true</ns2:verified>"), verifyResponse);

        String clearanceResponse = postSoap("""
                <d:ValidateCargoClearanceRequest xmlns:d="%s">
                    <d:declarationNumber>DECL-2026-001</d:declarationNumber>
                </d:ValidateCargoClearanceRequest>
                """.formatted(NAMESPACE));
        assertTrue(clearanceResponse.contains("<ns2:cleared>true</ns2:cleared>"), clearanceResponse);

        String historyResponse = postSoap("""
                <d:GetVesselHistoryRequest xmlns:d="%s">
                    <d:imo>1234567</d:imo>
                </d:GetVesselHistoryRequest>
                """.formatted(NAMESPACE));
        assertTrue(historyResponse.contains("<ns2:found>true</ns2:found>"), historyResponse);
        assertTrue(historyResponse.contains("Test Vessel"), historyResponse);
        assertTrue(historyResponse.contains("DECL-2026-001"), historyResponse);
        assertTrue(historyResponse.contains("CLEARED"), historyResponse);
    }

    private String postSoap(String body) throws Exception {
        String envelope = """
                <?xml version="1.0" encoding="UTF-8"?>
                <soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
                    <soap:Header/>
                    <soap:Body>%s</soap:Body>
                </soap:Envelope>
                """.formatted(body);
        HttpResponse<String> response = httpClient.send(
                HttpRequest.newBuilder(URI.create(endpoint()))
                        .header("Content-Type", "text/xml; charset=utf-8")
                        .POST(HttpRequest.BodyPublishers.ofString(envelope))
                        .build(),
                HttpResponse.BodyHandlers.ofString());
        assertEquals(200, response.statusCode(), response.body());
        return response.body();
    }

    private String endpoint() {
        return "http://localhost:" + port + "/ws";
    }
}
