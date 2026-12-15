// app.js — the subgen admin SPA (Vue 3, global build, no build step). The backend
// serves pure JSON under /admin/api/*; this drives it with fetch.
const { createApp } = Vue;

// tokenizeDiagText splits a diagnostic message into plain text, monospace code tokens
// (Mihomo expressions, paths, keywords, options), and quoted entity refs (safe, no v-html).
const diagTokenRe = /(AND,\(\([^)]+\),\([^)]+\)\),REJECT|SUB-RULE,\([^)]+\),udp-guard-\*|NETWORK,UDP,REJECT|\/proxies\/inbounds\/(?:<id>|\d+)|_inbound_(?:<id>|\d+)|\b(?:hidden:\s*true|udp:\s*false|no-resolve|sub-rules|default-selected|BlockUnsupportedUDP|REJECT-NO-DROP|REJECT-DROP|DOMAIN-SUFFIX|DOMAIN-KEYWORD|DOMAIN-REGEX|IP-CIDR6|IP-CIDR|RULE-SET|SRC-IP-CIDR|DST-PORT|SRC-PORT|PROCESS-NAME|GEOIP|GEOSITE|DIRECT|REJECT|PASS|MATCH|GLOBAL)\b|"([^"]+)")/g;
function tokenizeDiagText(text) {
  if (!text) return [];
  const out = [];
  let last = 0;
  diagTokenRe.lastIndex = 0;
  let m;
  while ((m = diagTokenRe.exec(text)) !== null) {
    if (m.index > last) out.push({ text: text.slice(last, m.index) });
    if (m[2] !== undefined) out.push({ ref: m[2] });
    else out.push({ code: m[0] });
    last = diagTokenRe.lastIndex;
  }
  if (last < text.length) out.push({ text: text.slice(last) });
  return out;
}

function computePopCoords(triggerEl, popEl, preferUp = false) {
  const rect = triggerEl.getBoundingClientRect();
  const vw = document.documentElement.clientWidth;
  const vh = document.documentElement.clientHeight;
  const gutter = 12;
  const gap = 8;
  const maxW = Math.min(390, vw - gutter * 2);
  const popRect = popEl.getBoundingClientRect();
  const popW = Math.min(popRect.width || maxW, maxW);
  const popH = Math.min(popRect.height || 96, vh - gutter * 2);
  const preferRightAlign = rect.left > vw * 0.45;
  const rawLeft = preferRightAlign ? (rect.right - popW) : rect.left;
  const left = Math.max(gutter, Math.min(rawLeft, vw - popW - gutter));
  const below = rect.bottom + gap;
  const above = rect.top - gap - popH;
  let top;
  if (preferUp) {
    top = above >= gutter ? above : Math.min(below, vh - popH - gutter);
  } else {
    top = (below + popH <= vh - gutter || above < gutter) ? Math.min(below, vh - popH - gutter) : above;
  }
  return { left: Math.round(left), top: Math.round(Math.max(gutter, top)) };
}

const inboundNames = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
const compareInboundNames = (a, b) => inboundNames.compare(a, b) || a.localeCompare(b);

