// @ts-check
// Voilà: tela do monitor. Recebe o estado por /api/events (ou abre um retrato do historico,
// com ?hist=) e desenha a interface F aprovada. Cada painel e um componente que so redesenha
// quando o estado que ele le muda, e um erro em um painel nao impede os outros.
import {render, Component} from "preact";
import {useLayoutEffect, useRef} from "preact/hooks";
import {signal, computed, effect} from "@preact/signals";
import {html} from "./html.js";
import {highlight} from "./syntax.js";

// Formato do JSON de /api/state, conferido pelo verificador do TypeScript e, contra as
// structs do Go, pelo TestPageTypesMatchState. Lista vazia no Go chega como null.

/**
 * @typedef {object} State O que a tela recebe a cada segundo
 * @property {string} voila
 * @property {number} now
 * @property {Host | null} host
 * @property {Pipeline | null} pipeline
 * @property {HistoryEntry[]} history
 * @property {string[]} [failures] Fontes com falha de leitura, mostradas com o ultimo valor
 */
/**
 * @typedef {object} Host Medida da maquina; memoria em GB, carga dos nucleos em %
 * @property {string} name
 * @property {number} physicalCores
 * @property {number} threads
 * @property {number} memoryGB
 * @property {number} memoryUsedGB
 * @property {number[][] | null} nodes
 * @property {number} coresInUse
 */
/**
 * @typedef {object} Pipeline Estado do pipeline; instantes em milissegundos, elapsed em segundos
 * @property {"running" | "error" | "done" | "interrupted"} status
 * @property {number} started
 * @property {number} [ended]
 * @property {number} elapsed
 * @property {string} planId
 * @property {Plan} plan
 * @property {Record<string, string>} steps
 * @property {Record<string, Meta> | null} meta
 * @property {LogLine[] | null} log
 * @property {Record<string, Series> | null} telemetry
 * @property {Record<string, WorkerLine[]> | null} workerLog Saida dos workers do crew, por worker
 */
/**
 * @typedef {object} HistoryEntry Pipeline processado, aberto com ?hist=
 * @property {string} file
 * @property {string} run
 * @property {string} process
 * @property {string} pipeline
 * @property {"running" | "error" | "done" | "interrupted"} status
 * @property {number} started
 * @property {number} elapsed
 */
/**
 * @typedef {object} Plan Plano recebido pela API (protocolo v1)
 * @property {string} [PLAN_ID]
 * @property {number} PLAN_VERSION
 * @property {string} RUN
 * @property {string} PROCESS
 * @property {string} PIPELINE
 * @property {number} WORKERS
 * @property {Service[] | null} SERVICES
 * @property {Step[]} STEPS
 */
/**
 * @typedef {object} Service
 * @property {string} NAME
 * @property {string} VERSION
 * @property {string} KIND
 * @property {string} STATE
 */
/**
 * @typedef {object} WorkerLine Linha da saida de um worker; t em milissegundos e time na hora local do servidor
 * @property {number} t
 * @property {string} time
 * @property {string} stream
 * @property {string} message
 */
/**
 * @typedef {object} Step
 * @property {string} STEP
 * @property {string} OPERATION
 * @property {string} PHASE
 * @property {string} STAGE
 * @property {string[] | null} DEPENDS
 */
/**
 * @typedef {object} Meta Resultado de um passo que ja terminou
 * @property {number} seconds
 * @property {number} bytes
 * @property {string} format
 * @property {string} time
 * @property {string} [warnings]
 * @property {string} [error]
 */
/**
 * @typedef {object} Series Telemetria: t em segundos desde start, core em %, rss e peak em MB
 * @property {number} start
 * @property {number[]} t
 * @property {number[]} core
 * @property {number[]} rss
 * @property {number} peak
 * @property {number} peakAt
 * @property {number} mean
 */
/**
 * @typedef {object} LogLine Campos do pipeline.log que a tela usa; _t e _n sao do Voilà
 * @property {number} [_t]
 * @property {number} [_n]
 * @property {string} [LOG_TIME]
 * @property {string} [LOG_LEVEL]
 * @property {string} [PHASE]
 * @property {string} [STAGE]
 * @property {string} [OPERATION]
 * @property {string} [BLOCK]
 * @property {string} [SQL]
 * @property {number | string} [ROWS]
 * @property {string} [ERROR_MESSAGE]
 * @property {string} [msg]
 */
/**
 * @typedef {object} StepObject Retorno de um no, de /api/object
 * @property {string[]} columns
 * @property {string[][]} rows
 * @property {number} numRows
 */

// Estado interno da tela, montado a partir do JSON

/** @typedef {"done" | "pass" | "run" | "fail" | "next" | "wait" | "skip"} OpState */
/** @typedef {{start: number, end: number, rows: number, last?: LogLine, block?: string}} OpLog */
/** @typedef {{time: number, core: number, rss: number}} Sample */
/** @typedef {{t: Sample[], last: Sample, peak: number, peakAt: number, core: number}} OpTelemetry */
/**
 * @typedef {object} OpFields
 * @property {string[]} DEPENDS
 * @property {string} raw
 * @property {OpState} s
 * @property {OpLog | null} [i]
 * @property {Meta} [m]
 * @property {Series} [ts]
 * @property {Op[]} down
 * @property {Op[]} up
 * @property {Op[]} pending
 * @property {number} [worker]
 * @property {OpTelemetry} [tel]
 * @property {number} [secs]
 * @property {boolean} [timed]
 */
/** @typedef {Omit<Step, "DEPENDS"> & OpFields} Op */

/** @typedef {{kind: "detail", step: string} | {kind: "history"} | null} Drawer */
/** @typedef {{unit: Pipeline, ops: Op[], by: Record<string, Op>}} View */

