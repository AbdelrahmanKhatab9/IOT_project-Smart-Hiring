#!/usr/bin/env python3
"""Live terminal dashboard for the Smart Hiring API.

Polls the job leaderboard, job stats and global stats every couple of seconds and
renders a ranked table with score bars, decision badges, processing counters and a
score histogram. Optionally consumes the SSE stream for a live event counter.

Examples:
    python scripts/watch.py
    python scripts/watch.py --job-id 2001 --interval 1.5
    python scripts/watch.py --once > snapshot.json
    python scripts/watch.py --no-color --no-sse
"""

import argparse
import json
import os
import sys
import threading
import time
import urllib.error
import urllib.request

CLEAR = "\x1b[2J\x1b[H"

RESET = "\x1b[0m"
BOLD = "\x1b[1m"
DIM = "\x1b[2m"
RED = "\x1b[31m"
GREEN = "\x1b[32m"
YELLOW = "\x1b[33m"
BLUE = "\x1b[34m"
MAGENTA = "\x1b[35m"
CYAN = "\x1b[36m"
GREY = "\x1b[90m"

DECISION_COLORS = {
    "NEW": GREY,
    "SHORTLISTED": GREEN,
    "REJECTED": RED,
    "HIRED": CYAN,
}

SPARK = " .:-=+*#%@"


class DashboardError(Exception):
    pass


def api_url(base, path):
    return base.rstrip("/") + path