const app = createApp({
  mixins: [configEditor],
  data() {
    return {
      tab: ({ "/admin/nodes": "nodes", "/admin/config": "config" })[location.pathname] || "users",
      openTouchHelp: null,
      navOpen: false,   // mobile hamburger menu open state
      busy: false,      // a mutation is in flight (disables actions)
      actingId: 0,      // user id whose row action is in flight (row spinner)
      toasts: [],
      nextToastId: 0,
      nextRowKey: 0,         // client-side uid counter (stable keys for drag-n-drop)
      users: [],
      // Users table is server-paged/filtered: the backend returns one page; these
      // drive the query (q = name substring, userInboundFilter = OR over inbound ids).
      userSearch: "",
      userInboundFilter: [],
      usersRequest: null,
      directoryState: "loading",
      liveLoading: false,
      liveError: false,
      unreachableNodes: [],
      liveWarningDismissed: false,
      userPage: 1,
      userPerPage: 50,
      userTotal: 0,
      deletePrompt: null,
      inboundFilterOpen: false, // the inbound-filter popover
      userTimer: 0,            // debounce handle for the search box
      nodes: [],
      nodesRequest: null,
      nodesFreshUntil: 0,
      schema: null, // config UI schema (rule/group/policy/provider catalogs), from the backend
      uForm: { open: false, id: 0, name: "", nameErr: "", description: "", inbounds: [] },
      subscription: { open: false, name: "", tab: "links", links: [] },
      nodeForm: { open: false, id: 0, name: "", vpnHost: "", panelBaseURL: "", panelBasePath: "", token: "", err: "", proxyIds: [], inbounds: [] },
      proxyModal: { open: false },
      proxyTesting: false,
      proxyShowPass: false,
      proxyRevealing: false,
      proxyCatalog: { proxies: [], nodes: [], mirroredProviders: [] },
      proxyForm: { id: 0, originalName: "", name: "", protocol: "socks5", address: "", username: "", password: "", hasPassword: false, passwordLoaded: true, passwordTouched: false, enabled: true, nodeIds: [], ruleProviders: [] },
      provForm: { open: false, idx: -1, nameErr: "", err: "", bulkOpen: false, bulkType: "DOMAIN-SUFFIX", bulkText: "", bulkErr: "" }, // which provider the edit modal is editing

      // cfg: structured mihomo config. groups/rules carry a client-side _uid; a
      // policy ref is encoded as a string `pref` (direct|reject|…|smart|force:<id>|
      // group:<groupUid>) so it binds straight to a <select>.
      scopeRequest: 0,
      scopeReady: false,
      configRevision: null,
      assignedInboundIds: [],
      cfgValidation: { valid: true, errors: [], warnings: [], infos: [] },
      validateSeq: 0,
      validateTimer: 0,
      validateCtrl: null,
      cfg: { hideGlobal: false, blockUnsupportedUDP: false, inboundAliases: {}, groups: [], rules: [], providers: [], baseYAML: "", profileTitle: "", filename: "", profileUpdateInterval: 1, proxiesInterval: 3600 },

      // Config scope: which config the editor is bound to. 'base' = the shared base
      // config; 'user' = a per-user custom config (userId/name set). customs lists the
      // users that already have a custom config (for the scope selector).
      cfgScope: { kind: "base", userId: 0, name: "" },
      customs: [],
      configUsers: [],
      customPick: { open: false, userId: 0, query: "" }, // user picker for "+ custom config"
    };
  },
  computed: {
    // Every inbound across the fleet, as picker options. label = inbound name
    // (the mihomo proxy name); id is node_inbounds.id.
    inboundOptions() {
      const out = [];
      for (const n of this.nodes) {
        for (const i of (n.inbounds || [])) {
          out.push({ id: i.id, label: i.name, nodeName: n.name, port: i.port, udp: i.kind === "hysteria2" || i.udp !== false });
        }
      }
      return out.sort((a, b) => compareInboundNames(a.label, b.label));
    },
    editMissingInbounds() {
      const row = this.users.find(user => user.id === this.uForm.id);
      return new Set((row?.inbounds || []).filter(inb => inb.missing).map(inb => inb.id));
    },
    aliasRows() {
      const assigned = new Set(this.assignedInboundIds);
      return this.inboundOptions.map(inbound => ({
        id: inbound.id, original: inbound.label, udp: inbound.udp,
        label: this.cfg.inboundAliases[inbound.id]?.trim() || inbound.label,
        unavailable: this.cfgScope.kind === "user" && !assigned.has(inbound.id),
      }));
    },
    editableAliasRows() { return this.aliasRows.filter(inbound => !inbound.unavailable); },
    configInboundOptions() {
      return [...this.aliasRows].sort((a, b) => compareInboundNames(a.label, b.label));
    },
    // Total pages for the users table (at least 1, so the pager always shows "1 of 1").
    userPageCount() { return Math.max(1, Math.ceil(this.userTotal / this.userPerPage)); },
    // Windowed page list for the pager. Always a CONSTANT 7 slots when there are >7
    // pages (first, last, a 3-wide window, and "…" fillers), so the layout width — and
    // thus the ← → arrows — never shifts as you page.
    userPages() {
      const last = this.userPageCount, cur = this.userPage;
      if (last <= 7) return Array.from({ length: last }, (_, i) => i + 1);
      if (cur <= 4) return [1, 2, 3, 4, 5, "...", last];
      if (cur >= last - 3) return [1, "...", last - 4, last - 3, last - 2, last - 1, last];
      return [1, "...", cur - 1, cur, cur + 1, "...", last];
    },
    // Users that don't yet have a custom config — the candidates for "+ custom config".
    usersWithoutCustom() {
      const taken = new Set(this.customs.map((c) => c.userId));
      return this.configUsers.filter((u) => !taken.has(u.id));
    },
    matchingRecipients() {
      const query = this.customPick.query.trim().toLowerCase();
      return this.usersWithoutCustom.filter(user => user.name.toLowerCase().includes(query));
    },
    // Live error items shown inside the Edit rule-provider modal (synced with cfgDiagnostics).
    editProvErrors() {
      const out = [];
      const seen = new Set();
      if (this.provForm.idx >= 0) {
        for (const d of (this.cfgDiagnostics.providerItems.get(this.provForm.idx)?.errors || [])) {
          if (!seen.has(d.message)) { seen.add(d.message); out.push(d.message); }
        }
      }
      if (this.provForm.err && !seen.has(this.provForm.err)) out.push(this.provForm.err);
      return out;
    },
    // The provider the edit modal edits (same object ref → edits
    // flow straight back into cfg.providers).
    editProv() { return this.cfg.providers[this.provForm.idx] || null; },
    activeProxyCount() { return (this.proxyCatalog.proxies || []).filter((p) => p.enabled).length; },
    nodeEnabledProxyCount() {
      const selected = new Set(this.nodeForm.proxyIds || []);
      return (this.proxyCatalog.proxies || []).filter((p) => p.enabled && selected.has(p.id)).length;
    },
    providerEnabledProxyCount() {
      const selected = new Set(this.editProv?.proxyIds || []);
      return (this.proxyCatalog.proxies || []).filter((p) => p.enabled && selected.has(p.id)).length;
    },
    authoredRuleTypes() { return (this.schema?.rules?.types || []).filter((t) => !t.isMatch && !t.takesProvider); },
    authoredLeafRuleTypes() { return this.authoredRuleTypes.filter((t) => !t.isLogical); },
    // Structural key (clicks, toggles, dropdowns, add/delete/reorder) triggers 0ms /validate.
    structuralWatchKey() {
      if (!this.scopeReady || this.tab !== "config") return "";
      const normRule = (r) => ({ t: r.type, p: r.providerUid, n: !!r.noResolve, d: r.pref, c: (r.children || []).map(normRule) });
      return JSON.stringify({
        s: this.cfgScope.kind + ":" + this.cfgScope.userId,
        hg: !!this.cfg.hideGlobal,
        bu: !!this.cfg.blockUnsupportedUDP,
        g: this.cfg.groups.map((g) => ({ t: g.type, h: !!g.hidden, m: g.members.map((m) => [m.pref, !!m.isDefault]) })),
        r: this.cfg.rules.map(normRule),
        p: this.cfg.providers.map((p) => [p.source, p.behavior, p.format, !!p.mirror, (p.matchers || []).length]),
      });
    },
    // Full text/value key triggers short debounced /validate while typing.
    validationWatchKey() {
      if (!this.scopeReady || this.tab !== "config") return "";
      return this.cfgScope.kind + ":" + this.cfgScope.userId + "|" + this.structuredDraft + "|" + (this.cfg.baseYAML || "");
    },
    // Instant primitive checks driven 100% by GET /admin/api/config/mihomo/schema
    // (fields + rules.types constraints: required, min, max, minItems, maxBytes, pattern).
    // Complex/semantic/DB validation lives strictly on backend POST /validate.
    localPrimitiveErrors() {
      const out = [];
      const f = this.schema?.fields || {};
      const rxCache = this._rxCache || (this._rxCache = new Map());
      const matches = (pat, val) => {
        if (!pat) return true;
        let rx = rxCache.get(pat);
        if (!rx) { rx = new RegExp(pat); rxCache.set(pat, rx); }
        return rx.test(val);
      };

      const title = (this.cfg.profileTitle || "").trim();
      if (f["profile.title"]?.required && !title) {
        out.push({ section: "profile", code: "profile_title_empty", title: "Required", message: "Subscription profile title prefix is required." });
      }
      const filename = (this.cfg.filename || "").trim();
      if (f["profile.filename"]?.required && !filename) {
        out.push({ section: "profile", code: "profile_filename_empty", title: "Required", message: "Subscription filename prefix is required." });
      } else if (filename && !matches(f["profile.filename"]?.pattern, filename)) {
        out.push({ section: "profile", code: "profile_filename_invalid", title: "Invalid", message: "Filename prefix must not contain path separators or control characters." });
      }
      const minUpd = f["profile.updateInterval"]?.min;
      if (minUpd != null && !(Number(this.cfg.profileUpdateInterval) >= minUpd)) {
        out.push({ section: "profile", code: "profile_update_interval_invalid", title: "Invalid", message: `Profile update interval must be at least ${minUpd} hour.` });
      }
      const minPrx = f["profile.proxiesInterval"]?.min;
      if (minPrx != null && !(Number(this.cfg.proxiesInterval) >= minPrx)) {
        out.push({ section: "profile", code: "profile_proxies_interval_invalid", title: "Invalid", message: `Nodes refresh interval must be at least ${minPrx} second.` });
      }

      const minMembers = f["group.members"]?.minItems;
      const minGrpInt = f["group.interval"]?.min;
      const minGrpTol = f["group.tolerance"]?.min;
      this.cfg.groups.forEach((g, gi) => {
        const gName = (g.name || "").trim();
        const label = gName ? `Group "${gName}"` : `Group #${gi + 1}`;
        if (f["group.name"]?.required && !gName) {
          out.push({ section: "groups", code: "group_name_empty", title: "Name required", groupIdx: gi, targetName: gName, message: `${label}: name is required.` });
        } else if (gName && !matches(f["group.name"]?.pattern, gName)) {
          out.push({ section: "groups", code: "group_name_invalid", title: "Invalid name", groupIdx: gi, targetName: gName, message: `${label}: name contains forbidden characters.` });
        }
        if (minMembers != null && g.members.length < minMembers) {
          out.push({ section: "groups", code: "group_no_members", title: "No members", groupIdx: gi, targetName: gName, message: `${label}: add at least one member.` });
        }
        if (this.groupHealthCheck(g.type) && minGrpInt != null && g.interval !== "" && g.interval != null && !(Number(g.interval) >= minGrpInt)) {
          out.push({ section: "groups", code: "group_interval_invalid", title: "Invalid interval", groupIdx: gi, targetName: gName, message: `${label}: health-check interval must be at least ${minGrpInt} second.` });
        }
        if (this.groupTolerance(g.type) && minGrpTol != null && g.tolerance !== "" && g.tolerance != null && Number(g.tolerance) < minGrpTol) {
          out.push({ section: "groups", code: "group_tolerance_invalid", title: "Invalid tolerance", groupIdx: gi, targetName: gName, message: `${label}: tolerance cannot be negative.` });
        }
      });

      const pUids = new Set(this.cfg.providers.map((p) => p._uid));
      const checkRulePrimitive = (node, ri, topType) => {
        const info = this.ruleInfo(node.type);
        if (!info) return false;
        const label = `Rule #${ri + 1} (${topType})`;
        if (info.isLogical) {
          const n = (node.children || []).length;
          if (info.minChildren != null && info.maxChildren != null && info.minChildren === info.maxChildren && n !== info.minChildren) {
            out.push({ section: "rules", code: "not_arity", title: "Needs 1 rule", ruleIdx: ri, ruleType: topType, message: `${label}: ${node.type} must contain exactly ${info.minChildren} nested rule.` });
            return true;
          }
          if (info.minChildren != null && n < info.minChildren) {
            out.push({ section: "rules", code: "logical_arity", title: "Needs 2+ rules", ruleIdx: ri, ruleType: topType, message: `${label}: ${node.type} must contain at least ${info.minChildren} nested rules.` });
            return true;
          }
          return (node.children || []).some((c) => checkRulePrimitive(c, ri, topType));
        }
        if (info.takesProvider) {
          if (node.providerUid == null || !pUids.has(node.providerUid)) {
            out.push({ section: "rules", code: "provider_ref_range", title: "No provider", ruleIdx: ri, ruleType: topType, message: `${label}: RULE-SET has no valid rule-provider selected.` });
            return true;
          }
          return false;
        }
        if (info.requiresValue) {
          const val = (node.value || "").trim();
          if (!val) {
            out.push({ section: "rules", code: "rule_value_required", title: "Value required", ruleIdx: ri, ruleType: topType, message: `${label}: value is required.` });
            return true;
          }
          if (info.valuePattern && !matches(info.valuePattern, val)) {
            out.push({ section: "rules", code: "rule_value_invalid", title: "Invalid value", ruleIdx: ri, ruleType: topType, message: `${label}: value is invalid for ${node.type}.` });
            return true;
          }
        }
        return false;
      };
      this.cfg.rules.forEach((r, ri) => checkRulePrimitive(r, ri, r.type));

      const minProvInt = f["provider.interval"]?.min;
      const minMatchers = f["provider.matchers"]?.minItems;
      this.cfg.providers.forEach((p, pi) => {
        const pName = (p.name || "").trim();
        const label = pName ? `Rule-provider "${pName}"` : `Rule-provider #${pi + 1}`;
        if (f["provider.name"]?.required && !pName) {
          out.push({ section: "providers", code: "provider_name_empty", title: "Name required", providerIdx: pi, message: `${label}: name is required.` });
        } else if (pName && !matches(f["provider.name"]?.pattern, pName)) {
          out.push({ section: "providers", code: "provider_name_invalid", title: "Invalid name", providerIdx: pi, targetName: pName, message: `${label}: name contains forbidden characters.` });
        }
        if (minProvInt != null && !(Number(p.interval) >= minProvInt)) {
          out.push({ section: "providers", code: "provider_interval_invalid", title: "Invalid interval", providerIdx: pi, targetName: pName, message: `${label}: refresh interval must be at least ${minProvInt} second.` });
        }
        if (p.source === "authored") {
          if (minMatchers != null && (p.matchers || []).length < minMatchers) {
            out.push({ section: "providers", code: "provider_authored_needs_matchers", title: "No rules", providerIdx: pi, targetName: pName, message: `${label}: add at least one rule.` });
          } else {
            const checkMatcher = (node, mi, topType) => {
              const info = this.ruleInfo(node.type);
              if (!info) return false;
              const mLabel = `${label}, rule #${mi + 1}`;
              if (info.isLogical) {
                const n = (node.children || []).length;
                if (info.minChildren != null && info.maxChildren != null && info.minChildren === info.maxChildren && n !== info.minChildren) {
                  out.push({ section: "providers", code: "provider_matcher_invalid", title: "Invalid rule", providerIdx: pi, ruleIdx: mi, ruleType: topType, targetName: pName, message: `${mLabel}: ${node.type} must contain exactly ${info.minChildren} nested rule.` });
                  return true;
                }
                if (info.minChildren != null && n < info.minChildren) {
                  out.push({ section: "providers", code: "provider_matcher_invalid", title: "Invalid rule", providerIdx: pi, ruleIdx: mi, ruleType: topType, targetName: pName, message: `${mLabel}: ${node.type} must contain at least ${info.minChildren} nested rules.` });
                  return true;
                }
                return (node.children || []).some((c) => checkMatcher(c, mi, topType));
              }
              if (info.requiresValue) {
                const val = (node.value || "").trim();
                if (!val) {
                  out.push({ section: "providers", code: "provider_matcher_invalid", title: "Invalid rule", providerIdx: pi, ruleIdx: mi, ruleType: topType, targetName: pName, message: `${mLabel}: value is required.` });
                  return true;
                }
                if (info.valuePattern && !matches(info.valuePattern, val)) {
                  out.push({ section: "providers", code: "provider_matcher_invalid", title: "Invalid rule", providerIdx: pi, ruleIdx: mi, ruleType: topType, targetName: pName, message: `${mLabel}: value is invalid for ${node.type}.` });
                  return true;
                }
              }
              return false;
            };
            (p.matchers || []).forEach((m, mi) => checkMatcher(m, mi, m.type));
          }
        } else if (f["provider.url"]?.required && !(p.url || "").trim()) {
          out.push({ section: "providers", code: "provider_url_empty", title: "URL required", providerIdx: pi, targetName: pName, message: `${label}: enter a source URL.` });
        }
      });

      const maxYAML = f["baseYAML"]?.maxBytes;
      if (maxYAML != null && new TextEncoder().encode(this.cfg.baseYAML || "").length > maxYAML) {
        out.push({ section: "baseYAML", code: "base_yaml_too_large", title: "Too large", message: "Base YAML exceeds the 256 KB size limit." });
      }

      return out;
    },
    // Pure presentation view merging instant primitive checks with backend /validate diagnostics.
    cfgDiagnostics() {
      const emptySections = () => ({ aliases: [], profile: [], groups: [], rules: [], providers: [], baseYAML: [] });
      const sectionLabels = {
        aliases: "Custom names",
        profile: "Subscription",
        groups: "proxy-groups",
        rules: "rules",
        providers: "rule-providers",
        baseYAML: "Other settings",
      };
      // sectionErrors / sectionWarnings hold ONLY section-level diagnostics without an item
      // anchor (rendered as quiet single-line notices). Item-bound diagnostics stay strictly
      // on their own row/field via <diag-cue>, and also feed header/savebar summaries.
      const sectionErrors = emptySections();
      const sectionWarnings = emptySections();
      const headerErrors = emptySections();
      const headerWarnings = emptySections();
      const allErrors = [];
      const allWarnings = [];
      const groupItems = new Map();    // groupIdx -> { errors: [], warnings: [], infos: [] }
      const memberLeaks = new Map();   // "groupIdx:memberIdx" -> Diagnostic[]
      const ruleItems = new Map();     // ruleIdx -> { errors: [], warnings: [], infos: [] }
      const providerItems = new Map(); // providerIdx -> { errors: [], warnings: [], infos: [] }
      const matcherItems = new Map();  // "providerIdx:matcherIdx" -> diagnostic[]
      const profileFields = { title: [], filename: [], updateInterval: [], proxiesInterval: [] };
      const profileInfos = { hideGlobal: [] };
      const bucket = (map, key) => {
        let e = map.get(key);
        if (!e) { e = { errors: [], warnings: [], infos: [] }; map.set(key, e); }
        return e;
      };
      const anchorFor = (d) => {
        if (d.section === "groups" && d.groupIdx != null) {
          const g = this.cfg.groups[d.groupIdx];
          return g ? ("diag-grp-" + g._uid) : "";
        }
        if (d.section === "rules" && d.ruleIdx != null) {
          const r = this.cfg.rules[d.ruleIdx];
          return r ? ("diag-rule-" + r._uid) : "";
        }
        if (d.section === "providers" && d.providerIdx != null) {
          const p = this.cfg.providers[d.providerIdx];
          return p ? ("diag-prov-" + p._uid) : "";
        }
        if (d.section === "profile") {
          if (d.code.startsWith("profile_title_")) return "prof-field-title";
          if (d.code.startsWith("profile_filename_")) return "prof-field-filename";
          if (d.code.startsWith("profile_update_interval_")) return "prof-field-updateInterval";
          if (d.code.startsWith("profile_proxies_interval_")) return "prof-field-proxiesInterval";
          return "config-profile-card";
        }
        if (d.section === "aliases") return "config-aliases-card";
        if (d.section === "baseYAML") return "config-baseyaml-card";
        if (d.section === "groups") return "config-groups-card";
        if (d.section === "rules") return "config-rules-card";
        return "";
      };
      // Returns true when d is attached to a specific item/field cue on the page.
      const recordItem = (d, kind) => {
        if (d.section === "groups" && d.groupIdx != null) {
          bucket(groupItems, d.groupIdx)[kind].push(d);
          return true;
        }
        if (d.section === "rules" && d.ruleIdx != null) {
          bucket(ruleItems, d.ruleIdx)[kind].push(d);
          return true;
        }
        if (d.section === "providers" && d.providerIdx != null) {
          bucket(providerItems, d.providerIdx)[kind].push(d);
          if (kind === "errors" && d.ruleIdx != null) {
            const key = d.providerIdx + ":" + d.ruleIdx;
            if (!matcherItems.has(key)) matcherItems.set(key, []);
            matcherItems.get(key).push(d);
          }
          return true;
        }
        if (d.section === "profile") {
          if (d.code.startsWith("profile_title_")) { profileFields.title.push(d); return true; }
          if (d.code.startsWith("profile_filename_")) { profileFields.filename.push(d); return true; }
          if (d.code.startsWith("profile_update_interval_")) { profileFields.updateInterval.push(d); return true; }
          if (d.code.startsWith("profile_proxies_interval_")) { profileFields.proxiesInterval.push(d); return true; }
        }
        return false;
      };

      const formatSectionNotice = (d) => {
        if (d.code === "no_match_rule") {
          return {
            title: [{ text: "No catch-all" }, { ref: "MATCH", mono: true }, { text: "rule" }],
            detail: [{ text: "Add a trailing " }, { ref: "MATCH", mono: true }, { text: " rule at the end." }],
          };
        }
        if (d.code === "generated_key_present" && d.inbounds?.length) {
          const detail = [{ text: "Remove generated section(s): " }];
          d.inbounds.forEach((k, idx) => {
            if (idx > 0) detail.push({ text: ", " });
            detail.push({ ref: k, mono: true });
          });
          detail.push({ text: "." });
          return { title: [{ text: "Base YAML defines generated keys" }], detail };
        }
        return d.message;
      };

      const makeSummaryItem = (d) => ({
        code: d.code,
        title: d.title,
        message: d.message,
        sectionLabel: sectionLabels[d.section] || d.section,
        anchorId: anchorFor(d),
      });

      const primitiveCodes = new Set([
        "profile_title_empty", "profile_filename_empty", "profile_update_interval_invalid", "profile_proxies_interval_invalid",
        "group_name_empty", "group_no_members", "group_interval_invalid", "group_tolerance_invalid",
        "rule_value_required", "provider_ref_range", "not_arity", "logical_arity",
        "provider_name_empty", "provider_interval_invalid", "provider_authored_needs_matchers", "provider_url_empty",
        "base_yaml_too_large",
      ]);
      const localErrKeys = new Set();
      const errKey = (d) => `${d.section}|${d.code}|${d.groupIdx ?? ""}|${d.ruleIdx ?? ""}|${d.providerIdx ?? ""}`;
      const pushError = (d) => {
        if (!sectionErrors[d.section]) return;
        const attached = recordItem(d, "errors");
        if (!attached) sectionErrors[d.section].push(formatSectionNotice(d));
        const item = makeSummaryItem(d);
        headerErrors[d.section].push(item);
        allErrors.push(item);
      };
      for (const d of this.localPrimitiveErrors) {
        if (!sectionErrors[d.section]) continue;
        localErrKeys.add(errKey(d));
        pushError(d);
      }
      for (const d of (this.cfgValidation.errors || [])) {
        if (!sectionErrors[d.section] || primitiveCodes.has(d.code) || localErrKeys.has(errKey(d))) continue;
        pushError(d);
      }
      for (const d of (this.cfgValidation.warnings || [])) {
        const attached = recordItem(d, "warnings");
        if (!attached && sectionWarnings[d.section]) {
          sectionWarnings[d.section].push(formatSectionNotice(d));
        }
        if (headerWarnings[d.section]) {
          const item = makeSummaryItem(d);
          headerWarnings[d.section].push(item);
          allWarnings.push(item);
        }
        if (d.code === "udp_leak_pass_group" && d.groupIdx != null) {
          const names = (d.inbounds || []).map((n) => `"${n}"`).join(", ");
          const leakDiag = [{
            code: "udp_leak_branch",
            title: "Unprotected UDP branch",
            message: `Reaches udp: false inbound(s): ${names}. Inside a PASS group, UDP traffic routed through this branch is not guarded and will fall through.`,
          }];
          for (const mi of (d.memberIndices || [])) {
            memberLeaks.set(d.groupIdx + ":" + mi, leakDiag);
          }
        }
      }

      for (const d of (this.cfgValidation.infos || [])) {
        if (d.section === "profile" && d.code === "info_hidden_global") {
          profileInfos.hideGlobal.push(d);
        } else if (d.section === "groups" && d.groupIdx != null) {
          bucket(groupItems, d.groupIdx).infos.push(d);
        } else if (d.section === "rules" && d.ruleIdx != null) {
          bucket(ruleItems, d.ruleIdx).infos.push(d);
        }
      }

      return {
        sectionErrors, sectionWarnings, headerErrors, headerWarnings, allErrors, allWarnings,
        groupItems, memberLeaks, ruleItems, providerItems, matcherItems, profileFields, profileInfos,
      };
    },
  },
  watch: {
    structuralWatchKey(val) {
      if (val) this.validateConfig();
    },
    validationWatchKey(val) {
      if (val) this.scheduleValidate();
    },
  },
  methods: {
    uid() { return ++this.nextRowKey; },

    go(tab) {
      this.usersRequest?.abort();
      clearTimeout(this.userTimer);
      if (tab === "users") this.liveWarningDismissed = false;
      this.tab = tab;
      this.navOpen = false;
      history.replaceState(null, "", "/admin/" + tab);
      this.load(tab);
    },
    async load(tab) {
      try {
        if (tab === "users") {
          await Promise.all([this.loadNodes(), this.loadUsers()]);
        } else if (tab === "nodes") {
          await this.loadNodes();
        } else if (tab === "config") {
          await this.loadNodes(); // inbound options for the policy pickers
          if (!this.schema) this.schema = await this.getJSON("/admin/api/config/mihomo/schema");
          await this.loadCustoms();
          // Keep the active scope if its custom config still exists; else fall to base.
          if (this.cfgScope.kind === "user" && !this.customs.some((c) => c.userId === this.cfgScope.userId)) {
            this.cfgScope = { kind: "base", userId: 0, name: "" };
          }
          await this.loadScopeConfig();
        }
      } catch (e) { this.toast(false, "Loading: " + e); }
    },
    async loadNodes() {
      if (this.nodesRequest) return this.nodesRequest;
      if (Date.now() < this.nodesFreshUntil) return;
      const request = this.getJSON("/admin/api/nodes");
      this.nodesRequest = request;
      try {
        const data = await request;
        if (this.nodesRequest === request) {
          this.nodesFreshUntil = Date.now() + 30_000;
          this.nodes = (data.nodes || []).map(node => ({
            ...node, inbounds: [...(node.inbounds || [])].sort((a, b) => compareInboundNames(a.name, b.name)),
          }));
        }
      } finally {
        if (this.nodesRequest === request) this.nodesRequest = null;
      }
    },
    reloadNodes() {
      this.nodesFreshUntil = 0;
      this.nodesRequest = null;
      return this.load("nodes");
    },

    // ---- users: server-paged list ----------------------------------------------
    // loadUsers fetches the current page with the active search/inbound filter. If a
    // page ends up past the end (e.g. after deletes), it steps back and refetches.
    onVisibilityChange() {
      if (document.visibilityState === "visible" && this.tab === "users") this.loadUsers();
    },
    async loadUsers() {
      const p = new URLSearchParams();
      const q = this.userSearch.trim();
      if (q) p.set("q", q);
      for (const id of this.userInboundFilter) p.append("inbound", id);
      p.set("page", this.userPage);
      p.set("perPage", this.userPerPage);
      this.usersRequest?.abort();
      const request = new AbortController();
      this.usersRequest = request;
      this.directoryState = "loading";
      this.liveLoading = true;
      this.liveError = false;
      this.unreachableNodes = [];
      let directoryLoaded = false;
      try {
        const directory = await this.getJSON("/admin/api/users?" + p, request.signal);
        if (request.signal.aborted) return;
        this.users = directory.users.map(user => ({
          ...user, inbounds: [...user.inbounds].sort((a, b) => compareInboundNames(a.label, b.label)),
        }));
        this.userTotal = directory.total;
        this.directoryState = "ready";
        directoryLoaded = true;
        if (!this.users.length) {
          if (this.userTotal && this.userPage > this.userPageCount) {
            this.userPage = this.userPageCount;
            await this.loadUsers();
          }
          return;
        }

        const ids = new URLSearchParams(this.users.map(user => ["id", user.id]));
        const live = await this.getJSON("/admin/api/users/live?" + ids, request.signal);
        if (request.signal.aborted) return;
        this.unreachableNodes = live.unreachableNodes || [];
        const byUser = new Map(live.observations.map(u => [u.id, u]));
        for (const user of this.users) {
          const row = byUser.get(user.id);
          user.stats = row?.stats;
          user.trafficStatus = row?.trafficStatus;
          const missing = new Set(row?.missingInboundIds || []);
          for (const inbound of user.inbounds) inbound.missing = missing.has(inbound.id);
          user.missingCount = user.inbounds.filter(inbound => inbound.missing).length;
        }
      } catch (error) {
        if (!request.signal.aborted) {
          if (directoryLoaded) this.liveError = true;
          else this.directoryState = "error";
        }
      } finally {
        if (!request.signal.aborted) this.liveLoading = false;
      }
    },
    // onUserSearch debounces the search box, then resets to page 1 and reloads.
    onUserSearch() {
      clearTimeout(this.userTimer);
      this.userTimer = setTimeout(() => { this.userPage = 1; this.loadUsers(); }, 250);
    },
    // toggleInboundFilter flips one inbound in the OR-filter and reloads from page 1.
    toggleInboundFilter(id) {
      const i = this.userInboundFilter.indexOf(id);
      if (i === -1) this.userInboundFilter.push(id); else this.userInboundFilter.splice(i, 1);
      this.userPage = 1;
      this.loadUsers();
    },
    clearInboundFilter() {
      if (!this.userInboundFilter.length) return;
      this.userInboundFilter = [];
      this.userPage = 1;
      this.loadUsers();
    },
    gotoUserPage(p) {
      p = Math.min(Math.max(1, p), this.userPageCount);
      if (p === this.userPage) return;
      this.userPage = p;
      this.loadUsers();
    },

    // ---- config: scope (base vs per-user custom) -------------------------------
    // Load every user name only when opening the new custom profile picker.
    async loadCustoms(includeUsers = false) {
      const d = await this.getJSON("/admin/api/config/mihomo/customs" + (includeUsers ? "" : "?ownersOnly=true"));
      this.customs = d.customs || [];
      if (includeUsers) this.configUsers = d.users || [];
    },
    // loadScopeConfig fetches the config for the active scope into the editor.
    async loadScopeConfig() {
      this.stashDraft();
      const scope = this.cfgScope.userId;
      const url = this.cfgScope.kind === "user"
        ? "/admin/api/config/mihomo?user=" + this.cfgScope.userId
        : "/admin/api/config/mihomo";
      const request = ++this.scopeRequest;
      this.scopeReady = false;
      this.cfgValidation = { valid: true, errors: [], warnings: [], infos: [] };
      try {
        const config = await this.getJSON(url);
        if (request !== this.scopeRequest) return;
        this.configRevision = config.revision;
        this.loadConfig(config);
        this.restoreDraft(scope);
        this.scopeReady = true;
        this.validateConfig();
      } catch (error) {
        if (request === this.scopeRequest) this.toast(false, "Could not load config.");
      }
    },
    // onScopeChange handles the scope <select>: base, a custom config, or "+ new".
    async onScopeChange(select) {
      const val = select.value;
      if (val === "+new") {
        select.value = this.cfgScope.kind === "base" ? "base" : "user:" + this.cfgScope.userId;
        try { await this.loadCustoms(true); } catch { this.toast(false, "Could not load profile recipients."); return; }
        this.customPick = { open: true, userId: 0, query: "" };
        return;
      }
      if (val === "base") { this.switchScope({ kind: "base", userId: 0, name: "" }); return; }
      const userId = +val.slice(5); // "user:<id>"
      const c = this.customs.find((x) => x.userId === userId);
      this.switchScope({ kind: "user", userId, name: c ? c.name : "" });
    },
    async switchScope(scope) {
      this.cfgScope = scope;
      await this.loadScopeConfig();
    },
    // createCustom clones the base into a new custom config for the picked user, then
    // switches the editor to it.
    async createCustom() {
      const userId = this.customPick.userId;
      if (!userId) return;
      const d = await this.post("/admin/api/config/mihomo/custom/create", { userId });
      if (!d.ok) return;
      this.customPick.open = false;
      await this.loadCustoms();
      const c = this.customs.find((x) => x.userId === userId);
      await this.switchScope({ kind: "user", userId, name: c ? c.name : "" });
    },
    // deleteCustom drops the active user's custom config and returns to the base.
    async deleteCustom() {
      if (this.cfgScope.kind !== "user") return;
      if (!await this.confirmDelete("Delete custom config?", this.cfgScope.name, "This user will receive the base config again.")) return;
      const d = await this.post("/admin/api/config/mihomo/custom/delete", { userId: this.cfgScope.userId });
      if (!d.ok) return;
      await this.loadCustoms();
      this.drafts.delete(this.cfgScope.userId);
      this.draftScope = null;
      await this.switchScope({ kind: "base", userId: 0, name: "" });
    },

    // ---- config: load / encode -------------------------------------------------
    loadConfig(c) {
      this.cfg.hideGlobal = !!c.hideGlobal;
      this.cfg.blockUnsupportedUDP = !!c.blockUnsupportedUDP;
      this.cfg.inboundAliases = Object.fromEntries((c.inboundAliases || []).map(a => [a.inboundId, a.name]));
      this.assignedInboundIds = c.assignedInboundIds || [];
      const groups = (c.groups || []).map((g) => ({
        _uid: this.uid(), name: g.name, type: g.type, url: g.url || "",
        interval: g.interval ?? "", tolerance: g.tolerance ?? "", lazy: !!g.lazy, hidden: !!g.hidden, members: [],
      }));
      const gUid = groups.map((g) => g._uid); // returned index -> uid
      (c.groups || []).forEach((g, gi) => {
        groups[gi].members = (g.members || []).map((m) => ({ _uid: this.uid(), pref: this.refToPref(m, gUid), alias: m.alias || "", isDefault: !!m.default }));
      });
      this.cfg.groups = groups;
      this.cfg.providers = (c.providers || []).map((p) => ({
        _uid: this.uid(), name: p.name || "", source: p.source || "external",
        behavior: p.behavior || "domain", format: p.format || "mrs", url: p.url || "",
        interval: p.interval || 0, mirror: !!p.mirror, mirrorInterval: p.mirrorInterval || 0,
        proxyIds: [...(p.proxyIds || [])],
        matchers: this.loadMatchers(p.matchers),
      }));
      const pUid = this.cfg.providers.map((p) => p._uid); // providerIdx -> uid
      this.cfg.rules = (c.rules || []).map((r) => ({
        _uid: this.uid(), type: r.type, value: r.value || "",
        providerUid: (r.providerIdx === undefined || r.providerIdx === null) ? null : pUid[r.providerIdx],
        noResolve: !!r.noResolve, pref: this.refToPref(r.target, gUid),
        children: this.loadChildren(r.children, pUid),
      }));
      this.cfg.baseYAML = c.baseYAML || "";
      this.cfg.profileTitle = c.profileTitle || "";
      this.cfg.filename = c.filename || "";
      this.cfg.profileUpdateInterval = c.profileUpdateInterval ?? 1;
      this.cfg.proxiesInterval = c.proxiesInterval || 3600;
    },
    // loadChildren maps a logical rule's API sub-rules (children) into the editor model,
    // recursively. A RULE-SET sub-rule's providerIdx is resolved to the provider's stable
    // uid (pUid: providerIdx -> uid), like a top-level RULE-SET rule. Sub-rules carry no
    // target (they are matchers), so none is read.
    loadChildren(children, pUid) {
      return (children || []).map((c) => ({
        _uid: cuid(), type: c.type, value: c.value || "", noResolve: !!c.noResolve,
        providerUid: (c.providerIdx === undefined || c.providerIdx === null) ? null : pUid[c.providerIdx],
        children: this.loadChildren(c.children, pUid),
      }));
    },
    dumpRule(r, provUidToIdx) {
      const rule = { type: r.type };
      if (this.isLogical(r.type)) {
        rule.children = r.children.map((c) => this.dumpRule(c, provUidToIdx));
      } else if (this.isRuleSet(r.type)) {
        const idx = provUidToIdx[r.providerUid];
        if (idx !== undefined) rule.providerIdx = idx;
      } else if (!this.isMatch(r.type)) {
        rule.value = r.value || "";
      }
      if (this.supportsNoResolve(r.type) && r.noResolve) {
        rule.noResolve = true;
      }
      return rule;
    },
    loadMatchers(matchers) {
      return (matchers || []).map((m) => ({
        _uid: cuid(), type: m.type, value: m.value || "", noResolve: !!m.noResolve,
        children: this.loadChildren(m.children, []),
      }));
    },
    dumpMatchers(matchers) {
      return (matchers || []).map((m) => this.dumpRule(m, {}));
    },
    // refToPref encodes an API PolicyRef ({kind,inboundId,groupIdx}) into the select
    // string; a group ref is stored by the referenced group's stable uid.
    refToPref(ref, gUid) {
      if (!ref) return "direct";
      if (ref.kind === "inbound") return "inbound:" + ref.inboundId;
      if (ref.kind === "group") return "group:" + gUid[ref.groupIdx];
      return ref.kind;
    },
    // prefToRef turns a select string into the JSON PolicyRef the backend expects
    // (a group ref becomes the group's current array index).
    prefToRef(pref, uidToIdx) {
      if (pref.startsWith("inbound:")) return { kind: "inbound", inboundId: Number(pref.slice(8)) };
      if (pref.startsWith("group:")) {
        const i = uidToIdx[+pref.slice(6)];
        return i === undefined ? { kind: "group" } : { kind: "group", groupIdx: i };
      }
      return { kind: pref };
    },
    isDirectNoUdp(pref) {
      if (!pref || !pref.startsWith("inbound:")) return false;
      const id = +pref.slice(8);
      const row = this.aliasRows.find((r) => r.id === id);
      return !!row && !row.unavailable && row.udp === false;
    },

    // ---- config: editing -------------------------------------------------------
    addGroup() { this.cfg.groups.unshift({ _uid: this.uid(), name: "", type: "select", url: "", interval: "", tolerance: "", lazy: false, hidden: false, members: [{ _uid: this.uid(), pref: "direct", alias: "", isDefault: false }] }); },
    addMember(g) { g.members.unshift({ _uid: this.uid(), pref: "direct", alias: "", isDefault: false }); },
    isDefaultMember(g, mi) {
      if (g.type !== "select") return false;
      const explicit = g.members.findIndex((m) => m.isDefault);
      return explicit >= 0 ? mi === explicit : mi === 0;
    },
    setDefaultMember(g, mi) {
      g.members.forEach((m, i) => { m.isDefault = i === mi; });
    },
    addRule() { this.cfg.rules.unshift({ _uid: this.uid(), type: "DOMAIN-SUFFIX", value: "", providerUid: null, noResolve: false, pref: "direct", children: [] }); },
    // addChild prepends a fresh leaf sub-rule to a logical rule (or sub-rule).
    addChild(node) { node.children.unshift(newChild()); },
    addMatcher(p) { p.matchers.unshift({ _uid: cuid(), type: "DOMAIN-SUFFIX", value: "", noResolve: false, children: [] }); },
    addProvider() { this.cfg.providers.unshift({ _uid: this.uid(), name: "", source: "external", behavior: "domain", format: "mrs", url: "", interval: 86400, mirror: false, mirrorInterval: 86400, proxyIds: [], matchers: [] }); this.openProvider(0); },
    openProvider(i) {
      this.loadProxies().catch(() => {});
      this.provForm = { open: true, idx: i, nameErr: "", err: "", bulkOpen: false, bulkType: "DOMAIN-SUFFIX", bulkText: "", bulkErr: "" };
    },
    toggleProviderProxy(proxyId) {
      if (!this.editProv) return;
      if (!Array.isArray(this.editProv.proxyIds)) this.editProv.proxyIds = [];
      const ids = this.editProv.proxyIds;
      const idx = ids.indexOf(proxyId);
      if (idx >= 0) ids.splice(idx, 1); else ids.push(proxyId);
    },
    isValidHTTPURL(raw) {
      if (!raw || /[\x00-\x1f\x7f]/.test(raw)) return false;
      try {
        const u = new URL(raw);
        return (u.protocol === "http:" || u.protocol === "https:") && !!u.hostname && !u.username && !u.password;
      } catch {
        return false;
      }
    },
    validateProviderName(p, idx) {
      const name = (p?.name || "").trim();
      if (!name) return "Provider name is required.";
      if (name === "." || name === ".." || /[/\\,\x00-\x1f\x7f]/.test(name)) {
        return "Provider name cannot be '.' or '..' or contain '/', '\\', or ','.";
      }
      const dup = this.cfg.providers.some((other, i) => i !== idx && (other.name || "").trim() === name);
      if (dup) return "Provider name is already used.";
      return "";
    },
    validateAuthoredMatcherNode(node) {
      if (this.isLogical(node.type)) {
        const n = (node.children || []).length;
        if (node.type === "NOT" && n !== 1) return "NOT must contain exactly 1 nested rule.";
        if (node.type !== "NOT" && n < 2) return `${node.type} must contain at least 2 nested rules.`;
        for (const c of (node.children || [])) {
          const err = this.validateAuthoredMatcherNode(c);
          if (err) return err;
        }
        return "";
      }
      if (!(node.value || "").trim()) return `Rule (${node.type}) value is required.`;
      return "";
    },
    closeProvider() {
      const p = this.editProv;
      if (!p) { this.provForm.open = false; return; }
      const nameErr = this.validateProviderName(p, this.provForm.idx);
      this.provForm.nameErr = nameErr;
      if (nameErr) { this.provForm.err = ""; return; }
      if (!(Number(p.interval) >= 1)) {
        this.provForm.err = "Client refresh interval must be at least 1 second.";
        return;
      }
      if (p.source === "authored") {
        if (!(p.matchers || []).length) {
          this.provForm.err = "Add at least one rule to the authored rule-provider.";
          return;
        }
        for (const m of p.matchers) {
          const err = this.validateAuthoredMatcherNode(m);
          if (err) { this.provForm.err = err; return; }
        }
      } else {
        if (!this.isValidHTTPURL((p.url || "").trim())) {
          this.provForm.err = "Source URL must be a valid http(s):// URL without credentials.";
          return;
        }
        if (p.mirror && Number(p.mirrorInterval) < 0) {
          this.provForm.err = "Mirror cache TTL cannot be negative.";
          return;
        }
      }
      p.name = p.name.trim();
      this.provForm.nameErr = "";
      this.provForm.err = "";
      this.provForm.open = false;
    },
    applyAuthoredBulk() {
      if (!this.editProv) return;
      this.provForm.bulkErr = "";
      try {
        const parsed = this.parseAuthoredBulk(this.provForm.bulkText, this.provForm.bulkType || "DOMAIN-SUFFIX");
        if (!parsed.length) { this.provForm.bulkErr = "Enter at least one rule line."; return; }
        this.editProv.matchers = parsed.concat(this.editProv.matchers);
        this.provForm.bulkText = "";
        this.toast(true, "Added " + parsed.length + (parsed.length === 1 ? " rule." : " rules."));
      } catch (err) {
        this.provForm.bulkErr = err.message;
      }
    },
    parseAuthoredBulk(text, defaultType) {
      const out = [];
      const lines = text.split(/\r?\n/);
      for (let i = 0; i < lines.length; i++) {
        let raw = lines[i].trim();
        if (!raw || raw.startsWith("#") || raw.startsWith("//") || raw === "payload:") continue;
        if (raw.startsWith("- ")) raw = raw.slice(2).trim();
        if ((raw.startsWith("'") && raw.endsWith("'")) || (raw.startsWith('"') && raw.endsWith('"'))) {
          raw = raw.slice(1, -1).trim();
        }
        if (!raw) continue;
        out.push(this.parseAuthoredMatcherExpr(raw, defaultType, true, i + 1));
      }
      return out;
    },
    parseAuthoredMatcherExpr(expr, defaultType, top, lineNo) {
      const comma = expr.indexOf(",");
      if (comma === -1) {
        if (!top) throw new Error("Line " + lineNo + ": nested rule needs TYPE,VALUE.");
        const upper = expr.toUpperCase();
        if (this.ruleInfo(upper)) throw new Error("Line " + lineNo + ": " + upper + " requires a value or nested conditions.");
        return { _uid: cuid(), type: defaultType, value: expr, noResolve: false, children: [] };
      }
      const type = expr.slice(0, comma).trim().toUpperCase();
      const info = this.ruleInfo(type);
      if (!info) throw new Error("Line " + lineNo + ": unknown rule type " + type + ".");
      if (info.isMatch || info.takesProvider) throw new Error("Line " + lineNo + ": " + type + " cannot be used in an authored list.");
      const rest = expr.slice(comma + 1).trim();
      if (info.isLogical) {
        if (!rest.startsWith("(") || !rest.endsWith(")")) throw new Error("Line " + lineNo + ": " + type + " expects ((rule1),(rule2)).");
        const inner = rest.slice(1, -1).trim();
        const parts = splitParenthesizedRules(inner, lineNo);
        if (type === "NOT" && parts.length !== 1) throw new Error("Line " + lineNo + ": NOT must contain exactly one nested rule.");
        if (type !== "NOT" && parts.length < 2) throw new Error("Line " + lineNo + ": " + type + " must contain at least two nested rules.");
        return { _uid: cuid(), type, value: "", noResolve: false, children: parts.map((p) => this.parseAuthoredMatcherExpr(p, defaultType, false, lineNo)) };
      }
      const segs = rest.split(",").map((s) => s.trim());
      if (!segs[0]) throw new Error("Line " + lineNo + ": " + type + " requires a value.");
      let noResolve = false;
      if (segs.length === 2 && segs[1].toLowerCase() === "no-resolve") {
        if (!info.supportsNoResolve) throw new Error("Line " + lineNo + ": no-resolve is not supported here.");
        noResolve = true;
      } else if (segs.length > 1) {
        throw new Error("Line " + lineNo + ": authored rules must not include a routing target (" + segs.slice(1).join(",") + ").");
      }
      return { _uid: cuid(), type, value: segs[0], noResolve, children: [] };
    },
    // checkProvider probes the provider URL via the backend (reachable / file present /
    // right format) and toasts the outcome. Saves nothing; a per-row _checking flag
    // drives the inline spinner.
    async checkProvider(p) {
      if (!p.url) { this.toast(false, "Set the provider URL first"); return; }
      p._checking = true;
      try {
        const payload = { url: p.url, format: p.format };
        if (p.mirror) {
          payload.proxyIds = Array.isArray(p.proxyIds) ? p.proxyIds : [];
        }
        const r = await fetch("/admin/api/config/mihomo/provider/check", {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify(payload),
        });
        if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); return; }
        const d = await r.json().catch(() => ({}));
        this.toast(r.ok, r.ok ? (d.message || "OK") : (d.errMessage || "Check failed"));
      } catch (e) { this.toast(false, "Network: " + e); }
      finally { p._checking = false; }
    },

    // schema lookups — the config UI is driven entirely by the backend schema.
    ruleInfo(t) { return (this.schema?.rules?.types || []).find((r) => r.type === t); },
    groupInfo(t) { return (this.schema?.proxyGroup?.types || []).find((g) => g.type === t); },
    isMatch(t) { return !!this.ruleInfo(t)?.isMatch; },
    isRuleSet(t) { return !!this.ruleInfo(t)?.takesProvider; },
    isLogical(t) { return !!this.ruleInfo(t)?.isLogical; },
    supportsNoResolve(t) { return !!this.ruleInfo(t)?.supportsNoResolve; },
    groupHealthCheck(t) { return !!this.groupInfo(t)?.usesHealthCheck; },
    groupTolerance(t) { return !!this.groupInfo(t)?.usesTolerance; },
    groupPreservesOrder(t) { return !!this.groupInfo(t)?.preservesOrder; },
    memberCanLiveInProvider(pref) {
      if (!pref) return false;
      if (pref.startsWith("inbound:")) return true;
      if (pref.startsWith("group:")) return false;
      return !!(this.schema?.actions || []).find((a) => a.kind === pref)?.canLiveInProvider;
    },
    // which reference categories a rule target / group member may point at.
    ruleDestinations(t) { return this.ruleInfo(t)?.destinations || []; },
    groupItems(t) { return this.groupInfo(t)?.items || []; },

    buildConfigPayload() {
      const uidToIdx = {};
      this.cfg.groups.forEach((g, i) => { uidToIdx[g._uid] = i; });
      const provUidToIdx = {};
      this.cfg.providers.forEach((p, i) => { provUidToIdx[p._uid] = i; });

      const groups = this.cfg.groups.map((g) => {
        const grp = {
          name: g.name, type: g.type, url: g.url || "",
          members: g.members.map((m) => {
            const member = { ...this.prefToRef(m.pref, uidToIdx), alias: m.alias?.trim() || undefined };
            if (g.type === "select" && m.isDefault) member.default = true;
            return member;
          }),
        };
        if (this.groupHealthCheck(g.type)) {
          if (g.interval !== "" && g.interval != null) grp.interval = Number(g.interval);
          grp.lazy = !!g.lazy;
        }
        if (this.groupTolerance(g.type) && g.tolerance !== "" && g.tolerance != null) {
          grp.tolerance = Number(g.tolerance);
        }
        if (g.hidden) grp.hidden = true;
        return grp;
      });

      const rules = this.cfg.rules.map((r) => ({
        ...this.dumpRule(r, provUidToIdx),
        target: this.prefToRef(r.pref, uidToIdx),
      }));

      const providers = this.cfg.providers.map((p) => {
        if (p.source === "authored") {
          return {
            name: p.name, source: "authored", behavior: "classical", format: "text",
            url: "", interval: p.interval || 0, mirror: false, mirrorInterval: 0,
            matchers: this.dumpMatchers(p.matchers),
          };
        }
        return {
          name: p.name, source: "external", behavior: p.behavior || "", format: p.format || "",
          url: p.url || "", interval: p.interval || 0,
          mirror: !!p.mirror, mirrorInterval: p.mirror ? (p.mirrorInterval || 0) : 0,
          proxyIds: p.mirror ? (p.proxyIds || []) : [],
        };
      });

      const payload = {
        inboundAliases: Object.entries(this.cfg.inboundAliases)
          .filter(([, name]) => name.trim())
          .map(([id, name]) => ({ inboundId: Number(id), name: name.trim() })),
        hideGlobal: this.cfg.hideGlobal, blockUnsupportedUDP: this.cfg.blockUnsupportedUDP, baseYAML: this.cfg.baseYAML, groups, rules, providers,
        profileTitle: this.cfg.profileTitle || "",
        filename: this.cfg.filename || "",
        profileUpdateInterval: Number(this.cfg.profileUpdateInterval) || 0,
        proxiesInterval: Number(this.cfg.proxiesInterval) || 0,
      };
      if (this.cfgScope.kind === "user") payload.userId = this.cfgScope.userId;
      return payload;
    },
    scheduleValidate() {
      if (this.validationWatchKey === this._lastValidatedKey) return;
      clearTimeout(this.validateTimer);
      const delay = (this.cfgValidation.errors?.length || 0) > 0 ? 60 : 100;
      this.validateTimer = setTimeout(() => this.validateConfig(), delay);
    },
    async validateConfig() {
      if (!this.scopeReady || this.tab !== "config") return;
      this._lastValidatedKey = this.validationWatchKey;
      clearTimeout(this.validateTimer);
      this.validateCtrl?.abort();
      const ctrl = new AbortController();
      this.validateCtrl = ctrl;
      const seq = ++this.validateSeq;
      try {
        const r = await fetch("/admin/api/config/mihomo/validate", {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify(this.buildConfigPayload()),
          signal: ctrl.signal,
        });
        if (ctrl.signal.aborted || seq !== this.validateSeq) return;
        if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); return; }
        if (!r.ok) return;
        const d = await r.json();
        if (ctrl.signal.aborted || seq !== this.validateSeq) return;
        this.cfgValidation = { valid: !!d.valid, errors: d.errors || [], warnings: d.warnings || [], infos: d.infos || [] };
      } catch (e) {
        if (e?.name !== "AbortError") { /* ignore transient network glitches during live edit */ }
      }
    },
    async saveConfig() {
      const payload = this.buildConfigPayload();
      const scope = this.draftScope;
      const request = this.scopeRequest;
      const saved = JSON.stringify(this.cfg);
      const result = await this.post("/admin/api/config/mihomo/save", payload);
      if (result.ok && this.scopeRequest === request && this.draftScope === scope) {
        this.draftBaseline = saved;
        this.drafts.delete(scope);
        this.loadProxies().catch(() => {});
        this.validateConfig();
        try {
          const config = await this.getJSON("/admin/api/config/mihomo" + (scope ? "?user=" + scope : ""));
          if (request === this.scopeRequest) this.configRevision = config.revision;
        } catch {
          if (request === this.scopeRequest) {
            this.configRevision = null;
            this.toast(false, "Config saved. Reload to see its version.");
          }
        }
      }
    },

    // ---- http / ui -------------------------------------------------------------
    async getJSON(url, signal) {
      const r = await fetch(url, { signal, headers: { Accept: "application/json" } });
      if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); throw new Error("auth"); }
      if (!r.ok) throw new Error("HTTP " + r.status);
      return r.json();
    },
    // post sends a JSON mutation and normalises the API's idiomatic contract — 2xx with
    // {message}, 4xx with {errMessage}, or 204 (no body) — into a {ok, msg, data} shape
    // the callers use. A 401/403 bounces to the login page.
    async post(url, body) {
      this.busy = true;
      try {
        const r = await fetch(url, {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify(body),
        });
        if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); return { ok: false }; }
        const d = r.status === 204 ? {} : await r.json().catch(() => ({}));
        const ok = r.ok;
        const msg = ok ? (d.message || "Done") : (d.errMessage || "Error");
        this.toast(ok, msg);
        return { ok, msg, data: d, status: r.status };
      } catch (e) { this.toast(false, "Network: " + e); return { ok: false }; }
      finally { this.busy = false; }
    },
    // logout clears the session (POST), then navigates to the login page itself.
    async logout() {
      try { await fetch("/admin/api/logout", { method: "POST", headers: { Accept: "application/json" } }); } catch (_) { /* navigate regardless */ }
      location.assign("/admin/login");
    },
    toast(ok, msg) {
      const id = ++this.nextToastId;
      this.toasts.push({ id, ok, msg });
      setTimeout(() => { this.toasts = this.toasts.filter((t) => t.id !== id); }, ok ? 2800 : 6000);
    },
    async copyLink(link, index) {
      const list = this.subscription;
      try {
        await navigator.clipboard.writeText(link.value);
        this.observeClipboard(null);
        list.copied = index;
      } catch {
        this.toast(false, "Failed to copy");
      }
    },
    hsize(b) {
      b = b || 0;
      if (b < 1024) return b + " B";
      const u = ["KB", "MB", "GB", "TB", "PB"];
      let i = -1;
      do { b /= 1024; i++; } while (b >= 1024 && i < u.length - 1);
      return b.toFixed(1) + " " + u[i];
    },

    // ---- users --------------------------------------------------------------
    openCreateUser() { this.uForm = { open: true, id: 0, name: "", nameErr: "", description: "", inbounds: [] }; },
    openSubscription(u) {
      this.subscription = { open: true, id: u.id, name: u.name, tab: "links", links: u.sub.links, copied: null, rawUA: false, clientsState: "idle" };
    },
    switchSubscriptionTab(tab, focus = false) {
      this.subscription.tab = tab;
      if (focus) document.getElementById("subscription-" + tab + "-tab").focus();
      if (tab === "info" && this.subscription.clientsState === "idle") this.loadSubscriptionClients();
    },
    openEdit(u) {
      this.uForm = { open: true, id: u.id, name: u.name, nameErr: "", description: u.description || "", inbounds: (u.inbounds || []).map((i) => i.id) };
    },
    versionLabel(revision, personal) {
      return (personal ? "Custom v" : "All v") + revision;
    },
    clientOutdatedLabel(client) {
      if (client.current) return "";
      return client.contentChanged ? " (outdated · YAML changed)" : " (outdated)";
    },
    fetchTime(timestamp) {
      return new Date(timestamp).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
    },
    async loadSubscriptionClients(refresh = false) {
      const form = this.subscription;
      const request = (form.clientsRequest || 0) + 1;
      form.clientsRequest = request;
      if (!refresh) form.clientsState = "loading";
      try {
        const { clients, revision, personal } = await this.getJSON("/admin/api/users/" + form.id + "/subscription-clients");
        if (form.clientsRequest !== request) return;
        form.targetVersion = this.versionLabel(revision, personal);
        form.clients = clients;
        form.clientsState = "ready";
      } catch (_) {
        if (form.clientsRequest === request) form.clientsState = "error";
      }
    },
    async setDeviceName(hwid, name) {
      const form = this.subscription;
      const path = "/admin/api/users/" + form.id + "/device-names/";
      const result = name.trim()
        ? await this.post(path + "save", { hwid, name })
        : await this.post(path + "delete", { hwid });
      if (form === this.subscription && form.open && (result.ok || result.status === 404)) {
        await this.loadSubscriptionClients(true);
      }
      return result;
    },
    async deleteSubscriptionClients(client) {
      const form = this.subscription;
      if (!client && !await this.confirmDelete("Delete all client records?", form.name, "Saved device names are kept. Clients will appear again the next time they fetch this subscription.")) return;
      const path = "/admin/api/users/" + form.id + "/subscription-clients/";
      const result = client
        ? await this.post(path + "delete", { userAgent: client.userAgent, hwid: client.hwid })
        : await this.post(path + "clear");
      if (result.ok) {
        if (form === this.subscription && form.open) await this.loadSubscriptionClients();
        await this.loadUsers();
      }
    },
    async submitUser() {
      const f = this.uForm;
      if (!f.id) {
        const name = (f.name || "").trim().toLowerCase();
        if (!/^[a-z0-9_-]{1,32}$/.test(name)) {
          f.nameErr = "Use 1–32 lowercase letters, digits, '_' or '-'.";
          return;
        }
        f.name = name;
        f.nameErr = "";
      }
      const url = f.id ? "/admin/api/users/edit" : "/admin/api/users/create";
      const params = { inboundIDs: f.inbounds, description: f.description };
      if (f.id) params.id = f.id; else params.name = f.name;
      const d = await this.post(url, params);
      if (d.ok) { this.uForm.open = false; this.loadUsers(); }
    },
    async deleteUser(u) {
      if (!await this.confirmDelete("Delete user?", u.name, "This user will lose access to their subscription and inbounds.", true)) return;
      this.actingId = u.id;
      try { const d = await this.post("/admin/api/users/delete", { id: u.id }); if (d.ok) await this.loadUsers(); }
      finally { this.actingId = 0; }
    },
    async recreateUser(u) {
      this.actingId = u.id;
      try { const d = await this.post("/admin/api/users/recreate", { id: u.id }); if (d.ok) await this.loadUsers(); }
      finally { this.actingId = 0; }
    },

    // ---- nodes --------------------------------------------------------------
    // A blank inbound row: vless by default, with an empty hysteria2 cred bag ready for
    // when the operator switches the kind to hysteria2.
    blankInbound() { return { key: this.uid(), id: 0, name: "", port: "", publicPort: "", kind: "vless", udp: true, hasSavedVless: false, vlessTouched: false, importing: false, showAllOptions: false, vless: { network: "tcp", security: "none", flow: "", xhttpMode: "auto" }, alpn: "", hy2: { password: "", obfs: "salamander", obfsPassword: "", sni: "", up: "", down: "" }, options: [] }; },
    openCreateNode() {
      this.loadProxies().catch(() => {});
      this.nodeForm = { open: true, id: 0, name: "", vpnHost: "", panelBaseURL: "", panelBasePath: "", token: "", err: "", proxyIds: [], inbounds: [this.blankInbound()] };
    },
    openNode(n) {
      this.loadProxies().catch(() => {});
      this.nodeForm = {
        open: true, id: n.id, originalName: n.name, name: n.name, vpnHost: n.vpnHost, panelBaseURL: n.panelBaseURL,
        panelBasePath: n.panelBasePath, token: "", err: "", proxyIds: [...(n.proxyIds || [])],
        inbounds: (n.inbounds || []).map((i) => ({
          key: this.uid(), id: i.id, name: i.name, port: i.port, publicPort: i.publicPort || "", kind: i.kind || "vless", udp: i.udp !== false,
          hasSavedVless: !!i.vless, vlessTouched: false, importing: false, showAllOptions: false,
          vless: { network: "tcp", security: "none", flow: "", ...i.vless, xhttpMode: i.vless?.xhttpMode || "auto" }, alpn: (i.vless?.alpn || []).join(", "),
          hy2: {
            password: (i.hysteria2 && i.hysteria2.password) || "", obfs: i.hysteria2 ? (i.hysteria2.obfs || "") : "salamander",
            obfsPassword: (i.hysteria2 && i.hysteria2.obfsPassword) || "", sni: (i.hysteria2 && i.hysteria2.sni) || "",
            up: (i.hysteria2 && i.hysteria2.up) || "", down: (i.hysteria2 && i.hysteria2.down) || "",
          },
          options: (i.options || []).map((o) => ({ uid: this.uid(), key: o.key || "", type: o.type || "string", value: o.value || "" })),
        })),
      };
    },
    addInbound() { this.nodeForm.inbounds.unshift(this.blankInbound()); },
    async removeInbound(i) {
      const inb = this.nodeForm.inbounds[i];
      if (!inb) return;
      const label = (inb.name || "").trim() || (inb.port ? ("port " + inb.port) : "this inbound");
      if (!await this.confirmDelete("Remove inbound?", label, "This removes the inbound from the node when you save.")) return;
      this.nodeForm.inbounds.splice(i, 1);
    },
    visibleInboundOptions(inb) {
      const opts = inb.options || [];
      return inb.showAllOptions ? opts : opts.slice(0, 3);
    },
    addInboundOption(inb) {
      inb.options.push({ uid: this.uid(), key: "", type: "string", value: "" });
      if (inb.options.length > 3) inb.showAllOptions = true;
    },
    removeInboundOption(inb, uid) {
      inb.options = (inb.options || []).filter((o) => o.uid !== uid);
    },
    onOptionTypeChange(opt) {
      if (opt.type === "bool" && opt.value !== "true" && opt.value !== "false") opt.value = "true";
    },
    async importVless(inb) {
      const f = this.nodeForm;
      inb.importing = true;
      try {
        const options = (inb.options || [])
          .map((opt) => ({ key: (opt.key || "").trim(), type: opt.type || "string", value: (opt.value || "").trim() }))
          .filter((opt) => opt.key !== "" || opt.value !== "");
        const res = await fetch("/admin/api/nodes/import-vless", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            nodeId: f.id || 0,
            panelBaseURL: f.panelBaseURL,
            panelBasePath: f.panelBasePath,
            token: f.token,
            proxyIds: f.proxyIds || [],
            port: Number(inb.port),
            options,
          }),
        });
        if (res.status === 401) { location.href = "/admin/login"; return; }
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.toast(false, data.errMessage || ("Error " + res.status));
          return;
        }
        const v = data.vless || {};
        inb.vless = { network: "tcp", security: "none", flow: "", ...v, xhttpMode: v.xhttpMode || "auto" };
        inb.alpn = (v.alpn || []).join(", ");
        inb.options = (data.options || []).map((o) => ({ uid: this.uid(), key: o.key || "", type: o.type || "string", value: o.value || "" }));
        inb.hasSavedVless = true;
        inb.vlessTouched = true;
        this.toast(true, "Imported settings from 3x-ui");
      } catch (e) {
        this.toast(false, "Network error: " + e.message);
      } finally {
        inb.importing = false;
      }
    },
    manualVless(inb) {
      const v = inb.vless;
      const settings = { network: v.network, security: v.security };
      if (v.network === "tcp" && v.security !== "none") settings.flow = v.flow;
      if (v.network === "ws") Object.assign(settings, { wsPath: v.wsPath, wsHost: v.wsHost });
      if (v.network === "grpc") settings.grpcService = v.grpcService;
      if (v.network === "xhttp") Object.assign(settings, {
        xhttpPath: v.xhttpPath, xhttpHost: v.xhttpHost, xhttpMode: v.xhttpMode,
      });
      if (v.security === "tls") {
        settings.sni = v.sni;
        settings.alpn = inb.alpn.split(",").map(s => s.trim()).filter(Boolean);
        settings.fingerprint = v.fingerprint;
      }
      if (v.security === "reality") Object.assign(settings, {
        publicKey: v.publicKey, shortId: v.shortId, serverName: v.serverName, fingerprint: v.fingerprint,
      });
      return settings;
    },
    async saveNode() {
      const f = this.nodeForm;
      f.err = "";
      if (!(f.name || "").trim()) { f.err = "Node name is required."; return; }
      if (!(f.vpnHost || "").trim()) { f.err = "Client domain is required."; return; }
      if (!(f.panelBaseURL || "").trim()) { f.err = "3x-ui panel base URL is required."; return; }
      if (!(f.panelBasePath || "").trim()) { f.err = "3x-ui panel base path is required."; return; }
      const nonEmptyInbounds = f.inbounds.filter((inb) => (inb.name || "").trim() || inb.port);
      if (!nonEmptyInbounds.length) { f.err = "Add at least one inbound."; return; }
      for (const inb of nonEmptyInbounds) {
        const port = Number(inb.port);
        if (!(inb.name || "").trim()) { f.err = "Each inbound needs a name."; return; }
        if (!Number.isInteger(port) || port < 1 || port > 65535) { f.err = `Inbound "${inb.name.trim()}": port must be 1–65535.`; return; }
        if (inb.publicPort !== "" && inb.publicPort != null) {
          const pub = Number(inb.publicPort);
          if (!Number.isInteger(pub) || pub < 1 || pub > 65535) { f.err = `Inbound "${inb.name.trim()}": public port must be 1–65535.`; return; }
        }
      }
      const inbounds = nonEmptyInbounds
        .map((inb) => {
          const options = (inb.options || [])
            .map((opt) => ({ key: (opt.key || "").trim(), type: opt.type || "string", value: (opt.value || "").trim() }))
            .filter((opt) => opt.key !== "" || opt.value !== "");
          const o = { id: inb.id || 0, name: inb.name, port: Number(inb.port), kind: inb.kind || "vless", udp: inb.kind === "hysteria2" || inb.udp, options };
          if (inb.publicPort !== "" && inb.publicPort != null) {
            o.publicPort = Number(inb.publicPort);
          }
          if (o.kind === "vless" && (inb.hasSavedVless || inb.vlessTouched)) {
            o.vless = this.manualVless(inb);
          }
          if (o.kind === "hysteria2") {
            o.hysteria2 = {
              password: inb.hy2.password, obfs: inb.hy2.obfs, obfsPassword: inb.hy2.obfs ? inb.hy2.obfsPassword : "",
              sni: inb.hy2.sni, up: inb.hy2.up, down: inb.hy2.down,
            };
          }
          return o;
        });
      const d = await this.post("/admin/api/nodes/save", {
        id: f.id || 0, name: f.name, vpnHost: f.vpnHost, panelBaseURL: f.panelBaseURL,
        panelBasePath: f.panelBasePath, token: f.token, proxyIds: f.proxyIds || [], inbounds,
      });
      if (d.ok) { this.nodeForm.open = false; await Promise.all([this.reloadNodes(), this.loadProxies().catch(() => {})]); }
    },
    async deleteNode(n) {
      if (!await this.confirmDelete("Delete node?", n.name, "This removes the node and its inbounds from the registry.")) return;
      const d = await this.post("/admin/api/nodes/delete", { id: n.id });
      if (d.ok) await Promise.all([this.reloadNodes(), this.loadProxies().catch(() => {})]);
    },

    // ---- outbound proxies ------------------------------------------------------
    async loadProxies() {
      const data = await this.getJSON("/admin/api/proxies");
      this.proxyCatalog = {
        proxies: data.proxies || [],
        nodes: data.nodes || [],
        mirroredProviders: data.mirroredProviders || [],
      };
    },
    async openProxyModal() {
      this.navOpen = false;
      try { await this.loadProxies(); } catch (e) { this.toast(false, "Loading proxies: " + e); return; }
      const list = this.proxyCatalog.proxies;
      const current = list.find((p) => p.id === this.proxyForm.id);
      if (current) this.selectProxy(current);
      else if (list.length) this.selectProxy(list[0]);
      else this.startNewProxy();
      this.proxyModal.open = true;
    },
    startNewProxy() {
      this.proxyShowPass = false;
      this.proxyRevealing = false;
      this.proxyForm = { id: 0, originalName: "", name: "", protocol: "socks5", address: "", username: "", password: "", hasPassword: false, passwordLoaded: true, passwordTouched: false, enabled: true, nodeIds: [], ruleProviders: [] };
      this.$nextTick(() => this.$refs.proxyNameInput?.focus());
    },
    splitProxyEndpoint(raw) {
      const trimmed = (raw || "").trim();
      const m = trimmed.match(/^(socks5h?|https?):\/\/(.*)$/i);
      if (m) return { protocol: m[1].toLowerCase(), address: m[2] };
      return { protocol: "socks5", address: trimmed };
    },
    composeProxyBaseUrl(f) {
      const addr = (f.address || "").trim();
      if (!addr) return "";
      if (/^[a-z][a-z0-9+.-]*:\/\//i.test(addr)) return addr;
      return `${f.protocol || "socks5"}://${addr}`;
    },
    proxyAddressPlaceholder(proto) {
      if (proto === "http") return "proxy.internal:3128";
      if (proto === "https") return "proxy.example.com:8443";
      return "172.18.0.1:10898";
    },
    onProxyAddressInput() {
      const raw = (this.proxyForm.address || "").trim();
      const m = raw.match(/^(socks5h?|https?):\/\/(.+)$/i);
      if (!m) return;
      this.proxyForm.protocol = m[1].toLowerCase();
      let rest = m[2];
      const slash = rest.indexOf("/");
      const authority = slash >= 0 ? rest.slice(0, slash) : rest;
      const at = authority.lastIndexOf("@");
      if (at >= 0) {
        const userinfo = authority.slice(0, at);
        rest = rest.slice(at + 1);
        const safeDecode = (s) => { try { return decodeURIComponent(s); } catch { return s; } };
        const colon = userinfo.indexOf(":");
        if (colon >= 0) {
          this.proxyForm.username = safeDecode(userinfo.slice(0, colon));
          this.proxyForm.password = safeDecode(userinfo.slice(colon + 1));
        } else {
          this.proxyForm.username = safeDecode(userinfo);
          this.proxyForm.password = "";
        }
        this.proxyForm.passwordLoaded = true;
        this.proxyForm.passwordTouched = true;
      }
      this.proxyForm.address = rest;
    },
    selectProxy(p) {
      this.proxyShowPass = false;
      this.proxyRevealing = false;
      const ep = this.splitProxyEndpoint(p.url);
      this.proxyForm = {
        id: p.id, originalName: p.name, name: p.name, protocol: ep.protocol, address: ep.address,
        username: p.username || "", password: "", hasPassword: !!p.hasPassword,
        passwordLoaded: !p.hasPassword, passwordTouched: false, enabled: !!p.enabled,
        nodeIds: [...(p.nodeIds || [])],
        ruleProviders: (p.ruleProviders || []).map((rp) => ({ configId: rp.configId, name: rp.name })),
      };
    },
    async toggleProxyPassword() {
      if (this.proxyShowPass) { this.proxyShowPass = false; return; }
      const f = this.proxyForm;
      if (f.id > 0 && f.hasPassword && !f.passwordLoaded && !f.passwordTouched) {
        const targetId = f.id;
        this.proxyRevealing = true;
        try {
          const r = await fetch("/admin/api/proxies/password", {
            method: "POST",
            headers: { "Content-Type": "application/json", Accept: "application/json" },
            body: JSON.stringify({ id: targetId }),
          });
          if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); return; }
          const d = await r.json().catch(() => ({}));
          if (!r.ok) { this.toast(false, d.errMessage || "Could not reveal password"); return; }
          if (this.proxyForm.id === targetId && !this.proxyForm.passwordTouched) {
            this.proxyForm.password = d.password || "";
            this.proxyForm.passwordLoaded = true;
            this.proxyShowPass = true;
          }
        } catch (e) {
          this.toast(false, "Network: " + e);
        } finally {
          this.proxyRevealing = false;
        }
        return;
      }
      this.proxyShowPass = true;
    },
    proxyDraftPreviewUrl(f) {
      const raw = this.composeProxyBaseUrl(f);
      if (!raw) return "Not saved yet";
      const sep = raw.indexOf("://");
      const hasPass = !!(f.password || (f.hasPassword && !f.passwordLoaded && !f.passwordTouched));
      if (sep < 0 || (!f.username && !hasPass)) return raw;
      const scheme = raw.slice(0, sep);
      const rest = raw.slice(sep + 3).replace(/^[^@/]*@/, "");
      const creds = hasPass ? `${f.username || ""}:•••••@` : `${f.username}@`;
      return `${scheme}://${creds}${rest}`;
    },
    toggleNodeProxy(proxyId) {
      const ids = this.nodeForm.proxyIds || [];
      const idx = ids.indexOf(proxyId);
      if (idx >= 0) ids.splice(idx, 1); else ids.push(proxyId);
    },
    toggleProxyNode(nodeId) {
      const ids = this.proxyForm.nodeIds;
      const idx = ids.indexOf(nodeId);
      if (idx >= 0) ids.splice(idx, 1); else ids.push(nodeId);
    },
    hasProxyProvider(configId, name) {
      return this.proxyForm.ruleProviders.some((rp) => rp.configId === configId && rp.name === name);
    },
    toggleProxyProvider(configId, name) {
      const idx = this.proxyForm.ruleProviders.findIndex((rp) => rp.configId === configId && rp.name === name);
      if (idx >= 0) this.proxyForm.ruleProviders.splice(idx, 1);
      else this.proxyForm.ruleProviders.push({ configId, name });
    },
    nodeProxyCollisions(nodeId) {
      return (this.proxyCatalog.proxies || [])
        .filter((p) => p.enabled && p.id !== this.proxyForm.id && (p.nodeIds || []).includes(nodeId))
        .map((p) => p.name);
    },
    providerProxyCollisions(configId, name) {
      return (this.proxyCatalog.proxies || [])
        .filter((p) => p.enabled && p.id !== this.proxyForm.id && (p.ruleProviders || []).some((rp) => rp.configId === configId && rp.name === name))
        .map((p) => p.name);
    },
    proxyTargetSummary(p) {
      const n = (p.nodeIds || []).length;
      const m = (p.ruleProviders || []).length;
      const parts = [];
      if (n) parts.push(n === 1 ? "1 panel" : n + " panels");
      if (m) parts.push(m === 1 ? "1 mirror" : m + " mirrors");
      return parts.length ? parts.join(" · ") : "No targets";
    },
    async testProxy() {
      const f = this.proxyForm;
      const url = this.composeProxyBaseUrl(f);
      if (!url) { this.toast(false, "Enter a proxy address first"); return; }
      const body = { url, username: f.username || "" };
      if (f.id > 0 && f.hasPassword && !f.passwordLoaded && !f.passwordTouched) {
        body.id = f.id;
      } else {
        body.password = f.password || "";
      }
      this.proxyTesting = true;
      try {
        const r = await fetch("/admin/api/proxies/test", {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify(body),
        });
        if (r.status === 401 || r.status === 403) { location.assign("/admin/login"); return; }
        const d = await r.json().catch(() => ({}));
        this.toast(r.ok, r.ok ? (d.message || "Proxy reachable") : (d.errMessage || "Test failed"));
      } catch (e) {
        this.toast(false, "Network: " + e);
      } finally {
        this.proxyTesting = false;
      }
    },
    async saveProxy() {
      const f = this.proxyForm;
      const payload = {
        id: f.id || 0,
        name: f.name,
        url: this.composeProxyBaseUrl(f),
        username: f.username || "",
        enabled: !!f.enabled,
        nodeIds: f.nodeIds || [],
        ruleProviders: (f.ruleProviders || []).map((rp) => ({ configId: rp.configId, name: rp.name })),
      };
      if (!(f.id > 0 && f.hasPassword && !f.passwordLoaded && !f.passwordTouched)) {
        payload.password = f.password || "";
        if (f.id > 0 && payload.password === "") payload.clearPassword = true;
      }
      const d = await this.post("/admin/api/proxies/save", payload);
      if (!d.ok) return;
      await this.loadProxies();
      this.nodesFreshUntil = 0;
      await this.loadNodes();
      if (this.nodeForm.open && this.nodeForm.id) {
        const updatedNode = this.nodes.find((n) => n.id === this.nodeForm.id);
        if (updatedNode) this.nodeForm.proxyIds = [...(updatedNode.proxyIds || [])];
      }
      this.syncConfigProviderProxies();
      const saved = this.proxyCatalog.proxies.find((p) => (f.id ? p.id === f.id : p.name === f.name.trim()));
      if (saved) this.selectProxy(saved);
    },
    syncConfigProviderProxies() {
      const targetUserId = this.cfgScope.kind === "user" ? this.cfgScope.userId : 0;
      const configIds = new Set(
        (this.proxyCatalog.mirroredProviders || [])
          .filter((m) => (m.userId || 0) === targetUserId)
          .map((m) => m.configId),
      );
      if (!configIds.size) return;
      const wasClean = this.draftBaseline === JSON.stringify(this.cfg);
      for (const prov of (this.cfg.providers || [])) {
        if (prov.source === "authored" || !prov.mirror || !prov.name) continue;
        prov.proxyIds = (this.proxyCatalog.proxies || [])
          .filter((p) => (p.ruleProviders || []).some((rp) => configIds.has(rp.configId) && rp.name === prov.name))
          .map((p) => p.id);
      }
      if (wasClean) this.draftBaseline = JSON.stringify(this.cfg);
    },
    async deleteProxy(p) {
      if (!p.id) return;
      if (!await this.confirmDelete("Delete proxy?", p.originalName || p.name, "Panels and mirrors using only this proxy will fall back to direct connections.")) return;
      const d = await this.post("/admin/api/proxies/delete", { id: p.id });
      if (!d.ok) return;
      await this.loadProxies();
      this.nodesFreshUntil = 0;
      await this.loadNodes();
      if (this.nodeForm.open) {
        this.nodeForm.proxyIds = (this.nodeForm.proxyIds || []).filter((id) => id !== p.id);
      }
      const wasClean = this.draftBaseline === JSON.stringify(this.cfg);
      for (const prov of (this.cfg.providers || [])) {
        if (Array.isArray(prov.proxyIds)) prov.proxyIds = prov.proxyIds.filter((id) => id !== p.id);
      }
      if (wasClean) this.draftBaseline = JSON.stringify(this.cfg);
      if (this.proxyCatalog.proxies.length) this.selectProxy(this.proxyCatalog.proxies[0]);
      else this.startNewProxy();
    },

    confirmDelete(title, name, effect, requireName = false) {
      return new Promise(resolve => { this.deletePrompt = { title, name, effect, requireName, typedName: "", resolve }; });
    },
    answerDelete(answer) {
      if (answer && this.deletePrompt?.requireName && this.deletePrompt.typedName !== this.deletePrompt.name) return;
      this.deletePrompt?.resolve(answer);
      this.deletePrompt = null;
    },
    positionHelp(event) {
      const help = event?.currentTarget || event?.target?.closest?.(".option-help");
      if (!help) return;
      const icon = help.getBoundingClientRect();
      const viewportWidth = document.documentElement.clientWidth;
      const gutter = 12;
      const gap = 6;
      const available = help.classList.contains("help-left")
        ? icon.left - gutter - gap
        : viewportWidth - icon.right - gutter - gap;
      const minimum = Math.min(160, viewportWidth - 2 * gutter);
      help.style.setProperty("--help-width", Math.max(available, minimum) + "px");
      help.style.setProperty("--help-offset", (gap - Math.max(minimum - available, 0)) + "px");
    },
    toggleTouchHelp(event, id) {
      event.stopPropagation();
      if (this.openTouchHelp === id) {
        this.openTouchHelp = null;
        event.currentTarget?.blur();
        return;
      }
      const host = event.currentTarget?.closest(".option-help");
      if (host) this.positionHelp({ currentTarget: host });
      this.openTouchHelp = id;
    },
    dismissTouchHelp(event) {
      if (!this.openTouchHelp) return;
      if (event.target.closest(".diag-pop")) return;
      const host = event.target.closest(".option-help, .diag-host");
      if (host && host.classList.contains("touch-open")) return;
      if (event.target.closest(".help-icon, .diag-cue, .diag-sum-btn")) return;
      this.openTouchHelp = null;
    },
    jumpToDiag(anchorId) {
      if (!anchorId) return;
      this.openTouchHelp = null;
      const focusTarget = () => {
        const el = document.getElementById(anchorId);
        if (!el) return;
        el.scrollIntoView({ behavior: "smooth", block: "center" });
        el.classList.remove("diag-flash");
        void el.offsetWidth;
        el.classList.add("diag-flash");
        clearTimeout(el._diagFlashTimer);
        el._diagFlashTimer = setTimeout(() => el.classList.remove("diag-flash"), 1400);
      };
      if (anchorId === "config-aliases-card" && !this.aliasesExpanded) {
        this.aliasesExpanded = true;
        this.$nextTick(focusTarget);
        return;
      }
      focusTarget();
    },
    closeModals() {
      if (this.deletePrompt) { this.answerDelete(false); return; }
      if (this.openTouchHelp) { this.openTouchHelp = null; return; }
      if (this.proxyModal.open) { this.proxyModal.open = false; this.proxyShowPass = false; return; }
      this.uForm.open = false; this.nodeForm.open = false; this.inboundFilterOpen = false; this.subscription.open = false; this.navOpen = false;
    },
  },
  mounted() {
    this.load(this.tab);
    this.loadProxies().catch(() => {});
    document.addEventListener("visibilitychange", this.onVisibilityChange);
    document.addEventListener("pointerdown", this.dismissTouchHelp, true);
    window.addEventListener("keydown", (e) => { if (e.key === "Escape") this.closeModals(); });
  },
  beforeUnmount() {
    document.removeEventListener("visibilitychange", this.onVisibilityChange);
    document.removeEventListener("pointerdown", this.dismissTouchHelp, true);
  },
});

