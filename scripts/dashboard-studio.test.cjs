// Run with node --test scripts/dashboard-studio.test.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const source = fs.readFileSync(require('node:path').join(__dirname, '../internal/api/static/dashboard.js'), 'utf8');
function section(start, end) {
    const a = source.indexOf(start), b = source.indexOf(end, a);
    assert.ok(a >= 0 && b > a);
    return source.slice(a, b);
}

function fixture() {
    const ids = {}, frames = new Map();
    let serial = 0;
    class Element {
        constructor() {
            this.children = [];
            this.style = {setProperty() {}};
            this.dataset = {};
            this.events = {};
            const names = new Set();
            this.classList = {contains: x => names.has(x), add: x => names.add(x), remove: x => names.delete(x)};
        }
        setAttribute(k, v) {
            this[k] = v;
            if (k === 'id') ids[v] = this;
            if (k === 'class') v.split(' ').forEach(this.classList.add);
        }
        removeAttribute(k) { delete this[k]; }
        appendChild(el) { this.children.push(el); el.parentNode = this; }
        removeChild(el) { this.children = this.children.filter(x => x !== el); }
        remove() { this.parentNode.removeChild(this); }
        addEventListener(k, f) { this.events[k] = f; }
        querySelectorAll(q) {
            return this.children.flatMap(el => [el, ...el.querySelectorAll('*')])
                .filter(el => q === '*' || el.classList.contains(q.slice(1)));
        }
    }
    for (const id of ['dg-pane-graph','docs-graph-svg','studio-summary','studio-conflict','dg-insp-body','studio-pause']) ids[id] = new Element();
    ids['dg-pane-graph'].classList.add('active');
    const ctx = {
        document: { documentElement: new Element(), getElementById: id => ids[id],
            createElementNS: () => new Element(), querySelector: q => ids[q.slice(1)], querySelectorAll: () => [] },
        addEventListener() {}, setTimeout(fn, ms) { if (ms === 10) fn(); },
        requestAnimationFrame(fn) { frames.set(++serial, fn); return serial; },
        cancelAnimationFrame(id) { frames.delete(id); },
        WORKSPACE: 'test', state: {currentView: 'docsgraph', docsGraphData: {
            documents: [{id:'d',title:'Checkout'}],
            components: [{id:'r',doc_id:'d',modality:'MUST',subject:'pay',object:'repo',
                status:'CONTRADICTED',reason:'wrong route',linked_code:[{id:'x',name:'pay'}]}],
            graph: { edges: [{ id:'r->x',type:'CONTRADICTS_RULE',status:'CONTRADICTED' }] }
        }},
        symbolIcon: () => 'f', setText(id, value) { if (ids[id]) ids[id].textContent = value; },
        propertyRow: (k,v) => k+v, escapeHTML: String, escapeJS: String, showToast() {}, updateThemeButton() {}
    };
    ctx.window = ctx;
    vm.runInNewContext([
        section('(function() {','var urlParams ='),
        section('function shortenLabel(', 'function shortenPath('),
        section('function synthesizeDocsGraphFromList(', 'function buildDefaultTalonHub('),
        section('var studioMotion =', 'function initTheme('),
        section('function renderDocsD3Graph(', 'function fitDocsGraph(')
    ].join('\n'), ctx);
    ctx.renderDocsD3Graph();
    return {ctx, ids, frames};
}

test('render real graph functions, preserve contradictions and navigate by keyboard', () => {
    const {ctx,ids} = fixture();
    assert.equal(ctx.studioMotion.paths.length, 2);
    assert.equal(ctx.studioMotion.paths[1].edge.type,'CONTRADICTS_RULE');
    assert.equal(ids['studio-conflict'].hidden,false);
    ctx.nextStudioConflict();
    assert.match(ids['dg-insp-body'].innerHTML,/wrong route/);
    const groups = ids['docs-graph-svg'].querySelectorAll('.graph-node-group');
    groups[2].events.keydown({key:'Enter',preventDefault(){},stopPropagation(){}});
    assert.equal(ctx.state.docsSelectedNode.id,'x');
    assert.equal(ctx.studioMotion.paths.length,1);
    ctx.renderDocsD3Graph([],[]);
    assert.equal(ctx.studioMotion.paths.length,0);
    assert.equal(ids['dg-insp-body'].textContent,'');
});

