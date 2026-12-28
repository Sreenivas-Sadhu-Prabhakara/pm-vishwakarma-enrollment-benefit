/* PM Vishwakarma Enrollment & Benefit Tracker: the local interface.
 *
 * Every rule lives in the Go package behind /api. This file sends what was
 * typed, exactly as typed, and draws the answers; it works nothing out itself,
 * so there is no second copy of the eligibility rules or the money to drift.
 * Everything is built with createElement and textContent: names and notes are
 * whatever the facilitator typed, and go in as text, never markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function option(value, label) { var o = el("option", null, label); o.value = value; return o; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) { options.headers["Content-Type"] = "application/json"; options.body = JSON.stringify(body); }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " and no readable answer"); });
    });
  }

  var state = null;     // last /api/state
  var current = null;   // last /api/artisan file shown
  var correcting = null; // the log entry being corrected or withdrawn: {seq, void}

  /* ---------- tabs ---------- */
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { flash(""); showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- questions in the profile form ---------- */
  var QUESTIONS = [
    ["handsAndTools", "Works with hands and tools in the trade"],
    ["selfEmployed", "Works in the unorganised sector, self-employed"],
    ["engagedNow", "Engaged in the trade now (on the registration date)"],
    ["govtService", "Is the artisan, husband, wife or an unmarried child in government service?"],
    ["familyRegistered", "Is another member of the family (husband, wife, unmarried child) already registered?"],
    ["incomeTaxPayer", "Pays income tax? (rule not confirmed: see About)"],
    ["priorLoan", "Took a loan under PMEGP, PM SVANidhi, Mudra or a similar Central/State self-employment scheme in the past 5 years?"]
  ];
  var DOCUMENTS = [
    ["docAadhaar", "Aadhaar card, for biometric authentication"],
    ["docMobileLinked", "Mobile number linked to Aadhaar, with the phone"],
    ["docBank", "Bank account details (passbook)"],
    ["docRationCard", "Ration card"],
    ["docFamilyList", "If no ration card: family members' details"]
  ];
  function yesNoSelect(id) {
    var s = el("select"); s.id = id;
    s.appendChild(option("", "Not answered"));
    s.appendChild(option("yes", "Yes"));
    s.appendChild(option("no", "No"));
    return s;
  }
  function buildQuestions(container, list) {
    clear(container);
    list.forEach(function (q) {
      var row = el("div", "q");
      var label = el("label", null, q[1]); label.htmlFor = "q-" + q[0];
      row.appendChild(label);
      row.appendChild(yesNoSelect("q-" + q[0]));
      container.appendChild(row);
    });
  }
  buildQuestions(byId("questions"), QUESTIONS);
  buildQuestions(byId("documents"), DOCUMENTS);
  byId("q-priorLoan").addEventListener("change", syncLoanFields);
  function syncLoanFields() {
    var yes = byId("q-priorLoan").value === "yes";
    byId("loan-fields").hidden = !yes;
    if (!yes) { byId("p-loan-scheme").value = ""; byId("p-loan-on").value = ""; byId("p-loan-repaid").value = ""; }
  }

  var TEXT_FIELDS = [["name", "p-name"], ["trade", "p-trade"], ["dob", "p-dob"], ["village", "p-village"], ["spouseName", "p-spouse"],
    ["rationCard", "p-ration"], ["mobile", "p-mobile"], ["bankName", "p-bank"], ["bankIfsc", "p-ifsc"], ["notes", "p-notes"],
    ["priorLoanScheme", "p-loan-scheme"], ["priorLoanOn", "p-loan-on"], ["priorLoanRepaid", "p-loan-repaid"]];

  function fillProfile(p) {
    p = p || {};
    byId("p-id").value = p.id || "";
    TEXT_FIELDS.forEach(function (f) { byId(f[1]).value = p[f[0]] || ""; });
    QUESTIONS.concat(DOCUMENTS).forEach(function (q) { byId("q-" + q[0]).value = p[q[0]] || ""; });
    byId("profile-title").textContent = p.id ? "Edit " + p.name + " (" + p.id + ")" : "Add an artisan";
    byId("p-delete").hidden = !p.id;
    syncLoanFields();
  }
  function readProfile() {
    var p = { id: byId("p-id").value };
    TEXT_FIELDS.forEach(function (f) { p[f[0]] = byId(f[1]).value; });
    QUESTIONS.concat(DOCUMENTS).forEach(function (q) { p[q[0]] = byId("q-" + q[0]).value; });
    return p;
  }

  byId("profile-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "/api/artisan", readProfile()).then(function (saved) {
      fillProfile(saved);
      return reload().then(function () { openFile(saved.id); flash("Saved " + saved.name + ". Their file is below.", "ok"); });
    }).catch(fail);
  });
  byId("p-new").addEventListener("click", function () { fillProfile(null); flash(""); });
  byId("p-delete").addEventListener("click", function () {
    var id = byId("p-id").value;
    if (!id || !window.confirm("Delete this artisan? Only possible while their benefit log is empty.")) return;
    api("DELETE", "/api/artisan?id=" + encodeURIComponent(id)).then(function () {
      fillProfile(null); current = null; return reload();
    }).then(function () { flash("Deleted.", "ok"); }).catch(fail);
  });

  /* ---------- state ---------- */
  function reload() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      renderTrades(); renderKinds(); renderBoard(); renderPickers(); renderFigures();
    });
  }

  function renderTrades() {
    var sel = byId("p-trade"), keep = sel.value;
    clear(sel);
    sel.appendChild(option("", "Choose one of the 18 trades"));
    var group = null, last = "";
    state.trades.forEach(function (t) {
      if (t.group !== last) { group = el("optgroup"); group.label = t.group; sel.appendChild(group); last = t.group; }
      group.appendChild(option(t.code, t.label));
    });
    sel.value = keep;
  }

  var NEXT_CHIP = { stalled: ["bad", "stalled"], stop: ["bad", "do not enrol"], act: ["act", "action needed"], wait: ["warn", "waiting"], done: ["ok", "up to date"] };
  function renderBoard() {
    var list = byId("board-list"), counts = byId("board-counts");
    clear(list); clear(counts);
    byId("board-empty").hidden = state.board.length > 0;
    var tally = { stalled: 0, stop: 0, act: 0, wait: 0, done: 0 };
    state.board.forEach(function (row) { tally[row.nextKind] = (tally[row.nextKind] || 0) + 1; });
    if (state.board.length) {
      [["stalled", "Stalled or rejected", "bad"], ["act", "Action needed", ""], ["wait", "Waiting", "warn"], ["stop", "Do not enrol", "bad"], ["done", "Up to date", "ok"]].forEach(function (c) {
        var box = el("div", "c " + c[2]);
        box.appendChild(el("div", "n", tally[c[0]] || 0));
        box.appendChild(el("div", "l", c[1]));
        counts.appendChild(box);
      });
    }
    state.board.forEach(function (row) {
      var card = el("article", "acard " + row.nextKind);
      var head = el("div", "head");
      head.appendChild(el("span", "name", row.name));
      var chip = NEXT_CHIP[row.nextKind] || ["", row.nextKind];
      head.appendChild(el("span", "chip " + chip[0], chip[1]));
      card.appendChild(head);
      card.appendChild(el("div", "meta", [row.id, row.trade || "no trade chosen", row.village || "no village", "stage: " + (row.stage || "")].join(" · ")));
      card.appendChild(el("p", "next", row.next));
      var flags = el("div", "flags");
      if (row.missing) flags.appendChild(el("span", "chip warn", row.missing + " document(s) missing"));
      if (row.lookalikes) flags.appendChild(el("span", "chip bad", "possible same family"));
      if (row.warnings) flags.appendChild(el("span", "chip warn", row.warnings + " date warning(s)"));
      if (flags.firstChild) card.appendChild(flags);
      var open = el("button", null, "Open file"); open.type = "button";
      open.setAttribute("aria-label", "Open the file of " + row.name);
      open.addEventListener("click", function () { openFile(row.id); });
      card.appendChild(open);
      list.appendChild(card);
    });
  }

  function renderPickers() {
    ["file-pick", "prefill-pick"].forEach(function (id) {
      var sel = byId(id);
      clear(sel);
      sel.appendChild(option("", "Choose an artisan"));
      state.board.slice().sort(function (a, b) { return a.name.localeCompare(b.name); }).forEach(function (row) {
        sel.appendChild(option(row.id, row.name + " (" + row.id + ")"));
      });
      sel.value = current ? current.profile.id : "";
    });
  }
  byId("file-pick").addEventListener("change", function () { openFile(this.value, true); });
  byId("prefill-pick").addEventListener("change", function () { openFile(this.value, true, "prefill"); });

  /* ---------- artisan file ---------- */
  function openFile(id, stay, tab) {
    resetEventForm();
    if (!id) { current = null; renderFile(); renderSheet(); return Promise.resolve(); }
    return api("GET", "/api/artisan?id=" + encodeURIComponent(id)).then(function (f) {
      current = f;
      byId("file-pick").value = id; byId("prefill-pick").value = id;
      fillProfile(f.profile);
      renderFile(); renderSheet();
      if (!stay) showTab("file");
      if (tab) showTab(tab);
    }).catch(fail);
  }
  function refreshFile() { return reload().then(function () { if (current) return openFile(current.profile.id, true); }); }

  var STATE_CHIP = { done: "ok", next: "act", waiting: "warn", stalled: "bad", rejected: "bad", later: "", optional: "act", blocked: "" };
  var STATE_TEXT = { done: "done", next: "next", waiting: "waiting", stalled: "stalled", rejected: "rejected", later: "later", optional: "optional", blocked: "not yet open" };
  var OUTCOME_CHIP = { ok: ["ok", "passes"], excluded: ["bad", "excludes"], check: ["warn", "ask at CSC"], missing: ["warn", "not answered"] };
  var VERDICT_TEXT = { excluded: "Excluded on these answers", incomplete: "Pre-check not finished", check: "Ask at the CSC first", "no-exclusion-found": "No exclusion found in these answers" };

  function renderFile() {
    byId("file-empty").hidden = !!current;
    byId("file-body").hidden = !current;
    if (!current) return;
    var f = current, pl = f.pipeline;

    var box = byId("next-box"); clear(box);
    box.className = "verdict " + pl.nextKind;
    box.appendChild(el("div", "k", "Next action for " + f.profile.name + " · stage: " + pl.stage));
    box.appendChild(el("div", "v", pl.next));
    box.appendChild(el("div", "s", "Pre-check: " + (VERDICT_TEXT[f.eligibility.verdict] || f.eligibility.verdict) + ". The tool knows only what is recorded here."));

    var look = byId("lookalikes"); clear(look);
    if (f.lookalikes.length) {
      var a = el("div", "alert");
      a.appendChild(el("strong", null, "Possibly the same family. Only one member of a family can register: "));
      var ul = el("ul"); f.lookalikes.forEach(function (t) { ul.appendChild(el("li", null, t)); });
      a.appendChild(ul); look.appendChild(a);
    }
    var warn = byId("warnings"); clear(warn);
    if (pl.warnings && pl.warnings.length) {
      var w = el("div", "alert w");
      w.appendChild(el("strong", null, "Check these dates:"));
      var wl = el("ul"); pl.warnings.forEach(function (t) { wl.appendChild(el("li", null, t)); });
      w.appendChild(wl); warn.appendChild(w);
    }

    var stages = byId("stages"); clear(stages);
    pl.steps.forEach(function (s) {
      var li = el("li");
      li.appendChild(el("span", "st chip " + (STATE_CHIP[s.state] || ""), STATE_TEXT[s.state] || s.state));
      li.appendChild(el("span", "lbl", s.label));
      li.appendChild(el("span", "det", s.detail || ""));
      stages.appendChild(li);
    });

    byId("elig-on").textContent = f.eligibility.headline + " Judged on " + f.eligibility.on + " (" + f.eligibility.onBasis + ").";
    var fl = byId("findings"); clear(fl);
    f.eligibility.findings.forEach(function (x) {
      var li = el("li");
      var chip = OUTCOME_CHIP[x.outcome] || ["", x.outcome];
      li.appendChild(el("span", "chip " + chip[0], chip[1]));
      li.appendChild(document.createTextNode(" "));
      li.appendChild(el("span", "what", x.rule + ". "));
      li.appendChild(document.createTextNode(x.detail));
      li.appendChild(el("span", "where", x.basis === "unconfirmed" ? "Not confirmed in an official source" + (x.source ? " (" + x.source + ")" : "") : "Source: " + x.source));
      fl.appendChild(li);
    });

    var l2 = byId("loan2"); clear(l2);
    pl.loan2.forEach(function (c) {
      var li = el("li");
      li.appendChild(el("span", "chip " + (c.met ? "ok" : "warn"), c.met ? "met" : "not met"));
      li.appendChild(document.createTextNode(" "));
      li.appendChild(el("span", "what", c.label + ". "));
      li.appendChild(document.createTextNode(c.detail));
      li.appendChild(el("span", "where", "Source: " + c.source));
      l2.appendChild(li);
    });

    var money = byId("money"); clear(money);
    money.className = "lines";
    if (!pl.money || !pl.money.length) money.appendChild(el("p", "empty", "No training or toolkit entries yet."));
    (pl.money || []).forEach(function (m) {
      var line = el("div", "line");
      line.appendChild(el("div", "t", m.label + " (entry #" + m.seq + ")"));
      var dl = el("dl");
      addDef(dl, "Stated figure", m.expected);
      addDef(dl, "Recorded as received", m.received);
      if (m.gap) addDef(dl, "Difference", m.gap, m.gapPaise > 0 ? "bad" : "");
      line.appendChild(dl);
      line.appendChild(el("p", "why", m.reasoning));
      money.appendChild(line);
    });

    byId("digital-sum").textContent = pl.digitalSum || "No months recorded. Record each month's count of digital payments and receipts; the incentive counts up to the monthly cap set under Scheme figures.";
    var dg = byId("digital"); clear(dg);
    dg.className = "lines";
    (pl.digital || []).forEach(function (m) {
      var line = el("div", "line");
      line.appendChild(el("div", "t", m.month + " (entry #" + m.seq + ")"));
      var dl = el("dl");
      addDef(dl, "Transactions", m.count);
      addDef(dl, "Counted (cap " + m.cap + ")", m.counted);
      addDef(dl, "Expected", m.expected);
      addDef(dl, "Recorded as credited", m.credited, m.gapPaise > 0 && !m.creditedNone ? "bad" : "");
      line.appendChild(dl);
      if (m.overCap > 0) line.appendChild(el("p", "why", m.overCap + " transaction(s) over the monthly cap earn nothing."));
      dg.appendChild(line);
    });

    var log = byId("log"); clear(log);
    if (!f.log.length) log.appendChild(el("li", "empty", "Nothing recorded yet."));
    f.log.slice().reverse().forEach(function (e) {
      var li = el("li", e.supersededBy || e.void ? "gone" : "");
      var top = el("div", "top");
      top.appendChild(el("span", "seq", "#" + e.seq));
      top.appendChild(el("span", "lab", e.void ? "Withdrawal of #" + e.supersedes : e.label));
      if (e.supersedes && !e.void) top.appendChild(el("span", "by", "corrects #" + e.supersedes));
      if (e.supersededBy) top.appendChild(el("span", "by", "superseded by #" + e.supersededBy));
      li.appendChild(top);
      li.appendChild(el("div", "det", describe(e)));
      li.appendChild(el("div", "rec", "Recorded " + e.recorded.replace("T", " ").slice(0, 16)));
      if (!e.supersededBy && !e.void) {
        var fix = el("button", null, "Correct #" + e.seq); fix.type = "button";
        fix.addEventListener("click", function () { startCorrection(e, false); });
        var wd = el("button", null, "Withdraw #" + e.seq); wd.type = "button";
        wd.addEventListener("click", function () { startCorrection(e, true); });
        li.appendChild(fix); li.appendChild(wd);
      }
      log.appendChild(li);
    });
  }

  function addDef(dl, term, value, cls) {
    var d = el("div");
    d.appendChild(el("dt", null, term));
    d.appendChild(el("dd", cls || null, value));
    dl.appendChild(d);
  }

  function describe(e) {
    if (e.void) return "Reason: " + e.reason;
    var parts = [];
    if (e.month) parts.push(e.month + ": " + e.count + " transactions");
    else parts.push("On " + e.on);
    if (e.outcome) parts.push(e.outcome);
    if (e.reason) parts.push("reason: " + e.reason);
    if (e.days) parts.push(e.days + " days at Rs " + (e.ratePaise / 100) + "/day");
    if (e.hasAmount) parts.push("Rs " + rupees(e.amountPaise));
    if (e.ref) parts.push("ref " + e.ref);
    if (e.note) parts.push(e.note);
    return parts.join(" · ");
  }
  function rupees(paise) {
    var r = Math.floor(paise / 100), p = String(paise % 100).padStart(2, "0"), s = String(r);
    if (s.length > 3) {
      var head = s.slice(0, -3), tail = s.slice(-3);
      s = head.replace(/\B(?=(\d{2})+(?!\d))/g, ",") + "," + tail;
    }
    return s + "." + p;
  }

  /* ---------- the event form ---------- */
  function kindInfo(kind) { return (state.kinds || []).filter(function (k) { return k.kind === kind; })[0]; }
  function renderKinds() {
    var sel = byId("e-kind"), keep = sel.value;
    clear(sel);
    sel.appendChild(option("", "Choose a stage"));
    state.kinds.forEach(function (k) { sel.appendChild(option(k.kind, k.label)); });
    sel.value = keep;
    syncKind();
  }
  function syncKind() {
    var info = kindInfo(byId("e-kind").value) || {};
    var isVoid = correcting && correcting.void;
    // Fields that belonged to the previous stage are cleared, never carried over.
    ["e-outcome", "e-days", "e-amount", "e-month", "e-count"].forEach(function (id) { byId(id).value = ""; });
    var out = byId("e-outcome"); clear(out);
    out.appendChild(option("", "Choose"));
    (info.outcomes ? info.outcomes.split(",") : []).forEach(function (o) { out.appendChild(option(o, o)); });
    byId("f-outcome").hidden = isVoid || !info.outcomes;
    byId("f-days").hidden = isVoid || !info.days;
    byId("f-month").hidden = isVoid || !info.month;
    byId("f-count").hidden = isVoid || !info.month;
    byId("f-amount").hidden = isVoid || !info.amount;
    byId("e-amount-label").textContent = info.amount ? info.amount + " (rupees)" : "Amount";
    byId("e-kind").disabled = !!isVoid;
    byId("e-on").disabled = !!isVoid || !!info.month;
    if (info.month) byId("e-on").value = "";
    byId("e-reason-label").textContent = isVoid ? "Why is this entry being withdrawn?" : "Reason given (for a rejection)";
  }
  byId("e-kind").addEventListener("change", syncKind);
  byId("e-outcome").addEventListener("change", function () { if (this.value === "rejected") byId("e-reason").focus(); });
  function localDay() { // taken now, at the moment of use, never when the page was opened
    var n = new Date();
    return n.getFullYear() + "-" + String(n.getMonth() + 1).padStart(2, "0") + "-" + String(n.getDate()).padStart(2, "0");
  }
  byId("e-today").addEventListener("click", function () { byId("e-on").value = localDay(); });

  function startCorrection(e, isVoid) {
    correcting = { seq: e.seq, void: isVoid };
    byId("e-kind").value = e.kind;
    syncKind();
    if (!isVoid) {
      byId("e-on").value = e.month ? "" : e.on;
      byId("e-outcome").value = e.outcome || "";
      byId("e-days").value = e.days || "";
      byId("e-amount").value = e.hasAmount ? rupees(e.amountPaise) : "";
      byId("e-month").value = e.month || "";
      byId("e-count").value = e.month ? String(e.count) : "";
      byId("e-reason").value = e.reason || "";
      byId("e-ref").value = e.ref || "";
      byId("e-note").value = e.note || "";
    } else {
      byId("e-reason").value = "";
    }
    var c = byId("correcting");
    c.textContent = isVoid ? "Withdrawing entry #" + e.seq + " (" + e.label + "). It stays in the log, struck through." :
      "Correcting entry #" + e.seq + " (" + e.label + "). The original stays in the log, struck through, and this entry takes its place.";
    c.hidden = false;
    byId("e-submit").textContent = isVoid ? "Withdraw entry #" + e.seq : "Save the correction";
    byId("e-cancel").hidden = false;
    byId("record-title").scrollIntoView({ block: "start" });
  }
  function resetEventForm() {
    correcting = null;
    byId("event-form").reset();
    byId("correcting").hidden = true;
    byId("e-submit").textContent = "Add to the log";
    byId("e-cancel").hidden = true;
    if (state) syncKind();
  }
  byId("e-cancel").addEventListener("click", resetEventForm);

  byId("event-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!current) return;
    var body = {
      artisan: current.profile.id, kind: byId("e-kind").value, on: byId("e-on").value, outcome: byId("e-outcome").value,
      reason: byId("e-reason").value, days: byId("e-days").value, amount: byId("e-amount").value, month: byId("e-month").value,
      count: byId("e-count").value, ref: byId("e-ref").value, note: byId("e-note").value,
      supersedes: correcting ? correcting.seq : 0, "void": !!(correcting && correcting.void)
    };
    if (!body.kind && !body["void"]) { fail("Choose what happened."); return; }
    api("POST", "/api/event", body).then(function (saved) {
      resetEventForm();
      return refreshFile().then(function () { flash("Recorded as entry #" + saved.seq + ".", "ok"); });
    }).catch(fail);
  });

  /* ---------- pre-fill sheet ---------- */
  function renderSheet() {
    byId("prefill-empty").hidden = !!current;
    byId("prefill-body").hidden = !current;
    var sheet = byId("sheet"); clear(sheet);
    if (!current) return;
    var p = current.profile, trade = state.trades.filter(function (t) { return t.code === p.trade; })[0];
    sheet.appendChild(el("h3", null, "PM Vishwakarma: details to have ready at the CSC"));
    sheet.appendChild(el("div", "draft", "Working checklist from this tool, not the official form · prepared " + localDay()));
    var dl = el("dl");
    function row(term, value) {
      dl.appendChild(el("dt", null, term));
      dl.appendChild(el("dd", value ? null : "blank", value || "not filled in"));
    }
    row("Name, as on Aadhaar", p.name);
    row("Date of birth", p.dob);
    row("Trade", trade ? trade.label : "");
    row("Village or ward", p.village);
    row("Mobile linked to Aadhaar", p.mobile);
    row("Spouse", p.spouseName);
    row("Ration card number", p.rationCard);
    row("Bank and branch", p.bankName);
    row("IFSC", p.bankIfsc);
    sheet.appendChild(dl);
    sheet.appendChild(el("strong", null, "Bring"));
    var missing = current.pipeline.missing || [];
    var ul = el("ul");
    ["Aadhaar card (biometric authentication at the CSC)", "Mobile number linked to Aadhaar", "Bank account details (passbook)",
      "Ration card, or the family details the CSC will ask for if there is none"].forEach(function (d) {
      var gap = missing.indexOf(d) >= 0;
      ul.appendChild(el("li", gap ? "missing" : null, (gap ? "MISSING: " : "Ready: ") + d));
    });
    sheet.appendChild(ul);
    sheet.appendChild(el("strong", null, "Pre-check"));
    sheet.appendChild(el("p", null, current.eligibility.headline));
    sheet.appendChild(el("p", null, "Ask at the counter that registration is still open. Registration through a CSC is free of charge."));
  }
  byId("print-sheet").addEventListener("click", function () { renderSheet(); window.print(); });

  /* ---------- scheme figures ---------- */
  function figureValue(fig, params) {
    var v = params[fig.key];
    return fig.unit === "paise" ? rupees(v) : String(v);
  }
  function renderFigures() {
    var box = byId("figures"); clear(box);
    state.figures.forEach(function (fig) {
      var row = el("div", "fig");
      var left = el("div");
      var label = el("label", "lab", fig.label + (fig.unit === "paise" ? " (rupees)" : " (" + fig.unit + ")"));
      label.htmlFor = "fig-" + fig.key;
      left.appendChild(label);
      left.appendChild(el("div", "src", (fig.basis === "official" ? "Official: " : fig.basis === "bank-stated" ? "Bank-stated, not official: " : "This tool's own convention, no official figure") +
        (fig.source || "") + (fig.source ? " · read " + fig.checked : "") + (fig.note ? " · " + fig.note : "")));
      if (state.params[fig.key] !== state.defaults[fig.key]) {
        left.appendChild(el("div", "changed", "Changed by you from the published " + figureValue(fig, state.defaults) + ". Keep the order that changed it."));
      }
      row.appendChild(left);
      // Filled without grouping commas, because readFigure refuses a comma: a grouped value could never be saved.
      var inp = el("input"); inp.id = "fig-" + fig.key; inp.value = figureValue(fig, state.params).replace(/,/g, "");
      inp.inputMode = fig.unit === "paise" ? "decimal" : "numeric"; inp.autocomplete = "off";
      var wrap = el("div", "inp"); wrap.appendChild(inp);
      row.appendChild(wrap);
      box.appendChild(row);
    });
  }
  function readFigure(fig) {
    var raw = byId("fig-" + fig.key).value.trim();
    if (fig.unit === "paise") {
      // Figures are typed plain: digits, optionally a point and paise. A comma is refused, not stripped.
      var m = /^(\d{1,11})(?:\.(\d{1,2}))?$/.exec(raw);
      if (!m) throw new Error(fig.label + ": \"" + raw + "\" is not an amount. Type digits only, e.g. 15000 or 500.50, with no comma.");
      return parseInt(m[1], 10) * 100 + (m[2] ? parseInt((m[2] + "0").slice(0, 2), 10) : 0);
    }
    if (!/^\d{1,6}$/.test(raw)) throw new Error(fig.label + ": \"" + raw + "\" is not a whole number.");
    return parseInt(raw, 10);
  }
  byId("figures-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var params = {};
    try { state.figures.forEach(function (fig) { params[fig.key] = readFigure(fig); }); } catch (e) { fail(e); return; }
    api("PUT", "/api/params", params).then(function () { return refreshFile(); })
      .then(function () { flash("Figures saved. Entries already in the log keep the figures they were recorded with.", "ok"); }).catch(fail);
  });
  byId("figures-reset").addEventListener("click", function () {
    if (!window.confirm("Put back every figure as published?")) return;
    api("PUT", "/api/params", state.defaults).then(function () { return refreshFile(); })
      .then(function () { flash("Published figures restored.", "ok"); }).catch(fail);
  });

  /* ---------- start ---------- */
  fillProfile(null);
  reload().then(function () { renderFile(); renderSheet(); }).catch(function (err) {
    fail(new Error("Could not load the register: " + err.message));
  });
})();