// Sortable moves DOM nodes during a drag. Restore the original position before
// updating the array so Vue can reconcile its keyed children against the original DOM.
app.directive("sortable", {
  mounted(el, binding) {
    el._sortList = binding.value.list;
    el._sortable = Sortable.create(el, {
      handle: binding.value.handle, draggable: binding.value.item, animation: 150,
      onEnd({ item, from, oldIndex, oldDraggableIndex, newDraggableIndex }) {
        if (oldDraggableIndex === newDraggableIndex) return;
        item.remove();
        from.insertBefore(item, from.children[oldIndex] || null);
        const [moved] = el._sortList.splice(oldDraggableIndex, 1);
        el._sortList.splice(newDraggableIndex, 0, moved);
      },
    });
  },
  updated(el, binding) { el._sortList = binding.value.list; },
  unmounted(el) { el._sortable.destroy(); },
});

// diag-cue: single minimalist inline icon per config item (error > warning > info > help).
// All diagnostics for that item collapse into one rich teleported popover with hover-intent,
// click-to-pin, and automatic code/entity token formatting.
app.component("diag-cue", {
  props: {
    errors: { type: Array, default: () => [] },
    warnings: { type: Array, default: () => [] },
    infos: { type: Array, default: () => [] },
    note: { type: Object, default: null }, // optional static { title, message } help fallback
    idPrefix: { type: String, required: true },
    openId: { type: String, default: "" },
  },
  emits: ["toggle"],
  data() {
    return { hovered: false, coords: { left: 0, top: 0 }, closeTimer: 0 };
  },
  computed: {
    entries() {
      const out = [];
      for (const d of this.errors) {
        out.push({ kind: "error", tag: "Error", title: d.title || "Validation error", tokens: tokenizeDiagText(d.message) });
      }
      for (const d of this.warnings) {
        out.push({ kind: "warn", tag: "Warning", title: d.title || "Warning", tokens: tokenizeDiagText(d.message) });
      }
      for (const d of this.infos) {
        out.push({ kind: "info", tag: "Generated", title: d.title || "Generated YAML", tokens: tokenizeDiagText(d.message) });
      }
      if (this.note) {
        out.push({ kind: "note", tag: "Option", title: this.note.title, tokens: tokenizeDiagText(this.note.message) });
      }
      return out;
    },
    severity() {
      if (this.errors.length) return "error";
      if (this.warnings.length) return "warn";
      if (this.infos.length) return "info";
      if (this.note) return "help";
      return "";
    },
    badgeCount() {
      if (this.errors.length > 1) return this.errors.length;
      if (!this.errors.length && this.warnings.length > 1) return this.warnings.length;
      return 0;
    },
    pinned() { return this.openId === this.idPrefix; },
    visible() { return this.entries.length > 0 && (this.hovered || this.pinned); },
    ariaLabel() {
      const parts = [];
      if (this.errors.length) parts.push(this.errors.length === 1 ? (this.errors[0].title || "1 error") : `${this.errors.length} errors`);
      if (this.warnings.length) parts.push(this.warnings.length === 1 ? (this.warnings[0].title || "1 warning") : `${this.warnings.length} warnings`);
      if (this.infos.length) parts.push(this.infos.length === 1 ? (this.infos[0].title || "1 generated YAML note") : `${this.infos.length} generated YAML notes`);
      if (!parts.length && this.note) return this.note.title;
      return parts.join(", ");
    },
  },
  watch: {
    visible(on) {
      if (on) {
        this.$nextTick(() => this.updatePos());
        window.addEventListener("scroll", this.onWindowScroll, true);
        window.addEventListener("resize", this.updatePos);
      } else {
        window.removeEventListener("scroll", this.onWindowScroll, true);
        window.removeEventListener("resize", this.updatePos);
      }
    },
    pinned(on) {
      if (!on) this.hovered = false;
    },
  },
  beforeUnmount() {
    clearTimeout(this.closeTimer);
    window.removeEventListener("scroll", this.onWindowScroll, true);
    window.removeEventListener("resize", this.updatePos);
  },
  methods: {
    updatePos() {
      const trigger = this.$refs.trigger;
      const pop = this.$refs.pop;
      if (!trigger || !pop) return;
      this.coords = computePopCoords(trigger, pop, false);
    },
    onWindowScroll(e) {
      if (this.$refs.pop && this.$refs.pop.contains(e.target)) return;
      if (!this.pinned) { this.hovered = false; return; }
      this.updatePos();
    },
    onEnter() {
      clearTimeout(this.closeTimer);
      this.hovered = true;
      this.$nextTick(() => this.updatePos());
    },
    onLeave() {
      clearTimeout(this.closeTimer);
      this.closeTimer = setTimeout(() => { this.hovered = false; }, 140);
    },
    onPopEnter() { clearTimeout(this.closeTimer); },
    onPopLeave() { this.onLeave(); },
    onClick(e) {
      clearTimeout(this.closeTimer);
      this.$emit("toggle", e, this.idPrefix);
    },
  },
  template: `
    <span v-if="severity" class="diag-host" :class="{ 'touch-open': pinned }">
      <button ref="trigger" type="button" class="diag-cue"
              :class="['is-' + severity, { 'has-count': badgeCount > 0, 'is-open': visible }]"
              :aria-label="ariaLabel" :aria-expanded="visible ? 'true' : 'false'"
              :aria-describedby="visible ? idPrefix : null"
              @pointerenter="onEnter" @pointerleave="onLeave"
              @focus="onEnter" @blur="onLeave" @click="onClick">
        <svg v-if="severity==='error'" class="diag-cue-svg" viewBox="0 0 14 14" aria-hidden="true">
          <path d="M4.2 4.2l5.6 5.6M9.8 4.2l-5.6 5.6" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"></path>
        </svg>
        <svg v-else-if="severity==='warn'" class="diag-cue-svg" viewBox="0 0 14 14" aria-hidden="true">
          <rect x="6.15" y="3.1" width="1.7" height="4.8" rx=".85" fill="currentColor"></rect>
          <circle cx="7" cy="10.1" r="1.05" fill="currentColor"></circle>
        </svg>
        <span v-else-if="severity==='info'" class="diag-cue-spark" aria-hidden="true">✦</span>
        <span v-else class="diag-cue-q" aria-hidden="true">?</span>
        <span v-if="badgeCount > 0" class="diag-cue-n">{{ badgeCount }}</span>
      </button>
      <teleport to="body">
        <div v-if="visible" ref="pop" class="diag-pop" role="tooltip" :id="idPrefix"
             :style="{ left: coords.left + 'px', top: coords.top + 'px' }"
             @pointerenter="onPopEnter" @pointerleave="onPopLeave">
          <div v-for="(item, idx) in entries" :key="idx" class="diag-pop-entry" :class="'is-' + item.kind">
            <span class="diag-pop-ic" aria-hidden="true">
              <svg v-if="item.kind==='error'" viewBox="0 0 14 14"><path d="M4.2 4.2l5.6 5.6M9.8 4.2l-5.6 5.6" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"></path></svg>
              <svg v-else-if="item.kind==='warn'" viewBox="0 0 14 14"><rect x="6.15" y="3.1" width="1.7" height="4.8" rx=".85" fill="currentColor"></rect><circle cx="7" cy="10.1" r="1.05" fill="currentColor"></circle></svg>
              <span v-else-if="item.kind==='info'" class="diag-pop-spark">✦</span>
              <span v-else class="diag-pop-q">?</span>
            </span>
            <div class="diag-pop-content">
              <div class="diag-pop-head">
                <strong class="diag-pop-title">{{ item.title }}</strong>
                <span class="diag-pop-tag">{{ item.tag }}</span>
              </div>
              <div class="diag-pop-body">
                <template v-for="(seg, si) in item.tokens" :key="si">
                  <code v-if="seg.code" class="diag-tok-code">{{ seg.code }}</code>
                  <span v-else-if="seg.ref" class="diag-tok-ref">{{ seg.ref }}</span>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </div>
            </div>
          </div>
        </div>
      </teleport>
    </span>`,
});

