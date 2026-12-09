# Turnkey API tests for subgen against real 3x-ui panels in docker.
#
#   make test   — up clean panels, fetch tokens, run `go test -tags apitest ./apitest/...`, down
#   make up     — start the panels and print the env to use them manually
#   make down   — stop and remove the panels (+ anonymous volumes)
#
# Requires: docker, docker compose, free ports 13053/13054.
#
# NOTE: the auth, config and sub (SubSuite) areas need NO panels — they boot subgen and
# run on their own. Run just those in plain CI with:
#     go test -tags apitest -count=1 ./apitest/...
# (the panel-gated suites — users, nodes, SubPanelSuite — skip when the panel env is
# unset). The `test` target below adds the panels so the gated suites run too.

COMPOSE         := docker compose -f docker-compose.yml
P1_URL          := http://127.0.0.1:13053
P2_URL          := http://127.0.0.1:13054
CURL            := curl -fsS --noproxy '*'
PANEL1_DEFAULT  := v3.1.0
PANEL2_FALLBACK := v3.12.0
XUI_REPO        := https://github.com/MHSanaei/3x-ui.git
XUI_IMAGE       := ghcr.io/mhsanaei/3x-ui

# Resolve the newest stable v3.x.y release whose container image is published on GHCR,
# keeping the major version pinned at v3 and falling back to PANEL2_FALLBACK when offline.
define RESOLVE_PANEL_VERSIONS
V1="$${SUBGEN_APITEST_PANEL1_VERSION:-$(PANEL1_DEFAULT)}"; \
V2="$${SUBGEN_APITEST_PANEL2_VERSION:-}"; \
if [ -z "$$V2" ]; then \
  for tag in $$(git ls-remote --tags --refs "$(XUI_REPO)" 'v3.*' 2>/dev/null \
      | awk -F/ '{print $$NF}' \
      | grep -E '^v3\.[0-9]+\.[0-9]+$$' \
      | sort -Vr \
      | head -n 3); do \
    if docker manifest inspect "$(XUI_IMAGE):$$tag" >/dev/null 2>&1; then \
      V2="$$tag"; \
      break; \
    fi; \
  done; \
  V2="$${V2:-$(PANEL2_FALLBACK)}"; \
fi; \
echo "using 3x-ui panels: panel1=$$V1, panel2=$$V2"
endef

.PHONY: test up down wait tokens


# Suites share live panels and register the same fixture ports. Run packages serially.
test:
	@$(RESOLVE_PANEL_VERSIONS); \
	 SUBGEN_APITEST_PANEL1_VERSION=$$V1 SUBGEN_APITEST_PANEL2_VERSION=$$V2 $(COMPOSE) up -d || exit 1; \
	 status=1; \
	 if $(MAKE) -s wait; then \
	   P1=$$($(COMPOSE) exec -T panel1 /app/x-ui setting -getApiToken | sed -n 's/.*apiToken: *//p' | tr -d '\r'); \
	   P2=$$($(COMPOSE) exec -T panel2 /app/x-ui setting -getApiToken | sed -n 's/.*apiToken: *//p' | tr -d '\r'); \
	   if [ -z "$$P1" ] || [ -z "$$P2" ]; then \
	     echo "failed to read api tokens"; \
	   else \
	     echo "panels ready ($$V1, $$V2); running tests"; \
	     ( cd .. && \
	       SUBGEN_APITEST_PANEL1_URL=$(P1_URL) SUBGEN_APITEST_PANEL1_TOKEN=$$P1 SUBGEN_APITEST_PANEL1_VERSION=$$V1 \
	       SUBGEN_APITEST_PANEL2_URL=$(P2_URL) SUBGEN_APITEST_PANEL2_TOKEN=$$P2 SUBGEN_APITEST_PANEL2_VERSION=$$V2 \
	       go test -p 1 -tags apitest -count=1 ./apitest/... ); \
	     status=$$?; \
	   fi; \
	 fi; \
	 $(COMPOSE) down -v >/dev/null 2>&1 || true; \
	 exit $$status

up:
	@$(RESOLVE_PANEL_VERSIONS); \
	 SUBGEN_APITEST_PANEL1_VERSION=$$V1 SUBGEN_APITEST_PANEL2_VERSION=$$V2 $(COMPOSE) up -d && \
	 $(MAKE) -s wait && \
	 P1=$$($(COMPOSE) exec -T panel1 /app/x-ui setting -getApiToken | sed -n 's/.*apiToken: *//p' | tr -d '\r') && \
	 P2=$$($(COMPOSE) exec -T panel2 /app/x-ui setting -getApiToken | sed -n 's/.*apiToken: *//p' | tr -d '\r') && \
	 echo "panels up ($$V1, $$V2). To run tests manually:" && \
	 echo "  cd .. && SUBGEN_APITEST_PANEL1_URL=$(P1_URL) SUBGEN_APITEST_PANEL1_TOKEN=$$P1 SUBGEN_APITEST_PANEL1_VERSION=$$V1 \\" && \
	 echo "    SUBGEN_APITEST_PANEL2_URL=$(P2_URL) SUBGEN_APITEST_PANEL2_TOKEN=$$P2 SUBGEN_APITEST_PANEL2_VERSION=$$V2 \\" && \
	 echo "    go test -p 1 -tags apitest -count=1 ./apitest/..."

down:
	$(COMPOSE) down -v

wait:
	@echo "waiting for panels on 13053/13054..."
	@for i in $$(seq 1 90); do \
	  if $(CURL) $(P1_URL)/ >/dev/null 2>&1 && $(CURL) $(P2_URL)/ >/dev/null 2>&1; then exit 0; fi; \
	  sleep 1; \
	done; \
	echo "panels did not become ready in time"; $(COMPOSE) logs --tail=20; exit 1
