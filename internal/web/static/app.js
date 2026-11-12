"use strict";

// ---------- DOM helpers (text always goes through text nodes) ----------

const $ = (sel) => document.querySelector(sel);
const SVGNS = "http://www.w3.org/2000/svg";

function append(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  return append(el, children);
}

function svg(tag, attrs, ...children) {
  const el = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v !== null && v !== undefined) el.setAttribute(k, v);
  }
  return append(el, children);
}

async function api(path, opts) {
  const res = await fetch(path, opts);
  if (!res.ok) {
    let msg = res.statusText;
    try { msg = (await res.json()).error || msg; } catch { /* non-JSON error body */ }
    throw new Error(msg);
  }
  if (res.status === 202 || res.status === 204) return null;
  return res.json();
}

// ---------- formatting ----------

const STD_LABEL = { atsc1: "ATSC 1.0", atsc3: "ATSC 3.0" };
const HEALTH = {
  good: { icon: "●", label: "Good", color: "var(--good)" },
  degraded: { icon: "▲", label: "Degraded", color: "var(--warn)" },
  failed: { icon: "✕", label: "Failed", color: "var(--crit)" },
};

const fmt = {
  mhz: (hz) => `${Math.round(hz / 1e6)} MHz`,
  hex: (n) => (n === null || n === undefined ? "—" : "0x" + n.toString(16).padStart(4, "0")),
  num: (v, digits = 1) => (v === null || v === undefined ? "—" : v.toFixed(digits)),
  rate: (bps) => (bps ? `${(bps / 1e6).toFixed(1)} Mb/s` : "—"),
  time: (ms, withDate) => {
    const d = new Date(ms);
    const t = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    return withDate ? `${d.toLocaleDateString([], { month: "short", day: "numeric" })} ${t}` : t;
  },
  ago: (iso) => {
    if (!iso) return "never";
    const s = Math.round((Date.now() - new Date(iso).getTime()) / 1000);
    if (s < 60) return `${s}s ago`;
    if (s < 3600) return `${Math.round(s / 60)}m ago`;
    if (s < 86400) return `${Math.round(s / 3600)}h ago`;
    return `${Math.round(s / 86400)}d ago`;
  },
};

function healthBadge(health) {
  const hl = HEALTH[health];
  return h("span", { class: `health ${health}` }, h("span", { class: "icon", "aria-hidden": "true" }, hl.icon), hl.label);
}

function stdBadge(std) {
  return h("span", { class: `std ${std || ""}` }, std ? STD_LABEL[std] : "No lock");
}

function plpLockBadge(locked) {
  if (locked === null || locked === undefined) return h("span", { class: "muted" }, "not selected");
  return healthBadge(locked ? "good" : "failed");
}

// ---------- tooltip ----------

const tip = $("#tooltip");

function showTip(x, y, ...children) {
  tip.replaceChildren();
  append(tip, children);
  tip.hidden = false;
  const r = tip.getBoundingClientRect();
  let left = x + 14;
  if (left + r.width > window.innerWidth - 8) left = x - r.width - 14;
  let top = y + 14;
  if (top + r.height > window.innerHeight - 8) top = y - r.height - 14;
  tip.style.left = `${Math.max(8, left)}px`;
  tip.style.top = `${Math.max(8, top)}px`;
}

function hideTip() { tip.hidden = true; }

// ---------- charts ----------

function niceTicks(min, max, count = 4) {
  if (min === max) { min -= 1; max += 1; }
  const raw = (max - min) / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw);
  const lo = Math.floor(min / step) * step;
  const hi = Math.ceil(max / step) * step;
  const ticks = [];
  for (let v = lo; v <= hi + step / 2; v += step) ticks.push(+v.toFixed(6));
  return { lo, hi, ticks };
}