// diag-summary: quiet error/warning counter pills for section headers and the sticky savebar.
// Hover or click reveals a detailed overview popover with click-to-jump navigation to each row.
app.component("diag-summary", {
  props: {
    errors: { type: Array, default: () => [] },
    warnings: { type: Array, default: () => [] },
    idPrefix: { type: String, required: true },
    openId: { type: String, default: "" },
    verbose: { type: Boolean, default: false },
    placement: { type: String, default: "down" }, // "down" | "up"
  },
  emits: ["toggle", "jump"],
  data() {
    return { hoveredKind: "", coords: { left: 0, top: 0 }, closeTimer: 0 };
  },
  computed: {
    pinnedKind() {
      if (this.openId === this.idPrefix + "-err") return "error";
      if (this.openId === this.idPrefix + "-warn") return "warn";
      return "";
    },
    activeKind() { return this.pinnedKind || this.hoveredKind; },
    activeItems() {
      const list = this.activeKind === "error" ? this.errors : (this.activeKind === "warn" ? this.warnings : []);
      return list.map((d) => ({
        kind: this.activeKind,
        title: d.title || (this.activeKind === "error" ? "Validation error" : "Warning"),
        sectionLabel: this.verbose ? d.sectionLabel : "",
        anchorId: d.anchorId || "",
        tokens: tokenizeDiagText(d.message),
      }));
    },
    visible() { return this.activeItems.length > 0; },
  },
  watch: {
    visible(on) {
      if (on) {
        this.$nextTick(() => this.updatePos());
        window.addEventListener("scroll", this.onWindowScroll, true);
        window.addEventListener("resize", this.updatePos);
      } else {
        window.removeEventListener("scroll", this.onWindowScroll, true);
        window.removeEventListener("resize", this.updatePos);
      }
    },
    activeKind() {
      if (this.visible) this.$nextTick(() => this.updatePos());
    },
    pinnedKind(k) {
      if (!k) this.hoveredKind = "";
    },
  },
  beforeUnmount() {
    clearTimeout(this.closeTimer);
    window.removeEventListener("scroll", this.onWindowScroll, true);
    window.removeEventListener("resize", this.updatePos);
  },
  methods: {
    updatePos() {
      const trigger = this.activeKind === "error" ? this.$refs.errBtn : this.$refs.warnBtn;
      const pop = this.$refs.pop;
      if (!trigger || !pop) return;
      this.coords = computePopCoords(trigger, pop, this.placement === "up");
    },
    onWindowScroll(e) {
      if (this.$refs.pop && this.$refs.pop.contains(e.target)) return;
      if (!this.pinnedKind) { this.hoveredKind = ""; return; }
      this.updatePos();
    },
    onEnter(kind) {
      clearTimeout(this.closeTimer);
      this.hoveredKind = kind;
      this.$nextTick(() => this.updatePos());
    },
    onLeave() {
      clearTimeout(this.closeTimer);
      this.closeTimer = setTimeout(() => { this.hoveredKind = ""; }, 140);
    },
    onPopEnter() { clearTimeout(this.closeTimer); },
    onPopLeave() { this.onLeave(); },
    onClick(e, kind) {
      clearTimeout(this.closeTimer);
      this.$emit("toggle", e, this.idPrefix + (kind === "error" ? "-err" : "-warn"));
    },
    onJump(anchorId) {
      if (!anchorId) return;
      this.hoveredKind = "";
      this.$emit("jump", anchorId);
    },
    label(n, kind) {
      if (!this.verbose) return String(n);
      const word = kind === "error" ? (n === 1 ? "error" : "errors") : (n === 1 ? "warning" : "warnings");
      return `${n} ${word}`;
    },
  },
  template: `
    <span v-if="errors.length || warnings.length" class="diag-summary diag-host" :class="{ 'touch-open': !!pinnedKind }">
      <button v-if="errors.length" ref="errBtn" type="button" class="diag-sum-btn is-error"
              :class="{ 'is-open': activeKind === 'error' }"
              :aria-label="errors.length + (errors.length===1 ? ' error' : ' errors')"
              :aria-expanded="activeKind === 'error' ? 'true' : 'false'"
              @pointerenter="onEnter('error')" @pointerleave="onLeave"
              @focus="onEnter('error')" @blur="onLeave" @click="onClick($event, 'error')">
        <svg class="diag-cue-svg" viewBox="0 0 14 14" aria-hidden="true">
          <path d="M4.2 4.2l5.6 5.6M9.8 4.2l-5.6 5.6" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"></path>
        </svg><span>{{ label(errors.length, 'error') }}</span>
      </button>
      <button v-if="warnings.length" ref="warnBtn" type="button" class="diag-sum-btn is-warn"
              :class="{ 'is-open': activeKind === 'warn' }"
              :aria-label="warnings.length + (warnings.length===1 ? ' warning' : ' warnings')"
              :aria-expanded="activeKind === 'warn' ? 'true' : 'false'"
              @pointerenter="onEnter('warn')" @pointerleave="onLeave"
              @focus="onEnter('warn')" @blur="onLeave" @click="onClick($event, 'warn')">
        <svg class="diag-cue-svg" viewBox="0 0 14 14" aria-hidden="true">
          <rect x="6.15" y="3.1" width="1.7" height="4.8" rx=".85" fill="currentColor"></rect>
          <circle cx="7" cy="10.1" r="1.05" fill="currentColor"></circle>
        </svg><span>{{ label(warnings.length, 'warn') }}</span>
      </button>
      <teleport to="body">
        <div v-if="visible" ref="pop" class="diag-pop diag-pop-list" role="tooltip"
             :style="{ left: coords.left + 'px', top: coords.top + 'px' }"
             @pointerenter="onPopEnter" @pointerleave="onPopLeave">
          <div v-for="(item, idx) in activeItems" :key="idx" class="diag-pop-entry"
               :class="['is-' + item.kind, { 'is-jumpable': !!item.anchorId }]"
               @click="item.anchorId && onJump(item.anchorId)">
            <span class="diag-pop-ic" aria-hidden="true">
              <svg v-if="item.kind==='error'" viewBox="0 0 14 14"><path d="M4.2 4.2l5.6 5.6M9.8 4.2l-5.6 5.6" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"></path></svg>
              <svg v-else viewBox="0 0 14 14"><rect x="6.15" y="3.1" width="1.7" height="4.8" rx=".85" fill="currentColor"></rect><circle cx="7" cy="10.1" r="1.05" fill="currentColor"></circle></svg>
            </span>
            <div class="diag-pop-content">
              <div class="diag-pop-head">
                <strong class="diag-pop-title">{{ item.title }}</strong>
                <span v-if="item.sectionLabel" class="diag-pop-tag">{{ item.sectionLabel }}</span>
                <span v-if="item.anchorId" class="diag-pop-jump" aria-hidden="true">↗</span>
              </div>
              <div class="diag-pop-body">
                <template v-for="(seg, si) in item.tokens" :key="si">
                  <code v-if="seg.code" class="diag-tok-code">{{ seg.code }}</code>
                  <span v-else-if="seg.ref" class="diag-tok-ref">{{ seg.ref }}</span>
                  <template v-else>{{ seg.text }}</template>
                </template>
              </div>
            </div>
          </div>
        </div>
      </teleport>
    </span>`,
});

