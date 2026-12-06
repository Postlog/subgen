# Design

Default VLESS to UDP enabled for existing registrations. Preserve the stored value on partial node updates. Hysteria2 always advertises UDP. Store the opt-in rule setting per profile and copy it when cloning. Resolve per-subscriber references before adding guards. Use a UDP sub-rule for no-resolve matchers because logical AND ignores top-level matcher parameters. A selected PASS also skips the original rule, so reject this ambiguous combination when saving guarded routes.