// lineChart draws one series over time with a crosshair tooltip. Points with
// v === null (no lock) break the line. When showHealth is set, a strip under
// the plot shows each sample's decode health.
function lineChart(container, opts) {
  const { points, color, unit, name, height = 200, xDomain, showHealth = false, digits = 1 } = opts;
  container.replaceChildren();
  const box = h("div", { class: "chart" });
  container.append(box);
  const width = Math.max(280, container.clientWidth || 600);
  const m = { l: 44, r: 12, t: 10, b: showHealth ? 38 : 24 };
  const pw = width - m.l - m.r;
  const ph = height - m.t - m.b;

  const vals = points.map((p) => p.v).filter((v) => v !== null);
  if (points.length === 0) {
    box.append(h("div", { class: "empty" }, "No samples in this range yet."));
    return;
  }
  const [x0, x1] = xDomain || [points[0].t, points[points.length - 1].t];
  const span = Math.max(1, x1 - x0);
  const y = niceTicks(vals.length ? Math.min(...vals) : 0, vals.length ? Math.max(...vals) : 1);
  const X = (t) => m.l + ((t - x0) / span) * pw;
  const Y = (v) => m.t + ph - ((v - y.lo) / (y.hi - y.lo)) * ph;

  const root = svg("svg", { viewBox: `0 0 ${width} ${height}`, height, role: "img", "aria-label": `${name} over time` });
  for (const t of y.ticks) {
    root.append(svg("line", { class: "gridline", x1: m.l, x2: m.l + pw, y1: Y(t), y2: Y(t) }));
    root.append(svg("text", { x: m.l - 6, y: Y(t) + 4, "text-anchor": "end" }, `${t}`));
  }
  root.append(svg("line", { class: "axis", x1: m.l, x2: m.l + pw, y1: m.t + ph, y2: m.t + ph }));
  const withDate = span > 36 * 3600e3;
  const xTicks = Math.max(2, Math.min(6, Math.floor(pw / 110)));
  for (let i = 0; i <= xTicks; i++) {
    const t = x0 + (span * i) / xTicks;
    const anchor = i === 0 ? "start" : i === xTicks ? "end" : "middle";
    root.append(svg("text", { x: X(t), y: height - 6, "text-anchor": anchor }, fmt.time(t, withDate)));
  }

  let d = "";
  let pen = false;
  for (const p of points) {
    if (p.v === null) { pen = false; continue; }
    d += `${pen ? "L" : "M"}${X(p.t).toFixed(1)},${Y(p.v).toFixed(1)}`;
    pen = true;
  }
  root.append(svg("path", { class: "line", d, style: `stroke:${color}` }));
  if (points.length <= 48) {
    for (const p of points) {
      if (p.v !== null) root.append(svg("circle", { class: "dot", cx: X(p.t), cy: Y(p.v), r: 4, style: `fill:${color}` }));
    }
  }

  if (showHealth) {
    const sy = m.t + ph + 6;
    const w = Math.max(2, Math.min(10, pw / points.length - 2));
    for (const p of points) {
      root.append(svg("rect", { x: X(p.t) - w / 2, y: sy, width: w, height: 8, rx: 2, style: `fill:${HEALTH[p.health].color}` }));
    }
  }

  const cross = svg("line", { class: "crosshair", y1: m.t, y2: m.t + ph, visibility: "hidden" });
  const marker = svg("circle", { class: "dot", r: 5, visibility: "hidden", style: `fill:${color}` });
  const hit = svg("rect", { x: m.l, y: 0, width: pw, height, fill: "transparent" });
  root.append(cross, marker, hit);
  hit.addEventListener("pointermove", (ev) => {
    const rect = root.getBoundingClientRect();
    const t = x0 + ((ev.clientX - rect.left) * (width / rect.width) - m.l) / pw * span;
    let best = points[0];
    for (const p of points) if (Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
    cross.setAttribute("x1", X(best.t));
    cross.setAttribute("x2", X(best.t));
    cross.setAttribute("visibility", "visible");
    if (best.v !== null) {
      marker.setAttribute("cx", X(best.t));
      marker.setAttribute("cy", Y(best.v));
      marker.setAttribute("visibility", "visible");
    } else {
      marker.setAttribute("visibility", "hidden");
    }
    showTip(ev.clientX, ev.clientY,
      h("strong", null, best.v === null ? "No lock" : `${best.v.toFixed(digits)} ${unit}`),
      h("div", { class: "t-sub" }, name),
      best.health ? h("div", null, healthBadge(best.health)) : null,
      h("div", { class: "t-sub" }, fmt.time(best.t, true)));
  });
  hit.addEventListener("pointerleave", () => {
    cross.setAttribute("visibility", "hidden");
    marker.setAttribute("visibility", "hidden");
    hideTip();
  });
  box.append(root);
  if (showHealth) {
    box.append(h("div", { class: "legend" }, "Decode:",
      Object.values(HEALTH).map((hl) => h("span", null, h("span", { class: "key", style: `background:${hl.color}` }), `${hl.icon} ${hl.label}`))));
  }
}

const STD_COLOR = { atsc1: "var(--s1)", atsc3: "var(--s2)" };

// bandChart draws one bar per RF channel: height is signal power, color is
// the standard that locked (or neutral when nothing did).
function bandChart(container, points) {
  container.replaceChildren();
  const box = h("div", { class: "chart" });
  container.append(box);
  const width = Math.max(320, container.clientWidth || 800);
  const height = 260;
  const m = { l: 44, r: 8, t: 10, b: 28 };
  const pw = width - m.l - m.r;
  const ph = height - m.t - m.b;
  const floor = -100;
  const y = niceTicks(floor, Math.max(-10, ...points.map((p) => p.signalDbm)));
  const Y = (v) => m.t + ph - ((Math.max(v, y.lo) - y.lo) / (y.hi - y.lo)) * ph;
  const slot = pw / points.length;
  const bw = Math.max(3, slot - 2);
  const labelEvery = slot >= 22 ? 1 : slot >= 11 ? 2 : 5;

  const root = svg("svg", { viewBox: `0 0 ${width} ${height}`, height, role: "img", "aria-label": "Signal power by RF channel" });
  for (const t of y.ticks) {
    root.append(svg("line", { class: "gridline", x1: m.l, x2: m.l + pw, y1: Y(t), y2: Y(t) }));
    root.append(svg("text", { x: m.l - 6, y: Y(t) + 4, "text-anchor": "end" }, `${t}`));
  }
  root.append(svg("text", { x: 0, y: m.t - 0, "text-anchor": "start" }, "dBm"));
  points.forEach((p, i) => {
    const x = m.l + i * slot + (slot - bw) / 2;
    const top = Y(p.signalDbm);
    const base = m.t + ph;
    const r = Math.min(4, bw / 2, base - top);
    const d = `M${x},${base}V${top + r}Q${x},${top} ${x + r},${top}H${x + bw - r}Q${x + bw},${top} ${x + bw},${top + r}V${base}Z`;
    const bar = svg("path", { d, style: `fill:${STD_COLOR[p.standard] || "var(--neutral-mark)"}`, tabindex: 0 });
    const show = (ev) => {
      bar.style.opacity = "0.8";
      const r2 = bar.getBoundingClientRect();
      showTip(ev.clientX ?? r2.right, ev.clientY ?? r2.top,
        h("strong", null, `${p.signalDbm.toFixed(0)} dBm`),
        h("div", { class: "t-sub" }, `RF ${p.rfChannel} · ${fmt.mhz(p.freqHz)}`),
        h("div", null, stdBadge(p.standard)),
        p.standard ? h("div", { class: "t-sub" }, `SNR ${p.snrDb.toFixed(1)} dB`) : null);
    };
    const hide = () => { bar.style.opacity = ""; hideTip(); };
    bar.addEventListener("pointermove", show);
    bar.addEventListener("focus", show);
    bar.addEventListener("pointerleave", hide);
    bar.addEventListener("blur", hide);
    root.append(bar);
    if (i % labelEvery === 0) {
      root.append(svg("text", { x: x + bw / 2, y: height - 10, "text-anchor": "middle" }, `${p.rfChannel}`));
    }
  });
  root.append(svg("line", { class: "axis", x1: m.l, x2: m.l + pw, y1: m.t + ph, y2: m.t + ph }));
  box.append(root);
  box.append(h("div", { class: "legend" },
    h("span", null, h("span", { class: "key", style: "background:var(--s1)" }), "ATSC 1.0"),
    h("span", null, h("span", { class: "key", style: "background:var(--s2)" }), "ATSC 3.0"),
    h("span", null, h("span", { class: "key", style: "background:var(--neutral-mark)" }), "No lock"),
    h("span", { class: "muted" }, "x: RF channel")));
}

// ---------- state ----------

const state = {
  tab: "stations",
  status: null,
  stations: [],
  selected: null,
  range: 24,
  aim: null,
};

// ---------- header, status, tuners ----------

async function loadDevice() {
  try {
    const d = await api("/api/device");
    $("#device").textContent = `${d.FriendlyName} · ${d.DeviceID} · firmware ${d.FirmwareVersion}`;
  } catch (e) {
    $("#device").textContent = `Device unreachable: ${e.message}`;
  }
}

async function loadStatus() {
  const prev = state.status;
  try {
    state.status = await api("/api/status");
  } catch {
    $("#activity").textContent = "server unreachable";
    return;
  }
  const s = state.status;
  let text = s.activity;
  if (s.activity === "idle" && s.nextSurvey) text = `idle · next survey ${fmt.time(new Date(s.nextSurvey).getTime())}`;
  $("#activity").textContent = text;
  // Refresh data when a scan or survey finishes.
  if (prev && prev.activity !== "idle" && s.activity === "idle") {
    loadStations();
    if (state.tab === "scan") renderScan();
  }
  if (state.tab === "scan" && (s.scan || prev?.scan)) renderScanProgress();
}

async function loadTuners() {
  let tuners;
  try { tuners = await api("/api/tuners"); } catch { return; }
  const box = $("#tuners");
  box.replaceChildren(...tuners.map((t) => {
    const st = t.status;
    let who = "Idle";
    if (t.holder) who = `tvmon: ${t.holder}`;
    else if (st && st.channel !== "none") who = t.target && t.target !== "none" ? `In use → ${t.target}` : "In use";
    const tuned = st && st.channel !== "none";
    return h("div", { class: "tuner" },
      h("div", { class: "head" }, h("span", null, `Tuner ${t.tuner}`), h("span", { class: "muted" }, t.atsc3 ? "1.0 + 3.0" : "1.0")),
      h("div", { class: "sub", title: who }, who),
      tuned ? h("div", { class: "sub" }, st.channel, t.vchannel && t.vchannel !== "none" ? ` · v${t.vchannel}` : "") : null,
      tuned ? h("div", { class: "meas" },
        h("span", null, `${st.signalDbm} dBm`),
        h("span", null, st.lock === "none" ? "no lock" : `${st.snrDb.toFixed(1)} dB SNR`),
        h("span", null, `SEQ ${st.seqPct}%`)) : null,
      t.error ? h("div", { class: "sub error" }, t.error) : null);
  }));
}

// ---------- stations ----------

async function loadStations() {
  try { state.stations = await api("/api/stations"); } catch (e) {
    $("#stations").replaceChildren(h("tr", null, h("td", { class: "error" }, e.message)));
    return;
  }
  renderStations();
  if (state.selected !== null) renderDetail();
}

function miniBar(day) {
  if (!day.samples) return h("span", { class: "muted" }, "—");
  const seg = (n, cls) => (n ? h("span", { class: cls, style: `flex:${n}` }) : null);
  const pct = Math.round((day.good / day.samples) * 100);
  return h("span", { title: `${day.good} good · ${day.degraded} degraded · ${day.failed} failed of ${day.samples}` },
    h("span", { class: "mini" }, seg(day.good, "g"), seg(day.degraded, "d"), seg(day.failed, "f")), `${pct}%`);
}

function serviceChips(services) {
  return services.map((s) => h("span", { class: "chip", title: `program ${s.program}` }, `${s.vchannel} ${s.name}`,
    s.encrypted ? h("span", { class: "drm" }, "DRM") : null));
}

function renderStations() {
  const table = $("#stations");
  if (state.stations.length === 0) {
    const scanning = state.status?.scan;
    table.replaceChildren(h("tr", null, h("td", { class: "empty" },
      scanning ? "Band scan in progress — transmitters will appear here." : "No transmitters yet. Run a band scan.")));
    return;
  }
  const head = h("thead", null, h("tr", null,
    ["RF", "Standard", "TSID / BSID", "Channels", "Signal", "SNR", "Payload", "Health", "Clean decodes (24h)", "SNR 24h min–max", "Last sample"]
      .map((c, i) => h("th", { class: [4, 5, 6].includes(i) ? "num" : null }, c))));
  const body = h("tbody", null, state.stations.map((st) => {
    const l = st.latest;
    const row = h("tr", {
      class: `clickable${st.freqHz === state.selected ? " selected" : ""}`, tabindex: 0,
      onclick: () => selectStation(st.freqHz),
      onkeydown: (ev) => { if (ev.key === "Enter") selectStation(st.freqHz); },
    },
      h("td", null, h("strong", null, `${st.rfChannel}`), h("span", { class: "muted" }, ` ${fmt.mhz(st.freqHz)}`)),
      h("td", null, stdBadge(st.standard)),
      h("td", null, fmt.hex(st.tsid)),
      h("td", { class: "wrap" }, st.services.length ? serviceChips(st.services) : h("span", { class: "muted" }, "none decoded")),
      h("td", { class: "num" }, l ? `${fmt.num(l.signalDbm, 0)} dBm` : "—"),
      h("td", { class: "num" }, l && l.locked ? `${fmt.num(l.snrDb)} dB` : "—"),
      h("td", { class: "num" }, l ? fmt.rate(l.demodBps) : "—"),
      h("td", null, l ? healthBadge(l.health) : h("span", { class: "muted" }, "not sampled")),
      h("td", null, miniBar(st.day)),
      h("td", null, st.day.snrDb ? `${fmt.num(st.day.snrDb.min)}–${fmt.num(st.day.snrDb.max)} dB` : "—"),
      h("td", { class: "muted" }, l ? fmt.ago(l.time) : "—"));
    return row;
  }));
  table.replaceChildren(head, body);
}

function selectStation(freqHz) {
  state.selected = state.selected === freqHz ? null : freqHz;
  renderStations();
  renderDetail();
  if (state.selected !== null) $("#station-detail").scrollIntoView({ behavior: "smooth", block: "start" });
}

const RANGES = [[6, "6h"], [24, "24h"], [168, "7d"], [720, "30d"]];

async function renderDetail() {
  const box = $("#station-detail");
  const st = state.stations.find((s) => s.freqHz === state.selected);
  if (!st) { box.replaceChildren(); return; }
  let data;
  try { data = await api(`/api/stations/${st.freqHz}/samples?hours=${state.range}`); } catch (e) {
    box.replaceChildren(h("div", { class: "card error" }, e.message));
    return;
  }
  const sum = data.summary;
  const color = STD_COLOR[st.standard];
  const now = Date.now();
  const xDomain = [now - state.range * 3600e3, now];

  const header = h("div", { class: "card" },
    h("div", { class: "row spread" },
      h("div", { class: "row" },
        h("h2", null, `RF ${st.rfChannel} · ${fmt.mhz(st.freqHz)}`), stdBadge(st.standard),
        h("span", { class: "muted" }, `${st.standard === "atsc3" ? "BSID" : "TSID"} ${fmt.hex(st.tsid)} · first seen ${fmt.ago(st.firstSeen)}`)),
      h("div", { class: "row" },
        RANGES.map(([hrs, label]) => h("button", {
          class: hrs === state.range ? "active" : null, "aria-pressed": String(hrs === state.range),
          onclick: () => { state.range = hrs; renderDetail(); },
        }, label)),
        h("button", { onclick: () => startAim(st.freqHz) }, "Aim antenna"),
        h("button", { onclick: () => forgetStation(st) }, "Forget"))));

  const pct = (n) => (sum.samples ? `${Math.round((n / sum.samples) * 100)}%` : "—");
  const tiles = h("div", { class: "tiles" },
    tile("Clean decodes", pct(sum.good), `${sum.good} of ${sum.samples} samples`),
    tile("Degraded", `${sum.degraded}`, "errors or partial PLP decode"),
    tile("Failed", `${sum.failed}`, "no lock or no PLP decoded"),
    tile("SNR avg", sum.snrDb ? fmt.num(sum.snrDb.avg) : "—", sum.snrDb ? `${fmt.num(sum.snrDb.min)} – ${fmt.num(sum.snrDb.max)} dB` : "", "dB"),
    tile("Signal avg", sum.signalDbm ? fmt.num(sum.signalDbm.avg, 0) : "—", sum.signalDbm ? `${fmt.num(sum.signalDbm.min, 0)} – ${fmt.num(sum.signalDbm.max, 0)} dBm` : "", "dBm"));

  const snrBox = h("div");
  const sigBox = h("div");
  const charts = h("div", { class: "grid2" },
    h("div", { class: "card" }, h("h3", null, "SNR (dB)"), snrBox),
    h("div", { class: "card" }, h("h3", null, "Signal power (dBm)"), sigBox));

  const parts = [header, tiles, charts];
  if (st.standard === "atsc3") parts.push(plpCard(st, sum));
  const info = h("div", { class: "grid2" }, servicesCard(st));
  if (st.l1) info.append(l1Card(st.l1));
  parts.push(info);
  box.replaceChildren(...parts);

  const samples = data.samples.map((s) => ({ ...s, t: new Date(s.time).getTime() }));
  lineChart(snrBox, { name: "SNR", unit: "dB", color, xDomain, showHealth: true,
    points: samples.map((s) => ({ t: s.t, v: s.locked ? s.snrDb : null, health: s.health })) });
  lineChart(sigBox, { name: "Signal power", unit: "dBm", color, xDomain, digits: 0,
    points: samples.map((s) => ({ t: s.t, v: s.signalDbm, health: s.health })) });
}

function tile(label, value, foot, unit) {
  return h("div", { class: "tile" },
    h("div", { class: "label" }, label),
    h("div", { class: "value" }, value, unit && value !== "—" ? h("small", null, unit) : null),
    foot ? h("div", { class: "foot" }, foot) : null);
}

function plpCard(st, sum) {
  const latest = new Map((st.latest?.plps || []).map((p) => [p.id, p]));
  const rows = sum.plps.map((p) => {
    const cur = latest.get(p.id) || p;
    let bracket = "—";
    if (p.maxFailSnrDb !== null && p.minLockSnrDb !== null) bracket = `fails ≤ ${fmt.num(p.maxFailSnrDb)} · decodes ≥ ${fmt.num(p.minLockSnrDb)} dB`;
    else if (p.minLockSnrDb !== null) bracket = `decodes ≥ ${fmt.num(p.minLockSnrDb)} dB`;
    else if (p.maxFailSnrDb !== null) bracket = `fails ≤ ${fmt.num(p.maxFailSnrDb)} dB`;
    return h("tr", null,
      h("td", null, `${p.id}`), h("td", null, `${cur.subframe ?? "—"}`),
      h("td", null, (p.modulation || "").toUpperCase()), h("td", null, p.codeRate),
      h("td", null, cur.layer ?? "—"), h("td", null, (cur.timeInterleaver ?? "—").toUpperCase()),
      h("td", null, cur.lls ? "yes" : "no"),
      h("td", null, plpLockBadge(latest.get(p.id)?.locked)),
      h("td", { class: "num" }, p.selected ? `${p.locked}/${p.selected}` : "—"),
      h("td", null, bracket));
  });
  return h("div", { class: "card table-wrap" },
    h("div", { style: "padding:14px 14px 0" }, h("h3", null, "Physical layer pipes")),
    h("table", null,
      h("thead", null, h("tr", null, ["PLP", "Subframe", "Modulation", "Code rate", "Layer", "TI", "LLS", "Latest", "Decoded", "Observed SNR threshold"]
        .map((c) => h("th", { class: c === "Decoded" ? "num" : null }, c)))),
      h("tbody", null, rows.length ? rows : h("tr", null, h("td", { class: "muted", colspan: 10 }, "No PLP data in this range.")))),
    h("p", { class: "muted", style: "padding:0 14px 6px;margin:8px 0" },
      "The threshold bracket comes from your own samples: the highest SNR at which this PLP failed and the lowest at which it decoded."));
}

function servicesCard(st) {
  return h("div", { class: "card" }, h("h3", null, st.standard === "atsc3" ? "Services (SLT)" : "Programs (PSIP)"),
    st.services.length === 0 ? h("div", { class: "muted" }, "No service table received yet.") :
      h("table", null,
        h("thead", null, h("tr", null, ["Channel", "Name", st.standard === "atsc3" ? "Service ID" : "Program", ""].map((c) => h("th", null, c)))),
        h("tbody", null, st.services.map((s) => h("tr", null,
          h("td", null, s.vchannel), h("td", null, s.name), h("td", null, `${s.program}`),
          h("td", { class: "muted" }, s.encrypted ? "Encrypted (DRM)" : ""))))));
}

function l1Card(l1) {
  const f = l1.firstSubframe;
  const rows = [
    ["Subframes", l1.numSubframes],
    ["FFT size (first subframe)", f.fftSize],
    ["Guard interval", f.guardInterval],
    ["Scattered pilot pattern", f.pilotPattern],
    ["Pilot boost", f.pilotBoost],
    ["Data OFDM symbols", f.ofdmSymbols],
    ["Reduced carriers (Cred)", f.reducedCarriers],
    ["MISO / MIMO", `${f.miso} / ${f.mimo ? "yes" : "no"}`],
    ["Preamble symbols", l1.preambleSymbols],
    ["PAPR reduction", l1.paprReduction],
    ["Frame length mode", l1.frameLengthMode],
    ["Time info", l1.timeInfo],
    ["L1-Detail size", `${l1.l1DetailBytes} bytes`],
  ];
  return h("div", { class: "card" }, h("h3", null, "L1-Basic signaling"),
    h("dl", { class: "kv" }, rows.map(([k, v]) => [h("dt", null, k), h("dd", null, `${v}`)])));
}

async function forgetStation(st) {
  if (!confirm(`Forget RF ${st.rfChannel} and delete its history?`)) return;
  try { await api(`/api/stations/${st.freqHz}`, { method: "DELETE" }); } catch (e) { alert(e.message); return; }
  state.selected = null;
  loadStations();
}

// ---------- band scan ----------

async function renderScan() {
  const tab = $("#tab-scan");
  let scan;
  try { scan = await api("/api/scan"); } catch (e) {
    tab.replaceChildren(h("div", { class: "card error" }, e.message));
    return;
  }
  const chartBox = h("div");
  const header = h("div", { class: "card" },
    h("div", { class: "row spread" },
      h("div", null, h("h2", null, "Band scan"),
        h("div", { class: "muted" }, scan ? `Last scan ${fmt.time(new Date(scan.started).getTime(), true)}${scan.finished ? "" : " (incomplete)"}` : "No scan yet.")),
      h("button", { onclick: requestScan }, "Run band scan")),
    h("div", { id: "scan-progress" }));
  const parts = [header];
  if (scan && scan.points.length) {
    parts.push(h("div", { class: "card" }, h("h3", null, "Signal power by RF channel"), chartBox));
    const locked = scan.points.filter((p) => p.standard);
    parts.push(h("div", { class: "card table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, ["RF", "Frequency", "Standard", "Signal", "SNR"].map((c, i) => h("th", { class: i > 2 ? "num" : null }, c)))),
      h("tbody", null, locked.map((p) => h("tr", null,
        h("td", null, `${p.rfChannel}`), h("td", null, fmt.mhz(p.freqHz)), h("td", null, stdBadge(p.standard)),
        h("td", { class: "num" }, `${p.signalDbm.toFixed(0)} dBm`), h("td", { class: "num" }, `${p.snrDb.toFixed(1)} dB`)))))));
  }
  tab.replaceChildren(...parts);
  renderScanProgress();
  if (scan && scan.points.length) bandChart(chartBox, scan.points);
}

function renderScanProgress() {
  const box = $("#scan-progress");
  if (!box) return;
  const p = state.status?.scan;
  if (!p) { box.replaceChildren(); return; }
  box.replaceChildren(h("div", { class: "muted", style: "margin:10px 0 6px" }, `Scanning RF ${p.rfChannel} (${p.done + 1} of ${p.total})…`),
    h("div", { class: "progress" }, h("span", { style: `width:${((p.done + 1) / p.total) * 100}%` })));
}

async function requestScan() {
  try { await api("/api/scan", { method: "POST" }); } catch (e) { alert(e.message); return; }
  loadStatus();
}

// ---------- aim ----------

let aimTimer = null;

async function startAim(freqHz) {
  try { state.aim = await api("/api/aim", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ freqHz }) }); } catch (e) {
    alert(`Could not start: ${e.message}`);
    return;
  }
  switchTab("aim");
}