// notice-banner: unified warning/error surface — distinct visual severity via surface
// warmth, left rail, and SVG icon (! vs ×) with no blunt WARN/ERROR prefixes.
app.component("notice-banner", {
  props: {
    severity: { type: String, default: "warning" }, // "warning" | "error"
    items: { type: Array, default: () => [] },
  },
  template: `
    <div v-if="items.length" class="notice" :class="severity === 'error' ? 'is-error' : 'is-warn'" :role="severity === 'error' ? 'alert' : 'status'">
      <svg v-if="severity === 'error'" class="notice-ic" viewBox="0 0 18 18" aria-hidden="true">
        <circle cx="9" cy="9" r="8" fill="currentColor" opacity=".18"></circle>
        <path d="M6.2 6.2l5.6 5.6M11.8 6.2l-5.6 5.6" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"></path>
      </svg>
      <svg v-else class="notice-ic" viewBox="0 0 18 18" aria-hidden="true">
        <circle cx="9" cy="9" r="8" fill="currentColor" opacity=".18"></circle>
        <rect x="8.15" y="4.7" width="1.7" height="5.3" rx=".85" fill="currentColor"></rect>
        <circle cx="9" cy="12.5" r="1.05" fill="currentColor"></circle>
      </svg>
      <div class="notice-list">
        <div v-for="(item, i) in items" :key="i" class="notice-item">
          <template v-if="typeof item === 'string'">
            <div class="notice-single">{{ item }}</div>
          </template>
          <template v-else>
            <div class="notice-body">
              <div class="notice-head">
                <template v-for="(p, pi) in item.title" :key="pi">
                  <span v-if="p.ref" class="notice-ref" :class="{ 'is-mono': p.mono }">{{ p.ref }}</span>
                  <template v-else>{{ p.text }}</template>
                </template>
              </div>
              <div v-if="item.detail?.length" class="notice-detail">
                <template v-for="(p, pi) in item.detail" :key="pi">
                  <span v-if="p.ref" class="notice-ref" :class="{ 'is-mono': p.mono }">{{ p.ref }}</span>
                  <template v-else>{{ p.text }}</template>
                </template>
              </div>
            </div>
            <span v-if="item.meta" class="notice-meta" :class="{ 'is-mono': item.metaMono }">{{ item.meta }}</span>
          </template>
        </div>
      </div>
    </div>`,
});