const pad = (n) => String(n).padStart(2, "0");
const clock = (s) => { s = Math.max(0, Math.round(s)); const h = Math.floor(s / 3600); return `${h ? h + ":" : ""}${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`; };
const dur = (s) => s < 60 ? `${s.toFixed(1).replace(".", ",")} s` : clock(s);
/** Junta os textos preenchidos, sem separador sobrando. @param {string} sep @param {...(string | undefined)} parts */
const join = (sep, ...parts) => parts.filter(Boolean).join(sep);
/** Hora do navegador, so para o historico antigo, gravado sem a hora do servidor. @param {number} ms */
const hms = (ms) => new Date(ms).toLocaleTimeString("pt-BR");
const int = (n) => Number(n).toLocaleString("pt-BR");
const dec = (v) => Number(v).toLocaleString("pt-BR", {minimumFractionDigits: 1, maximumFractionDigits: 1});
const sql1 = (q) => highlight(String(q).replace(/\s+/g, " "), "sql");
const firstLine = (t) => String(t ?? "").split("\n")[0];
const raw = (text) => ({__html: text});

// Icones (tracos no estilo Lucide), embutidos
const P = {
  done: '<circle cx="12" cy="12" r="10"/><path d="m8 12 3 3 5-6"/>',
  pass: '<circle cx="12" cy="12" r="10"/><path d="m9 8 4 4-4 4M15 8v8"/>',
  run: '<path d="M21 12a9 9 0 1 1-6.2-8.6"/>',
  fail: '<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6M9 9l6 6"/>',
  next: '<path d="M5 22h14M5 2h14M17 22v-4.2a2 2 0 0 0-.6-1.4L12 12l-4.4 4.4a2 2 0 0 0-.6 1.4V22M7 2v4.2a2 2 0 0 0 .6 1.4L12 12l4.4-4.4a2 2 0 0 0 .6-1.4V2"/>',
  wait: '<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  skip: '<circle cx="12" cy="12" r="10"/><path d="m5 5 14 14"/>',
  block: '<path d="M4 6h16M4 12h10M4 18h13"/>',
  sql: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  lanes: '<path d="M4 6h16M4 12h16M4 18h16"/><circle cx="8" cy="6" r="1.5"/><circle cx="14" cy="12" r="1.5"/><circle cx="10" cy="18" r="1.5"/>',
  cpu: '<rect x="5" y="5" width="14" height="14" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>',
  alert: '<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4M12 17h.01"/>',
  flag: '<path d="M4 22V4M4 4h13l-2 4 2 4H4"/>',
  db: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  engine: '<path d="m12 2 9 5-9 5-9-5 9-5z"/><path d="m3 12 9 5 9-5M3 17l9 5 9-5"/>',
  kv: '<circle cx="7.5" cy="15.5" r="4.5"/><path d="m10.7 12.3 9.3-9.3M17 6l3 3M14.5 8.5l2.5 2.5"/>',
  chev: '<path d="m9 6 6 6-6 6"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>'
};
const CIRCLE = '<circle cx="12" cy="12" r="10"/>';

/** Icone pelo nome; strip tira o circulo de fora, usado na trilha. */
const Ic = ({n, cls = "", strip = false}) => {
  const body = P[n] || P.db;
  return html`<svg class=${"i " + cls} viewBox="0 0 24 24" dangerouslySetInnerHTML=${raw(strip ? body.replace(CIRCLE, "") : body)}></svg>`;
};
/** Icone do estado de uma operacao; em execucao, gira. */
const StateIcon = ({s}) => html`<${Ic} n=${s} cls=${s === "run" ? "spin" : ""}/>`;
const LABEL = {done: "CONCLUÍDA", pass: "PULADA", run: "EXECUTANDO", next: "PRÓXIMA", wait: "BLOQUEADA", fail: "FALHOU", skip: "NÃO EXECUTADA"};
/** Selo de estado com icone e texto. */
const Badge = ({s, text = ""}) => html`<span class=${"badge b-" + s}><${StateIcon} s=${s}/>${text || LABEL[s]}</span>`;
const STATUS = {running: ["run", "EM EXECUÇÃO"], error: ["fail", "PAROU COM ERRO"], done: ["done", "CONCLUÍDO"], interrupted: ["skip", "INTERROMPIDO"]};

// Variacoes: padrao escuro com trilha; ?var=claro, ?var=compacto, ?var=trilha (combinaveis: claro,trilha)
const query = new URLSearchParams(location.search);
const vars = query.has("var") ? /** @type {string} */ (query.get("var")).split(",").filter(Boolean) : ["trilha"];
if(!vars.includes("claro")) vars.push("escuro");
vars.forEach((v) => document.body.classList.add("v-" + v));
const histFile = query.get("hist");

// Estado da tela. A tela inteira deriva de state; o resto guarda o que a pessoa escolheu
const state = signal(/** @type {State | null} */ (null));
const offline = signal(false);
const tab = signal(query.get("aba") || "all");
const opened = signal(/** @type {number | null} */ (null));
const focused = signal(/** @type {string | null} */ (null));
const drawer = signal(/** @type {Drawer} */ (null));
const objects = signal(/** @type {Record<string, StepObject & {error?: string}>} */ ({}));
const asked = new Set();

/** Operacoes do pipeline ativo, montadas uma vez a cada estado novo. */
const view = computed(() => {
  const S = state.value;
  if(!S || !S.pipeline) return null;
  const ops = build(S.pipeline, S.now);
  return /** @type {View} */ ({unit: S.pipeline, ops, by: Object.fromEntries(ops.map((o) => [o.STEP, o]))});
});

/**
 * Minigrafico de linha com area.
 * @param {{vals: number[], w: number, h: number}} props
 */
function Spark({vals, w, h}){
  if(!vals.length) return null;
  const top = Math.max(...vals, 1), dx = w / Math.max(1, vals.length - 1);
  const pts = vals.map((v, k) => `${(k * dx).toFixed(1)},${(h - 1 - (h - 3) * v / top).toFixed(1)}`);
  return html`<svg class="sp" viewBox=${`0 0 ${w} ${h}`} preserveAspectRatio="none" height=${h}><path class="a" d=${`M0,${h} L${pts.join(" L")} L${w},${h}Z`}/><path class="l" d=${`M${pts.join(" L")}`}/></svg>`;
}

/**
 * Monta as operacoes: estado dos passos + log + telemetria + dependencias.
 * @param {Pipeline} p @param {number} now @returns {Op[]}
 */