async function stopAim() {
  try { await api("/api/aim", { method: "DELETE" }); } catch (e) { alert(e.message); }
  state.aim = null;
  renderAim();
}

async function pollAim() {
  try { state.aim = await api("/api/aim"); } catch { return; }
  renderAim();
}

function renderAim() {
  const tab = $("#tab-aim");
  const a = state.aim;
  if (!a) {
    const select = h("select", { "aria-label": "Transmitter" }, state.stations.map((s) =>
      h("option", { value: s.freqHz }, `RF ${s.rfChannel} · ${fmt.mhz(s.freqHz)} · ${STD_LABEL[s.standard]}${s.services[0] ? ` · ${s.services[0].name}` : ""}`)));
    tab.replaceChildren(h("div", { class: "card" }, h("h2", null, "Antenna aiming"),
      h("p", { class: "muted" }, "Dedicates one tuner to a transmitter and reads signal, SNR and decode status every second. The tuner is released when you stop or after two minutes without this page open."),
      state.stations.length ? h("div", { class: "row" }, select, h("button", { onclick: () => startAim(Number(select.value)) }, "Start")) :
        h("div", { class: "muted" }, "Run a band scan first.")));
    return;
  }
  const rs = a.readings.map((r) => ({ ...r, t: new Date(r.time).getTime() }));
  const last = rs[rs.length - 1];
  const st = last?.status;
  const lockedSnrs = rs.filter((r) => r.status.lock !== "none").map((r) => r.status.snrDb);
  const peak = lockedSnrs.length ? Math.max(...lockedSnrs) : null;
  const sigs = rs.map((r) => r.status.signalDbm);
  const color = STD_COLOR[a.standard];

  const snrBox = h("div");
  const sigBox = h("div");
  const parts = [
    h("div", { class: "card" }, h("div", { class: "row spread" },
      h("div", { class: "row" }, h("h2", null, `Aiming: RF ${a.rfChannel} · ${fmt.mhz(a.freqHz)}`), stdBadge(a.standard),
        h("span", { class: "muted" }, `tuner ${a.tuner} · ${rs.length} readings`)),
      h("button", { onclick: stopAim }, "Stop"))),
    h("div", { class: "tiles big" },
      tile("SNR", st && st.lock !== "none" ? st.snrDb.toFixed(1) : "—", peak !== null ? `peak ${peak.toFixed(1)} dB` : "", "dB"),
      tile("Signal", st ? `${st.signalDbm}` : "—", sigs.length ? `peak ${Math.max(...sigs)} dBm` : "", "dBm"),
      tile("Symbol quality", st ? `${st.seqPct}` : "—", "SEQ: 100 = no uncorrected errors", "%"),
      tile("Demod lock", st ? (st.lock === "none" ? "None" : st.lock.toUpperCase()) : "—", st ? `SNQ ${st.snqPct}%` : "")),
  ];
  if (a.standard === "atsc3" && last && last.plps.length) {
    parts.push(h("div", { class: "card" }, h("h3", null, "PLP decode"), h("div", { class: "row" },
      last.plps.map((p) => h("span", { class: "chip" }, `PLP ${p.id} · ${p.modulation.toUpperCase()} ${p.codeRate} `, plpLockBadge(p.locked))))));
  }
  parts.push(h("div", { class: "grid2" },
    h("div", { class: "card" }, h("h3", null, "SNR, last 10 minutes (dB)"), snrBox),
    h("div", { class: "card" }, h("h3", null, "Signal power, last 10 minutes (dBm)"), sigBox)));
  tab.replaceChildren(...parts);
  const now = Date.now();
  const xDomain = [now - 600e3, now];
  lineChart(snrBox, { name: "SNR", unit: "dB", color, xDomain,
    points: rs.map((r) => ({ t: r.t, v: r.status.lock !== "none" ? r.status.snrDb : null })) });
  lineChart(sigBox, { name: "Signal power", unit: "dBm", color, xDomain, digits: 0,
    points: rs.map((r) => ({ t: r.t, v: r.status.signalDbm })) });
}