// policy-picker: a <select> choosing a routing target / group member. It renders ONLY
// the reference categories the schema allows for this context (`allowed`): actions
// (built-in policies), inbounds (every fleet inbound), and other groups — nothing about
// the taxonomy is hardcoded here. v-model is the encoded `pref` string
// (<kind> / inbound:<id> / group:<uid>).
app.component("policy-picker", {
  props: { modelValue: String, allowed: Array, actions: Array, inbounds: Array, groups: Array },
  emits: ["update:modelValue"],
  methods: { has(cat) { return (this.allowed || []).includes(cat); } },
  template: `
    <select class="form-select form-select-sm" :value="modelValue" @change="$emit('update:modelValue', $event.target.value)">
      <optgroup label="Actions" v-if="has('actions')">
        <option v-for="a in actions" :key="a.kind" :value="a.kind">{{ a.label }}</option>
      </optgroup>
      <optgroup label="Inbounds" v-if="has('inbounds')">
        <option v-for="f in inbounds" :key="f.id" :value="'inbound:'+f.id" :disabled="f.unavailable">{{ f.label }}{{ f.udp === false ? ' [no UDP]' : '' }}{{ f.unavailable ? ' — unavailable' : '' }}</option>
      </optgroup>
      <optgroup label="Groups" v-if="has('groups') && groups.length">
        <option v-for="(g,i) in groups" :key="g._uid" :value="'group:'+g._uid">{{ g.name || ('group '+(i+1)) }}</option>
      </optgroup>
    </select>`,
});

