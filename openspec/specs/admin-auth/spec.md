# admin-auth Specification

## Purpose

Defines server-side administrative authentication, secure credential storage, session lifecycle, admin API access control, and log secret redaction for QueryForge Studio.

## Requirements

### Requirement: Password-based administrative authentication with server-side sessions
The system SHALL authenticate administrators against salted, memory-hard password hashes stored in the database and issue opaque, HTTP-only, `SameSite=Lax` session cookies backed by server-side session records with explicit expiration.

#### Scenario: Valid login establishes an authenticated session
- **WHEN** an administrator submits a valid email and password to `POST /api/admin/auth/login`
- **THEN** the server responds with HTTP `200`, sets an `HttpOnly` session cookie with expiration, records the hashed session token in the database, and returns the authenticated administrator profile without password hashes or session secrets

#### Scenario: Invalid credentials are rejected without enumeration
- **WHEN** a client submits an unknown email or incorrect password to `POST /api/admin/auth/login`
- **THEN** the server responds with HTTP `401` and a generic authentication failure message

#### Scenario: Logout revokes the active session
- **WHEN** an authenticated administrator calls `POST /api/admin/auth/logout`
- **THEN** the server revokes the session record in the database, clears the session cookie, and rejects subsequent requests carrying that cookie with HTTP `401`

### Requirement: Admin API routes require valid authentication
All `/api/admin/*` endpoints (except `POST /api/admin/auth/login`) SHALL verify an active, unexpired server-side session before executing business logic.

#### Scenario: Unauthenticated request to protected admin endpoint is rejected
- **WHEN** a client requests `GET /api/admin/sites` without a valid session cookie
- **THEN** the server responds with HTTP `401` and returns no site or configuration data

#### Scenario: Expired session is rejected
- **WHEN** a client sends a request carrying a session cookie whose server-side record has expired
- **THEN** the server responds with HTTP `401` and does not execute the protected handler

### Requirement: Bootstrap admin provisioning and secret redaction
The system SHALL provide a documented, idempotent CLI or seed mechanism to create an initial administrator account from environment configuration, and SHALL redact passwords, session tokens, cookies, and API credentials from all structured logs.

#### Scenario: Sensitive values are absent from application logs
- **WHEN** an administrator logs in or an API error occurs during an authenticated request
- **THEN** structured log output MUST NOT contain raw passwords, `Cookie` headers, `Authorization` headers, or database connection secrets