// ---------- lineup ----------

async function renderLineup() {
  const tab = $("#tab-lineup");
  let lineup;
  try { lineup = await api("/api/lineup"); } catch (e) {
    tab.replaceChildren(h("div", { class: "card error" }, e.message));
    return;
  }
  const yes = (v) => (v ? "yes" : "");
  tab.replaceChildren(h("div", { class: "card table-wrap" }, h("table", null,
    h("thead", null, h("tr", null, ["Channel", "Name", "Video", "Audio", "HD", "DRM", "Device signal / quality", "Transmitter"].map((c) => h("th", null, c)))),
    h("tbody", null, lineup.map((e) => h("tr", null,
      h("td", null, h("strong", null, e.GuideNumber)), h("td", null, e.GuideName),
      h("td", null, e.VideoCodec || "—"), h("td", null, e.AudioCodec || "—"),
      h("td", null, yes(e.HD)), h("td", null, yes(e.DRM)),
      h("td", null, `${e.SignalStrength}% / ${e.SignalQuality}%`),
      h("td", null, e.rfChannel ? h("span", null, stdBadge(e.standard), ` RF ${e.rfChannel} · ${fmt.mhz(e.freqHz)}`) :
        h("span", { class: "muted" }, "not in any received service table"))))))));
}

// ---------- tabs & boot ----------

function switchTab(name) {
  state.tab = name;
  for (const b of document.querySelectorAll(".tabs button")) b.setAttribute("aria-selected", String(b.dataset.tab === name));
  for (const sec of document.querySelectorAll(".tab")) sec.hidden = sec.id !== `tab-${name}`;
  clearInterval(aimTimer);
  aimTimer = null;
  if (name === "scan") renderScan();
  if (name === "lineup") renderLineup();
  if (name === "aim") {
    pollAim();
    aimTimer = setInterval(pollAim, 1000);
  }
}

for (const b of document.querySelectorAll(".tabs button")) b.addEventListener("click", () => switchTab(b.dataset.tab));
$("#btn-scan").addEventListener("click", requestScan);
$("#btn-survey").addEventListener("click", async () => {
  try { await api("/api/survey", { method: "POST" }); } catch (e) { alert(e.message); }
  loadStatus();
});
let resizeTimer = null;
window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => {
    if (state.tab === "stations" && state.selected !== null) renderDetail();
    if (state.tab === "scan") renderScan();
  }, 200);
});

loadDevice();
loadStatus().then(loadStations);
loadTuners();
setInterval(loadStatus, 2000);
setInterval(loadTuners, 2000);
setInterval(loadStations, 30000);