// cuid is the stable-key generator for sub-rule tree nodes (separate counter from the
// root's uid(); only needs to be unique among siblings for Vue's :key). newChild is the
// fresh leaf factory used by "add sub-rule" at any depth. A sub-rule has no target.
let _cuidc = 0;
const cuid = () => "c" + (++_cuidc);
function newChild() { return { _uid: cuid(), type: "DOMAIN-SUFFIX", value: "", providerUid: null, noResolve: false, children: [] }; }

// splitParenthesizedRules splits "(A),(B),..." into ["A","B",...], respecting nested parens.
function splitParenthesizedRules(inner, lineNo) {
  const parts = [];
  let i = 0;
  while (i < inner.length) {
    while (i < inner.length && (inner[i] === " " || inner[i] === "\t")) i++;
    if (inner[i] !== "(") throw new Error("Line " + lineNo + ": expected '(' around nested rule.");
    let depth = 0, start = i;
    while (i < inner.length) {
      if (inner[i] === "(") depth++;
      else if (inner[i] === ")") {
        depth--;
        if (depth === 0) { i++; break; }
      }
      i++;
    }
    if (depth !== 0) throw new Error("Line " + lineNo + ": unbalanced parentheses.");
    parts.push(inner.slice(start + 1, i - 1).trim());
    while (i < inner.length && (inner[i] === " " || inner[i] === "\t")) i++;
    if (i < inner.length) {
      if (inner[i] !== ",") throw new Error("Line " + lineNo + ": expected ',' between nested rules.");
      i++;
      while (i < inner.length && (inner[i] === " " || inner[i] === "\t")) i++;
      if (i >= inner.length) throw new Error("Line " + lineNo + ": unexpected trailing ','.");
    }
  }
  return parts;
}

