package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// Stream implements the SSE live feed. Every change is sent with the change
// sequence as `id:` and the change type as `event:` so browsers can reconnect
// using Last-Event-ID. STATS is pushed on connect and every 10 seconds.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := h.svc.GetJob(r.Context(), jobID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, httpx.ErrInternal(fmt.Errorf("streaming is not supported by this server")))
		return
	}

	after := parseInt64(r.URL.Query().Get("after_seq"), 0)
	if v := parseInt64(r.Header.Get("Last-Event-ID"), 0); v > after {
		after = v
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	writeEvent := func(id, event string, payload any) bool {
		data, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if id != "" {
			if _, err := fmt.Fprintf(w, "id: %s\n", id); err != nil {
				return false
			}
		}
		if event != "" {
			if _, err := fmt.Fprintf(w, "event: %s\n", event); err != nil {
				return false
			}
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	sendStats := func() bool {
		stats, err := h.svc.JobStats(r.Context(), jobID)
		if err != nil {
			return true // keep the stream alive; the next tick retries
		}
		top := make([]string, 0, len(stats.Top))
		for _, row := range stats.Top {
			top = append(top, row.ApplicationID)
		}
		return writeEvent("", "STATS", map[string]any{
			"job_id":      jobID,
			"queued":      stats.Applications["queued"],
			"scored":      stats.Applications["scored"],
			"knocked_out": stats.KnockedOut,
			"top":         top,
		})
	}

	if !sendStats() {
		return
	}

	ctx := r.Context()
	flushChanges := func() bool {
		page, err := h.svc.Changes(ctx, jobID, after, 100)
		if err != nil {
			return true
		}
		for _, change := range page.Changes {
			if change.Seq <= after {
				continue
			}
			if !writeEvent(strconv.FormatInt(change.Seq, 10), change.Type, changeEnvelope(jobID, change)) {
				return false
			}
			after = change.Seq
		}
		return true
	}

	if !flushChanges() {
		return
	}

	changesTicker := time.NewTicker(time.Second)
	statsTicker := time.NewTicker(10 * time.Second)
	pingTicker := time.NewTicker(15 * time.Second)
	defer changesTicker.Stop()
	defer statsTicker.Stop()
	defer pingTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-changesTicker.C:
			if !flushChanges() {
				return
			}
		case <-statsTicker.C:
			if !sendStats() {
				return
			}
		case <-pingTicker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func changeEnvelope(jobID int64, change models.Change) map[string]any {
	payload := change.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	return map[string]any{
		"seq":     change.Seq,
		"type":    change.Type,
		"job_id":  jobID,
		"payload": payload,
		"ts":      change.TS.UTC().Format(time.RFC3339Nano),
	}
}

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width, initial-scale=1"/>
<title>Smart Hiring · Live Dashboard</title>
<style>
  :root{--bg:#0b1120;--panel:#111c34;--text:#e6edf7;--muted:#8aa0c0;--accent:#4f9cff;--ok:#3ecf8e;--warn:#f5a524;--bad:#f2555a}
  *{box-sizing:border-box}
  body{margin:0;font:14px/1.5 system-ui,Segoe UI,Roboto,sans-serif;background:radial-gradient(1200px 600px at 20% -10%,#16304f,transparent),var(--bg);color:var(--text);min-height:100vh}
  header{display:flex;align-items:center;gap:14px;padding:20px 28px;border-bottom:1px solid #1e2d4a}
  h1{font-size:18px;margin:0}
  .pill{padding:4px 10px;border-radius:999px;background:#16223c;color:var(--muted);font-size:12px;border:1px solid #223657}
  .dot{width:8px;height:8px;border-radius:50%;background:var(--warn);display:inline-block;margin-right:6px}
  .dot.on{background:var(--ok);box-shadow:0 0 12px var(--ok)}
  main{padding:24px 28px;max-width:1200px;margin:0 auto}
  .cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:14px;margin-bottom:18px}
  .card{background:var(--panel);border:1px solid #1e2d4a;border-radius:14px;padding:14px 16px}
  .card .k{color:var(--muted);font-size:12px;text-transform:uppercase;letter-spacing:.08em}
  .card .v{font-size:26px;font-weight:650;margin-top:4px}
  .panel{background:var(--panel);border:1px solid #1e2d4a;border-radius:14px;overflow:hidden}
  .panel h2{margin:0;padding:14px 18px;font-size:14px;color:var(--muted);border-bottom:1px solid #1e2d4a;text-transform:uppercase;letter-spacing:.08em}
  table{width:100%;border-collapse:collapse}
  th,td{padding:10px 18px;text-align:left;border-bottom:1px solid #17233c}
  th{font-size:11px;color:var(--muted);text-transform:uppercase;letter-spacing:.08em}
  tr:last-child td{border-bottom:0}
  .rank{color:var(--muted);width:56px}
  .score{font-variant-numeric:tabular-nums;font-weight:650}
  .bar{height:6px;border-radius:999px;background:#1b2a46;overflow:hidden;min-width:120px}
  .bar>i{display:block;height:100%;background:linear-gradient(90deg,#4f9cff,#7dd3fc)}
  .skills{color:var(--muted);font-size:12px}
  .ko{color:var(--bad)}
  footer{color:var(--muted);font-size:12px;padding:18px 28px;text-align:center}
</style>
</head>
<body>
<header>
  <h1>Smart Hiring · Job <span id="job">—</span></h1>
  <span class="pill"><span class="dot" id="dot"></span><span id="live">connecting…</span></span>
  <span class="pill" id="updated">—</span>
</header>
<main>
  <section class="cards">
    <div class="card"><div class="k">Displayed</div><div class="v" id="total">0</div></div>
    <div class="card"><div class="k">Scored</div><div class="v" id="scored">0</div></div>
    <div class="card"><div class="k">Queued</div><div class="v" id="queued">0</div></div>
    <div class="card"><div class="k">Knocked out</div><div class="v ko" id="knocked">0</div></div>
  </section>
  <section class="panel">
    <h2>Live Leaderboard</h2>
    <table>
      <thead><tr><th>#</th><th>Candidate</th><th>Score</th><th>Skills</th><th>Decision</th></tr></thead>
      <tbody id="rows"><tr><td colspan="5" style="color:var(--muted)">Waiting for scores…</td></tr></tbody>
    </table>
  </section>
</main>
<footer>SSE stream · /api/v1/jobs/<span id="job2">—</span>/stream</footer>
<script>
(function(){
  const jobId = "{{JOB_ID}}";
  document.getElementById("job").textContent = jobId;
  document.getElementById("job2").textContent = jobId;
  const rows = document.getElementById("rows");
  let board = [];
  let blind = false;

  function fmt(n){ return (n===null||n===undefined) ? "—" : Number(n).toFixed(1); }
  function render(){
    if (!board.length){ rows.innerHTML = '<tr><td colspan="5" style="color:var(--muted)">Waiting for scores…</td></tr>'; return; }
    rows.innerHTML = board.map(function(it){
      const name = it.name || (blind ? "Candidate " + it.application_id.slice(-6) : it.application_id);
      const skills = (it.matched_skills||[]).slice(0,5).map(function(s){return '<span class="skills">'+s+'</span>';}).join(" · ");
      const miss = (it.missing_skills||[]).slice(0,3).join(", ");
      return '<tr>'+
        '<td class="rank">'+it.rank+'</td>'+
        '<td><div>'+name+(it.knocked_out?' <span class="ko">KO</span>':'')+'</div>'+
        '<div class="skills">'+(miss?'missing: '+miss:'&nbsp;')+'</div></td>'+
        '<td style="width:160px"><div class="score">'+fmt(it.score)+'</div><div class="bar"><i style="width:'+Math.max(0,Math.min(100,it.score))+'%"></i></div></td>'+
        '<td>'+skills+'</td>'+
        '<td>'+it.decision+'</td></tr>';
    }).join("");
  }

  async function refresh(){
    try {
      const res = await fetch('/api/v1/jobs/'+jobId+'/leaderboard?limit=25');
      if (!res.ok) return;
      const data = await res.json();
      board = data.items || [];
      blind = !!data.blind_review;
      render();
      document.getElementById("total").textContent = data.total || 0;
      document.getElementById("updated").textContent = "updated " + new Date().toLocaleTimeString();
    } catch(e) {}
  }

  function connect(){
    const dot = document.getElementById("dot");
    const live = document.getElementById("live");
    const es = new EventSource('/api/v1/jobs/'+jobId+'/stream');
    es.onopen = function(){ dot.classList.add("on"); live.textContent = "live"; };
    es.onerror = function(){ dot.classList.remove("on"); live.textContent = "reconnecting…"; };
    function stats(e){
      try {
        const s = JSON.parse(e.data);
        document.getElementById("scored").textContent = s.scored || 0;
        document.getElementById("queued").textContent = s.queued || 0;
        document.getElementById("knocked").textContent = s.knocked_out || 0;
      } catch(err) {}
    }
    ["STATS","APPLICATION_SCORED","TOP_CHANGED","DECISION_CHANGED","JOB_UPDATED","RESCORE_COMPLETED","JOB_CLOSED"].forEach(function(name){
      es.addEventListener(name, function(e){ if(name==="STATS"){stats(e);} else {refresh();} });
    });
  }

  refresh();
  connect();
  setInterval(refresh, 5000);
})();
</script>
</body>
</html>`

// Dashboard serves the dependency-free live dashboard.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(replaceJobID(dashboardHTML, jobID)))
}

func replaceJobID(page string, jobID int64) string {
	id := strconv.FormatInt(jobID, 10)
	out := make([]byte, 0, len(page))
	for i := 0; i < len(page); {
		if len(page)-i >= len("{{JOB_ID}}") && page[i:i+len("{{JOB_ID}}")] == "{{JOB_ID}}" {
			out = append(out, id...)
			i += len("{{JOB_ID}}")
			continue
		}
		out = append(out, page[i])
		i++
	}
	return string(out)
}