function build(p, now){
  const plan = p.plan;
  const tEnd = p.status === "running" ? now : (p.ended || now);
  const info = /** @type {Record<string, OpLog>} */ ({});
  (p.log || []).forEach((r) => {
    if(!r._t || !r.OPERATION) return;
    const o = info[r.OPERATION] ??= {start: r._t, end: r._t, rows: 0};
    o.end = r._t; o.last = r;
    if(r.SQL) o.rows += Number(r.ROWS || 0);
    if(r.BLOCK) o.block = r.BLOCK;
  });
  const base = {completed: "done", skipped: "pass", canceled: "pass", dispatched: "run", errored: "fail"};
  const list = /** @type {Op[]} */ (/** @type {unknown} */ (plan.STEPS.map((s) => ({...s, DEPENDS: s.DEPENDS || [], raw: p.steps[s.STEP] || "waiting", s: base[p.steps[s.STEP]] || "wait",
    i: info[s.OPERATION], m: (p.meta || {})[s.STEP], ts: (p.telemetry || {})[s.STEP]}))));
  list.forEach((o) => { if(o.s === "pass") o.i = null; });
  // Pipeline parado: no ainda "dispatched" foi encerrado sem estado final e nao roda mais
  if(p.status !== "running") list.forEach((o) => { if(o.s === "run") o.s = "skip"; });
  const idx = Object.fromEntries(list.map((o) => [o.STEP, o]));
  list.forEach((o) => { o.down = list.filter((x) => x.DEPENDS.includes(o.STEP)); o.up = o.DEPENDS.map((d) => idx[d]).filter(Boolean); });
  list.forEach((o) => {
    if(o.s !== "wait") return;
    o.pending = o.up.filter((u) => !ended(u));
    if(p.status === "error" || p.status === "interrupted") o.s = "skip";
    else if(o.pending.length && o.pending.every((u) => u.s === "run")) o.s = "next";
  });
  list.filter((o) => o.s === "run").forEach((o, k) => { o.worker = k + 1; });
  list.forEach((o) => {
    const t = o.ts;
    if(t && t.t.length){
      const samples = t.t.map((x, k) => ({time: x, core: t.core[k], rss: t.rss[k]}));
      let peakAt = 0;
      samples.forEach((x, k) => { if(Math.abs(x.time - t.peakAt) < Math.abs(samples[peakAt].time - t.peakAt)) peakAt = k; });
      o.tel = {t: samples, last: samples[samples.length - 1], peak: t.peak, peakAt, core: t.mean};
    }
    // Tempo: em execucao conta do inicio ate agora; concluido usa o meta do targets
    const start = t ? t.start : o.i?.start;
    if(o.s === "run" && start) o.secs = Math.max(0, (tEnd - start) / 1000);
    else if(o.m && o.m.seconds) o.secs = o.m.seconds;
    else if(t && t.t.length) o.secs = t.t.at(-1);
    else if(o.i) o.secs = (o.i.end - o.i.start) / 1000;
    o.timed = Boolean(start || o.m);
  });
  return list;
}

/** @param {Op} o */
const ended = (o) => o.s === "done" || o.s === "pass";
/** @param {View} v @param {OpState} s */
const count = (v, s) => v.ops.filter((o) => o.s === s).length;
/** @param {View} v @param {Op} o */
const errorText = (v, o) => o.m?.error || v.unit.log?.findLast?.((r) => r.LOG_LEVEL === "ERROR" && r.OPERATION === o.OPERATION)?.ERROR_MESSAGE || "erro sem mensagem";
/** @param {View} v */
const firstCancel = (v) => v.ops.find((o) => o.raw === "canceled");
/** @param {View} v */
const cancelReason = (v) => { const f = firstCancel(v); return f ? v.unit.log?.findLast((r) => r.OPERATION === f.OPERATION && r.BLOCK)?.BLOCK || "" : ""; };

/** Abre o detalhe de uma operacao do pipeline ativo. @param {string | null | undefined} step */
function openDetail(step){
  if(step && view.value?.by[step]) drawer.value = {kind: "detail", step};
}

// Painel com limite de erro proprio: se falhar ao desenhar, so ele mostra o aviso
class Panel extends Component {
  /** @param {unknown} error */
  static getDerivedStateFromError(error){ return {error: String(error), at: state.peek()}; }
  componentDidCatch(error){ console.error(error); }
  render(){
    // O aviso fica ate o proximo estado; se o erro continuar, volta
    if(this.state.error && this.state.at === state.value){
      const msg = this.state.error;
      return this.props.fallback ? this.props.fallback(msg) : html`<div class="end fail" title=${msg}><${Ic} n="alert"/><h2>Erro ao desenhar este painel</h2><p>${msg}</p></div>`;
    }
    return this.props.children;
  }
}

