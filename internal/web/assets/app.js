// @ts-check
// Voilà: tela do monitor. Le /api/state a cada segundo (ou um retrato do historico,
// com ?hist=) e redesenha a interface F aprovada.
(() => {
  "use strict";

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
   * @property {string} planPath
   * @property {string} logFile
   * @property {Plan} plan
   * @property {Record<string, string>} steps
   * @property {Record<string, Meta> | null} meta
   * @property {LogLine[] | null} log
   * @property {Record<string, Series> | null} telemetry
   */
  /**
   * @typedef {object} HistoryEntry Pipeline processado, aberto com ?hist=
   * @property {string} file
   * @property {string} run
   * @property {string} process
   * @property {string} pipeline
   * @property {string} detail
   * @property {"running" | "error" | "done" | "interrupted"} status
   * @property {number} started
   * @property {number} elapsed
   */
  /**
   * @typedef {object} Plan Plano gravado pelo pipeline
   * @property {number} PLAN_VERSION
   * @property {string} [RUN]
   * @property {string} PROCESS
   * @property {string} PIPELINE
   * @property {string} DETAIL
   * @property {string} STORE
   * @property {number} WORKERS
   * @property {Service[] | null} SERVICES
   * @property {Sources} SOURCES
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
   * @typedef {object} Sources
   * @property {string} ADAPTER
   * @property {string} LOGGER
   * @property {string} TELEMETRY
   * @property {string} EVENTS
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

  const $ = /** @type {(id: string) => HTMLElement} */ ((id) => document.getElementById(id));
  const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
  const pad = (n) => String(n).padStart(2, "0");
  const clock = (s) => { s = Math.max(0, Math.round(s)); const h = Math.floor(s / 3600); return `${h ? h + ":" : ""}${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`; };
  const dur = (s) => s < 60 ? `${s.toFixed(1).replace(".", ",")} s` : clock(s);
  const int = (n) => Number(n).toLocaleString("pt-BR");
  const dec = (v) => Number(v).toLocaleString("pt-BR", {minimumFractionDigits: 1, maximumFractionDigits: 1});
  const sql1 = (q) => hljs.highlight(String(q).replace(/\s+/g, " "), {language: "sql"}).value;
  const firstLine = (t) => String(t ?? "").split("\n")[0];

  // Redesenho a cada segundo troca so o que mudou: os elementos continuam os mesmos e as
  // animacoes e transicoes nao recomecam, o que fazia a tela piscar
  const sync = (to, from) => {
    const old = [...to.childNodes], next = [...from.childNodes];
    next.forEach((n, k) => {
      const o = old[k];
      if(!o) return to.appendChild(n);
      if(o.nodeType !== n.nodeType || o.nodeName !== n.nodeName) return to.replaceChild(n, o);
      if(n.nodeType !== 1){ if(o.data !== n.data) o.data = n.data; return; }
      [...o.attributes].forEach((a) => { if(!n.hasAttribute(a.name)) o.removeAttribute(a.name); });
      [...n.attributes].forEach((a) => { if(o.getAttribute(a.name) !== a.value) o.setAttribute(a.name, a.value); });
      sync(o, n);
    });
    old.slice(next.length).forEach((o) => o.remove());
  };
  Object.defineProperty(Element.prototype, "html", {set(v){ const t = document.createElement("template"); t.innerHTML = v; sync(this, t.content); }});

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
  const ic = (n, cls = "") => `<svg class="i ${cls}" viewBox="0 0 24 24">${P[n] || P.db}</svg>`;
  const icon = (s) => ic(s === "run" ? "run" : s, s === "run" ? "spin" : "");
  const LABEL = {done: "CONCLUÍDA", pass: "PULADA", run: "EXECUTANDO", next: "PRÓXIMA", wait: "BLOQUEADA", fail: "FALHOU", skip: "NÃO EXECUTADA"};
  const badge = (s, text) => `<span class="badge b-${s}">${icon(s)}${text || LABEL[s]}</span>`;
  const STATUS = {running: ["run", "EM EXECUÇÃO"], error: ["fail", "PAROU COM ERRO"], done: ["done", "CONCLUÍDO"], interrupted: ["skip", "INTERROMPIDO"]};

  // Variacoes: padrao escuro com trilha; ?var=claro, ?var=compacto, ?var=trilha (combinaveis: claro,trilha)
  const query = new URLSearchParams(location.search);
  const vars = query.has("var") ? /** @type {string} */ (query.get("var")).split(",").filter(Boolean) : ["trilha"];
  if(!vars.includes("claro")) vars.push("escuro");
  vars.forEach((v) => document.body.classList.add("v-" + v));
  const histFile = query.get("hist");

  // Estado da tela que sobrevive aos redesenhos
  // S e unit sao preenchidos antes do primeiro redesenho
  let S = /** @type {State} */ (/** @type {unknown} */ (null)), ops = /** @type {Op[]} */ ([]), by = /** @type {Record<string, Op>} */ ({}),
    unit = /** @type {Pipeline} */ (/** @type {unknown} */ (null)), tab = query.get("aba") || "all", opened = /** @type {number | null} */ (null);
  let focused = /** @type {any} */ (null), detail = /** @type {any} */ (null), lastCurrent = /** @type {string | null} */ (null),
    logKey = "", logPlan = /** @type {string | null} */ (null);
  const objCache = /** @type {Record<string, StepObject & {loading?: boolean, error?: string}>} */ ({});

  function spark(vals, w, h){
    if(!vals.length) return "";
    const top = Math.max(...vals, 1), dx = w / Math.max(1, vals.length - 1);
    const pts = vals.map((v, k) => `${(k * dx).toFixed(1)},${(h - 1 - (h - 3) * v / top).toFixed(1)}`);
    return `<svg class="sp" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" height="${h}"><path class="a" d="M0,${h} L${pts.join(" L")} L${w},${h}Z"/><path class="l" d="M${pts.join(" L")}"/></svg>`;
  }

  // Monta as operacoes: estado do targets (ou events.jsonl) + log + telemetria + dependencias
  /** @param {Pipeline} p @param {number} now @returns {Op[]} */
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
    const ended = (o) => o.s === "done" || o.s === "pass";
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

  /** @param {OpState} s */
  const count = (s) => ops.filter((o) => o.s === s).length;
  /** @param {Op} o */
  const ended = (o) => o.s === "done" || o.s === "pass";
  /** @param {Op} o */
  const errorText = (o) => o.m?.error || unit.log?.findLast?.((r) => r.LOG_LEVEL === "ERROR" && r.OPERATION === o.OPERATION)?.ERROR_MESSAGE || "erro sem mensagem";
  const firstCancel = () => ops.find((o) => o.raw === "canceled");
  const cancelReason = () => { const f = firstCancel(); return f ? unit.log?.findLast((r) => r.OPERATION === f.OPERATION && r.BLOCK)?.BLOCK || "" : ""; };

  // Cabecalho
  function drawHeader(){
    const plan = unit.plan, [st, text] = STATUS[unit.status] || STATUS.running;
    $("process").html = esc(plan.PROCESS) + (histFile ? ` · <span class="snap">retrato · <a href="./">voltar ao vivo</a></span>` : "");
    $("pipeline").html = `${esc(plan.PIPELINE)} <span>${esc(plan.DETAIL)}</span>`;
    $("state").html = badge(st, text); $("state").title = S.failures ? `Falha de leitura, com o último valor mantido: ${S.failures.join(", ")}` : "";
    $("segs").html = ops.map((o) => `<i class="${o.s}" title="${esc(o.OPERATION)}"></i>`).join("");
    $("tally").html = /** @type {OpState[]} */ (["done", "pass", "run", "fail", "next", "wait", "skip"]).filter((s) => count(s)).map((s) => badge(s, `${count(s)} ${LABEL[s]}`)).join("");
    $("clock").textContent = clock(unit.elapsed);
    $("svcs").html = (plan.SERVICES || []).map((v) => `<div class="svc" title="${esc(v.NAME)} ${esc(v.VERSION)}: ${esc(v.STATE)}">${ic(v.KIND)}<b>${esc(v.NAME)}<span>${esc(v.VERSION)}</span></b><em>${esc(v.STATE)}</em></div>`).join("");
  }

  // Nucleos fisicos por no NUMA, lidos pelo Voilà de /proc/stat e /proc/cpuinfo
  function coresPanel(){
    const h = S.host;
    if(!h || !h.nodes) return "";
    const bars = (l) => l.map((v) => `<i title="${Math.round(v)}%"><b class="${v > 90 ? "max" : v > 70 ? "hot" : ""}" style="height:${Math.max(3, v)}%"></b></i>`).join("");
    return `<div class="cores"><h3>${ic("cpu")}Núcleos físicos<span class="aside">${esc(h.name)} · ${h.physicalCores} núcleos · ${dec(h.coresInUse)} em uso</span></h3>` +
      h.nodes.map((l, k) => `<div class="numa"><span>NUMA ${k}</span><div class="bars" style="grid-template-columns:repeat(${l.length}, 1fr)">${bars(l)}</div></div>`).join("") +
      `<div class="memline"><span>RAM</span><s><i style="width:${Math.max(1, 100 * h.memoryUsedGB / Math.max(1, h.memoryGB))}%"></i></s><em>${dec(h.memoryUsedGB)} de ${int(Math.round(h.memoryGB))} GB</em></div></div>`;
  }

  // Agora: uma vaga por worker; vaga livre mostra a proxima operacao; no fim, o resumo
  function drawNow(){
    const running = ops.filter((o) => o.s === "run"), nexts = ops.filter((o) => o.s === "next");
    if(running.length){
      const workers = Math.max(unit.plan.WORKERS || 1, running.length);
      const slots = Array.from({length: workers}, (_, k) => {
        const o = running[k];
        if(!o){
          const nx = nexts[k - running.length];
          return `<div class="slot free"><div class="slot-top"><span class="wk">W${k + 1}</span>livre</div>` +
            (nx ? `<div class="nx">${ic("next")}<b>${esc(nx.OPERATION)}</b> entra quando ${esc(nx.pending[0].OPERATION)} concluir</div>` : "") + `</div>`;
        }
        const last = o.i?.last;
        const doing = last?.SQL ? `${ic("sql")}<code>${sql1(last.SQL)}</code>` : `${ic("block")}<span>${esc(o.i?.block || "iniciando")}</span>`;
        const meters = o.tel ? `<div class="meters"><div class="meter cpu"><b class="num">${dec(o.tel.last.core / 100)}<small>núcleos</small></b>${spark(o.tel.t.slice(-40).map((x) => x.core), 80, 22)}</div>` +
          `<div class="meter mem"><b class="num">${dec(o.tel.last.rss / 1024)}<small>GB</small></b>${spark(o.tel.t.slice(-40).map((x) => x.rss), 80, 22)}</div></div>` : "";
        return `<div class="slot busy" data-step="${esc(o.STEP)}"><div class="slot-top"><span class="wk">W${o.worker}</span><span class="slot-name">${esc(o.OPERATION)}</span><span class="slot-time">${clock(o.secs || 0)}</span></div>` +
          `<div class="crumb">${esc(o.PHASE)} › ${esc(o.STAGE)}</div><div class="doing">${doing}</div>${meters}</div>`;
      }).join("");
      const par = running.length > 1 ? `<span class="par">· ${running.length} em paralelo</span>` : "";
      $("now").html = `<div class="lanes"><h3>${ic("lanes")}Executando agora ${par}<span class="aside">${running.length} de ${workers} workers ocupados</span></h3>` +
        `<div class="slots" style="grid-template-columns:repeat(${workers}, minmax(0, 1fr))">${slots}</div></div>` + coresPanel();
      return;
    }
    if(unit.status === "running"){
      $("now").html = `<div class="end"><svg class="i spin" viewBox="0 0 24 24">${P.run}</svg><h2>Preparando o próximo passo</h2><p>Nenhuma operação em execução neste instante.</p></div>` + coresPanel();
      return;
    }
    const withTel = ops.filter((o) => o.tel), rows = ops.reduce((a, o) => a + (o.i?.rows || 0), 0);
    const peakMax = Math.max(0, ...withTel.map((o) => /** @type {OpTelemetry} */ (o.tel).peak));
    const facts = `<div class="facts"><div class="fact"><b class="num">${count("done") + count("pass")}/${ops.length}</b><em>operações</em></div>` +
      `<div class="fact"><b class="num">${int(rows)}</b><em>linhas no SQL</em></div>` +
      (withTel.length ? `<div class="fact cpu"><b class="num">${dec(withTel.reduce((a, o) => a + /** @type {OpTelemetry} */ (o.tel).core, 0) / withTel.length / 100)}</b><em>CPU média, núcleos</em></div>` +
      `<div class="fact mem"><b class="num">${dec(peakMax / 1024)} GB</b><em>pico de memória</em></div>` : "") + `</div>`;
    const f = ops.find((o) => o.s === "fail");
    $("now").html = f
      ? `<div class="end fail">${ic("alert")}<h2>${esc(f.OPERATION)} falhou</h2><p>${esc(firstLine(errorText(f)))}</p>${facts}</div>`
      : unit.status === "interrupted" ? `<div class="end fail">${ic("alert")}<h2>Pipeline interrompido</h2><p>O processo parou sem concluir: ${count("done")} operações concluídas de ${ops.length}.</p>${facts}</div>`
      : firstCancel() ? `<div class="end pass">${ic("flag")}<h2>Pipeline concluído sem carga</h2><p>${esc(cancelReason())}. ${count("done")} operações executadas e ${count("pass")} puladas em ${clock(unit.elapsed)}.</p>${facts}</div>`
      : `<div class="end done">${ic("flag")}<h2>Pipeline concluído</h2><p>${ops.length} operações em ${clock(unit.elapsed)}, sem erros.</p>${facts}</div>`;
  }

  // Fases lado a lado, na ordem do plano, ligadas por setas
  /** @param {Op[]} l @returns {OpState} */
  const phaseState = (l) => l.some((o) => o.s === "fail") ? "fail" : l.some((o) => o.s === "run") ? "run" : l.every((o) => o.s === "pass") ? "pass" : l.every(ended) ? "done" : l.every((o) => o.s === "skip") ? "skip" : "wait";
  /** @param {Op} o @param {number} peakMax */
  function row(o, peakMax){
    let sub = "";
    const last = o.i?.last;
    if(o.s === "run") sub = `<div class="sub">${last?.SQL ? "SQL " : ""}<b>${esc(last?.SQL ? String(last.SQL).replace(/\s+/g, " ") : o.i?.block || "")}</b></div>`;
    if(o.s === "next") sub = `<div class="sub">entra quando <b>${esc(o.pending[0].OPERATION)}</b> concluir</div>`;
    if(o.s === "wait" && o.pending?.length) sub = `<div class="sub">aguarda <b>${esc(o.pending[0].OPERATION)}</b>${o.pending.length > 1 ? ` e mais ${o.pending.length - 1}` : ""}</div>`;
    if(o.s === "fail") sub = `<div class="sub">${esc(firstLine(errorText(o)))}</div>`;
    if(o.s === "pass"){
      const f = firstCancel();
      sub = o.raw === "canceled" ? (o === f ? `<div class="sub">cancelou: <b>${esc(cancelReason())}</b></div>` : `<div class="sub">cancelada após <b>${esc(f?.OPERATION)}</b></div>`) : `<div class="sub">pulada: resultado já estava em dia</div>`;
    }
    const mb = o.tel && o.s !== "run" ? `<div class="mb"><s><i style="width:${Math.max(3, 100 * o.tel.peak / peakMax)}%"></i></s>${dec(o.tel.peak / 1024)} GB</div>` : "";
    const tm = o.timed && ["done", "run", "fail"].includes(o.s) ? dur(o.secs || 0) : "";
    return `<div class="op" data-s="${o.s}" data-step="${esc(o.STEP)}">${icon(o.s)}<span class="nm">${esc(o.OPERATION)}</span>` +
      `<span class="tm num">${o.worker ? `<span class="wk">W${o.worker}</span>` : ""}${tm}</span>${sub}${mb}</div>`;
  }
  function drawFlow(){
    const phases = [...new Set(ops.map((o) => o.PHASE))];
    const peakMax = Math.max(1, ...ops.filter((o) => o.tel).map((o) => /** @type {OpTelemetry} */ (o.tel).peak));
    $("grid").html = phases.map((ph, k) => {
      const l = ops.filter((o) => o.PHASE === ph), st = phaseState(l), d = l.filter(ended).length;
      // Passo pulado traz no meta o tempo da rodada anterior e fica fora da soma
      const pd = l.reduce((a, o) => a + (o.timed && ["done", "run", "fail"].includes(o.s) ? o.secs || 0 : 0), 0);
      const arrow = {done: "arrow-done", pass: "arrow-pass", run: "arrow-run", fail: "arrow-fail"}[st] || "";
      const stages = [...new Set(l.map((o) => o.STAGE))];
      return `<div class="phase ${k === 0 ? "first" : ""} ${arrow}" data-s="${st}"><div class="ph-head">${icon(st)}<span class="ph-name">${esc(ph)}</span><span class="cnt num">${d}/${l.length}</span></div>` +
        `<div class="ph-sub"><span>${stages.length} ${stages.length === 1 ? "estágio" : "estágios"}</span><span class="num">${pd ? dur(pd) : ""}</span></div>` +
        `<div class="segs">${l.map((o) => `<i class="${o.s}"></i>`).join("")}</div>` +
        stages.map((sg) => `<div class="stg">${esc(sg)}</div>${l.filter((o) => o.STAGE === sg).map((o) => row(o, peakMax)).join("")}`).join("") + `</div>`;
    }).join("");
    // Trilha de fases: uma bolinha por fase, clique leva a fase
    $("trail").html = phases.map((ph) => {
      const l = ops.filter((o) => o.PHASE === ph), st = phaseState(l);
      const strip = (n) => ic(n).replace('<circle cx="12" cy="12" r="10"/>', "");
      const mark = st === "run" ? ic("run", "spin") : ["done", "pass", "fail"].includes(st) ? strip(st) : "";
      return `<div class="tr ${st}" data-ph="${esc(ph)}"><i class="dot">${mark}</i><b>${esc(ph)}</b><span>${l.filter(ended).length}/${l.length}</span></div>`;
    }).join("");
    // A fase atual vai para o centro so quando muda
    const current = document.querySelector('.phase[data-s="run"], .phase[data-s="fail"]');
    const name = current?.querySelector(".ph-name")?.textContent || null;
    if(current && name !== lastCurrent){
      const flow = $("flow");
      flow.style.scrollBehavior = "auto";
      flow.scrollLeft = current.offsetLeft - (flow.clientWidth - Math.min(current.offsetWidth, flow.clientWidth)) / 2;
      flow.style.scrollBehavior = "";
    }
    lastCurrent = name;
    focus(focused);
  }

  // Foco ao passar o mouse: de quem depende (azul) e quem libera (roxo)
  /** @param {any} step Passo do plano, ou vazio */
  function focus(step){
    focused = step;
    const box = $("flow");
    box.classList.toggle("focusing", Boolean(step && by[step]));
    box.querySelectorAll(".op").forEach((n) => n.classList.remove("f", "u", "d"));
    document.querySelectorAll(".ln").forEach((n) => n.classList.remove("hl"));
    const o = by[step];
    if(!o) return;
    const el = (s) => box.querySelector(`.op[data-step="${CSS.escape(s)}"]`);
    el(step)?.classList.add("f");
    o.up.forEach((u) => el(u.STEP)?.classList.add("u"));
    o.down.forEach((d) => el(d.STEP)?.classList.add("d"));
    document.querySelectorAll(".ln").forEach((n) => { if(n.dataset.op === o.OPERATION) n.classList.add("hl"); });
  }

  // Detalhe ao clicar: CPU e RAM no tempo, pico de RAM, tempo, dependencias e retorno
  /** @param {Op & {tel: OpTelemetry}} o */
  function chart(o){
    const W = 556, H = 160, L = 34, B = 18, t = o.tel.t, n = Math.max(1, t.length - 1);
    const cTop = Math.max(...t.map((x) => x.core), 100), mTop = Math.max(...t.map((x) => x.rss), 1) * 1.1;
    const X = (k) => L + (W - L - 8) * k / n, Y = (v, top) => 8 + (H - B - 8) * (1 - v / top);
    const line = (f, top) => t.map((x, k) => `${X(k).toFixed(1)},${Y(x[f], top).toFixed(1)}`).join(" L");
    const area = (f, top) => `M${X(0)},${H - B} L${line(f, top)} L${X(t.length - 1)},${H - B}Z`;
    const ticks = [0, 0.5, 1].map((p) => `<line class="grid-l" x1="${L}" x2="${W - 8}" y1="${Y(p * cTop, cTop)}" y2="${Y(p * cTop, cTop)}"/>`).join("");
    const px = X(o.tel.peakAt), py = Y(t[o.tel.peakAt].rss, mTop);
    return `<svg viewBox="0 0 ${W} ${H}">${ticks}` +
      `<path class="cpu-a" d="${area("core", cTop)}"/><path class="cpu-l" d="M${line("core", cTop)}"/>` +
      `<path class="mem-a" d="${area("rss", mTop)}"/><path class="mem-l" d="M${line("rss", mTop)}"/>` +
      `<circle class="pk" cx="${px}" cy="${py}" r="4"/><text class="pk-t" x="${Math.min(px + 7, W - 90)}" y="${Math.max(py - 7, 12)}">pico ${dec(o.tel.peak / 1024)} GB</text>` +
      `<text class="ax" x="0" y="${Y(cTop, cTop) + 4}">${dec(cTop / 100)}</text><text class="ax" x="0" y="${H - B + 4}">0</text>` +
      `<text class="ax" x="${L}" y="${H - 3}">0 s</text><text class="ax" x="${W - 40}" y="${H - 3}">${Math.round(o.tel.last.time)} s</text></svg>`;
  }
  /** @param {Op} o */
  function returnBlock(o){
    if(o.s !== "done" || !o.m || !o.m.format) return "";
    const head = `<h4>Retorno do nó (${esc(o.m.format)} em objects/${esc(o.STEP)}, ${int(o.m.bytes)} bytes)</h4>`;
    if(o.m.format !== "parquet" || histFile) return `<div>${head}<div class="ret"><p>${histFile ? "O retrato guarda só o estado; o retorno fica no store." : "Só o formato parquet é exibido."}</p></div></div>`;
    const key = o.STEP + "|" + o.m.time, cached = objCache[key];
    if(!cached){
      objCache[key] = {columns: [], rows: [], numRows: 0, loading: true};
      fetch("api/object?step=" + encodeURIComponent(o.STEP)).then((r) => r.ok ? r.json() : r.text().then((t) => ({error: t})))
        .then((v) => { objCache[key] = v; if(detail === o.STEP) drawDetail(); })
        .catch((e) => { objCache[key] = {columns: [], rows: [], numRows: 0, error: String(e)}; });
    }
    if(!cached || cached.loading) return `<div>${head}<div class="ret"><p>lendo…</p></div></div>`;
    if(cached.error) return `<div>${head}<div class="ret"><p>${esc(cached.error)}</p></div></div>`;
    const table = `<table><tr>${cached.columns.map((c) => `<th>${esc(c)}</th>`).join("")}</tr>` +
      cached.rows.map((r) => `<tr>${r.map((v) => `<td>${esc(v)}</td>`).join("")}</tr>`).join("") + `</table>`;
    return `<div>${head}<div class="ret"><div class="scroll">${table}</div><p>${int(cached.rows.length)} de ${int(cached.numRows)} linhas</p></div></div>`;
  }
  function drawDetail(){
    const o = by[detail];
    if(!o){ closeDetail(); return; }
    /** @param {Op} x */
    const dep = (x) => `<div class="dep" data-s="${x.s}">${icon(x.s)}<span>${esc(x.OPERATION)}</span></div>`;
    const rows = o.i?.rows || 0;
    $("drawer").html = `<div class="dr-head"><span class="crumb">${esc(o.PHASE)} › ${esc(o.STAGE)} · alvo ${esc(o.STEP)}</span><b>${icon(o.s)}${esc(o.OPERATION)} ${badge(o.s)}</b></div><div class="dr-body">` +
      (o.tel ? `<div class="kpis"><div class="kpi"><b class="num">${dur(o.secs || 0)}</b><em>tempo</em></div><div class="kpi mem"><b class="num">${dec(o.tel.peak / 1024)} GB</b><em>pico de RAM</em></div>` +
        `<div class="kpi cpu"><b class="num">${dec(o.tel.core / 100)}</b><em>CPU média, núcleos</em></div><div class="kpi"><b class="num">${int(rows)}</b><em>linhas no SQL</em></div></div>` +
        `<div class="chart"><h4>Consumo ao longo da operação<span class="lg" style="color:var(--cpu)"><i style="background:var(--cpu)"></i>CPU, núcleos</span><span class="lg" style="color:var(--mem)"><i style="background:var(--mem)"></i>RAM</span></h4>${chart(/** @type {Op & {tel: OpTelemetry}} */ (o))}</div>`
        : `<div class="kpi"><em>${o.timed ? `Tempo ${dur(o.secs || 0)}; sem telemetria gravada.` : "Sem telemetria: a operação não rodou."}</em></div>`) +
      (o.s === "fail" ? `<div><h4>Erro</h4><div class="ret"><p>${esc(errorText(o))}</p></div></div>` : "") +
      `<div class="deps"><div><h4>Depende de</h4>${o.up.map(dep).join("") || `<div class="dep">nenhuma</div>`}</div><div><h4>Libera</h4>${o.down.map(dep).join("") || `<div class="dep">nenhuma</div>`}</div></div>${returnBlock(o)}</div>`;
  }
  /** @param {any} step Passo do plano, ou vazio */
  function openDetail(step){
    if(!by[step]) return;
    detail = step;
    drawDetail();
    $("drawer").classList.add("open"); $("scrim").classList.add("open");
  }
  function closeDetail(){ detail = null; $("drawer").classList.remove("open"); $("scrim").classList.remove("open"); }

  // Log: abas filtram; clique abre o item completo, com realce de sintaxe
  /** @param {LogLine} r @returns {"err" | "sql" | "blk"} */
  const kind = (r) => r.LOG_LEVEL === "ERROR" ? "err" : r.SQL ? "sql" : "blk";
  /** @param {string} q */
  const pretty = (q) => q.includes("\n") ? q : q.replace(/\s+(FROM|WHERE|AND|GROUP BY|ORDER BY|LEFT JOIN|JOIN|VALUES|SET|HAVING)\s/g, "\n$1 ");
  const TABS = [["all", "Tudo"], ["blk", "Blocos"], ["sql", "SQL"], ["err", "Erros"]];
  function drawLog(){
    const log = unit.log || [];
    // Outro pipeline: o item aberto era de outro log
    if(unit.planPath !== logPlan){ logPlan = unit.planPath; opened = null; }
    // A ultima linha entra na chave: o servidor manda so as ultimas e o total pode nao mudar
    const key = `${unit.planPath}|${log.length}|${log.at(-1)?._n}|${tab}|${opened}`;
    if(key === logKey) return;
    logKey = key;
    const n = {all: log.length, blk: 0, sql: 0, err: 0};
    log.forEach((r) => n[kind(r)]++);
    $("log-file").textContent = unit.logFile || "";
    $("tabs").html = TABS.map(([k, t]) => `<button data-k="${k}" class="${k === tab ? "on" : ""} ${k === "err" && n.err ? "err" : ""}">${t} ${n[k]}</button>`).join("");
    const body = $("log-body"), stick = body.scrollTop + body.clientHeight >= body.scrollHeight - 4;
    const lines = log.map((r, k) => ({r, k: r._n ?? k})).filter(({r}) => tab === "all" || kind(r) === tab);
    body.classList.toggle("has-open", opened != null);
    body.html = lines.map(({r, k}) => {
      const t = kind(r);
      const tx = t === "err" ? esc(firstLine(r.ERROR_MESSAGE)) : t === "sql" ? `<code>${sql1(r.SQL)}</code>` : esc(r.BLOCK ?? r.msg ?? "");
      const lv = t === "err" ? badge("fail", "ERRO") : t === "sql" ? `<span class="badge b-run">${ic("sql")}SQL</span>` : r.LOG_LEVEL === "WARN" ? `<span class="badge b-next">${ic("alert")}AVISO</span>` : `<span class="badge b-wait">${ic("block")}BLOCO</span>`;
      const full = t === "err" ? `<pre>${esc(r.ERROR_MESSAGE)}</pre>` : t === "sql" ? `<pre>${hljs.highlight(pretty(String(r.SQL)), {language: "sql"}).value}</pre>` : `<pre>${hljs.highlight(JSON.stringify({...r, _t: undefined, _n: undefined}, null, 2), {language: "json"}).value}</pre>`;
      const item = k === opened ? `<div class="item"><div class="item-meta"><b>${esc(r.OPERATION)}</b> ${esc(r.PHASE)} › ${esc(r.STAGE)} · ${esc(r.LOG_TIME)}${r.ROWS != null ? ` · <b>${int(r.ROWS)}</b> linhas` : ""}</div>${full}</div>` : "";
      return `<div class="ln ${t} ${k === opened ? "open" : ""}" data-k="${k}" data-op="${esc(r.OPERATION)}"><i class="bar"></i><span class="tt">${esc(String(r.LOG_TIME ?? "").slice(11, 23))}</span>${lv}` +
        `<span class="op-n">${esc(r.OPERATION)}</span><span class="tx">${tx}</span><span class="rw">${r.ROWS != null ? `${int(r.ROWS)} linhas` : ""}</span>${ic("chev", "ch")}</div>${item}`;
    }).join("");
    const target = opened != null ? body.querySelector(".item") : null;
    if(target) target.scrollIntoView({block: "end"}); else if(stick) body.scrollTop = body.scrollHeight;
  }

  // Processados: lista de retratos do historico
  function historyList(){
    const items = S?.history || [];
    if(!items.length) return `<p class="dep">Nenhum pipeline processado ainda.</p>`;
    const st = {done: "done", error: "fail", interrupted: "alert"};
    return `<div class="hist">${items.map((h) => `<a href="?hist=${encodeURIComponent(h.file)}" data-s="${esc(h.status)}">${ic(st[h.status] || "done")}` +
      `<b>${esc(h.process)} · ${esc(h.pipeline)} <span>${esc(h.detail)}</span></b><span>${esc(h.run)}</span><span>${clock(h.elapsed)}</span></a>`).join("")}</div>`;
  }
  function openHistory(){
    detail = null;
    $("drawer").html = `<div class="dr-head"><span class="crumb">Histórico</span><b>${ic("clock")}Pipelines processados</b></div><div class="dr-body">${historyList()}</div>`;
    $("drawer").classList.add("open"); $("scrim").classList.add("open");
  }

  // Sem pipeline: espera, com os processados para consulta
  function drawWaiting(){
    ["now", "trail", "flow", "log"].forEach((id) => { $(id).hidden = true; });
    $("waiting").hidden = false;
    $("process").textContent = "Voilà " + (S.voila || "");
    $("pipeline").textContent = "Aguardando pipeline";
    ["state", "svcs", "segs", "tally", "clock"].forEach((id) => { $(id).html = ""; });
    $("waiting").html = `<div class="end">${ic("clock")}<h2>Aguardando pipeline</h2><p>Nenhum plano encontrado na raiz dos stores. O Voilà troca para o pipeline assim que o primeiro nó gravar o plano.</p></div>` +
      `<div class="lanes"><h3>${ic("flag")}Processados</h3>${historyList()}</div>`;
  }

  function render(){
    if(!S.pipeline){ drawWaiting(); return; }
    ["now", "trail", "flow", "log"].forEach((id) => { $(id).hidden = false; });
    $("waiting").hidden = true;
    unit = S.pipeline;
    ops = build(unit, S.now);
    by = Object.fromEntries(ops.map((o) => [o.STEP, o]));
    drawHeader(); drawNow(); drawFlow(); drawLog();
    if(detail) drawDetail();
  }

  // Eventos: ligados uma vez nos conteineres fixos
  $("trail").addEventListener("click", (e) => {
    const t = /** @type {Element} */ (e.target).closest(".tr");
    if(!t) return;
    const c = [...document.querySelectorAll(".phase")].find((p) => p.querySelector(".ph-name")?.textContent === t.dataset.ph);
    if(c) $("flow").scrollLeft = c.offsetLeft - 20;
  });
  $("flow").addEventListener("mouseover", (e) => { const r = /** @type {Element} */ (e.target).closest(".op"); if(r) focus(r.dataset.step); });
  $("flow").addEventListener("mouseleave", () => focus(null));
  document.addEventListener("click", (e) => { const r = /** @type {Element} */ (e.target).closest(".op, .slot.busy"); if(r) openDetail(r.dataset.step); });
  $("scrim").addEventListener("click", closeDetail);
  $("hist-btn").addEventListener("click", openHistory);
  $("tabs").addEventListener("click", (e) => { const b = /** @type {Element} */ (e.target).closest("button"); if(b){ tab = b.dataset.k || "all"; drawLog(); } });
  $("log-body").addEventListener("click", (e) => { const l = /** @type {Element} */ (e.target).closest(".ln"); if(l){ const k = Number(l.dataset.k); opened = opened === k ? null : k; drawLog(); } });

  // Atalhos de URL para capturas: ?foco=Operacao, ?detalhe=Operacao, ?abrir=1|Operacao
  let shortcuts = true;
  function applyShortcuts(){
    if(!shortcuts || !S.pipeline) return;
    shortcuts = false;
    /** @param {string | null} name */
    const find = (name) => ops.find((x) => x.OPERATION === name || x.STEP === name);
    if(query.get("abrir")){
      const hit = (unit.log || []).map((r, k) => ({r, k: r._n ?? k})).filter(({r}) => (tab === "all" || kind(r) === tab) && (query.get("abrir") === "1" || r.OPERATION === query.get("abrir"))).at(-1);
      if(hit){ opened = hit.k; drawLog(); }
    }
    if(query.get("foco")) focus(find(query.get("foco"))?.STEP);
    if(query.get("detalhe")) openDetail(find(query.get("detalhe"))?.STEP);
  }

  // Servidor fora do ar: tenta de novo a cada segundo e, depois de 3 falhas, avisa no
  // cabecalho que a tela parou de atualizar
  let failures = 0;
  async function poll(){
    let ok = false;
    try {
      const r = await fetch("api/state", {cache: "no-store"});
      if(r.ok){ S = await r.json(); ok = true; }
    } catch(e) { ok = false; }
    // Falha ao desenhar nao e falta de conexao: aparece como erro da tela, com o motivo
    if(ok){
      try { render(); applyShortcuts(); }
      catch(e){ console.error(e); $("state").html = badge("fail", "ERRO NA TELA"); $("state").title = String(e); }
    }
    failures = ok ? 0 : failures + 1;
    if(failures >= 3){
      $("state").html = badge("fail", "SEM CONEXÃO");
      $("state").title = "O Voilà não responde; a tela mostra a última leitura.";
    }
    setTimeout(poll, 1000);
  }
  async function loadSnapshot(){
    const r = await fetch("api/history?file=" + encodeURIComponent(histFile || ""));
    if(!r.ok){ document.body.textContent = "Retrato não encontrado."; return; }
    const p = await r.json();
    S = {voila: "", now: p.ended || Date.now(), host: null, pipeline: p, history: []};
    const h = await fetch("api/state").then((x) => x.json()).catch(() => null);
    if(h) S.history = h.history;
    render(); applyShortcuts();
  }
  histFile ? loadSnapshot() : poll();
})();