def request_json(base, path, timeout=6, api_key=None):
    headers = {"Accept": "application/json"}
    if api_key:
        headers["X-API-Key"] = api_key
    request = urllib.request.Request(api_url(base, path), headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read()
    except urllib.error.HTTPError as exc:
        raw = b""
        try:
            raw = exc.read()
        except Exception:
            pass
        code = None
        message = "HTTP %s" % exc.code
        try:
            body = json.loads(raw.decode("utf-8", "replace"))
            error = body.get("error") if isinstance(body, dict) else None
            if isinstance(error, dict):
                code = error.get("code")
                message = error.get("message") or message
        except ValueError:
            if raw:
                message = raw.decode("utf-8", "replace")[:200]
        if exc.code == 401:
            message = "unauthorized - pass --api-key <key>"
        raise DashboardError("HTTP %s %s: %s" % (exc.code, code or "", message))
    except (urllib.error.URLError, TimeoutError, ConnectionError, OSError) as exc:
        raise DashboardError("connection failed: %s" % exc)
    if not raw:
        return None
    try:
        return json.loads(raw.decode("utf-8", "replace"))
    except ValueError:
        raise DashboardError("API returned a non-JSON response")


def fetch_snapshot(base, job_id, limit, api_key):
    public_job = False
    try:
        job = request_json(base, "/jobs/%d" % job_id, api_key=api_key)
    except DashboardError as exc:
        if "HTTP 401" in str(exc):
            try:
                job = request_json(base, "/jobs/%d/public" % job_id, api_key=api_key)
                public_job = True
            except DashboardError:
                raise exc
        else:
            raise
    leaderboard = request_json(
        base,
        "/jobs/%d/leaderboard?limit=%d" % (job_id, limit),
        api_key=api_key,
    )
    try:
        stats = request_json(base, "/jobs/%d/stats" % job_id, api_key=api_key)
    except DashboardError as exc:
        if "HTTP 401" in str(exc) and public_job:
            stats = None
        else:
            raise
    try:
        global_stats = request_json(base, "/stats", api_key=api_key)
    except DashboardError as exc:
        if "HTTP 401" in str(exc) and public_job:
            global_stats = None
        else:
            raise
    return {
        "job": job,
        "leaderboard": leaderboard,
        "stats": stats,
        "global_stats": global_stats,
        "public_job": public_job,
    }


class Colors(object):
    def __init__(self, enabled):
        self.enabled = enabled

    def wrap(self, code, text):
        if not self.enabled:
            return text
        return code + text + RESET

    def bold(self, text):
        return self.wrap(BOLD, text)

    def dim(self, text):
        return self.wrap(DIM, text)

    def red(self, text):
        return self.wrap(RED, text)

    def green(self, text):
        return self.wrap(GREEN, text)

    def yellow(self, text):
        return self.wrap(YELLOW, text)

    def cyan(self, text):
        return self.wrap(CYAN, text)

    def grey(self, text):
        return self.wrap(GREY, text)

    def decision(self, decision):
        return self.wrap(DECISION_COLORS.get(decision, ""), decision)


def score_bar(score, width=16):
    try:
        value = max(0.0, min(100.0, float(score)))
    except (TypeError, ValueError):
        value = 0.0
    filled = int(round((value / 100.0) * width))
    return "#" * filled + "-" * (width - filled)


def sparkline(histogram):
    if not histogram:
        return ""
    keys = sorted(histogram.keys(), key=lambda key: int(key) if str(key).isdigit() else 0)
    counts = [int(histogram[key] or 0) for key in keys]
    top = max(counts) if counts else 0
    if top <= 0:
        return " " * len(counts)
    chars = []
    for count in counts:
        level = int(round((count / float(top)) * (len(SPARK) - 1)))
        chars.append(SPARK[level])
    return "".join(chars)


def shorten(text, width):
    text = str(text if text is not None else "-")
    if len(text) <= width:
        return text
    if width <= 3:
        return text[:width]
    return text[: width - 3] + "..."


def pad(text, width):
    text = str(text)
    if len(text) >= width:
        return text[:width]
    return text + " " * (width - len(text))


def render(snapshot, colors, state, base, job_id, interval, sse_enabled):
    job = snapshot.get("job") or {}
    board = snapshot.get("leaderboard") or {}
    stats = snapshot.get("stats") or {}
    global_stats = snapshot.get("global_stats") or {}
    applications = stats.get("applications") or {}
    items = board.get("items") or []

    lines = []
    lines.append(
        colors.bold("SMART HIRING LIVE")
        + colors.dim("  |  ")
        + "job %s" % job_id
        + colors.dim("  |  ")
        + str(job.get("title") or "unknown job")
        + colors.dim("  |  ")
        + str(base)
    )
    status = job.get("status", "?")
    status_text = colors.green(status) if status == "OPEN" else colors.red(status)
    counters = [
        status_text,
        "applications %s" % applications.get("total", board.get("total", 0)),
        "scored %s" % applications.get("scored", 0),
        "queued %s" % applications.get("queued", 0),
        "failed %s" % applications.get("failed", 0),
        "knocked out %s" % stats.get("knocked_out", 0),
        "avg %s" % stats.get("average_score", 0.0),
    ]
    lines.append(colors.dim("  |  ").join(counters))
    if global_stats:
        lines.append(
            colors.dim(
                "global: jobs %s open %s applications %s scored %s failed %s uptime %ss"
                % (
                    global_stats.get("jobs", 0),
                    global_stats.get("open_jobs", 0),
                    global_stats.get("applications", 0),
                    global_stats.get("scored", 0),
                    global_stats.get("failed", 0),
                    global_stats.get("uptime_seconds", 0),
                )
            )
        )
    sse_label = "off"
    if sse_enabled:
        with state["lock"]:
            events = state["events"]
            last_type = state["last_type"] or "-"
            connected = state["connected"]
        sse_label = "%s events, last %s%s" % (
            events,
            last_type,
            "" if connected else " (reconnecting)",
        )
    lines.append(
        colors.dim(
            "updated %s  |  SSE %s  |  refresh %.1fs  |  Ctrl+C to quit"
            % (
                board.get("updated_at") or job.get("updated_at") or "-",
                sse_label,
                interval,
            )
        )
    )
    lines.append("")

    header = (
        pad("#", 4)
        + "  "
        + pad("SCORE", 7)
        + "  "
        + pad("BAR", 18)
        + "  "
        + pad("CANDIDATE", 24)
        + pad("DECISION", 13)
        + pad("EXP", 5)
        + pad("EDUCATION", 13)
        + "MISSING SKILLS"
    )
    lines.append(colors.bold(header))
    lines.append(colors.dim("-" * min(120, len(header) + 4)))
    if not items:
        lines.append(colors.grey("  No scored candidates yet. Waiting for the scoring worker..."))
    else:
        for item in items:
            score = item.get("score")
            try:
                score_text = "%6.2f" % float(score)
            except (TypeError, ValueError):
                score_text = "   n/a"
            rank = item.get("rank", "?")
            name = shorten(item.get("name") or item.get("application_id"), 24)
            decision = item.get("decision", "NEW")
            education = item.get("education") or "-"
            years = item.get("years_experience", 0)
            missing = item.get("missing_skills") or []
            missing_text = shorten(", ".join(missing), 28) if missing else colors.grey("-")
            knocked = " " + colors.red("KO") if item.get("knocked_out") else ""
            decision_cell = colors.wrap(
                DECISION_COLORS.get(decision, ""), pad(decision, 13)
            )
            lines.append(
                pad(rank, 4)
                + "  "
                + pad(score_text, 7)
                + "  "
                + score_bar(score, 16)
                + "  "
                + pad(name, 24)
                + decision_cell
                + pad(years, 5)
                + pad(education, 13)
                + missing_text
                + knocked
            )

    skills = stats.get("skills") or {}
    if skills:
        parts = []
        for skill, count in list(skills.items())[:8]:
            parts.append("%s %s" % (skill, count))
        lines.append("")
        lines.append(colors.dim("coverage: ") + "  ".join(parts))

    histogram = stats.get("score_histogram") or {}
    if histogram:
        labels = sorted(
            histogram.keys(), key=lambda key: int(key) if str(key).isdigit() else 0
        )
        spark = sparkline(histogram)
        legend = " ".join("%s:%s" % (key, histogram[key]) for key in labels if histogram[key])
        lines.append(colors.dim("scores 0-100: ") + colors.yellow(spark) + colors.dim("  " + legend))

    top = stats.get("top") or []
    if top:
        top_parts = []
        for entry in top[:5]:
            try:
                top_parts.append("#%s %.1f" % (entry.get("rank"), float(entry.get("score"))))
            except (TypeError, ValueError):
                top_parts.append("#%s" % entry.get("rank"))
        lines.append(colors.dim("top: ") + "  ".join(top_parts))

    lines.append("")
    lines.append(
        colors.dim("dashboard: %s/dashboard/%s" % (base.rsplit("/api/v1", 1)[0], job_id))
    )
    return "\n".join(lines)


def sse_reader(base, job_id, api_key, state, stop_event, stream_url=None):
    url = stream_url
    if not url:
        after_seq = 0
        try:
            changes = request_json(
                base, "/jobs/%d/changes?after_seq=0&limit=1" % job_id, api_key=api_key
            )
            if isinstance(changes, dict):
                after_seq = int(changes.get("last_seq") or 0)
        except DashboardError:
            after_seq = 0
        url = api_url(base, "/jobs/%d/stream?after_seq=%d" % (job_id, after_seq))
    headers = {"Accept": "text/event-stream"}
    if api_key:
        headers["X-API-Key"] = api_key
    while not stop_event.is_set():
        try:
            request = urllib.request.Request(url, headers=headers)
            with urllib.request.urlopen(request, timeout=20) as response:
                with state["lock"]:
                    state["connected"] = True
                event_type = None
                while not stop_event.is_set():
                    raw = response.readline()
                    if not raw:
                        break
                    line = raw.decode("utf-8", "replace").strip()
                    if line.startswith("event:"):
                        event_type = line.split(":", 1)[1].strip()
                    elif line.startswith("data:"):
                        with state["lock"]:
                            state["events"] += 1
                            state["last_type"] = event_type or "MESSAGE"
                with state["lock"]:
                    state["connected"] = False
        except Exception:
            with state["lock"]:
                state["connected"] = False
            if stop_event.is_set():
                return
            time.sleep(2.0)


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Live terminal dashboard for a Smart Hiring job."
    )
    parser.add_argument("--base-url", default="http://localhost:8080/api/v1")
    parser.add_argument("--job-id", type=int, default=2001)
    parser.add_argument("--interval", type=float, default=2.0, help="refresh seconds")
    parser.add_argument("--limit", type=int, default=15, help="leaderboard rows (max 100)")
    parser.add_argument("--no-color", action="store_true", help="disable ANSI colours")
    parser.add_argument("--no-sse", action="store_true", help="disable SSE event counter")
    parser.add_argument(
        "--url",
        default=None,
        help="override the SSE endpoint URL (implies SSE is enabled)",
    )
    parser.add_argument(
        "--once", action="store_true", help="print one JSON snapshot and exit"
    )
    parser.add_argument("--api-key", default=None, help="X-API-Key for recruiter routes")
    args = parser.parse_args(argv)

    if args.interval < 0.2:
        parser.error("--interval must be >= 0.2")
    if args.limit < 1 or args.limit > 100:
        parser.error("--limit must be between 1 and 100")

    base = args.base_url.rstrip("/")
    colors = Colors(not args.no_color)
    sse_enabled = not args.no_sse
    if args.once:
        try:
            snapshot = fetch_snapshot(base, args.job_id, args.limit, args.api_key)
        except DashboardError as exc:
            sys.stderr.write("Snapshot failed: %s\n" % exc)
            return 1
        snapshot["generated_at"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        print(json.dumps(snapshot, indent=2, sort_keys=True))
        return 0

    if colors.enabled and os.name == "nt":
        os.system("")

    state = {
        "lock": threading.Lock(),
        "events": 0,
        "last_type": None,
        "connected": False,
    }
    stop_event = threading.Event()
    thread = None
    if sse_enabled:
        thread = threading.Thread(
            target=sse_reader,
            args=(base, args.job_id, args.api_key, state, stop_event, args.url),
            name="watch-sse",
        )
        thread.daemon = True
        thread.start()

    last_snapshot = None
    last_error = None
    try:
        while True:
            try:
                snapshot = fetch_snapshot(base, args.job_id, args.limit, args.api_key)
                last_snapshot = snapshot
                last_error = None
            except DashboardError as exc:
                last_error = exc
            sys.stdout.write(CLEAR)
            if last_snapshot is not None:
                sys.stdout.write(
                    render(
                        last_snapshot,
                        colors,
                        state,
                        base,
                        args.job_id,
                        args.interval,
                        sse_enabled,
                    )
                )
                sys.stdout.write("\n")
                if last_error is not None:
                    sys.stdout.write(
                        colors.yellow(
                            "\nLast refresh failed: %s; showing previous data.\n"
                            % last_error
                        )
                    )
            else:
                sys.stdout.write(colors.bold("SMART HIRING LIVE") + "\n\n")
                sys.stdout.write(colors.red("Backend unavailable\n"))
                sys.stdout.write("  base : %s\n" % base)
                sys.stdout.write("  error: %s\n" % last_error)
                sys.stdout.write(
                    "\n  Is the API running? Try: scripts/dev.ps1 api\n"
                    "  Or use the mock:       python scripts/mock_server.py\n"
                    "  Retrying every %.1fs. Ctrl+C to quit.\n" % args.interval
                )
            sys.stdout.flush()
            time.sleep(args.interval)
    except KeyboardInterrupt:
        pass
    finally:
        stop_event.set()
        if thread is not None:
            thread.join(timeout=1.0)
        sys.stdout.write("\n")
        sys.stdout.write(colors.dim("Dashboard closed.\n"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
