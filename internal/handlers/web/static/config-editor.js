// Structured blocks use the native text clipboard. IDs of inbounds are local to
// this Subgen instance. Group and provider IDs are remapped on every paste.
const profileFields = { profileTitle: "Profile title prefix", filename: "Filename prefix", profileUpdateInterval: "Update interval", proxiesInterval: "Nodes refresh" };
const blockSections = ["aliases", "profile", "groups", "rules", "providers"];
const blockFormat = "subgen/mihomo-blocks/1";
const blockLabel = n => n + (n === 1 ? " block" : " blocks");
const blockKey = (kind, id) => kind + ":" + id;
const draftState = cfg => JSON.stringify({
  hideGlobal: !!cfg.hideGlobal, blockUnsupportedUDP: !!cfg.blockUnsupportedUDP, groups: cfg.groups, providers: cfg.providers, rules: cfg.rules, inboundAliases: cfg.inboundAliases,
  profileTitle: cfg.profileTitle, filename: cfg.filename, profileUpdateInterval: cfg.profileUpdateInterval, proxiesInterval: cfg.proxiesInterval,
}, (k, v) => k === "_checking" ? undefined : v);

// Resolve explicit copies separately from implicit rule/group dependencies.
// Named dependencies reuse the destination definition. Explicit copies stay
// independently editable even when a destination already has the same name.
function transferRows(source, selected, dest, editor) {
  const groups = [], providers = [], groupMap = new Map(), providerMap = new Map(), visiting = new Set();
  const named = (rows, uid, kind) => {
    const row = rows.find(row => row._uid === uid);
    if (!row?.name?.trim()) throw Error("Choose a named " + kind + " before copying.");
    if (rows.some(other => other !== row && other.name === row.name)) throw Error("Ambiguous " + kind + " name: " + row.name);
    return row;
  };
  const freeName = (name, occupied) => {
    let candidate = name;
    for (let n = 1; occupied.has(candidate); n++) candidate = name + (n === 1 ? " (copy)" : " (copy " + n + ")");
    occupied.add(candidate);
    return candidate;
  };
  const groupNames = new Set(dest.groups.map(g => g.name)), providerNames = new Set(dest.providers.map(p => p.name));
  const resolveGroup = uid => {
    if (visiting.has(uid)) throw Error("The selected groups refer back to each other.");
    if (groupMap.has(uid)) return groupMap.get(uid);
    const g = named(source.groups, uid, "group");
    const existing = !selected.groups.includes(uid) && dest.groups.find(other => other.name === g.name);
    if (existing) return existing._uid;
    visiting.add(uid);
    const copy = { _uid: editor.uid(), name: freeName(g.name, groupNames), type: g.type, url: g.url,
      interval: g.interval, tolerance: g.tolerance, lazy: g.lazy, hidden: !!g.hidden, members: [] };
    groups.push(copy);
    groupMap.set(uid, copy._uid);
    copy.members = g.members.map(m => ({ _uid: editor.uid(), pref: target(m.pref), alias: m.alias, isDefault: !!m.isDefault }));
    visiting.delete(uid);
    return copy._uid;
  };
  const target = pref => {
    if (pref.startsWith("group:")) return "group:" + resolveGroup(Number(pref.slice(6)));
    if (pref.startsWith("inbound:") && !editor.inboundOptions.some(o => o.id === Number(pref.slice(8)))) {
      throw Error("An inbound referenced by the block no longer exists.");
    }
    return pref;
  };
  const copyMatcher = (row) => {
    const info = editor.ruleInfo(row.type);
    if (!info || info.isMatch || info.takesProvider) throw Error("Unsupported matcher type in clipboard.");
    return { _uid: editor.uid(), type: row.type, value: row.value || "", noResolve: !!row.noResolve,
      children: editor.isLogical(row.type) ? (row.children || []).map(c => copyMatcher(c)) : [] };
  };
  const resolveProvider = uid => {
    if (providerMap.has(uid)) return providerMap.get(uid);
    const p = named(source.providers, uid, "provider");
    const existing = !selected.providers.includes(uid) && dest.providers.find(other => other.name === p.name);
    if (existing) return existing._uid;
    const copy = { _uid: editor.uid(), name: freeName(p.name, providerNames), source: p.source || "external",
      behavior: p.behavior, format: p.format, url: p.url, interval: p.interval, mirror: p.mirror,
      mirrorInterval: p.mirrorInterval, matchers: (p.matchers || []).map(m => copyMatcher(m)) };
    providerMap.set(uid, copy._uid);
    providers.push(copy);
    return copy._uid;
  };
  const copyRule = (row, top) => {
    if (!editor.ruleInfo(row.type)) throw Error("Unknown rule type in clipboard.");
    return { _uid: editor.uid(), type: row.type, value: row.value, noResolve: !!row.noResolve,
      pref: top ? target(row.pref) : undefined,
      providerUid: editor.isRuleSet(row.type) ? resolveProvider(row.providerUid) : null,
      children: editor.isLogical(row.type) ? row.children.map(r => copyRule(r, false)) : [] };
  };
  const explicitGroups = selected.groups.map(resolveGroup), explicitProviders = selected.providers.map(resolveProvider);
  const rules = source.rules.filter(r => selected.rules.includes(r._uid)).map(r => copyRule(r, true));
  if (rules.filter(r => editor.isMatch(r.type)).length > 1) throw Error("Select at most one MATCH rule.");
  return { groups, providers, rules, selected: { groups: explicitGroups, providers: explicitProviders, rules: rules.map(r => r._uid) } };
}

