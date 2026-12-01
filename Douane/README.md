# Douane SOAP service

This Java service owns official vessel registrations and customs declarations. It exposes a contract-first SOAP 1.1 endpoint and persists its records in a local H2 database by default.

## Run

Requires Java 21 or later and Maven:

```powershell
mvn spring-boot:run
```

The service listens on port `9003` by default. Its WSDL is available at:

```text
http://localhost:9003/ws/douane.wsdl
```

Set `PORT` to change the listening port. To use PostgreSQL instead of the default file-backed H2 database, set:

```text
DOUANE_DB_URL=jdbc:postgresql://localhost:5432/douane
DOUANE_DB_USER=...
DOUANE_DB_PASSWORD=...
```

The PostgreSQL schema is created or updated automatically by Hibernate. Set `DOUANE_DDL_AUTO=validate` when schema changes should be managed outside the service.

## Operations

The WSDL defines these request/response operations:

- `registerVessel`: creates an official vessel record; IMO must contain seven digits.
- `submitCustomsDeclaration`: submits cargo and a document reference for a registered vessel.
- `verifyCustomsDeclaration`: verifies that the declaration refers to a registered vessel and contains the required cargo and document details.
- `validateCargoClearance`: marks a verified declaration as cleared; unverified declarations cannot be cleared.
- `getVesselHistory`: returns the official vessel record and its declarations, newest first.

Business failures are returned in each operation's response using its boolean result, `code`, and `message` fields. Malformed SOAP payloads are rejected against the published XSD.

Document verification currently checks the declaration's required fields and vessel registration. Connecting it to an authoritative document or customs system is a future integration.

## Test

```powershell
mvn test
```
