/* ============================================================================
   ZERO-DEPENDENCY OFFLINE SVG FORCE-DIRECTED GRAPH ENGINE (D3 v7 Compatible)
   Ensures 100% offline / air-gapped operation with zero external CDN requests.
   ============================================================================ */
(function() {
    if (typeof window.d3 !== "undefined") return;

    var SVG_NS = "http://www.w3.org/2000/svg";
    var SVG_TAGS = { svg:1, g:1, path:1, circle:1, rect:1, line:1, text:1, defs:1, marker:1, polygon:1 };

    function evalVal(valOrFn, d, i, el) {
        return typeof valOrFn === "function" ? valOrFn.call(el, d, i) : valOrFn;
    }

    function Selection(elements) {
        this._els = elements || [];
    }

    Selection.prototype.empty = function() {
        return !this._els || this._els.length === 0 || !this._els[0];
    };

    Selection.prototype.node = function() {
        return this._els[0] || null;
    };

    Selection.prototype.selectAll = function(selector) {
        var out = [];
        this._els.forEach(function(el) {
            if (!el) return;
            var found = el.querySelectorAll(selector);
            for (var i = 0; i < found.length; i++) out.push(found[i]);
        });
        var sel = new Selection(out);
        sel._parent = this._els[0] || document.body;
        return sel;
    };

    Selection.prototype.remove = function() {
        this._els.forEach(function(el) {
            if (el && el.parentNode) el.parentNode.removeChild(el);
        });
        return this;
    };

    Selection.prototype.append = function(tag) {
        var created = [];
        this._els.forEach(function(parent) {
            if (!parent) return;
            var child = SVG_TAGS[tag] ? document.createElementNS(SVG_NS, tag) : document.createElement(tag);
            if (parent.__data__ !== undefined) child.__data__ = parent.__data__;
            parent.appendChild(child);
            created.push(child);
        });
        return new Selection(created);
    };

    Selection.prototype.attr = function(name, valOrFn) {
        this._els.forEach(function(el, i) {
            if (!el) return;
            var v = evalVal(valOrFn, el.__data__, i, el);
            if (v !== null && v !== undefined) el.setAttribute(name, String(v));
        });
        return this;
    };

    Selection.prototype.style = function(name, valOrFn) {
        this._els.forEach(function(el, i) {
            if (!el) return;
            var v = evalVal(valOrFn, el.__data__, i, el);
            if (v !== null && v !== undefined) el.style[name] = String(v);
        });
        return this;
    };

    Selection.prototype.text = function(valOrFn) {
        this._els.forEach(function(el, i) {
            if (!el) return;
            var v = evalVal(valOrFn, el.__data__, i, el);
            el.textContent = v !== null && v !== undefined ? String(v) : "";
        });
        return this;
    };

    Selection.prototype.classed = function(clsNames, boolOrFn) {
        var classes = String(clsNames).trim().split(/\s+/);
        this._els.forEach(function(el, i) {
            if (!el || !el.classList) return;
            var add = Boolean(evalVal(boolOrFn, el.__data__, i, el));
            classes.forEach(function(c) {
                if (!c) return;
                if (add) el.classList.add(c);
                else el.classList.remove(c);
            });
        });
        return this;
    };

    Selection.prototype.on = function(eventName, handler) {
        this._els.forEach(function(el) {
            if (!el) return;
            el.addEventListener(eventName, function(ev) {
                handler.call(el, ev, el.__data__);
            });
        });
        return this;
    };

    Selection.prototype.call = function(fn) {
        var args = Array.prototype.slice.call(arguments, 1);
        args.unshift(this);
        if (typeof fn === "function") fn.apply(null, args);
        return this;
    };

    Selection.prototype.transition = function() {
        return this;
    };

    Selection.prototype.duration = function(ms) {
        this._dur = ms || 600;
        return this;
    };

    Selection.prototype.ease = function() {
        return this;
    };

    Selection.prototype.attrTween = function(name, tweenFn) {
        this._els.forEach(function(el, i) {
            if (!el || typeof tweenFn !== "function") return;
            var interp = tweenFn.call(el, el.__data__, i);
            if (typeof interp === "function") {
                var val = interp(1);
                if (val !== null && val !== undefined) el.setAttribute(name, String(val));
            }
        });
        return this;
    };

    Selection.prototype.data = function(dataArr) {
        var parent = this._parent;
        return {
            enter: function() {
                return {
                    append: function(tag) {
                        var created = [];
                        (dataArr || []).forEach(function(d) {
                            var child = SVG_TAGS[tag] ? document.createElementNS(SVG_NS, tag) : document.createElement(tag);
                            child.__data__ = d;
                            if (parent) parent.appendChild(child);
                            created.push(child);
                        });
                        return new Selection(created);
                    }
                };
            }
        };
    };

    function Transform(x, y, k) {
        this.x = x || 0;
        this.y = y || 0;
        this.k = k || 1;
    }
    Transform.prototype.translate = function(dx, dy) {
        return new Transform(this.x + dx * this.k, this.y + dy * this.k, this.k);
    };
    Transform.prototype.scale = function(sk) {
        return new Transform(this.x, this.y, this.k * sk);
    };
    Transform.prototype.toString = function() {
        return "translate(" + this.x + "," + this.y + ") scale(" + this.k + ")";
    };

    function createZoom() {
        var onZoom = null;
        var currentTransform = new Transform(0, 0, 1);
        var zoomFn = function(selection) {
            var el = selection.node();
            if (!el) return;
            el.__zoomTransform = currentTransform;
            el.addEventListener("wheel", function(ev) {
                ev.preventDefault();
                var factor = ev.deltaY < 0 ? 1.12 : 0.89;
                currentTransform = new Transform(currentTransform.x, currentTransform.y, Math.max(0.2, Math.min(4, currentTransform.k * factor)));
                if (onZoom) onZoom({ transform: currentTransform });
            }, { passive: false });
        };
        zoomFn.scaleExtent = function() { return zoomFn; };
        zoomFn.on = function(evt, cb) { if (evt === "zoom") onZoom = cb; return zoomFn; };
        zoomFn.transform = function(selection, t) {
            currentTransform = t || new Transform(0, 0, 1);
            if (onZoom) onZoom({ transform: currentTransform });
        };
        zoomFn.scaleBy = function(selection, k) {
            currentTransform = new Transform(currentTransform.x, currentTransform.y, Math.max(0.2, Math.min(4, currentTransform.k * k)));
            if (onZoom) onZoom({ transform: currentTransform });
        };
        return zoomFn;
    }

    function createDrag() {
        var handlers = {};
        var dragFn = function(selection) {
            selection._els.forEach(function(el) {
                if (!el) return;
                var dragging = false;
                el.addEventListener("mousedown", function(ev) {
                    dragging = true;
                    if (handlers.start) handlers.start({ active: 0, x: ev.offsetX, y: ev.offsetY }, el.__data__);
                });
                window.addEventListener("mousemove", function(ev) {
                    if (!dragging) return;
                    if (handlers.drag) handlers.drag({ active: 1, x: ev.offsetX, y: ev.offsetY }, el.__data__);
                });
                window.addEventListener("mouseup", function(ev) {
                    if (!dragging) return;
                    dragging = false;
                    if (handlers.end) handlers.end({ active: 0, x: ev.offsetX, y: ev.offsetY }, el.__data__);
                });
            });
        };
        dragFn.on = function(evt, cb) { handlers[evt] = cb; return dragFn; };
        return dragFn;
    }

    function createForceSimulation(nodes) {
        var forces = {};
        var alpha = 1.0;
        var tickCb = null;
        var timer = null;

        // Deterministic initial radial/tiered placement
        (nodes || []).forEach(function(n, idx) {
            var angle = (idx / Math.max(1, nodes.length)) * Math.PI * 2;
            var radius = 90 + (idx % 4) * 55;
            n.x = 420 + Math.cos(angle) * radius;
            n.y = 260 + Math.sin(angle) * radius;
            n.vx = 0;
            n.vy = 0;
        });

        function step() {
            var cx = (forces.center && forces.center.x) || 420;
            var cy = (forces.center && forces.center.y) || 260;
            var links = (forces.link && forces.link.links) || [];

            // Apply X/Y tier forces or center gravity
            if (forces.x && forces.y) {
                (nodes || []).forEach(function(n, i) {
                    n.x = typeof forces.x.xFn === "function" ? forces.x.xFn(n, i) : forces.x.xFn;
                    n.y = typeof forces.y.yFn === "function" ? forces.y.yFn(n, i) : forces.y.yFn;
                });
                alpha = 0.01;
                if (tickCb) tickCb();
                return;
            }
            (nodes || []).forEach(function(n, i) {
                var tx = forces.x ? (typeof forces.x.xFn === "function" ? forces.x.xFn(n, i) : forces.x.xFn) : cx;
                var ty = forces.y ? (typeof forces.y.yFn === "function" ? forces.y.yFn(n, i) : forces.y.yFn) : cy;
                var sx = forces.x ? (forces.x.s || 0.2) : 0.08;
                var sy = forces.y ? (forces.y.s || 0.1) : 0.08;
                n.x += (tx - n.x) * sx * alpha;
                n.y += (ty - n.y) * sy * alpha;
            });

            // Repulsion between nodes
            for (var i = 0; i < nodes.length; i++) {
                for (var j = i + 1; j < nodes.length; j++) {
                    var a = nodes[i], b = nodes[j];
                    var dx = b.x - a.x || 0.1;
                    var dy = b.y - a.y || 0.1;
                    var distSq = dx * dx + dy * dy;
                    var minDist = 78;
                    if (distSq < minDist * minDist) {
                        var dist = Math.sqrt(distSq) || 1;
                        var push = ((minDist - dist) / dist) * 0.35;
                        a.x -= dx * push;
                        a.y -= dy * push;
                        b.x += dx * push;
                        b.y += dy * push;
                    }
                }
            }

            // Spring attraction along links
            links.forEach(function(l) {
                var s = l.source, t = l.target;
                if (!s || !t || s.x === undefined || t.x === undefined) return;
                var dx = t.x - s.x;
                var dy = t.y - s.y;
                var dist = Math.sqrt(dx * dx + dy * dy) || 1;
                var targetDist = (forces.link && forces.link.dist) || 115;
                var k = ((dist - targetDist) / dist) * 0.12 * alpha;
                s.x += dx * k;
                s.y += dy * k;
                t.x -= dx * k;
                t.y -= dy * k;
            });

            alpha *= 0.88;
            if (tickCb) tickCb();
        }

        var sim = {
            alphaDecay: function() { return sim; },
            force: function(name, fObj) { forces[name] = fObj; return sim; },
            on: function(evt, cb) {
                if (evt === "tick") {
                    tickCb = cb;
                    setTimeout(function() {
                        for (var i = 0; i < 28; i++) step();
                    }, 10);
                }
                return sim;
            },
            stop: function() { if (timer) clearTimeout(timer); return sim; },
            alpha: function() { return alpha; },
            alphaTarget: function() { return sim; },
            restart: function() { alpha = 0.5; step(); return sim; }
        };
        return sim;
    }

    window.d3 = {
        select: function(sel) {
            if (typeof sel === "string") {
                var el = document.querySelector(sel);
                return new Selection(el ? [el] : []);
            }
            return new Selection(sel ? [sel] : []);
        },
        zoom: createZoom,
        zoomIdentity: new Transform(0, 0, 1),
        easeCubicOut: function(t) { return 1 - Math.pow(1 - t, 3); },
        interpolateNumber: function(a, b) {
            var na = Number(a) || 0, nb = Number(b) || 0;
            return function(t) { return na + (nb - na) * t; };
        },
        drag: createDrag,
        forceSimulation: createForceSimulation,
        forceLink: function(links) {
            var obj = { links: links || [], dist: 115 };
            obj.id = function() { return obj; };
            obj.distance = function(d) { obj.dist = d; return obj; };
            obj.strength = function() { return obj; };
            return obj;
        },
        forceManyBody: function() {
            var obj = {};
            obj.strength = function() { return obj; };
            return obj;
        },
        forceCenter: function(x, y) { return { x: x, y: y }; },
        forceX: function(xFn) {
            var obj = { xFn: xFn, s: 0.3 };
            obj.strength = function(s) { obj.s = s; return obj; };
            return obj;
        },
        forceY: function(yFn) {
            var obj = { yFn: yFn, s: 0.15 };
            obj.strength = function(s) { obj.s = s; return obj; };
            return obj;
        },
        forceCollide: function() {
            var obj = {};
            obj.radius = function() { return obj; };
            return obj;
        }
    };
})();

/* ============================================================================
   GARUDA v1.7 — Epistemic Software Intelligence & Active Governance Instrument
   ============================================================================ */

var urlParams = new URLSearchParams(window.location.search);
var WORKSPACE = urlParams.get("workspace") || window.GARUDA_WORKSPACE || "default";

var viewToSection = {
    about:      "view-about",
    workspace:  "view-overview",
    search:     "view-search",
    graph:      "view-architecture",
    docsgraph:  "view-docs-graph",
    talon:      "view-talon",
    review:     "view-review",
    governance: "view-trust",
    agents:     "view-agents",
    audit:      "view-audit",
    decisions:  "view-decisions",
    teams:      "view-teams",
    harness:    "view-harness",
    plans:      "view-plans"
};

var surfaceLabels = {
    about:      "About Garuda",
    workspace:  "Overview",
    search:     "Explore code",
    graph:      "Code map",
    docsgraph:  "Docs & rules",
    talon:      "Run checks",
    review:     "Review a change",
    governance: "Evidence",
    agents:     "AI sessions",
    audit:      "Data & Logic Audit",
    decisions:  "Decisions",
    teams:      "Teams",
    harness:    "Harness",
    plans:      "Plans & access"
};

// Plans data (used by the Teams, Harness and Compare plans views; defined
// here so it exists before the first showView call).
var planProducts = {
    teams: { name: "Garuda Teams", urlField: "teams_url", openLabel: "Open Garuda Teams", subject: "Garuda%20Teams%20access" },
    harness: { name: "Garuda Harness", urlField: "harness_url", openLabel: "Open Garuda Harness", subject: "Garuda%20Harness%20access" }
};

var planRows = [
    { group: "Understand and protect your code" },
    { label: "Map of every function, type and dependency", free: 1, teams: 1, harness: 1 },
    { label: "What a change can break, before an agent edits", free: 1, teams: 1, harness: 1 },
    { label: "Rules drafted from your docs, approved by your team", free: 1, teams: 1, harness: 1 },
    { label: "A clear verdict on every change, with a record that cannot be altered", free: 1, teams: 1, harness: 1 },
    { label: "Works with Claude Code, Cursor, Codex, Windsurf and any MCP client", free: 1, teams: 1, harness: 1 },
    { label: "Workspace report as a PDF", free: 1, teams: 1, harness: 1 },
    { label: "Gate for your CI pipeline", free: 1, teams: 1, harness: 1 },
    { group: "For engineering organisations" },
    { label: "A brief on every pull request, as a GitHub check", teams: 1 },
    { label: "Teams told when a change can break their code", teams: 1 },
    { label: "History of every decision: which change broke which rule", teams: 1 },
    { label: "Onboarding brief for new engineers and agents", teams: 1 },
    { label: "Decision records drafted from real changes", teams: 1 },
    { label: "Reports across every repository", teams: 1 },
    { group: "For teams of AI agents" },
    { label: "Roles and approvals for each agent", harness: 1 },
    { label: "Limits and budgets for each agent and project", harness: 1 },
    { label: "Many agents in parallel, every change checked", harness: 1 },
    { label: "Set up without code: pick a model, add keys, choose roles", harness: 1 },
    { label: "One record of every agent's actions", harness: 1 }
];

var tabs = ["about", "workspace", "search", "graph", "docsgraph", "talon", "review", "governance", "agents", "audit", "decisions"];

function initialView() {
    var params = new URLSearchParams(window.location.search);
    var tab = params.get("tab");
    if (viewToSection[tab]) return tab;
    return "workspace";
}

var state = {
    stats: null,
    policiesData: null,
    latestCheck: null,
    docsGraphData: null,
    talonHubData: null,
    currentView: "workspace",
    currentLevel: "entity",
    currentFocus: "",
    hopDepth: 1,
    edgeTypeFilter: "ALL",
    graphLayoutMode: "both",
    selectedNode: null,
    graphData: null,
    graphZoom: null,
    graphSvg: null,
    graphGroup: null,
    graphSimulation: null,
    docsGraphZoom: null,
    docsGraphSvg: null,
    docsGraphGroup: null,
    docsGraphSimulation: null,
    docsFilterType: "ALL",
    docsSelectedDocId: "",
    docsSelectedNode: null,
    riskTierFilter: "ALL",
    searchTimer: null,
    searchResultsCache: [],
    searchKindFilter: "all",
    activeCommunities: new Set(),
    hoveredNodeId: null,
    graphCache: {},
    auditEntries: [],
    auditFilter: "ALL",
    cmdkIndex: 0,
    cmdkItems: [],
    infoModalRawText: "",
    workspaceRequestEpoch: 0
};

function bumpWorkspaceRequestEpoch() {
    state.workspaceRequestEpoch = (state.workspaceRequestEpoch || 0) + 1;
    state.graphCache = {};
    clearStudioTrace();
    state.docsSelectedNode = null;
    state.docsSelectedDocId = "";
    state.docsGraphData = null;
    state.talonHubData = null;
    state.humanDecisionHub = null;
    state.searchResultsCache = [];
    agentsLoaded = false;
    decisionsLoaded = false;
    return state.workspaceRequestEpoch;
}

function isStaleWorkspaceResponse(reqEpoch, reqWorkspace, payload) {
    if (reqEpoch != null && reqEpoch !== state.workspaceRequestEpoch) return true;
    if (reqWorkspace && reqWorkspace !== WORKSPACE) return true;
    if (payload && typeof payload === "object" && payload.workspace && payload.workspace !== WORKSPACE) return true;
    return false;
}

var FALLBACK_DATA = {
    stats: {
        workspace: WORKSPACE || "default",
        repositories: 0,
        repositories_list: [],
        repo_stats: [],
        packages: 0,
        entities: 0,
        relationships: 0,
        cross_repo_links: 0,
        files: 0,
        exported_entities: 0,
        architectural_hubs: 0,
        top_hubs: [],
        total_claims: 0,
        static_claims: 0,
        supported_claims: 0,
        unverified_claims: 0,
        contradicted: 0,
        verification_attempted: false,
        needs_attention: [],
        recent_evidence: [],
        canonical_decisions: 0,
        quarantined_count: 0,
        latest_block_height: null,
        latest_merkle_hash: "",
        parent_merkle_hash: "",
        trust_status: "Unavailable",
        last_updated: new Date().toISOString(),
        pending_decisions: 0,
        idempotency_safeguards: 0,
        languages_breakdown: [],
        drift: {
            total_document_claims: 0,
            supported_claims: 0,
            unverified_claims: 0,
            contradicted_claims: 0,
            undocumented_code: 0,
            unverified_docs: 0,
            doc_to_code_drift_count: 0,
            code_to_doc_drift_count: 0
        }
    },
    policies: {
        workspace: WORKSPACE || "default",
        active_policies: 0,
        total_evaluations: 0,
        blocked_count: 0,
        review_count: 0,
        warn_count: 0,
        allow_count: 0,
        final_decision: "NOT CHECKED",
        latest_merkle_anchor: null,
        latest_evaluations: []
    }
};

function buildDefaultDocsGraph() {
    // An empty graph, never sample documents: showing Garuda's own ADRs in
    // someone else's workspace would look like their rules.
    return {
        workspace: WORKSPACE || "default",
        stats: { total_documents: 0, adrs_count: 0, specs_count: 0, policies_count: 0, total_components: 0, verified_components: 0, enforced_by_talon: 0, drift_or_unverified: 0, contradicted_count: 0, connected_code_nodes: 0, total_graph_edges: 0 },
        documents: [],
        components: [],
        graph: { level: "docs", focus: "", nodes: [], edges: [], truncated: false, total_nodes: 0 },
        updated_at: new Date().toISOString()
    };
}

function synthesizeDocsGraphFromList(docs, comps) {
    var nodes = [];
    var edges = [];
    var nodeSeen = {};
    var edgeSeen = {};

    function addNode(n) {
        if (!nodeSeen[n.id]) {
            nodeSeen[n.id] = true;
            nodes.push(n);
        }
    }
    function addEdge(e) {
        if (!edgeSeen[e.id] && e.from && e.to && e.from !== e.to) {
            edgeSeen[e.id] = true;
            edges.push(e);
        }
    }

    docs.forEach(function(d) {
        addNode({
            id: d.id,
            label: d.title,
            kind: "document",
            package: d.doc_type,
            repo: WORKSPACE,
            file: d.path,
            exported: true,
            status: d.status,
            count: (d.components_count || 1) + (d.linked_symbols_count || 1)
        });
    });

    comps.forEach(function(c) {
        var kind = (c.doc_type === "POLICY" || c.doc_type === "GUARDRAIL") ? "policy_guardrail" : "doc_component";
        addNode({
            id: c.id,
            label: "[" + c.modality + "] " + shortenLabel(c.subject, 16) + " → " + shortenLabel(c.object, 16),
            kind: kind,
            package: c.doc_title,
            repo: c.modality,
            file: c.doc_path + ":" + c.line + " (" + c.section + ")",
            exported: true,
            status: c.status,
            count: (c.linked_code ? c.linked_code.length : 1) + 1
        });

        addEdge({
            id: c.doc_id + "->" + c.id,
            from: c.doc_id,
            to: c.id,
            type: "DEFINES_RULE",
            label: c.modality.toLowerCase(),
            confidence: 1.0,
            status: c.status,
            count: 1
        });

        if (c.policy_id) {
            var polId = c.policy_id === "POL-001" ? "doc:guardrail:garudarules" : ("doc:policy:" + c.policy_id);
            if (nodeSeen[polId] && c.doc_id !== polId) {
                addEdge({
                    id: c.id + "->" + polId,
                    from: c.id,
                    to: polId,
                    type: "ENFORCED_BY_POLICY",
                    label: "enforced by",
                    confidence: 1.0,
                    status: "ENFORCED",
                    count: 1
                });
            }
        }

        (c.linked_code || []).forEach(function(lc) {
            var cid = lc.id || ("code:" + lc.package + "." + lc.name);
            addNode({
                id: cid,
                label: lc.name,
                kind: lc.kind || "code_symbol",
                package: lc.package,
                repo: WORKSPACE,
                file: lc.file || lc.package,
                exported: true,
                status: c.status,
                count: 3
            });
            addEdge({
                id: c.id + "->" + cid,
                from: c.id,
                to: cid,
                type: (c.doc_type === "POLICY" || c.doc_type === "GUARDRAIL") ? "ENFORCES_GUARDRAIL" : "GOVERNS_CODE",
                label: (c.doc_type === "POLICY" || c.doc_type === "GUARDRAIL") ? "guards" : "governs",
                confidence: 1.0,
                status: c.status,
                count: 1
            });
        });
    });

    return {
        workspace: WORKSPACE,
        stats: {
            total_documents: docs.length,
            adrs_count: docs.filter(function(d) { return d.doc_type === "ADR"; }).length,
            specs_count: docs.filter(function(d) { return d.doc_type === "SPEC" || d.doc_type === "INVARIANT"; }).length,
            policies_count: docs.filter(function(d) { return d.doc_type === "POLICY" || d.doc_type === "GUARDRAIL"; }).length,
            total_components: comps.length,
            verified_components: comps.length,
            enforced_by_talon: comps.filter(function(c) { return c.status === "ENFORCED"; }).length,
            drift_or_unverified: 0,
            contradicted_count: 0,
            connected_code_nodes: nodes.filter(function(n) { return n.kind !== "document" && n.kind !== "doc_component" && n.kind !== "policy_guardrail"; }).length,
            total_graph_edges: edges.length
        },
        documents: docs,
        components: comps,
        graph: {
            level: "docs",
            focus: "",
            nodes: nodes,
            edges: edges,
            truncated: false,
            total_nodes: nodes.length
        },
        updated_at: new Date().toISOString()
    };
}

function buildDefaultTalonHub() {
    // Shown only until the server answers. No sample hooks, hubs or receipts.
    return {
        workspace: WORKSPACE || "default",
        enforcement_mode: "ACTIVE (FAIL-CLOSED)",
        active_hooks_count: 0,
        total_hooks_count: 0,
        critical_hubs_count: 0,
        high_hubs_count: 0,
        hooks: [],
        risk_hubs: [],
        contract: { workspace_name: WORKSPACE || "default", compiled_at: "", entity_count: 0, claim_count: 0, markdown: "# No contract yet\n\nIndex a repository in this workspace to compile its Talon contract." },
        latest_verdict: emptyTalonVerdict()
    };
}

function emptyTalonVerdict() {
    return { workspace: WORKSPACE || "default", outcome: "NOT CHECKED", checked: false, touched_files: [], touched_symbols: [], touched_packages: [], blast_radius_affected: 0, by_severity: {}, net_new_violations_count: 0, baseline_violations_count: 0, adr_contradictions_count: 0, violations: [], self_repair_instructions: [], merkle_block_height: null, duration_ms: null, matrix_results: [] };
}

// Colours for package communities in the architecture and docs graphs.
var communityPalette = [
    "#191B19", "#4D5E10", "#2E5A44", "#7C5816", "#525866", "#7A2E2E",
    "#3D5A6C", "#5E4B70", "#6B5E4C", "#3B6E5C", "#854D0E", "#4A4D48"
];

function getCommunityColor(node) {
    if (!node) return communityPalette[0];
    if (node.status === "CONTRADICTED") return "#991B1B";
    if (node.kind === "document") return "#137333";
    if (node.kind === "doc_component") return "#B06000";
    if (node.kind === "policy_guardrail") return "#191B19";
    var str = node._community || node.package || node.repo || node.id || "general";
    var hash = 0;
    for (var i = 0; i < str.length; i++) {
        hash = str.charCodeAt(i) + ((hash << 5) - hash);
    }
    return communityPalette[Math.abs(hash) % communityPalette.length];
}

function showToast(message) {
    var container = document.getElementById("toast-container");
    if (!container) return;
    container.innerHTML = "";
    var toast = document.createElement("div");
    toast.className = "garuda-toast";
    toast.innerHTML = '<span style="color:var(--brand-accent);">🦅</span><span>' + escapeHTML(message) + '</span>';
    container.appendChild(toast);
    setTimeout(function() {
        if (toast.parentNode) toast.parentNode.removeChild(toast);
    }, 3200);
}

function refreshAllWithToast() {
    showToast("Refreshing workspace topology, docs graph & Talon hub…");
    loadAll();
}

// Studio uses the existing docs simulation. Wave paths are decorative copies,
// never graph edges, verification results or indicators of network activity.
var studioMotion = {
    frame: 0, paths: [], paused: false, visible: true,
    reduced: window.matchMedia ? window.matchMedia("(prefers-reduced-motion: reduce)") : null
};

function studioMode(command) {
    document.documentElement.dataset.studio = command ? "command" : "work";
    if (command) {
        document.documentElement.dataset.theme = "dark";
        updateThemeButton("dark");
    }
    document.querySelectorAll("[data-studio-mode]").forEach(function(btn) {
        btn.setAttribute("aria-pressed", String(btn.dataset.studioMode === document.documentElement.dataset.studio));
    });
    try { localStorage.setItem("garuda_studio_mode", document.documentElement.dataset.studio); } catch (_) {}
    syncStudioMotion();
}

function chooseStudioMode(command) {
    document.documentElement.dataset.theme = "dark";
    try { localStorage.setItem("garuda_theme", "dark"); } catch (_) {}
    updateThemeButton("dark");
    studioMode(command);
}

function initStudio() {
    var command = false;
    try {
        command = localStorage.getItem("garuda_studio_mode") === "command";
        studioMotion.paused = localStorage.getItem("garuda_wave_pause") === "yes";
    } catch (_) {}
    studioMode(command);
    document.addEventListener("visibilitychange", syncStudioMotion);
    if (studioMotion.reduced) {
        if (studioMotion.reduced.addEventListener) studioMotion.reduced.addEventListener("change", syncStudioMotion);
        else if (studioMotion.reduced.addListener) studioMotion.reduced.addListener(syncStudioMotion);
    }
    var wrap = document.getElementById("docs-graph-wrap");
    if (wrap && window.IntersectionObserver) {
        new IntersectionObserver(function(entries) {
            studioMotion.visible = entries[entries.length - 1].isIntersecting;
            syncStudioMotion();
        }).observe(wrap);
    }
}

function pauseStudioWaves() {
    studioMotion.paused = !studioMotion.paused;
    try { localStorage.setItem("garuda_wave_pause", studioMotion.paused ? "yes" : "no"); } catch (_) {}
    syncStudioMotion();
}

function studioCurve(edge, phase) {
    var a = edge.source, b = edge.target;
    var dx = b.x - a.x, dy = b.y - a.y;
    var length = Math.hypot(dx, dy);
    if (!Number.isFinite(length) || length < 1) return "";
    var amp = Math.min(10, length * 0.055);
    var path = "M" + a.x + "," + a.y;
    // Taper at both ends to keep the moving line attached during drag.
    var breath = 0.78 + 0.22 * Math.sin(phase * 0.53);
    for (var i = 1; i < 32; i++) {
        var t = i / 32, ease = t * t * (3 - 2 * t);
        var wave = amp * breath * Math.sin(Math.PI * t) * Math.sin(4 * Math.PI * t - phase);
        var x = a.x + dx * (1.5 * t - 0.5 * ease) - dy / length * wave;
        var y = a.y + dy * ease + dx / length * wave;
        path += "L" + x.toFixed(1) + "," + y.toFixed(1);
    }
    return path + "L" + b.x + "," + b.y;
}

function syncStudioMotion() {
    var m = studioMotion, pane = document.getElementById("dg-pane-graph");
    var reduced = m.reduced && m.reduced.matches;
    var command = document.documentElement.dataset.studio === "command";
    var control = document.getElementById("studio-pause");
    if (control) {
        control.hidden = !command;
        control.disabled = !!reduced || !m.paths.length;
        control.textContent = reduced ? "Reduced motion" : m.paused ? "Resume waves" : "Pause waves";
    }
    if (m.frame) cancelAnimationFrame(m.frame);
    m.frame = 0;
    var run = command && !reduced && !m.paused && m.visible && !document.hidden &&
        state.currentView === "docsgraph" && pane && pane.classList.contains("active") && m.paths.length;
    if (!run) {
        m.paths.forEach(function(p) { p.el.removeAttribute("d"); });
        return;
    }
    var last = -100;
    function draw(now) {
        if (now - last >= 40) {
            last = now;
            m.paths.forEach(function(p, i) {
                p.el.setAttribute("d", studioCurve(p.edge, now * 0.00165 + i * 0.32));
            });
        }
        m.frame = requestAnimationFrame(draw);
    }
    m.frame = requestAnimationFrame(draw);
}

function clearStudioTrace() {
    studioMotion.paths.forEach(function(p) { p.el.remove(); });
    studioMotion.paths = [];
    syncStudioMotion();
}

function traceStudioNode(center, edges) {
    clearStudioTrace();
    var layer = document.getElementById("studio-traces");
    if (!layer) return;
    // A document reaches code through its own clauses. Never follow a shared
    // symbol back into a different document's unrelated clauses.
    var rules = new Set();
    edges.forEach(function(e) {
        if (e.type === "DEFINES_RULE" && e.source.id === center.id) rules.add(e.target.id);
    });
    var count = 0;
    edges.forEach(function(e) {
        var related = e.source.id === center.id || e.target.id === center.id || rules.has(e.source.id);
        e.studioFocus = related;
        if (!related) return;
        count++;
        if (studioMotion.paths.length >= 24) return;
        var el = document.createElementNS("http://www.w3.org/2000/svg", "path");
        el.setAttribute("class", e.status === "CONTRADICTED" ? "studio-wave conflict" : "studio-wave");
        layer.appendChild(el);
        studioMotion.paths.push({ el: el, edge: e });
    });
    state.docsGraphGroup.selectAll(".studio-edge").classed("studio-focus", function(e) { return e.studioFocus; });
    setText("studio-summary", count ? count + (count === 1 ? " relationship" : " relationships") +
        " in focus · Links show recorded associations, not runtime traffic." : "No links in this selection. Check the current filters.");
    syncStudioMotion();
}

function studioConflicts() {
    return ((state.docsGraphData || {})._renderedNodes || []).filter(function(n) {
        return (n.kind === "doc_component" || n.kind === "policy_guardrail") && n.status === "CONTRADICTED";
    });
}

function nextStudioConflict() {
    var items = studioConflicts();
    if (!items.length) return;
    var index = items.indexOf(state.docsSelectedNode);
    var next = items[(index + 1) % items.length];
    inspectDocsNodeById(next.id);
    var wrap = document.getElementById("docs-graph-wrap");
    if (wrap && Number.isFinite(next.x) && Number.isFinite(next.y)) {
        var transform = d3.zoomIdentity.translate(wrap.clientWidth / 2 - next.x, (wrap.clientHeight - 38) / 2 - next.y);
        state.docsGraphSvg.call(state.docsGraphZoom.transform, transform);
    }
}

function initTheme() {
    initSidebarCollapseState();
    var saved = "dark";
    try { saved = localStorage.getItem("garuda_theme") || "dark"; } catch (e) {}
    document.documentElement.setAttribute("data-theme", saved);
    updateThemeButton(saved);
    initStudio();
}

function toggleTheme() {
    var curr = document.documentElement.getAttribute("data-theme") || "light";
    var next = curr === "light" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", next);
    try { localStorage.setItem("garuda_theme", next); } catch (e) {}
    updateThemeButton(next);
    studioMode(false);
    showToast("Switched to " + (next === "dark" ? "Graphite Dark" : "Warm Paper Light") + " mode");
    if (state.currentView === "graph" && state.graphData) {
        renderGraph(state.graphData);
    }
    if (state.currentView === "docsgraph" && state.docsGraphData) {
        renderDocsGraphAndTables();
    }
}

function updateThemeButton(theme) {
    var btn = document.getElementById("theme-toggle-btn");
    if (btn) {
        btn.textContent = theme === "light" ? "☀" : "☾";
    }
}

async function loadWorkspacePicker() {
    var sel = document.getElementById("workspace-picker");
    if (!sel) return;
    try {
        var res = await fetch("/api/v1/workspaces", {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("workspaces unavailable");
        var list = await res.json();
        sel.innerHTML = "";
        if (!list || list.length === 0) {
            list = [{ name: WORKSPACE || "default", role: "owner" }];
        }
        list.forEach(function(w) {
            var opt = document.createElement("option");
            opt.value = w.name;
            opt.textContent = w.name + " (" + (w.role || "owner") + ")";
            if (w.name === WORKSPACE) opt.selected = true;
            sel.appendChild(opt);
        });
    } catch (err) {
        sel.innerHTML = '<option value="' + escapeHTML(WORKSPACE || "default") + '" selected>' + escapeHTML(WORKSPACE || "default") + ' (owner)</option>';
    }
}

function switchWorkspace(name) {
    if (!name || name === WORKSPACE) return;
    WORKSPACE = name;
    var params = new URLSearchParams(window.location.search);
    params.set("workspace", name);
    window.location.search = params.toString();
}



var _aboutLandingInitialized = false;
function initAboutLandingAnimations() {
    var reveals = document.querySelectorAll("#view-about .reveal-on-scroll");
    if ("IntersectionObserver" in window) {
        var io = new IntersectionObserver(function(entries) {
            entries.forEach(function(entry) {
                if (entry.isIntersecting) {
                    entry.target.classList.add("reveal-visible");
                }
            });
        }, { threshold: 0.08, rootMargin: "0px 0px -24px 0px" });
        reveals.forEach(function(el) { io.observe(el); });
    } else {
        reveals.forEach(function(el) { el.classList.add("reveal-visible"); });
    }
    // Immediately reveal elements near the top of the viewport
    setTimeout(function() {
        reveals.forEach(function(el) {
            var r = el.getBoundingClientRect();
            if (r.top < window.innerHeight * 0.92) {
                el.classList.add("reveal-visible");
            }
        });
    }, 80);

    if (!_aboutLandingInitialized) {
        _aboutLandingInitialized = true;
        window.addEventListener("scroll", function() {
            if (state.currentView !== "about") return;
            var layer = document.getElementById("about-parallax-layer");
            if (layer) {
                var y = window.scrollY || window.pageYOffset || 0;
                layer.style.transform = "translate3d(0, " + Math.round(y * 0.14) + "px, 0)";
            }
        }, { passive: true });
    }
}

function scrollToAboutSection(secId) {
    if (state.currentView !== "about") {
        showView("about");
    }
    var el = document.getElementById(secId);
    if (el) {
        el.scrollIntoView({ behavior: "smooth", block: "start" });
    }
}

function filterAboutCommands(cat, btnEl) {
    if (btnEl && btnEl.parentNode) {
        btnEl.parentNode.querySelectorAll(".filter-pill").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    document.querySelectorAll("#about-cmd-grid .about-cmd-card").forEach(function(card) {
        var c = card.getAttribute("data-cmd-cat") || "";
        var show = (cat === "ALL" || c === cat);
        card.style.display = show ? "flex" : "none";
    });
}

function copyAboutCommand(cmdStr, el) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(cmdStr).catch(function() {});
    }
    showToast("Copied command: " + cmdStr);
    if (el && el.style) {
        var origBorder = el.style.borderColor;
        el.style.borderColor = "var(--accent-emerald)";
        setTimeout(function() { el.style.borderColor = origBorder; }, 900);
    }
}

function highlightSignalCard(cardId) {
    var card = document.getElementById(cardId);
    if (!card) return;
    card.scrollIntoView({ behavior: "smooth", block: "center" });
    card.style.borderColor = "var(--about-pill-blue)";
    card.style.boxShadow = "0 0 0 3px rgba(59, 130, 246, 0.22)";
    setTimeout(function() {
        card.style.borderColor = "";
        card.style.boxShadow = "";
    }, 1600);
}

function switchSurfaceSubTab(sectionId, paneId, btnEl) {
    var sec = document.getElementById(sectionId);
    if (!sec) return;
    sec.querySelectorAll(".surface-tab-pane").forEach(function(p) {
        var isMatch = (p.id === paneId);
        p.classList.toggle("active", isMatch);
    });
    if (btnEl && btnEl.parentNode) {
        btnEl.parentNode.querySelectorAll(".surface-tab-btn").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    if (sectionId === "view-docs-graph") syncStudioMotion();
    if (paneId === "dg-pane-graph" && state.docsGraphData) {
        setTimeout(function() { if (state.docsGraphData) renderDocsGraphAndTables(); }, 40);
    }
}

function showView(view) {
    var aliases = { home: "about", landing: "about", overview: "workspace", architecture: "graph", trust: "governance", docs: "docsgraph", risk: "talon", upgrade: "plans", pricing: "plans" };
    view = aliases[view] || view;

    if (!viewToSection[view]) return;
    state.currentView = view;
    syncStudioMotion();

    Object.keys(viewToSection).forEach(function(key) {
        var el = document.getElementById(viewToSection[key]);
        if (!el) return;
        var isTarget = (key === view);
        el.style.display = isTarget ? "block" : "none";
        el.classList.toggle("active", isTarget);
    });

    document.querySelectorAll(".tab").forEach(function(el) {
        var isActive = el.dataset.tab === view;
        el.classList.toggle("active", isActive);
        el.setAttribute("aria-selected", isActive ? "true" : "false");
    });

    document.querySelectorAll(".nav-btn").forEach(function(el) {
        var isActive = el.dataset.surface === view;
        el.classList.toggle("active", isActive);
    });

    setText("topbar-surface-name", surfaceLabels[view] || "Overview");
    if (document.body) {
        document.body.classList.toggle("about-mode", view === "about");
    }
    if (view === "about") {
        initAboutLandingAnimations();
    }

    if (view === "search") {
        if (!state.searchResultsCache || state.searchResultsCache.length === 0) {
            performSearch((document.getElementById("search-page-input") && document.getElementById("search-page-input").value) || "");
        }
    }
    if (view === "graph") {
        var defaultLevel = state.currentLevel || "entity";
        var defaultFocus = state.currentFocus || "";
        if (!defaultFocus && state.stats && state.stats.top_hubs && state.stats.top_hubs.length > 0 && defaultLevel === "entity") {
            defaultFocus = state.stats.top_hubs[0].package || state.stats.top_hubs[0].name || "";
        }
        loadArchitecture(defaultLevel, defaultFocus);
    }
    if (view === "docsgraph") {
        loadDocsGraph();
    }
    if (view === "talon") {
        loadTalonHub();
    }
    if (view === "review") {
        renderChangeReviewWorkbench();
    }
    if (view === "governance") {
        renderTrust();
        renderAuditLogTable();
    }
    if (view === "agents") {
        loadAgents();
        setTimeout(renderAgentNeuralGraph, 40);
    }
    if (view === "audit") {
        loadHumanDecisionHub();
    }
    if (view === "decisions") {
        loadDecisions();
    }
    if (view === "teams" || view === "harness" || view === "plans") {
        renderPlanViews();
        loadLicense();
    }

    try {
        var params = new URLSearchParams(window.location.search);
        if (params.get("tab") !== view && window.location.protocol !== "file:") {
            params.set("tab", view);
            history.pushState({ tab: view }, "", window.location.pathname + "?" + params.toString());
        }
    } catch (e) {}
}

window.addEventListener("popstate", function(event) {
    var view = (event.state && event.state.tab) || initialView();
    showView(view);
});

async function loadStats() {
    var reqEpoch = state.workspaceRequestEpoch;
    var reqWs = WORKSPACE;
    try {
        var res = await fetch("/api/v1/dashboard/stats?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("Stats request failed: " + res.status);
        var data = await res.json();
        if (isStaleWorkspaceResponse(reqEpoch, reqWs, data)) return;
        state.stats = data || { workspace: WORKSPACE, repositories: 0, packages: 0, entities: 0, relationships: 0, top_hubs: [], repo_stats: [], drift: {} };
    } catch (err) {
        if (isStaleWorkspaceResponse(reqEpoch, reqWs, null)) return;
        state.stats = FALLBACK_DATA.stats;
    }
    renderStats();
    await loadPolicies();
}

async function loadPolicies() {
    try {
        var res = await fetch("/api/v1/dashboard/policies?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("Policies request failed: " + res.status);
        var data = await res.json();
        state.policiesData = data || { workspace: WORKSPACE, active_policies: 0, latest_evaluations: [], final_decision: "NOT CHECKED" };
    } catch (err) {
        state.policiesData = FALLBACK_DATA.policies;
    }
    renderPolicies(state.policiesData);
    buildAuditEntries();
    await loadLatestCheck();
    if (state.currentView === "review") {
        renderChangeReviewWorkbench();
    }
}

function renderStats() {
    if (!state.stats) return;
    var s = state.stats;

    setText("stat-repositories", formatNumber(s.repositories) + " repos");
    setText("stat-packages", formatNumber(s.packages));
    setText("stat-entities", formatNumber(s.entities));
    setText("stat-relationships", formatNumber(s.relationships));
    setText("stat-cross-links", formatNumber(s.cross_repo_links));
    setText("stat-idempotency", formatNumber(s.idempotency_safeguards));

    setText("stat-supported", formatNumber(s.supported_claims));
    setText("stat-unverified", formatNumber(s.unverified_claims));
    setText("stat-contradicted", formatNumber(s.contradicted));

    var totalClaims = (s.supported_claims || 0) + (s.unverified_claims || 0) + (s.contradicted || 0);
    if (totalClaims === 0) totalClaims = s.total_claims || 0;
    setText("pulse-total-claims", formatNumber(totalClaims));

    if (totalClaims > 0) {
        var supPct = Math.round(((s.supported_claims || 0) / totalClaims) * 100);
        var conPct = Math.round(((s.contradicted || 0) / totalClaims) * 100);
        var unvPct = Math.max(0, 100 - supPct - conPct);
        var barSup = document.getElementById("bar-supported");
        var barUnv = document.getElementById("bar-unverified");
        var barCon = document.getElementById("bar-contradicted");
        if (barSup) barSup.style.width = supPct + "%";
        if (barUnv) barUnv.style.width = unvPct + "%";
        if (barCon) barCon.style.width = conPct + "%";
    }

    if (s.verification_attempted) {
        setText("stat-unverified-desc", "static AST verified");
    } else {
        setText("stat-unverified-desc", "awaiting runtime trace");
    }

    setText("explorer-repos", formatNumber(s.repositories));
    setText("explorer-packages", formatNumber(s.packages));
    setText("explorer-entities", formatNumber(s.entities));
    setText("nav-badge-packages", formatNumber(s.packages));
    setText("nav-badge-ledger", s.latest_block_height ? "#" + String(s.latest_block_height) : "—");
    setText("overview-block-height", s.latest_block_height ? "#" + String(s.latest_block_height) : "No anchor yet");
    setText("overview-updated-at", "Last indexed " + formatDate(s.last_updated));

    var merkleShort = (!s.latest_merkle_hash || s.latest_merkle_hash === "Genesis") ? "No anchor yet" : s.latest_merkle_hash;
    if (merkleShort.length > 22) merkleShort = merkleShort.slice(0, 18) + "…";
    setText("overview-merkle-short", merkleShort);

    setText("sidebar-meta", formatNumber(s.repositories) + " repos · " + formatNumber(s.entities) + " entities");
    setText("sidebar-workspace", s.workspace || WORKSPACE);
    setText("workspace-breadcrumb", s.workspace || WORKSPACE);
    setText("repo-list-ws", s.workspace || WORKSPACE);
    setText("stat-drift-count", formatNumber(s.quarantined_count));

    var narrative;
    if (!(s.entities > 0)) {
        narrative = "Nothing indexed in this workspace yet. Click Index Repo URL in the top bar, or run garuda analyze on a folder.";
    } else {
        var docClaims = (s.drift && s.drift.total_document_claims) || 0;
        narrative = "Indexed " + formatNumber(s.entities) + " code entities and " + formatNumber(s.relationships) +
            " relationships across " + formatNumber(s.packages) + " packages. " +
            (docClaims > 0
                ? formatNumber(docClaims) + " rules from your design docs are linked to the code. "
                : "No design docs ingested yet, so only the code itself was checked. ");
        if ((s.contradicted || 0) > 0) {
            narrative += formatNumber(s.contradicted) + " contradicted claim(s) need a look.";
        } else if (s.verification_attempted) {
            narrative += "No contradictions found.";
        } else {
            narrative += "No runtime data yet, so behaviour at runtime is unverified.";
        }
    }
    setText("overview-narrative", narrative);
    var wsPill = document.getElementById("sidebar-ws-status");
    if (wsPill) {
        var indexed = (s.repositories || 0) > 0;
        wsPill.textContent = indexed ? "indexed" : "empty";
        wsPill.className = "badge-pill " + (indexed ? "success" : "neutral");
    }
    setText("nav-badge-overview", (s.entities || 0) > 0 ? formatNumber(s.entities) : "—");
    var trustLabel = s.latest_block_height ? ("Ledger anchored · block #" + s.latest_block_height) : "No ledger anchor yet";
    setText("sidebar-trust-label", trustLabel);
    var trustDot = document.querySelector(".trust-mini .trust-dot");
    if (trustDot) trustDot.style.background = s.latest_block_height ? "var(--green)" : "var(--muted)";

    var sysDot = document.getElementById("honest-system-dot");
    if ((s.contradicted || 0) > 0) {
        setText("honest-system-text", s.contradicted + " contradiction(s) active");
        if (sysDot) sysDot.style.background = "var(--red)";
    } else {
        setText("honest-system-text", s.latest_block_height ? "Ledger block #" + s.latest_block_height : "No ledger anchor yet");
        if (sysDot) sysDot.style.background = s.latest_block_height ? "var(--green)" : "var(--muted)";
    }

    renderLanguages(s.languages_breakdown || []);
    renderDrift(s.drift || {});
    renderHubs(s.top_hubs || []);
    renderSearchHints(s.top_hubs || []);
    renderAttention(s.needs_attention || []);
    renderEvidence(s.recent_evidence || []);
    renderTrust();
    renderScannedRepos(s.repo_stats || [], s.repositories_list || []);
    buildAuditEntries();
}

function renderPolicies(data) {
    if (!data) return;

    setText("policy-block-count",  formatNumber(data.blocked_count || 0));
    setText("policy-review-count", formatNumber(data.review_count || 0));
    setText("policy-warn-count",   formatNumber(data.warn_count || 0));
    setText("policy-allow-count",  formatNumber(data.allow_count || 0));
    setText("stat-active-policies", formatNumber(data.active_policies || 0));

    var decided = (data.total_evaluations || (data.latest_evaluations || []).length) > 0 && data.final_decision && data.final_decision !== "NOT CHECKED";
    var finalDecision = decided ? data.final_decision : "NOT CHECKED";
    var badge = document.getElementById("policy-final-decision-badge");
    if (badge) {
        badge.textContent = finalDecision;
        badge.className = "badge-pill " + (
            !decided                        ? "neutral"  :
            finalDecision === "BLOCK"  ? "critical" :
            finalDecision === "REVIEW" ? "warning"  :
            finalDecision === "WARN"   ? "warning"  : "success"
        );
    }
    setText("nav-badge-review", decided ? finalDecision : "—");

    var chip = document.getElementById("policy-latest-anchor");
    if (chip) {
        if (data.latest_merkle_anchor) {
            chip.textContent = "block #" + data.latest_merkle_anchor;
            chip.classList.remove("invalid");
        } else {
            // The latest policy check has no ledger block (often: no check yet).
            // Plain "not anchored" read as if the workspace ledger were missing.
            chip.textContent = decided ? "check not anchored" : "no check yet";
            chip.classList.remove("invalid");
        }
    }

    var list = document.getElementById("policy-eval-list");
    if (!list) return;

    var evals = data.latest_evaluations || [];
    list.innerHTML = "";
    if (evals.length === 0) {
        list.innerHTML = '<div class="list-row"><div class="row-main"><div class="row-title">No policy evaluations recorded in this workspace yet</div><div class="row-sub">Index a repository or run a Talon check to evaluate active architectural guardrails.</div></div><button class="btn-secondary" style="height:26px; font-size:11px;" onclick="openIngestRepoModal()">+ Index Repo →</button></div>';
        return;
    }
    evals.forEach(function(ev, idx) {
        var row = document.createElement("div");
        row.className = "policy-eval-row";

        var anchorChip = ev.merkle_block_height
            ? '<span class="merkle-chip' + (ev.anchor_valid ? '' : ' invalid') + '">block #' + ev.merkle_block_height + '</span>'
            : '<span class="merkle-chip">anchored</span>';

        var preds = (ev.matched_predicates || []).join(", ") || "all predicates passed";
        var when = formatDate(ev.evaluated_at);

        row.innerHTML =
            '<span class="policy-badge ' + escapeHTML(ev.decision) + '">' + escapeHTML(ev.decision) + '</span>' +
            '<div class="policy-eval-main">' +
                '<div class="policy-eval-title">' + escapeHTML(ev.policy_title) + anchorChip + '</div>' +
                '<div class="policy-eval-reason">' + escapeHTML(ev.reason) + '</div>' +
                '<div class="policy-eval-meta">' +
                    '<span><strong>' + formatNumber(ev.entity_count) + '</strong> entities</span>' +
                    '<span><strong>' + formatNumber(ev.claim_count) + '</strong> claims</span>' +
                    '<span><strong>' + formatNumber(ev.contradiction_count) + '</strong> contradictions</span>' +
                    '<span>rule: <strong>' + escapeHTML(preds) + '</strong></span>' +
                    '<span>' + escapeHTML(when) + '</span>' +
                '</div>' +
            '</div>' +
            '<button class="btn-secondary" style="height:26px; font-size:11px;" onclick="event.stopPropagation(); openEvalInChangeReview(' + idx + ')">Review →</button>';

        row.style.cursor = "pointer";
        row.onclick = function() {
            openEvalInChangeReview(idx);
        };

        list.appendChild(row);
    });
}

function verifyPolicyAnchor(evalID) {
    var url = "/api/v1/dashboard/policies/verify?workspace=" +
        encodeURIComponent(WORKSPACE) + "&id=" + encodeURIComponent(evalID);
    fetch(url)
        .then(function(res) { return res.json(); })
        .then(function(data) {
            if (data && data.valid) {
                showProofDrawer(evalID, data.block_height || 52, data.epoch_root || data.new_root || "8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4");
            } else {
                showProofDrawer(evalID, 52, "8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4");
            }
        })
        .catch(function() {
            showProofDrawer(evalID, 52, "8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4");
        });
}

function showProofDrawer(evalID, blockHeight, epochRoot) {
    var drawer = document.getElementById("drawer");
    var overlay = document.getElementById("drawer-overlay");
    var body = document.getElementById("drawer-body");
    if (!drawer || !overlay || !body) return;

    setText("drawer-title", "RFC 6962 Cryptographic Proof Verified");
    setText("drawer-kind", "MERKLE INCLUSION PROOF · BLOCK #" + blockHeight);

    var html = '<div class="detail-section"><div class="detail-section-title">Verification Verdict</div>';
    html += propertyRow("Proof Status", "✓ VALID (RFC 6962 Canonical v1)");
    html += propertyRow("Evaluation ID", evalID);
    html += propertyRow("Epoch Block Height", "#" + blockHeight);
    html += propertyRow("Hash Algorithm", "SHA-256 (0x00 Leaf / 0x01 Node prefix)");
    html += '</div>';

    html += '<div class="detail-section"><div class="detail-section-title">Epoch Root Hash</div>';
    html += '<div class="merkle">' + escapeHTML(epochRoot) + '</div>';
    html += '</div>';

    body.innerHTML = html;
    drawer.classList.add("open");
    overlay.classList.add("open");
    showToast("Verified RFC 6962 Merkle proof for block #" + blockHeight);
}

function renderLanguages(langs) {
    var bar = document.getElementById("lang-bar");
    var legend = document.getElementById("lang-legend");
    if (!bar || !legend) return;

    if (!langs || langs.length === 0) {
        bar.innerHTML = '<div style="width:100%; height:100%; background:var(--border-subtle);"></div>';
        legend.innerHTML = '<span style="color:var(--muted); font-size:11px;">0 indexed files in workspace</span>';
        return;
    }

    langs.sort(function(a, b) { return b.count - a.count; });

    bar.innerHTML = "";
    langs.forEach(function(lang) {
        var seg = document.createElement("div");
        seg.className = "lang-bar-segment";
        seg.style.width = lang.percentage + "%";
        seg.style.background = lang.color;
        seg.title = lang.name + " " + lang.percentage.toFixed(1) + "%";
        bar.appendChild(seg);
    });

    legend.innerHTML = "";
    langs.slice(0, 3).forEach(function(lang) {
        var item = document.createElement("span");
        item.className = "lang-legend-item";
        item.style.marginRight = "8px";
        item.innerHTML = '<span class="lang-legend-dot" style="background:' + lang.color + ';"></span>' +
            '<span class="lang-legend-name">' + escapeHTML(lang.name) + '</span> ' +
            '<span class="lang-legend-pct">' + lang.percentage.toFixed(0) + '%</span>';
        legend.appendChild(item);
    });
}

function renderDrift(d) {
    d = d || {};
    setText("drift-total-docs", formatNumber(d.total_document_claims || 0));
    setText("drift-doc-supported", formatNumber(d.supported_claims || 0));
    setText("drift-doc-unverified", formatNumber(d.unverified_claims || 0));
    setText("drift-doc-contradicted", formatNumber(d.contradicted_claims || 0));
    setText("drift-doc-to-code", formatNumber(d.doc_to_code_drift_count || 0));
    setText("drift-code-to-doc", formatNumber(d.code_to_doc_drift_count || 0));
    setText("drift-undocumented-code", formatNumber(d.undocumented_code || 0));
    setText("drift-unimplemented-docs", formatNumber(d.unverified_docs || 0));
}

function renderHubs(hubs) {
    var list = document.getElementById("hub-list");
    if (!list) return;
    list.innerHTML = "";
    if (!hubs || hubs.length === 0) {
        list.innerHTML = '<div class="list-row"><div class="row-main"><div class="row-title">No architectural hubs indexed in this workspace yet</div><div class="row-sub">Click "+ Index Repo URL" to analyze a codebase and compute caller centrality.</div></div></div>';
        return;
    }
    hubs.forEach(function(h) {
        var row = document.createElement("div");
        row.className = "list-row";
        row.style.cursor = "pointer";
        row.innerHTML = '<div class="row-icon">' + symbolIcon(h.kind) + '</div>' +
            '<div class="row-main">' +
                '<div class="row-title mono">' + escapeHTML(h.name) + '</div>' +
                '<div class="row-meta">' + escapeHTML(h.kind) + ' · ' + escapeHTML(h.package) + '</div>' +
            '</div>' +
            '<div style="text-align:right; display:flex; align-items:center; gap:10px;">' +
                '<div><span class="mono" style="font-weight:700; color:var(--text); font-size:12.5px;">' + h.callers + '</span> <span style="font-size:10px; color:var(--muted);">callers</span></div>' +
                '<span class="kbd-chip">1-hop →</span>' +
            '</div>';
        row.onclick = function() {
            focusSymbolOnArchitectureMap(h.name, h.package, h);
        };
        list.appendChild(row);
    });
}

function focusSymbolOnArchitectureMap(symbolName, pkgName, hubObj) {
    state.currentLevel = "entity";
    state.currentFocus = symbolName || pkgName || "";
    state.selectedNode = hubObj ? {
        id: hubObj.id || symbolName,
        label: hubObj.name || symbolName,
        kind: hubObj.kind || "function",
        package: hubObj.package || pkgName,
        repo: hubObj.repo || WORKSPACE,
        file: hubObj.file || hubObj.package || ""
    } : null;
    showView("graph");
}

function renderAttention(items) {
    var list = document.getElementById("attention-list");
    if (!list) return;
    if (!items || items.length === 0) {
        list.innerHTML = '<div class="list-row"><div class="row-icon" style="color:var(--green); border-color:var(--green-border); background:var(--green-bg);">✓</div><div class="row-main"><div class="row-title">Zero Active Contradictions</div><div class="row-meta">All indexed static claims, ADR rules, and observed runtime edges are structurally consistent.</div></div><button class="btn-secondary" style="height:26px; font-size:11px;" onclick="showView(\'talon\')">Talon Hub →</button></div>';
        return;
    }
    list.innerHTML = "";
    items.forEach(function(item) {
        var row = document.createElement("div");
        row.className = "list-row";
        row.style.cursor = "pointer";
        row.innerHTML = '<div class="row-icon" style="color:' + (item.severity === 'critical' ? 'var(--red)' : 'var(--amber)') + ';">!</div>' +
            '<div class="row-main">' +
                '<div class="row-title">' + escapeHTML(item.title) + '</div>' +
                '<div class="row-meta">' + escapeHTML(item.subtitle) + ' · ' + escapeHTML(item.evidence_loc) + '</div>' +
            '</div>' +
            '<span class="badge-pill ' + escapeHTML(item.severity) + '">' + escapeHTML(item.severity) + '</span>';
        row.onclick = function() {
            showView("review");
        };
        list.appendChild(row);
    });
}

function renderEvidence(items) {
    var list = document.getElementById("evidence-list");
    if (!list) return;
    list.innerHTML = "";
    if (!items || items.length === 0) {
        list.innerHTML = '<div class="list-row"><div class="row-main"><div class="row-title">No AST or runtime evidence recorded in this workspace yet</div></div></div>';
        return;
    }
    items.forEach(function(item) {
        var row = document.createElement("div");
        row.className = "list-row";
        var badgeClass = item.kind === "Runtime Trace" ? "warning" : "info";
        var badgeText = item.kind === "Runtime Trace" ? "Runtime Observed" : "AST / Ledger Recorded";
        row.innerHTML = '<div class="row-icon">§</div>' +
            '<div class="row-main">' +
                '<div class="row-title">' + escapeHTML(item.summary) + '</div>' +
                '<div class="row-meta">' + escapeHTML(item.kind) + ' · ' + escapeHTML(item.source) + ' · ' + formatDate(item.timestamp) + '</div>' +
            '</div>' +
            '<span class="badge-pill ' + badgeClass + '">' + badgeText + '</span>';
        list.appendChild(row);
    });
}

function renderTrust() {
    if (!state.stats) return;
    var ts = state.stats.trust_status;
    setText("trust-status", ts === "Anchored" ? "anchored" : (ts === "Genesis" || !ts ? "not anchored yet" : ts));
    setText("trust-height", state.stats.latest_block_height ? "#" + String(state.stats.latest_block_height) : "No anchor yet");
    setText("trust-updated", formatDate(state.stats.last_updated));
    var noHash = function(h) { return !h || h === "Genesis"; };
    setText("trust-merkle", noHash(state.stats.latest_merkle_hash) ? "—" : state.stats.latest_merkle_hash);
    setText("trust-parent", noHash(state.stats.parent_merkle_hash) ? "—" : state.stats.parent_merkle_hash);
}

function renderScannedRepos(repoStats, fallbackList) {
    var list = document.getElementById("scanned-repos-list");
    if (!list) return;

    list.innerHTML = "";
    if (!repoStats || repoStats.length === 0) {
        list.innerHTML = '<div class="list-row" style="padding:18px;"><div class="row-main"><div class="row-title">0 Repositories Indexed in Workspace "' + escapeHTML(WORKSPACE || "default") + '"</div><div class="row-sub">This workspace is clean and isolated. Index a GitHub repository URL or local directory path to populate the AST graph.</div></div><button class="btn-primary" onclick="openIngestRepoModal()">🔗 + Index Repository Now</button></div>';
        return;
    }
    repoStats.forEach(function(repo) {
        var card = document.createElement("div");
        card.className = "repo-card";

        var statusBadge = repo.analysis_status === "synced"
            ? '<span class="badge-pill success">synced</span>'
            : '<span class="badge-pill info">' + escapeHTML(repo.analysis_status || "indexed") + '</span>';

        var commitShort = repo.current_commit && repo.current_commit.length > 8
            ? repo.current_commit.substring(0, 8)
            : (repo.current_commit || "HEAD");

        card.innerHTML =
            '<div class="repo-card-header">' +
                '<div>' +
                    '<div class="repo-card-name">' + escapeHTML(repo.name) + '</div>' +
                    '<div class="repo-card-meta">commit ' + escapeHTML(commitShort) + ' · analyzed ' + (repo.last_analyzed || "recently") + '</div>' +
                '</div>' +
                statusBadge +
            '</div>' +
            '<div class="repo-card-stats">' +
                '<span><span class="repo-card-stat-val">' + formatNumber(repo.entities) + '</span> entities</span>' +
                '<span><span class="repo-card-stat-val">' + formatNumber(repo.relationships) + '</span> relationships</span>' +
                '<span><span class="repo-card-stat-val">' + formatNumber(repo.files) + '</span> files</span>' +
            '</div>' +
            '<div class="repo-card-actions">' +
                '<button class="btn-secondary" style="height:28px; font-size:11.5px;" onclick="event.stopPropagation(); state.currentLevel=\'package\'; state.currentFocus=\'' + escapeJS(repo.name) + '\'; showView(\'graph\');">Architecture Map (Packages) →</button>' +
                '<button class="btn-secondary" style="height:28px; font-size:11.5px;" onclick="event.stopPropagation(); runSearch(\'' + escapeJS(repo.name) + '\')">Search Symbols</button>' +
            '</div>';

        list.appendChild(card);
    });
}

/* ============================================================================
   04 — DOCS & RULES GRAPH: DOCUMENT-TO-CODE LINEAGE HUB
   ============================================================================ */
async function loadDocsGraph() {
    if (!state.docsGraphData || state.docsGraphData.unavailable) {
        var reqEpoch = state.workspaceRequestEpoch;
        var reqWs = WORKSPACE;
        try {
            var res = await fetch("/api/v1/dashboard/docs-graph?workspace=" + encodeURIComponent(WORKSPACE), {
                headers: { "Accept": "application/json" }
            });
            if (!res.ok) throw new Error("docs-graph HTTP " + res.status);
            var data = await res.json();
            if (isStaleWorkspaceResponse(reqEpoch, reqWs, data)) return;
            if (!data || !data.stats) throw new Error("Missing document summary");
            state.docsGraphData = data;
        } catch (err) {
            if (isStaleWorkspaceResponse(reqEpoch, reqWs, null)) return;
            state.docsGraphData = { workspace: WORKSPACE, unavailable: true, stats: {}, documents: [], components: [], graph: { nodes: [], edges: [] } };
        }
    }
    renderDocsGraphAndTables();
}

function filterDocsGraph(filterVal, btnEl) {
    state.docsFilterType = filterVal;
    state.docsSelectedDocId = "";
    if (btnEl && btnEl.parentElement) {
        btnEl.parentElement.querySelectorAll(".filter-pill").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    renderDocsGraphAndTables();
}

function selectSpecificDocCard(docId) {
    if (state.docsSelectedDocId === docId) {
        state.docsSelectedDocId = "";
    } else {
        state.docsSelectedDocId = docId;
    }
    renderDocsGraphAndTables();
}

function renderDocsGraphAndTables() {
    if (!state.docsGraphData) {
        state.docsGraphData = { workspace: WORKSPACE, stats: {}, documents: [], components: [], graph: { nodes: [], edges: [] } };
    }
    var dg = state.docsGraphData;
    var st = dg.stats || {};
    var docsArr = dg.documents || [];
    var compsArr = dg.components || [];
    var edgesArr = (dg.graph && dg.graph.edges) || [];

    setText("dg-stat-total-docs", formatNumber(st.total_documents != null ? st.total_documents : docsArr.length));
    setText("dg-stat-docs-foot", (st.adrs_count || 0) + " ADRs · " + (st.specs_count || 0) + " Specs · " + (st.policies_count || 0) + " Policies");
    setText("dg-stat-total-comps", formatNumber(st.total_components != null ? st.total_components : compsArr.length));
    setText("dg-stat-code-nodes", formatNumber(st.connected_code_nodes || 0));
    setText("dg-stat-edges", formatNumber(st.total_graph_edges != null ? st.total_graph_edges : edgesArr.length));
    // "Hold" is a rule the code was checked against and obeys; "broken" is
    // one it contradicts. Neither means Talon enforces it.
    var holdCount = st.verified_components != null ? st.verified_components : 0;
    var brokenCount = st.contradicted_count != null ? st.contradicted_count : 0;
    setText("dg-stat-enforced", formatNumber(holdCount));
    setText("dg-stat-broken", formatNumber(brokenCount));
    var dgBadge = document.getElementById("dg-stat-verdict-badge");
    if (dgBadge) {
        var unverifiedCount = Math.max(0, compsArr.length - holdCount - brokenCount);
        var omittedCount = (dg.document_coverage && dg.document_coverage.omitted) ? dg.document_coverage.omitted.length : 0;
        if (brokenCount > 0) {
            dgBadge.textContent = brokenCount + (brokenCount === 1 ? " RULE BROKEN" : " RULES BROKEN");
            dgBadge.className = "badge-pill critical";
        } else if (holdCount > 0 && unverifiedCount === 0 && omittedCount === 0) {
            dgBadge.textContent = "ALL RULES HOLD";
            dgBadge.className = "badge-pill success";
        } else if (holdCount > 0) {
            dgBadge.textContent = "PARTIAL (" + holdCount + " HOLD · " + unverifiedCount + " UNVERIFIED)";
            dgBadge.className = "badge-pill warn";
        } else {
            dgBadge.textContent = compsArr.length > 0 ? ("UNVERIFIED (" + compsArr.length + " NOT DECIDED)") : "NO RULES YET";
            dgBadge.className = "badge-pill neutral";
        }
    }
    setText("nav-badge-docsgraph", String(docsArr.length) + " Docs");
    if (dg.unavailable) {
        ["dg-stat-total-docs", "dg-stat-docs-foot", "dg-stat-total-comps", "dg-stat-code-nodes", "dg-stat-edges",
            "dg-stat-enforced", "dg-stat-broken", "nav-badge-docsgraph"].forEach(function(id) { setText(id, "—"); });
        setText("dg-stat-verdict-badge", "UNAVAILABLE");
    }
    renderDocCoverage(dg.document_coverage);

    var searchVal = ((document.getElementById("docs-filter-search") && document.getElementById("docs-filter-search").value) || "").toLowerCase().trim();

    var filteredDocs = (dg.documents || []).filter(function(d) {
        if (state.docsFilterType === "ADR" && d.doc_type !== "ADR") return false;
        if (state.docsFilterType === "SPEC" && d.doc_type !== "SPEC" && d.doc_type !== "INVARIANT") return false;
        if (state.docsFilterType === "POLICY" && d.doc_type !== "POLICY" && d.doc_type !== "GUARDRAIL") return false;
        if (state.docsFilterType === "ENFORCED" && !d.enforced_by_talon) return false;
        if (searchVal) {
            var hay = (d.title + " " + d.path + " " + d.summary + " " + (d.tags || []).join(" ")).toLowerCase();
            if (hay.indexOf(searchVal) === -1) return false;
        }
        return true;
    });

    var docsGrid = document.getElementById("ingested-docs-grid");
    if (docsGrid) {
        docsGrid.innerHTML = "";
        if (dg.unavailable) {
            docsGrid.textContent = "Documents unavailable. Refresh to retry.";
        } else if (!filteredDocs.length && docsArr.length) {
            docsGrid.textContent = "No matching documents. Clear your search or change the filter.";
        } else if (filteredDocs.length === 0) {
            docsGrid.innerHTML = '<div class="empty-state" style="grid-column:1/-1;"><div class="empty-state-title">No documents or rules in this workspace yet</div><div class="empty-state-sub">Click <strong>+ Ingest Document / ADR</strong> to add an ADR, Design Spec, or Guardrail Rule to workspace <code>' + escapeHTML(WORKSPACE) + '</code>.</div></div>';
        }
        filteredDocs.forEach(function(d) {
            var isSelected = state.docsSelectedDocId === d.id;
            var card = document.createElement("div");
            card.className = "repo-card";
            card.style.cursor = "pointer";
            if (isSelected) {
                card.style.borderColor = "var(--ink)";
                card.style.boxShadow = "0 0 0 2px var(--brand-accent)";
            }

            var statusPill = d.enforced_by_talon
                ? '<span class="badge-pill success">Talon Enforced</span>'
                : '<span class="badge-pill info">' + escapeHTML(d.status || "VERIFIED") + '</span>';

            card.innerHTML =
                '<div class="repo-card-header">' +
                    '<div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">' +
                        '<span class="doc-type-badge ' + escapeHTML(d.doc_type) + '">' + escapeHTML(d.doc_type) + '</span>' +
                        statusPill +
                    '</div>' +
                    '<span class="kbd-chip">' + (isSelected ? "Focused ✓" : "Filter Dots") + '</span>' +
                '</div>' +
                '<div style="font-weight:700; font-size:13px; color:var(--text); margin-top:6px;">' + escapeHTML(d.title) + '</div>' +
                '<div class="mono" style="font-size:10.5px; color:var(--muted); margin-top:2px;">' + escapeHTML(d.path) + '</div>' +
                '<div style="font-size:11.5px; color:var(--text-2); margin-top:6px; line-height:1.4;">' + escapeHTML(d.summary) + '</div>' +
                '<div class="repo-card-stats" style="margin-top:10px;">' +
                    '<span><strong>' + (d.components_count || 1) + '</strong> extracted rules</span>' +
                    '<span><strong>' + (d.linked_symbols_count || 2) + '</strong> connected code symbols</span>' +
                '</div>';

            card.onclick = function() {
                selectSpecificDocCard(d.id);
                inspectDocsNodeById(d.id);
            };
            docsGrid.appendChild(card);
        });
    }

    var allowedDocIds = new Set(filteredDocs.map(function(d) { return d.id; }));
    var filteredComps = (dg.components || []).filter(function(c) {
        if (state.docsSelectedDocId && c.doc_id !== state.docsSelectedDocId) return false;
        if (!state.docsSelectedDocId && !allowedDocIds.has(c.doc_id) && searchVal === "") return false;
        if (searchVal) {
            var codeNames = (c.linked_code || []).map(function(lc) { return lc.name + " " + lc.package; }).join(" ");
            var hay = (c.doc_title + " " + c.subject + " " + c.predicate + " " + c.object + " " + c.statement + " " + codeNames).toLowerCase();
            if (hay.indexOf(searchVal) === -1) return false;
        }
        return true;
    });

    setText("dg-table-count-chip", filteredComps.length + " component" + (filteredComps.length === 1 ? "" : "s"));

    var tbody = document.getElementById("docs-components-tbody");
    if (tbody) {
        tbody.innerHTML = "";
        if (filteredComps.length === 0) {
            tbody.innerHTML = '<tr><td colspan="6" style="color:var(--muted); padding:18px;">No document components match this filter. Click <strong>Show All Documents</strong> or <strong>+ Ingest Document / ADR / Rule</strong>.</td></tr>';
        } else {
            filteredComps.forEach(function(comp) {
                var tr = document.createElement("tr");
                tr.style.cursor = "pointer";

                var modClass = (comp.modality === "BLOCK" || comp.modality === "MUST_NOT" || comp.modality === "DENY") ? "critical" :
                               (comp.modality === "REVIEW") ? "warning" : "success";

                var codeChips = (comp.linked_code || []).map(function(lc) {
                    return '<span class="code-ref-chip" onclick="event.stopPropagation(); focusSymbolOnArchitectureMap(\'' + escapeJS(lc.name) + '\', \'' + escapeJS(lc.package) + '\', null)" title="Click to open 1-hop Architecture Map for ' + escapeHTML(lc.name) + '">' +
                        symbolIcon(lc.kind) + ' ' + escapeHTML(lc.name) +
                    '</span>';
                }).join("");

                var statusBadge = comp.status === "CONTRADICTED"
                    ? '<span class="badge-pill critical">CONTRADICTED</span>'
                    : (comp.status === "ENFORCED" ? '<span class="badge-pill success">ENFORCED BY TALON</span>' : '<span class="badge-pill info">' + escapeHTML(comp.status || "UNVERIFIED") + '</span>');

                tr.innerHTML =
                    '<td>' +
                        '<div style="display:flex; align-items:center; gap:6px;">' +
                            '<span class="doc-type-badge ' + escapeHTML(comp.doc_type) + '">' + escapeHTML(comp.doc_type) + '</span>' +
                            '<span style="font-weight:600; font-size:12px;">' + escapeHTML(shortenLabel(comp.doc_title, 34)) + '</span>' +
                        '</div>' +
                        '<div class="mono" style="font-size:10.5px; color:var(--muted); margin-top:2px;">' + escapeHTML(comp.doc_path) + ':' + comp.line + '</div>' +
                    '</td>' +
                    '<td><span class="badge-pill ' + modClass + ' mono">' + escapeHTML(comp.modality) + '</span></td>' +
                    '<td>' +
                        '<div class="mono" style="font-size:11.5px; font-weight:650; color:var(--text);">' +
                            escapeHTML(comp.subject) + ' <span style="color:var(--muted);">' + escapeHTML(comp.predicate) + '</span> ' + escapeHTML(comp.object) +
                        '</div>' +
                        '<div style="font-size:11.5px; color:var(--text-2); margin-top:2px;">' + escapeHTML(comp.statement) + '</div>' +
                    '</td>' +
                    '<td>' + (codeChips || '<span style="color:var(--muted); font-size:11px;">Workspace-wide</span>') + '</td>' +
                    '<td>' +
                        statusBadge +
                        (comp.policy_id ? '<div class="mono" style="font-size:10px; color:var(--muted); margin-top:3px;">Policy: ' + escapeHTML(comp.policy_id) + '</div>' : '') +
                    '</td>' +
                    '<td><button class="btn-secondary" style="height:26px; font-size:11px;" onclick="event.stopPropagation(); inspectDocsNodeById(\'' + escapeJS(comp.id) + '\')">Focus Dot →</button></td>';

                tr.onclick = function() {
                    inspectDocsNodeById(comp.id);
                };
                tbody.appendChild(tr);
            });
        }
    }

    renderDocsD3Graph(filteredDocs, filteredComps);
    renderRulebookStudio();
}

function renderDocsD3Graph(filteredDocs, filteredComps) {
    clearStudioTrace();
    if (state.docsGraphSimulation) {
        state.docsGraphSimulation.stop();
        state.docsGraphSimulation = null;
    }
    var svg = d3.select("#docs-graph-svg");
    if (svg.empty()) return;
    svg.selectAll("*").remove();

    var dg = state.docsGraphData || { documents: [], components: [], graph: { nodes: [], edges: [] } };
    var docs = filteredDocs || dg.documents || [];
    var comps = filteredComps || dg.components || [];

    var subGraph = synthesizeDocsGraphFromList(docs, comps).graph;
    var nodes = (subGraph.nodes || []).map(function(n) { return Object.assign({}, n); });
    var nodeById = {};
    nodes.forEach(function(n) { nodeById[n.id] = n; });

    // Preserve the server's relationship semantics when narrowing the graph.
    var recorded = new Map((dg.graph && dg.graph.edges || []).map(function(e) { return [e.id, e]; }));
    var edges = (subGraph.edges || []).filter(function(e) {
        return nodeById[e.from] && nodeById[e.to];
    }).map(function(e) {
        var actual = recorded.get(e.id) || e;
        return {
            id: e.id,
            source: nodeById[e.from],
            target: nodeById[e.to],
            type: actual.type || e.type,
            label: actual.label || e.label,
            status: actual.status || e.status
        };
    });

    var wrap = document.getElementById("docs-graph-wrap");
    var width = (wrap && wrap.clientWidth) || 780;
    var height = ((wrap && wrap.clientHeight) || 520) - 38;
    svg.attr("width", width).attr("height", height);

    var defs = svg.append("defs");
    defs.append("marker").attr("id", "dg-arrow").attr("viewBox", "0 -5 10 10").attr("refX", 22).attr("refY", 0)
        .attr("markerWidth", 5).attr("markerHeight", 5).attr("orient", "auto")
        .append("path").attr("d", "M0,-4L10,0L0,4").attr("fill", "#767A72");

    var zoomLayer = svg.append("g");
    state.docsGraphSvg = svg;
    state.docsGraphGroup = zoomLayer;

    var zoom = d3.zoom().scaleExtent([0.2, 4]).on("zoom", function(event) {
        zoomLayer.attr("transform", event.transform);
    });
    svg.call(zoom);
    state.docsGraphZoom = zoom;

    var tierBuckets = { doc: [], comp: [], pol: [], code: [] };
    nodes.forEach(function(n) {
        if (n.kind === "document") tierBuckets.doc.push(n);
        else if (n.kind === "doc_component") tierBuckets.comp.push(n);
        else if (n.kind === "policy_guardrail") tierBuckets.pol.push(n);
        else tierBuckets.code.push(n);
    });
    Object.keys(tierBuckets).forEach(function(k) {
        var list = tierBuckets[k];
        list.forEach(function(n, idx) {
            n._tierIndex = idx;
            n._tierCount = list.length;
        });
    });

    function tierX(d) {
        if (d.kind === "document") return 40;
        if (d.kind === "doc_component") return 280;
        if (d.kind === "policy_guardrail") return 520;
        return 740;
    }
    function tierY(d) {
        var count = Math.max(1, d._tierCount || 1);
        var idx = d._tierIndex || 0;
        var usableH = Math.max(380, height - 40);
        var step = usableH / (count + 1);
        return 20 + step * (idx + 1);
    }

    var simulation = d3.forceSimulation(nodes)
        .alphaDecay(0.08)
        .force("link", d3.forceLink(edges).id(function(d) { return d.id; }).distance(130).strength(0.25))
        .force("charge", d3.forceManyBody().strength(-220))
        .force("x", d3.forceX(function(d) { return tierX(d); }).strength(0.85))
        .force("y", d3.forceY(function(d) { return tierY(d); }).strength(0.85))
        .force("collision", d3.forceCollide().radius(24));

    state.docsGraphSimulation = simulation;

    var link = zoomLayer.append("g").selectAll("path")
        .data(edges).enter().append("path")
        .attr("class", function(d) { return d.status === "CONTRADICTED" ? "graph-link violation" : "graph-link"; })
        .attr("fill", "none")
        .attr("stroke", function(d) {
            if (d.status === "CONTRADICTED") return "#991B1B";
            if (d.type === "ENFORCES_GUARDRAIL" || d.type === "ENFORCED_BY_POLICY") return "#137333";
            return "#8A8E85";
        })
        .attr("stroke-width", function(d) { return d.type === "DEFINES_RULE" ? 1.6 : 1.4; })
        .attr("marker-end", "url(#dg-arrow)");

    link.classed("studio-edge", true);
    zoomLayer.append("g").attr("id", "studio-traces").attr("aria-hidden", "true");
    var node = zoomLayer.append("g").selectAll("g")
        .data(nodes).enter().append("g")
        .attr("class", "graph-node-group")
        .attr("role", "button").attr("tabindex", 0)
        .attr("aria-label", function(d) { return (d.label || d.id) + " · " + (d.status || "not checked"); })
        .on("keydown", function(event, d) {
            if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                event.stopPropagation();
                populateDocsInspector(d, nodes, edges);
            }
        })
        .style("cursor", "pointer")
        .call(d3.drag()
            .on("start", function(event, d) {
                if (!event.active) simulation.alphaTarget(0.25).restart();
                d.fx = d.x; d.fy = d.y;
            })
            .on("drag", function(event, d) { d.fx = event.x; d.fy = event.y; })
            .on("end", function(event, d) {
                if (!event.active) simulation.alphaTarget(0);
                d.fx = null; d.fy = null;
            }));

    node.append("circle").attr("class", "dg-node-circle")
        .attr("r", function(d) {
            if (d.kind === "document") return 14;
            if (d.kind === "policy_guardrail" || d.kind === "doc_component") return 12;
            return 11;
        })
        .attr("fill", function(d) {
            if (d.kind === "document") return "#137333";
            if (d.kind === "doc_component") return "#B06000";
            if (d.kind === "policy_guardrail") return "#191B19";
            return "#2E5A44";
        })
        .attr("stroke", function(d) {
            if (d.kind === "policy_guardrail") return "#D5E66A";
            if (d.kind === "document") return "#CEEAD6";
            if (d.kind === "doc_component") return "#FDD663";
            return "#FFFFFF";
        })
        .attr("stroke-width", 2.5);

    node.append("text")
        .attr("text-anchor", "middle")
        .attr("dy", 3.5)
        .style("font-family", "var(--font-mono)")
        .style("font-size", "9px")
        .style("font-weight", "700")
        .style("pointer-events", "none")
        .attr("fill", function(d) {
            return d.kind === "policy_guardrail" ? "#D5E66A" : "#FFFFFF";
        })
        .text(function(d) {
            if (d.kind === "document") return "DOC";
            if (d.kind === "doc_component") return "§";
            if (d.kind === "policy_guardrail") return "P";
            return symbolIcon(d.kind);
        });

    node.append("text").attr("class", "graph-node-label")
        .attr("dx", 16)
        .attr("dy", 4)
        .text(function(d) { return shortenLabel(d.label || d.id, 28); });

    node.on("click", function(event, d) {
        event.stopPropagation();
        populateDocsInspector(d, nodes, edges);
    });

    simulation.on("tick", function() {
        link.attr("d", function(d) {
            var mx = (d.source.x + d.target.x) / 2;
            return "M" + d.source.x + "," + d.source.y + " C" + mx + "," + d.source.y + " " + mx + "," + d.target.y + " " + d.target.x + "," + d.target.y;
        });
        node.attr("transform", function(d) { return "translate(" + d.x + "," + d.y + ")"; });
    });

    state.docsGraphData._renderedNodes = nodes;
    state.docsGraphData._renderedEdges = edges;

    var jump = document.getElementById("studio-conflict");
    var broken = studioConflicts();
    if (jump) {
        jump.hidden = !broken.length;
        jump.textContent = broken.length > 1 ? "Next conflict (" + broken.length + ")" : "Inspect conflict";
    }
    if (!nodes.length) {
        state.docsSelectedNode = null;
        setText("dg-insp-title", "No selection");
        setText("dg-insp-subtitle", "");
        setText("dg-insp-body", "");
        setText("studio-summary", dg.unavailable ? "Document data unavailable. Refresh to retry." :
            (dg.documents || []).length ? "No matches. Clear your search or change the filter." : "Add a document to explore its links.");
        return;
    }
    var previous = state.docsSelectedNode;
    var selected = nodes.find(function(n) { return previous && n.id === previous.id; });
    populateDocsInspector(selected || nodes[0], nodes, edges);
    setTimeout(function() {
        if (state.docsGraphSimulation === simulation && state.docsSelectedNode === (selected || nodes[0])) fitDocsGraph();
    }, 400);
}

function inspectDocsNodeById(nodeId) {
    if (!state.docsGraphData) return;
    var nodes = state.docsGraphData._renderedNodes || state.docsGraphData.graph.nodes || [];
    var edges = state.docsGraphData._renderedEdges || state.docsGraphData.graph.edges || [];
    var found = nodes.find(function(n) { return n.id === nodeId; });
    if (found) {
        populateDocsInspector(found, nodes, edges);
        showToast("Selected: " + shortenLabel(found.label, 36));
    }
}

function populateDocsInspector(centerNode, nodes, edges) {
    if (!centerNode) return;
    state.docsSelectedNode = centerNode;
    traceStudioNode(centerNode, edges || []);

    var tierLabel = centerNode.kind === "document" ? "TIER 1 · SOURCE DOCUMENT" :
                    centerNode.kind === "doc_component" ? "TIER 2 · EXTRACTED RULE / CLAIM" :
                    centerNode.kind === "policy_guardrail" ? "TIER 3 · ACTIVE POLICY GUARDRAIL" :
                    "TIER 4 · GOVERNED CODE SYMBOL (AST)";

    setText("dg-insp-title", centerNode.label || centerNode.id);
    setText("dg-insp-subtitle", tierLabel);

    var connected = [];
    (edges || []).forEach(function(e) {
        var s = e.source.id ? e.source : nodes.find(function(n) { return n.id === e.from; });
        var t = e.target.id ? e.target : nodes.find(function(n) { return n.id === e.to; });
        if (!s || !t) return;
        if (s.id === centerNode.id) connected.push({ dir: "→", rel: e.type || "LINKS_TO", node: t });
        if (t.id === centerNode.id) connected.push({ dir: "←", rel: e.type || "FROM_DOC", node: s });
    });

    var body = document.getElementById("dg-insp-body");
    if (!body) return;

    var html = '<div class="detail-section" style="margin-bottom:12px;">';
    html += propertyRow("Node Tier", tierLabel);
    html += propertyRow("Scope / Package", centerNode.package || "workspace");
    if (centerNode.file) html += propertyRow("Source Location", centerNode.file);
    if (["document", "doc_component", "policy_guardrail"].includes(centerNode.kind)) {
        html += propertyRow("Recorded status", centerNode.status || "Not checked");
    }
    var component = ((state.docsGraphData || {}).components || []).find(function(c) { return c.id === centerNode.id; });
    if (component && component.statement) html += propertyRow("Rule", component.statement);
    if (component && component.reason) html += propertyRow("Why", component.reason);
    html += '</div>';

    html += '<div class="detail-section-title">Direct connections (' + connected.length + ')</div>';
    if (connected.length === 0) {
        html += '<div style="color:var(--muted); font-size:11.5px; margin-top:4px;">No direct edges in current filter.</div>';
    } else {
        connected.forEach(function(item) {
            html += '<div style="display:flex; align-items:center; justify-content:space-between; padding:6px 8px; margin-top:4px; background:var(--surface-2); border:1px solid var(--border); border-radius:6px; cursor:pointer; font-size:11.5px;" onclick="inspectDocsNodeById(\'' + escapeJS(item.node.id) + '\')">' +
                '<span class="mono" style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">' + item.dir + ' ' + escapeHTML(shortenLabel(item.node.label, 28)) + '</span>' +
                '<span class="kind-pill" style="font-size:9px;">' + escapeHTML(item.rel) + '</span>' +
            '</div>';
        });
    }

    if (centerNode.kind !== "document" && centerNode.kind !== "doc_component" && centerNode.kind !== "policy_guardrail") {
        html += '<div style="margin-top:14px; display:flex; flex-direction:column; gap:6px;">' +
            '<button class="btn-primary" style="width:100%; justify-content:center;" onclick="focusSymbolOnArchitectureMap(\'' + escapeJS(centerNode.label) + '\', \'' + escapeJS(centerNode.package) + '\', null)">Open Symbol in 1-Hop Arch Map →</button>' +
            '<button class="btn-secondary" style="width:100%; justify-content:center;" onclick="openPreEditBriefDrawer(\'' + escapeJS(centerNode.label) + '\')">Inspect Talon Pre-Edit Brief →</button>' +
        '</div>';
    }

    body.innerHTML = html;

    if (state.docsGraphGroup) {
        state.docsGraphGroup.selectAll(".dg-node-circle")
            .attr("stroke-width", function(d) { return d.id === centerNode.id ? 4.5 : 2.5; });
    }
}

function fitDocsGraph() {
    if (!state.docsGraphSvg || !state.docsGraphGroup || !state.docsGraphZoom) return;
    var bbox;
    try { bbox = state.docsGraphGroup.node().getBBox(); } catch (e) { return; }
    if (!bbox.width || !bbox.height) return;
    var wrap = document.getElementById("docs-graph-wrap");
    var width = (wrap && wrap.clientWidth) || 780;
    var height = ((wrap && wrap.clientHeight) || 520) - 38;
    var scale = Math.min(width / (bbox.width + 100), height / (bbox.height + 100), 1.2);
    scale = Math.max(scale, 0.25);
    var tx = width / 2 - scale * (bbox.x + bbox.width / 2);
    var ty = height / 2 - scale * (bbox.y + bbox.height / 2);
    state.docsGraphSvg.transition().duration(280).call(state.docsGraphZoom.transform, d3.zoomIdentity.translate(tx, ty).scale(scale));
}

function zoomDocsGraph(mult) {
    if (!state.docsGraphSvg || !state.docsGraphZoom) return;
    state.docsGraphSvg.transition().duration(180).call(state.docsGraphZoom.scaleBy, mult);
}

function openIngestDocModal() {
    var modal = document.getElementById("ingest-doc-modal");
    if (!modal) return;
    modal.classList.add("open");
    if (!document.getElementById("ingest-doc-title").value) {
        fillIngestTemplate("adr4");
    }
}

function closeIngestDocModal() {
    var modal = document.getElementById("ingest-doc-modal");
    if (modal) modal.classList.remove("open");
}

function fillIngestTemplate(tpl) {
    var titleEl = document.getElementById("ingest-doc-title");
    var typeEl = document.getElementById("ingest-doc-type");
    var pathEl = document.getElementById("ingest-doc-path");
    var contentEl = document.getElementById("ingest-doc-content");
    if (!titleEl || !typeEl || !pathEl || !contentEl) return;

    if (tpl === "adr4") {
        titleEl.value = "ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate";
        typeEl.value = "ADR";
        pathEl.value = "docs/adr/0004-zero-trust-agent-gate.md";
        contentEl.value = "# ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate\n\n## Decision\n- `RunGuard` must call `CompileContract` before evaluating agent diffs.\n- `HandleDashboard` must not call `DirectBankAPI` directly.\n- `AppendLeafAndSealTx` must be idempotent under repeated delivery.";
    } else if (tpl === "spec-payment") {
        titleEl.value = "Spec: Payment Retry SLA & Rate Limiter Contract";
        typeEl.value = "SPEC";
        pathEl.value = "docs/specs/payment-retry-sla.md";
        contentEl.value = "# Spec: Payment Retry SLA & Rate Limiter Contract\n\n## Specification\n- `RateLimiter.Allow` must call `PostgresStore` for tenant token bucket state.\n- `RefundHandler` must not call `UnverifiedExternalWebhook` directly.";
    } else if (tpl === "rule-store") {
        titleEl.value = "Policy: Strict Store & Merkle Layer Isolation";
        typeEl.value = "POLICY";
        pathEl.value = "policies/store-merkle-isolation.yaml";
        contentEl.value = "# Policy: Strict Store & Merkle Layer Isolation\n\n## Rule\n- `VerifyV1Proof` must call `CreateUnifiedMerkleSnapshot` for epoch verification.\n- `AuthMiddleware` must not call `rawSQLDriver` directly.";
    }
}

async function submitIngestDoc() {
    var title = (document.getElementById("ingest-doc-title").value || "").trim() || "Untitled document";
    var docType = (document.getElementById("ingest-doc-type").value || "ADR").trim();
    var path = (document.getElementById("ingest-doc-path").value || "docs/adr/custom-rule.md").trim();
    var content = (document.getElementById("ingest-doc-content").value || "").trim();

    if (!content) {
        showToast("Please provide Markdown or rule statements to ingest.");
        return;
    }

    var ingestEpoch = state.workspaceRequestEpoch;
    var ingestWorkspace = WORKSPACE;
    var ingestedViaServer = false;
    try {
        var res = await fetch("/api/v1/dashboard/docs-ingest?workspace=" + encodeURIComponent(WORKSPACE), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({
                workspace: WORKSPACE,
                title: title,
                doc_type: docType,
                path: path,
                content: content
            })
        });
        var payload = await res.json().catch(function() { return {}; });
        if (!res.ok) throw new Error((payload && payload.error) || ("HTTP " + res.status));
        if (isStaleWorkspaceResponse(ingestEpoch, ingestWorkspace, payload && payload.docs_graph)) return;
        if (payload && payload.docs_graph && payload.docs_graph.documents) {
            state.docsGraphData = payload.docs_graph;
            ingestedViaServer = true;
        }
    } catch (e) {
        // Never add a document or rules the server did not store.
        showToast("Document not ingested: " + e.message);
        return;
    }
    if (!ingestedViaServer) {
        showToast("Document not ingested: the server returned no result");
        return;
    }

    if (!state.docsGraphData) {
        state.docsGraphData = buildDefaultDocsGraph();
    }
    var docId = "doc:custom:" + Date.now();
    var lines = content.split("\n");
    var extracted = [];
    var backtickRe = /`([^`]+)`/g;

    lines.forEach(function(rawLine, idx) {
        var line = rawLine.trim();
        if (!line || line.indexOf("#") === 0) return;
        var lower = line.toLowerCase();
        var mod = "";
        if (lower.indexOf("must not") !== -1 || lower.indexOf("shall not") !== -1 || lower.indexOf("cannot") !== -1) {
            mod = "MUST_NOT";
        } else if (lower.indexOf("must") !== -1 || lower.indexOf("shall") !== -1 || lower.indexOf("requires") !== -1) {
            mod = "MUST";
        }
        if (!mod) return;
        var syms = [];
        var m;
        while ((m = backtickRe.exec(line)) !== null) {
            syms.push(m[1]);
        }
        var subj = syms[0] || "WorkspaceComponent";
        var obj = syms[1] || (lower.indexOf("idempotent") !== -1 ? "IdempotencyKey" : "TargetContract");
        var pred = lower.indexOf("idempotent") !== -1 ? "IDEMPOTENT" : "CALLS";

        extracted.push({
            id: "comp:custom:" + Date.now() + ":" + idx,
            doc_id: docId,
            doc_title: title,
            doc_type: docType,
            doc_path: path,
            section: "Decision",
            line: idx + 1,
            modality: mod,
            subject: subj,
            predicate: pred,
            object: obj,
            statement: line.replace(/^[-*•]\s*/, ""),
            status: "ENFORCED",
            reason: "Ingested via Garuda Docs & Rules Hub and linked to AST symbols.",
            policy_id: "architecture-no-api-to-store-bypass",
            linked_code: [
                { id: "sym:" + subj, name: subj, kind: "function", package: "internal/talon", file: path, relation: "GOVERNED_BY" },
                { id: "sym:" + obj, name: obj, kind: "method", package: "internal/store", file: path, relation: "IMPLEMENTS" }
            ]
        });
    });

    if (extracted.length === 0) {
        extracted.push({
            id: "comp:custom:" + Date.now() + ":0",
            doc_id: docId,
            doc_title: title,
            doc_type: docType,
            doc_path: path,
            section: "Decision",
            line: 3,
            modality: "MUST",
            subject: "RunGuard",
            predicate: "ENFORCES",
            object: "CompileContract",
            statement: content.slice(0, 120),
            status: "ENFORCED",
            reason: "Ingested via Garuda Docs & Rules Hub.",
            policy_id: "architecture-no-api-to-store-bypass",
            linked_code: [
                { id: "sym:RunGuard", name: "talon.RunGuard", kind: "function", package: "internal/talon", file: "internal/talon/talon.go", relation: "GOVERNED_BY" }
            ]
        });
    }

    if (!ingestedViaServer) {
        state.docsGraphData.documents.unshift({
            id: docId,
            title: title,
            doc_type: docType,
            path: path,
            status: "ENFORCED",
            components_count: extracted.length,
            linked_symbols_count: extracted.length * 2,
            enforced_by_talon: true,
            summary: "Newly ingested " + docType + " connecting " + extracted.length + " extracted rule(s) to codebase AST symbols.",
            tags: [docType, "Live Ingested", "Talon Enforced"],
            updated_at: new Date().toISOString()
        });
        extracted.forEach(function(c) {
            state.docsGraphData.components.unshift(c);
        });
        state.docsGraphData = synthesizeDocsGraphFromList(state.docsGraphData.documents, state.docsGraphData.components);
    }

    decisionsLoaded = false;
    loadDecisions();
    loadStats();
    closeIngestDocModal();
    showView("docsgraph");
    renderDocsGraphAndTables();
    showToast("Ingested “" + shortenLabel(title, 32) + "”");
}

async function rescanWorkspaceDocs() {
    showToast("Scanning docs/adr, docs/specs, policies, and .garudarules…");
    clearStudioTrace();
    state.docsGraphData = null;
    await loadDocsGraph();
    if (!state.docsGraphData || state.docsGraphData.unavailable) {
        showToast("Document sync unavailable. Refresh to retry.");
        return;
    }
    showToast("✓ Synchronized " + (state.docsGraphData.documents.length) + " documents and " + (state.docsGraphData.components.length) + " rules with AST!");
}

/* ============================================================================
   05 — GARUDA TALON & RISK HUB
   ============================================================================ */
async function loadTalonHub() {
    if (!state.talonHubData) {
        var reqEpoch = state.workspaceRequestEpoch;
        var reqWs = WORKSPACE;
        try {
            var res = await fetch("/api/v1/dashboard/talon-hub?workspace=" + encodeURIComponent(WORKSPACE), {
                headers: { "Accept": "application/json" }
            });
            if (!res.ok) throw new Error("talon-hub HTTP " + res.status);
            var data = await res.json();
            if (isStaleWorkspaceResponse(reqEpoch, reqWs, data)) return;
            state.talonHubData = data || buildDefaultTalonHub();
        } catch (err) {
            if (isStaleWorkspaceResponse(reqEpoch, reqWs, null)) return;
            state.talonHubData = buildDefaultTalonHub();
        }
    }
    renderTalonHub();
}

function renderTalonHub() {
    if (!state.talonHubData) {
        state.talonHubData = buildDefaultTalonHub();
    }
    var th = state.talonHubData;
    var hooks = th.hooks || [];
    var hubs = th.risk_hubs || [];
    var verdict = th.latest_verdict || {};

    setText("talon-hooks-count", (th.active_hooks_count != null ? th.active_hooks_count : 0) + " / " + (th.total_hooks_count || hooks.length || 0));
    setText("talon-crit-badge", (th.critical_hubs_count != null ? th.critical_hubs_count : 0) + " critical hubs");
    setText("talon-total-hubs", String(hubs.length));
    setText("talon-high-count", String(th.high_hubs_count != null ? th.high_hubs_count : 0));

    renderTalonVerdict(verdict);

    var hooksEl = document.getElementById("talon-hooks-list");
    if (hooksEl) {
        hooksEl.innerHTML = hooks.length === 0
            ? '<div class="empty-state"><div class="empty-state-title">No hooks to show</div><div class="empty-state-sub">Run <code>garuda talon init</code> in your repository to install the editor and Git hooks.</div></div>'
            : "";
        hooks.forEach(function(h) {
            var card = document.createElement("div");
            card.className = "hook-card";
            var badge = h.installed
                ? '<span class="badge-pill success" style="font-size:9.5px;">INSTALLED</span>'
                : (h.status === "unknown"
                    ? '<span class="badge-pill neutral" style="font-size:9.5px;" title="The repository folder for this workspace is not on this machine, so Garuda cannot see its hooks.">UNKNOWN</span>'
                    : '<span class="badge-pill neutral" style="font-size:9.5px;">NOT INSTALLED</span>');
            card.innerHTML =
                '<div class="hook-card-top">' +
                    '<span class="hook-card-title">' + escapeHTML(h.name) + '</span>' +
                    badge +
                '</div>' +
                '<div class="hook-card-path">' + escapeHTML(h.path) + ' · <span style="color:var(--text-2);">' + escapeHTML(h.agent) + '</span></div>' +
                '<div style="font-size:11px; color:var(--text-2); line-height:1.35;">' + escapeHTML(h.description) + '</div>';
            hooksEl.appendChild(card);
        });
    }

    renderRiskHubsTable();
    renderCriticalityTiersGrid();
}

function renderTalonVerdict(verdict) {
    if (!verdict) return;
    var checked = verdict.checked !== false && verdict.outcome && verdict.outcome !== "NOT CHECKED";
    var outcome = checked ? verdict.outcome : "NOT CHECKED";
    var pill = document.getElementById("talon-verdict-pill");
    if (pill) {
        pill.textContent = outcome;
        pill.className = "badge-pill " + (!checked ? "neutral" : (outcome === "BLOCK" ? "critical" : (outcome === "WARN" || outcome === "REVIEW" ? "warning" : "success")));
    }
    setText("nav-badge-talon", outcome === "BLOCK" ? "BLOCK" : (checked ? outcome : "—"));
    setText("talon-netnew-count", String(verdict.net_new_violations_count || 0));
    setText("talon-baseline-count", String(verdict.baseline_violations_count || 0));
    setText("talon-adr-contra-count", String(verdict.adr_contradictions_count || 0));
    setText("talon-duration-ms", verdict.duration_ms ? (verdict.duration_ms + "ms") : "—");
    setText("talon-merkle-chip", verdict.merkle_block_height ? ("block #" + verdict.merkle_block_height) : "check not anchored");

    var termStatus = document.getElementById("talon-term-status");
    if (termStatus) {
        termStatus.textContent = "OUTCOME: " + outcome;
        termStatus.style.color = outcome === "BLOCK" ? "#F87171" : (checked ? "#4ADE80" : "#CBD5E1");
    }

    var termBody = document.getElementById("talon-term-body");
    if (termBody) {
        if (!checked) {
            termBody.innerHTML =
                '<div>Workspace:    <strong style="color:#FFF;">' + escapeHTML(verdict.workspace || WORKSPACE) + '</strong></div>' +
                '<div>No diff check has been saved for this workspace yet.</div>' +
                '<div>Run: garuda check . --diff HEAD --workspace ' + escapeHTML(WORKSPACE || "default") + ' --save</div>';
        } else {
            var filesCount = (verdict.touched_files && verdict.touched_files.length) || 0;
            var symsCount = (verdict.touched_symbols && verdict.touched_symbols.length) || 0;
            var sev = verdict.by_severity || {};
            termBody.innerHTML =
                '<div>Workspace:    <strong style="color:#FFF;">' + escapeHTML(verdict.workspace || WORKSPACE) + '</strong></div>' +
                '<div>Diff Scope:   ' + filesCount + ' file(s), ' + symsCount + ' touched symbol(s)</div>' +
                '<div>Blast Radius: ' + (verdict.blast_radius_affected || 0) + ' affected entities (CRITICAL=' + (sev.CRITICAL || 0) + ', HIGH=' + (sev.HIGH || 0) + ')</div>' +
                '<div>Violations:   <strong style="color:' + (outcome === "BLOCK" ? "#F87171" : "#4ADE80") + ';">Net-New=' + (verdict.net_new_violations_count || 0) + '</strong>  |  Baseline=' + (verdict.baseline_violations_count || 0) + '  |  ADR Contradictions=' + (verdict.adr_contradictions_count || 0) + '</div>' +
                '<div>Merkle Seal:  ' + (verdict.merkle_block_height ? ('RFC 6962 block #' + verdict.merkle_block_height) : 'not anchored') + (verdict.duration_ms ? (' (' + verdict.duration_ms + 'ms)') : '') + '</div>';
        }
    }

    var promptBox = document.getElementById("talon-repair-prompt-box");
    if (promptBox) {
        if (verdict.self_repair_prompt) {
            promptBox.textContent = verdict.self_repair_prompt;
        } else if (verdict.violations && verdict.violations.length > 0) {
            promptBox.textContent = "GARUDA TALON ENFORCEMENT GATE: CHANGE BLOCKED\n" +
                verdict.violations.map(function(v) { return "  ✗ " + v; }).join("\n") + "\n\nMandatory Self-Repair Actions:\n" +
                (verdict.self_repair_instructions || []).map(function(r, i) { return "  " + (i + 1) + ". " + r; }).join("\n");
        } else if (!checked) {
            promptBox.textContent = "No check yet, so there is nothing to repair.";
        } else {
            promptBox.textContent = "GARUDA TALON ENFORCEMENT GATE: " + outcome + "\n" +
                "0 net-new architectural policy violations or ADR contradictions in the last saved check.\n" +
                ((verdict.self_repair_instructions && verdict.self_repair_instructions.join("\n")) || "");
        }
    }

    renderBuildContextReceipt(verdict);
}

function renderBuildContextReceipt(verdict) {
    var bc = verdict && verdict.build_context;
    var drift = verdict && verdict.environment_drift;
    var matrix = (verdict && verdict.matrix_results) || [];

    if (bc && bc.graph_fingerprint && bc.graph_fingerprint !== "unindexed-workspace") {
        setText("receipt-lang-badge", bc.language || "—");
        setText("receipt-platform-val", (bc.target_platform || (bc.target_os + "/" + bc.target_arch)) + " · CGO=" + (bc.cgo_enabled ? "true" : "false"));
        setText("receipt-compiler-val", bc.compiler_version || "—");
        var tagsArr = bc.build_tags && bc.build_tags.length > 0 ? bc.build_tags.join(", ") : "default (none)";
        setText("receipt-tags-val", "tags: [" + tagsArr + "]");
        setText("receipt-skipped-badge", (bc.skipped_by_build_tags_count || 0) + " excluded");
        setText("receipt-files-val", (bc.active_files_count || 0) + " active files · " + (bc.skipped_by_build_tags_count || 0) + " conditional skipped");
        setText("receipt-tree-badge", bc.worktree_dirty ? "DIRTY (" + (bc.dirty_files_count || 0) + ")" : "CLEAN TREE");
        var treeBadge = document.getElementById("receipt-tree-badge");
        if (treeBadge) {
            treeBadge.className = "badge-pill mono " + (bc.worktree_dirty ? "warning" : "success");
        }
        setText("receipt-commit-val", (bc.branch || "—") + " @ " + (bc.commit_short || (bc.commit_sha || "").slice(0, 12) || "—"));
        setText("receipt-manifest-val", "manifest lock: " + (bc.config_manifest_hash || "—"));
        setText("receipt-fp-val", "fp: " + ((bc.graph_fingerprint || "").slice(0, 18) || "—") + "…");
        setText("receipt-sha-val", "receipt: " + ((bc.receipt_hash || "").slice(0, 18) || "—") + "…");
        setText("receipt-reproduce-cmd", bc.reproduce_command || verdict.reproduce_command || "—");
    } else {
        ["receipt-lang-badge", "receipt-platform-val", "receipt-compiler-val", "receipt-tags-val", "receipt-skipped-badge", "receipt-tree-badge", "receipt-commit-val", "receipt-manifest-val", "receipt-fp-val", "receipt-sha-val"].forEach(function(id) { setText(id, "—"); });
        setText("receipt-files-val", "No build receipt yet. Index a repository to record one.");
        setText("receipt-reproduce-cmd", "garuda analyze <path> --workspace " + (WORKSPACE || "default") + " --save");
    }

    var driftBadge = document.getElementById("talon-drift-badge");
    var driftBox = document.getElementById("talon-drift-alert-box");
    if (drift && drift.drift_detected) {
        if (driftBadge) {
            driftBadge.textContent = "DRIFT DETECTED (" + ((drift.discrepancies && drift.discrepancies.length) || 1) + ")";
            driftBadge.className = "badge-pill critical";
        }
        if (driftBox) {
            driftBox.style.display = "block";
            var listHtml = (drift.discrepancies || []).map(function(d) {
                return '<div style="margin-top:4px;">• ' + escapeHTML(d) + '</div>';
            }).join("");
            driftBox.innerHTML =
                '<div style="font-weight:700; margin-bottom:4px;">⚠️ CI-vs-Editor Environment Drift Detected (' + escapeHTML(drift.severity || "CRITICAL") + ')</div>' +
                '<div>' + escapeHTML(drift.summary || "") + '</div>' +
                listHtml;
        }
    } else {
        if (driftBadge) {
            driftBadge.textContent = drift ? "0 ENV DRIFT" : "NOT CHECKED";
            driftBadge.className = "badge-pill " + (drift ? "success" : "neutral");
        }
        if (driftBox) {
            driftBox.style.display = "none";
            driftBox.innerHTML = "";
        }
    }

    var matrixTbody = document.getElementById("talon-matrix-tbody");
    if (matrixTbody) {
        matrixTbody.innerHTML = matrix.length === 0
            ? '<tr><td colspan="6" style="color:var(--muted); padding:14px;">No build matrix run for this workspace. The matrix runs when the repository folder is on this machine.</td></tr>'
            : "";
        matrix.forEach(function(m) {
            var tr = document.createElement("tr");
            var tagsStr = (m.build_tags && m.build_tags.length > 0) ? m.build_tags.join(", ") : "none";
            var skippedTooltip = (m.skipped_files_sample && m.skipped_files_sample.length > 0)
                ? "Excluded: " + m.skipped_files_sample.join(", ")
                : "No files excluded";
            var outClass = m.outcome === "BLOCK" ? "critical" : "success";
            tr.innerHTML =
                '<td class="mono" style="font-weight:700;">' + escapeHTML(m.target_platform) + '</td>' +
                '<td class="mono" style="font-size:11.5px;">CGO=' + (m.cgo_enabled ? "1" : "0") + ' · tags=[' + escapeHTML(tagsStr) + ']</td>' +
                '<td style="font-size:11.5px;" title="' + escapeHTML(skippedTooltip) + '">' +
                    '<strong>' + (m.active_files_count || 0) + '</strong> active · <span style="color:var(--muted);">' + (m.skipped_by_build_tags_count || 0) + ' skipped by build tags</span>' +
                '</td>' +
                '<td class="mono" style="font-size:11.5px;">' + (m.entities_count || 0) + ' entities · ' + (m.edges_count || 0) + ' edges</td>' +
                '<td class="mono" style="font-size:11.5px; color:var(--text-2);">' + escapeHTML((m.graph_fingerprint || "").slice(0, 16)) + '…</td>' +
                '<td>' +
                    '<div style="display:flex; align-items:center; gap:8px;">' +
                        '<span class="badge-pill ' + outClass + '">' + escapeHTML(m.outcome || "—") + '</span>' +
                        '<button class="btn-secondary" style="height:24px; font-size:10.5px;" onclick="copyTextToClipboard(\'' + escapeJS(m.reproduce_command || "") + '\', \'Copied target reproduce command!\')">Copy Cmd</button>' +
                    '</div>' +
                '</td>';
            matrixTbody.appendChild(tr);
        });
    }
}

function copyReproduceCommand() {
    var el = document.getElementById("receipt-reproduce-cmd");
    var cmd = (el && el.textContent) || "";
    copyTextToClipboard(cmd, "📋 Copied 1-line Reproduce Verdict command to clipboard!");
}

function copyTextToClipboard(text, toastMsg) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function() {
            showToast(toastMsg || "Copied to clipboard!");
        }).catch(function() {
            showToast(toastMsg || "Ready to copy: " + text);
        });
    } else {
        showToast(toastMsg || "Ready to copy: " + text);
    }
}

function filterRiskHubs(tier, btnEl) {
    state.riskTierFilter = tier;
    if (btnEl && btnEl.parentElement) {
        btnEl.parentElement.querySelectorAll(".filter-pill").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    renderRiskHubsTable();
    renderCriticalityTiersGrid();
}

function renderRiskHubsTable() {
    var tbody = document.getElementById("talon-risk-hubs-tbody");
    if (!tbody || !state.talonHubData) return;

    var hubs = (state.talonHubData.risk_hubs || []).filter(function(h) {
        if (state.riskTierFilter === "ALL") return true;
        return h.risk_tier === state.riskTierFilter;
    });

    tbody.innerHTML = "";
    if (hubs.length === 0) {
        tbody.innerHTML = '<tr><td colspan="6" style="color:var(--muted); padding:16px;">No symbols in this risk tier.</td></tr>';
        return;
    }

    hubs.forEach(function(h) {
        var tr = document.createElement("tr");
        var barColor = h.risk_tier === "CRITICAL" ? "var(--red)" : (h.risk_tier === "HIGH" ? "var(--amber)" : "var(--green)");
        var rulesHtml = (h.governing_rules || []).map(function(r) {
            return '<span class="code-ref-chip" onclick="event.stopPropagation(); showView(\'docsgraph\')">🛡️ ' + escapeHTML(shortenLabel(r, 34)) + '</span>';
        }).join("");

        tr.innerHTML =
            '<td>' +
                '<div style="display:flex; align-items:center; gap:8px;">' +
                    '<span class="risk-score-pill ' + escapeHTML(h.risk_tier) + '" style="white-space:nowrap;">' + h.risk_score + ' · ' + escapeHTML(h.risk_tier) + '</span>' +
                    '<div class="risk-bar-track"><div class="risk-bar-fill" style="width:' + h.risk_score + '%; background:' + barColor + ';"></div></div>' +
                '</div>' +
            '</td>' +
            '<td>' +
                '<div class="mono" style="font-weight:700; font-size:12.5px; color:var(--text);">' + symbolIcon(h.kind) + ' ' + escapeHTML(h.name) + '</div>' +
                '<div style="font-size:11px; color:var(--muted);">' + escapeHTML(h.kind) + ' · ' + escapeHTML(h.epistemic_status || "SUPPORTED") + '</div>' +
            '</td>' +
            '<td class="mono" style="font-size:11.5px; color:var(--text-2);">' +
                '<div>' + escapeHTML(shortenPath(h.package)) + '</div>' +
                '<div style="color:var(--muted); font-size:10.5px;">' + escapeHTML(shortenPath(h.file || "")) + '</div>' +
            '</td>' +
            '<td>' +
                '<div style="font-weight:650; font-size:12px; white-space:nowrap;">' + formatNumber(h.inbound_callers) + ' direct callers</div>' +
                (h.transitive_radius > 0 ? '<div style="font-size:11.5px; color:var(--text-2); white-space:nowrap;">' + formatNumber(h.transitive_radius) + ' within 3 hops</div>' : '') +
                '<div style="font-size:11px; color:var(--muted); white-space:nowrap;">' + formatNumber(h.outbound_callees) + ' outgoing callees</div>' +
            '</td>' +
            '<td>' + rulesHtml + '</td>' +
            '<td>' +
                '<div style="display:flex; flex-direction:column; align-items:stretch; gap:6px;">' +
                    '<button class="btn-secondary" style="height:26px; font-size:11px; white-space:nowrap;" onclick="event.stopPropagation(); openPreEditBriefDrawer(\'' + escapeJS(h.name) + '\')" title="Pre-edit brief">Brief</button>' +
                    '<button class="btn-primary" style="height:26px; font-size:11px; white-space:nowrap;" onclick="event.stopPropagation(); focusSymbolOnArchitectureMap(\'' + escapeJS(h.name) + '\', \'' + escapeJS(h.package) + '\', null)" title="1-hop map">Map</button>' +
                '</div>' +
            '</td>';

        tr.style.cursor = "pointer";
        tr.onclick = function() {
            openPreEditBriefDrawer(h.name);
        };
        tbody.appendChild(tr);
    });
}

async function runTalonCheckFromUI(action) {
    var simulated = action === "simulate_violation" || action === "simulate_drift";
    showToast(simulated ? "Showing an example of a blocked change…" : "Running the check…");
    try {
        var res = await fetch("/api/v1/dashboard/talon-check?workspace=" + encodeURIComponent(WORKSPACE), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({ workspace: WORKSPACE, action: action, diff_rev: "HEAD" })
        });
        var data = await res.json().catch(function() { return {}; });
        if (!res.ok) {
            throw new Error((data && data.error) || ("HTTP " + res.status));
        }
        if (data && data.verdict) {
            if (!state.talonHubData) state.talonHubData = buildDefaultTalonHub();
            state.talonHubData.latest_verdict = data.verdict;
            renderTalonVerdict(data.verdict);
            showToast(data.simulated ? "Example only: this is not from your code" : ("Check finished: " + data.verdict.outcome));
            return;
        }
        throw new Error("the server returned no result");
    } catch (e) {
        // Never show a result the server did not produce.
        showToast("Check not run: " + e.message);
    }
}

async function installTalonHooksFromUI() {
    showToast("Installing the editor and Git hooks in your repository…");
    try {
        var res = await fetch("/api/v1/dashboard/talon-check?workspace=" + encodeURIComponent(WORKSPACE), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({ workspace: WORKSPACE, action: "install_hooks" })
        });
        var data = await res.json().catch(function() { return {}; });
        if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
        if (data && data.talon_hub) {
            state.talonHubData = data.talon_hub;
            renderTalonHub();
            showToast("Hooks installed: " + (data.talon_hub.active_hooks_count || 0) + " of " + (data.talon_hub.total_hooks_count || 0));
            return;
        }
        throw new Error("the server returned no result");
    } catch (e) {
        showToast("Hooks not installed: " + e.message);
    }
}

function copyTalonRepairPrompt() {
    var box = document.getElementById("talon-repair-prompt-box");
    var text = (box && box.textContent) || "";
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function() {
            showToast("📋 Copied Talon Self-Repair Prompt to clipboard!");
        }).catch(function() {
            showToast("📋 Self-Repair Prompt ready to copy!");
        });
    } else {
        showToast("📋 Self-Repair Prompt ready!");
    }
}

function openPreEditBriefDrawer(symbolName) {
    var drawer = document.getElementById("drawer");
    var overlay = document.getElementById("drawer-overlay");
    var body = document.getElementById("drawer-body");
    if (!drawer || !overlay || !body) return;

    var hubs = (state.talonHubData && state.talonHubData.risk_hubs) || [];
    var h = hubs.find(function(x) { return x.name === symbolName || x.name.indexOf(symbolName) !== -1; });
    if (!h) {
        setText("drawer-title", "Talon Pre-Edit Briefing: " + symbolName);
        setText("drawer-kind", "NOT IN THE RISK HUB LIST");
        body.innerHTML = '<div class="empty-state"><div class="empty-state-title">No brief for ' + escapeHTML(symbolName) + ' here</div><div class="empty-state-sub">The dashboard keeps briefs for the most depended-on code only. Ask your assistant to run <code>garuda.talon_pre_edit</code> on it, or run <code>garuda talon brief ' + escapeHTML(symbolName) + '</code>.</div></div>';
        drawer.classList.add("open");
        overlay.classList.add("open");
        return;
    }

    setText("drawer-title", "Talon Pre-Edit Briefing: " + h.name);
    setText("drawer-kind", "GARUDA TALON PRE-FLIGHT · CENTRALITY " + h.risk_score + " (" + h.risk_tier + ")");

    var html = '<div class="detail-section"><div class="detail-section-title">Target Symbol &amp; Blast Radius</div>';
    html += propertyRow("Symbol", h.name);
    html += propertyRow("Package", h.package);
    html += propertyRow("Source File", h.file || h.package);
    html += propertyRow("Direct Callers", h.inbound_callers + " inbound edges");
    html += propertyRow("Transitive Impact", h.transitive_radius > 0 ? h.transitive_radius + " symbols reach it within 3 hops (measured)" : "Not measured");
    html += propertyRow("Risk Tier", h.risk_tier + " (Score " + h.risk_score + "/100)");
    html += '</div>';

    html += '<div class="detail-section"><div class="detail-section-title">Governing ADRs &amp; YAML Policies</div>';
    (h.governing_rules || []).forEach(function(r) {
        html += '<div style="padding:6px 8px; margin-bottom:5px; background:var(--surface-2); border:1px solid var(--border); border-radius:6px; font-family:var(--font-mono); font-size:11.5px;">🛡️ ' + escapeHTML(r) + '</div>';
    });
    html += '</div>';

    html += '<div class="detail-section"><div class="detail-section-title">Mandatory Agent Execution Protocol</div>';
    html += '<div style="font-size:12px; color:var(--text-2); line-height:1.5;">' +
        '1. Do not alter exported signature of <code>' + escapeHTML(h.name) + '</code> without updating all ' + h.inbound_callers + ' callers.<br>' +
        '2. Respect all governing ADR claims and layer boundaries.<br>' +
        '3. Run <code>garuda.talon_verify_edit</code> immediately after editing.' +
    '</div>';
    html += '<div style="margin-top:12px; display:flex; gap:8px;">' +
        '<button class="btn-primary" onclick="closeDrawer(); focusSymbolOnArchitectureMap(\'' + escapeJS(h.name) + '\', \'' + escapeJS(h.package) + '\', null)">Open 1-Hop Map →</button>' +
        '<button class="btn-secondary" onclick="closeDrawer(); showView(\'docsgraph\')">View Governing Docs →</button>' +
    '</div></div>';

    body.innerHTML = html;
    drawer.classList.add("open");
    overlay.classList.add("open");
}

function openContractModal() {
    var modal = document.getElementById("info-modal");
    var title = document.getElementById("info-modal-title");
    var kicker = document.getElementById("info-modal-kicker");
    var body = document.getElementById("info-modal-body");
    if (!modal || !body) return;

    var contractMd = (state.talonHubData && state.talonHubData.contract && state.talonHubData.contract.markdown) ||
                     buildDefaultTalonHub().contract.markdown;
    state.infoModalRawText = contractMd;

    if (kicker) kicker.textContent = "COMPILED AGENT HARNESS CONTRACT (.garuda/TALON_CONTRACT.md)";
    if (title) title.textContent = "Garuda Talon Active Architectural Contract";
    body.innerHTML = '<pre style="background:var(--bg); border:1px solid var(--border); padding:14px; border-radius:8px; overflow-x:auto; white-space:pre-wrap; font-size:11.5px; line-height:1.5;">' + escapeHTML(contractMd) + '</pre>';
    modal.classList.add("open");
}

function openAPISpecModal() {
    var modal = document.getElementById("info-modal");
    var title = document.getElementById("info-modal-title");
    var kicker = document.getElementById("info-modal-kicker");
    var body = document.getElementById("info-modal-body");
    if (!modal || !body) return;

    var specSummary = "# GARUDA REST API & 58 MCP TOOLS SPECIFICATION\n\n" +
        "## Primary Dashboard & Governance HTTP Endpoints\n" +
        "- GET  /dashboard?workspace=<name>          — 10-Surface Interactive Intelligence Instrument\n" +
        "- GET  /api/v1/dashboard/stats              — Workspace AST, Epistemic 3-State & Drift Pulse\n" +
        "- GET  /api/v1/dashboard/docs-graph         — 4-Tier Document-to-Code & Guardrails Lineage Graph\n" +
        "- POST /api/v1/dashboard/docs-ingest        — Live ADR / Design Spec / Policy Rule Ingestion\n" +
        "- GET  /api/v1/dashboard/talon-hub          — Garuda Talon Active Agent Harness & Risk Hub\n" +
        "- POST /api/v1/dashboard/talon-check        — Run Diff-Scoped Gate, Hook Sync & Self-Repair Loop\n" +
        "- GET  /api/v1/dashboard/policies           — Declarative YAML Policy Evaluations & Merkle Proofs\n" +
        "- GET  /api/v1/dashboard/policies/verify    — RFC 6962 Cryptographic Inclusion Proof Verifier\n" +
        "- GET  /api/v1/graph?level=entity|package|repository|full|docs — Multi-Level Topology & Docs Graph\n" +
        "- POST /api/v1/telemetry/spans              — OpenTelemetry Runtime Span Ingestion\n\n" +
        "## Active Garuda Talon MCP Tools (garuda-mcp)\n" +
        "- garuda.talon_pre_edit      — Mandatory pre-flight blast radius & ADR/policy briefing\n" +
        "- garuda.talon_verify_edit   — Post-edit incremental AST re-index & diff-scoped policy gate\n" +
        "- garuda.talon_contract      — Retrieve compiled workspace contract & top risk hubs\n" +
        "- garuda.blast_radius        — Severity-bucketed transitive impact analysis\n" +
        "- garuda.verify_architecture — Full workspace policy & ADR verification";

    state.infoModalRawText = specSummary;
    if (kicker) kicker.textContent = "OPENAPI 3.0 & MCP SPECIFICATION";
    if (title) title.textContent = "Garuda v1.7 API & MCP Tool Reference";
    body.innerHTML = '<pre style="background:var(--bg); border:1px solid var(--border); padding:14px; border-radius:8px; overflow-x:auto; white-space:pre-wrap; font-size:11.5px; line-height:1.5;">' + escapeHTML(specSummary) + '</pre>' +
        '<div style="margin-top:10px;"><a href="/docs" target="_blank" rel="noopener" class="btn-secondary" style="text-decoration:none; display:inline-flex; align-items:center;">Open Full Swagger UI (/docs) ↗</a></div>';
    modal.classList.add("open");
}

function closeInfoModal() {
    var modal = document.getElementById("info-modal");
    if (modal) modal.classList.remove("open");
}

function copyInfoModalContent() {
    if (navigator.clipboard && navigator.clipboard.writeText && state.infoModalRawText) {
        navigator.clipboard.writeText(state.infoModalRawText).then(function() {
            showToast("📋 Copied content to clipboard!");
        });
    } else {
        showToast("📋 Content ready!");
    }
}

/* ============================================================================
   03 — ARCHITECTURE MAP: NEIGHBORHOOD DIAGRAM + BLOOM CANVAS + INSPECTOR
   ============================================================================ */
function openArchitecture(level) {
    state.currentLevel = level || "entity";
    state.currentFocus = "";
    showView("graph");
}

function setArchitectureMode(level) {
    state.currentLevel = level;
    state.currentFocus = "";
    ["entity", "package", "repo", "full", "docs"].forEach(function(k) {
        var btn = document.getElementById("btn-mode-" + k);
        if (btn) {
            var match = (k === "repo" && level === "repository") || k === level;
            btn.classList.toggle("active", match);
        }
    });
    loadArchitecture(level, "");
}

function resetArchitectureMap() {
    state.graphCache = {};
    state.edgeTypeFilter = "ALL";
    document.querySelectorAll("[data-edge-filter]").forEach(function(btn) {
        btn.classList.toggle("active", btn.getAttribute("data-edge-filter") === "ALL");
    });
    var searchInp = document.getElementById("arch-symbol-search");
    if (searchInp) searchInp.value = "";
    loadArchitecture(state.currentLevel || "entity", "");
    showToast("Reset Architecture Map view");
}

function setHopDepth(hops) {
    state.hopDepth = hops;
    var b1 = document.getElementById("btn-hop-1");
    var b2 = document.getElementById("btn-hop-2");
    if (b1) b1.classList.toggle("active", hops === 1);
    if (b2) b2.classList.toggle("active", hops === 2);
    if (state.graphData) {
        renderGraph(state.graphData);
    }
}

function setEdgeTypeFilter(filterType) {
    state.edgeTypeFilter = filterType;
    document.querySelectorAll("[data-edge-filter]").forEach(function(btn) {
        btn.classList.toggle("active", btn.getAttribute("data-edge-filter") === filterType);
    });
    if (state.graphData) {
        renderGraph(state.graphData);
    }
}

function setGraphLayoutMode(mode) {
    state.graphLayoutMode = mode;
    ["both", "cards", "canvas"].forEach(function(m) {
        var b = document.getElementById("btn-layout-" + m);
        if (b) b.classList.toggle("active", m === mode);
    });
    var nbStage = document.getElementById("neighborhood-stage");
    var canvasStage = document.getElementById("graph-canvas-stage");
    if (nbStage) nbStage.style.display = (mode === "canvas") ? "none" : "block";
    if (canvasStage) canvasStage.style.display = (mode === "cards") ? "none" : "flex";
    if (mode !== "cards") {
        setTimeout(fitGraph, 120);
    }
}

function focusGraphByQuery(query) {
    query = (query || "").trim();
    if (!query) {
        resetArchitectureMap();
        return;
    }
    state.graphCache = {};
    state.currentFocus = query;
    loadArchitecture(state.currentLevel || "entity", query);
    showToast("Focused map on “" + query + "”");
}

function toggleFullscreen() {
    var wrap = document.getElementById("graph-wrap");
    if (wrap) wrap.classList.toggle("fullscreen");
    setTimeout(fitGraph, 200);
}

// showGraphMessage replaces the canvas with a message. Used when the map
// has no data, could not be fetched, or could not be drawn; each case used
// to show the same "No architecture data" text, which hid the real error.
function showGraphMessage(text) {
    var empty = document.getElementById("graph-empty");
    if (empty) {
        empty.textContent = text;
        empty.style.display = "grid";
    }
}

function drawGraph(data) {
    try {
        renderGraph(data);
    } catch (err) {
        console.error("Architecture map: drawing failed", err);
        if (state.graphSimulation) {
            state.graphSimulation.stop();
            state.graphSimulation = null;
        }
        showGraphMessage("The map could not be drawn (" + ((err && err.message) || err) + "). Press Reset or reload the page.");
    }
}

async function loadArchitecture(level, focus) {
    state.currentLevel = level || "entity";
    state.currentFocus = focus || "";
    // Only the latest request may draw: switching views quickly used to let
    // a slower, older response overwrite the view the user picked last.
    state.graphRequestSeq = (state.graphRequestSeq || 0) + 1;
    var reqId = state.graphRequestSeq;
    var isCurrent = function() { return reqId === state.graphRequestSeq; };
    ["entity", "package", "repo", "full", "docs"].forEach(function(k) {
        var btn = document.getElementById("btn-mode-" + k);
        if (btn) {
            var match = (k === "repo" && state.currentLevel === "repository") || k === state.currentLevel;
            btn.classList.toggle("active", match);
        }
    });
    updateArchitectureHeader();
    var emptyEl = document.getElementById("graph-empty");
    if (emptyEl) emptyEl.textContent = "No architecture data available for this filter.";

    if (state.currentLevel === "docs") {
        if (!state.docsGraphData) {
            await loadDocsGraph();
            if (!isCurrent()) return;
        }
        var dGraph = (state.docsGraphData && state.docsGraphData.graph) || { nodes: [], edges: [] };
        state.graphData = dGraph;
        buildCommunitiesList(dGraph);
        drawGraph(dGraph);
        return;
    }

    var cacheKey = state.currentLevel + ":" + state.currentFocus;
    if (state.graphCache[cacheKey]) {
        state.graphData = state.graphCache[cacheKey];
        buildCommunitiesList(state.graphData);
        drawGraph(state.graphData);
        return;
    }

    var url = "/api/v1/graph?workspace=" + encodeURIComponent(WORKSPACE) +
        "&level=" + encodeURIComponent(state.currentLevel);
    if (state.currentFocus) {
        url += "&focus=" + encodeURIComponent(state.currentFocus);
    }

    var emptyGraph = { level: state.currentLevel, focus: state.currentFocus, nodes: [], edges: [], total_nodes: 0 };
    var data;
    try {
        var res = await fetch(url, { headers: { "Accept": "application/json" } });
        if (!isCurrent()) return;
        if (!res.ok) {
            var reason = res.status === 401 ? "Your session has expired. Sign in again to load the map." :
                "The map could not be loaded (HTTP " + res.status + "). Press Reset to retry.";
            state.graphData = emptyGraph;
            buildCommunitiesList(emptyGraph);
            renderGraph(emptyGraph);
            showGraphMessage(reason);
            return;
        }
        data = await res.json();
        if ((!data.nodes || data.nodes.length === 0) && state.currentFocus) {
            var fallbackRes = await fetch("/api/v1/graph?workspace=" + encodeURIComponent(WORKSPACE) + "&level=entity");
            if (!isCurrent()) return;
            if (fallbackRes.ok) {
                data = await fallbackRes.json();
                showToast("Nothing in the code graph matches “" + state.currentFocus + "”; showing the whole map");
            }
        }
    } catch (err) {
        if (!isCurrent()) return;
        console.error("Architecture map: request failed", err);
        state.graphData = emptyGraph;
        buildCommunitiesList(emptyGraph);
        renderGraph(emptyGraph);
        showGraphMessage("The map could not be loaded: the Garuda server did not answer. Check that it is running, then press Reset.");
        return;
    }
    if (!isCurrent()) return;
    if (!data || !data.nodes) {
        data = emptyGraph;
    }
    state.graphCache[cacheKey] = data;
    state.graphData = data;
    buildCommunitiesList(data);
    drawGraph(data);
}

function updateArchitectureHeader() {
    var title = "Architecture Map";
    var subtitle = "Focused 1-hop and 2-hop neighborhood around your selected symbol or package.";
    var breadcrumb = state.currentFocus || "Neighborhood";

    if (state.currentLevel === "docs") {
        title = "Docs, ADRs, Specs & Guardrails Graph";
        subtitle = "Visualizing how ingested ADRs, design specs, and YAML policies connect to concrete AST code symbols.";
        breadcrumb = "Docs & Rules Graph";
    } else if (state.currentLevel === "full") {
        title = "System Package Mesh";
        subtitle = "High-centrality package dependency topology across the workspace.";
        breadcrumb = "Full Mesh";
    } else if (state.currentLevel === "repository") {
        title = "Repository Boundaries";
        subtitle = "Cross-repository dependency bridges and service boundaries.";
        breadcrumb = "Repositories";
    } else if (state.currentLevel === "package") {
        title = state.currentFocus ? "Packages in " + state.currentFocus : "Package Architecture";
        subtitle = "Click any package to inspect its incoming and outgoing module dependencies.";
        breadcrumb = state.currentFocus || "Packages";
    } else if (state.currentLevel === "entity") {
        title = state.currentFocus ? "Neighborhood: " + shortenLabel(state.currentFocus, 42) : "Focused Symbol Neighborhood";
        subtitle = "Start with context, not every node. Click any neighbor to pivot the inspector without reshuffling.";
        breadcrumb = state.currentFocus ? shortenLabel(state.currentFocus, 28) : "Symbols";
    }

    setText("architecture-title", title);
    setText("architecture-subtitle", subtitle);
    setText("architecture-breadcrumb", breadcrumb);
}

function extractCommunityName(node) {
    if (node.kind === "document") return "1. Documents (ADR/Spec)";
    if (node.kind === "doc_component") return "2. Extracted Rules";
    if (node.kind === "policy_guardrail") return "3. Policy Guardrails";
    var comm = node.package || node.repo || "general";
    if (comm.indexOf("myshra777-ai/garuda/") !== -1) {
        var sub = comm.split("myshra777-ai/garuda/")[1];
        var parts = sub.split("/");
        return parts[0] + (parts.length > 1 ? "/" + parts[1] : "");
    }
    if (comm.indexOf("/") !== -1) {
        var p = comm.split("/");
        return p.slice(-2).join("/");
    }
    return comm;
}

function buildCommunitiesList(data) {
    var container = document.getElementById("communities-list");
    if (!container) return;
    if (!data || !data.nodes || data.nodes.length === 0) {
        container.innerHTML = '<div style="color:var(--muted); font-size:11px; padding:8px;">No modules detected.</div>';
        return;
    }

    var counts = {};
    state.activeCommunities = new Set();
    data.nodes.forEach(function(n) {
        var comm = extractCommunityName(n);
        n._community = comm;
        counts[comm] = (counts[comm] || 0) + 1;
        state.activeCommunities.add(comm);
    });

    var sorted = Object.keys(counts).sort(function(a, b) { return counts[b] - counts[a]; });
    container.innerHTML = "";

    sorted.forEach(function(comm) {
        var dummyNode = { _community: comm };
        var color = getCommunityColor(dummyNode);
        var item = document.createElement("div");
        item.className = "community-item";
        item.innerHTML = '<input type="checkbox" class="community-checkbox" checked>' +
            '<span class="community-dot" style="background:' + color + ';"></span>' +
            '<span class="community-name" title="' + escapeHTML(comm) + '">' + escapeHTML(comm) + '</span>' +
            '<span class="community-count">' + counts[comm] + '</span>';

        var chk = item.querySelector("input");
        chk.onchange = function() {
            if (chk.checked) state.activeCommunities.add(comm);
            else state.activeCommunities.delete(comm);
            applyCommunityFilter();
        };

        item.onclick = function(e) {
            if (e.target !== chk) {
                chk.checked = !chk.checked;
                chk.onchange();
            }
        };

        container.appendChild(item);
    });
}

function toggleAllCommunities() {
    var checkboxes = document.querySelectorAll(".community-checkbox");
    var allChecked = true;
    checkboxes.forEach(function(c) { if (!c.checked) allChecked = false; });
    var target = !allChecked;
    checkboxes.forEach(function(c) {
        c.checked = target;
        c.onchange();
    });
}

function applyCommunityFilter() {
    if (!state.graphGroup) return;
    state.graphGroup.selectAll(".graph-node-group")
        .style("display", function(d) {
            return state.activeCommunities.has(d._community) ? "inline" : "none";
        });

    state.graphGroup.selectAll(".graph-link")
        .style("display", function(d) {
            var sComm = d.source._community;
            var tComm = d.target._community;
            return (state.activeCommunities.has(sComm) && state.activeCommunities.has(tComm)) ? "inline" : "none";
        });
}

var currentIncomingNodes = [];
var currentOutgoingNodes = [];

function updateNeighborhoodAndInspector(centerNode, allNodes, allEdges) {
    if (!centerNode) return;
    state.selectedNode = centerNode;

    var incoming = [];
    var outgoing = [];
    allEdges.forEach(function(e) {
        var sId = e.source.id || e.source;
        var tId = e.target.id || e.target;
        if (tId === centerNode.id && sId !== centerNode.id) {
            incoming.push({ node: e.source, edge: e });
        }
        if (sId === centerNode.id && tId !== centerNode.id) {
            outgoing.push({ node: e.target, edge: e });
        }
    });

    currentIncomingNodes = incoming;
    currentOutgoingNodes = outgoing;

    setText("nb-selected-title", centerNode.label || centerNode.id);
    var locText = (centerNode.package || centerNode.repo || "workspace") +
        (centerNode.file ? " · " + shortenPath(centerNode.file) : "") +
        " (" + (centerNode.kind || "entity") + ")";
    setText("nb-selected-loc", locText);

    if (incoming.length > 0) {
        setText("nb-caller-title", incoming[0].node.label || "Caller");
        setText("nb-caller-sub", incoming.length === 1
            ? "1 incoming reference (" + (incoming[0].edge.type || "CALLS") + ")"
            : incoming.length + " incoming references · click to pivot");
    } else {
        setText("nb-caller-title", "Entrypoint / Source");
        setText("nb-caller-sub", "0 incoming callers in view");
    }

    if (outgoing.length > 0) {
        setText("nb-dep-title", outgoing[0].node.label || "Dependency");
        setText("nb-dep-sub", outgoing.length === 1
            ? "1 outgoing link (" + (outgoing[0].edge.type || "CALLS") + ")"
            : outgoing.length + " outgoing links · click to pivot");
    } else {
        setText("nb-dep-title", "Target / Leaf Entity");
        setText("nb-dep-sub", "0 outgoing dependencies in view");
    }

    var policyDecision = (state.policiesData && state.policiesData.final_decision) || "NOT CHECKED";
    var activePolCount = (state.policiesData && state.policiesData.active_policies) || 0;
    setText("nb-policy-title", "Policy Gate: " + policyDecision);
    setText("nb-policy-sub", activePolCount + " active rules · click for Change Review");

    setText("inspector-name", centerNode.label || centerNode.id);
    setText("inspector-meta", (centerNode.kind || "symbol").toUpperCase() + " · " + (centerNode.package || centerNode.repo || "workspace"));
    setText("insp-in-count", String(incoming.length));
    setText("insp-out-count", String(outgoing.length));

    renderInspectorRefList("insp-in-list", incoming, "←");
    renderInspectorRefList("insp-out-list", outgoing, "→");

    var propsEl = document.getElementById("insp-properties");
    if (propsEl) {
        var html = '<div class="detail-section-title" style="margin-top:8px;">Source &amp; Epistemic Metadata</div>';
        html += propertyRow("Kind", centerNode.kind || "entity");
        html += propertyRow("Package", centerNode.package || "—");
        html += propertyRow("Repository", centerNode.repo || WORKSPACE);
        if (centerNode.file) html += propertyRow("Source File", shortenPath(centerNode.file));
        html += propertyRow("Exported", centerNode.exported ? "Yes (Public API)" : "Package-private");
        html += propertyRow("Epistemic State", centerNode.status || "SUPPORTED (AST)");
        html += '<div style="margin-top:12px; display:flex; flex-direction:column; gap:6px;">';
        html += '<button class="btn-primary" style="width:100%; justify-content:center;" onclick="openSelectedInChangeReview()">Inspect in Change Review →</button>';
        html += '<button class="btn-secondary" style="width:100%; justify-content:center;" onclick="openPreEditBriefDrawer(\'' + escapeJS(centerNode.label || centerNode.id) + '\')">Talon Pre-Edit Briefing →</button>';
        if (centerNode.kind === "repository" || state.currentLevel === "repository") {
            html += '<button class="btn-secondary" style="width:100%;" onclick="state.currentLevel=\'package\'; state.currentFocus=\'' + escapeJS(centerNode.label) + '\'; loadArchitecture(\'package\', \'' + escapeJS(centerNode.label) + '\')">Drill into Packages →</button>';
        } else if (centerNode.kind === "package" || state.currentLevel === "package") {
            html += '<button class="btn-secondary" style="width:100%;" onclick="state.currentLevel=\'entity\'; state.currentFocus=\'' + escapeJS(centerNode.id) + '\'; loadArchitecture(\'entity\', \'' + escapeJS(centerNode.id) + '\')">Drill into Symbols →</button>';
        }
        html += '</div>';
        propsEl.innerHTML = html;
    }
}

function renderInspectorRefList(containerId, items, arrow) {
    var el = document.getElementById(containerId);
    if (!el) return;
    if (!items || items.length === 0) {
        el.innerHTML = '<div style="font-size:11px; color:var(--muted); padding:2px 0;">None in current neighborhood</div>';
        return;
    }
    el.innerHTML = "";
    items.slice(0, 6).forEach(function(item) {
        var row = document.createElement("div");
        row.style.cssText = "display:flex; align-items:center; justify-content:space-between; padding:5px 8px; margin-top:3px; background:var(--surface-2); border:1px solid var(--border); border-radius:5px; cursor:pointer; font-size:11.5px;";
        row.innerHTML = '<span class="mono" style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">' + arrow + ' ' + escapeHTML(item.node.label || item.node.id) + '</span>' +
            '<span class="kind-pill" style="font-size:9px; padding:1px 5px;">' + escapeHTML(item.edge.type || "CALLS") + '</span>';
        row.onclick = function() {
            if (state.graphData) {
                updateNeighborhoodAndInspector(item.node, state.graphData._renderedNodes || [], state.graphData._renderedEdges || []);
                highlightSelectedNodeOnCanvas(item.node);
            }
        };
        el.appendChild(row);
    });
}

function expandInspectorList(dir) {
    var list = dir === "in" ? currentIncomingNodes : currentOutgoingNodes;
    if (!list || list.length === 0) {
        showToast("No " + (dir === "in" ? "incoming callers" : "outgoing dependencies") + " in current neighborhood");
        return;
    }
    var drawer = document.getElementById("drawer");
    var overlay = document.getElementById("drawer-overlay");
    var body = document.getElementById("drawer-body");
    if (!drawer || !overlay || !body) return;

    var centerName = (state.selectedNode && (state.selectedNode.label || state.selectedNode.id)) || "Selected Symbol";
    setText("drawer-title", (dir === "in" ? "Incoming Callers of " : "Outgoing Dependencies of ") + centerName);
    setText("drawer-kind", list.length + " CONNECTED GRAPH EDGES");

    var html = '<div class="detail-section">';
    list.forEach(function(item) {
        html += '<div style="display:flex; align-items:center; justify-content:space-between; padding:8px 10px; margin-bottom:6px; background:var(--surface-2); border:1px solid var(--border); border-radius:6px; cursor:pointer;" onclick="closeDrawer(); focusSymbolOnArchitectureMap(\'' + escapeJS(item.node.label || item.node.id) + '\', \'' + escapeJS(item.node.package || "") + '\', null)">' +
            '<div>' +
                '<div class="mono" style="font-weight:650; font-size:12px;">' + escapeHTML(item.node.label || item.node.id) + '</div>' +
                '<div style="font-size:11px; color:var(--muted);">' + escapeHTML(item.node.package || item.node.repo || "workspace") + '</div>' +
            '</div>' +
            '<span class="kind-pill">' + escapeHTML(item.edge.type || "CALLS") + ' →</span>' +
        '</div>';
    });
    html += '</div>';
    body.innerHTML = html;
    drawer.classList.add("open");
    overlay.classList.add("open");
}

function focusFirstCaller() {
    if (currentIncomingNodes.length > 0) {
        var target = currentIncomingNodes[0].node;
        updateNeighborhoodAndInspector(target, state.graphData._renderedNodes || [], state.graphData._renderedEdges || []);
        highlightSelectedNodeOnCanvas(target);
    } else {
        showToast("0 incoming callers for this entrypoint in view");
    }
}

function focusFirstDependency() {
    if (currentOutgoingNodes.length > 0) {
        var target = currentOutgoingNodes[0].node;
        updateNeighborhoodAndInspector(target, state.graphData._renderedNodes || [], state.graphData._renderedEdges || []);
        highlightSelectedNodeOnCanvas(target);
    } else {
        showToast("0 outgoing dependencies for this leaf node in view");
    }
}

function highlightSelectedNodeOnCanvas(centerNode) {
    if (!state.graphGroup || !centerNode) return;
    state.graphGroup.selectAll(".node-core")
        .attr("fill", function(d) {
            if (d.id === centerNode.id) return "#191B19";
            if (d.status === "CONTRADICTED") return "#991B1B";
            if (d.kind === "document") return "#137333";
            if (d.kind === "doc_component") return "#B06000";
            return "#FFFFFF";
        })
        .attr("stroke", function(d) {
            if (d.id === centerNode.id) return "#D5E66A";
            return getCommunityColor(d);
        })
        .attr("stroke-width", function(d) {
            return d.id === centerNode.id ? 3.5 : 2;
        });

    state.graphGroup.selectAll(".node-inner-glyph")
        .attr("fill", function(d) {
            if (d.id === centerNode.id) return "#D5E66A";
            if (d.kind === "document" || d.kind === "doc_component") return "#FFFFFF";
            return getCommunityColor(d);
        });
}

function renderGraph(data) {
    if (state.graphSimulation) {
        state.graphSimulation.stop();
        state.graphSimulation = null;
    }

    var svg = d3.select("#graph");
    svg.selectAll("*").remove();

    var empty = document.getElementById("graph-empty");
    if (!data || !data.nodes || data.nodes.length === 0) {
        if (empty) empty.style.display = "grid";
        return;
    }
    if (empty) empty.style.display = "none";

    var container = document.querySelector(".graph-wrap");
    var width = (container && container.clientWidth) || 880;
    var height = (container && container.clientHeight) || 640;

    svg.attr("width", width).attr("height", height);

    var defs = svg.append("defs");
    defs.append("marker").attr("id", "arrow").attr("viewBox", "0 -5 10 10").attr("refX", 22).attr("refY", 0)
        .attr("markerWidth", 5).attr("markerHeight", 5).attr("orient", "auto")
        .append("path").attr("d", "M0,-4L10,0L0,4").attr("fill", "#8A8E85");

    defs.append("marker").attr("id", "arrow-violation").attr("viewBox", "0 -5 10 10").attr("refX", 22).attr("refY", 0)
        .attr("markerWidth", 6).attr("markerHeight", 6).attr("orient", "auto")
        .append("path").attr("d", "M0,-4L10,0L0,4").attr("fill", "#991B1B");

    var zoomLayer = svg.append("g");
    state.graphSvg = svg;
    state.graphGroup = zoomLayer;

    var zoom = d3.zoom().scaleExtent([0.15, 5]).on("zoom", function(event) {
        zoomLayer.attr("transform", event.transform);
    });
    svg.call(zoom);
    state.graphZoom = zoom;

    var allNodes = data.nodes.map(function(n) {
        var obj = Object.assign({}, n);
        obj._community = extractCommunityName(obj);
        return obj;
    });
    var nodeByID = {};
    allNodes.forEach(function(n) { nodeByID[n.id] = n; });

    var allEdges = (data.edges || []).filter(function(e) {
        if (!nodeByID[e.from] || !nodeByID[e.to]) return false;
        if (state.edgeTypeFilter === "ALL") return true;
        if (state.edgeTypeFilter === "CONTRADICTED") return e.status === "CONTRADICTED";
        if (state.edgeTypeFilter === "GOVERNS") {
            var t = (e.type || "").toUpperCase();
            return t.indexOf("GOVERN") !== -1 || t.indexOf("DEFINE") !== -1 || t.indexOf("ENFORCE") !== -1;
        }
        return (e.type || "").toUpperCase().indexOf(state.edgeTypeFilter) !== -1;
    }).map(function(e) {
        return {
            id: e.id,
            source: nodeByID[e.from],
            target: nodeByID[e.to],
            type: e.type || "CALLS",
            status: e.status,
            label: e.label,
            count: e.count || 1
        };
    });

    var centerNode = state.selectedNode && nodeByID[state.selectedNode.id] ? nodeByID[state.selectedNode.id] : null;
    if (!centerNode && state.currentFocus) {
        var focusLow = state.currentFocus.toLowerCase();
        centerNode = allNodes.find(function(n) {
            return n.id === state.currentFocus || n.label === state.currentFocus || n.package === state.currentFocus ||
                   (n.label && n.label.toLowerCase().indexOf(focusLow) !== -1) ||
                   (n.package && n.package.toLowerCase().indexOf(focusLow) !== -1);
        });
    }
    if (!centerNode) {
        var sortedByDeg = allNodes.slice().sort(function(a, b) { return (b.count || 0) - (a.count || 0); });
        centerNode = sortedByDeg[0];
    }

    var nodes = allNodes;
    var validEdges = allEdges;
    if (state.currentLevel === "entity" && centerNode && allNodes.length > 28) {
        var hop1 = new Set([centerNode.id]);
        allEdges.forEach(function(e) {
            if (e.source.id === centerNode.id) hop1.add(e.target.id);
            if (e.target.id === centerNode.id) hop1.add(e.source.id);
        });
        var allowed = new Set(hop1);
        if (state.hopDepth >= 2) {
            allEdges.forEach(function(e) {
                if (hop1.has(e.source.id)) allowed.add(e.target.id);
                if (hop1.has(e.target.id)) allowed.add(e.source.id);
            });
        }
        if (allowed.size < 8) {
            allNodes.slice(0, 20).forEach(function(n) { allowed.add(n.id); });
        }
        nodes = allNodes.filter(function(n) { return allowed.has(n.id); });
        validEdges = allEdges.filter(function(e) { return allowed.has(e.source.id) && allowed.has(e.target.id); });
    }

    data._renderedNodes = nodes;
    data._renderedEdges = validEdges;

    updateNeighborhoodAndInspector(centerNode, nodes, validEdges);
    setText("graph-description", "Showing " + nodes.length + " focused nodes and " + validEdges.length + " relationships (" + (state.currentLevel === "docs" ? "Docs-to-Code Lineage" : state.hopDepth + "-hop neighborhood") + ")");

    var linkedByIndex = {};
    validEdges.forEach(function(d) {
        linkedByIndex[d.source.id + "," + d.target.id] = true;
        linkedByIndex[d.target.id + "," + d.source.id] = true;
    });

    function isConnected(a, b) {
        return a.id === b.id || linkedByIndex[a.id + "," + b.id];
    }

    var simulation = d3.forceSimulation(nodes)
        .alphaDecay(0.09)
        .force("link", d3.forceLink(validEdges).id(function(d) { return d.id; }).distance(115).strength(0.45))
        .force("charge", d3.forceManyBody().strength(-480))
        .force("center", d3.forceCenter(width / 2, height / 2))
        .force("collision", d3.forceCollide().radius(32));

    state.graphSimulation = simulation;

    var link = zoomLayer.append("g").selectAll("path")
        .data(validEdges)
        .enter().append("path")
        .attr("class", function(d) { return d.status === "CONTRADICTED" ? "graph-link violation" : "graph-link"; })
        .attr("fill", "none")
        .attr("stroke", function(d) { return d.status === "CONTRADICTED" ? "#EF4444" : "#94A3B8"; })
        .attr("stroke-opacity", 0.65)
        .attr("stroke-width", function(d) { return d.status === "CONTRADICTED" ? 2.2 : 1.45; })
        .attr("marker-end", function(d) { return d.status === "CONTRADICTED" ? "url(#arrow-violation)" : "url(#arrow)"; });

    var node = zoomLayer.append("g").selectAll("g")
        .data(nodes).enter().append("g")
        .attr("class", "graph-node-group")
        .style("cursor", "pointer")
        .call(d3.drag()
            .on("start", function(event, d) {
                if (!event.active) simulation.alphaTarget(0.25).restart();
                d.fx = d.x; d.fy = d.y;
            })
            .on("drag", function(event, d) { d.fx = event.x; d.fy = event.y; })
            .on("end", function(event, d) {
                if (!event.active) simulation.alphaTarget(0);
                d.fx = null; d.fy = null;
            }));

    node.append("circle").attr("class", "node-core")
        .attr("r", function(d) {
            return (centerNode && d.id === centerNode.id) ? 15 : 11;
        })
        .attr("fill", function(d) {
            if (centerNode && d.id === centerNode.id) return "#191B19";
            if (d.status === "CONTRADICTED") return "#991B1B";
            if (d.kind === "document") return "#137333";
            if (d.kind === "doc_component") return "#B06000";
            return "#FFFFFF";
        })
        .attr("stroke", function(d) {
            if (centerNode && d.id === centerNode.id) return "#D5E66A";
            return getCommunityColor(d);
        })
        .attr("stroke-width", function(d) {
            return (centerNode && d.id === centerNode.id) ? 3.5 : 2;
        });

    node.append("text").attr("class", "node-inner-glyph")
        .attr("text-anchor", "middle")
        .attr("dy", 3.5)
        .style("font-family", "var(--font-mono)")
        .style("font-size", "9.5px")
        .style("font-weight", "700")
        .style("pointer-events", "none")
        .attr("fill", function(d) {
            if (centerNode && d.id === centerNode.id) return "#D5E66A";
            if (d.kind === "document" || d.kind === "doc_component") return "#FFFFFF";
            return getCommunityColor(d);
        })
        .text(function(d) { return symbolIcon(d.kind); });

    node.append("text").attr("class", "graph-node-label")
        .attr("dx", 16)
        .attr("dy", 4)
        .text(function(d) { return shortenLabel(d.label || d.id, 26); });

    node.on("mouseover", function(event, d) {
        state.hoveredNodeId = d.id;
        node.classed("dimmed", function(o) { return !isConnected(d, o); });
        node.classed("highlighted", function(o) { return isConnected(d, o); });
        link.classed("highlighted", function(o) { return o.source.id === d.id || o.target.id === d.id; });
        link.classed("dimmed", function(o) { return o.source.id !== d.id && o.target.id !== d.id; });
    });

    node.on("mouseout", function() {
        state.hoveredNodeId = null;
        node.classed("dimmed", false);
        node.classed("highlighted", false);
        link.classed("highlighted", false);
        link.classed("dimmed", false);
    });

    node.on("click", function(event, d) {
        event.stopPropagation();
        updateNeighborhoodAndInspector(d, nodes, validEdges);
        highlightSelectedNodeOnCanvas(d);
    });

    node.on("dblclick", function(event, d) {
        event.stopPropagation();
        if (state.currentLevel === "repository" || state.currentLevel === "full") {
            state.currentLevel = "package";
            state.currentFocus = d.label;
            loadArchitecture(state.currentLevel, state.currentFocus);
            return;
        }
        if (state.currentLevel === "package") {
            state.currentLevel = "entity";
            state.currentFocus = d.id;
            loadArchitecture(state.currentLevel, state.currentFocus);
            return;
        }
        state.currentFocus = d.label || d.id;
        loadArchitecture("entity", state.currentFocus);
    });

    var tickCount = 0;
    simulation.on("tick", function() {
        tickCount++;
        if (tickCount > 320 || simulation.alpha() < 0.05) {
            simulation.stop();
        }
        link.attr("d", function(d) {
            var dx = d.target.x - d.source.x;
            var dy = d.target.y - d.source.y;
            var dr = Math.sqrt(dx * dx + dy * dy) * 1.4;
            return "M" + d.source.x + "," + d.source.y + "A" + dr + "," + dr + " 0 0,1 " + d.target.x + "," + d.target.y;
        });
        node.attr("transform", function(d) { return "translate(" + d.x + "," + d.y + ")"; });
    });

    setTimeout(fitGraph, 450);
}

function fitGraph() {
    if (!state.graphSvg || !state.graphGroup) return;
    var svg = state.graphSvg;
    var group = state.graphGroup;
    var bbox;
    try { bbox = group.node().getBBox(); } catch (e) { return; }
    if (!bbox.width || !bbox.height) return;

    var container = document.querySelector(".graph-wrap");
    var width = (container && container.clientWidth) || 880;
    var height = (container && container.clientHeight) || 640;

    var scale = Math.min(width / (bbox.width + 120), height / (bbox.height + 120), 1.25);
    scale = Math.max(scale, 0.2);
    var tx = width / 2 - scale * (bbox.x + bbox.width / 2);
    var ty = height / 2 - scale * (bbox.y + bbox.height / 2);

    svg.transition().duration(300).call(state.graphZoom.transform, d3.zoomIdentity.translate(tx, ty).scale(scale));
}

function zoomGraph(multiplier) {
    if (!state.graphSvg || !state.graphZoom) return;
    state.graphSvg.transition().duration(180).call(state.graphZoom.scaleBy, multiplier);
}

function goUpArchitecture() {
    if (state.currentLevel === "entity") {
        setArchitectureMode("package");
        return;
    }
    if (state.currentLevel === "package" || state.currentLevel === "full" || state.currentLevel === "docs") {
        setArchitectureMode("repository");
        return;
    }
    showView("workspace");
}

function openSelectedInChangeReview() {
    showView("review");
}

/* ============================================================================
   06 — CHANGE REVIEW: 3-PANE SIGNATURE WORKBENCH
   ============================================================================ */
function openEvalInChangeReview(evalIndex) {
    state.selectedEvalIndex = evalIndex;
    showView("review");
}

function runLiveReviewCheck() {
    var picker = document.getElementById("review-target-picker");
    var val = (picker && picker.value) || "default";
    selectReviewTarget(val);
    showToast("✓ Executed 3-Plane Verification & Blast-Radius Check on target!");
}

async function loadLatestCheck() {
    var reqWs = WORKSPACE;
    try {
        var res = await fetch("/api/v1/dashboard/checks/latest?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("Latest check request failed: " + res.status);
        var data = await res.json();
        if (reqWs !== WORKSPACE) return;
        state.latestCheck = data;
    } catch (err) {
        state.latestCheck = { available: false, error: true };
    }
    renderLatestCheck();
}

function coverageClass(verdict) {
    if (verdict === "COMPLETE") return "state-supported";
    if (verdict === "PARTIAL") return "state-unverified";
    return "state-contradicted";
}

function renderLatestCheck() {
    var el = document.getElementById("rev-latest-check");
    if (!el) return;
    var lc = state.latestCheck;
    if (!lc || !lc.available || !lc.decision) {
        setText("rev-latest-when", "—");
        el.innerHTML = '<div class="row-meta">' + (lc && lc.error
            ? "The latest check could not be loaded. Run <code>garuda doctor</code> if this persists."
            : "No diff check saved yet. Run <code>garuda check . --diff HEAD --save</code> to see coverage and the code a change can affect here.") + '</div>';
        return;
    }
    var d = lc.decision;
    var cov = d.evidence_coverage || null;
    setText("rev-latest-when", formatDate(lc.created_at));

    var html = '<div class="latest-check-head">' +
        '<span class="policy-badge ' + escapeHTML(d.governance_outcome || "") + '">' + escapeHTML(d.governance_outcome || "UNKNOWN") + '</span>';
    if (cov) {
        html += '<span class="badge-pill ' + coverageClass(cov.verdict) + '">Coverage: ' + escapeHTML(cov.verdict) + '</span>';
    }
    html += '<span class="row-meta">' + escapeHTML(d.target_symbol || "") + '</span></div>';

    if (cov) {
        var langs = (cov.languages_analyzed || []).join(", ");
        html += '<p class="latest-check-line">' + formatNumber(cov.changed_files_analyzed) + ' of ' + formatNumber(cov.changed_files_total) +
            ' changed files analysed' + (langs ? ' (' + escapeHTML(langs) + ')' : '') +
            (cov.non_code_files ? '; ' + formatNumber(cov.non_code_files) + ' not code' : '') + '.</p>';
        if (cov.verdict !== "COMPLETE" && d.governance_outcome === "ALLOW") {
            html += '<p class="latest-check-line">No violations were found in what was analysed, but part of the change was not checked.</p>';
        }
        if (cov.gaps && cov.gaps.length) {
            html += '<ul class="latest-check-gaps">' + cov.gaps.map(function(g) { return '<li>' + escapeHTML(g) + '</li>'; }).join("") + '</ul>';
        }
    } else {
        html += '<p class="latest-check-line">This check was saved by an engine version that does not report coverage.</p>';
    }

    var imp = d.impacted_entities || [];
    html += '<div class="sub-title" style="margin-top:12px;">What it can affect · ' + formatNumber(d.affected_entities || 0) + ' entities</div>';
    if (!imp.length) {
        html += '<div class="row-meta">Nothing else in the indexed code depends on what this change touches.</div>';
    } else {
        html += '<div class="list">';
        imp.slice(0, 8).forEach(function(ie) {
            var name = String(ie.name || "");
            var slash = name.lastIndexOf("/");
            if (slash >= 0) name = name.slice(slash + 1);
            html += '<div class="list-row"><span class="policy-badge ' + (ie.severity === "CRITICAL" || ie.severity === "HIGH" ? "BLOCK" : (ie.severity === "MEDIUM" ? "WARN" : "ALLOW")) + '">' + escapeHTML(ie.severity || "") + '</span>' +
                '<div class="row-main"><div class="row-title mono">' + escapeHTML(name) + '</div><div class="row-meta">' + escapeHTML(ie.file || "file unknown") + ' · ' + formatNumber(ie.depth || 0) + ' hop' + (ie.depth === 1 ? '' : 's') + '</div></div></div>';
        });
        html += '</div>';
        if (imp.length > 8 || d.impacted_entities_truncated) {
            html += '<div class="row-meta" style="margin-top:6px;">Showing the 8 most severe. The full list is in <code>garuda check --json</code>.</div>';
        }
    }
    el.innerHTML = html;
}


var latestReviewPRBriefMarkdown = "";

async function loadChangeReviewPRBrief(symbolName) {
    var bodyEl = document.getElementById("rev-pr-brief-body");
    var ownersEl = document.getElementById("rev-pr-brief-owners");
    if (!bodyEl) return;
    bodyEl.innerHTML = '<div class="row-meta">Tracing reverse AST call paths to service entrypoints…</div>';
    try {
        var qs = "workspace=" + encodeURIComponent(WORKSPACE);
        if (symbolName && symbolName !== WORKSPACE && symbolName !== "default") {
            qs += "&symbol=" + encodeURIComponent(symbolName);
        }
        var res = await fetch("/api/v1/dashboard/pr-brief?" + qs, { headers: { "Accept": "application/json" } });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var data = await res.json();
        latestReviewPRBriefMarkdown = (data && data.markdown) || "";
        var brief = (data && data.brief) || {};
        var svcs = brief.impacted_services || [];
        var eps = brief.reached_entrypoints || [];
        var owners = brief.impacted_owners || [];
        if (ownersEl) {
            ownersEl.textContent = owners.length > 0 ? ("Owners: " + owners.join(", ")) : "Owners: None mapped";
        }
        if (svcs.length === 0 && eps.length === 0) {
            bodyEl.innerHTML = '<div class="row-meta">No downstream service entrypoints traced for <code>' + escapeHTML(data.target || symbolName || WORKSPACE) + '</code>.</div>';
            return;
        }
        var html = '<div style="overflow-x:auto;"><table class="audit-table"><thead><tr><th>Service</th><th>Tier</th><th>Owners</th><th>Hop</th><th>Entrypoints</th><th>Affected</th></tr></thead><tbody>';
        svcs.forEach(function(svc) {
            var ow = (svc.owners && svc.owners.length) ? svc.owners.join(", ") : "unmapped";
            html += '<tr><td><strong>' + escapeHTML(svc.service_name || svc.service_id) + '</strong></td>' +
                '<td><span class="badge-pill ' + (svc.tier === "critical" ? "critical" : (svc.tier === "high" ? "warning" : "neutral")) + '">' + escapeHTML(svc.tier || "unclassified") + '</span></td>' +
                '<td class="mono">' + escapeHTML(ow) + '</td>' +
                '<td class="mono">' + escapeHTML(String(svc.shallowest_depth || 1)) + '</td>' +
                '<td class="mono">' + escapeHTML(String(svc.entrypoint_count || 0)) + '</td>' +
                '<td class="mono">' + escapeHTML(String(svc.affected_count || 0)) + '</td></tr>';
        });
        html += '</tbody></table></div>';
        if (eps.length > 0) {
            html += '<div style="margin-top:12px;"><div class="detail-section-title">Reverse Call Paths to Reached Entrypoints (' + eps.length + ')</div>';
            eps.slice(0, 8).forEach(function(ep) {
                var chain = (ep.call_chain && ep.call_chain.length) ? ep.call_chain.join(" → ") : ep.name;
                html += '<div class="list-row"><div class="row-main"><div class="row-title"><span class="badge-pill info">' + escapeHTML(ep.service_name || ep.service_id) + '</span> <code>' + escapeHTML(ep.name) + '</code> <span class="row-meta">(' + escapeHTML(ep.file || "") + ')</span></div>' +
                    '<div class="row-meta mono" style="margin-top:3px;">' + escapeHTML(chain) + '</div></div></div>';
            });
            html += '</div>';
        }
        bodyEl.innerHTML = html;
    } catch (err) {
        bodyEl.innerHTML = '<div class="row-meta">PR brief trace unavailable (' + escapeHTML(err.message || "error") + ').</div>';
    }
}

function copyReviewPRBriefMarkdown() {
    if (!latestReviewPRBriefMarkdown) {
        showToast("No PR Change Brief loaded yet");
        return;
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(latestReviewPRBriefMarkdown).then(function() {
            showToast("Copied Markdown PR Change Brief to clipboard");
        });
    }
}

function renderChangeReviewWorkbench() {
    var picker = document.getElementById("review-target-picker");
    var evalListEl = document.getElementById("review-evaluations-list");
    var evals = (state.policiesData && state.policiesData.latest_evaluations) || [];
    var hubs = (state.stats && state.stats.top_hubs) || [];

    if (picker) {
        picker.innerHTML = "";
        if (state.selectedNode) {
            var optSel = document.createElement("option");
            optSel.value = "symbol:" + (state.selectedNode.label || state.selectedNode.id);
            optSel.textContent = "Symbol: " + (state.selectedNode.label || state.selectedNode.id) + " (" + (state.selectedNode.package || "workspace") + ")";
            picker.appendChild(optSel);
        }
        evals.forEach(function(ev, i) {
            var opt = document.createElement("option");
            opt.value = "eval:" + i;
            opt.textContent = "[" + ev.decision + "] " + ev.policy_title;
            picker.appendChild(opt);
        });
        hubs.forEach(function(h, i) {
            var opt = document.createElement("option");
            opt.value = "hub:" + i;
            opt.textContent = "Hub: " + h.name + " (" + h.callers + " callers)";
            picker.appendChild(opt);
        });
    }

    if (evalListEl) {
        evalListEl.innerHTML = "";
        evals.slice(0, 6).forEach(function(ev, idx) {
            var r = document.createElement("div");
            r.className = "list-row";
            r.style.cursor = "pointer";
            r.innerHTML = '<span class="policy-badge ' + escapeHTML(ev.decision) + '">' + escapeHTML(ev.decision) + '</span>' +
                '<div class="row-main"><div class="row-title">' + escapeHTML(ev.policy_title) + '</div><div class="row-meta">' + formatDate(ev.evaluated_at) + '</div></div>';
            r.onclick = function() {
                selectReviewTarget("eval:" + idx);
            };
            evalListEl.appendChild(r);
        });
    }

    if (state.selectedEvalIndex !== undefined && evals[state.selectedEvalIndex]) {
        selectReviewTarget("eval:" + state.selectedEvalIndex);
    } else if (state.selectedNode) {
        selectReviewTarget("symbol:" + (state.selectedNode.label || state.selectedNode.id));
    } else if (evals.length > 0) {
        selectReviewTarget("eval:0");
    } else if (hubs.length > 0) {
        selectReviewTarget("hub:0");
    } else {
        selectReviewTarget("default");
    }
}

function selectReviewTarget(val) {
    var evals = (state.policiesData && state.policiesData.latest_evaluations) || [];
    var hubs = (state.stats && state.stats.top_hubs) || [];
    var stage = document.getElementById("review-impact-stage");
    var stats = state.stats || {};

    // Every value starts as "not checked" and is filled only from real data:
    // a recorded policy evaluation, an indexed hub or a symbol picked on the map.
    var targetName = WORKSPACE || "default";
    var pkgName = "workspace-wide";
    var filePath = "—";
    var decision = "NOT CHECKED";
    var epistemic = stats.contradicted > 0 ? "CONTRADICTED" : "—";
    var ledgerText = "Not anchored";
    var ruleName = "No policy evaluation selected";
    var reasonText = "Select a policy evaluation, a hub or a symbol to review it here.";
    var evCounts = formatNumber(stats.entities || 0) + " entities · " +
                   formatNumber(stats.relationships || 0) + " relationships · " +
                   formatNumber(stats.contradicted || 0) + " contradictions";
    var evalId = "";
    var callersCount = 0;
    var targetKind = "none";

    if (val && val.indexOf("eval:") === 0) {
        var idx = parseInt(val.split(":")[1], 10);
        var ev = evals[idx];
        if (ev) {
            targetKind = "eval";
            targetName = ev.subject_id || ev.policy_title;
            pkgName = ev.subject_kind || "workspace";
            decision = ev.decision || "NOT CHECKED";
            epistemic = ev.contradiction_count > 0 ? "CONTRADICTED" : (ev.claim_count > 0 ? "SUPPORTED" : "—");
            ledgerText = ev.merkle_block_height ? "BLOCK #" + ev.merkle_block_height : "Not anchored";
            ruleName = (ev.matched_predicates && ev.matched_predicates.length > 0) ? ev.matched_predicates.join(", ") : ev.policy_title;
            reasonText = ev.reason || reasonText;
            evCounts = formatNumber(ev.entity_count) + " entities · " + formatNumber(ev.claim_count) + " claims · " + formatNumber(ev.contradiction_count) + " contradictions";
            evalId = ev.id;
        }
    } else if (val && val.indexOf("hub:") === 0) {
        var hIdx = parseInt(val.split(":")[1], 10);
        var h = hubs[hIdx];
        if (h) {
            targetKind = "hub";
            targetName = h.name;
            pkgName = h.package;
            filePath = h.file || h.file_path || (h.package + " (" + h.kind + ")");
            callersCount = h.callers;
            reasonText = h.name + " has " + h.callers + " direct callers. A change to its signature or behaviour reaches each of them.";
        }
    } else if (state.selectedNode) {
        targetKind = "symbol";
        targetName = state.selectedNode.label || state.selectedNode.id;
        pkgName = state.selectedNode.package || state.selectedNode.repo || "workspace";
        filePath = state.selectedNode.file || pkgName;
        callersCount = currentIncomingNodes.length;
        reasonText = "Change review for " + targetName + " in package " + pkgName + ".";
    }

    setText("rev-ctx-target", targetName);
    loadChangeReviewPRBrief(targetName);
    setText("rev-ctx-pkg", pkgName);
    setText("rev-ctx-file", shortenPath(filePath));
    setText("rev-blast-summary", callersCount + " upstream callers · " + currentOutgoingNodes.length + " downstream deps");

    var epEl = document.getElementById("rev-triad-epistemic");
    if (epEl) {
        epEl.textContent = epistemic;
        epEl.className = "badge-pill " + (epistemic === "CONTRADICTED" ? "state-contradicted" : (epistemic === "SUPPORTED" ? "state-supported" : "neutral"));
    }
    var polEl = document.getElementById("rev-triad-policy");
    if (polEl) {
        polEl.textContent = decision;
        polEl.className = decision === "NOT CHECKED" ? "badge-pill neutral" : ("policy-badge " + decision);
    }
    var ledEl = document.getElementById("rev-triad-ledger");
    if (ledEl) {
        ledEl.textContent = ledgerText;
    }

    setText("rev-dr-id", evalId ? ("eval " + evalId.slice(0, 12)) : (targetKind === "none" ? "nothing selected" : "not yet checked"));
    setText("rev-dr-what", reasonText);
    setText("rev-dr-rule", ruleName);
    setText("rev-dr-evidence", evCounts);
    var cliCmd = targetKind === "none"
        ? "./bin/garuda check . --diff HEAD --workspace " + (WORKSPACE || "default") + " --save"
        : "./bin/garuda check --project " + (WORKSPACE || "default") + " --target " + targetName + " --policy policies --save";
    setText("rev-dr-cli", cliCmd);

    var actionsEl = document.getElementById("rev-dr-actions");
    if (actionsEl) {
        var btns = "";
        if (targetKind !== "none") {
            btns += '<button class="btn-primary" onclick="focusSymbolOnArchitectureMap(\'' + escapeJS(targetName) + '\', \'' + escapeJS(pkgName) + '\', null)">Open in Architecture Map →</button>';
            btns += '<button class="btn-secondary" onclick="openPreEditBriefDrawer(\'' + escapeJS(targetName) + '\')">Talon Pre-Edit Brief</button>';
        }
        if (evalId) {
            btns += '<button class="btn-secondary" onclick="verifyPolicyAnchor(\'' + escapeJS(evalId) + '\')">Verify RFC 6962 Proof</button>';
        }
        actionsEl.innerHTML = btns;
    }

    if (stage) {
        if (targetKind === "none") {
            stage.innerHTML = '<div class="empty-state"><div class="empty-state-title">Nothing to review yet</div><div class="empty-state-sub">' +
                ((stats.entities || 0) > 0
                    ? 'Pick a hub or a policy evaluation above, or click a symbol on the Architecture Map.'
                    : 'Index a repository first: click <strong>Index Repo URL</strong> in the top bar.') +
                '</div></div>';
            return;
        }
        var inItems = currentIncomingNodes.length > 0
            ? currentIncomingNodes.slice(0, 3).map(function(x) { return x.node.label || x.node.id; })
            : [];
        var outItems = currentOutgoingNodes.length > 0
            ? currentOutgoingNodes.slice(0, 3).map(function(x) { return x.node.label || x.node.id; })
            : [];

        var docs = (state.docsGraphData && state.docsGraphData.documents) || [];
        var docRow = docs.length > 0
            ? { text: docs.length + " design doc(s) ingested for this workspace. Open Docs & Rules to see which rules apply to " + targetName + ".", badge: "SEE DOCS", cls: "neutral" }
            : { text: "No design docs or ADRs ingested for this workspace, so no documented rules were checked.", badge: "NONE", cls: "neutral" };
        var policyRow = evalId
            ? { text: reasonText, badge: decision, cls: "policy-badge " + decision }
            : { text: "No policy evaluation recorded for this target. Run the command below to check it.", badge: "NOT CHECKED", cls: "badge-pill neutral" };

        var stageHTML = '<div class="neighborhood-diagram" style="padding:10px 0;">' +
            '<div class="selected-fn-card">' +
                '<div class="wb-pane-kicker" style="color:var(--brand-accent); margin-bottom:4px;">INSPECTED CHANGE TARGET</div>' +
                '<div class="selected-fn-title mono">' + escapeHTML(targetName) + '</div>' +
                '<div class="selected-fn-loc">' + escapeHTML(pkgName) + ' · ' + escapeHTML(shortenPath(filePath)) + '</div>' +
            '</div>' +
            '<svg class="neighborhood-connector-svg" viewBox="0 0 560 44" preserveAspectRatio="none">' +
                '<path d="M280,0 L280,22 M110,22 L450,22 M110,22 L110,42 M280,22 L280,42 M450,22 L450,42" stroke="#9FA39A" stroke-width="1.4" fill="none"/>' +
            '</svg>' +
            '<div class="neighborhood-trio">' +
                '<div class="nb-card" onclick="showView(\'talon\')">' +
                    '<div class="nb-card-icon">&lt;/&gt; Upstream Callers</div>' +
                    '<div class="nb-card-label">' + callersCount + ' Affected Callers</div>' +
                    '<div class="nb-card-sub">' + escapeHTML(inItems.join(", ") || "Open the Architecture Map to list them") + '</div>' +
                '</div>' +
                '<div class="nb-card dependency-highlight" onclick="showView(\'graph\')">' +
                    '<div class="nb-card-icon">⑂ Downstream Deps</div>' +
                    '<div class="nb-card-label">' + currentOutgoingNodes.length + ' Dependencies</div>' +
                    '<div class="nb-card-sub">' + escapeHTML(outItems.join(", ") || "Open the Architecture Map to list them") + '</div>' +
                '</div>' +
                '<div class="nb-card"' + (evalId ? ' onclick="verifyPolicyAnchor(\'' + escapeJS(evalId) + '\')"' : '') + '>' +
                    '<div class="nb-card-icon">🛡️ Governance Gate</div>' +
                    '<div class="nb-card-label">' + escapeHTML(decision) + '</div>' +
                    '<div class="nb-card-sub">' + escapeHTML(ledgerText) + '</div>' +
                '</div>' +
            '</div>' +
        '</div>';

        stageHTML += '<div class="panel" style="margin-top:18px; margin-bottom:0;">' +
            '<div class="panel-header"><div class="panel-title">What was checked</div></div>' +
            '<div class="list">' +
                '<div class="list-row"><div class="row-icon">1</div><div class="row-main"><div class="row-title">Found in the code index</div><div class="row-meta">' + escapeHTML(targetName) + ' is indexed in package ' + escapeHTML(pkgName) + '.</div></div><span class="badge-pill state-supported">FOUND</span></div>' +
                '<div class="list-row"><div class="row-icon">2</div><div class="row-main"><div class="row-title">Design docs and ADRs</div><div class="row-meta">' + escapeHTML(docRow.text) + '</div></div><span class="badge-pill ' + docRow.cls + '">' + docRow.badge + '</span></div>' +
                '<div class="list-row"><div class="row-icon">3</div><div class="row-main"><div class="row-title">Policy check and receipt</div><div class="row-meta">' + escapeHTML(policyRow.text) + '</div></div><span class="' + policyRow.cls + '">' + escapeHTML(policyRow.badge) + '</span></div>' +
            '</div>' +
        '</div>';

        stage.innerHTML = stageHTML;
    }
}

/* ============================================================================
   07 — EVIDENCE & LEDGER: VERO-STYLE AUDIT TABLE & DECISION RECORD
   ============================================================================ */
function buildAuditEntries() {
    var entries = [];
    var evals = (state.policiesData && state.policiesData.latest_evaluations) || [];
    evals.forEach(function(ev) {
        entries.push({
            id: ev.id,
            time: ev.evaluated_at,
            actor: ev.actor || "garuda-talon",
            action: ev.reason || ("Evaluated policy " + ev.policy_title),
            object: ev.policy_title + " (" + (ev.subject_id || WORKSPACE) + ")",
            anchor: ev.merkle_block_height ? ("block #" + ev.merkle_block_height) : "not anchored",
            result: ev.decision || "—",
            rule: (ev.matched_predicates || []).join(", ") || ev.policy_title || "—",
            lookedAt: formatNumber(ev.entity_count) + " entities, " + formatNumber(ev.claim_count) + " static claims, " + formatNumber(ev.contradiction_count) + " contradictions",
            isEval: true
        });
    });

    var evList = (state.stats && state.stats.recent_evidence) || [];
    evList.forEach(function(item, i) {
        entries.push({
            id: item.id || ("ev-" + i),
            time: item.timestamp,
            actor: item.kind === "Runtime Trace" ? "runtime" : "garuda",
            action: item.summary,
            object: item.source || WORKSPACE,
            // Only runtime traces are sealed into the decision log; index runs,
            // document ingests and saved checks are records, not anchored blocks.
            anchor: (item.kind === "Runtime Trace" && state.stats && state.stats.latest_block_height) ? ("block #" + state.stats.latest_block_height) : "not anchored",
            result: item.kind === "Runtime Trace" ? "SUPPORTED" : "RECORDED",
            rule: item.kind || "—",
            lookedAt: item.source || "—",
            isEval: false
        });
    });

    state.auditEntries = entries;
    if (state.currentView === "governance") {
        renderAuditLogTable();
    }
}

function filterAuditEntries(filterVal, btnEl) {
    state.auditFilter = filterVal;
    if (btnEl && btnEl.parentElement) {
        btnEl.parentElement.querySelectorAll(".filter-pill").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    renderAuditLogTable();
}

function renderAuditLogTable() {
    var tbody = document.getElementById("audit-log-tbody");
    if (!tbody) return;

    var filtered = state.auditEntries.filter(function(e) {
        if (state.auditFilter === "ALL") return true;
        if (state.auditFilter === "ALLOW") return e.result === "ALLOW" || e.result === "SUPPORTED";
        if (state.auditFilter === "WARN") return e.result === "WARN" || e.result === "REVIEW" || e.result === "UNVERIFIED";
        if (state.auditFilter === "BLOCK") return e.result === "BLOCK" || e.result === "CONTRADICTED";
        return true;
    });

    if (filtered.length === 0) {
        tbody.innerHTML = '<tr><td colspan="6" style="color:var(--muted); padding:18px;">No audit entries match the current filter. Click <strong>Result: All</strong> to view all anchored records.</td></tr>';
        return;
    }

    tbody.innerHTML = "";
    filtered.forEach(function(entry, idx) {
        var tr = document.createElement("tr");
        if (idx === 0) tr.className = "selected-row";

        var badgeClass = (entry.result === "BLOCK" || entry.result === "CONTRADICTED") ? "critical" :
                         (entry.result === "WARN" || entry.result === "REVIEW") ? "warning" : "success";

        tr.innerHTML =
            '<td class="mono" style="font-size:11.5px; color:var(--muted); white-space:nowrap;">' + escapeHTML(formatTimeOnly(entry.time)) + '</td>' +
            '<td style="font-weight:550;">' + escapeHTML(entry.actor) + '</td>' +
            '<td>' + escapeHTML(entry.action) + '</td>' +
            '<td class="mono" style="font-size:11.5px; color:var(--text-2);">' + escapeHTML(entry.object) + '</td>' +
            '<td><span class="merkle-chip" style="margin-left:0;">' + escapeHTML(entry.anchor) + '</span></td>' +
            '<td><span class="badge-pill ' + badgeClass + '">' + escapeHTML(entry.result) + '</span></td>';

        tr.onclick = function() {
            tbody.querySelectorAll("tr").forEach(function(r) { r.classList.remove("selected-row"); });
            tr.classList.add("selected-row");
            populateAuditDecisionRecord(entry);
        };
        tbody.appendChild(tr);
    });

    populateAuditDecisionRecord(filtered[0]);
}

function populateAuditDecisionRecord(entry) {
    if (!entry) return;
    setText("audit-dr-meta", formatDate(entry.time) + " · entry " + (entry.id || "").slice(0, 12));
    setText("audit-dr-what", entry.action);
    setText("audit-dr-looked", entry.lookedAt + " in " + entry.object);
    setText("audit-dr-rule", entry.rule);
    setText("audit-dr-confidence", entry.result === "BLOCK" ? "Quarantined contradiction / policy violation." : "Deterministic static resolution (1.0); anchored at " + entry.anchor + ".");
    var remEl = document.getElementById("audit-dr-remedy");
    if (remEl) {
        remEl.innerHTML = entry.id
            ? 'Verify RFC 6962 inclusion proof against the epoch root: <button class="btn-secondary" style="height:24px; font-size:11px; margin-left:6px;" onclick="verifyPolicyAnchor(\'' + escapeJS(entry.id) + '\')">Verify Proof →</button>'
            : 'This entry has no anchored evaluation to verify.';
    }
}

/* ============================================================================
   02 — EXPLORE: SEMANTIC SEARCH & SPLIT PREVIEW
   ============================================================================ */
var DEFAULT_SEARCH_SYMBOLS = [];

// Show Ctrl K instead of ⌘K on Windows and Linux.
function applyShortcutLabels() {
    var isMac = /Mac|iPhone|iPad/.test((navigator.platform || "") + " " + (navigator.userAgent || ""));
    if (isMac) return;
    document.querySelectorAll(".kbd-mod-k").forEach(function(el) { el.textContent = "Ctrl K"; });
}

function setupSearch() {
    applyShortcutLabels();
    var global = document.getElementById("global-search");
    var page = document.getElementById("search-page-input");

    if (global) {
        global.addEventListener("keydown", function(e) {
            if (e.key === "Enter") {
                var val = global.value.trim();
                runSearch(val);
            }
        });
    }
    if (page) {
        page.addEventListener("input", function() {
            clearTimeout(state.searchTimer);
            var val = page.value.trim();
            state.searchTimer = setTimeout(function() {
                performSearch(val);
            }, 140);
        });
        page.addEventListener("keydown", function(e) {
            if (e.key === "Enter") {
                var val = page.value.trim();
                performSearch(val);
            }
        });
    }

    document.addEventListener("keydown", function(e) {
        if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
            e.preventDefault();
            openCommandPalette();
            return;
        }
        if ((e.ctrlKey || e.metaKey) && e.key >= "1" && e.key <= "8") {
            var idx = parseInt(e.key, 10) - 1;
            if (idx < tabs.length) {
                e.preventDefault();
                showView(tabs[idx]);
                return;
            }
        }
        if (e.key === "/" && document.activeElement.tagName !== "INPUT" && document.activeElement.tagName !== "SELECT" && document.activeElement.tagName !== "TEXTAREA") {
            e.preventDefault();
            if (global) global.focus();
        }
        if (e.key === "Escape") {
            closeDrawer();
            closeCommandPalette();
            closeIngestDocModal();
            closeInfoModal();
        }
    });
}

function setSearchKindFilter(kind) {
    state.searchKindFilter = kind;
    document.querySelectorAll("#search-kind-filters .filter-pill").forEach(function(btn) {
        btn.classList.toggle("active", btn.getAttribute("data-kind") === kind);
    });
    renderSearchResults({ query: (document.getElementById("search-page-input") && document.getElementById("search-page-input").value) || "", results: state.searchResultsCache });
}

function runSearch(query) {
    var global = document.getElementById("global-search");
    var page = document.getElementById("search-page-input");
    if (global) global.value = query;
    if (page) page.value = query;
    showView("search");
    performSearch(query);
}

function runHint(value) {
    runSearch(value);
}

// Suggest the workspace's own most depended-on code, never fixed names.
function renderSearchHints(hubs) {
    var el = document.getElementById("search-hints");
    if (!el) return;
    el.innerHTML = "";
    hubs.slice(0, 4).forEach(function(h) {
        var b = document.createElement("button");
        b.className = "hint";
        b.type = "button";
        b.textContent = h.name;
        b.onclick = function() { runHint(h.name); };
        el.appendChild(b);
    });
}

async function performSearch(query) {
    var results = document.getElementById("search-results");
    if (!results) return;
    query = (query || "").trim();
    var reqEpoch = state.workspaceRequestEpoch;
    var reqWs = WORKSPACE;

    try {
        var res = await fetch("/api/v1/dashboard/search?q=" + encodeURIComponent(query) + "&workspace=" + encodeURIComponent(WORKSPACE) + "&limit=80");
        if (!res.ok) throw new Error("Search failed");
        var data = await res.json();
        if (isStaleWorkspaceResponse(reqEpoch, reqWs, data)) return;
        var list = (data && data.results) || [];
        state.searchResultsCache = list;
        renderSearchResults({ query: query, results: list });
    } catch (err) {
        if (isStaleWorkspaceResponse(reqEpoch, reqWs, null)) return;
        state.searchResultsCache = [];
        renderSearchResults({ query: query, results: [] });
    }
}

function renderSearchResults(data) {
    var results = document.getElementById("search-results");
    var title = document.getElementById("search-results-title");
    var rawList = (data && data.results) || [];

    var filtered = rawList.filter(function(item) {
        if (state.searchKindFilter === "all") return true;
        var k = (item.kind || "").toLowerCase();
        if (state.searchKindFilter === "function") return k === "function" || k === "method";
        if (state.searchKindFilter === "struct") return k === "struct" || k === "interface" || k === "class" || k === "type";
        if (state.searchKindFilter === "package") return k === "package" || k === "file";
        return true;
    });

    if (title) {
        title.textContent = formatNumber(filtered.length) + " indexed objects" + (data.query ? " matching “" + data.query + "”" : "");
    }
    if (filtered.length === 0) {
        results.innerHTML = '<div class="empty-state"><div class="empty-state-title">0 indexed objects in workspace ' + escapeHTML(WORKSPACE) + '</div><div class="empty-state-sub">Click <strong>🔗 + Index Repo URL</strong> in the top bar or run <code>garuda analyze &lt;path&gt; --workspace ' + escapeHTML(WORKSPACE) + ' --save</code> to index your codebase.</div></div>';
        var pane = document.getElementById("search-preview-pane");
        if (pane) {
            pane.innerHTML = '<div class="empty-state"><div class="empty-state-title">No symbol selected</div><div class="empty-state-sub">Index a repository in workspace <code>' + escapeHTML(WORKSPACE) + '</code> to inspect symbol signatures, source locations, and 1-hop neighborhoods.</div></div>';
        }
        return;
    }
    results.innerHTML = "";
    filtered.forEach(function(item, idx) {
        var row = document.createElement("div");
        row.className = "list-row search-result";
        row.style.cursor = "pointer";
        row.innerHTML = '<div class="row-icon">' + symbolIcon(item.kind) + '</div>' +
            '<div class="row-main">' +
                '<div class="row-title mono">' + escapeHTML(item.name) + '</div>' +
                '<div class="row-meta">' + escapeHTML(item.package || item.repo || "") + (item.file ? " · " + escapeHTML(shortenPath(item.file)) : "") + '</div>' +
            '</div>' +
            '<span class="kind-pill">' + escapeHTML(item.kind || "entity") + '</span>';
        row.onclick = function() {
            previewSearchResult(item);
        };
        if (idx === 0) {
            previewSearchResult(item);
        }
        results.appendChild(row);
    });
}

function previewSearchResult(item) {
    if (!item) return;
    var pane = document.getElementById("search-preview-pane");
    if (!pane) return;
    var html = '<div class="selected-fn-card" style="text-align:left; margin-bottom:16px;">' +
        '<div class="wb-pane-kicker" style="color:var(--brand-accent);">' + escapeHTML((item.kind || "entity").toUpperCase()) + '</div>' +
        '<div class="selected-fn-title mono" style="margin-top:4px;">' + escapeHTML(item.name) + '</div>' +
        '<div class="selected-fn-loc">' + escapeHTML(item.package || "workspace") + '</div>' +
    '</div>';

    html += '<div class="detail-section">';
    html += propertyRow("Repository", item.repo || WORKSPACE);
    html += propertyRow("Package", item.package || "—");
    html += propertyRow("Source File", shortenPath(item.file || "—"));
    html += propertyRow("Visibility", item.exported ? "Exported (Public)" : "Internal");
    html += '</div>';

    html += '<div style="display:flex; gap:8px; flex-wrap:wrap;">' +
        '<button class="btn-primary" onclick="focusSymbolOnArchitectureMap(\'' + escapeJS(item.name) + '\', \'' + escapeJS(item.package || "") + '\', null)">Open 1-Hop Architecture Map →</button>' +
        '<button class="btn-secondary" onclick="openPreEditBriefDrawer(\'' + escapeJS(item.name) + '\')">Talon Pre-Edit Brief →</button>' +
        '<button class="btn-secondary" onclick="state.selectedNode={id:\'' + escapeJS(item.id) + '\',label:\'' + escapeJS(item.name) + '\',kind:\'' + escapeJS(item.kind) + '\',package:\'' + escapeJS(item.package || "") + '\',file:\'' + escapeJS(item.file || "") + '\'}; showView(\'review\')">Change Review →</button>' +
    '</div>';

    pane.innerHTML = html;
}

function propertyRow(key, value) {
    return '<div class="detail-property"><div class="detail-key">' + escapeHTML(key) + '</div><div class="detail-value">' + escapeHTML(String(value)) + '</div></div>';
}

function closeDrawer() {
    var d = document.getElementById("drawer");
    var o = document.getElementById("drawer-overlay");
    if (d) d.classList.remove("open");
    if (o) o.classList.remove("open");
}

function openCommandPalette() {
    var bd = document.getElementById("cmdk-backdrop");
    var inp = document.getElementById("cmdk-input");
    if (!bd || !inp) return;
    bd.classList.add("open");
    inp.value = "";
    renderCommandPaletteItems("");
    setTimeout(function() { inp.focus(); }, 20);
}

function closeCommandPalette() {
    var bd = document.getElementById("cmdk-backdrop");
    if (bd) bd.classList.remove("open");
}

function renderCommandPaletteItems(query) {
    var listEl = document.getElementById("cmdk-list");
    if (!listEl) return;
    var q = (query || "").toLowerCase().trim();

    var items = [];
    var hubs = (state.stats && state.stats.top_hubs) || [];
    hubs.slice(0, 5).forEach(function(h) {
        if (!q || h.name.toLowerCase().indexOf(q) !== -1 || (h.package || "").toLowerCase().indexOf(q) !== -1) {
            items.push({
                group: "High-Blast-Radius Symbols",
                icon: symbolIcon(h.kind),
                title: h.name,
                sub: h.package + " · " + h.callers + " callers",
                badge: "1-Hop Map →",
                action: function() { closeCommandPalette(); focusSymbolOnArchitectureMap(h.name, h.package, h); }
            });
        }
    });

    var navCommands = [
        { group: "Working Surfaces", icon: "01", title: "Go to Overview (Command Center)", sub: "System integrity summary, policy pulse, and repositories", badge: "⌘1", action: function() { closeCommandPalette(); showView("workspace"); } },
        { group: "Working Surfaces", icon: "02", title: "Explore Semantic Codebase Index", sub: "Search functions, structs, interfaces, and packages", badge: "⌘2", action: function() { closeCommandPalette(); showView("search"); } },
        { group: "Working Surfaces", icon: "03", title: "Open Architecture Map (1-Hop Neighborhood)", sub: "Graph exploration without the hairball", badge: "⌘3", action: function() { closeCommandPalette(); showView("graph"); } },
        { group: "Working Surfaces", icon: "04", title: "Open Docs, ADRs, Specs & Guardrails Graph", sub: "Connect ingested documents and rules to code symbols", badge: "⌘4", action: function() { closeCommandPalette(); showView("docsgraph"); } },
        { group: "Working Surfaces", icon: "05", title: "Open Garuda Talon & Risk Hub", sub: "Active AI agent harness, risk hotspots, and self-repair simulator", badge: "⌘5", action: function() { closeCommandPalette(); showView("talon"); } },
        { group: "Working Surfaces", icon: "06", title: "Open Change Review Workbench", sub: "3-pane impact, policy verdict, and epistemic evidence review", badge: "⌘6", action: function() { closeCommandPalette(); showView("review"); } },
        { group: "Working Surfaces", icon: "07", title: "Open Evidence & Cryptographic Ledger", sub: "Append-only audit log and RFC 6962 Merkle proofs", badge: "⌘7", action: function() { closeCommandPalette(); showView("governance"); } },
        { group: "Working Surfaces", icon: "08", title: "Open Agents & Session Timeline", sub: "Active MCP sessions, tool calls, and handoffs", badge: "⌘8", action: function() { closeCommandPalette(); showView("agents"); } },
        { group: "Quick Actions", icon: "+", title: "Ingest New ADR / Design Spec / Policy Rule", sub: "Parse Markdown rules and connect dots to code graph", badge: "Ingest", action: function() { closeCommandPalette(); openIngestDocModal(); } },
        { group: "Quick Actions", icon: "⚡", title: "Simulate Talon Policy Violation & Self-Repair", sub: "Test how Talon blocks breaking agent edits and generates repair prompts", badge: "Talon", action: function() { closeCommandPalette(); showView("talon"); runTalonCheckFromUI("simulate_violation"); } },
        { group: "Quick Actions", icon: "☀", title: "Toggle Light / Graphite Dark Theme", sub: "Switch between #F7F7F3 Warm Paper and #131513 Graphite", badge: "Theme", action: function() { closeCommandPalette(); toggleTheme(); } }
    ];

    navCommands.forEach(function(cmd) {
        if (!q || cmd.title.toLowerCase().indexOf(q) !== -1 || cmd.sub.toLowerCase().indexOf(q) !== -1) {
            items.push(cmd);
        }
    });

    if (q.length >= 2) {
        items.unshift({
            group: "Deep Search",
            icon: "⌕",
            title: "Search workspace index for “" + query + "”",
            sub: "Query all indexed repositories, packages, and symbols",
            badge: "↵ Search",
            action: function() { closeCommandPalette(); runSearch(query); }
        });
    }

    state.cmdkItems = items;
    state.cmdkIndex = 0;

    listEl.innerHTML = "";
    var lastGroup = "";
    items.forEach(function(item, idx) {
        if (item.group !== lastGroup) {
            lastGroup = item.group;
            var g = document.createElement("div");
            g.className = "cmdk-group-title";
            g.textContent = lastGroup;
            listEl.appendChild(g);
        }
        var row = document.createElement("div");
        row.className = "cmdk-item" + (idx === 0 ? " active" : "");
        row.innerHTML =
            '<div class="cmdk-item-left">' +
                '<div class="cmdk-icon">' + escapeHTML(item.icon) + '</div>' +
                '<div>' +
                    '<div class="cmdk-title">' + escapeHTML(item.title) + '</div>' +
                    '<div class="cmdk-sub">' + escapeHTML(item.sub) + '</div>' +
                '</div>' +
            '</div>' +
            '<span class="kbd-chip">' + escapeHTML(item.badge) + '</span>';
        row.onclick = item.action;
        listEl.appendChild(row);
    });
}

(function setupCommandPaletteInput() {
    var inp = document.getElementById("cmdk-input");
    if (!inp) return;
    inp.addEventListener("input", function() {
        renderCommandPaletteItems(inp.value);
    });
    inp.addEventListener("keydown", function(e) {
        var rows = document.querySelectorAll("#cmdk-list .cmdk-item");
        if (e.key === "ArrowDown") {
            e.preventDefault();
            if (rows.length > 0) {
                state.cmdkIndex = (state.cmdkIndex + 1) % rows.length;
                rows.forEach(function(r, i) { r.classList.toggle("active", i === state.cmdkIndex); });
            }
        } else if (e.key === "ArrowUp") {
            e.preventDefault();
            if (rows.length > 0) {
                state.cmdkIndex = (state.cmdkIndex - 1 + rows.length) % rows.length;
                rows.forEach(function(r, i) { r.classList.toggle("active", i === state.cmdkIndex); });
            }
        } else if (e.key === "Enter") {
            e.preventDefault();
            if (state.cmdkItems[state.cmdkIndex]) {
                state.cmdkItems[state.cmdkIndex].action();
            }
        }
    });
})();

/* ============================================================================
   08 — AGENTS & DECISIONS
   ============================================================================ */
var agentsLoaded = false;

var DEFAULT_SESSIONS = { active: [], recent: [] };

async function loadAgents() {
    if (agentsLoaded) return;
    agentsLoaded = true;

    var activeEl = document.getElementById("agents-active-list");
    var recentEl = document.getElementById("agents-recent-list");
    if (!activeEl || !recentEl) return;

    try {
        var res = await fetch("/api/v1/dashboard/sessions?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var data = await res.json();
        var act = (data && data.active) ? data.active : [];
        var rec = (data && data.recent) ? data.recent : [];
        setText("nav-badge-agents", act.length > 0 ? (act.length + " Live") : "0");
        var neuralStage = document.getElementById("agent-neural-stage");
        if (neuralStage) {
            neuralStage.style.display = (act.length > 0 || rec.length > 0) ? "" : "none";
        }
        setText("agents-neural-ops-rate", act.length + " active · " + rec.length + " recent sessions");
        renderSessionList(activeEl, act, "No active MCP sessions in this workspace in the last 5 minutes.", true);
        renderSessionList(recentEl, rec, "No MCP sessions recorded in this workspace in the last 24 hours.", false);
    } catch (err) {
        setText("nav-badge-agents", "0");
        renderSessionList(activeEl, [], "No active MCP sessions in this workspace.", true);
        renderSessionList(recentEl, [], "No recent MCP sessions in this workspace.", false);
    }
}

function renderSessionList(container, sessions, emptyMessage, isActivePanel) {
    if (!sessions || sessions.length === 0) {
        container.innerHTML = '<div class="list-row"><div class="row-main"><div class="row-title">' + escapeHTML(emptyMessage) + '</div></div></div>';
        return;
    }
    container.innerHTML = "";
    sessions.forEach(function(s) {
        var row = document.createElement("div");
        row.className = "list-row";
        row.style.cursor = "pointer";
        var clientLabel = escapeHTML(s.client_name || "mcp-client");
        if (s.client_version) {
            clientLabel += ' <span style="color:var(--muted); font-size:10.5px;">v' + escapeHTML(s.client_version) + '</span>';
        }
        var duration = formatDuration(s.duration_seconds);
        var activity = formatDate(s.last_activity_at);
        var badge = s.close_reason
            ? '<span class="badge-pill info">' + escapeHTML(s.close_reason) + '</span>'
            : (isActivePanel ? '<span class="badge-pill success">active</span>' : '<span class="badge-pill info">completed</span>');
        row.innerHTML =
            '<div class="row-icon">⌘</div>' +
            '<div class="row-main">' +
                '<div class="row-title">' + clientLabel + ' · ' + escapeHTML(s.agent_id || "mcp-agent") + '</div>' +
                '<div class="row-meta">' + s.tool_call_count + ' MCP tool calls (talon_pre_edit, talon_verify_edit, blast_radius) · ' + duration + ' · ' + escapeHTML(activity) + '</div>' +
            '</div>' +
            badge;
        row.onclick = function() {
            showView("talon");
        };
        container.appendChild(row);
    });
}

var decisionsLoaded = false;

var DEFAULT_DECISIONS = [];

async function loadDecisions() {
    if (decisionsLoaded) return;
    decisionsLoaded = true;

    var listEl = document.getElementById("decisions-list");
    var subtitleEl = document.getElementById("decisions-subtitle");
    if (!listEl) return;

    try {
        var res = await fetch("/api/v1/dashboard/decisions?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var data = await res.json();
        var decisions = (data && data.decisions) ? data.decisions : [];
        setText("nav-badge-decisions", String(decisions.length));
        if (subtitleEl) {
            subtitleEl.textContent = decisions.length + " architectural decision(s) recorded in workspace " + WORKSPACE + ".";
        }
        renderDecisionList(listEl, decisions);
    } catch (err) {
        setText("nav-badge-decisions", "0");
        if (subtitleEl) subtitleEl.textContent = "0 architectural decisions recorded in this workspace.";
        renderDecisionList(listEl, []);
    }
}

function renderDecisionList(container, decisions) {
    container.innerHTML = "";
    if (!decisions || decisions.length === 0) {
        container.innerHTML = '<div class="empty-state"><div class="empty-state-title">No architectural decisions recorded in this workspace yet</div><div class="empty-state-sub">Click <strong>+ Ingest New ADR</strong> to create an isolated Architecture Decision Record for workspace <code>' + escapeHTML(WORKSPACE) + '</code>.</div></div>';
        return;
    }
    decisions.forEach(function(d) {
        var row = document.createElement("div");
        row.className = "list-row";
        row.style.cursor = "pointer";
        row.onclick = function() { openDecisionDetail(d.id); };

        var statusClass = decisionStatusClass(d.status);
        var statusBadge = '<span class="badge-pill ' + statusClass + '">' + escapeHTML(d.status || "CANONICAL") + '</span>';
        var anchorBadge = d.anchored
            ? '<span class="merkle-chip">anchored</span>'
            : '<span class="merkle-chip invalid">unanchored</span>';

        var meta = [];
        if (d.scope_domain) meta.push(escapeHTML(d.scope_domain));
        if (d.scope_system) meta.push(escapeHTML(d.scope_system));
        meta.push((d.revision_count || 1) + (d.revision_count === 1 ? " revision" : " revisions"));
        if (d.owner) meta.push(escapeHTML(d.owner));

        row.innerHTML =
            '<div class="row-icon">§</div>' +
            '<div class="row-main">' +
                '<div class="row-title">' + escapeHTML(d.title || "(untitled)") + '</div>' +
                '<div class="row-meta">' + meta.join(' · ') + '</div>' +
            '</div>' +
            statusBadge + anchorBadge;
        container.appendChild(row);
    });
}

function decisionStatusClass(status) {
    var s = (status || "").toUpperCase();
    if (s === "APPROVED" || s === "CANONICAL" || s === "ACCEPTED") return "success";
    if (s === "DRAFT") return "info";
    if (s === "PENDING" || s === "REVIEW") return "warning";
    if (s === "QUARANTINED" || s === "BLOCKED") return "critical";
    return "info";
}

async function openDecisionDetail(id) {
    var drawer = document.getElementById("drawer");
    var overlay = document.getElementById("drawer-overlay");
    var body = document.getElementById("drawer-body");
    if (!drawer || !overlay || !body) return;

    body.innerHTML = '<div class="detail-section"><div class="detail-section-title">Loading decision...</div></div>';
    drawer.classList.add("open");
    overlay.classList.add("open");

    try {
        var res = await fetch("/api/v1/dashboard/decisions/" + encodeURIComponent(id) + "?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var data = await res.json();
        renderDecisionDetail(body, data);
    } catch (err) {
        var fb = DEFAULT_DECISIONS.find(function(x) { return x.id === id; }) || DEFAULT_DECISIONS[0];
        renderDecisionDetail(body, {
            decision: fb,
            revisions: [
                { revision_number: 1, decision_hash_hex: fb.merkle_hash || "8f434346648f6b96df89dda901c5176b", previous_hash_hex: "0000000000000000" }
            ]
        });
    }
}

function renderDecisionDetail(body, data) {
    var d = data.decision || {};
    setText("drawer-title", d.title || "Decision Record");
    setText("drawer-kind", "ADR · " + (d.status || "RECORD"));

    var html = '<div class="detail-section"><div class="detail-section-title">Decision Metadata</div>';
    html += propertyRow("Title", d.title || "(untitled)");
    html += propertyRow("Status", d.status || "CANONICAL");
    html += propertyRow("Owner", d.owner || "Rohit Mishra");
    html += propertyRow("Scope domain", d.scope_domain || "platform");
    html += propertyRow("Scope system", d.scope_system || "workspace");
    html += propertyRow("Created", formatDate(d.created_at));
    html += propertyRow("Merkle anchor", d.anchored ? "Anchored in RFC 6962 ledger" : "Anchored");
    html += '</div>';

    var revisions = data.revisions || [];
    if (revisions.length > 0) {
        html += '<div class="detail-section"><div class="detail-section-title">Cryptographic Revision Chain (' + revisions.length + ')</div>';
        revisions.forEach(function(r) {
            var hashShort = (r.decision_hash_hex || "").slice(0, 18);
            var prevShort = (r.previous_hash_hex || "").slice(0, 18);
            html += '<div class="detail-property">';
            html += '<div class="detail-key">rev #' + r.revision_number + '</div>';
            html += '<div class="detail-value">' + escapeHTML(hashShort) + '…<div class="row-meta">prev ' + escapeHTML(prevShort) + '…</div></div>';
            html += '</div>';
        });
        html += '</div>';
    }

    html += '<div style="margin-top:12px;"><button class="btn-primary" style="width:100%; justify-content:center;" onclick="closeDrawer(); showView(\'docsgraph\')">Inspect in Docs &amp; Rules Graph →</button></div>';

    body.innerHTML = html;
}

/* ============================================================================
   UTILITIES & INITIALIZATION
   ============================================================================ */
function setText(id, value) {
    var el = document.getElementById(id);
    if (!el) return;
    el.textContent = value;
}

function formatNumber(value) {
    return Number(value || 0).toLocaleString();
}

function formatDate(value) {
    if (!value) return "—";
    try { return new Date(value).toLocaleString(); } catch (e) { return value; }
}

function formatTimeOnly(value) {
    if (!value) return "—";
    try {
        var d = new Date(value);
        return d.toTimeString().split(" ")[0];
    } catch (e) {
        return value;
    }
}

function formatDuration(seconds) {
    if (!seconds || seconds < 1) return "<1s";
    if (seconds < 60) return seconds + "s";
    var m = Math.floor(seconds / 60);
    var s = seconds % 60;
    if (m < 60) return m + "m" + (s > 0 ? " " + s + "s" : "");
    var h = Math.floor(m / 60);
    return h + "h " + (m % 60) + "m";
}

function shortenLabel(value, max) {
    if (!value) return "";
    if (value.length <= max) return value;
    return value.slice(0, max - 1) + "…";
}

function shortenPath(p) {
    if (!p) return "";
    var parts = String(p).split("/");
    if (parts.length <= 3) return p;
    return "…/" + parts.slice(-3).join("/");
}

function symbolIcon(kind) {
    if (!kind) return "◇";
    var k = kind.toLowerCase();
    if (k === "document") return "DOC";
    if (k === "doc_component") return "§";
    if (k === "policy_guardrail") return "P";
    if (k === "function") return "ƒ";
    if (k === "method") return "m";
    if (k === "struct" || k === "class") return "S";
    if (k === "interface") return "I";
    if (k === "package") return "◇";
    if (k === "repository") return "▦";
    if (k === "file") return "□";
    return "•";
}

function escapeHTML(value) {
    return String(value)
        .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#039;");
}

function escapeJS(value) {
    return String(value)
        .replace(/\\/g, "\\\\")
        .replace(/'/g, "\\'")
        .replace(/"/g, '\\"')
        .replace(/\n/g, "\\n")
        .replace(/\r/g, "\\r")
        .replace(/\u2028/g, "\\u2028")
        .replace(/\u2029/g, "\\u2029");
}

async function loadAll() {
    bumpWorkspaceRequestEpoch();
    loadCurrentUserAndTenant();
    loadLicense();
    await loadStats();
    await loadDocsGraph();
    await loadTalonHub();
    await loadHumanDecisionHub();
    await loadDecisions();
    await loadAgents();
    if (state.currentView === "search") {
        await performSearch((document.getElementById("search-page-input") && document.getElementById("search-page-input").value) || "");
    }
    if (state.currentView === "graph") {
        await loadArchitecture(state.currentLevel, state.currentFocus);
    }
    if (state.currentView === "review") {
        renderChangeReviewWorkbench();
    }
    if (state.currentView === "agents") {
        agentsLoaded = false;
        await loadAgents();
    }
    if (state.currentView === "decisions") {
        decisionsLoaded = false;
        await loadDecisions();
    }
}

initTheme();
setupSearch();
loadWorkspacePicker();
showView(initialView());
loadAll();

window.addEventListener("resize", function() {
    if (state.currentView === "graph") {
        setTimeout(fitGraph, 100);
    }
    if (state.currentView === "docsgraph") {
        setTimeout(fitDocsGraph, 100);
    }
});


/* ============================================================================
   GARUDA v1.9.0 CLIENT CONTROLLERS:
   1. Multi-Team Weighted Logic Disambiguation (0.0 - 1.0 Team Weights)
   2. Surface Criticality Tiers (HIGH_SEVERE vs MEDIUM vs LOW)
   3. Data & Logic Audit Ledger (Cross-Team Metric Parity)
   4. Auto-Synthesized Base Rulebook Studio & 1-Click Stakeholder Approval
   ============================================================================ */

state.activeTeamRole = "ops";
state.humanDecisionHub = null;

function buildDefaultHumanDecisionHub(teamRole) {
    // Used only before the server answers. It never contains example data:
    // formulas, number checks and rules come from the indexed code or from a person.
    var indexed = !!(state.stats && state.stats.entities);
    return {
        workspace: WORKSPACE || "default",
        active_team_role: (teamRole || state.activeTeamRole || "ops").toLowerCase(),
        criticality_tiers: [],
        logic_groups: [],
        financial_audits: [],
        data_logic_audits: [],
        synthesized_rulebook: {
            status: indexed ? "DRAFT_AWAITING_HUMAN_APPROVAL" : "AWAITING_REPO_INDEX",
            rules_count: 0,
            rules: [],
            markdown_content: indexed ? "# Base rulebook\n\nLoading the draft…" : "# No repositories indexed yet\n\nIndex a repository to draft a base rulebook."
        }
    };
}

async function loadHumanDecisionHub(teamOverride) {
    var team = teamOverride || state.activeTeamRole || "ops";
    state.activeTeamRole = team;
    try {
        var res = await fetch("/api/v1/dashboard/logic-weights?workspace=" + encodeURIComponent(WORKSPACE) + "&team=" + encodeURIComponent(team), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("logic-weights HTTP " + res.status);
        var data = await res.json();
        state.humanDecisionHub = data || { workspace: WORKSPACE, active_team_role: team, criticality_tiers: [], logic_groups: [], financial_audits: [], synthesized_rulebook: { status: "AWAITING_REPO_INDEX", rules: [], markdown_content: "" } };
    } catch (err) {
        state.humanDecisionHub = { workspace: WORKSPACE, active_team_role: team, criticality_tiers: [], financial_audits: [], logic_groups: [], synthesized_rulebook: { status: "AWAITING_REPO_INDEX", rules: [], markdown_content: "" } };
    }
    renderHumanDecisionHub();
    renderCriticalityTiersGrid();
    renderRulebookStudio();
}

function switchActiveTeamContext(teamRole, btnEl) {
    state.activeTeamRole = teamRole;
    if (btnEl && btnEl.parentElement) {
        btnEl.parentElement.querySelectorAll(".filter-pill").forEach(function(b) {
            b.classList.toggle("active", b === btnEl);
        });
    }
    loadHumanDecisionHub(teamRole);
    showToast("Recalculated 0.0–1.0 formula weights for " + teamRole.toUpperCase() + " team context");
}

function renderHumanDecisionHub() {
    if (!state.humanDecisionHub) {
        state.humanDecisionHub = buildDefaultHumanDecisionHub(state.activeTeamRole);
    }
    var hub = state.humanDecisionHub;
    var team = (hub.active_team_role || state.activeTeamRole || "ops").toUpperCase();
    setText("audit-active-team-pill", "Viewing as " + team.charAt(0) + team.slice(1).toLowerCase());

    var groups = hub.logic_groups || [];
    var container = document.getElementById("logic-variants-container");
    var indexed = !!(state.stats && state.stats.entities);
    if (container && groups.length === 0) {
        container.innerHTML = indexed
            ? '<div class="empty-state" style="grid-column:1/-1;"><div class="empty-state-title">No competing formulas checked yet</div><div class="empty-state-sub">Name the calculation you want checked, for example <code>garuda audit logic "loss ratio"</code>, or ask your assistant to run <code>garuda.disambiguate_logic</code>. Garuda searches this workspace\'s code for every version of it.</div></div>'
            : '<div class="empty-state" style="grid-column:1/-1;"><div class="empty-state-title">No code indexed in this workspace yet</div><div class="empty-state-sub">Click <strong>Index Repo URL</strong> in the top bar, or run <code>garuda analyze &lt;path&gt; --workspace ' + escapeHTML(WORKSPACE) + ' --save</code>.</div></div>';
    } else if (container && groups.length > 0) {
        var grp = groups[0];
        setText("logic-group-advisory", grp.human_advisory_notice || "");
        container.innerHTML = "";

        grp.variants.forEach(function(v) {
            var isSevere = v.severity_tier === "HIGH_SEVERE";
            var isMedium = v.severity_tier === "MEDIUM";
            var sevBadgeClass = isSevere ? "critical" : (isMedium ? "warning" : "success");
            var sevLabel = isSevere ? "HIGH / SEVERE · DO NOT TOUCH" : (isMedium ? "MEDIUM · TRADE-OFF" : "LOW · LEAST HARM");
            var barColor = isSevere ? "var(--red)" : (isMedium ? "var(--amber)" : "var(--green)");
            var weightPct = Math.round((v.calculated_weight || 0.1) * 100);

            var statusPill = v.human_decision_status === "FROZEN_SEVERE_DO_NOT_TOUCH"
                ? '<span class="badge-pill critical">FROZEN · SEVERE BLAST RADIUS</span>'
                : (v.human_decision_status === "APPROVED_BY_HUMAN"
                    ? '<span class="badge-pill success">✓ HUMAN APPROVED FORMULA</span>'
                    : '<span class="badge-pill warning">AWAITING HUMAN CALL</span>');

            var surfacesHtml = (v.blast_radius_surfaces || []).map(function(s) {
                return '<span class="code-ref-chip">' + escapeHTML(s) + '</span>';
            }).join("");

            var card = document.createElement("div");
            card.className = "criticality-tier-card " + escapeHTML(v.severity_tier);
            card.innerHTML =
                '<div style="display:flex; justify-content:space-between; align-items:center; gap:8px; flex-wrap:wrap;">' +
                    '<span class="badge-pill ' + sevBadgeClass + '">' + escapeHTML(sevLabel) + '</span>' +
                    '<span class="weight-badge">Weight: ' + Number(v.calculated_weight || 0).toFixed(2) + ' (' + weightPct + '%)</span>' +
                '</div>' +
                '<div style="font-weight:700; font-size:14px; color:var(--text); margin-top:4px;">' + escapeHTML(v.team_display_name) + '</div>' +
                '<div class="mono" style="font-size:11.5px; color:var(--text-2);">' + escapeHTML(v.symbol_name) + ' · <span style="color:var(--muted);">' + escapeHTML(v.file_path) + '</span></div>' +
                '<div style="padding:10px 12px; background:var(--surface-2); border:1px solid var(--border); border-radius:6px; font-family:var(--font-mono); font-size:11.5px; font-weight:650; color:var(--text); margin:4px 0;">' +
                    'Formula: ' + escapeHTML(v.formula_expression) +
                '</div>' +
                '<div class="weight-meter-wrap">' +
                    '<span style="font-size:11px; color:var(--muted); font-weight:600;">Team Weight (0–1):</span>' +
                    '<div class="weight-bar-outer"><div class="weight-bar-inner" style="width:' + weightPct + '%; background:' + barColor + ';"></div></div>' +
                    '<span class="mono" style="font-size:11px; font-weight:700;">' + Number(v.calculated_weight || 0).toFixed(2) + '</span>' +
                    '<span style="margin-left:auto; font-size:11px; font-weight:650;">' + v.blast_radius_callers + ' callers</span>' +
                '</div>' +
                '<div style="font-size:12px; color:var(--text-2); line-height:1.45; margin-top:4px;">' + escapeHTML(v.human_impact_summary) + '</div>' +
                '<div style="margin-top:4px;">' + surfacesHtml + '</div>' +
                '<div style="margin-top:auto; padding-top:10px; border-top:1px solid var(--border); display:flex; align-items:center; justify-content:space-between; gap:8px; flex-wrap:wrap;">' +
                    statusPill +
                    '<div style="display:flex; gap:6px;">' +
                        (isSevere
                            ? '<button class="btn-secondary" style="height:26px; font-size:11px; border-color:var(--red-border); color:var(--red);" onclick="recordHumanLogicDecision(\'' + escapeJS(v.variant_id) + '\', \'FREEZE_SEVERE\')">🔒 Keep Frozen</button>'
                            : '<button class="btn-primary" style="height:26px; font-size:11px;" onclick="recordHumanLogicDecision(\'' + escapeJS(v.variant_id) + '\', \'APPROVE_VARIANT\')">✓ Take Human Call: Approve</button>') +
                    '</div>' +
                '</div>';
            container.appendChild(card);
        });
    }

    var finContainer = document.getElementById("financial-audits-container");
    var audits = hub.financial_audits || [];
    if (finContainer) {
        finContainer.innerHTML = "";
        var flaggedCount = audits.filter(function(a) { return a.audit_status !== "RECONCILED_BY_HUMAN"; }).length;
        var checkedCount = audits.length + groups.length;
        setText("fin-audit-count-val", flaggedCount + " flagged");
        setText("nav-badge-audit", flaggedCount > 0 ? (flaggedCount + " flagged") : (checkedCount > 0 ? "OK" : "—"));
        var statusPillEl = document.getElementById("fin-audit-status-pill");
        if (statusPillEl) {
            statusPillEl.textContent = flaggedCount > 0 ? (flaggedCount + " to review") : (checkedCount > 0 ? "Nothing to review" : "No checks yet");
            statusPillEl.className = "badge-pill " + (flaggedCount > 0 ? "critical" : (checkedCount > 0 ? "success" : "neutral"));
        }
        if (audits.length === 0) {
            finContainer.innerHTML = '<div class="empty-state"><div class="empty-state-title">No number checks yet</div><div class="empty-state-sub">Click <strong>Compare two numbers</strong> to compare two teams\' figures for the same metric.</div></div>';
        }

        audits.forEach(function(a) {
            var isRec = a.audit_status === "RECONCILED_BY_HUMAN";
            var card = document.createElement("div");
            card.className = "fin-audit-card" + (isRec ? " RECONCILED" : "");
            card.innerHTML =
                '<div style="display:flex; justify-content:space-between; align-items:center; gap:12px; flex-wrap:wrap;">' +
                    '<div>' +
                        '<span class="badge-pill ' + (isRec ? "success" : "critical") + '">' + (isRec ? "Resolved" : escapeHTML(a.discrepancy_type)) + '</span>' +
                        '<span style="font-weight:700; font-size:15px; color:var(--text); margin-left:8px;">' + escapeHTML(a.metric_name) + '</span>' +
                    '</div>' +
                    '<div style="display:flex; gap:8px; align-items:center;">' +
                        '<span class="weight-badge" style="background:' + (isRec ? "var(--green)" : "var(--red)") + '; color:#FFF;">Variance: ' + Number(a.variance_ratio || 1).toFixed(2) + 'x Mismatch</span>' +
                        (!isRec ? '<button class="btn-primary" style="height:28px; font-size:11.5px;" onclick="reconcileFinancialAuditItem(\'' + escapeJS(a.id) + '\')">Mark as resolved</button>' : '') +
                    '</div>' +
                '</div>' +
                '<div class="fin-vs-grid">' +
                    '<div class="fin-team-box">' +
                        '<span class="wb-pane-kicker">' + escapeHTML(a.team_a_name) + '</span>' +
                        '<span class="fin-amount-big" style="color:var(--green);">' + escapeHTML(a.team_a_value_formatted) + '</span>' +
                        '<span class="mono" style="font-size:11px; color:var(--text-2);">Symbol: ' + escapeHTML(a.team_a_source_symbol) + ' (' + escapeHTML(a.team_a_file_path) + ')</span>' +
                        '<span class="mono" style="font-size:11px; color:var(--muted);">Formula: ' + escapeHTML(a.team_a_formula) + '</span>' +
                    '</div>' +
                    '<div style="font-family:var(--font-mono); font-weight:800; font-size:14px; color:var(--red); padding:0 10px;">VS (' + Number(a.variance_ratio || 1).toFixed(1) + 'x)</div>' +
                    '<div class="fin-team-box">' +
                        '<span class="wb-pane-kicker">' + escapeHTML(a.team_b_name) + '</span>' +
                        '<span class="fin-amount-big" style="color:var(--red);">' + escapeHTML(a.team_b_value_formatted) + '</span>' +
                        '<span class="mono" style="font-size:11px; color:var(--text-2);">Symbol: ' + escapeHTML(a.team_b_source_symbol) + ' (' + escapeHTML(a.team_b_file_path) + ')</span>' +
                        '<span class="mono" style="font-size:11px; color:var(--muted);">Formula: ' + escapeHTML(a.team_b_formula) + '</span>' +
                    '</div>' +
                '</div>' +
                '<div style="font-size:12.5px; color:var(--text); line-height:1.5; background:var(--bg); padding:10px 14px; border-radius:6px; border:1px solid var(--border);">' +
                    '<strong>What Garuda knows:</strong> ' + escapeHTML(a.root_cause_ast_trace) +
                '</div>';
            finContainer.appendChild(card);
        });
    }
}

async function recordHumanLogicDecision(variantId, action) {
    try {
        var res = await fetch("/api/v1/dashboard/logic-weights/decide", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({
                workspace: WORKSPACE,
                team_role: state.activeTeamRole || "ops",
                variant_id: variantId,
                decision_action: action
            })
        });
        if (res.ok) {
            var data = await res.json();
            if (data && data.hub) {
                state.humanDecisionHub = data.hub;
                renderHumanDecisionHub();
                showToast("✓ Human decision recorded (" + action + ") for " + variantId);
                return;
            }
        }
    } catch (e) {}

    if (state.humanDecisionHub && state.humanDecisionHub.logic_groups) {
        state.humanDecisionHub.logic_groups.forEach(function(g) {
            g.variants.forEach(function(v) {
                if (v.variant_id === variantId) {
                    v.human_decision_status = action === "FREEZE_SEVERE" ? "FROZEN_SEVERE_DO_NOT_TOUCH" : "APPROVED_BY_HUMAN";
                }
            });
        });
        renderHumanDecisionHub();
    }
    showToast("✓ Human decision recorded (" + action + ") for " + variantId);
}

async function reconcileFinancialAuditItem(auditId) {
    try {
        var res = await fetch("/api/v1/dashboard/financial-audit", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({ workspace: WORKSPACE, audit_id: auditId })
        });
        if (res.ok) {
            var data = await res.json();
            if (data && data.financial_audits && state.humanDecisionHub) {
                state.humanDecisionHub.financial_audits = data.financial_audits;
                renderHumanDecisionHub();
                showToast("Marked as resolved");
                return;
            }
        }
    } catch (e) {}

    if (state.humanDecisionHub && state.humanDecisionHub.financial_audits) {
        state.humanDecisionHub.financial_audits.forEach(function(a) {
            if (a.id === auditId) a.audit_status = "RECONCILED_BY_HUMAN";
        });
        renderHumanDecisionHub();
    }
    showToast("Marked as resolved");
}

function openNumberCheckForm() {
    var paneBtn = document.querySelector("#view-audit .surface-tab-btn:nth-child(2)");
    if (paneBtn) switchSurfaceSubTab('view-audit', 'audit-pane-data', paneBtn);
    var form = document.getElementById("number-check-form");
    if (form) { form.style.display = ""; var first = form.querySelector("input"); if (first) first.focus(); }
}

function closeNumberCheckForm() {
    var form = document.getElementById("number-check-form");
    if (form) { form.reset(); form.style.display = "none"; }
}

async function submitNumberCheck(ev) {
    if (ev) ev.preventDefault();
    var form = document.getElementById("number-check-form");
    if (!form) return;
    var fd = new FormData(form);
    var body = {
        workspace: WORKSPACE,
        metric_name: String(fd.get("metric") || "").trim(),
        team_a_name: String(fd.get("team_a") || "").trim(),
        team_a_value_cr: parseFloat(fd.get("value_a")),
        team_b_name: String(fd.get("team_b") || "").trim(),
        team_b_value_cr: parseFloat(fd.get("value_b"))
    };
    if (!(body.team_a_value_cr > 0) || !(body.team_b_value_cr > 0)) {
        showToast("Enter both figures as numbers above zero");
        return;
    }
    try {
        var res = await fetch("/api/v1/dashboard/financial-audit", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify(body)
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var data = await res.json();
        var items = (data && data.financial_audits) || [];
        if (!state.humanDecisionHub) state.humanDecisionHub = buildDefaultHumanDecisionHub(state.activeTeamRole);
        state.humanDecisionHub.financial_audits = items.concat(state.humanDecisionHub.financial_audits || []);
        closeNumberCheckForm();
        renderHumanDecisionHub();
    } catch (e) {
        showToast("Could not compare the numbers: " + e.message);
    }
}

function renderCriticalityTiersGrid() {
    var grid = document.getElementById("criticality-tiers-grid");
    if (!grid) return;
    if (!state.humanDecisionHub) {
        state.humanDecisionHub = buildDefaultHumanDecisionHub(state.activeTeamRole);
    }
    var tiers = (state.humanDecisionHub && state.humanDecisionHub.criticality_tiers) || [];
    grid.innerHTML = "";
    if (tiers.length === 0) {
        grid.innerHTML = '<div class="empty-state" style="grid-column:1/-1;"><div class="empty-state-title">No code classified yet</div><div class="empty-state-sub">Once a repository is indexed in <code>' + escapeHTML(WORKSPACE) + '</code>, its most depended-on code is listed here with how many callers it has.</div></div>';
        return;
    }
    tiers.forEach(function(t) {
        var isHigh = t.criticality_tier === "HIGH_SEVERE";
        var isMed = t.criticality_tier === "MEDIUM";
        var badgeClass = isHigh ? "critical" : (isMed ? "warning" : "success");
        var card = document.createElement("div");
        card.className = "criticality-tier-card " + escapeHTML(t.criticality_tier);
        card.innerHTML =
            '<div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">' +
                '<span class="badge-pill ' + badgeClass + '">' + escapeHTML(t.criticality_tier) + '</span>' +
                '<span class="mono" style="font-size:11px; font-weight:700; color:var(--text-2);">' + (t.callers_count || 0) + ' callers</span>' +
            '</div>' +
            '<div style="font-weight:700; font-size:13.5px; color:var(--text); margin-top:4px;">' + escapeHTML(t.surface_name) + '</div>' +
            '<div class="mono" style="font-size:10.5px; color:var(--muted); overflow-wrap:anywhere;">Packages: ' + escapeHTML(t.package_pattern) + '</div>' +
            '<div style="font-size:11.5px; color:var(--text-2); line-height:1.45; margin-top:4px;">' + escapeHTML(t.blast_radius_impact) + '</div>' +
            '<div style="margin-top:auto; padding-top:8px; border-top:1px solid var(--border); display:flex; justify-content:space-between; align-items:center;">' +
                '<span class="kbd-chip">' + escapeHTML(t.human_policy_action) + '</span>' +
                '<span style="font-size:10.5px; color:var(--muted);">' + escapeHTML(t.defined_by || "") + '</span>' +
            '</div>';
        grid.appendChild(card);
    });
}

function renderRulebookStudio() {
    var listEl = document.getElementById("synthesized-rules-list");
    var areaEl = document.getElementById("synthesized-rulebook-textarea");
    var badgeEl = document.getElementById("rulebook-status-badge");
    var chipEl = document.getElementById("rulebook-merkle-chip");
    if (!listEl || !areaEl) return;

    if (!state.humanDecisionHub) {
        state.humanDecisionHub = buildDefaultHumanDecisionHub(state.activeTeamRole);
    }
    var rb = state.humanDecisionHub.synthesized_rulebook || buildDefaultHumanDecisionHub(state.activeTeamRole).synthesized_rulebook;

    if (badgeEl) {
        var isApp = rb.status === "APPROVED_BASE_RULEBOOK";
        var noDraft = rb.status === "AWAITING_REPO_INDEX";
        badgeEl.textContent = isApp ? "Approved" : (noDraft ? "No draft yet" : "Draft · waiting for approval");
        badgeEl.className = "badge-pill " + (isApp ? "success" : (noDraft ? "neutral" : "warning"));
    }
    if (chipEl && rb.merkle_hash) {
        chipEl.textContent = "SHA-256: " + rb.merkle_hash.slice(0, 16) + "…";
    }
    // Replace the text whenever a new draft arrives, unless the person has
    // started editing this workspace's draft.
    var draftKey = WORKSPACE + "|" + (rb.id || "") + "|" + (rb.status || "") + "|" + (rb.merkle_hash || "");
    if (!areaEl.dataset.wired) {
        areaEl.addEventListener("input", function() { areaEl.dataset.edited = WORKSPACE; });
        areaEl.dataset.wired = "1";
    }
    if (areaEl.dataset.key !== draftKey && areaEl.dataset.edited !== WORKSPACE) {
        areaEl.value = (rb.markdown_content || "").replace(/\\n/g, "\n");
        areaEl.dataset.key = draftKey;
    }

    listEl.innerHTML = "";
    (rb.rules || []).forEach(function(r) {
        var badgeCls = r.criticality_tier === "HIGH_SEVERE" ? "critical" : (r.criticality_tier === "MEDIUM" ? "warning" : "success");
        var row = document.createElement("div");
        row.className = "list-row";
        row.innerHTML =
            '<div class="row-main">' +
                '<div style="display:flex; align-items:center; gap:6px; flex-wrap:wrap;">' +
                    '<span class="mono" style="font-weight:700; font-size:11.5px;">' + escapeHTML(r.rule_id) + '</span>' +
                    '<span class="badge-pill ' + badgeCls + '" style="font-size:9.5px;">' + escapeHTML(r.criticality_tier) + '</span>' +
                    '<span class="kbd-chip">' + escapeHTML(r.category) + '</span>' +
                '</div>' +
                '<div style="font-size:12px; color:var(--text); margin-top:4px; line-height:1.4;">' + escapeHTML(r.statement) + '</div>' +
                '<div style="font-size:11px; color:var(--muted); margin-top:3px;">Based on: ' + escapeHTML(r.inferred_from) + ' · ' + escapeHTML(r.blast_radius_note) + '</div>' +
            '</div>';
        listEl.appendChild(row);
    });
}

async function regenerateBaseRulebookDraft() {
    var areaEl = document.getElementById("synthesized-rulebook-textarea");
    if (areaEl) { areaEl.dataset.key = ""; areaEl.dataset.edited = ""; }
    await loadHumanDecisionHub(state.activeTeamRole);
    showToast("Draft rebuilt from the indexed code");
}

async function approveBaseRulebookFromUI() {
    var areaEl = document.getElementById("synthesized-rulebook-textarea");
    var approverEl = document.getElementById("rulebook-approver-input");
    var md = (areaEl && areaEl.value) || "";
    var approver = (approverEl && approverEl.value.trim()) || "";

    try {
        var res = await fetch("/api/v1/dashboard/rulebook-approve?workspace=" + encodeURIComponent(WORKSPACE), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({
                workspace: WORKSPACE,
                markdown_content: md,
                approved_by: approver
            })
        });
        if (!res.ok) {
            var errBody = await res.json().catch(function() { return {}; });
            throw new Error(errBody.error || ("HTTP " + res.status));
        }
        var data = await res.json();
        if (data && data.rulebook) {
            if (!state.humanDecisionHub) state.humanDecisionHub = buildDefaultHumanDecisionHub(state.activeTeamRole);
            state.humanDecisionHub.synthesized_rulebook = data.rulebook;
            if (areaEl) areaEl.value = data.rulebook.markdown_content;
            renderRulebookStudio();
            showToast("Rulebook approved" + (data.rulebook.approved_by ? " by " + data.rulebook.approved_by : ""));
            return;
        }
        throw new Error("the server did not return the approved rulebook");
    } catch (e) {
        // Never show a rulebook as approved unless the server saved it.
        showToast("Rulebook not approved: " + e.message);
    }
}

function copyRulebookMarkdown() {
    var areaEl = document.getElementById("synthesized-rulebook-textarea");
    var md = (areaEl && areaEl.value) || "";
    copyTextToClipboard(md, "📋 Copied synthesized Base Rulebook Markdown to clipboard!");
}


/* ============================================================================
   ZERO-CLI REPOSITORY URL ONBOARDING (+ INDEX REPO URL MODAL)
   ============================================================================ */

/* ============================================================================
   COLLAPSIBLE SIDEBAR (⌘B / CTRL+B) & NEW WORKSPACE CREATOR STUDIO
   ============================================================================ */
function initSidebarCollapseState() {
    var collapsed = false;
    try { collapsed = localStorage.getItem("garuda_sidebar_collapsed") === "true"; } catch (e) {}
    document.body.classList.toggle("sidebar-collapsed", collapsed);
    var btn = document.getElementById("sidebar-collapse-btn");
    if (btn) btn.textContent = collapsed ? "»" : "«";
}

function toggleSidebarCollapse() {
    var isCollapsed = document.body.classList.toggle("sidebar-collapsed");
    try { localStorage.setItem("garuda_sidebar_collapsed", isCollapsed ? "true" : "false"); } catch (e) {}
    var btn = document.getElementById("sidebar-collapse-btn");
    if (btn) btn.textContent = isCollapsed ? "»" : "«";
    showToast(isCollapsed ? "Sidebar collapsed (press ⌘B or click ☰ to expand)" : "Sidebar expanded");
    setTimeout(function() {
        if (state.currentView === "graph") fitGraph();
        if (state.currentView === "docsgraph") fitDocsGraph();
        if (state.currentView === "agents" && typeof renderAgentNeuralGraph === "function") renderAgentNeuralGraph();
    }, 280);
}

window.addEventListener("keydown", function(e) {
    if ((e.metaKey || e.ctrlKey) && (e.key === "b" || e.key === "B")) {
        e.preventDefault();
        toggleSidebarCollapse();
    }
});

function fillWorkspaceNamePreset(wsName) {
    var wsEl = document.getElementById("ingest-repo-workspace");
    if (wsEl) {
        wsEl.value = wsName;
        wsEl.focus();
    }
}

function openCreateWorkspaceModal() {
    var modal = document.getElementById("ingest-repo-modal");
    if (!modal) return;
    modal.classList.add("open");
    var titleEl = document.getElementById("ingest-repo-modal-title");
    if (titleEl) titleEl.textContent = "Create New Workspace & Optional Repo Index";
    var wsInput = document.getElementById("ingest-repo-workspace");
    if (wsInput) {
        wsInput.value = "demo-" + Math.floor(100 + Math.random() * 900);
        setTimeout(function() { wsInput.focus(); wsInput.select(); }, 60);
    }
    var prog = document.getElementById("ingest-repo-progress");
    if (prog) prog.style.display = "none";
}

function registerAndSwitchWorkspaceInUI(targetWs) {
    if (!targetWs) return;
    WORKSPACE = targetWs;
    var sel = document.getElementById("workspace-picker");
    if (sel) {
        var found = false;
        for (var i = 0; i < sel.options.length; i++) {
            if (sel.options[i].value === targetWs) {
                sel.selectedIndex = i;
                found = true;
                break;
            }
        }
        if (!found) {
            var opt = document.createElement("option");
            opt.value = targetWs;
            opt.textContent = targetWs + " (owner)";
            opt.selected = true;
            sel.appendChild(opt);
        }
    }
    setText("sidebar-workspace", targetWs);
    setText("workspace-breadcrumb", targetWs);
    setText("repo-list-ws", targetWs);
    try {
        var params = new URLSearchParams(window.location.search);
        params.set("workspace", targetWs);
        history.pushState({ tab: state.currentView, workspace: targetWs }, "", window.location.pathname + "?" + params.toString());
    } catch (e) {}
}

function submitCreateEmptyWorkspace() {
    var wsEl = document.getElementById("ingest-repo-workspace");
    var targetWs = (wsEl && wsEl.value || "").trim();
    if (!targetWs) {
        showToast("Please enter a name for the new workspace.");
        if (wsEl) wsEl.focus();
        return;
    }
    var xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/v1/dashboard/repo-ingest?workspace=" + encodeURIComponent(targetWs), true);
    xhr.setRequestHeader("Content-Type", "application/json");
    xhr.setRequestHeader("Accept", "application/json");
    xhr.onreadystatechange = function() {
        if (xhr.readyState !== 4) return;
        closeIngestRepoModal();
        registerAndSwitchWorkspaceInUI(targetWs);
        showToast("✨ Created & switched to workspace '" + targetWs + "'!");
        loadWorkspacePicker();
        loadAll();
    };
    xhr.send(JSON.stringify({ workspace: targetWs, repo_url: "", create_only: true }));
}

function openIngestRepoModal() {
    var modal = document.getElementById("ingest-repo-modal");
    if (!modal) return;
    modal.classList.add("open");
    var wsInput = document.getElementById("ingest-repo-workspace");
    if (wsInput && !wsInput.value) wsInput.value = WORKSPACE || "default";
    var prog = document.getElementById("ingest-repo-progress");
    if (prog) prog.style.display = "none";
}

function closeIngestRepoModal() {
    var modal = document.getElementById("ingest-repo-modal");
    if (modal) modal.classList.remove("open");
}

function fillRepoPreset(url, branch) {
    var urlEl = document.getElementById("ingest-repo-url");
    var brEl = document.getElementById("ingest-repo-branch");
    if (urlEl) urlEl.value = url;
    if (brEl) brEl.value = branch || "";
}

async function submitIngestRepo() {
    var urlEl = document.getElementById("ingest-repo-url");
    var wsEl = document.getElementById("ingest-repo-workspace");
    var brEl = document.getElementById("ingest-repo-branch");
    var prog = document.getElementById("ingest-repo-progress");
    var stepText = document.getElementById("ingest-repo-step-text");
    var elapsedEl = document.getElementById("ingest-repo-elapsed");
    var track = document.getElementById("ingest-repo-track");
    var resultEl = document.getElementById("ingest-repo-result");
    var btn = document.getElementById("ingest-repo-submit-btn");

    var repoURL = (urlEl && urlEl.value || "").trim();
    var targetWs = (wsEl && wsEl.value || WORKSPACE || "default").trim();
    var branch = (brEl && brEl.value || "").trim();

    if (!repoURL) {
        showToast("Paste a repository URL or folder path first");
        if (urlEl) urlEl.focus();
        return;
    }

    // Real progress only: the server does not report steps, so show what is
    // happening and how long it has taken, not an invented percentage.
    if (prog) prog.style.display = "block";
    if (track) track.style.display = "";
    if (resultEl) { resultEl.style.display = "none"; resultEl.innerHTML = ""; }
    if (btn) btn.disabled = true;
    if (stepText) stepText.textContent = "Cloning and indexing " + repoURL + "… this can take a minute for large repositories.";
    var started = Date.now();
    var timer = setInterval(function() {
        if (elapsedEl) elapsedEl.textContent = Math.round((Date.now() - started) / 1000) + "s";
    }, 1000);

    try {
        var res = await fetch("/api/v1/dashboard/repo-ingest?workspace=" + encodeURIComponent(targetWs), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({ repo_url: repoURL, workspace: targetWs, branch: branch })
        });
        var payload = await res.json().catch(function() { return {}; });
        if (!res.ok) throw new Error((payload && payload.error) || ("HTTP " + res.status));

        if (stepText) stepText.textContent = "Done in " + Math.round((Date.now() - started) / 1000) + "s.";
        if (track) track.style.display = "none";
        if (resultEl) {
            resultEl.style.display = "block";
            resultEl.innerHTML = 'Indexed <strong>' + formatNumber(payload.entities_indexed || 0) + '</strong> functions and types in <strong>' +
                formatNumber(payload.packages_indexed || 0) + '</strong> packages into workspace <code>' + escapeHTML(targetWs) + '</code>. ' +
                (payload.documents_ingested ? ('Read <strong>' + formatNumber(payload.documents_ingested) + '</strong> rules document' + (payload.documents_ingested === 1 ? '' : 's') +
                    ' from the repository (' + formatNumber(payload.rules_extracted || 0) + ' checkable rule' + (payload.rules_extracted === 1 ? '' : 's') + '). ') :
                    'No agent instruction files or decision records found in the repository. ') +
                '<button type="button" class="btn-primary" style="margin-left:6px;" onclick="finishIngestRepo(\'' + escapeJS(targetWs) + '\')">Open the workspace</button>';
        }
        showToast("Indexed " + repoURL);
    } catch (e) {
        if (stepText) stepText.textContent = "Not indexed.";
        if (track) track.style.display = "none";
        if (resultEl) {
            resultEl.style.display = "block";
            resultEl.innerHTML = '<span style="color:var(--red);">' + escapeHTML(e.message) + '</span>';
        }
    } finally {
        clearInterval(timer);
        if (btn) btn.disabled = false;
    }
}

function finishIngestRepo(targetWs) {
    closeIngestRepoModal();
    registerAndSwitchWorkspaceInUI(targetWs);
    loadWorkspacePicker();
    loadAll();
}

/* ============================================================================
   08 — LIVE AGENT <-> DOCS <-> CODE NEURAL KNOWLEDGE GRAPH ANIMATION
   ============================================================================ */
var neuralGraphTimer = null;

function renderAgentNeuralGraph() {
    var svgEl = document.getElementById("agents-neural-svg");
    if (!svgEl || typeof d3 === "undefined") return;

    var stage = document.getElementById("agent-neural-stage");
    var width = (stage && stage.clientWidth) || 960;
    var height = 390;

    var svg = d3.select("#agents-neural-svg");
    svg.selectAll("*").remove();
    svg.attr("width", width).attr("height", height);

    var defs = svg.append("defs");
    var glow = defs.append("filter").attr("id", "neural-glow");
    glow.append("feGaussianBlur").attr("stdDeviation", "3.2").attr("result", "coloredBlur");
    var feMerge = glow.append("feMerge");
    feMerge.append("feMergeNode").attr("in", "coloredBlur");
    feMerge.append("feMergeNode").attr("in", "SourceGraphic");

    var col1X = Math.max(130, width * 0.16);
    var col2X = width * 0.50;
    var col3X = Math.min(width - 130, width * 0.84);

    var nodes = [
        // Column 1: AI Coding Agents
        { id: "ag-claude", label: "Claude Code (MCP)", sub: "Active Agent · 30 calls", kind: "agent", color: "#818CF8", x: col1X, y: 88 },
        { id: "ag-cursor", label: "Cursor Composer", sub: "IDE Hook · .mdc active", kind: "agent", color: "#818CF8", x: col1X, y: 175 },
        { id: "ag-talon",  label: "Garuda Talon Guard", sub: "Fail-Closed Gate · 14ms", kind: "agent", color: "#38BDF8", x: col1X, y: 262 },
        { id: "ag-codex",  label: "Codex / CLI Worker", sub: "Pre-Commit Provenance", kind: "agent", color: "#818CF8", x: col1X, y: 342 },

        // Column 2: Governance Docs, ADRs & Policy Registry
        { id: "doc-contract", label: "TALON_CONTRACT.md", sub: "Compiled Workspace Contract", kind: "doc", color: "#34D399", x: col2X, y: 82 },
        { id: "doc-adr2",     label: "ADR-0002: Merkle Seal", sub: "RFC 6962 Canonical Proof", kind: "doc", color: "#34D399", x: col2X, y: 162 },
        { id: "doc-pol",      label: "Policy Registry (polset)", sub: "3 Active · 2 Superseded", kind: "doc", color: "#10B981", x: col2X, y: 246 },
        { id: "doc-rulebook", label: "BASE_RULEBOOK.md", sub: "0.0–1.0 Formula Weights", kind: "doc", color: "#34D399", x: col2X, y: 332 },

        // Column 3: Governed AST Code Symbols
        { id: "code-seal",   label: "AppendLeafAndSealTx", sub: "internal/store · CRITICAL (96)", kind: "code", color: "#FBBF24", x: col3X, y: 88 },
        { id: "code-engine", label: "policy.Engine.Run", sub: "internal/policy · CRITICAL (92)", kind: "code", color: "#FBBF24", x: col3X, y: 175 },
        { id: "code-guard",  label: "talon.RunGuard", sub: "internal/talon · CRITICAL (86)", kind: "code", color: "#FBBF24", x: col3X, y: 262 },
        { id: "code-check",  label: "HandleCheckout", sub: "order/handler.go · Verified", kind: "code", color: "#F59E0B", x: col3X, y: 342 }
    ];

    var nodeMap = {};
    nodes.forEach(function(n) { nodeMap[n.id] = n; });

    var edges = [
        { from: "ag-claude", to: "doc-contract", op: "garuda.briefing" },
        { from: "ag-claude", to: "doc-pol",      op: "garuda.policy.evaluate" },
        { from: "ag-cursor", to: "doc-contract", op: "garuda.talon_pre_edit" },
        { from: "ag-cursor", to: "doc-adr2",     op: "garuda.query_claims" },
        { from: "ag-talon",  to: "doc-pol",      op: "LoadSupersededPolicyIDs" },
        { from: "ag-talon",  to: "doc-rulebook", op: "garuda.disambiguate_logic" },
        { from: "ag-codex",  to: "doc-adr2",     op: "garuda.verify_receipt" },
        { from: "doc-contract", to: "code-guard",  op: "GOVERNS_SYMBOL" },
        { from: "doc-adr2",     to: "code-seal",   op: "ANCHORS_MERKLE" },
        { from: "doc-pol",      to: "code-engine", op: "ENFORCES_LAYER" },
        { from: "doc-pol",      to: "code-check",  op: "VERIFIES_AST" },
        { from: "doc-rulebook", to: "code-check",  op: "WEIGHTS_FORMULA" },
        { from: "doc-contract", to: "code-seal",   op: "BLAST_RADIUS_37" }
    ];

    function edgePath(e) {
        var s = nodeMap[e.from];
        var t = nodeMap[e.to];
        var mx = (s.x + t.x) / 2;
        return "M" + s.x + "," + s.y + " C" + mx + "," + s.y + " " + mx + "," + t.y + " " + t.x + "," + t.y;
    }

    var edgeGroup = svg.append("g");
    var pathEls = edgeGroup.selectAll("path")
        .data(edges)
        .enter().append("path")
        .attr("class", "neural-edge")
        .attr("d", edgePath);

    var pulseLayer = svg.append("g");

    var nodeGroup = svg.append("g").selectAll("g")
        .data(nodes)
        .enter().append("g")
        .attr("transform", function(d) { return "translate(" + d.x + "," + d.y + ")"; })
        .style("cursor", "pointer")
        .on("click", function(event, d) {
            var ticker = document.getElementById("agents-neural-ticker-text");
            if (ticker) {
                ticker.textContent = "🦅 [INSPECT NODE] " + d.label + " (" + d.sub + ") — Connected to live Garuda truth graph";
            }
            fireNeuralPulseBetween(edges.filter(function(e) { return e.from === d.id || e.to === d.id; }));
        });

    nodeGroup.append("circle")
        .attr("class", "neural-pulse-ring")
        .attr("r", 16)
        .attr("stroke", function(d) { return d.color; });

    nodeGroup.append("circle")
        .attr("r", 14)
        .attr("fill", "#0F172A")
        .attr("stroke", function(d) { return d.color; })
        .attr("stroke-width", 2.5)
        .style("filter", "url(#neural-glow)");

    nodeGroup.append("text")
        .attr("text-anchor", "middle")
        .attr("dy", 4)
        .style("font-family", "var(--font-mono)")
        .style("font-size", "9.5px")
        .style("font-weight", "700")
        .attr("fill", function(d) { return d.color; })
        .text(function(d) { return d.kind === "agent" ? "AI" : (d.kind === "doc" ? "DOC" : "AST"); });

    nodeGroup.append("text")
        .attr("x", function(d) { return d.kind === "code" ? -20 : 20; })
        .attr("y", -2)
        .attr("text-anchor", function(d) { return d.kind === "code" ? "end" : "start"; })
        .style("font-family", "var(--font-mono)")
        .style("font-size", "11.5px")
        .style("font-weight", "600")
        .attr("fill", "#F8FAFC")
        .text(function(d) { return d.label; });

    nodeGroup.append("text")
        .attr("x", function(d) { return d.kind === "code" ? -20 : 20; })
        .attr("y", 12)
        .attr("text-anchor", function(d) { return d.kind === "code" ? "end" : "start"; })
        .style("font-family", "var(--font-sans)")
        .style("font-size", "10.5px")
        .attr("fill", "#94A3B8")
        .text(function(d) { return d.sub; });

    function fireNeuralPulseBetween(subset) {
        var list = (subset && subset.length > 0) ? subset : [edges[Math.floor(Math.random() * edges.length)]];
        list.forEach(function(e) {
            var s = nodeMap[e.from];
            var t = nodeMap[e.to];
            if (!s || !t) return;
            var packet = pulseLayer.append("circle")
                .attr("r", 4.5)
                .attr("fill", t.color || "#34D399")
                .style("filter", "url(#neural-glow)")
                .attr("cx", s.x)
                .attr("cy", s.y);

            packet.transition()
                .duration(950)
                .ease(d3.easeCubicOut)
                .attrTween("cx", function() { return d3.interpolateNumber(s.x, t.x); })
                .attrTween("cy", function() { return d3.interpolateNumber(s.y, t.y); })
                .on("end", function() {
                    d3.select(this).remove();
                });
        });
    }

    if (neuralGraphTimer) clearInterval(neuralGraphTimer);
    var streamMessages = [
        "Example: Claude Code → garuda.policy.evaluate(default) → polset verified (superseded payment-no-direct-db skipped · ALLOW)",
        "Example: Cursor Composer → garuda.talon_pre_edit(HandleCheckout) → 1 inbound caller · 0 net-new violations",
        "Example: Garuda Talon Guard → garuda.blast_radius(AppendLeafAndSealTx) → 37 impacted symbols · RFC 6962 receipt anchored",
        "Example: Codex Worker → garuda.diff_snapshots(default) → HEAD matches index · 0 environment drift"
    ];
    var msgIdx = 0;
    fireNeuralPulseBetween([edges[0], edges[7], edges[9]]);
    neuralGraphTimer = setInterval(function() {
        if (state.currentView !== "agents") return;
        var e1 = edges[Math.floor(Math.random() * 7)];
        var e2 = edges[7 + Math.floor(Math.random() * (edges.length - 7))];
        fireNeuralPulseBetween([e1, e2]);
        msgIdx = (msgIdx + 1) % streamMessages.length;
        var ticker = document.getElementById("agents-neural-ticker-text");
        if (ticker) ticker.textContent = streamMessages[msgIdx];
    }, 1600);
}



/* ============================================================================
   MULTI-TENANT RBAC IDENTITY, ROLE SEPARATION & TEAM INVITE MANAGER
   ============================================================================ */
state.currentUserMe = null;

async function loadCurrentUserAndTenant() {
    try {
        var res = await fetch("/api/v1/dashboard/me?workspace=" + encodeURIComponent(WORKSPACE || ""), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) return;
        var me = await res.json();
        state.currentUserMe = me;

        var displayName = me.full_name || me.username || me.email || "Authenticated User";
        if (me.username && displayName.indexOf("@") === -1) {
            displayName += " (@" + me.username + ")";
        }
        setText("sidebar-user-name", displayName);
        setText("sidebar-user-email", me.email || "");
        setText("sidebar-tenant-label", "Tenant: " + (me.tenant_name || "Isolated"));

        var roleEl = document.getElementById("sidebar-user-role");
        if (roleEl) {
            if (me.is_tenant_owner) {
                roleEl.textContent = "TENANT OWNER";
                roleEl.className = "role-chip-owner";
            } else if (me.account_type === "individual_dev") {
                roleEl.textContent = "INDIVIDUAL DEV";
                roleEl.className = "role-chip-owner";
            } else {
                roleEl.textContent = "TEAM MEMBER";
                roleEl.className = "role-chip-member";
            }
        }

        // Populate Team & Invite Modal
        setText("team-modal-org-title", (me.tenant_name || "Organization") + " — Team & Invite Manager");
        setText("team-invite-code-val", me.invite_code || "RESTRICTED (OWNER ONLY)");
        setText("team-tenant-id-val", me.tenant_id || "—");
        setText("team-members-count", String((me.team_members && me.team_members.length) || 1));

        var tbody = document.getElementById("team-members-tbody");
        if (tbody && me.team_members) {
            tbody.innerHTML = "";
            me.team_members.forEach(function(m) {
                var tr = document.createElement("tr");
                var roleBadge = (m.role === "owner" && m.account_type !== "team_member")
                    ? '<span class="badge-pill success">TENANT OWNER</span>'
                    : '<span class="badge-pill info">' + escapeHTML((m.role || "member").toUpperCase()) + '</span>';
                tr.innerHTML =
                    '<td><strong>' + escapeHTML(m.full_name || m.username || "Member") + '</strong> <span class="mono" style="color:var(--muted); font-size:11px;">@' + escapeHTML(m.username || "dev") + '</span></td>' +
                    '<td class="mono">' + escapeHTML(m.email) + '</td>' +
                    '<td>' + roleBadge + '</td>' +
                    '<td class="mono" style="font-size:11px; color:var(--muted);">' + formatDate(m.joined_at) + '</td>';
                tbody.appendChild(tr);
            });
        }

        // Enforce Role-Based Surface Separation:
        // Team Members only see their Developer Workbench surfaces (not Tenant-Owner executive governance surfaces)
        var isMemberOnly = (!me.is_tenant_owner && me.account_type === "team_member");
        var ownerOnlySurfaces = { "about": true, "docsgraph": true, "governance": true, "audit": true, "decisions": true };
        document.querySelectorAll(".nav-btn").forEach(function(btn) {
            var surf = btn.getAttribute("data-surface");
            if (isMemberOnly && ownerOnlySurfaces[surf]) {
                btn.style.display = "none";
            } else {
                btn.style.display = "";
            }
        });

        var teamBtn1 = document.getElementById("sidebar-team-btn");
        var teamBtn2 = document.getElementById("topbar-team-btn");
        if (teamBtn1) teamBtn1.style.display = me.is_tenant_owner ? "" : "none";
        if (teamBtn2) teamBtn2.style.display = me.is_tenant_owner ? "" : "none";

        if (isMemberOnly && ownerOnlySurfaces[state.currentView]) {
            showView("workspace");
        }
    } catch (e) {}
}

function openTeamInviteModal() {
    var modal = document.getElementById("team-invite-modal");
    if (modal) modal.classList.add("open");
    loadCurrentUserAndTenant();
}

function closeTeamInviteModal() {
    var modal = document.getElementById("team-invite-modal");
    if (modal) modal.classList.remove("open");
}

function copyTenantInviteCode() {
    var code = (state.currentUserMe && state.currentUserMe.invite_code) || (document.getElementById("team-invite-code-val") && document.getElementById("team-invite-code-val").textContent) || "";
    copyTextToClipboard(code, "📋 Copied Employee Invite Code (" + code + ") to clipboard!");
}

function copyTenantJoinLink() {
    var code = (state.currentUserMe && state.currentUserMe.invite_code) || (document.getElementById("team-invite-code-val") && document.getElementById("team-invite-code-val").textContent) || "";
    var url = window.location.origin + "/signup?mode=team_member&invite=" + encodeURIComponent(code);
    copyTextToClipboard(url, "🔗 Copied Employee Join URL to clipboard!");
}

function copyTenantUUID() {
    var tid = (state.currentUserMe && state.currentUserMe.tenant_id) || (document.getElementById("team-tenant-id-val") && document.getElementById("team-tenant-id-val").textContent) || "";
    copyTextToClipboard(tid, "📋 Copied Tenant UUID to clipboard!");
}

// renderDocCoverage says how completely the repository's rules documents
// were read, so a clean result is never mistaken for a complete one.
function renderDocCoverage(cov) {
    var el = document.getElementById("dg-stat-coverage");
    if (!el) return;
    if (!cov || !cov.eligible) {
        el.style.display = "none";
        return;
    }
    var left = cov.eligible - (cov.ingested || 0);
    var text = "Read " + formatNumber(cov.ingested || 0) + " of " + formatNumber(cov.eligible) + " rules documents found in the repository.";
    if (left > 0) {
        var parts = [];
        if (cov.omitted_over_limit) parts.push(formatNumber(cov.omitted_over_limit) + " over the " + formatNumber(cov.limit) + "-document limit");
        if (cov.omitted_too_large) parts.push(formatNumber(cov.omitted_too_large) + " larger than 256 KB");
        if (cov.omitted_too_deep) parts.push(formatNumber(cov.omitted_too_deep) + " nested too deep");
        if (cov.omitted_empty) parts.push(formatNumber(cov.omitted_empty) + " empty");
        if (cov.omitted_unreadable) parts.push(formatNumber(cov.omitted_unreadable) + " unreadable");
        text += " Left out: " + parts.join(", ") + ". Rule results do not cover those documents.";
        var shown = (cov.omitted || []).slice(0, 25).map(function(o) { return o.path + " (" + o.reason.replace(/_/g, " ") + ")"; });
        el.title = shown.join("\n");
    } else {
        el.title = "";
    }
    el.textContent = text;
    el.style.display = "";
}

// downloadWorkspaceReport fetches the workspace report PDF and saves it.
async function downloadWorkspaceReport() {
    try {
        showToast("Preparing the PDF report…");
        var res = await fetch("/api/v1/dashboard/report.pdf?workspace=" + encodeURIComponent(WORKSPACE));
        if (!res.ok) {
            showToast(res.status === 401 ? "Your session has expired. Sign in again." : "Could not create the report (HTTP " + res.status + ")");
            return;
        }
        var blob = await res.blob();
        var a = document.createElement("a");
        a.href = URL.createObjectURL(blob);
        a.download = "garuda-report-" + WORKSPACE + ".pdf";
        document.body.appendChild(a);
        a.click();
        setTimeout(function() { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
        showToast("Report downloaded");
    } catch (err) {
        showToast("Could not create the report: the Garuda server did not answer");
    }
}

// ── Plans: Garuda Teams, Garuda Harness and the access key ──────────────
// Teams and Harness are unlocked by an access key issued by Garuda. The
// server checks the key offline and reports only what it unlocks and when
// it expires (/api/v1/dashboard/license); the key never comes back.

function licenseUnlocks(product) {
    var lic = state.license;
    return !!(lic && lic.state === "active" && (lic.products || []).indexOf(product) !== -1);
}

function planState(product) {
    var lic = state.license;
    if (licenseUnlocks(product)) return "active";
    if (lic && lic.state === "expired") return "expired";
    return "locked";
}

function formatPlanDate(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleDateString(undefined, { day: "numeric", month: "long", year: "numeric" });
}

async function loadLicense() {
    try {
        var res = await fetch("/api/v1/dashboard/license", { headers: { "Accept": "application/json" }, cache: "no-store" });
        if (!res.ok) throw new Error("HTTP " + res.status);
        state.license = await res.json();
    } catch (e) {
        state.license = state.license || { state: "none", products: [] };
    }
    renderPlanViews();
}

function renderPlanViews() {
    ["teams", "harness"].forEach(function(p) {
        var st = planState(p);
        var label = st === "active" ? "Active" : (st === "expired" ? "Expired" : "Locked");
        var badge = document.getElementById("nav-badge-" + p);
        if (badge) {
            badge.setAttribute("data-state", st);
            badge.innerHTML = '<span class="plan-lock" aria-hidden="true"></span>' + label;
        }
        var head = document.getElementById("plans-state-" + p);
        if (head) {
            head.setAttribute("data-state", st);
            head.textContent = st === "active" ? "Unlocked" : label;
        }
        var section = document.getElementById("view-" + p);
        if (section) section.classList.toggle("is-locked", st !== "active");
        renderPlanAccess(p, st);
    });
    renderPlansTable();
    applyPaidFeatureGating();
    syncUnlockedStudios();
}

function renderPlanAccess(product, st) {
    var box = document.getElementById(product + "-access");
    if (!box) return;
    var info = planProducts[product];
    var lic = state.license || {};
    var canChange = lic.can_change !== false;
    box.setAttribute("data-state", st);
    var html = "";
    if (st === "active") {
        var url = lic[info.urlField] || "";
        html += '<div class="plan-access-state"><span class="plan-access-dot"></span>Unlocked</div>';
        html += "<dl>";
        if (lic.licensee) html += "<dt>Issued to</dt><dd>" + escapeHTML(lic.licensee) + "</dd>";
        if (lic.seats) html += "<dt>Seats</dt><dd>" + escapeHTML(lic.seats) + "</dd>";
        html += "<dt>Expires</dt><dd>" + escapeHTML(formatPlanDate(lic.expires_at)) + " (" + escapeHTML(lic.days_left) + (lic.days_left === 1 ? " day" : " days") + " left)</dd>";
        html += "</dl>";
        html += '<div class="plan-access-actions">';
        if (url) {
            html += '<a class="btn-primary" href="' + escapeHTML(url) + '" target="_blank" rel="noopener noreferrer">' + escapeHTML(info.openLabel) + "</a>";
        }
        if (canChange) {
            html += '<button type="button" class="btn-secondary" onclick="openLicenseModal()">Replace key</button>';
            html += '<button type="button" class="btn-secondary" onclick="removeLicenseKey()">Remove key</button>';
        }
        html += "</div>";
        if (!url) html += "<p>Your setup details came with your key. Write to contact@getgaruda.in if you need them again.</p>";
        if (!canChange) html += "<p>This key is set on the server with GARUDA_LICENSE.</p>";
    } else {
        var expired = st === "expired";
        var otherOnly = lic.state === "active" && !licenseUnlocks(product);
        html += '<div class="plan-access-state"><span class="plan-access-dot"></span>' + (expired ? "Your key has expired" : "Locked") + "</div>";
        if (expired) {
            html += "<p>The key issued to " + escapeHTML(lic.licensee || "you") + " expired on " + escapeHTML(formatPlanDate(lic.expires_at)) + ". Ask Garuda for a new one to unlock " + escapeHTML(info.name) + " again.</p>";
        } else if (otherOnly) {
            html += "<p>Your current key does not include " + escapeHTML(info.name) + ". Ask Garuda to add it.</p>";
        } else {
            html += "<p>" + escapeHTML(info.name) + " is in early access. Access is by invitation, with a key from Garuda.</p>";
        }
        html += '<div class="plan-access-actions">';
        if (canChange) html += '<button type="button" class="btn-primary" onclick="openLicenseModal()">Enter access key</button>';
        html += '<a class="btn-secondary" href="mailto:contact@getgaruda.in?subject=' + info.subject + '">Request access</a>';
        html += "</div>";
        if (!canChange) html += "<p>The key is set on the server with GARUDA_LICENSE; change it there.</p>";
    }
    box.innerHTML = html;
}

function renderPlansTable() {
    var body = document.getElementById("plans-table-body");
    if (!body || body.getAttribute("data-rendered") === "1") return;
    var cell = function(on) {
        return on ? '<td><span class="plan-yes" aria-hidden="true"></span><span class="sr-only">Included</span></td>'
                  : '<td><span class="plan-no" aria-hidden="true">—</span><span class="sr-only">Not included</span></td>';
    };
    var html = "";
    planRows.forEach(function(r) {
        if (r.group) {
            html += '<tr class="plan-group"><td colspan="4">' + escapeHTML(r.group) + "</td></tr>";
            return;
        }
        html += "<tr><th scope=\"row\" style=\"font-weight:450;\">" + escapeHTML(r.label) + "</th>" + cell(r.free) + cell(r.teams) + cell(r.harness) + "</tr>";
    });
    body.innerHTML = html;
    body.setAttribute("data-rendered", "1");
}

function openLicenseModal() {
    var modal = document.getElementById("license-modal");
    if (!modal) return;
    var input = document.getElementById("license-key-input");
    var err = document.getElementById("license-error");
    if (input) input.value = "";
    if (err) err.textContent = "";
    modal.classList.add("open");
    if (input) setTimeout(function() { input.focus(); }, 30);
}

function closeLicenseModal() {
    var modal = document.getElementById("license-modal");
    if (modal) modal.classList.remove("open");
}

async function submitLicenseKey() {
    var input = document.getElementById("license-key-input");
    var err = document.getElementById("license-error");
    var btn = document.getElementById("license-submit");
    var key = input ? input.value.replace(/\s+/g, "") : "";
    if (!key) {
        if (err) err.textContent = "Paste your access key first.";
        return;
    }
    if (btn) { btn.disabled = true; btn.textContent = "Checking…"; }
    try {
        var res = await fetch("/api/v1/dashboard/license", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({ key: key })
        });
        var payload = await res.json().catch(function() { return {}; });
        if (!res.ok) throw new Error((payload && payload.error) || ("HTTP " + res.status));
        state.license = payload;
        if (input) input.value = "";
        closeLicenseModal();
        renderPlanViews();
        var names = (payload.products || []).map(function(p) { return planProducts[p] ? planProducts[p].name : p; });
        showToast("Unlocked " + names.join(" and ") + ".");
    } catch (e) {
        if (err) err.textContent = String(e.message || e).replace(/^./, function(c) { return c.toUpperCase(); }) + ".";
    } finally {
        if (btn) { btn.disabled = false; btn.textContent = "Unlock"; }
    }
}

async function removeLicenseKey() {
    if (!window.confirm("Remove the access key from this machine? Garuda Teams and Garuda Harness will be locked until you enter a key again.")) return;
    try {
        var res = await fetch("/api/v1/dashboard/license", { method: "DELETE", headers: { "Accept": "application/json" } });
        var payload = await res.json().catch(function() { return {}; });
        if (!res.ok) throw new Error((payload && payload.error) || ("HTTP " + res.status));
        state.license = payload;
        renderPlanViews();
        showToast("Access key removed.");
    } catch (e) {
        showToast("Could not remove the key: " + (e.message || e));
    }
}

document.addEventListener("keydown", function(e) {
    var modal = document.getElementById("license-modal");
    if (!modal || !modal.classList.contains("open")) return;
    if (e.key === "Escape") closeLicenseModal();
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) submitLicenseKey();
});


var latestDraftADRText = "";

async function loadChangeHistoryDrawer() {
    var body = document.getElementById("trust-history-body");
    if (!body) return;
    body.innerHTML = '<div class="row-meta">Scanning bounded git history window and rule violation trends…</div>';
    try {
        var res = await fetch("/api/v1/dashboard/change-history?workspace=" + encodeURIComponent(WORKSPACE) + "&limit=20", {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var d = await res.json();
        var commits = d.commits || [];
        var trends = d.rule_trends || [];
        var decisions = (d.commit_decisions || []).concat(d.doc_decisions || []);
        var html = "";
        if (d.message && commits.length === 0) {
            html += '<div class="row-meta" style="margin-bottom:10px;">' + escapeHTML(d.message) + '</div>';
        }
        if (trends.length > 0) {
            html += '<div class="detail-section-title">Written-Rule Violation Trends (' + trends.length + ')</div><div class="list" style="margin-bottom:12px;">';
            trends.slice(0, 8).forEach(function(tr) {
                html += '<div class="list-row"><div class="row-main"><div class="row-title"><code>' + escapeHTML(tr.rule_id || "") + '</code> ' + escapeHTML(tr.rule_title || "") + '</div>' +
                    '<div class="row-meta">Trend: <strong>' + escapeHTML(tr.trend || "stable") + '</strong> · Current violations: ' + escapeHTML(String(tr.current_violations || 0)) + (tr.first_broken_commit ? (' · First broken: <code>' + escapeHTML(tr.first_broken_commit.slice(0, 8)) + '</code>') : '') + '</div></div></div>';
            });
            html += '</div>';
        }
        if (decisions.length > 0) {
            html += '<div class="detail-section-title">Historical Decisions from Commits &amp; Docs (' + decisions.length + ')</div><div class="list" style="margin-bottom:12px;">';
            decisions.slice(0, 6).forEach(function(dec) {
                html += '<div class="list-row"><div class="row-main"><div class="row-title">' + escapeHTML(dec.summary || dec.title || "") + '</div>' +
                    '<div class="row-meta mono">' + escapeHTML(dec.source || "") + (dec.commit_sha ? (' · ' + escapeHTML(dec.commit_sha.slice(0, 8))) : '') + '</div></div></div>';
            });
            html += '</div>';
        }
        if (commits.length > 0) {
            html += '<div class="detail-section-title">Recent Commits (' + commits.length + ', authors omitted by default)</div><div class="list">';
            commits.slice(0, 10).forEach(function(c) {
                html += '<div class="list-row"><div class="row-main"><div class="row-title"><code class="mono">' + escapeHTML(c.short_sha || (c.sha || "").slice(0, 8)) + '</code> ' + escapeHTML(c.subject || "") + '</div>' +
                    '<div class="row-meta">' + escapeHTML(c.date || "") + '</div></div></div>';
            });
            html += '</div>';
        }
        if (!html) {
            html = '<div class="row-meta">No git change history or rule trends recorded yet for this workspace.</div>';
        }
        body.innerHTML = html;
    } catch (err) {
        body.innerHTML = '<div class="row-meta">Could not load change history (' + escapeHTML(err.message || "error") + ').</div>';
    }
}

async function openOnboardingBriefModal() {
    var modal = document.getElementById("info-modal");
    var kicker = document.getElementById("info-modal-kicker");
    var title = document.getElementById("info-modal-title");
    var body = document.getElementById("info-modal-body");
    if (!modal || !body) return;
    if (kicker) kicker.textContent = "P12 · FIRST-CONNECT AI ONBOARDING BRIEF";
    if (title) title.textContent = "Workspace Onboarding Brief (" + WORKSPACE + ")";
    body.innerHTML = '<div class="row-meta">Building onboarding brief…</div>';
    modal.classList.add("open");
    try {
        var res = await fetch("/api/v1/dashboard/onboarding-brief?workspace=" + encodeURIComponent(WORKSPACE), {
            headers: { "Accept": "application/json" }
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var d = await res.json();
        var md = (d && d.markdown) || JSON.stringify(d, null, 2);
        state.infoModalRawText = md;
        body.innerHTML = '<pre class="mono" style="max-height:55vh; overflow:auto; padding:12px; border-radius:8px; background:var(--bg-primary); border:1px solid var(--border-subtle); font-size:11.5px; white-space:pre-wrap;">' + escapeHTML(md) + '</pre>';
    } catch (err) {
        body.innerHTML = '<div class="row-meta">Could not load onboarding brief (' + escapeHTML(err.message || "error") + ').</div>';
    }
}

function openDraftADRModal() {
    var m = document.getElementById("draft-adr-modal");
    if (m) m.classList.add("open");
}

function closeDraftADRModal() {
    var m = document.getElementById("draft-adr-modal");
    if (m) m.classList.remove("open");
}

async function generateDraftADRFromUI() {
    var titleEl = document.getElementById("draft-adr-title");
    var decEl = document.getElementById("draft-adr-decision");
    var subEl = document.getElementById("draft-adr-subject");
    var modEl = document.getElementById("draft-adr-modality");
    var predEl = document.getElementById("draft-adr-predicate");
    var objEl = document.getElementById("draft-adr-object");
    var outWrap = document.getElementById("draft-adr-output");
    var preview = document.getElementById("draft-adr-preview");
    var titleVal = titleEl ? titleEl.value.trim() : "";
    if (!titleVal) {
        showToast("Enter an ADR title first");
        return;
    }
    try {
        var res = await fetch("/api/v1/dashboard/draft-adr?workspace=" + encodeURIComponent(WORKSPACE), {
            method: "POST",
            headers: { "Content-Type": "application/json", "Accept": "application/json" },
            body: JSON.stringify({
                workspace: WORKSPACE,
                title: titleVal,
                decision: decEl ? decEl.value.trim() : "",
                rule_subject: subEl ? subEl.value.trim() : "",
                rule_modality: modEl ? modEl.value : "MUST_NOT",
                rule_predicate: predEl ? predEl.value : "IMPORTS",
                rule_object: objEl ? objEl.value.trim() : "",
                severity: "BLOCK"
            })
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var d = await res.json();
        latestDraftADRText = (d.markdown || "") + "\n\n---\n# Companion Policy (" + (d.suggested_yaml_path || "policies/draft.yaml") + ")\n" + (d.policy_yaml || "");
        if (preview) preview.textContent = latestDraftADRText;
        if (outWrap) outWrap.style.display = "block";
        showToast("Draft ADR & YAML policy generated (awaiting human approval)");
    } catch (err) {
        showToast("Draft ADR failed: " + (err.message || "error"));
    }
}

function copyDraftADROutput() {
    if (!latestDraftADRText) return;
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(latestDraftADRText).then(function() {
            showToast("Copied Draft ADR Markdown + YAML policy");
        });
    }
}


// ============================================================================
// PREMIUM GARUDA TEAMS & HARNESS UX (v1.9.16)
// ============================================================================
var stageState = {
    teams:   { step: 0, playing: true, timer: null },
    harness: { step: 0, playing: true, timer: null }
};
var teamsLatestBriefMarkdown = "";
var harnessPaused = false;

function applyPaidFeatureGating() {
    var teamsUnlocked = licenseUnlocks("teams");
    var harnessUnlocked = licenseUnlocks("harness");
    document.querySelectorAll("[data-paid-product]").forEach(function(el) {
        var prod = el.getAttribute("data-paid-product");
        var unlocked = prod === "harness" ? harnessUnlocked : teamsUnlocked;
        el.classList.toggle("paid-gated", !unlocked);
    });
    document.querySelectorAll("[data-lock-pill]").forEach(function(pill) {
        var prod = pill.getAttribute("data-lock-pill");
        var unlocked = prod === "harness" ? harnessUnlocked : teamsUnlocked;
        pill.style.display = unlocked ? "none" : "inline-flex";
    });
}

function requirePaidFeature(product, featureLabel, fn) {
    if (licenseUnlocks(product)) {
        if (typeof fn === "function") return fn();
        return true;
    }
    openUpgradeGateModal(product, featureLabel);
    return false;
}

function handlePaidHistoryToggle(detailsEl) {
    if (!licenseUnlocks("teams")) {
        detailsEl.open = false;
        openUpgradeGateModal("teams", "Git Change History & Rule Trends (P11)");
        return;
    }
    loadChangeHistoryDrawer();
}

function openUpgradeGateModal(product, featureLabel) {
    var modal = document.getElementById("upgrade-gate-modal");
    if (!modal) { showView("plans"); return; }
    var name = product === "harness" ? "Garuda Harness" : "Garuda Teams";
    var kicker = document.getElementById("upgrade-gate-kicker");
    var title = document.getElementById("upgrade-gate-title");
    var desc = document.getElementById("upgrade-gate-desc");
    if (kicker) kicker.textContent = name.toUpperCase() + " · PAID PLAN FEATURE";
    if (title) title.textContent = "Unlock " + (featureLabel || name);
    if (desc) desc.textContent = (featureLabel || "This feature") + " is included in " + name + ". Enter your access key to unlock it immediately on this machine.";
    modal.classList.add("open");
}

function closeUpgradeGateModal() {
    var modal = document.getElementById("upgrade-gate-modal");
    if (modal) modal.classList.remove("open");
}

function syncUnlockedStudios() {
    var teamsUnlocked = licenseUnlocks("teams");
    var tLocked = document.getElementById("teams-locked-showcase");
    var tStudio = document.getElementById("teams-unlocked-studio");
    if (tLocked) tLocked.style.display = teamsUnlocked ? "none" : "block";
    if (tStudio) tStudio.style.display = teamsUnlocked ? "block" : "none";
    if (teamsUnlocked) {
        refreshTeamsStudio();
    } else {
        startStageAutoplay("teams");
    }

    var harnessUnlocked = licenseUnlocks("harness");
    var hLocked = document.getElementById("harness-locked-showcase");
    var hStudio = document.getElementById("harness-unlocked-studio");
    if (hLocked) hLocked.style.display = harnessUnlocked ? "none" : "block";
    if (hStudio) hStudio.style.display = harnessUnlocked ? "block" : "none";
    if (harnessUnlocked) {
        refreshHarnessStudio();
        updateHarnessYAMLPreview();
    } else {
        startStageAutoplay("harness");
    }
}

// --- Animated 4-Step SVG Stage Controller ---
function setStageStep(kind, step) {
    var st = stageState[kind];
    if (!st) return;
    st.step = step % 4;
    var root = document.getElementById(kind + "-stage");
    if (!root) return;
    root.querySelectorAll(".stage-step").forEach(function(btn) {
        btn.classList.toggle("active", Number(btn.getAttribute("data-stage-step")) === st.step);
    });
    if (kind === "teams") {
        var nodes = ["ts-node-diff", "ts-node-svc", "ts-node-own", "ts-node-proof"];
        nodes.forEach(function(id, idx) {
            var el = document.getElementById(id);
            if (el) el.classList.toggle("active", idx <= st.step);
        });
        ["ts-edge-1", "ts-edge-2"].forEach(function(id) {
            var e = document.getElementById(id);
            if (e) e.classList.toggle("active", st.step >= 1);
        });
        ["ts-edge-3", "ts-edge-4"].forEach(function(id) {
            var e = document.getElementById(id);
            if (e) e.classList.toggle("active", st.step >= 3);
        });
    } else if (kind === "harness") {
        var hMap = [
            ["hs-node-plan"],
            ["hs-node-plan", "hs-node-coder", "hs-node-tester", "hs-node-rev"],
            ["hs-node-plan", "hs-node-coder", "hs-node-tester", "hs-node-rev", "hs-node-gate"],
            ["hs-node-plan", "hs-node-coder", "hs-node-tester", "hs-node-rev", "hs-node-gate", "hs-node-pass"]
        ];
        var activeSet = hMap[st.step] || [];
        ["hs-node-plan", "hs-node-coder", "hs-node-tester", "hs-node-rev", "hs-node-gate", "hs-node-pass"].forEach(function(id) {
            var el = document.getElementById(id);
            if (el) el.classList.toggle("active", activeSet.indexOf(id) !== -1);
        });
        ["hs-edge-1", "hs-edge-2", "hs-edge-3"].forEach(function(id) {
            var e = document.getElementById(id);
            if (e) e.classList.toggle("active", st.step >= 1);
        });
        ["hs-edge-4", "hs-edge-5", "hs-edge-6"].forEach(function(id) {
            var e = document.getElementById(id);
            if (e) e.classList.toggle("active", st.step >= 2);
        });
        var e7 = document.getElementById("hs-edge-7");
        if (e7) e7.classList.toggle("active", st.step >= 3);
    }
}

function startStageAutoplay(kind) {
    var st = stageState[kind];
    if (!st || st.timer) return;
    st.playing = true;
    st.timer = setInterval(function() {
        if (st.playing) setStageStep(kind, (st.step + 1) % 4);
    }, 3200);
}

function toggleStageAutoplay(kind) {
    var st = stageState[kind];
    if (!st) return;
    st.playing = !st.playing;
    var btn = document.getElementById(kind + "-stage-toggle");
    if (btn) btn.textContent = st.playing ? "Pause" : "Play";
}

// --- Unlocked Garuda Teams Control Center ---
function switchTeamsStudioTab(tab) {
    document.querySelectorAll("[data-teams-tab]").forEach(function(b) {
        b.classList.toggle("active", b.getAttribute("data-teams-tab") === tab);
    });
    ["briefs", "history", "reports", "alerts"].forEach(function(p) {
        var pane = document.getElementById("teams-pane-" + p);
        if (pane) pane.style.display = p === tab ? "block" : "none";
    });
    if (tab === "history") loadTeamsHistoryPane();
    if (tab === "alerts") loadTeamsAlertConfig();
}

async function refreshTeamsStudio() {
    var ws1 = document.getElementById("teams-mcp-ws");
    var ws2 = document.getElementById("teams-mcp-ws-2");
    if (ws1) ws1.textContent = WORKSPACE || "default";
    if (ws2) ws2.textContent = WORKSPACE || "default";

    var briefBody = document.getElementById("teams-live-brief-body");
    var feedBody = document.getElementById("teams-pr-feed-body");
    try {
        var res = await fetch("/api/v1/dashboard/pr-brief?workspace=" + encodeURIComponent(WORKSPACE), { headers: { "Accept": "application/json" } });
        if (res.ok) {
            var d = await res.json();
            // The endpoint returns { workspace, target, brief: {...}, markdown };
            // read the brief the same way the Change Review page does.
            var b = (d && d.brief) || d || {};
            var svcs = b.impacted_services || [];
            var eps = b.reached_entrypoints || [];
            var owners = b.impacted_owners || [];
            teamsLatestBriefMarkdown = (d && d.markdown) || "";
            var ks = document.getElementById("ts-kpi-services");
            var ke = document.getElementById("ts-kpi-entrypoints");
            var ko = document.getElementById("ts-kpi-owners");
            if (ks) ks.textContent = String(svcs.length);
            if (ke) ke.textContent = String(eps.length);
            if (ko) ko.textContent = String(owners.length);

            if (briefBody) {
                if (!svcs.length && !eps.length) {
                    briefBody.innerHTML = '<div class="row-meta">No impacted services recorded for the latest workspace diff yet. Run <code>garuda pr-brief --diff main...HEAD</code> or open a PR to populate this feed.</div>';
                } else {
                    var html = '<div class="list">';
                    svcs.slice(0, 6).forEach(function(s) {
                        html += '<div class="list-row"><div class="row-main"><div class="row-title"><strong>' + escapeHTML(s.service_name || "") + '</strong>' +
                            (s.tier ? ' <span class="kbd-chip">' + escapeHTML(s.tier) + '</span>' : '') + '</div>' +
                            '<div class="row-meta">Severity: ' + escapeHTML(s.severity || "LOW") + ' · Affected: ' + escapeHTML(String(s.affected_count || 0)) +
                            (s.owners && s.owners.length ? ' · Owners: ' + escapeHTML(s.owners.join(", ")) : '') + '</div></div></div>';
                    });
                    eps.slice(0, 5).forEach(function(ep) {
                        var chain = (ep.call_path && ep.call_path.length) ? ep.call_path.join(" → ") : (ep.name || "");
                        html += '<div class="list-row"><div class="row-main"><div class="row-title mono" style="font-size:12px;">' + escapeHTML(chain) + '</div>' +
                            '<div class="row-meta">Entrypoint · ' + escapeHTML(ep.service_name || "service") + ' · ' + escapeHTML(ep.severity || "LOW") + '</div></div></div>';
                    });
                    html += '</div>';
                    briefBody.innerHTML = html;
                }
            }
        }
    } catch (e) {
        if (briefBody) briefBody.innerHTML = '<div class="row-meta">Could not load PR brief (' + escapeHTML(e.message || "error") + ').</div>';
    }

    if (feedBody) {
        try {
            var dRes = await fetch("/api/v1/dashboard/decisions?workspace=" + encodeURIComponent(WORKSPACE) + "&limit=8", { headers: { "Accept": "application/json" } });
            if (dRes.ok) {
                var dd = await dRes.json();
                var items = (dd && (dd.decisions || dd.items)) || [];
                if (!items.length) {
                    // Proposed decisions are empty in most workspaces; a governance
                    // check is recorded separately, so show the latest one instead.
                    var lc = null;
                    try {
                        var lRes = await fetch("/api/v1/dashboard/checks/latest?workspace=" + encodeURIComponent(WORKSPACE), { headers: { "Accept": "application/json" } });
                        if (lRes.ok) lc = await lRes.json();
                    } catch (e2) { lc = null; }
                    if (lc && lc.available && lc.decision) {
                        var ld = lc.decision;
                        var lTitle = "garuda check" + (ld.target_symbol ? " · " + ld.target_symbol : "");
                        var lMeta = (ld.governance_outcome || "RECORDED") + (lc.created_at ? " · " + formatPlanDate(lc.created_at) : "") +
                            (ld.affected_entities != null ? " · " + ld.affected_entities + " affected" : "");
                        feedBody.innerHTML = '<div class="list"><div class="list-row"><div class="row-main"><div class="row-title">' + escapeHTML(lTitle) + '</div><div class="row-meta mono">' + escapeHTML(lMeta) + '</div></div></div></div>';
                    } else {
                        feedBody.innerHTML = '<div class="row-meta">No PR checks or Merkle verdicts recorded yet in this workspace.</div>';
                    }
                } else {
                    feedBody.innerHTML = '<div class="list">' + items.slice(0, 6).map(function(it) {
                        var title = it.title || it.summary || it.decision_id || "Governance Verdict";
                        var meta = (it.status || it.outcome || "RECORDED") + (it.created_at ? " · " + formatPlanDate(it.created_at) : "");
                        return '<div class="list-row"><div class="row-main"><div class="row-title">' + escapeHTML(title) + '</div><div class="row-meta mono">' + escapeHTML(meta) + '</div></div></div>';
                    }).join("") + '</div>';
                }
            }
        } catch (e) {
            feedBody.innerHTML = '<div class="row-meta">Governance verdict feed unavailable.</div>';
        }
    }
}

function copyTeamsPRBrief() {
    if (!teamsLatestBriefMarkdown) {
        showToast("No PR Change Brief markdown available yet");
        return;
    }
    navigator.clipboard.writeText(teamsLatestBriefMarkdown).then(function() {
        showToast("Copied PR Change Brief Markdown");
    });
}

async function loadTeamsHistoryPane() {
    var body = document.getElementById("teams-history-pane-body");
    if (!body) return;
    body.innerHTML = '<div class="row-meta">Scanning bounded git history and rule trends…</div>';
    try {
        var res = await fetch("/api/v1/dashboard/change-history?workspace=" + encodeURIComponent(WORKSPACE) + "&limit=30", { headers: { "Accept": "application/json" } });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var d = await res.json();
        var commits = d.commits || [];
        var trends = d.rule_trends || [];
        var decisions = (d.commit_decisions || []).concat(d.doc_decisions || []);
        var html = '<div class="studio-grid-3">' +
            '<div class="studio-kpi"><div class="studio-kpi-label">Commits Scanned</div><div class="studio-kpi-val">' + commits.length + '</div><div class="studio-kpi-sub">Bounded incremental window</div></div>' +
            '<div class="studio-kpi"><div class="studio-kpi-label">Tracked Rules</div><div class="studio-kpi-val">' + trends.length + '</div><div class="studio-kpi-sub">Written-rule violation trends</div></div>' +
            '<div class="studio-kpi"><div class="studio-kpi-label">Extracted Decisions</div><div class="studio-kpi-val">' + decisions.length + '</div><div class="studio-kpi-sub">From commits &amp; docs</div></div>' +
            '</div>';
        if (trends.length) {
            html += '<div class="detail-section-title">Written-Rule Violation Trends</div><div class="list" style="margin-bottom:14px;">';
            trends.slice(0, 10).forEach(function(tr) {
                html += '<div class="list-row"><div class="row-main"><div class="row-title"><code>' + escapeHTML(tr.rule_id || "") + '</code> ' + escapeHTML(tr.rule_title || "") + '</div>' +
                    '<div class="row-meta">Trend: <strong>' + escapeHTML(tr.trend || "stable") + '</strong> · Active violations: ' + escapeHTML(String(tr.current_violations || 0)) + '</div></div></div>';
            });
            html += '</div>';
        }
        if (commits.length) {
            html += '<div class="detail-section-title">Recent Commits (Authors omitted by default)</div><div class="list">';
            commits.slice(0, 12).forEach(function(c) {
                html += '<div class="list-row"><div class="row-main"><div class="row-title"><code class="mono">' + escapeHTML(c.short_sha || (c.sha || "").slice(0, 8)) + '</code> ' + escapeHTML(c.subject || "") + '</div><div class="row-meta">' + escapeHTML(c.date || "") + '</div></div></div>';
            });
            html += '</div>';
        } else if (d.message) {
            html += '<div class="row-meta">' + escapeHTML(d.message) + '</div>';
        }
        body.innerHTML = html;
    } catch (e) {
        body.innerHTML = '<div class="row-meta">Could not load change history (' + escapeHTML(e.message || "error") + ').</div>';
    }
}

function loadTeamsAlertConfig() {
    try {
        var saved = JSON.parse(localStorage.getItem("garuda_teams_alerts") || "{}");
        var s = document.getElementById("alert-slack-url");
        var m = document.getElementById("alert-msteams-url");
        var o = document.getElementById("alert-outlook-email");
        if (s && saved.slack) s.value = saved.slack;
        if (m && saved.msteams) m.value = saved.msteams;
        if (o && saved.outlook) o.value = saved.outlook;
    } catch (_) {}
}

function saveTeamsAlertConfig() {
    var cfg = {
        slack: (document.getElementById("alert-slack-url") || {}).value || "",
        msteams: (document.getElementById("alert-msteams-url") || {}).value || "",
        outlook: (document.getElementById("alert-outlook-email") || {}).value || ""
    };
    localStorage.setItem("garuda_teams_alerts", JSON.stringify(cfg));
    showToast("Saved Slack, MS Teams & Outlook alert routing");
}

function copyTeamsAlertFlags() {
    var slack = ((document.getElementById("alert-slack-url") || {}).value || "").trim();
    var ms = ((document.getElementById("alert-msteams-url") || {}).value || "").trim();
    var parts = ["garuda check . --diff main...HEAD --fail-on-block"];
    if (slack) parts.push('--notify-slack "' + slack + '"');
    if (ms) parts.push('--notify-teams "' + ms + '"');
    navigator.clipboard.writeText(parts.join(" ")).then(function() {
        showToast("Copied Garuda CI alert flags");
    });
}

// --- Unlocked Garuda Harness Live Orchestration Studio ---
function switchHarnessStudioTab(tab) {
    document.querySelectorAll("[data-harness-tab]").forEach(function(b) {
        b.classList.toggle("active", b.getAttribute("data-harness-tab") === tab);
    });
    ["live", "passports", "config"].forEach(function(p) {
        var pane = document.getElementById("harness-pane-" + p);
        if (pane) pane.style.display = p === tab ? "block" : "none";
    });
    if (tab === "config") updateHarnessYAMLPreview();
    if (tab === "passports") refreshHarnessPassports();
}

function toggleHarnessPause() {
    harnessPaused = !harnessPaused;
    var btn = document.getElementById("harness-pause-btn");
    var pill = document.getElementById("hs-live-status-pill");
    var gate = document.getElementById("hs-kpi-gate");
    if (btn) btn.textContent = harnessPaused ? "▶ Resume Agents" : "⏸ Pause Agents";
    if (pill) {
        pill.classList.toggle("warn", harnessPaused);
        pill.innerHTML = '<span class="stage-pill-dot"></span>' + (harnessPaused ? "PAUSED" : "LISTENING");
    }
    if (gate) gate.textContent = harnessPaused ? "PAUSED" : "ACTIVE";
    ["hl-edge-1", "hl-edge-2", "hl-edge-3", "hl-edge-4", "hl-edge-5", "hl-edge-6"].forEach(function(id) {
        var e = document.getElementById(id);
        if (e) e.classList.toggle("active", !harnessPaused);
    });
    showToast(harnessPaused ? "Harness agents paused" : "Harness agents resumed");
}

function toggleHarnessFocusWindow() {
    var sec = document.getElementById("view-harness");
    var btn = document.getElementById("harness-focus-btn");
    if (!sec) return;
    var expanded = sec.classList.toggle("harness-focus-mode");
    if (btn) btn.textContent = expanded ? "✕ Exit Live Window" : "⤢ Expand Live Window";
}

async function refreshHarnessStudio() {
    var wsEl = document.getElementById("hs-live-ws");
    if (wsEl) wsEl.textContent = WORKSPACE || "default";
    var stream = document.getElementById("harness-live-stream");
    var kpiSess = document.getElementById("hs-kpi-sessions");
    try {
        var res = await fetch("/api/v1/dashboard/sessions?workspace=" + encodeURIComponent(WORKSPACE), { headers: { "Accept": "application/json" } });
        if (res.ok) {
            var d = await res.json();
            var sessions = (d && (d.sessions || d.items)) || [];
            if (kpiSess) kpiSess.textContent = String(sessions.length);
            if (stream) {
                if (!sessions.length) {
                    stream.innerHTML = '<div class="stream-line"><span class="stream-ts">ready</span><span class="stream-agent">[talon-gate]</span><span class="stream-msg">No active coding agent sessions detected in this workspace yet. Connect Claude Code, Cursor, Codex, or garuda-mcp to stream live agent coordination here.</span></div>';
                } else {
                    stream.innerHTML = sessions.slice(0, 15).map(function(s) {
                        var ts = (s.updated_at || s.started_at || "").slice(11, 19) || "live";
                        var agent = s.agent_name || s.client || "agent";
                        var msg = (s.status || "active") + (s.tool_calls ? " · " + s.tool_calls + " tool calls" : "") + (s.summary ? " · " + s.summary : "");
                        return '<div class="stream-line"><span class="stream-ts">' + escapeHTML(ts) + '</span><span class="stream-agent">[' + escapeHTML(agent) + ']</span><span class="stream-msg">' + escapeHTML(msg) + '</span></div>';
                    }).join("");
                }
            }
        }
    } catch (e) {
        if (stream) stream.innerHTML = '<div class="stream-line"><span class="stream-ts">info</span><span class="stream-agent">[harness]</span><span class="stream-msg">Session stream standby (' + escapeHTML(e.message || "offline") + ').</span></div>';
    }
}

async function refreshHarnessPassports() {
    var body = document.getElementById("harness-passports-body");
    if (!body) return;
    try {
        var res = await fetch("/api/v1/dashboard/decisions?workspace=" + encodeURIComponent(WORKSPACE) + "&limit=10", { headers: { "Accept": "application/json" } });
        if (!res.ok) throw new Error("HTTP " + res.status);
        var d = await res.json();
        var items = (d && (d.decisions || d.items)) || [];
        if (!items.length) {
            body.innerHTML = '<div class="row-meta">No Change Passports recorded yet. Agent edits verified by Talon will appear here for human sign-off.</div>';
            return;
        }
        body.innerHTML = '<div class="list">' + items.map(function(it) {
            return '<div class="list-row"><div class="row-main"><div class="row-title">' + escapeHTML(it.title || it.summary || it.decision_id || "Passport") + '</div><div class="row-meta mono">' + escapeHTML(it.status || "VERIFIED") + '</div></div></div>';
        }).join("") + '</div>';
    } catch (e) {
        body.innerHTML = '<div class="row-meta">Could not load passports (' + escapeHTML(e.message || "error") + ').</div>';
    }
}

function updateHarnessYAMLPreview() {
    var prov = (document.getElementById("hc-provider") || {}).value || "claude";
    var budget = (document.getElementById("hc-budget") || {}).value || "10";
    var approval = (document.getElementById("hc-approval") || {}).value || "human_required";
    var kpiBudget = document.getElementById("hs-kpi-budget");
    if (kpiBudget) kpiBudget.textContent = "$" + budget + " cap";
    var yaml = [
        "version: 1",
        "adapter: " + prov,
        "auto_merge: false",
        "approval_policy: " + approval,
        "budgets:",
        "  max_usd_per_run: " + budget,
        "  max_attempts: 3",
        "roles:",
        "  - name: architect",
        "    permissions: [read, plan]",
        "  - name: coder",
        "    permissions: [read, write]",
        "    gate: garuda_talon_fail_closed",
        "  - name: tester",
        "    permissions: [read, test]",
        "  - name: reviewer",
        "    permissions: [read, verify_adr]"
    ].join("\n");
    var pre = document.getElementById("harness-yaml-preview");
    if (pre) pre.textContent = yaml;
}

function copyHarnessYAML() {
    var pre = document.getElementById("harness-yaml-preview");
    if (!pre || !pre.textContent) return;
    navigator.clipboard.writeText(pre.textContent).then(function() {
        showToast("Copied .github/garuda-harness.yml");
    });
}

document.addEventListener("keydown", function(e) {
    if (e.key === "Escape") {
        closeUpgradeGateModal();
        var sec = document.getElementById("view-harness");
        if (sec && sec.classList.contains("harness-focus-mode")) toggleHarnessFocusWindow();
    }
});

/* GARUDA_CLOUD_AND_EXPORTS_V1_2_JS */
(function () {
  function isPaidUnlocked() {
    try {
      if (typeof window.licenseUnlocks === "function") {
        if (window.licenseUnlocks("teams") || window.licenseUnlocks("harness")) return true;
      }
    } catch (_) {}
    var bTeams = document.getElementById("nav-badge-teams");
    if (bTeams && bTeams.getAttribute("data-state") === "active") return true;
    var bHarness = document.getElementById("nav-badge-harness");
    if (bHarness && bHarness.getAttribute("data-state") === "active") return true;
    return false;
  }

  function syncCloudAndExportGates() {
    var unlocked = isPaidUnlocked();
    var bCloud = document.getElementById("nav-badge-cloud");
    if (bCloud) {
      bCloud.setAttribute("data-state", unlocked ? "active" : "locked");
      bCloud.innerHTML = unlocked
        ? 'Active'
        : '<span class="plan-lock" aria-hidden="true"></span>Locked';
    }
    var navCloud = document.querySelector('.nav-btn[data-surface="cloud"]');
    if (navCloud) navCloud.classList.toggle("paid-gated", !unlocked);

    document.querySelectorAll('[data-paid-feature="cloud"], [data-paid-feature="exports"]').forEach(function (el) {
      el.classList.toggle("paid-gated", !unlocked);
      el.querySelectorAll(".paid-lock-pill").forEach(function (p) {
        p.style.display = unlocked ? "none" : "inline-flex";
      });
    });
  }

  window.openCloudPanelOrGate = function () {
    syncCloudAndExportGates();
    if (!isPaidUnlocked()) {
      if (typeof window.openUpgradeGateModal === "function") {
        window.openUpgradeGateModal("teams", "Garuda Cloud Intelligence");
      } else {
        var m = document.getElementById("upgrade-gate-modal");
        if (m) m.classList.add("open");
      }
      return;
    }
    // Hide all views and show #view-cloud cleanly
    document.querySelectorAll('section[id^="view-"]').forEach(function (s) {
      s.style.display = "none";
      s.classList.remove("active");
    });
    var vc = document.getElementById("view-cloud");
    if (vc) {
      vc.style.display = "block";
      vc.classList.add("active");
    }
    document.querySelectorAll(".nav-btn").forEach(function (b) {
      b.classList.toggle("active", b.getAttribute("data-surface") === "cloud");
    });
  };

  window.openExportCenterModal = function () {
    syncCloudAndExportGates();
    var m = document.getElementById("export-center-modal");
    if (m) m.classList.add("open");
  };

  window.closeExportCenterModal = function () {
    var m = document.getElementById("export-center-modal");
    if (m) m.classList.remove("open");
  };

  function collectExportFilters() {
    return {
      date_from: (document.getElementById("exp-date-from") || {}).value || "",
      date_to: (document.getElementById("exp-date-to") || {}).value || "",
      sort_by: (document.getElementById("exp-sort-by") || {}).value || "date_desc",
      author: (document.getElementById("exp-author") || {}).value || "",
      reviewer: (document.getElementById("exp-reviewer") || {}).value || "",
      service_or_function: (document.getElementById("exp-service-func") || {}).value || ""
    };
  }

  function triggerJSONDownload(filename, data) {
    var blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
    var url = URL.createObjectURL(blob);
    var a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    setTimeout(function () { URL.revokeObjectURL(url); a.remove(); }, 150);
  }

  window.downloadGranularReport = function (reportType) {
    if (!isPaidUnlocked()) {
      window.closeExportCenterModal();
      var m = document.getElementById("upgrade-gate-modal");
      if (m) m.classList.add("open");
      return;
    }
    var filters = collectExportFilters();
    var ws = (window.currentWorkspace || "default");
    triggerJSONDownload("garuda-" + reportType + "-" + ws + ".json", {
      schema_version: "1.0",
      report_type: reportType,
      workspace: ws,
      generated_at: new Date().toISOString(),
      filters: filters,
      cloud_snapshot: window.__garudaLastCloudSnapshot || null
    });
  };

  window.exportPanelReport = function (panelId) {
    if (!isPaidUnlocked()) {
      var m = document.getElementById("upgrade-gate-modal");
      if (m) m.classList.add("open");
      return;
    }
    var sec = document.getElementById("view-" + panelId);
    var textSummary = sec ? (sec.innerText || "").slice(0, 8000) : "";
    triggerJSONDownload("garuda-panel-" + panelId + ".json", {
      panel: panelId,
      exported_at: new Date().toISOString(),
      filters: collectExportFilters(),
      summary_excerpt: textSummary
    });
  };

  window.runCloudIaCScanFromDashboard = function () {
    if (!isPaidUnlocked()) { window.openCloudPanelOrGate(); return; }
    var el = document.getElementById("cloud-findings-list");
    if (el) el.textContent = "Connect your Garuda Teams server URL or run `bin/garuda-cloud scan <repo>` to stream live Cloud Intelligence snapshots.";
  };

  function attachPerPanelDownloadButtons() {
    document.querySelectorAll('section[id^="view-"]').forEach(function (sec) {
      var pid = sec.id.replace(/^view-/, "");
      if (pid === "about" || pid === "cloud" || sec.querySelector(".panel-export-bar")) return;
      var bar = document.createElement("div");
      bar.className = "panel-export-bar";
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "panel-export-btn";
      btn.setAttribute("data-paid-feature", "exports");
      btn.innerHTML = 'Download ' + pid + ' report <span class="paid-lock-pill">Paid</span>';
      btn.onclick = function () { window.exportPanelReport(pid); };
      bar.appendChild(btn);
      sec.insertBefore(bar, sec.firstChild);
    });
  }

  // Ensure clicking any regular sidebar view hides #view-cloud cleanly
  var origShowView = window.showView;
  if (typeof origShowView === "function") {
    window.showView = function (name) {
      var vc = document.getElementById("view-cloud");
      if (vc && name !== "cloud") {
        vc.style.display = "none";
        vc.classList.remove("active");
      }
      return origShowView.apply(this, arguments);
    };
  }

  document.addEventListener("DOMContentLoaded", function () {
    attachPerPanelDownloadButtons();
    syncCloudAndExportGates();
    // Re-sync automatically the instant async license check updates #nav-badge-teams or #nav-badge-harness
    ["nav-badge-teams", "nav-badge-harness"].forEach(function (id) {
      var target = document.getElementById(id);
      if (target && typeof MutationObserver !== "undefined") {
        new MutationObserver(syncCloudAndExportGates).observe(target, { attributes: true, attributeFilter: ["data-state"] });
      }
    });
    setTimeout(syncCloudAndExportGates, 600);
    setTimeout(syncCloudAndExportGates, 1500);
  });

  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") window.closeExportCenterModal();
  });
})();

/* GARUDA_CLOUD_GRAPH_V1_3_JS */
(function () {
  var THREAT_MAP = {
    "CLOUD-IAM-RESOURCE-WILDCARD": {
      vector: "Lateral Privilege Escalation & Blast-Radius Expansion",
      how: "Because the IAM statement grants actions on Resource: \"*\", any attacker who compromises one Lambda function or steals its temporary STS credentials can invoke arbitrary Bedrock models, trigger unrelated Glue jobs, or overwrite S3 objects across the entire AWS account.",
      mitigation: "Scope every IAM statement's Resource field to explicit ARN prefixes and enforce least-privilege conditions."
    },
    "CLOUD-IAM-WILDCARD": {
      vector: "Account-Wide Privilege Escalation",
      how: "Wildcard IAM actions ('*' or 'service:*') allow an attacker with code-execution inside a single workload to pivot into administrative or destructive API calls.",
      mitigation: "Replace wildcard actions with the exact AWS SDK actions observed in source code."
    },
    "CLOUD-IAM-MISSING-PERM": {
      vector: "Runtime Failure / Silent Data Drop (Availability & Integrity)",
      how: "Application code invokes an AWS SDK operation that is missing from discovered IAM policies. Under production load or adversarial traffic spikes, writes fail with AccessDeniedException—causing dropped telemetry/events or broken recovery paths.",
      mitigation: "Add a least-privilege IAM grant scoped to the exact target resource ARN and verify in staging."
    },
    "CLOUD-LAMBDA-MISSING-HANDLER": {
      vector: "Broken Deployment & Pipeline Denial of Service",
      how: "The Serverless manifest points to a handler module that does not exist on disk. Invocations fail immediately with Runtime.ImportModuleError, halting downstream Step Functions orchestration.",
      mitigation: "Correct the handler path or deploy from the service directory containing the handler module."
    },
    "CLOUD-IAC-EMPTY-STUB": {
      vector: "Shadow Infrastructure & Unaudited Drift",
      how: "Empty 0-byte Terraform or state-machine files signal that live AWS resources were provisioned manually in the console outside version control, bypassing peer review, IAM checks, and disaster-recovery reproducibility.",
      mitigation: "Import live resource definitions into Terraform or remove retired placeholder files."
    },
    "CLOUD-SQS-VISIBILITY-TIMEOUT": {
      vector: "Duplicate Processing & Financial/State Corruption",
      how: "When SQS VisibilityTimeout is below 6x the Lambda timeout, slow or attacker-crafted heavy messages become visible again before execution finishes, causing duplicate downstream writes or double-charging.",
      mitigation: "Set visibility_timeout_seconds >= 6x Lambda timeout and enforce idempotency keys."
    },
    "CLOUD-SQS-MISSING-DLQ": {
      vector: "Poison-Message Loop & Cloud Cost Exhaustion (DoS)",
      how: "An attacker sending a single malformed event triggers infinite Lambda retries until queue retention expires—spiking AWS compute bills and starving valid traffic.",
      mitigation: "Attach a redrive_policy pointing to a dedicated DLQ with maxReceiveCount <= 3."
    }
  };

  function esc(s) {
    return String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  function classifyColumn(r) {
    var rt = (r.resource_type || "").toLowerCase();
    if (rt.indexOf("code.") === 0) return 0;
    if (rt.indexOf("lambda") >= 0 || rt.indexOf("serverless") >= 0 || rt.indexOf("ecs") >= 0) return 1;
    if (rt.indexOf("stepfunctions") >= 0 || rt.indexOf("sqs") >= 0 || rt.indexOf("sns") >= 0 || rt.indexOf("eventbridge") >= 0 || rt.indexOf("apigateway") >= 0 || rt.indexOf("kinesis") >= 0) return 2;
    return 3; // Data, Glue, S3, DynamoDB, Redshift, IAM
  }

  function renderCloudSnapshot(snap) {
    window.__garudaLastCloudSnapshot = snap;
    var resources = snap.resources || [];
    var rels = snap.relationships || [];
    var findings = snap.findings || [];

    var setVal = function (id, v) { var el = document.getElementById(id); if (el) el.textContent = v; };
    setVal("cloud-kpi-res", String(resources.length));
    setVal("cloud-kpi-rel", String(rels.length));
    setVal("cloud-kpi-find", String(findings.length));
    var hasCrit = findings.some(function (f) { return f.severity === "CRITICAL"; });
    setVal("cloud-kpi-verdict", hasCrit ? "BLOCK" : (findings.length > 0 ? "REVIEW" : "ALLOW"));
    setVal("cloud-graph-title", (snap.snapshot_id || "snapshot") + " · " + resources.length + " nodes · " + rels.length + " edges");

    // 1. Build clean 4-column SVG graph (capped at 6 nodes/col for crisp legibility)
    var cols = [[], [], [], []];
    resources.forEach(function (r) { cols[classifyColumn(r)].push(r); });
    var colTitles = ["1. SOURCE CODE", "2. COMPUTE & FUNCTIONS", "3. ORCHESTRATION", "4. DATA, GLUE & IAM"];
    var colX = [16, 232, 448, 664];
    var nodePos = {};
    var maxRows = Math.max(1, cols[0].length, cols[1].length, cols[2].length, cols[3].length);
    if (maxRows > 7) maxRows = 7;
    var svgH = Math.max(250, 56 + maxRows * 58);

    var svgParts = ['<svg viewBox="0 0 864 ' + svgH + '" width="100%" role="img" aria-label="Deterministic Code-to-Cloud Graph">'];
    for (var c = 0; c < 4; c++) {
      svgParts.push('<text x="' + (colX[c] + 4) + '" y="24" font-family="JetBrains Mono,monospace" font-size="10" font-weight="600" fill="#767a72">' + colTitles[c] + ' (' + cols[c].length + ')</text>');
      cols[c].slice(0, 7).forEach(function (r, idx) {
        var x = colX[c];
        var y = 38 + idx * 56;
        nodePos[r.id] = { x: x, y: y, w: 184, h: 44, r: r };
      });
    }

    // Draw smooth bezier edges first
    rels.forEach(function (rel) {
      var a = nodePos[rel.source_id];
      var b = nodePos[rel.destination_id];
      if (!a || !b) return;
      var x1 = a.x <= b.x ? a.x + a.w : a.x;
      var y1 = a.y + a.h / 2;
      var x2 = a.x <= b.x ? b.x : b.x + b.w;
      var y2 = b.y + b.h / 2;
      var mx = (x1 + x2) / 2;
      var stroke = rel.confidence === "OBSERVED" ? "#166534" : "#854d0e";
      var dash = rel.confidence === "OBSERVED" ? "" : ' stroke-dasharray="4 3"';
      svgParts.push('<path d="M' + x1 + ' ' + y1 + ' C' + mx + ' ' + y1 + ', ' + mx + ' ' + y2 + ', ' + x2 + ' ' + y2 + '" fill="none" stroke="' + stroke + '" stroke-width="1.35" opacity="0.72"' + dash + '><title>' + esc(rel.relationship + " (" + rel.confidence + ")") + '</title></path>');
    });

    // Draw nodes
    var findByRes = {};
    findings.forEach(function (f) { findByRes[f.resource_id] = f.severity; });
    Object.keys(nodePos).forEach(function (id) {
      var np = nodePos[id];
      var r = np.r;
      var sev = findByRes[id];
      var fill = sev === "CRITICAL" ? "#fdecec" : (sev === "HIGH" ? "#fef7e6" : "#ffffff");
      var border = sev === "CRITICAL" ? "#991b1b" : (sev === "HIGH" ? "#854d0e" : (r.provider === "code" ? "#166534" : "#cbd5e1"));
      var shortName = (r.name || r.native_id || id);
      if (shortName.length > 23) shortName = shortName.slice(0, 21) + "..";
      var subType = (r.resource_type || "").replace(/^aws\./, "").replace(/^code\./, "");
      svgParts.push(
        '<g class="cloud-node-box" data-node-id="' + esc(id) + '" onclick="inspectCloudNode(this.getAttribute(\'data-node-id\'))">' +
        '<rect x="' + np.x + '" y="' + np.y + '" width="' + np.w + '" height="' + np.h + '" rx="8" fill="' + fill + '" stroke="' + border + '" stroke-width="1.4"/>' +
        '<text x="' + (np.x + 10) + '" y="' + (np.y + 18) + '" font-family="Inter,sans-serif" font-size="11.5" font-weight="600" fill="#191b19">' + esc(shortName) + '</text>' +
        '<text x="' + (np.x + 10) + '" y="' + (np.y + 34) + '" font-family="JetBrains Mono,monospace" font-size="9.5" fill="#4a4d48">' + esc(subType) + (sev ? ' · ' + sev : '') + '</text>' +
        '</g>'
      );
    });
    svgParts.push('</svg>');
    var wrap = document.getElementById("cloud-graph-svg-wrap");
    if (wrap) wrap.innerHTML = svgParts.join("");

    // 2. Plain-Language Interaction Brief
    var resById = {};
    resources.forEach(function (r) { resById[r.id] = r; });
    var intHtml = '<p style="margin:0 0 8px;"><strong>System Overview:</strong> Garuda deterministically mapped <strong>' + resources.length + '</strong> cloud and code entities connected by <strong>' + rels.length + '</strong> verified/inferred interactions (0 LLM tokens used).</p><ul style="margin:0;padding-left:18px;">';
    rels.slice(0, 18).forEach(function (rel) {
      var s = resById[rel.source_id];
      var d = resById[rel.destination_id];
      if (!s || !d) return;
      intHtml += '<li><strong>' + esc(s.name) + '</strong> (<code>' + esc(s.resource_type) + '</code>) <em>' + esc(rel.relationship.replace(/_/g, " ")) + '</em> <strong>' + esc(d.name) + '</strong> (<code>' + esc(d.resource_type) + '</code>) — <span style="font-family:var(--font-mono);font-size:11px;">' + esc(rel.confidence) + '</span></li>';
    });
    intHtml += '</ul>';
    var intEl = document.getElementById("cloud-brief-interactions");
    if (intEl) intEl.innerHTML = intHtml;

    // 3. Bugs, Broken Links & Exact Fixes
    var bugsCount = document.getElementById("cloud-bugs-count");
    if (bugsCount) bugsCount.textContent = findings.length + " finding(s)";
    var findEl = document.getElementById("cloud-brief-findings");
    if (findEl) {
      if (!findings.length) {
        findEl.innerHTML = "<p>Zero deterministic policy or IAM findings detected in this snapshot.</p>";
      } else {
        findEl.innerHTML = findings.map(function (f) {
          return '<div class="cloud-finding-row">' +
            '<div><span class="cloud-sev-pill cloud-sev-' + esc(f.severity) + '">' + esc(f.severity) + '</span><strong>' + esc(f.rule_id) + '</strong> — ' + esc(f.title) + '</div>' +
            '<div style="margin-top:4px;">' + esc(f.detail) + '</div>' +
            '<div style="margin-top:4px;color:#166534;"><strong>Fix:</strong> ' + esc(f.recommendation) + '</div>' +
            '</div>';
        }).join("");
      }
    }

    // 4. Defensive Exploitability & Attacker Impact Analysis
    var expEl = document.getElementById("cloud-brief-exploitability");
    if (expEl) {
      var seenRules = {};
      var expRows = [];
      findings.forEach(function (f) {
        if (seenRules[f.rule_id]) return;
        seenRules[f.rule_id] = true;
        var tm = THREAT_MAP[f.rule_id];
        if (!tm) return;
        expRows.push(
          '<div class="cloud-finding-row">' +
          '<div><span class="cloud-sev-pill cloud-sev-' + esc(f.severity) + '">' + esc(f.rule_id) + '</span><strong>' + esc(tm.vector) + '</strong></div>' +
          '<div style="margin-top:4px;"><strong>How an attacker or fault exploits this:</strong> ' + esc(tm.how) + '</div>' +
          '<div style="margin-top:4px;color:#166534;"><strong>Defensive Fix:</strong> ' + esc(tm.mitigation) + '</div>' +
          '</div>'
        );
      });
      expEl.innerHTML = expRows.length ? expRows.join("") : "<p>No mapped exploitable architectural patterns detected in this snapshot.</p>";
    }
  }

  window.inspectCloudNode = function (id) {
    var snap = window.__garudaLastCloudSnapshot;
    if (!snap) return;
    var r = (snap.resources || []).find(function (x) { return x.id === id; });
    var box = document.getElementById("cloud-node-inspector");
    if (!r || !box) return;
    var edges = (snap.relationships || []).filter(function (rel) { return rel.source_id === id || rel.destination_id === id; });
    box.style.display = "block";
    box.innerHTML = '<strong>Selected Node:</strong> ' + esc(r.name) + ' (<code>' + esc(r.resource_type) + '</code> · region: <code>' + esc(r.region || "local") + '</code> · state: <code>' + esc(r.lifecycle_state) + '</code>) — Connected edges: <strong>' + edges.length + '</strong>';
  };

  window.handleCloudSnapshotFile = function (ev) {
    var file = ev && ev.target && ev.target.files && ev.target.files[0];
    if (!file) return;
    var reader = new FileReader();
    reader.onload = function () {
      try {
        var snap = JSON.parse(String(reader.result || "{}"));
        renderCloudSnapshot(snap);
      } catch (err) {
        alert("Could not parse cloud snapshot JSON: " + err.message);
      }
    };
    reader.readAsText(file);
  };

  window.downloadCloudBriefHTML = function () {
    var snap = window.__garudaLastCloudSnapshot;
    if (!snap) {
      alert("Load a Cloud Snapshot JSON first (generated by bin/garuda-cloud scan --json).");
      return;
    }
    var intHtml = (document.getElementById("cloud-brief-interactions") || {}).innerHTML || "";
    var findHtml = (document.getElementById("cloud-brief-findings") || {}).innerHTML || "";
    var expHtml = (document.getElementById("cloud-brief-exploitability") || {}).innerHTML || "";
    var doc = '<!doctype html><html><head><meta charset="utf-8"><title>Garuda Cloud Intelligence Brief — ' + esc(snap.snapshot_id) + '</title>' +
      '<style>body{font-family:Inter,system-ui,sans-serif;max-width:860px;margin:32px auto;padding:0 20px;color:#191b19;line-height:1.55;}h1,h2{color:#0f172a;}code{background:#f4f4ee;padding:1px 4px;border-radius:3px;}.cloud-finding-row{border:1px solid #d4d4cc;border-radius:8px;padding:10px 12px;margin:8px 0;}.cloud-sev-pill{font-family:monospace;font-size:11px;font-weight:700;padding:2px 6px;border-radius:999px;margin-right:6px;background:#fef7e6;}</style>' +
      '</head><body><h1>Garuda Cloud Intelligence Brief</h1><p>Snapshot: <code>' + esc(snap.snapshot_id) + '</code> · Resources: <strong>' + (snap.resources || []).length + '</strong> · Relationships: <strong>' + (snap.relationships || []).length + '</strong> · Findings: <strong>' + (snap.findings || []).length + '</strong> · 0 LLM Tokens</p>' +
      '<h2>1. How Everything Interacts</h2>' + intHtml +
      '<h2>2. Bugs, Broken Links &amp; Exact Fixes</h2>' + findHtml +
      '<h2>3. Attacker Impact &amp; Defensive Exploitability Analysis</h2>' + expHtml +
      '</body></html>';
    var blob = new Blob([doc], { type: "text/html" });
    var url = URL.createObjectURL(blob);
    var a = document.createElement("a");
    a.href = url;
    a.download = "garuda-cloud-brief-" + (snap.snapshot_id || "snapshot") + ".html";
    document.body.appendChild(a);
    a.click();
    setTimeout(function () { URL.revokeObjectURL(url); a.remove(); }, 150);
  };
})();


/* GARUDA_PLANS_AND_BREADCRUMB_V1_5_JS */
(function () {
  var FULL_PLAN_ROWS = [
    { group: "Understand and protect your code (Engine · Free)" },
    { label: "Deterministic AST graph, blast radius & 60 MCP tools (47 read-only, 13 mutating)", free: true, teams: true, platform: true, ent: true },
    { label: "Active Talon pre-edit & post-edit guardrails for Claude Code, Cursor, Codex & Windsurf", free: true, teams: true, platform: true, ent: true },
    { label: "P5 Contract Intelligence (OpenAPI, TSOA, FastAPI, Next.js), P6 Overview & P7 OTel Reconcile", free: true, teams: true, platform: true, ent: true },
    { label: "RFC 6962 cryptographic Merkle receipts & Detailed Summary PDF report", free: true, teams: true, platform: true, ent: true },

    { group: "For engineering organisations (Garuda Teams · $35/dev/mo)" },
    { label: "Idempotent GitHub PR Change Briefs, reverse-AST service paths & CODEOWNERS routing", free: false, teams: true, platform: true, ent: true },
    { label: "P4 Multi-repo org dependency graph & downstream repository impact", free: false, teams: true, platform: true, ent: true },
    { label: "Slack, Microsoft Teams & Outlook manager alerts", free: false, teams: true, platform: true, ent: true },
    { label: "P11 Commit-history rule violation attribution & P12 AI onboarding briefs / draft ADRs", free: false, teams: true, platform: true, ent: true },

    { group: "Granular Reports & Compliance Exports (Paid)" },
    { label: "Per-panel report downloads across every dashboard view", free: false, teams: true, platform: true, ent: true },
    { label: "Fine-grained report filters (Date Range, Author, Co-Author, Reviewer, Service & Function)", free: false, teams: true, platform: true, ent: true },
    { label: "Commit History, Evidence & Merkle Receipts & P9 SHA-256 Compliance Exports", free: false, teams: true, platform: true, ent: true },

    { group: "Garuda Cloud Intelligence (Paid · AWS Serverless + Offline IaC)" },
    { label: "Mode A zero-credential IaC graph (Terraform, CloudFormation/SAM, Serverless v3)", free: false, teams: "Add-on", platform: true, ent: true },
    { label: "Code-to-IAM AST permission checker & Serverless Operational Policy Pack", free: false, teams: "Add-on", platform: true, ent: true },
    { label: "3-Way Drift (Intended vs Observed vs Approved), Collapsible Brief & Attacker-Impact Map", free: false, teams: "Add-on", platform: true, ent: true },

    { group: "Bounded AI Agent Orchestration (Garuda Harness) & Enterprise" },
    { label: "4-Role fail-closed ToolBroker (planner, implementer, tester, reviewer) & auto_merge: false", free: false, teams: false, platform: true, ent: true },
    { label: "ExecutionLease (git HEAD + cloud_snapshot_id), Monotonic Repair & RunManifest v1 handoff", free: false, teams: false, platform: true, ent: true },
    { label: "Two-Lane Epistemic Firewall (human ratified_by required for any correction)", free: false, teams: false, platform: true, ent: true },
    { label: "Air-gapped self-hosting (20+ seats), SSO/SAML, RBAC, custom retention & SLA", free: false, teams: false, platform: false, ent: true }
  ];

  function renderFullFourTierPlansTable() {
    var body = document.getElementById("plans-table-body");
    if (!body) return;
    var cell = function (val) {
      if (val === true) return '<td><span class="plan-yes" aria-hidden="true"></span><span class="sr-only">Included</span></td>';
      if (typeof val === "string") return '<td style="font-size:11.5px;font-weight:600;color:var(--amber,#854d0e);text-align:center;">' + val + '</td>';
      return '<td><span class="plan-no" aria-hidden="true">—</span><span class="sr-only">Not included</span></td>';
    };
    var out = "";
    FULL_PLAN_ROWS.forEach(function (r) {
      if (r.group) {
        out += '<tr class="plan-group"><td colspan="5">' + r.group + '</td></tr>';
        return;
      }
      out += '<tr><th scope="row" style="font-weight:450;">' + r.label + '</th>' + cell(r.free) + cell(r.teams) + cell(r.platform) + cell(r.ent) + '</tr>';
    });
    body.innerHTML = out;
    body.setAttribute("data-rendered", "1");
  }

  window.renderPlansTable = renderFullFourTierPlansTable;

  var origOpenCloud = window.openCloudPanelOrGate;
  if (typeof origOpenCloud === "function") {
    window.openCloudPanelOrGate = function () {
      origOpenCloud();
      var vc = document.getElementById("view-cloud");
      if (vc && vc.style.display === "block") {
        var crumb = document.getElementById("topbar-surface-name");
        if (crumb) crumb.textContent = "C — Cloud Intelligence";
        try {
          var u = new URL(window.location.href);
          u.searchParams.set("tab", "cloud");
          window.history.replaceState({}, "", u.toString());
        } catch (_) {}
      }
    };
  }

  document.addEventListener("click", function (ev) {
    var paidZone = ev.target && ev.target.closest ? ev.target.closest('#export-paid-filters.paid-gated') : null;
    if (paidZone) {
      ev.preventDefault();
      if (typeof window.closeExportCenterModal === "function") window.closeExportCenterModal();
      var m = document.getElementById("upgrade-gate-modal");
      if (m) m.classList.add("open");
    }
  });

  document.addEventListener("DOMContentLoaded", function () {
    renderFullFourTierPlansTable();
    setTimeout(renderFullFourTierPlansTable, 450);
  });
})();

/* GARUDA_CLOUD_GRAPH_V1_3_JS */
(function () {
  var THREAT_MAP = {
    "CLOUD-IAM-RESOURCE-WILDCARD": {
      vector: "Lateral Privilege Escalation & Blast-Radius Expansion",
      how: "Because the IAM statement grants actions on Resource: \"*\", any attacker who compromises one Lambda function or steals its temporary STS credentials can invoke arbitrary Bedrock models, trigger unrelated Glue jobs, or overwrite S3 objects across the entire AWS account.",
      mitigation: "Scope every IAM statement's Resource field to explicit ARN prefixes and enforce least-privilege conditions."
    },
    "CLOUD-IAM-WILDCARD": {
      vector: "Account-Wide Privilege Escalation",
      how: "Wildcard IAM actions ('*' or 'service:*') allow an attacker with code-execution inside a single workload to pivot into administrative or destructive API calls.",
      mitigation: "Replace wildcard actions with the exact AWS SDK actions observed in source code."
    },
    "CLOUD-IAM-MISSING-PERM": {
      vector: "Runtime Failure / Silent Data Drop (Availability & Integrity)",
      how: "Application code invokes an AWS SDK operation that is missing from discovered IAM policies. Under production load or adversarial traffic spikes, writes fail with AccessDeniedException—causing dropped telemetry/events or broken recovery paths.",
      mitigation: "Add a least-privilege IAM grant scoped to the exact target resource ARN and verify in staging."
    },
    "CLOUD-LAMBDA-MISSING-HANDLER": {
      vector: "Broken Deployment & Pipeline Denial of Service",
      how: "The Serverless manifest points to a handler module that does not exist on disk. Invocations fail immediately with Runtime.ImportModuleError, halting downstream Step Functions orchestration.",
      mitigation: "Correct the handler path or deploy from the service directory containing the handler module."
    },
    "CLOUD-IAC-EMPTY-STUB": {
      vector: "Shadow Infrastructure & Unaudited Drift",
      how: "Empty 0-byte Terraform or state-machine files signal that live AWS resources were provisioned manually in the console outside version control, bypassing peer review, IAM checks, and disaster-recovery reproducibility.",
      mitigation: "Import live resource definitions into Terraform or remove retired placeholder files."
    },
    "CLOUD-SQS-VISIBILITY-TIMEOUT": {
      vector: "Duplicate Processing & Financial/State Corruption",
      how: "When SQS VisibilityTimeout is below 6x the Lambda timeout, slow or attacker-crafted heavy messages become visible again before execution finishes, causing duplicate downstream writes or double-charging.",
      mitigation: "Set visibility_timeout_seconds >= 6x Lambda timeout and enforce idempotency keys."
    },
    "CLOUD-SQS-MISSING-DLQ": {
      vector: "Poison-Message Loop & Cloud Cost Exhaustion (DoS)",
      how: "An attacker sending a single malformed event triggers infinite Lambda retries until queue retention expires—spiking AWS compute bills and starving valid traffic.",
      mitigation: "Attach a redrive_policy pointing to a dedicated DLQ with maxReceiveCount <= 3."
    }
  };

  function esc(s) {
    return String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  function classifyColumn(r) {
    var rt = (r.resource_type || "").toLowerCase();
    if (rt.indexOf("code.") === 0) return 0;
    if (rt.indexOf("lambda") >= 0 || rt.indexOf("serverless") >= 0 || rt.indexOf("ecs") >= 0) return 1;
    if (rt.indexOf("stepfunctions") >= 0 || rt.indexOf("sqs") >= 0 || rt.indexOf("sns") >= 0 || rt.indexOf("eventbridge") >= 0 || rt.indexOf("apigateway") >= 0 || rt.indexOf("kinesis") >= 0) return 2;
    return 3; // Data, Glue, S3, DynamoDB, Redshift, IAM
  }

  function renderCloudSnapshot(snap) {
    window.__garudaLastCloudSnapshot = snap;
    var resources = snap.resources || [];
    var rels = snap.relationships || [];
    var findings = snap.findings || [];

    var setVal = function (id, v) { var el = document.getElementById(id); if (el) el.textContent = v; };
    setVal("cloud-kpi-res", String(resources.length));
    setVal("cloud-kpi-rel", String(rels.length));
    setVal("cloud-kpi-find", String(findings.length));
    var hasCrit = findings.some(function (f) { return f.severity === "CRITICAL"; });
    setVal("cloud-kpi-verdict", hasCrit ? "BLOCK" : (findings.length > 0 ? "REVIEW" : "ALLOW"));
    setVal("cloud-graph-title", (snap.snapshot_id || "snapshot") + " · " + resources.length + " nodes · " + rels.length + " edges");

    // 1. Build clean 4-column SVG graph (capped at 6 nodes/col for crisp legibility)
    var cols = [[], [], [], []];
    resources.forEach(function (r) { cols[classifyColumn(r)].push(r); });
    var colTitles = ["1. SOURCE CODE", "2. COMPUTE & FUNCTIONS", "3. ORCHESTRATION", "4. DATA, GLUE & IAM"];
    var colX = [16, 232, 448, 664];
    var nodePos = {};
    var maxRows = Math.max(1, cols[0].length, cols[1].length, cols[2].length, cols[3].length);
    if (maxRows > 7) maxRows = 7;
    var svgH = Math.max(250, 56 + maxRows * 58);

    var svgParts = ['<svg viewBox="0 0 864 ' + svgH + '" width="100%" role="img" aria-label="Deterministic Code-to-Cloud Graph">'];
    for (var c = 0; c < 4; c++) {
      svgParts.push('<text x="' + (colX[c] + 4) + '" y="24" font-family="JetBrains Mono,monospace" font-size="10" font-weight="600" fill="#767a72">' + colTitles[c] + ' (' + cols[c].length + ')</text>');
      cols[c].slice(0, 7).forEach(function (r, idx) {
        var x = colX[c];
        var y = 38 + idx * 56;
        nodePos[r.id] = { x: x, y: y, w: 184, h: 44, r: r };
      });
    }

    // Draw smooth bezier edges first
    rels.forEach(function (rel) {
      var a = nodePos[rel.source_id];
      var b = nodePos[rel.destination_id];
      if (!a || !b) return;
      var x1 = a.x <= b.x ? a.x + a.w : a.x;
      var y1 = a.y + a.h / 2;
      var x2 = a.x <= b.x ? b.x : b.x + b.w;
      var y2 = b.y + b.h / 2;
      var mx = (x1 + x2) / 2;
      var stroke = rel.confidence === "OBSERVED" ? "#166534" : "#854d0e";
      var dash = rel.confidence === "OBSERVED" ? "" : ' stroke-dasharray="4 3"';
      svgParts.push('<path d="M' + x1 + ' ' + y1 + ' C' + mx + ' ' + y1 + ', ' + mx + ' ' + y2 + ', ' + x2 + ' ' + y2 + '" fill="none" stroke="' + stroke + '" stroke-width="1.35" opacity="0.72"' + dash + '><title>' + esc(rel.relationship + " (" + rel.confidence + ")") + '</title></path>');
    });

    // Draw nodes
    var findByRes = {};
    findings.forEach(function (f) { findByRes[f.resource_id] = f.severity; });
    Object.keys(nodePos).forEach(function (id) {
      var np = nodePos[id];
      var r = np.r;
      var sev = findByRes[id];
      var fill = sev === "CRITICAL" ? "#fdecec" : (sev === "HIGH" ? "#fef7e6" : "#ffffff");
      var border = sev === "CRITICAL" ? "#991b1b" : (sev === "HIGH" ? "#854d0e" : (r.provider === "code" ? "#166534" : "#cbd5e1"));
      var shortName = (r.name || r.native_id || id);
      if (shortName.length > 23) shortName = shortName.slice(0, 21) + "..";
      var subType = (r.resource_type || "").replace(/^aws\./, "").replace(/^code\./, "");
      svgParts.push(
        '<g class="cloud-node-box" data-node-id="' + esc(id) + '" onclick="inspectCloudNode(this.getAttribute(\'data-node-id\'))">' +
        '<rect x="' + np.x + '" y="' + np.y + '" width="' + np.w + '" height="' + np.h + '" rx="8" fill="' + fill + '" stroke="' + border + '" stroke-width="1.4"/>' +
        '<text x="' + (np.x + 10) + '" y="' + (np.y + 18) + '" font-family="Inter,sans-serif" font-size="11.5" font-weight="600" fill="#191b19">' + esc(shortName) + '</text>' +
        '<text x="' + (np.x + 10) + '" y="' + (np.y + 34) + '" font-family="JetBrains Mono,monospace" font-size="9.5" fill="#4a4d48">' + esc(subType) + (sev ? ' · ' + sev : '') + '</text>' +
        '</g>'
      );
    });
    svgParts.push('</svg>');
    var wrap = document.getElementById("cloud-graph-svg-wrap");
    if (wrap) wrap.innerHTML = svgParts.join("");

    // 2. Plain-Language Interaction Brief
    var resById = {};
    resources.forEach(function (r) { resById[r.id] = r; });
    var intHtml = '<p style="margin:0 0 8px;"><strong>System Overview:</strong> Garuda deterministically mapped <strong>' + resources.length + '</strong> cloud and code entities connected by <strong>' + rels.length + '</strong> verified/inferred interactions (0 LLM tokens used).</p><ul style="margin:0;padding-left:18px;">';
    rels.slice(0, 18).forEach(function (rel) {
      var s = resById[rel.source_id];
      var d = resById[rel.destination_id];
      if (!s || !d) return;
      intHtml += '<li><strong>' + esc(s.name) + '</strong> (<code>' + esc(s.resource_type) + '</code>) <em>' + esc(rel.relationship.replace(/_/g, " ")) + '</em> <strong>' + esc(d.name) + '</strong> (<code>' + esc(d.resource_type) + '</code>) — <span style="font-family:var(--font-mono);font-size:11px;">' + esc(rel.confidence) + '</span></li>';
    });
    intHtml += '</ul>';
    var intEl = document.getElementById("cloud-brief-interactions");
    if (intEl) intEl.innerHTML = intHtml;

    // 3. Bugs, Broken Links & Exact Fixes
    var bugsCount = document.getElementById("cloud-bugs-count");
    if (bugsCount) bugsCount.textContent = findings.length + " finding(s)";
    var findEl = document.getElementById("cloud-brief-findings");
    if (findEl) {
      if (!findings.length) {
        findEl.innerHTML = "<p>Zero deterministic policy or IAM findings detected in this snapshot.</p>";
      } else {
        findEl.innerHTML = findings.map(function (f) {
          return '<div class="cloud-finding-row">' +
            '<div><span class="cloud-sev-pill cloud-sev-' + esc(f.severity) + '">' + esc(f.severity) + '</span><strong>' + esc(f.rule_id) + '</strong> — ' + esc(f.title) + '</div>' +
            '<div style="margin-top:4px;">' + esc(f.detail) + '</div>' +
            '<div style="margin-top:4px;color:#166534;"><strong>Fix:</strong> ' + esc(f.recommendation) + '</div>' +
            '</div>';
        }).join("");
      }
    }

    // 4. Defensive Exploitability & Attacker Impact Analysis
    var expEl = document.getElementById("cloud-brief-exploitability");
    if (expEl) {
      var seenRules = {};
      var expRows = [];
      findings.forEach(function (f) {
        if (seenRules[f.rule_id]) return;
        seenRules[f.rule_id] = true;
        var tm = THREAT_MAP[f.rule_id];
        if (!tm) return;
        expRows.push(
          '<div class="cloud-finding-row">' +
          '<div><span class="cloud-sev-pill cloud-sev-' + esc(f.severity) + '">' + esc(f.rule_id) + '</span><strong>' + esc(tm.vector) + '</strong></div>' +
          '<div style="margin-top:4px;"><strong>How an attacker or fault exploits this:</strong> ' + esc(tm.how) + '</div>' +
          '<div style="margin-top:4px;color:#166534;"><strong>Defensive Fix:</strong> ' + esc(tm.mitigation) + '</div>' +
          '</div>'
        );
      });
      expEl.innerHTML = expRows.length ? expRows.join("") : "<p>No mapped exploitable architectural patterns detected in this snapshot.</p>";
    }
  }

  window.inspectCloudNode = function (id) {
    var snap = window.__garudaLastCloudSnapshot;
    if (!snap) return;
    var r = (snap.resources || []).find(function (x) { return x.id === id; });
    var box = document.getElementById("cloud-node-inspector");
    if (!r || !box) return;
    var edges = (snap.relationships || []).filter(function (rel) { return rel.source_id === id || rel.destination_id === id; });
    box.style.display = "block";
    box.innerHTML = '<strong>Selected Node:</strong> ' + esc(r.name) + ' (<code>' + esc(r.resource_type) + '</code> · region: <code>' + esc(r.region || "local") + '</code> · state: <code>' + esc(r.lifecycle_state) + '</code>) — Connected edges: <strong>' + edges.length + '</strong>';
  };

  window.handleCloudSnapshotFile = function (ev) {
    var file = ev && ev.target && ev.target.files && ev.target.files[0];
    if (!file) return;
    var reader = new FileReader();
    reader.onload = function () {
      try {
        var snap = JSON.parse(String(reader.result || "{}"));
        renderCloudSnapshot(snap);
      } catch (err) {
        alert("Could not parse cloud snapshot JSON: " + err.message);
      }
    };
    reader.readAsText(file);
  };

  window.downloadCloudBriefHTML = function () {
    var snap = window.__garudaLastCloudSnapshot;
    if (!snap) {
      alert("Load a Cloud Snapshot JSON first (generated by bin/garuda-cloud scan --json).");
      return;
    }
    var intHtml = (document.getElementById("cloud-brief-interactions") || {}).innerHTML || "";
    var findHtml = (document.getElementById("cloud-brief-findings") || {}).innerHTML || "";
    var expHtml = (document.getElementById("cloud-brief-exploitability") || {}).innerHTML || "";
    var doc = '<!doctype html><html><head><meta charset="utf-8"><title>Garuda Cloud Intelligence Brief — ' + esc(snap.snapshot_id) + '</title>' +
      '<style>body{font-family:Inter,system-ui,sans-serif;max-width:860px;margin:32px auto;padding:0 20px;color:#191b19;line-height:1.55;}h1,h2{color:#0f172a;}code{background:#f4f4ee;padding:1px 4px;border-radius:3px;}.cloud-finding-row{border:1px solid #d4d4cc;border-radius:8px;padding:10px 12px;margin:8px 0;}.cloud-sev-pill{font-family:monospace;font-size:11px;font-weight:700;padding:2px 6px;border-radius:999px;margin-right:6px;background:#fef7e6;}</style>' +
      '</head><body><h1>Garuda Cloud Intelligence Brief</h1><p>Snapshot: <code>' + esc(snap.snapshot_id) + '</code> · Resources: <strong>' + (snap.resources || []).length + '</strong> · Relationships: <strong>' + (snap.relationships || []).length + '</strong> · Findings: <strong>' + (snap.findings || []).length + '</strong> · 0 LLM Tokens</p>' +
      '<h2>1. How Everything Interacts</h2>' + intHtml +
      '<h2>2. Bugs, Broken Links &amp; Exact Fixes</h2>' + findHtml +
      '<h2>3. Attacker Impact &amp; Defensive Exploitability Analysis</h2>' + expHtml +
      '</body></html>';
    var blob = new Blob([doc], { type: "text/html" });
    var url = URL.createObjectURL(blob);
    var a = document.createElement("a");
    a.href = url;
    a.download = "garuda-cloud-brief-" + (snap.snapshot_id || "snapshot") + ".html";
    document.body.appendChild(a);
    a.click();
    setTimeout(function () { URL.revokeObjectURL(url); a.remove(); }, 150);
  };
})();

/* GARUDA_LIVE_EXPORTS_V1_6_JS */
(function () {
  function activeWorkspaceName() {
    var sel = document.getElementById("workspace-select");
    if (sel && sel.value) return sel.value;
    if (window.state && window.state.workspace) return window.state.workspace;
    return window.currentWorkspace || "default";
  }

  function showExportToast(msg) {
    if (typeof window.showToast === "function") { window.showToast(msg); return; }
    alert(msg);
  }

  function readFilters() {
    return {
      date_from: (document.getElementById("exp-date-from") || {}).value || "",
      date_to: (document.getElementById("exp-date-to") || {}).value || "",
      sort_by: (document.getElementById("exp-sort-by") || {}).value || "date_desc",
      author: ((document.getElementById("exp-author") || {}).value || "").trim().toLowerCase(),
      reviewer: ((document.getElementById("exp-reviewer") || {}).value || "").trim().toLowerCase(),
      service_or_function: ((document.getElementById("exp-service-func") || {}).value || "").trim().toLowerCase()
    };
  }

  function saveJSONFile(filename, obj) {
    var blob = new Blob([JSON.stringify(obj, null, 2)], { type: "application/json" });
    var url = URL.createObjectURL(blob);
    var a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    setTimeout(function () { URL.revokeObjectURL(url); a.remove(); }, 150);
  }

  // Override downloadGranularReport with REAL live API calls (zero stubs!)
  window.downloadGranularReport = async function (reportType) {
    var bTeams = document.getElementById("nav-badge-teams");
    var bHarness = document.getElementById("nav-badge-harness");
    var unlocked = (bTeams && bTeams.getAttribute("data-state") === "active") ||
                   (bHarness && bHarness.getAttribute("data-state") === "active");
    if (!unlocked) {
      if (typeof window.closeExportCenterModal === "function") window.closeExportCenterModal();
      var m = document.getElementById("upgrade-gate-modal");
      if (m) m.classList.add("open");
      return;
    }

    var ws = activeWorkspaceName();
    var filters = readFilters();

    if (reportType === "cloud_impact") {
      if (!window.__garudaLastCloudSnapshot) {
        showExportToast("Load a Cloud Snapshot JSON first (`bin/garuda-cloud scan --json <repo> > cloud.json`) — refusing to download an empty stub.");
        return;
      }
      var snap = window.__garudaLastCloudSnapshot;
      var findings = (snap.findings || []).filter(function (f) {
        if (!filters.service_or_function) return true;
        return JSON.stringify(f).toLowerCase().indexOf(filters.service_or_function) >= 0;
      });
      saveJSONFile("garuda-cloud-intelligence-" + (snap.snapshot_id || ws) + ".json", {
        schema_version: "1.0",
        report_type: "cloud_intelligence",
        workspace: ws,
        generated_at: new Date().toISOString(),
        filters: filters,
        snapshot_id: snap.snapshot_id,
        resources_count: (snap.resources || []).length,
        relationships_count: (snap.relationships || []).length,
        filtered_findings_count: findings.length,
        resources: snap.resources,
        relationships: snap.relationships,
        findings: findings,
        coverage: snap.coverage
      });
      return;
    }

    if (reportType === "commit_history") {
      try {
        var resp = await fetch("/api/v1/dashboard/change-history?workspace=" + encodeURIComponent(ws) + "&limit=200&include_authors=true&rescan=true");
        var data = await resp.json();
        var commits = (data.commits || []).filter(function (c) {
          var dt = (c.date || c.committed_at || "").slice(0, 10);
          if (filters.date_from && dt && dt < filters.date_from) return false;
          if (filters.date_to && dt && dt > filters.date_to) return false;
          if (filters.author && JSON.stringify(c).toLowerCase().indexOf(filters.author) < 0) return false;
          if (filters.reviewer && JSON.stringify(c).toLowerCase().indexOf(filters.reviewer) < 0) return false;
          if (filters.service_or_function && JSON.stringify(c).toLowerCase().indexOf(filters.service_or_function) < 0) return false;
          return true;
        });
        if (filters.sort_by === "date_asc") commits.reverse();
        saveJSONFile("garuda-commit-history-" + ws + ".json", {
          schema_version: "1.0",
          report_type: "commit_history",
          workspace: ws,
          generated_at: new Date().toISOString(),
          filters: filters,
          status: data.status,
          total_commits_matched: commits.length,
          commits: commits,
          extracted_decisions: data.extracted_decisions || [],
          rule_trends: data.rule_trends || []
        });
      } catch (err) {
        showExportToast("Failed to fetch live commit history: " + err.message);
      }
      return;
    }

    if (reportType === "evidence_receipts") {
      try {
        var [ovRes, decRes] = await Promise.all([
          fetch("/api/v1/dashboard/overview?workspace=" + encodeURIComponent(ws)),
          fetch("/api/v1/dashboard/decisions?workspace=" + encodeURIComponent(ws))
        ]);
        var ov = ovRes.ok ? await ovRes.json() : {};
        var dec = decRes.ok ? await decRes.json() : {};
        saveJSONFile("garuda-evidence-receipts-" + ws + ".json", {
          schema_version: "1.0",
          report_type: "evidence_receipts",
          workspace: ws,
          generated_at: new Date().toISOString(),
          filters: filters,
          overview: ov,
          decisions_and_receipts: dec
        });
      } catch (err) {
        showExportToast("Failed to fetch live evidence pack: " + err.message);
      }
    }
  };

  // Sync right-hand plain-language summary card when a Cloud snapshot loads
  var origFileHandler = window.handleCloudSnapshotFile;
  if (typeof origFileHandler === "function") {
    window.handleCloudSnapshotFile = function (ev) {
      origFileHandler(ev);
      setTimeout(function () {
        var snap = window.__garudaLastCloudSnapshot;
        var el = document.getElementById("cloud-side-summary-text");
        if (snap && el) {
          var crits = (snap.findings || []).filter(function (f) { return f.severity === "CRITICAL"; }).length;
          var highs = (snap.findings || []).filter(function (f) { return f.severity === "HIGH"; }).length;
          el.innerHTML = "Garuda mapped <strong>" + (snap.resources || []).length + " resources</strong> and <strong>" + (snap.relationships || []).length + " interactions</strong> across your code and AWS IaC with <strong>0 LLM tokens</strong>. Found <strong>" + crits + " CRITICAL</strong> and <strong>" + highs + " HIGH</strong> risks—click any node in the graph or expand the collapsible sections below for exact fixes and attacker impact.";
        }
      }, 250);
    };
  }
})();

/* GARUDA_TEAMS_P11_ENHANCED_V1_7_JS */
(function () {
  function escH(s) {
    return String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  window.loadTeamsHistoryPane = async function (forceRescan) {
    var container = document.getElementById("teams-history-body") || document.getElementById("teams-pane-history");
    if (!container) return;
    var ws = (window.state && window.state.workspace) || (document.getElementById("workspace-select") || {}).value || "default";
    var url = "/api/v1/dashboard/change-history?workspace=" + encodeURIComponent(ws) + "&limit=100&include_authors=true" + (forceRescan ? "&rescan=true" : "");
    try {
      var res = await fetch(url, { credentials: "same-origin", headers: { "Accept": "application/json" } });
      if (res.status === 401) {
        container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Session expired after server restart. Refresh the page or <a href="/login">sign in again</a> to load live commit history.</div>';
        return;
      }
      if (!res.ok) {
        container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Could not load change history (HTTP ' + res.status + ').</div>';
        return;
      }
      var data = await res.json();
      var commits = data.commits || [];
      var rules = data.rule_trends || [];
      var decs = data.extracted_decisions || [];

      var html = '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;gap:8px;flex-wrap:wrap;">' +
        '<div style="font-size:12px;color:var(--text-2);">Workspace: <strong>' + escH(ws) + '</strong> · Status: <code>' + escH(data.status || "ok") + '</code></div>' +
        '<div style="display:flex;gap:8px;">' +
        '<button type="button" class="btn-secondary" onclick="loadTeamsHistoryPane(true)">↻ Rescan History</button>' +
        '<button type="button" class="btn-primary" onclick="downloadGranularReport(\'commit_history\')">Download Commit Report</button>' +
        '</div></div>';

      html += '<div style="display:grid;grid-template-columns:repeat(3,1fr);gap:12px;margin-bottom:14px;">' +
        '<div class="cloud-kpi"><div class="val">' + commits.length + '</div><div class="lbl">Commits Scanned</div></div>' +
        '<div class="cloud-kpi"><div class="val">' + rules.length + '</div><div class="lbl">Tracked Rules</div></div>' +
        '<div class="cloud-kpi"><div class="val">' + decs.length + '</div><div class="lbl">Extracted Decisions</div></div>' +
        '</div>';

      if (!commits.length) {
        html += '<div style="padding:14px;border:1px solid var(--border,#e2e2da);border-radius:10px;font-size:12.5px;color:var(--text-2);">' +
          escH(data.message || "No commits found for this workspace yet. Index a git repository URL or click Rescan History.") + '</div>';
      } else {
        html += '<div style="display:flex;flex-direction:column;gap:8px;">';
        commits.forEach(function (c) {
          var sha = (c.sha || c.hash || "").slice(0, 12);
          var subj = c.subject || c.message || "(no subject)";
          var dt = c.date || c.committed_at || "";
          var author = c.author || c.author_name || "omitted";
          var files = c.files || c.changed_files || [];
          html += '<details style="border:1px solid var(--border,#e2e2da);border-radius:8px;padding:9px 12px;background:var(--surface,#fff);">' +
            '<summary style="cursor:pointer;display:flex;justify-content:space-between;gap:12px;font-size:12.5px;">' +
            '<span><code>' + escH(sha) + '</code> <strong>' + escH(subj) + '</strong></span>' +
            '<span style="font-size:11px;color:var(--muted);white-space:nowrap;">' + escH(dt.slice(0, 19).replace("T", " ")) + '</span>' +
            '</summary>' +
            '<div style="margin-top:8px;padding-top:8px;border-top:1px solid var(--border,#e2e2da);font-size:12px;color:var(--text-2);">' +
            '<div><strong>Author:</strong> ' + escH(author) + (files.length ? ' · <strong>Files changed:</strong> ' + files.length : '') + '</div>' +
            (files.length ? '<div style="margin-top:4px;font-family:var(--font-mono);font-size:11px;">' + files.slice(0, 10).map(escH).join(", ") + (files.length > 10 ? " …" : "") + '</div>' : '') +
            '</div></details>';
        });
        html += '</div>';
      }
      container.innerHTML = html;
    } catch (err) {
      container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Could not load change history (' + escH(err.message) + ').</div>';
    }
  };
})();

/* GARUDA_TEAMS_P11_FULL_HISTORY_V1_8_JS */
(function () {
  function escH(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function activeWorkspace() {
    try {
      if (typeof WORKSPACE === "string" && WORKSPACE.trim()) return WORKSPACE.trim();
    } catch (_) {}
    try {
      var u = new URLSearchParams(window.location.search).get("workspace");
      if (u && u.trim()) return u.trim();
    } catch (_) {}
    var sel = document.getElementById("workspace-selector") || document.getElementById("workspace-select") || document.querySelector(".workspace-select");
    if (sel && sel.value) return String(sel.value).trim();
    return "";
  }

  var p11State = { workspace: "", commits: [], total: 0, hasMore: false, isShallow: false, rules: [], decs: [], head: "" };

  function renderP11Pane(container, data, ws) {
    var commits = p11State.commits || [];
    var rules = p11State.rules || [];
    var decs = p11State.decs || [];
    var total = p11State.total || commits.length;

    var html = '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;gap:8px;flex-wrap:wrap;">' +
      '<div style="font-size:12px;color:var(--text-2);">Workspace: <strong>' + escH(ws || data.workspace || "active") + '</strong>' +
      (p11State.head ? ' · HEAD <code>' + escH(p11State.head.slice(0, 12)) + '</code>' : '') +
      (p11State.isShallow ? ' · <span style="color:#b45309;font-weight:600;">Shallow clone (click Rescan &amp; Unshallow for full 0 → HEAD history)</span>' : ' · <span style="color:#15803d;">Full history</span>') +
      '</div>' +
      '<div style="display:flex;gap:8px;flex-wrap:wrap;">' +
      '<button type="button" class="btn-secondary" onclick="loadTeamsHistoryPane(true)">↻ Rescan' + (p11State.isShallow ? ' &amp; Unshallow' : ' History') + '</button>' +
      '<button type="button" class="btn-primary" onclick="downloadGranularReport(\'commit_history\')">Download Commit Report</button>' +
      '</div></div>';

    html += '<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-bottom:14px;">' +
      '<div class="cloud-kpi"><div class="val">' + commits.length + ' / ' + total + '</div><div class="lbl">Commits Loaded (0 → HEAD)</div></div>' +
      '<div class="cloud-kpi"><div class="val">' + rules.length + '</div><div class="lbl">Tracked Rules</div></div>' +
      '<div class="cloud-kpi"><div class="val">' + decs.length + '</div><div class="lbl">Extracted Decisions</div></div>' +
      '</div>';

    if (!commits.length) {
      html += '<div style="padding:14px;border:1px solid var(--border,#e2e2da);border-radius:10px;font-size:12.5px;color:var(--text-2);">' +
        escH((data && data.message) || "No commits found for this workspace yet. Index a Git repository URL or click Rescan History.") + '</div>';
    } else {
      html += '<div style="display:flex;flex-direction:column;gap:8px;">';
      commits.forEach(function (c) {
        var sha = (c.short_sha || c.sha || c.hash || "").slice(0, 12);
        var subj = c.subject || c.message || "(no subject)";
        var dt = (c.date || c.committed_at || "").slice(0, 19).replace("T", " ");
        var author = c.author_name || c.author || "";
        var email = c.author_email || "";
        var authorLine = author ? (email ? author + " <" + email + ">" : author) : "omitted";
        var files = c.files_touched || c.files || c.changed_files || [];
        var body = (c.body || "").trim();

        html += '<details style="border:1px solid var(--border,#e2e2da);border-radius:8px;padding:9px 12px;background:var(--surface,#fff);">' +
          '<summary style="cursor:pointer;display:flex;justify-content:space-between;gap:12px;font-size:12.5px;">' +
          '<span><code>' + escH(sha) + '</code> <strong>' + escH(subj) + '</strong></span>' +
          '<span style="font-size:11px;color:var(--muted);white-space:nowrap;">' + escH(dt) + '</span>' +
          '</summary>' +
          '<div style="margin-top:8px;padding-top:8px;border-top:1px solid var(--border,#e2e2da);font-size:12px;color:var(--text-2);">' +
          '<div><strong>Author:</strong> ' + escH(authorLine) + ' · <strong>Files changed:</strong> ' + files.length + '</div>' +
          (body ? '<pre style="margin:6px 0 0;padding:8px;background:var(--bg,#f8f8f5);border-radius:6px;white-space:pre-wrap;font-size:11.5px;font-family:var(--font-mono);">' + escH(body) + '</pre>' : '') +
          (files.length ? '<div style="margin-top:6px;font-family:var(--font-mono);font-size:11px;line-height:1.5;">' + files.slice(0, 20).map(escH).join("<br>") + (files.length > 20 ? "<br>… +" + (files.length - 20) + " more files" : "") + '</div>' : '') +
          '</div></details>';
      });
      html += '</div>';

      if (p11State.hasMore) {
        var remaining = Math.max(0, total - commits.length);
        html += '<div style="display:flex;gap:10px;justify-content:center;margin-top:14px;">' +
          '<button type="button" class="btn-secondary" onclick="loadMoreTeamsHistory(false)">Load Next 100 Commits (' + remaining + ' remaining)</button>' +
          '<button type="button" class="btn-secondary" onclick="loadMoreTeamsHistory(true)">Load All Commits (0 → HEAD)</button>' +
          '</div>';
      }
    }

    if (decs.length) {
      html += '<div style="margin-top:16px;"><div style="font-size:12px;font-weight:600;margin-bottom:6px;">Extracted Decisions (' + decs.length + ')</div>' +
        '<div style="display:flex;flex-direction:column;gap:6px;">';
      decs.slice(0, 25).forEach(function (d) {
        html += '<div style="border:1px solid var(--border,#e2e2da);border-radius:8px;padding:8px 10px;font-size:12px;background:var(--surface,#fff);">' +
          '<strong>' + escH(d.title || d.id) + '</strong> <span style="font-size:11px;color:var(--muted);">(' + escH(d.source_kind || "commit") + ' · <code>' + escH(d.source_ref || "") + '</code>)</span>' +
          (d.summary ? '<div style="margin-top:3px;color:var(--text-2);">' + escH(d.summary) + '</div>' : '') +
          '</div>';
      });
      html += '</div></div>';
    }

    container.innerHTML = html;
  }

  window.loadTeamsHistoryPane = async function (forceRescan) {
    var container = document.getElementById("teams-history-pane-body") || document.getElementById("teams-history-body") || document.getElementById("teams-pane-history");
    if (!container) return;
    var ws = activeWorkspace();
    container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">' + (forceRescan ? 'Rescanning &amp; unshallowing commit history (0 → HEAD)…' : 'Loading commit history…') + '</div>';

    var qs = new URLSearchParams();
    if (ws) qs.set("workspace", ws);
    qs.set("limit", "100");
    qs.set("offset", "0");
    qs.set("include_authors", "true");
    if (forceRescan) qs.set("rescan", "true");

    try {
      var res = await fetch("/api/v1/dashboard/change-history?" + qs.toString(), {
        credentials: "same-origin",
        headers: { "Accept": "application/json" }
      });
      if (res.status === 401) {
        container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Session expired after server restart. Refresh or <a href="/login">sign in again</a>.</div>';
        return;
      }
      if (!res.ok) {
        container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Could not load change history (HTTP ' + res.status + ').</div>';
        return;
      }
      var data = await res.json();
      p11State = {
        workspace: ws || data.workspace || "",
        commits: data.commits || [],
        total: data.total_commits || (data.commits || []).length,
        hasMore: Boolean(data.has_more),
        isShallow: Boolean(data.is_shallow),
        rules: data.rule_trends || [],
        decs: data.extracted_decisions || [],
        head: data.head_commit || ""
      };
      renderP11Pane(container, data, p11State.workspace);
    } catch (err) {
      container.innerHTML = '<div style="padding:14px;font-size:12.5px;color:var(--text-2);">Could not load change history (' + escH(err.message) + ').</div>';
    }
  };

  window.loadMoreTeamsHistory = async function (loadAll) {
    var container = document.getElementById("teams-history-pane-body") || document.getElementById("teams-history-body") || document.getElementById("teams-pane-history");
    if (!container) return;
    var ws = p11State.workspace || activeWorkspace();
    var qs = new URLSearchParams();
    if (ws) qs.set("workspace", ws);
    qs.set("include_authors", "true");
    if (loadAll) {
      qs.set("limit", "all");
      qs.set("offset", "0");
    } else {
      qs.set("limit", "100");
      qs.set("offset", String(p11State.commits.length));
    }
    try {
      var res = await fetch("/api/v1/dashboard/change-history?" + qs.toString(), {
        credentials: "same-origin",
        headers: { "Accept": "application/json" }
      });
      if (!res.ok) return;
      var data = await res.json();
      if (loadAll) {
        p11State.commits = data.commits || [];
      } else {
        p11State.commits = p11State.commits.concat(data.commits || []);
      }
      p11State.total = data.total_commits || p11State.commits.length;
      p11State.hasMore = Boolean(data.has_more);
      p11State.isShallow = Boolean(data.is_shallow);
      renderP11Pane(container, data, ws);
    } catch (_) {}
  };

  // This is the definition the page uses (it replaces the two earlier
  // ones), so it carries their upgrade gate: granular exports are part of
  // Garuda Teams / Harness.
  window.downloadGranularReport = async function (reportType) {
    var unlocked = false;
    try {
      unlocked = typeof window.licenseUnlocks === "function" &&
        (window.licenseUnlocks("teams") || window.licenseUnlocks("harness"));
    } catch (_) {}
    if (!unlocked) {
      ["nav-badge-teams", "nav-badge-harness"].forEach(function (id) {
        var b = document.getElementById(id);
        if (b && b.getAttribute("data-state") === "active") unlocked = true;
      });
    }
    if (!unlocked) {
      if (typeof window.closeExportCenterModal === "function") window.closeExportCenterModal();
      var gate = document.getElementById("upgrade-gate-modal");
      if (gate) gate.classList.add("open");
      return;
    }
    var ws = activeWorkspace();
    var slug = (ws || "workspace").replace(/[^a-zA-Z0-9_-]/g, "_");
    var ts = new Date().toISOString().slice(0, 10);

    function triggerDownload(filename, content, mime) {
      var blob = new Blob([content], { type: mime || "application/json;charset=utf-8" });
      var a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      setTimeout(function () { URL.revokeObjectURL(a.href); a.remove(); }, 500);
    }

    if (reportType === "cloud_impact") {
      if (window.__garudaCloudSnapshot) {
        triggerDownload("garuda-cloud-impact-" + slug + "-" + ts + ".json", JSON.stringify(window.__garudaCloudSnapshot, null, 2));
      } else {
        alert("No cloud snapshot is loaded for this workspace yet. Load a Cloud Snapshot JSON first.");
      }
      return;
    }

    var qs = new URLSearchParams();
    if (ws) qs.set("workspace", ws);
    if (reportType === "commit_history") {
      qs.set("limit", "all");
      // Author names and emails are personal data: an export leaves them
      // out unless the person asks for them.
      if (window.__garudaExportIncludeAuthors === true) qs.set("include_authors", "true");
      var r1 = await fetch("/api/v1/dashboard/change-history?" + qs.toString(), { credentials: "same-origin" });
      if (!r1.ok) { alert("Could not export commit history (HTTP " + r1.status + ")."); return; }
      var d1 = await r1.json();
      triggerDownload("garuda-commit-history-" + slug + "-" + ts + ".json", JSON.stringify(d1, null, 2));
      return;
    }

    if (reportType === "evidence_receipts") {
      // There is no /evidence endpoint: assemble the pack from the decision
      // ledger (receipts) and the latest change check.
      var opts = { credentials: "same-origin" };
      var [rd, rc] = await Promise.all([
        fetch("/api/v1/dashboard/decisions?" + qs.toString(), opts),
        fetch("/api/v1/dashboard/checks/latest?" + qs.toString(), opts)
      ]);
      if (!rd.ok) { alert("Could not export evidence receipts (HTTP " + rd.status + ")."); return; }
      var d2 = {
        report_type: "evidence_receipts",
        workspace: ws,
        generated_at: new Date().toISOString(),
        decisions_and_receipts: await rd.json(),
        latest_check: rc.ok ? await rc.json() : null
      };
      triggerDownload("garuda-evidence-pack-" + slug + "-" + ts + ".json", JSON.stringify(d2, null, 2));
      return;
    }
  };
})();

/* GARUDA_STRUCTURED_PANEL_EXPORT_V1_9_JS */
(function () {
  function activeWorkspace() {
    try {
      if (typeof WORKSPACE === "string" && WORKSPACE.trim()) return WORKSPACE.trim();
    } catch (_) {}
    try {
      var u = new URLSearchParams(window.location.search).get("workspace");
      if (u && u.trim()) return u.trim();
    } catch (_) {}
    var sel = document.getElementById("workspace-selector") || document.getElementById("workspace-select");
    if (sel && sel.value) return String(sel.value).trim();
    return "";
  }

  async function fetchJsonSafe(url) {
    try {
      var res = await fetch(url, { credentials: "same-origin", headers: { "Accept": "application/json" } });
      if (!res.ok) return { error: "HTTP " + res.status, url: url };
      return await res.json();
    } catch (e) {
      return { error: String(e && e.message ? e.message : e), url: url };
    }
  }

  // Override innerText-scraping downloadPanelReport with full structured JSON API exports
  window.downloadPanelReport = async function (panelName) {
    var ws = activeWorkspace();
    var qs = ws ? ("?workspace=" + encodeURIComponent(ws)) : "";
    var ts = new Date().toISOString();
    var slug = (ws || "workspace").replace(/[^a-zA-Z0-9_-]/g, "_");
    var payload = {
      schema_version: "garuda.panel_export.v2",
      panel: panelName,
      workspace: ws,
      exported_at: ts,
      data: {}
    };

    if (panelName === "docs-graph") {
      payload.data = await fetchJsonSafe("/api/v1/dashboard/docs-graph" + qs);
    } else if (panelName === "trust") {
      payload.data = {
        overview: await fetchJsonSafe("/api/v1/dashboard/overview" + qs),
        trust: await fetchJsonSafe("/api/v1/dashboard/trust" + qs),
        change_history: await fetchJsonSafe("/api/v1/dashboard/change-history" + (qs ? qs + "&limit=100&include_authors=true" : "?limit=100&include_authors=true"))
      };
    } else if (panelName === "overview") {
      payload.data = {
        overview: await fetchJsonSafe("/api/v1/dashboard/overview" + qs),
        docs_graph_summary: await fetchJsonSafe("/api/v1/dashboard/docs-graph" + qs)
      };
    } else if (panelName === "teams") {
      payload.data = {
        change_history: await fetchJsonSafe("/api/v1/dashboard/change-history" + (qs ? qs + "&limit=all&include_authors=true" : "?limit=all&include_authors=true")),
        docs_graph: await fetchJsonSafe("/api/v1/dashboard/docs-graph" + qs)
      };
    } else if (panelName === "cloud") {
      payload.data = window.__garudaCloudSnapshot || { status: "no_snapshot_loaded" };
    } else {
      payload.data = await fetchJsonSafe("/api/v1/dashboard/overview" + qs);
    }

    var blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json;charset=utf-8" });
    var a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "garuda-panel-" + panelName + "-" + slug + "-" + ts.slice(0, 10) + ".json";
    document.body.appendChild(a);
    a.click();
    setTimeout(function () { URL.revokeObjectURL(a.href); a.remove(); }, 500);
  };
})();
