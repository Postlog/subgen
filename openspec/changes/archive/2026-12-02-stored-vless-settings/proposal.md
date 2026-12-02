# Store VLESS settings and provisioned credentials

## Why

A failed management API currently prevents subscribers from downloading an otherwise working VPN configuration.

## What Changes

Capture connection parameters on node save and record the actual client credential after provisioning. Leave rollout and legacy backfill for a separate decision.