test('wave moves with fixed endpoints, cancels on hide, pause, reduced motion and Work', () => {
    const {ctx,frames} = fixture();
    assert.equal(frames.size,0);
    ctx.studioMode(true);
    const m = ctx.studioMotion;
    const edge = m.paths[0].edge;
    const a = ctx.studioCurve(edge,0), b = ctx.studioCurve(edge,1);
    assert.notEqual(a,b);
    assert.ok(a.startsWith('M'+edge.source.x+','+edge.source.y+'L'));
    assert.ok(b.endsWith('L'+edge.target.x+','+edge.target.y));
    assert.equal(frames.size,1);
    ctx.pauseStudioWaves();
    assert.equal(frames.size,0);
    ctx.pauseStudioWaves();
    ctx.document.hidden = true;
    ctx.syncStudioMotion();
    assert.equal(frames.size,0);
    ctx.document.hidden = false;
    m.reduced = {matches:true};
    ctx.syncStudioMotion();
    assert.equal(frames.size,0);
    m.reduced.matches = false;
    ctx.syncStudioMotion();
    assert.equal(frames.size,1);
    ctx.studioMode(false);
    assert.equal(frames.size,0);
});

test('large selection budgets only the animation and leaves all relationships available', () => {
    const {ctx,ids,frames} = fixture();
    const dg = ctx.state.docsGraphData;
    dg.components[0].linked_code = Array.from({length:100}, (_,i) => ({id:'c'+i,name:'fn'+i}));
    ctx.studioMode(true);
    ctx.renderDocsD3Graph();
    assert.equal(dg._renderedEdges.length,101);
    assert.equal(ctx.studioMotion.paths.length,24);
    assert.equal(ids['studio-traces'].children.length,24);
    assert.equal(frames.size,1);
    const [id,draw] = frames.entries().next().value;
    frames.delete(id);
    draw(100);
    assert.ok(ctx.studioMotion.paths.every(p => p.el.d.startsWith('M')));
    ctx.state.currentView = 'workspace';
    ctx.syncStudioMotion();
    assert.equal(frames.size,0);
    assert.ok(ctx.studioMotion.paths.every(p => !p.el.d));
});

test('motion mode does not overwrite chosen appearance', () => {
    const {ctx} = fixture();
    const root = ctx.document.documentElement;
    for (const appearance of ['light', 'dark']) {
        root.dataset.theme = appearance;
        ctx.chooseStudioMode(true);
        assert.equal(root.dataset.theme, appearance);
        assert.equal(root.dataset.studio, 'command');
        ctx.chooseStudioMode(false);
        assert.equal(root.dataset.theme, appearance);
        assert.equal(root.dataset.studio, 'work');
    }
});

test('Studio palette text, actions, statuses and wave lines have contrast in both appearances', () => {
    const css = fs.readFileSync(require('node:path').join(__dirname, '../internal/api/static/dashboard.css'), 'utf8');
    function tokens(selector) {
        const offset = css.indexOf(selector + ' {', css.indexOf('/* Studio: appearance'));
        assert.ok(offset >= 0);
        const block = css.slice(offset, css.indexOf('}', offset));
        return Object.fromEntries([...block.matchAll(/(--[\w-]+):\s*(#[a-f0-9]{6});/gi)].map(m => [m[1], m[2]]));
    }
    const light = tokens('html[data-studio]');
    const dark = {...light, ...tokens('html[data-theme="dark"][data-studio]')};
    const lum = hex => {
        assert.match(hex, /^#[a-f0-9]{6}$/i);
        const rgb = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
            .map(c => c <= .04045 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4);
        return rgb[0] * .2126 + rgb[1] * .7152 + rgb[2] * .0722;
    };
    function check(p, fg, bg, min = 4.5) {
        const a = lum(p[fg]), b = lum(p[bg]);
        const ratio = (Math.max(a,b) + .05) / (Math.min(a,b) + .05);
        assert.ok(ratio >= min, fg + ' / ' + bg + ': ' + ratio.toFixed(2));
    }
    for (const p of [light, dark]) {
        for (const fg of ['--text','--text-2','--muted']) {
            for (const bg of ['--bg','--bg-subtle','--surface','--surface-2','--surface-3']) check(p, fg, bg);
        }
        for (const [fg,bg] of [['--action-ink','--action-bg'], ['--brand-accent-ink','--brand-accent-soft'],
            ['--studio-accent','--brand-accent-soft'], ['--green','--green-bg'], ['--amber','--amber-bg'], ['--red','--red-bg']]) check(p,fg,bg);
        check(p,'--studio-line','--bg',3);
        check(p,'--studio-alert','--bg',4.5);
    }
    assert.match(css, /--text-1:\s*var\(--text\)/);
});