// rule-node: one sub-rule inside a logical rule (AND/OR/NOT), rendered recursively. A leaf
// shows a type select + a value input (or a provider select for RULE-SET); a logical node
// shows its children (each another rule-node) with add/remove and any depth of nesting. A
// sub-rule can carry matcher options and has no target.
// The type list comes from the schema (MATCH excluded — it cannot be a
// sub-rule); nothing about the taxonomy is hardcoded.
app.component("rule-node", {
  name: "rule-node",
  props: { node: Object, schema: Object, providers: Array, authored: Boolean },
  emits: ["remove", "remove-child"],
  computed: {
    types() { return (this.schema?.rules?.types || []).filter((t) => !t.isMatch && !(this.authored && t.takesProvider)); },
  },
  methods: {
    info(t) { return (this.schema?.rules?.types || []).find((r) => r.type === t); },
    isLogical(t) { return !!this.info(t)?.isLogical; },
    isRuleSet(t) { return !!this.info(t)?.takesProvider; },
    addChild() { this.node.children.unshift(newChild()); },
  },
  template: `
    <div class="cond-node">
      <div class="cond-row">
        <span class="drag h-cond" title="Drag to reorder">⋮⋮</span>
        <select class="form-select form-select-sm" style="max-width:200px" v-model="node.type">
          <option v-for="t in types" :key="t.type" :value="t.type">{{ t.type }}</option>
        </select>
        <select v-if="isRuleSet(node.type)" class="form-select form-select-sm grow" v-model="node.providerUid">
          <option :value="null" disabled>— provider —</option>
          <option v-for="(p,pi) in providers" :key="p._uid" :value="p._uid">{{ p.name || ('provider '+(pi+1)) }}</option>
        </select>
        <input v-else-if="!isLogical(node.type)" class="form-control form-control-sm grow" v-model="node.value" placeholder="value">
        <span v-else class="grow text-dim small">nested rules</span>
        <label v-if="info(node.type)?.supportsNoResolve" class="form-check mb-0 nr">
          <input class="form-check-input" type="checkbox" v-model="node.noResolve"><span class="form-check-label small">no-resolve</span>
        </label>
        <button class="btn btn-sm btn-danger-soft act" @click="$emit('remove')" title="delete nested rule">✕</button>
      </div>
      <div v-if="isLogical(node.type)" class="cond-children" v-sortable="{handle:'.h-cond', item:'>.cond-node', list:node.children}">
        <rule-node v-for="(c,ci) in node.children" :key="c._uid" :node="c" :schema="schema" :providers="providers" :authored="authored" @remove="$emit('remove-child',node,c)" @remove-child="(parent,child) => $emit('remove-child',parent,child)"></rule-node>
        <button class="btn btn-sm btn-outline-secondary mt-1" @click="addChild()">Add nested rule</button>
      </div>
    </div>`,
});

// duration-input: a human-friendly TTL field over a seconds integer. Renders a number
// + a unit (sec/min/hour/day); v-model is always seconds. On load it decomposes the
// seconds into the largest exact unit; a _self guard skips the echo so typing in one
// unit isn't snapped to another.
app.component("duration-input", {
  props: { modelValue: { type: Number, default: 0 }, inputId: String },
  emits: ["update:modelValue"],
  data() { return { num: 0, unit: 1, _self: null }; },
  watch: { modelValue: { immediate: true, handler(v) { if (v !== this._self) this.sync(v || 0); } } },
  methods: {
    sync(secs) {
      let u = 1;
      for (const k of [86400, 3600, 60]) { if (secs !== 0 && secs % k === 0) { u = k; break; } }
      this.unit = u;
      this.num = secs / u;
    },
    emit() {
      const v = Math.max(0, Math.round(this.num || 0)) * this.unit;
      this._self = v;
      this.$emit("update:modelValue", v);
    },
  },
  template: `
    <div class="dur-input">
      <input class="form-control" type="number" min="0" :id="inputId" v-model.number="num" @input="emit">
      <select class="form-select" :aria-label="inputId + ' unit'" v-model.number="unit" @change="emit">
        <option :value="1">sec</option>
        <option :value="60">min</option>
        <option :value="3600">hour</option>
        <option :value="86400">day</option>
      </select>
    </div>`,
});

app.component("device-name-cell", {
  props: { hwid: String, name: String, busy: Boolean, save: Function },
  data() { return { editing: false, draft: "", error: "", pending: false }; },
  methods: {
    async edit() {
      this.draft = this.name || "";
      this.error = "";
      this.editing = true;
      await this.$nextTick();
      this.$refs.input?.focus();
    },
    async cancel() {
      this.editing = false;
      await this.$nextTick();
      this.$refs.editButton?.focus();
    },
    async submit(name) {
      if (this.busy || this.pending) return;
      if (!name.trim() && !this.name) return this.cancel();
      this.pending = true;
      try {
        const result = await this.save(this.hwid, name);
        if (result.ok) await this.cancel();
        else this.error = result.msg || "Could not update device name.";
      } finally { this.pending = false; }
    },
  },
  template: `
    <div class="device-cell">
      <form v-if="editing" @submit.prevent="submit(draft)" @keydown.esc.stop.prevent="cancel">
        <span class="client-hwid mono text-dim">{{ hwid }}</span>
        <input ref="input" v-model="draft" class="form-control form-control-sm" aria-label="Device name" :aria-invalid="!!error" :disabled="pending">
        <div class="client-actions">
          <button type="submit" class="btn btn-sm btn-primary" :disabled="busy || pending">Save</button>
          <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="pending" @click="cancel">Cancel</button>
          <button v-if="name" type="button" class="btn btn-sm btn-danger-soft device-remove" :disabled="busy || pending" @click="submit('')">Remove</button>
        </div>
        <span v-if="error" role="alert" class="device-error">{{ error }}</span>
      </form>
      <template v-else>
        <div v-if="name" class="device-title">
          <strong>{{ name }}</strong>
          <button ref="editButton" class="device-edit" type="button" aria-label="Edit device name" title="Edit device name" :disabled="busy" @click="edit">✎</button>
        </div>
        <span class="client-hwid mono" :class="{ 'text-dim': name }">{{ hwid }}</span>
        <button v-if="!name" ref="editButton" class="device-edit" type="button" :disabled="busy" @click="edit">Add name</button>
      </template>
    </div>`,
});

// Reusable modal: backdrop + card with a header/body/footer slot, fade+lift
// transition, click-outside / ✕ to close (the parent owns the `open` flag).
app.component("modal", {
  props: { open: Boolean, title: String, lg: Boolean, wide: Boolean },
  emits: ["close"],
  watch: {
    async open(open) {
      if (open) {
        this.opener = document.activeElement;
        await this.$nextTick();
        this.$refs.dialog?.focus();
      } else {
        this.opener?.focus();
      }
    },
  },
  methods: {
    cycleFocus(event) {
      const dialog = this.$refs.dialog;
      const controls = Array.from(dialog.querySelectorAll("button, input, select, textarea, a[href], [tabindex='0']"))
        .filter(el => !el.disabled && el.getClientRects().length);
      const first = controls[0], last = controls[controls.length - 1];
      if (event.shiftKey && (document.activeElement === first || document.activeElement === dialog)) {
        event.preventDefault();
        last?.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first?.focus();
      }
    },
  },
  template: `
    <transition name="modal">
      <div v-if="open" class="modal-backdrop-custom" @click.self="$emit('close')">
        <div class="modal-card" :class="{lg,wide}" ref="dialog" role="dialog" aria-modal="true" :aria-label="title" tabindex="-1"
             @keydown.tab="cycleFocus" @keydown.esc.stop.prevent="$emit('close')">
          <div class="modal-head">
            <h2>{{ title }}</h2>
            <button class="icon-btn" @click="$emit('close')" aria-label="Close">✕</button>
          </div>
          <div class="modal-body"><slot></slot></div>
          <div class="modal-foot"><slot name="footer"></slot></div>
        </div>
      </div>
    </transition>`,
});

// loadMonaco lazily boots the Monaco editor from the CDN via its AMD loader (already
// on the page) and resolves the global `monaco`. Memoised so every yaml-editor instance
// shares one load. Workers are shimmed through a data: URL that re-points Monaco's base
// at the CDN (the usual cross-origin self-hosting dance).
const MONACO_CDN = "https://cdn.jsdelivr.net/npm/monaco-editor@0.52.2/min";
let _monacoPromise = null;
function loadMonaco() {
  if (_monacoPromise) return _monacoPromise;
  _monacoPromise = new Promise((resolve, reject) => {
    window.MonacoEnvironment = {
      getWorkerUrl() {
        return "data:text/javascript;charset=utf-8," + encodeURIComponent(
          "self.MonacoEnvironment={baseUrl:'" + MONACO_CDN + "/'};" +
          "importScripts('" + MONACO_CDN + "/vs/base/worker/workerMain.js');",
        );
      },
    };
    window.require.config({ paths: { vs: MONACO_CDN + "/vs" } });
    window.require(["vs/editor/editor.main"], () => resolve(window.monaco), reject);
  });
  return _monacoPromise;
}

// defineSubgenTheme registers (once) a dark Monaco theme tuned to the subgen palette.
function defineSubgenTheme(monaco) {
  if (monaco.editor.__subgenTheme) return;
  monaco.editor.__subgenTheme = true;
  monaco.editor.defineTheme("subgen-dark", {
    base: "vs-dark", inherit: true,
    rules: [
      { token: "comment", foreground: "5b6473", fontStyle: "italic" },
      { token: "type", foreground: "7fcdf0" },     // mapping keys
      { token: "string", foreground: "9ece6a" },
      { token: "string.yaml", foreground: "9ece6a" },
      { token: "number", foreground: "f7b955" },
      { token: "keyword", foreground: "bb9af7" },   // true/false/null
      { token: "tag", foreground: "f7768e" },       // anchors / tags
      { token: "operators", foreground: "737f8d" },
    ],
    colors: {
      "editor.background": "#23252b",
      "editor.foreground": "#d9d9d9",
      "editorLineNumber.foreground": "#5a5c63",
      "editorLineNumber.activeForeground": "#d9d9d9",
      "editor.lineHighlightBackground": "#ffffff08",
      "editor.lineHighlightBorder": "#00000000",
      "editorCursor.foreground": "#3c89e8",
      "editor.selectionBackground": "#1668dc55",
      "editor.inactiveSelectionBackground": "#1668dc30",
      "editorIndentGuide.background1": "#34363d",
      "editorIndentGuide.activeBackground1": "#45474f",
      "editorBracketMatch.background": "#1668dc33",
      "editorBracketMatch.border": "#1668dc80",
      "scrollbarSlider.background": "#ffffff20",
      "scrollbarSlider.hoverBackground": "#ffffff30",
      "scrollbarSlider.activeBackground": "#ffffff40",
      "editorError.foreground": "#dc4446",
    },
  });
}

// yaml-editor: the base-YAML field, backed by Monaco. Built-in YAML colorisation,
// current-line highlight and 2-space indentation; live validation runs js-yaml on a
// debounce and feeds error markers (squiggle + hover) plus a status line. v-model is
// the text. Monaco loads from the CDN on mount and is disposed on unmount.
app.component("yaml-editor", {
  props: { modelValue: { type: String, default: "" } },
  emits: ["update:modelValue"],
  data() { return { err: null, ready: false, _t: 0 }; },
  async mounted() {
    const monaco = await loadMonaco();
    if (this._gone) return; // unmounted while the CDN was loading
    this._monaco = monaco;
    defineSubgenTheme(monaco);
    this._ed = monaco.editor.create(this.$refs.host, {
      value: this.modelValue || "",
      language: "yaml",
      theme: "subgen-dark",
      automaticLayout: true,
      minimap: { enabled: false },
      tabSize: 2, insertSpaces: true, detectIndentation: false,
      fontSize: 13, lineHeight: 20,
      fontFamily: "ui-monospace,SFMono-Regular,Consolas,'Liberation Mono',Menlo,monospace",
      renderLineHighlight: "all", scrollBeyondLastLine: false, smoothScrolling: true,
      lineNumbersMinChars: 3, glyphMargin: false, folding: true, wordWrap: "off",
      padding: { top: 8, bottom: 8 }, fixedOverflowWidgets: true,
      // alwaysConsumeMouseWheel:false lets a wheel/touch-scroll at the editor's
      // scroll boundary bubble to the page, so Monaco doesn't trap page scroll on mobile.
      scrollbar: { verticalScrollbarSize: 12, horizontalScrollbarSize: 12, useShadows: false, alwaysConsumeMouseWheel: false },
    });
    this.ready = true;
    this._ed.onDidChangeModelContent(() => {
      const v = this._ed.getValue();
      this.$emit("update:modelValue", v);
      this.schedule(v);
    });
    this.validate(this.modelValue || "");
  },
  beforeUnmount() {
    this._gone = true;
    clearTimeout(this._t);
    if (this._ed) this._ed.dispose();
  },
  watch: {
    // keep Monaco in sync when the model is replaced from outside (e.g. config reload),
    // without clobbering the caret during normal typing (guarded by value equality).
    modelValue(v) { if (this._ed && v !== this._ed.getValue()) this._ed.setValue(v || ""); },
  },
  methods: {
    schedule(v) { clearTimeout(this._t); this._t = setTimeout(() => this.validate(v), 250); },
    validate(v) {
      const monaco = this._monaco, model = this._ed && this._ed.getModel();
      if (!monaco || !model) return;
      const txt = v || "";
      if (!txt.trim()) { this.err = null; monaco.editor.setModelMarkers(model, "yaml", []); return; }
      try {
        jsyaml.load(txt);
        this.err = null;
        monaco.editor.setModelMarkers(model, "yaml", []);
      } catch (ex) {
        const m = ex.mark || {};
        const line = (m.line || 0) + 1, col = (m.column || 0) + 1;
        this.err = { line, col, msg: ex.reason || ex.message };
        monaco.editor.setModelMarkers(model, "yaml", [{
          severity: monaco.MarkerSeverity.Error,
          message: ex.reason || ex.message,
          startLineNumber: line, startColumn: col, endLineNumber: line, endColumn: col + 1,
        }]);
      }
    },
    gotoErr() {
      if (!this.err || !this._ed) return;
      this._ed.revealLineInCenter(this.err.line);
      this._ed.setPosition({ lineNumber: this.err.line, column: this.err.col });
      this._ed.focus();
    },
  },
  template: `
    <div class="ye">
      <div class="ye-mon" ref="host"><span v-if="!ready" class="ye-loading">loading editor…</span></div>
      <div class="ye-status" :class="err ? 'is-err' : ''" @click="gotoErr">
        <template v-if="err"><span class="ye-dot"></span>line {{ err.line }}:{{ err.col }} — {{ err.msg }}</template>
      </div>
    </div>`,
});

app.mount("#app");