const sectionSelect = {
  props: { label: String, active: Boolean },
  emits: ["toggle"],
  template: `
    <button type="button" class="btn btn-sm btn-outline-secondary section-select" :aria-pressed="active" :aria-label="'Select ' + label"
            :title="(active ? 'Stop selecting ' : 'Select ') + label" @click="$emit('toggle')">Select</button>`,
};

const configEditor = {
  components: { SectionSelect: sectionSelect },
  data() {
    return { aliasesExpanded: false, activeSections: new Set(), picked: [], anchor: null, blockClipboard: null, clipboardHistory: [],
      draftHistory: [], draftHead: "", draftBaseline: "", draftScope: null, drafts: new Map(),
      editSequence: 0, clipboardRevision: 0, supersededClips: new Map(), pastePrompt: null, pendingBlockDelete: false };
  },
  computed: {
    pasteCount() {
      const clip = this.blockClipboard;
      if (!clip) return 0;
      const rowCount = Object.entries(clip.selected).reduce((n, [kind, ids]) => n + (this.acceptsSection(kind) ? ids.length : 0), 0);
      const available = new Set(this.editableAliasRows.map(row => row.id));
      return rowCount + (this.acceptsSection("aliases") ? clip.aliases.filter(([id]) => available.has(id)).length : 0) +
        (this.acceptsSection("profile") ? Object.keys(clip.profile).length : 0);
    },
    structuredDraft() { return this.scopeReady ? draftState(this.cfg) : ""; },
    canUndoBlocks() { return !!(this.draftHistory.length || this.clipboardHistory.length); },
  },
  watch: {
    tab(value) { if (value === "config") this.refreshClipboard(); },
    structuredDraft(value) { if (value) this.trackDraft(value); },
  },
  methods: {
    trackDraft(next = draftState(this.cfg)) {
      if (this.draftHead && this.draftHead !== next) {
        this.draftHistory.push({ seq: ++this.editSequence, before: this.draftHead });
        if (this.draftHistory.length > 60) this.draftHistory.shift();
      }
      this.draftHead = next;
    },
    stashDraft() {
      if (!this.scopeReady || this.draftScope === null) return;
      this.trackDraft();
      if (JSON.stringify(this.cfg) !== this.draftBaseline) {
        this.drafts.set(this.draftScope, { cfg: JSON.stringify(this.cfg), baseline: this.draftBaseline, history: this.draftHistory.slice() });
      } else this.drafts.delete(this.draftScope);
    },
    restoreDraft(scope) {
      this.draftScope = scope;
      const stored = this.drafts.get(scope);
      this.draftBaseline = stored?.baseline || JSON.stringify(this.cfg);
      if (stored) this.cfg = JSON.parse(stored.cfg);
      this.draftHistory = stored?.history || [];
      this.draftHead = draftState(this.cfg);
      this.endSelection();
      this.aliasesExpanded = false;
    },
    endSelection() { this.activeSections.clear(); this.picked = []; this.anchor = null; },
    sectionIds(kind) {
      if (kind === "aliases") return this.editableAliasRows.map(row => row.id);
      if (kind === "profile") return Object.keys(profileFields);
      return this.cfg[kind].map(row => row._uid);
    },
    toggleAliases() {
      this.aliasesExpanded = !this.aliasesExpanded;
      if (!this.aliasesExpanded && this.activeSections.has("aliases")) this.toggleSection("aliases");
    },
    toggleSection(kind) {
      if (this.activeSections.has(kind)) {
        this.activeSections.delete(kind);
        this.picked = this.picked.filter(key => !key.startsWith(kind + ":"));
        if (this.anchor?.kind === kind) this.anchor = null;
      } else {
        this.activeSections.add(kind);
      }
    },
    selectAllBlocks() {
      if (!this.activeSections.size) {
        this.activeSections = new Set(blockSections);
        this.aliasesExpanded = true;
      }
      this.picked = [...this.activeSections].flatMap(kind => this.sectionIds(kind).map(id => blockKey(kind, id)));
      this.anchor = null;
    },
    acceptsSection(kind) {
      return !this.activeSections.size || this.activeSections.has(kind);
    },
    selectBlock(kind, id, event) {
      const rows = this.sectionIds(kind);
      const index = rows.indexOf(id);
      const anchor = this.anchor?.kind === kind ? rows.indexOf(this.anchor.id) : -1;
      const start = event.shiftKey && anchor >= 0 ? anchor : index;
      const picked = new Set(this.picked);
      for (const row of rows.slice(Math.min(start,index), Math.max(start,index)+1)) {
        const key = blockKey(kind, row);
        if (event.target.checked) picked.add(key); else picked.delete(key);
      }
      this.picked = [...picked]; this.anchor = { kind, id };
    },
    getPicked(kind) { return this.sectionIds(kind).filter(id => this.picked.includes(blockKey(kind,id))); },
    makeClipboard() {
      const selected = Object.fromEntries(["rules","groups","providers"].map(kind => [kind,this.getPicked(kind)]));
      const rows = transferRows(this.cfg, selected, { groups: [], providers: [] }, this);
      const aliases = this.getPicked("aliases").map(id => [id, this.cfg.inboundAliases[id] || ""]);
      const profile = Object.fromEntries(this.getPicked("profile").map(key => [key,this.cfg[key]]));
      return { format: blockFormat, origin: location.origin, source: this.cfgScope.name || "All",
        stamp: Date.now() + "-" + this.uid(), count: this.picked.length, ...rows, aliases, profile };
    },
    copySelectedBlocks() {
      const previous = this.blockClipboard?.stamp;
      // Use the browser's copy event even on HTTP origins without the async Clipboard API.
      try { document.execCommand("copy"); } catch { /* use the editor clipboard below */ }
      if (previous === this.blockClipboard?.stamp) this.copyBlocks();
    },
    copyBlocks(event) {
      if (!this.picked.length) return;
      try {
        const clip = this.makeClipboard();
        const text = JSON.stringify(clip);
        if (event?.clipboardData) { event.clipboardData.setData("text/plain", text); event.preventDefault(); }
        else navigator.clipboard?.writeText(text).catch(() => {});
        this.clipboardHistory.push({ seq: ++this.editSequence, before: this.blockClipboard, after: clip.stamp });
        if (this.clipboardHistory.length > 60) this.clipboardHistory.shift();
        this.clipboardRevision++;
        this.blockClipboard = clip;
        this.toast(true, "Copied " + blockLabel(clip.count) + ".");
      } catch (error) { this.toast(false, error.message); }
    },
    answerPaste(confirmed) {
      this.pastePrompt?.resolve(confirmed);
      this.pastePrompt = null;
    },
    async pasteBlocks(clip) {
      if (!clip || !this.scopeReady || this.pastePrompt || this.deletePrompt) return;
      const request = this.scopeRequest;
      try {
        if (clip.format !== blockFormat || clip.origin !== location.origin) throw Error("Copy blocks from this Subgen instance.");
        const selected = Object.fromEntries(["rules", "groups", "providers"].map(kind =>
          [kind, this.acceptsSection(kind) ? clip.selected[kind] : []]));
        const rows = transferRows(clip, selected, this.cfg, this);
        const catchAll = rows.rules.find(r => this.isMatch(r.type)), existing = this.cfg.rules.find(r => this.isMatch(r.type));
        if (catchAll && existing && catchAll.pref !== existing.pref) throw Error("This config already has a different MATCH target.");
        const available = new Set(this.editableAliasRows.map(row => row.id));
        const sourceAliases = this.acceptsSection("aliases") ? clip.aliases : [];
        const aliases = sourceAliases.filter(([id, name]) => available.has(id) && typeof name === "string");
        const profile = Object.fromEntries(Object.entries(this.acceptsSection("profile") ? clip.profile : {}).filter(([key, value]) => Object.hasOwn(profileFields, key) &&
          ((key === "profileUpdateInterval" || key === "proxiesInterval") ? Number.isInteger(value) : typeof value === "string")));
        const dependencies = [];
        for (const [kind, label] of [["groups", "proxy-groups"], ["providers", "rule-providers"]]) {
          const names = rows[kind].filter(row => !rows.selected[kind].includes(row._uid)).map(row => row.name);
          if (names.length) dependencies.push({ label, names });
        }
        if (dependencies.length) {
          const confirmed = await new Promise(resolve => { this.pastePrompt = { dependencies, resolve }; });
          if (!confirmed || request !== this.scopeRequest || this.tab !== "config" || !this.scopeReady) return;
        }
        this.trackDraft();
        this.cfg.groups.unshift(...rows.groups); this.cfg.providers.unshift(...rows.providers);
        this.cfg.rules.unshift(...rows.rules.filter(r => !this.isMatch(r.type)));
        if (catchAll && !existing) this.cfg.rules.push(catchAll);
        for (const [id,name] of aliases) this.cfg.inboundAliases[id] = name;
        Object.assign(this.cfg, profile);
        const changed = this.draftHead !== draftState(this.cfg);
        this.trackDraft();
        const skipped = sourceAliases.length - aliases.length;
        this.toast(true, (changed ? "Blocks pasted." : "No changes.") + (skipped ? " Skipped unavailable aliases: " + skipped + "." : ""));
      } catch (error) { this.toast(false, error.message); }
    },
    async pasteSystemBlocks() {
      const request = this.scopeRequest;
      try {
        const text = await navigator.clipboard.readText();
        if (request === this.scopeRequest && this.tab === "config" && !this.deletePrompt && !this.pasteText(text)) {
          this.toast(false, "The clipboard does not contain Subgen blocks.");
        }
      } catch {
        if (request !== this.scopeRequest || this.tab !== "config" || this.deletePrompt) return;
        if (this.blockClipboard) this.pasteBlocks(this.blockClipboard);
        else this.toast(false, "Use your device’s Paste command or copy blocks in this tab first.");
      }
    },
    observeClipboard(clip) {
      this.clipboardRevision++;
      if (this.clipboardHistory.at(-1)?.after !== clip?.stamp) this.clipboardHistory = [];
      this.blockClipboard = clip;
    },
    observeClipboardText(text) {
      let clip;
      try { clip = JSON.parse(text); } catch { /* Plain text has no block actions. */ }
      if (clip?.format !== blockFormat || clip.origin !== location.origin || typeof clip.stamp !== "string" ||
          !["groups", "providers", "rules"].every(kind => Array.isArray(clip[kind]) && Array.isArray(clip.selected?.[kind])) ||
          !clip.profile || typeof clip.profile !== "object" || Array.isArray(clip.profile) ||
          !Array.isArray(clip.aliases) || !clip.aliases.every(a => Array.isArray(a) && Number.isInteger(a[0]) && typeof a[1] === "string")) {
        this.observeClipboard(null);
        return;
      }
      while (clip && this.supersededClips.has(clip.stamp)) clip = this.supersededClips.get(clip.stamp);
      this.observeClipboard(clip);
    },
    async refreshClipboard(event) {
      if (this.tab !== "config" || !document.hasFocus()) return;
      const revision = ++this.clipboardRevision;
      // Do not prompt for clipboard access just to decide whether to show a button.
      try {
        const access = await navigator.permissions.query({ name: "clipboard-read" });
        if (access.state === "granted") {
          const text = await navigator.clipboard.readText();
          if (revision === this.clipboardRevision) this.observeClipboardText(text);
          return;
        }
      } catch { /* Some browsers expose clipboard data only on native paste. */ }
      if (event?.type === "focus" && revision === this.clipboardRevision) this.observeClipboard(null);
    },
    pasteText(text) {
      this.observeClipboardText(text);
      if (!this.blockClipboard) return false;
      this.pasteBlocks(this.blockClipboard);
      return true;
    },
    undoBlocks() {
      this.trackDraft();
      const last = this.clipboardHistory.at(-1), edit = this.draftHistory.at(-1);
      if (last && (!edit || last.seq > edit.seq)) {
        this.clipboardHistory.pop();
        this.supersededClips.set(last.after, last.before);
        this.clipboardRevision++;
        this.blockClipboard = last.before;
        this.restoreSystemClipboard(last);
        this.toast(true, "Copy undone.");
      } else if (edit) {
        this.draftHistory.pop();
        this.draftHead = edit.before;
        Object.assign(this.cfg, JSON.parse(edit.before));
        this.picked = this.picked.filter(key => {
          const [kind, id] = key.split(":");
          return this.sectionIds(kind).some(row => String(row) === id);
        });
        this.toast(true, "Edit undone.");
      }
    },
    async restoreSystemClipboard(last) {
      // Only replace the system copy if we still own it and the browser has
      // already granted read access. Undo always restores the editor clipboard.
      try {
        const access = await navigator.permissions.query({ name: "clipboard-read" });
        if (access.state !== "granted" || !document.hasFocus()) return;
        const text = await navigator.clipboard.readText();
        const current = JSON.parse(text);
        if (current?.format === blockFormat && current.origin === location.origin && current.stamp === last.after &&
            this.blockClipboard?.stamp === last.before?.stamp) {
          await navigator.clipboard.writeText(last.before ? JSON.stringify(last.before) : "");
        }
      } catch { /* Native clipboard access varies by browser. */ }
    },
    async confirmBlockRemoval(label, remove) {
      if (this.deletePrompt) return;
      const request = this.scopeRequest;
      this.pendingBlockDelete = true;
      const yes = await this.confirmDelete("Delete " + label + "?", this.cfgScope.name || "All", "This changes the draft. Save the config to apply it.");
      this.pendingBlockDelete = false;
      if (!yes || request !== this.scopeRequest || !this.scopeReady) return;
      this.trackDraft();
      remove();
      this.trackDraft();
      this.anchor = null;
      await this.$nextTick();
      this.$refs.blockToolbar?.focus({ preventScroll: true });
    },
    deleteBlocks(keys = this.picked) {
      if (!keys.length) return;
      const marked = new Set(keys);
      this.confirmBlockRemoval(blockLabel(marked.size), () => {
        for (const kind of ["rules","groups","providers"]) this.cfg[kind] = this.cfg[kind].filter(r => !marked.has(blockKey(kind,r._uid)));
        for (const id of this.sectionIds("aliases")) if (marked.has(blockKey("aliases",id))) delete this.cfg.inboundAliases[id];
        for (const key of Object.keys(profileFields)) if (marked.has(blockKey("profile",key))) this.cfg[key] = key === "profileUpdateInterval" ? 1 : (key === "proxiesInterval" ? 3600 : "");
        this.picked = this.picked.filter(key => !marked.has(key));
      });
    },
    editorKeysAllowed(event) {
      return this.tab === "config" && this.scopeReady && !this.busy && !this.pastePrompt && !this.deletePrompt && !this.provForm.open && !this.customPick.open &&
        !event.isComposing && !event.target.closest?.('textarea,input:not([type="checkbox"]),[contenteditable="true"],.monaco-editor,[role="dialog"]');
    },
    handleBlockCopy(event) {
      if (this.editorKeysAllowed(event) && this.picked.length && !window.getSelection()?.toString()) this.copyBlocks(event);
      else this.observeClipboard(null);
    },
    handleCut() { this.observeClipboard(null); },
    handleBlockPaste(event) {
      const text = event.clipboardData?.getData("text/plain");
      if (this.editorKeysAllowed(event)) {
        if (this.pasteText(text)) event.preventDefault();
      } else this.observeClipboardText(text);
    },
    clearSelectionOnBackground(event) {
      if (!this.activeSections.size || this.tab !== "config" || this.pastePrompt || this.deletePrompt || event.button !== 0) return;
      const controls = 'button, a, label, input, select, textarea, [contenteditable="true"], [role="dialog"], .modal-backdrop-custom, .card, .block-toolbar, .toast-wrap';
      if (event.composedPath().some(el => el.matches?.(controls)) || window.getSelection()?.toString()) return;
      this.endSelection();
    },
    blockShortcut(event) {
      if ((this.pastePrompt || (this.pendingBlockDelete && this.deletePrompt)) && ["Enter","Escape"].includes(event.key)) {
        event.preventDefault(); event.stopImmediatePropagation();
        if (!event.repeat && !event.isComposing) {
          if (this.pastePrompt) this.answerPaste(event.key === "Enter");
          else this.answerDelete(event.key === "Enter");
        }
        return;
      }
      if (event.key === "Escape" && this.activeSections.size && this.tab === "config" && !event.isComposing &&
          !this.provForm.open && !this.customPick.open && !this.deletePrompt && !event.target.closest?.('[role="dialog"],.monaco-editor')) {
        if (!event.repeat) this.endSelection();
        event.preventDefault();
        event.stopImmediatePropagation();
        return;
      }
      if (!this.editorKeysAllowed(event) || event.altKey || event.shiftKey) return;
      const mod = event.ctrlKey || event.metaKey;
      if (mod && (event.key.toLowerCase() === "a" || event.code === "KeyA")) {
        event.preventDefault();
        window.getSelection()?.removeAllRanges();
        this.selectAllBlocks();
        return;
      }
      if (event.repeat) return;
      if (!mod && ["Delete","Backspace"].includes(event.key) && this.picked.length) {
        event.preventDefault(); this.deleteBlocks(); return;
      }
      if (!mod) return;
      const key = /^[cvz]$/i.test(event.key) ? event.key.toLowerCase() : ({KeyZ:"z",KeyC:"c",KeyV:"v"})[event.code];
      if (key === "z" && this.canUndoBlocks) { event.preventDefault(); this.undoBlocks(); }
      // The platform shortcut fires native copy/paste events, including browser menu
      // actions. Accept the other modifier as well when the OS won't dispatch them.
      const nativeModifier = /Mac|iPhone|iPad/i.test(navigator.platform) ? event.metaKey : event.ctrlKey;
      if (nativeModifier || window.getSelection()?.toString()) return;
      if (key === "c" && this.picked.length) { event.preventDefault(); this.copyBlocks(); }
      if (key === "v") { event.preventDefault(); this.pasteSystemBlocks(); }
    },
  },
  mounted() {
    const navbar = this.$refs.navbar;
    this.navbarObserver = new ResizeObserver(() => {
      navbar.parentElement.style.setProperty("--navbar-height", navbar.offsetHeight + "px");
    });
    this.navbarObserver.observe(navbar);
    this.refreshClipboard();
    window.addEventListener("focus", this.refreshClipboard);
    navigator.clipboard?.addEventListener("clipboardchange", this.refreshClipboard);
    window.addEventListener("cut", this.handleCut);
    window.addEventListener("keydown", this.blockShortcut, true);
    window.addEventListener("click", this.clearSelectionOnBackground);
    window.addEventListener("copy", this.handleBlockCopy);
    window.addEventListener("paste", this.handleBlockPaste);
  },
  beforeUnmount() {
    this.navbarObserver.disconnect();
    window.removeEventListener("focus", this.refreshClipboard);
    navigator.clipboard?.removeEventListener("clipboardchange", this.refreshClipboard);
    window.removeEventListener("cut", this.handleCut);
    window.removeEventListener("keydown", this.blockShortcut, true);
    window.removeEventListener("click", this.clearSelectionOnBackground);
    window.removeEventListener("copy", this.handleBlockCopy);
    window.removeEventListener("paste", this.handleBlockPaste);
  },
};