// Cabecalho
function Header(){
  const S = state.value, v = view.value;
  const fallback = (msg) => html`<span id="state" title=${msg}><${Badge} s="fail" text="ERRO NA TELA"/></span>`;
  const button = html`<button class="hist-btn" id="hist-btn" type="button" onClick=${() => { drawer.value = {kind: "history"}; }}>Processados</button>`;
  const brand = html`<span class="brand">Voil<i>à</i></span>`;
  const conn = offline.value ? html`<span id="state" title="O Voilà não responde; a tela mostra a última leitura."><${Badge} s="fail" text="SEM CONEXÃO"/></span>` : null;
  if(!v) return html`${brand}<div class="who"><small id="process">${"Voilà " + (S?.voila || "")}</small><b id="pipeline">Aguardando pipeline</b></div>
    ${conn || html`<span id="state"></span>`}<div class="svcs" id="svcs"></div><div class="overall"><div class="segs" id="segs"></div><div class="tally" id="tally"></div></div><div class="clock num" id="clock"></div>${button}`;
  const plan = v.unit.plan, [st, text] = STATUS[v.unit.status] || STATUS.running;
  const tally = /** @type {OpState[]} */ (["done", "pass", "run", "fail", "next", "wait", "skip"]).filter((s) => count(v, s));
  return html`${brand}<div class="who"><small id="process">${plan.PROCESS}${histFile ? html`${plan.PROCESS ? " · " : ""}<span class="snap">retrato · <a href="./">voltar ao vivo</a></span>` : ""}</small><b id="pipeline">${plan.PIPELINE} <span>${plan.RUN}</span></b></div>
    <${Panel} fallback=${fallback}>${conn || html`<span id="state" title=${S?.failures ? `Falha de leitura, com o último valor mantido: ${S.failures.join(", ")}` : ""}><${Badge} s=${st} text=${text}/></span>`}<//>
    <div class="svcs" id="svcs">${(plan.SERVICES || []).map((sv) => html`<div class="svc" title=${`${sv.NAME} ${sv.VERSION}: ${sv.STATE}`}><${Ic} n=${sv.KIND}/><b>${sv.NAME}<span>${sv.VERSION}</span></b><em>${sv.STATE}</em></div>`)}</div>
    <div class="overall"><div class="segs" id="segs">${v.ops.map((o) => html`<i class=${o.s} title=${o.OPERATION}></i>`)}</div><div class="tally" id="tally">${tally.map((s) => html`<${Badge} s=${s} text=${`${count(v, s)} ${LABEL[s]}`}/>`)}</div></div>
    <div class="clock num" id="clock">${clock(v.unit.elapsed)}</div>${button}`;
}

// Nucleos fisicos por no NUMA, lidos pelo Voilà de /proc/stat e /proc/cpuinfo
function Cores(){
  const h = state.value?.host;
  if(!h || !h.nodes) return null;
  const bars = (l) => l.map((x) => html`<i title=${`${Math.round(x)}%`}><b class=${x > 90 ? "max" : x > 70 ? "hot" : ""} style=${`height:${Math.max(3, x)}%`}></b></i>`);
  return html`<div class="cores"><h3><${Ic} n="cpu"/>Núcleos físicos<span class="aside">${h.name} · ${h.physicalCores} núcleos · ${dec(h.coresInUse)} em uso</span></h3>
    ${h.nodes.map((l, k) => html`<div class="numa"><span>NUMA ${k}</span><div class="bars" style=${`grid-template-columns:repeat(${l.length}, 1fr)`}>${bars(l)}</div></div>`)}
    <div class="memline"><span>RAM</span><s><i style=${`width:${Math.max(1, 100 * h.memoryUsedGB / Math.max(1, h.memoryGB))}%`}></i></s><em>${dec(h.memoryUsedGB)} de ${int(Math.round(h.memoryGB))} GB</em></div></div>`;
}

// Agora: uma vaga por worker; vaga livre mostra a proxima operacao; no fim, o resumo
function Now(){
  const v = /** @type {View} */ (view.value), ops = v.ops, unit = v.unit;
  const running = ops.filter((o) => o.s === "run"), nexts = ops.filter((o) => o.s === "next");
  if(running.length){
    const workers = Math.max(unit.plan.WORKERS || 1, running.length);
    const slots = Array.from({length: workers}, (_, k) => {
      const o = running[k];
      if(!o){
        const nx = nexts[k - running.length];
        return html`<div class="slot free"><div class="slot-top"><span class="wk">W${k + 1}</span>livre</div>${nx ? html`<div class="nx"><${Ic} n="next"/><b>${nx.OPERATION}</b> entra quando ${nx.pending[0].OPERATION} concluir</div>` : ""}</div>`;
      }
      const last = o.i?.last;
      const doing = last?.SQL ? html`<${Ic} n="sql"/><code dangerouslySetInnerHTML=${raw(sql1(last.SQL))}></code>` : html`<${Ic} n="block"/><span>${o.i?.block || "iniciando"}</span>`;
      const tel = o.tel, recent = tel ? tel.t.slice(-40) : [];
      const meters = tel ? html`<div class="meters"><div class="meter cpu"><b class="num">${dec(tel.last.core / 100)}<small>núcleos</small></b><${Spark} vals=${recent.map((x) => x.core)} w=${80} h=${22}/></div>
        <div class="meter mem"><b class="num">${dec(tel.last.rss / 1024)}<small>GB</small></b><${Spark} vals=${recent.map((x) => x.rss)} w=${80} h=${22}/></div></div>` : "";
      return html`<div class="slot busy" data-step=${o.STEP}><div class="slot-top"><span class="wk">W${o.worker}</span><span class="slot-name">${o.OPERATION}</span><span class="slot-time">${clock(o.secs || 0)}</span></div>
        <div class="crumb">${join(" › ", o.PHASE, o.STAGE)}</div><div class="doing">${doing}</div>${meters}</div>`;
    });
    return html`<div class="lanes"><h3><${Ic} n="lanes"/>Executando agora ${running.length > 1 ? html`<span class="par">· ${running.length} em paralelo</span>` : ""}<span class="aside">${running.length} de ${workers} workers ocupados</span></h3>
      <div class="slots" style=${`grid-template-columns:repeat(${workers}, minmax(0, 1fr))`}>${slots}</div></div><${Cores}/>`;
  }
  if(unit.status === "running") return html`<div class="end"><${Ic} n="run" cls="spin"/><h2>Preparando o próximo passo</h2><p>Nenhuma operação em execução neste instante.</p></div><${Cores}/>`;
  const withTel = ops.filter((o) => o.tel), rows = ops.reduce((a, o) => a + (o.i?.rows || 0), 0);
  const peakMax = Math.max(0, ...withTel.map((o) => /** @type {OpTelemetry} */ (o.tel).peak));
  const facts = html`<div class="facts"><div class="fact"><b class="num">${count(v, "done") + count(v, "pass")}/${ops.length}</b><em>operações</em></div>
    <div class="fact"><b class="num">${int(rows)}</b><em>linhas no SQL</em></div>
    ${withTel.length ? html`<div class="fact cpu"><b class="num">${dec(withTel.reduce((a, o) => a + /** @type {OpTelemetry} */ (o.tel).core, 0) / withTel.length / 100)}</b><em>CPU média, núcleos</em></div>
    <div class="fact mem"><b class="num">${dec(peakMax / 1024)} GB</b><em>pico de memória</em></div>` : ""}</div>`;
  const f = ops.find((o) => o.s === "fail");
  if(f) return html`<div class="end fail"><${Ic} n="alert"/><h2>${f.OPERATION} falhou</h2><p>${firstLine(errorText(v, f))}</p>${facts}</div>`;
  if(unit.status === "interrupted") return html`<div class="end fail"><${Ic} n="alert"/><h2>Pipeline interrompido</h2><p>O processo parou sem concluir: ${count(v, "done")} operações concluídas de ${ops.length}.</p>${facts}</div>`;
  if(firstCancel(v)) return html`<div class="end pass"><${Ic} n="flag"/><h2>Pipeline concluído sem carga</h2><p>${cancelReason(v)}. ${count(v, "done")} operações executadas e ${count(v, "pass")} puladas em ${clock(unit.elapsed)}.</p>${facts}</div>`;
  return html`<div class="end done"><${Ic} n="flag"/><h2>Pipeline concluído</h2><p>${ops.length} operações em ${clock(unit.elapsed)}, sem erros.</p>${facts}</div>`;
}

