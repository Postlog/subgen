## Layout

On wide screens the node and panel settings occupy the left column. Each inbound has an editable block in the right column, with generic fields first and Hysteria2 fields grouped beneath. On phones the sections stack and the body scrolls between the title and actions. The node editor opens at a fixed height capped by the viewport, so adding rows never shifts the footer. Provider editing separates source settings from delivery and mirror intervals. The user editor groups grants by node next to the admin note. The custom config picker searches eligible users and selects one recipient. Subscription links and destructive confirmations retain a compact single column.

## Interaction

Use visible labels, the existing dark theme and the same stored-secret placeholder as the API token. Reuse the dialog component for deletion confirmations. Opening moves focus into the dialog, Tab stays inside, and dismissing restores focus to the opener.
