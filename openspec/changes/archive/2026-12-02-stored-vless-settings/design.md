# VLESS subscription inputs

## Context

The transport belongs to an inbound. The UUID and actual flow belong to a client. One panel client can be attached to several inbounds.

## Decision

Store public transport parameters and the default provisioning flow in the existing inbound settings column. Import only from the specified node, matching the VLESS protocol and port. Accept manual input on the same save endpoint. When panel clients have different flows, the operator chooses a default manually. An empty client list defaults to no flow.

After a successful panel add, store the accepted UUID and flow on the selected user connections. Render only current assignments. Previously stored credentials continue to use their actual flow until reprovisioning. Keep legacy panel lookup scoped to incomplete assignments. Reuse complete traffic observations from the live users endpoint in process memory.

## Alternatives and consequences

A cache of rendered YAML would also cache unrelated config changes and assignments. A mandatory startup import would block on unavailable panels. Local rendering leaves live panel presence and counters in the admin observation path. Direct changes to panel credentials require reconciliation through provisioning. No existing credentials are backfilled during startup.