/** @param {Op[]} l @returns {OpState} */
const phaseState = (l) => l.some((o) => o.s === "fail") ? "fail" : l.some((o) => o.s === "run") ? "run" : l.every((o) => o.s === "pass") ? "pass" : l.every(ended) ? "done" : l.every((o) => o.s === "skip") ? "skip" : "wait";
/** @param {View} v */
const phasesOf = (v) => [...new Set(v.ops.map((o) => o.PHASE))];

/**
 * Linha de uma operacao na fase; o foco do mouse marca a operacao, de quem ela depende e quem ela libera.
 * @param {{v: View, o: Op, peakMax: number}} props
 */
function Row({v, o, peakMax}){
  let sub = null;
  const last = o.i?.last;
  if(o.s === "run") sub = html`<div class="sub">${last?.SQL ? "SQL " : ""}<b>${last?.SQL ? String(last.SQL).replace(/\s+/g, " ") : o.i?.block || ""}</b></div>`;
  if(o.s === "next") sub = html`<div class="sub">entra quando <b>${o.pending[0].OPERATION}</b> concluir</div>`;
  if(o.s === "wait" && o.pending?.length) sub = html`<div class="sub">aguarda <b>${o.pending[0].OPERATION}</b>${o.pending.length > 1 ? ` e mais ${o.pending.length - 1}` : ""}</div>`;
  if(o.s === "fail") sub = html`<div class="sub">${firstLine(errorText(v, o))}</div>`;
  if(o.s === "pass"){
    const f = firstCancel(v);
    sub = o.raw === "canceled" ? (o === f ? html`<div class="sub">cancelou: <b>${cancelReason(v)}</b></div>` : html`<div class="sub">cancelada após <b>${f?.OPERATION}</b></div>`) : html`<div class="sub">pulada: resultado já estava em dia</div>`;
  }
  const mb = o.tel && o.s !== "run" ? html`<div class="mb"><s><i style=${`width:${Math.max(3, 100 * o.tel.peak / peakMax)}%`}></i></s>${dec(o.tel.peak / 1024)} GB</div>` : "";
  const tm = o.timed && ["done", "run", "fail"].includes(o.s) ? dur(o.secs || 0) : "";
  const f = focused.value ? v.by[focused.value] : null;
  const mark = !f ? "" : f === o ? " f" : f.up.includes(o) ? " u" : f.down.includes(o) ? " d" : "";
  return html`<div class=${"op" + mark} data-s=${o.s} data-step=${o.STEP}><${StateIcon} s=${o.s}/><span class="nm">${o.OPERATION}</span>
    <span class="tm num">${o.worker ? html`<span class="wk">W${o.worker}</span>` : ""}${tm}</span>${sub}${mb}</div>`;
}

// Trilha de fases: uma bolinha por fase, clique leva a fase
function Trail(){
  const v = /** @type {View} */ (view.value);
  const go = (ph) => {
    const flow = document.getElementById("flow");
    const c = [...document.querySelectorAll(".phase")].find((p) => p.querySelector(".ph-name")?.textContent === ph);
    if(flow && c) flow.scrollLeft = c.offsetLeft - 20;
  };
  return phasesOf(v).map((ph) => {
    const l = v.ops.filter((o) => o.PHASE === ph), st = phaseState(l);
    const mark = st === "run" ? html`<${Ic} n="run" cls="spin"/>` : ["done", "pass", "fail"].includes(st) ? html`<${Ic} n=${st} strip/>` : "";
    return html`<div class=${"tr " + st} data-ph=${ph} onClick=${() => go(ph)}><i class="dot">${mark}</i><b>${ph}</b><span>${l.filter(ended).length}/${l.length}</span></div>`;
  });
}

// Fases lado a lado, na ordem do plano, ligadas por setas
function Flow(){
  const v = /** @type {View} */ (view.value), ops = v.ops;
  const box = useRef(/** @type {HTMLElement | null} */ (null)), lastCurrent = useRef(/** @type {string | null} */ (null));
  const peakMax = Math.max(1, ...ops.filter((o) => o.tel).map((o) => /** @type {OpTelemetry} */ (o.tel).peak));
  // A fase atual vai para o centro so quando muda
  useLayoutEffect(() => {
    const flow = box.current;
    const current = flow?.querySelector('.phase[data-s="run"], .phase[data-s="fail"]');
    const name = current?.querySelector(".ph-name")?.textContent || null;
    if(flow && current && name !== lastCurrent.current){
      flow.style.scrollBehavior = "auto";
      flow.scrollLeft = current.offsetLeft - (flow.clientWidth - Math.min(current.offsetWidth, flow.clientWidth)) / 2;
      flow.style.scrollBehavior = "";
    }
    lastCurrent.current = name;
  });
  const hover = (e) => { const r = /** @type {Element} */ (e.target).closest(".op"); if(r) focused.value = r.dataset.step || null; };
  const grid = phasesOf(v).map((ph, k) => {
    const l = ops.filter((o) => o.PHASE === ph), st = phaseState(l), d = l.filter(ended).length;
    // Passo pulado traz no meta o tempo da rodada anterior e fica fora da soma
    const pd = l.reduce((a, o) => a + (o.timed && ["done", "run", "fail"].includes(o.s) ? o.secs || 0 : 0), 0);
    const arrow = {done: "arrow-done", pass: "arrow-pass", run: "arrow-run", fail: "arrow-fail"}[st] || "";
    const stages = [...new Set(l.map((o) => o.STAGE))];
    return html`<div class=${`phase ${k === 0 ? "first" : ""} ${arrow}`} data-s=${st}><div class="ph-head"><${StateIcon} s=${st}/><span class="ph-name">${ph}</span><span class="cnt num">${d}/${l.length}</span></div>
      <div class="ph-sub"><span>${stages.length} ${stages.length === 1 ? "estágio" : "estágios"}</span><span class="num">${pd ? dur(pd) : ""}</span></div>
      <div class="segs">${l.map((o) => html`<i class=${o.s}></i>`)}</div>
      ${stages.map((sg) => html`<div class="stg">${sg}</div>${l.filter((o) => o.STAGE === sg).map((o) => html`<${Row} v=${v} o=${o} peakMax=${peakMax}/>`)}`)}</div>`;
  });
  const isFocusing = Boolean(focused.value && v.by[focused.value]);
  return html`<section class=${"flow" + (isFocusing ? " focusing" : "")} id="flow" ref=${box} onMouseOver=${hover} onMouseLeave=${() => { focused.value = null; }}><div class="grid" id="grid">${grid}</div></section>`;
}

// Log: abas filtram; clique abre o item completo, com realce de sintaxe
/** @param {LogLine} r @returns {"err" | "sql" | "blk"} */
const kind = (r) => r.LOG_LEVEL === "ERROR" ? "err" : r.SQL ? "sql" : "blk";
/** @param {string} q */
const pretty = (q) => q.includes("\n") ? q : q.replace(/\s+(FROM|WHERE|AND|GROUP BY|ORDER BY|LEFT JOIN|JOIN|VALUES|SET|HAVING)\s/g, "\n$1 ");
const TABS = [["all", "Tudo"], ["blk", "Blocos"], ["sql", "SQL"], ["err", "Erros"]];
/** Linhas do log na aba atual, com o numero que identifica cada uma. @param {LogLine[]} log */
const visibleLines = (log) => log.map((r, k) => ({r, k: r._n ?? k})).filter(({r}) => tab.value === "all" || kind(r) === tab.value);

function Log(){
  const v = /** @type {View} */ (view.value), unit = v.unit, log = unit.log || [];
  const body = useRef(/** @type {HTMLElement | null} */ (null)), stick = useRef(true), plan = useRef(unit.planId);
  // Outro pipeline: o item aberto era de outro log
  if(plan.current !== unit.planId){ plan.current = unit.planId; queueMicrotask(() => { opened.value = null; }); }
  // A ultima linha entra na chave: o servidor manda so as ultimas e o total pode nao mudar
  const workers = unit.workerLog || {}, worker = tab.value.startsWith("w:") ? workers[tab.value.slice(2)] || [] : null;
  const key = `${unit.planId}|${log.length}|${log.at(-1)?._n}|${worker?.length}|${tab.value}|${opened.value}`;
  useLayoutEffect(() => {
    const el = body.current;
    if(!el) return;
    const target = opened.value != null ? el.querySelector(".item") : null;
    if(target) target.scrollIntoView({block: "end"}); else if(stick.current) el.scrollTop = el.scrollHeight;
  }, [key]);
  const n = {all: log.length, blk: 0, sql: 0, err: 0};
  log.forEach((r) => n[kind(r)]++);
  const f = focused.value ? v.by[focused.value] : null;
  const lines = visibleLines(log).map(({r, k}) => {
    const t = kind(r), isOpen = k === opened.value;
    const tx = t === "err" ? firstLine(r.ERROR_MESSAGE) : t === "sql" ? html`<code dangerouslySetInnerHTML=${raw(sql1(r.SQL))}></code>` : r.BLOCK ?? r.msg ?? "";
    const lv = t === "err" ? html`<${Badge} s="fail" text="ERRO"/>` : t === "sql" ? html`<span class="badge b-run"><${Ic} n="sql"/>SQL</span>` : r.LOG_LEVEL === "WARN" ? html`<span class="badge b-next"><${Ic} n="alert"/>AVISO</span>` : html`<span class="badge b-wait"><${Ic} n="block"/>BLOCO</span>`;
    const full = t === "err" ? html`<pre>${r.ERROR_MESSAGE}</pre>` : t === "sql" ? html`<pre dangerouslySetInnerHTML=${raw(highlight(pretty(String(r.SQL)), "sql"))}></pre>` : html`<pre dangerouslySetInnerHTML=${raw(highlight(JSON.stringify({...r, _t: undefined, _n: undefined}, null, 2), "json"))}></pre>`;
    const item = isOpen ? html`<div class="item"><div class="item-meta"><b>${r.OPERATION}</b> ${join(" · ", join(" › ", r.PHASE, r.STAGE), r.LOG_TIME)}${r.ROWS != null ? html` · <b>${int(r.ROWS)}</b> linhas` : ""}</div>${full}</div>` : "";
    const hl = f && r.OPERATION === f.OPERATION ? " hl" : "";
    return html`<div class=${`ln ${t} ${isOpen ? "open" : ""}${hl}`} data-k=${k} data-op=${r.OPERATION} onClick=${() => { opened.value = opened.value === k ? null : k; }}><i class="bar"></i><span class="tt">${String(r.LOG_TIME ?? "").slice(11, 23)}</span>${lv}
      <span class="op-n">${r.OPERATION}</span><span class="tx">${tx}</span><span class="rw">${r.ROWS != null ? `${int(r.ROWS)} linhas` : ""}</span><${Ic} n="chev" cls="ch"/></div>${item}`;
  });
  // Aba de um worker do crew: a saida dele, em texto livre
  const shown = worker ? worker.map((w, k) => html`<div class="ln wk" data-k=${k}><i class="bar"></i><span class="tt">${w.time ?? hms(w.t)}</span><span class="tx">${w.message}</span></div>`) : lines;
  const tabs = [...TABS.map(([k, t]) => [k, t, n[k]]), ...Object.keys(workers).sort().map((w) => [`w:${w}`, w, workers[w].length])];
  const onScroll = (e) => { const el = e.currentTarget; stick.current = el.scrollTop + el.clientHeight >= el.scrollHeight - 4; };
  return html`<div class="log-head"><span class="t">Log</span><div class="tabs" id="tabs">${tabs.map(([k, t, count]) =>
      html`<button data-k=${k} class=${`${k === tab.value ? "on" : ""} ${k === "err" && n.err ? "err" : ""}`} onClick=${() => { tab.value = String(k); }}>${t} ${count}</button>`)}</div></div>
    <div class=${"log-body" + (opened.value != null ? " has-open" : "")} id="log-body" ref=${body} onScroll=${onScroll}>${shown}</div>`;
}

// Processados: lista de retratos do historico
function HistoryList(){
  const items = state.value?.history || [];
  if(!items.length) return html`<p class="dep">Nenhum pipeline processado ainda.</p>`;
  const st = {done: "done", error: "fail", interrupted: "alert"};
  return html`<div class="hist">${items.map((h) => html`<a href=${"?hist=" + encodeURIComponent(h.file)} data-s=${h.status}><${Ic} n=${st[h.status] || "done"}/>
    <b>${join(" · ", h.process, h.pipeline)}</b><span>${h.run}</span><span>${clock(h.elapsed)}</span></a>`)}</div>`;
}

// Sem pipeline: espera, com os processados para consulta
const Waiting = () => html`<div class="end"><${Ic} n="clock"/><h2>Aguardando pipeline</h2><p>Nenhum plano recebido. O Voilà troca para o pipeline assim que o agente enviar o plano pela API.</p></div>
  <div class="lanes"><h3><${Ic} n="flag"/>Processados</h3><${HistoryList}/></div>`;

function Main(){
  const v = view.value;
  if(!state.value) return null;
  const off = !v;
  return html`<section class="now" id="now" hidden=${off}>${v && html`<${Panel}><${Now}/><//>`}</section>
    <section class="trail" id="trail" hidden=${off}>${v && html`<${Panel}><${Trail}/><//>`}</section>
    ${v ? html`<${Panel} fallback=${(msg) => html`<section class="flow" id="flow"><div class="end fail" title=${msg}><${Ic} n="alert"/><h2>Erro ao desenhar este painel</h2><p>${msg}</p></div></section>`}><${Flow}/><//>` : html`<section class="flow" id="flow" hidden><div class="grid" id="grid"></div></section>`}
    <section class="log" id="log" hidden=${off}>${v && html`<${Panel}><${Log}/><//>`}</section>
    <section class="waiting" id="waiting" hidden=${!off}>${off && html`<${Waiting}/>`}</section>`;
}

// Detalhe ao clicar: CPU e RAM no tempo, pico de RAM, tempo, dependencias e retorno
/** @param {{o: Op & {tel: OpTelemetry}}} props */
function Chart({o}){
  const W = 556, H = 160, L = 34, B = 18, t = o.tel.t, n = Math.max(1, t.length - 1);
  const cTop = Math.max(...t.map((x) => x.core), 100), mTop = Math.max(...t.map((x) => x.rss), 1) * 1.1;
  const X = (k) => L + (W - L - 8) * k / n, Y = (val, top) => 8 + (H - B - 8) * (1 - val / top);
  const line = (f, top) => t.map((x, k) => `${X(k).toFixed(1)},${Y(x[f], top).toFixed(1)}`).join(" L");
  const area = (f, top) => `M${X(0)},${H - B} L${line(f, top)} L${X(t.length - 1)},${H - B}Z`;
  const px = X(o.tel.peakAt), py = Y(t[o.tel.peakAt].rss, mTop);
  return html`<svg viewBox=${`0 0 ${W} ${H}`}>${[0, 0.5, 1].map((p) => html`<line class="grid-l" x1=${L} x2=${W - 8} y1=${Y(p * cTop, cTop)} y2=${Y(p * cTop, cTop)}/>`)}
    <path class="cpu-a" d=${area("core", cTop)}/><path class="cpu-l" d=${`M${line("core", cTop)}`}/>
    <path class="mem-a" d=${area("rss", mTop)}/><path class="mem-l" d=${`M${line("rss", mTop)}`}/>
    <circle class="pk" cx=${px} cy=${py} r="4"/><text class="pk-t" x=${Math.min(px + 7, W - 90)} y=${Math.max(py - 7, 12)}>pico ${dec(o.tel.peak / 1024)} GB</text>
    <text class="ax" x="0" y=${Y(cTop, cTop) + 4}>${dec(cTop / 100)}</text><text class="ax" x="0" y=${H - B + 4}>0</text>
    <text class="ax" x=${L} y=${H - 3}>0 s</text><text class="ax" x=${W - 40} y=${H - 3}>${Math.round(o.tel.last.time)} s</text></svg>`;
}

/** Retorno em parquet do no, buscado uma vez por versao do resultado. @param {{o: Op}} props */
function Return({o}){
  if(o.s !== "done" || !o.m || !o.m.format) return null;
  const head = html`<h4>Retorno do nó (${o.m.format} em objects/${o.STEP}, ${int(o.m.bytes)} bytes)</h4>`;
  if(o.m.format !== "parquet" || histFile) return html`<div>${head}<div class="ret"><p>${histFile ? "O retrato guarda só o estado; o retorno fica no store." : "Só o formato parquet é exibido."}</p></div></div>`;
  const key = o.STEP + "|" + o.m.time, cached = objects.value[key];
  if(!cached && !asked.has(key)){
    asked.add(key);
    const put = (value) => { objects.value = {...objects.value, [key]: value}; };
    fetch("api/object?step=" + encodeURIComponent(o.STEP)).then((r) => r.ok ? r.json() : r.text().then((t) => ({error: t})))
      .then(put, (e) => put({columns: [], rows: [], numRows: 0, error: String(e)}));
  }
  if(!cached) return html`<div>${head}<div class="ret"><p>lendo…</p></div></div>`;
  if(cached.error) return html`<div>${head}<div class="ret"><p>${cached.error}</p></div></div>`;
  return html`<div>${head}<div class="ret"><div class="scroll"><table><tbody><tr>${cached.columns.map((c) => html`<th>${c}</th>`)}</tr>
    ${cached.rows.map((r) => html`<tr>${r.map((x) => html`<td>${x}</td>`)}</tr>`)}</tbody></table></div><p>${int(cached.rows.length)} de ${int(cached.numRows)} linhas</p></div></div>`;
}

/** @param {{v: View, o: Op}} props */
function Detail({v, o}){
  /** @param {Op} x */
  const dep = (x) => html`<div class="dep" data-s=${x.s}><${StateIcon} s=${x.s}/><span>${x.OPERATION}</span></div>`;
  const rows = o.i?.rows || 0, tel = o.tel;
  const kpis = tel ? html`<div class="kpis"><div class="kpi"><b class="num">${dur(o.secs || 0)}</b><em>tempo</em></div><div class="kpi mem"><b class="num">${dec(tel.peak / 1024)} GB</b><em>pico de RAM</em></div>
      <div class="kpi cpu"><b class="num">${dec(tel.core / 100)}</b><em>CPU média, núcleos</em></div><div class="kpi"><b class="num">${int(rows)}</b><em>linhas no SQL</em></div></div>
      <div class="chart"><h4>Consumo ao longo da operação<span class="lg" style="color:var(--cpu)"><i style="background:var(--cpu)"></i>CPU, núcleos</span><span class="lg" style="color:var(--mem)"><i style="background:var(--mem)"></i>RAM</span></h4><${Chart} o=${/** @type {Op & {tel: OpTelemetry}} */ (o)}/></div>`
    : html`<div class="kpi"><em>${o.timed ? `Tempo ${dur(o.secs || 0)}; sem telemetria gravada.` : "Sem telemetria: a operação não rodou."}</em></div>`;
  return html`<div class="dr-head"><span class="crumb">${join(" · ", join(" › ", o.PHASE, o.STAGE), `alvo ${o.STEP}`)}</span><b><${StateIcon} s=${o.s}/>${o.OPERATION} <${Badge} s=${o.s}/></b></div><div class="dr-body">
    ${kpis}${o.s === "fail" ? html`<div><h4>Erro</h4><div class="ret"><p>${errorText(v, o)}</p></div></div>` : ""}
    <div class="deps"><div><h4>Depende de</h4>${o.up.length ? o.up.map(dep) : html`<div class="dep">nenhuma</div>`}</div><div><h4>Libera</h4>${o.down.length ? o.down.map(dep) : html`<div class="dep">nenhuma</div>`}</div></div><${Return} o=${o}/></div>`;
}

function DrawerBody(){
  const d = drawer.value;
  if(!d) return null;
  if(d.kind === "history") return html`<div class="dr-head"><span class="crumb">Histórico</span><b><${Ic} n="clock"/>Pipelines processados</b></div><div class="dr-body"><${HistoryList}/></div>`;
  const v = view.value, o = v?.by[d.step];
  if(!v || !o){ queueMicrotask(() => { drawer.value = null; }); return null; }
  return html`<${Detail} v=${v} o=${o}/>`;
}

// Gaveta e fundo escurecido acompanham o que esta aberto
const scrim = /** @type {HTMLElement} */ (document.getElementById("scrim"));
const aside = /** @type {HTMLElement} */ (document.getElementById("drawer"));
effect(() => { const open = drawer.value != null; scrim.classList.toggle("open", open); aside.classList.toggle("open", open); });
scrim.addEventListener("click", () => { drawer.value = null; });
// Clique numa operacao, na fase ou numa vaga, abre o detalhe
document.addEventListener("click", (e) => { const r = /** @type {Element} */ (e.target).closest(".op, .slot.busy"); if(r) openDetail(r.dataset.step); });

render(html`<${Header}/>`, /** @type {HTMLElement} */ (document.querySelector("header")));
render(html`<${Main}/>`, /** @type {HTMLElement} */ (document.getElementById("main")));
render(html`<${Panel}><${DrawerBody}/><//>`, aside);

// Atalhos de URL para capturas: ?foco=Operacao, ?detalhe=Operacao, ?abrir=1|Operacao
const stopShortcuts = effect(() => {
  const v = view.value;
  if(!v) return;
  queueMicrotask(() => stopShortcuts());
  /** @param {string | null} name */
  const find = (name) => v.ops.find((x) => x.OPERATION === name || x.STEP === name);
  const want = query.get("abrir");
  if(want){
    const hit = visibleLines(v.unit.log || []).filter(({r}) => want === "1" || r.OPERATION === want).at(-1);
    if(hit) opened.value = hit.k;
  }
  if(query.get("foco")) focused.value = find(query.get("foco"))?.STEP || null;
  if(query.get("detalhe")) openDetail(find(query.get("detalhe"))?.STEP);
});

// Estado ao vivo por SSE; o EventSource reconecta sozinho. Sem estado novo por 3 s, o
// cabecalho avisa que a tela parou de atualizar
function live(){
  let last = Date.now();
  const source = new EventSource("api/events");
  source.onmessage = (e) => { last = Date.now(); offline.value = false; state.value = JSON.parse(e.data); };
  setInterval(() => { offline.value = Date.now() - last > 3000; }, 1000);
}
async function loadSnapshot(){
  const r = await fetch("api/history?file=" + encodeURIComponent(histFile || ""));
  if(!r.ok){ document.body.textContent = "Retrato não encontrado."; return; }
  const p = await r.json();
  const h = await fetch("api/state").then((x) => x.json()).catch(() => null);
  state.value = {voila: "", now: p.ended || Date.now(), host: null, pipeline: p, history: h ? h.history : []};
}
histFile ? loadSnapshot() : live();
