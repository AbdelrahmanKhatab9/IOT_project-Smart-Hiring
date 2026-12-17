#!/usr/bin/env python3
"""High-scale ingestion benchmark for the Smart Hiring API.

Submits thousands of applications with a thread pool, prints progress once a
second, tracks latency percentiles and watches the per-job backlog (queued
applications) through /jobs/{id}/stats. It does not poll individual applications
unless --verify is given.

Examples:
    python scripts/load_test.py --count 5000 --concurrency 100
    python scripts/load_test.py --job-id 3001 --create-job --count 10000 --concurrency 200
    python scripts/load_test.py --verify --count 1000
    python scripts/load_test.py --wait --timeout 180 --report reports/load.json
"""

import argparse
import http.client
import json
import math
import random
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid
from concurrent.futures import ThreadPoolExecutor, as_completed
from urllib.parse import quote, urlparse

FIRST_NAMES = [
    "Nour", "Sara", "Omar", "Mona", "Youssef", "Lina", "Karim", "Hana",
    "Tarek", "Dina", "Ahmed", "Mariam", "Ali", "Salma", "Hassan", "Farah",
    "Ziad", "Aya", "Khaled", "Rania", "Adam", "Leila", "Mahmoud", "Jasmine",
]

LAST_NAMES = [
    "Adel", "Ali", "Hassan", "Fathy", "Ibrahim", "Samir", "Mostafa",
    "Youssef", "Nabil", "Khaled", "Farouk", "Mahmoud", "Nasser", "Saleh",
]

EXTRA_SKILLS = [
    "docker", "kubernetes", "grpc", "postgresql", "redis", "kafka", "go",
    "python", "typescript", "react", "node.js", "terraform", "aws", "linux",
]

EDUCATIONS = ["HIGH_SCHOOL", "BACHELOR", "BACHELOR", "BACHELOR", "MASTER", "PHD"]


class TransportError(Exception):
    pass


class HttpError(Exception):
    def __init__(self, status, code, message):
        Exception.__init__(self, message)
        self.status = status
        self.code = code
        self.message = message

    def __str__(self):
        return "HTTP %s %s: %s" % (self.status, self.code or "ERROR", self.message)


_THREAD_LOCAL = threading.local()


def _pooled_http_request(url, method, data, headers, timeout):
    parsed = urlparse(url)
    if parsed.scheme != "http" or not parsed.netloc:
        return None
    target = parsed.path or "/"
    if parsed.query:
        target = "%s?%s" % (target, parsed.query)
    conns = getattr(_THREAD_LOCAL, "conns", None)
    if conns is None:
        conns = {}
        _THREAD_LOCAL.conns = conns
    key = (parsed.netloc, timeout)
    last_exc = None
    for attempt in range(2):
        conn = conns.get(key)
        if conn is None:
            conn = http.client.HTTPConnection(parsed.netloc, timeout=timeout)
            conns[key] = conn
        try:
            conn.request(method, target, body=data, headers=headers)
            resp = conn.getresponse()
            raw = resp.read()
            return resp.status, raw
        except (http.client.HTTPException, ConnectionError, OSError) as exc:
            last_exc = exc
            conns.pop(key, None)
            try:
                conn.close()
            except Exception:
                pass
            if attempt == 0 and isinstance(exc, (http.client.RemoteDisconnected, ConnectionResetError, BrokenPipeError)):
                continue
            raise TransportError(str(exc))
    raise TransportError(str(last_exc))


def request_json(base, method, path, payload=None, timeout=30, api_key=None):
    url = base.rstrip("/") + path
    data = None
    headers = {"Accept": "application/json", "Connection": "keep-alive"}
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    if api_key:
        headers["X-API-Key"] = api_key
    pooled = _pooled_http_request(url, method, data, headers, timeout)
    if pooled is not None:
        status, raw = pooled
    else:
        request = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                status = response.getcode()
                raw = response.read()
        except urllib.error.HTTPError as exc:
            status = exc.code
            try:
                raw = exc.read()
            except Exception:
                raw = b""
        except (urllib.error.URLError, TimeoutError, ConnectionError, OSError) as exc:
            raise TransportError(str(exc))
    body = None
    if raw:
        try:
            body = json.loads(raw.decode("utf-8", "replace"))
        except ValueError:
            body = None
    if status >= 400:
        code = None
        message = "HTTP %s" % status
        if isinstance(body, dict) and isinstance(body.get("error"), dict):
            code = body["error"].get("code")
            message = body["error"].get("message") or message
        elif raw:
            message = raw.decode("utf-8", "replace")[:200]
        raise HttpError(status, code, message)
    return status, body


def percentile(values, pct):
    if not values:
        return 0.0
    ordered = sorted(values)
    index = int(math.ceil((pct / 100.0) * len(ordered))) - 1
    index = max(0, min(index, len(ordered) - 1))
    return ordered[index]


def print_table(headers, rows):
    widths = [len(header) for header in headers]
    for row in rows:
        for index, value in enumerate(row):
            widths[index] = max(widths[index], len(str(value)))
    print("  ".join(str(header).ljust(widths[i]) for i, header in enumerate(headers)))
    print("  ".join("-" * width for width in widths))
    for row in rows:
        print("  ".join(str(value).ljust(widths[i]) for i, value in enumerate(row)))


def build_payloads(count, job_id, job, run_token, seed):
    rng = random.Random(seed)
    requirements = job.get("requirements", {}).get("required_skills", [])
    required_names = []
    for item in requirements:
        name = item.get("name") if isinstance(item, dict) else item
        if name:
            required_names.append(str(name))
    if not required_names:
        required_names = ["go", "kafka", "redis", "postgresql"]
    nice = job.get("requirements", {}).get("nice_to_have_skills", [])
    description = job.get("description", "distributed backend systems")
    payloads = []
    for index in range(count):
        first = rng.choice(FIRST_NAMES)
        last = rng.choice(LAST_NAMES)
        name = "%s %s" % (first, last)
        email = "load.%s.%s.%s.%05d@example.com" % (
            run_token,
            first.lower(),
            last.lower(),
            index,
        )
        skills = []
        for skill in required_names:
            if rng.random() < 0.7:
                skills.append(skill)
        for skill in nice:
            if rng.random() < 0.3:
                skills.append(str(skill))
        skills.extend(rng.sample(EXTRA_SKILLS, rng.randint(0, 2)))
        if not skills:
            skills = ["go"]
        years = rng.choice([1, 2, 3, 3, 4, 5, 5, 6, 8, 10])
        education = rng.choice(EDUCATIONS)
        cv_text = (
            "%s is a backend engineer with %d years of experience. Skills: %s. "
            "Built event pipelines, Redis caches and PostgreSQL services. %s"
            % (name, years, ", ".join(skills), description)
        )
        payloads.append(
            {
                "application_id": "load-%d-%s-%06d" % (job_id, run_token, index),
                "name": name,
                "email": email,
                "phone": "+2011%08d" % (index % 100000000),
                "location": "Cairo",
                "skills": skills,
                "years_experience": years,
                "education": education,
                "cv_text": cv_text,
            }
        )
    return payloads


def ensure_job(base, job_id, api_key, create_job):
    try:
        status, job = request_json(base, "GET", "/jobs/%d" % job_id, timeout=15, api_key=api_key)
        return job
    except HttpError as exc:
        if exc.status != 404:
            raise
    body = {
        "job_id": job_id,
        "title": "Load Test Backend Engineer",
        "description": (
            "High-throughput event pipelines with Go, Kafka, Redis and PostgreSQL. "
            "Distributed systems, reliability and low-latency APIs."
        ),
        "location": "Cairo",
        "remote": True,
        "required_skills": [
            {"name": "go", "weight": 5, "must_have": True},
            {"name": "kafka", "weight": 3},
            {"name": "redis", "weight": 2},
            {"name": "postgresql", "weight": 2},
        ],
        "nice_to_have_skills": ["docker", "kubernetes"],
        "min_years_experience": 3,
        "min_education": "BACHELOR",
        "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
        "top_n": 10,
    }
    try:
        request_json(base, "POST", "/jobs", body, timeout=15, api_key=api_key)
    except HttpError as exc:
        if exc.status != 409:
            raise
    status, job = request_json(base, "GET", "/jobs/%d" % job_id, timeout=15, api_key=api_key)
    return job


def job_stats(base, job_id, api_key, timeout=10):
    status, body = request_json(
        base, "GET", "/jobs/%d/stats" % job_id, timeout=timeout, api_key=api_key
    )
    return body if isinstance(body, dict) else {}


class SharedState(object):
    def __init__(self):
        self.lock = threading.Lock()
        self.submitted = 0
        self.accepted = 0
        self.duplicates = 0
        self.rejected = 0
        self.errors = 0
        self.latencies = []
        self.outcomes = []
        self.samples = []
        self.last_stats = {}
        self.stop_monitor = threading.Event()

    def record(self, outcome):
        with self.lock:
            self.submitted += 1
            kind = outcome["kind"]
            if kind == "accepted":
                self.accepted += 1
            elif kind == "duplicate":
                self.duplicates += 1
            elif kind == "error":
                self.errors += 1
            else:
                self.rejected += 1
            self.latencies.append(outcome["latency_ms"])
            self.outcomes.append(outcome)


def submit_one(base, job_id, payload, timeout, api_key, state):
    started = time.perf_counter()
    outcome = {
        "app_id": payload.get("application_id"),
        "email": payload.get("email"),
        "kind": "error",
        "status": 0,
        "error": None,
        "latency_ms": 0.0,
    }
    try:
        status, body = request_json(
            base,
            "POST",
            "/jobs/%d/applications" % job_id,
            payload,
            timeout=timeout,
            api_key=api_key,
        )
        outcome["kind"] = "accepted"
        outcome["status"] = status
    except HttpError as exc:
        outcome["status"] = exc.status
        outcome["error"] = exc.code or exc.message
        if exc.status == 409 and exc.code == "DUPLICATE_APPLICATION":
            outcome["kind"] = "duplicate"
        elif exc.status == 409:
            outcome["kind"] = "rejected"
        else:
            outcome["kind"] = "rejected"
    except TransportError as exc:
        outcome["error"] = str(exc)
        outcome["kind"] = "error"
    outcome["latency_ms"] = (time.perf_counter() - started) * 1000.0
    state.record(outcome)


def monitor_loop(base, job_id, api_key, state, started, total):
    previous_queued = None
    previous_time = None
    while not state.stop_monitor.wait(1.0):
        try:
            stats = job_stats(base, job_id, api_key)
        except (HttpError, TransportError):
            continue
        applications = stats.get("applications") or {}
        queued = int(applications.get("queued", 0) or 0)
        scored = int(applications.get("scored", 0) or 0)
        failed = int(applications.get("failed", 0) or 0)
        now = time.time()
        elapsed = max(0.001, now - started)
        with state.lock:
            submitted = state.submitted
            accepted = state.accepted
            duplicates = state.duplicates
            errors = state.errors
            state.last_stats = stats
            state.samples.append(
                {
                    "t": round(elapsed, 2),
                    "queued": queued,
                    "scored": scored,
                    "failed": failed,
                    "total": int(applications.get("total", 0) or 0),
                }
            )
        rate = submitted / elapsed
        growth = ""
        if previous_queued is not None and previous_time is not None:
            delta_t = max(0.001, now - previous_time)
            growth = " backlog %+.1f/s" % ((queued - previous_queued) / delta_t)
        previous_queued = queued
        previous_time = now
        print(
            "[%4.0fs] submitted %d/%d (%.0f/s) accepted=%d dup=%d err=%d | "
            "queued=%d scored=%d failed=%d%s"
            % (
                elapsed,
                submitted,
                total,
                rate,
                accepted,
                duplicates,
                errors,
                queued,
                scored,
                failed,
                growth,
            )
        )
        sys.stdout.flush()


def verify_ids(base, app_ids, api_key, concurrency=50):
    missing = []
    invalid = []
    latencies = []
    states = {"QUEUED": 0, "SCORED": 0, "FAILED": 0, "UNKNOWN": 0}

    def check(app_id):
        started = time.perf_counter()
        try:
            status, body = request_json(
                base,
                "GET",
                "/applications/" + quote(app_id, safe=""),
                timeout=15,
                api_key=api_key,
            )
            elapsed = (time.perf_counter() - started) * 1000.0
            if not isinstance(body, dict):
                return app_id, "invalid", elapsed
            state = body.get("processing_status")
            if state not in states:
                state = "UNKNOWN"
            score = body.get("score")
            if state == "SCORED":
                if not isinstance(score, (int, float)) or score < 0 or score > 100:
                    return app_id, ("invalid", state), elapsed
            return app_id, state, elapsed
        except HttpError as exc:
            elapsed = (time.perf_counter() - started) * 1000.0
            if exc.status == 404:
                return app_id, "missing", elapsed
            return app_id, "error", elapsed
        except TransportError:
            elapsed = (time.perf_counter() - started) * 1000.0
            return app_id, "error", elapsed

    with ThreadPoolExecutor(max_workers=concurrency) as pool:
        futures = [pool.submit(check, app_id) for app_id in app_ids]
        for future in as_completed(futures):
            app_id, result, elapsed = future.result()
            latencies.append(elapsed)
            if result == "missing":
                missing.append(app_id)
            elif result == "error":
                states["UNKNOWN"] += 1
            elif isinstance(result, tuple):
                invalid.append(app_id)
                states[result[1]] = states.get(result[1], 0) + 1
            else:
                states[result] = states.get(result, 0) + 1
    return {
        "checked": len(app_ids),
        "missing": missing,
        "invalid": invalid,
        "states": states,
        "latency_p50_ms": round(percentile(latencies, 50), 2),
        "latency_p95_ms": round(percentile(latencies, 95), 2),
        "latency_p99_ms": round(percentile(latencies, 99), 2),
    }


def wait_for_drain(base, job_id, api_key, state, timeout, baseline_queued):
    deadline = time.time() + timeout
    last_print = 0.0
    while time.time() < deadline:
        if state.stop_monitor.is_set():
            return False
        try:
            stats = job_stats(base, job_id, api_key)
        except (HttpError, TransportError):
            time.sleep(1.0)
            continue
        applications = stats.get("applications") or {}
        queued = int(applications.get("queued", 0) or 0)
        with state.lock:
            state.last_stats = stats
        if time.time() - last_print >= 1.0:
            print(
                "  draining: queued=%d scored=%d failed=%d (baseline queued %d)"
                % (
                    queued,
                    applications.get("scored", 0),
                    applications.get("failed", 0),
                    baseline_queued,
                )
            )
            sys.stdout.flush()
            last_print = time.time()
        if queued <= 0:
            return True
        time.sleep(0.5)
    return False


def write_report(path, report):
    import os

    directory = os.path.dirname(os.path.abspath(path))
    if directory and not os.path.isdir(directory):
        os.makedirs(directory)
    with open(path, "w", encoding="utf-8") as handle:
        json.dump(report, handle, indent=2, sort_keys=True)
        handle.write("\n")


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Ingestion throughput and backlog benchmark for the Smart Hiring API."
    )
    parser.add_argument("--base-url", default="http://localhost:8080/api/v1")
    parser.add_argument("--job-id", type=int, default=2001)
    parser.add_argument("--count", type=int, default=5000)
    parser.add_argument("--concurrency", type=int, default=100)
    parser.add_argument("--create-job", action="store_true")
    parser.add_argument("--skip-wait", action="store_true", help="do not wait for scoring (default)")
    parser.add_argument("--wait", action="store_true", help="wait until the job queue drains")
    parser.add_argument("--verify", action="store_true", help="GET every submitted application")
    parser.add_argument("--api-key", default=None)
    parser.add_argument("--timeout", type=float, default=180.0, help="drain timeout in seconds")
    parser.add_argument("--seed", type=int, default=7)
    parser.add_argument("--report", default=None)
    args = parser.parse_args(argv)

    if args.count < 1:
        parser.error("--count must be >= 1")
    if args.concurrency < 1:
        parser.error("--concurrency must be >= 1")
    if args.wait and args.skip_wait:
        parser.error("--wait and --skip-wait are mutually exclusive")

    base = args.base_url.rstrip("/")
    print("Smart Hiring load test")
    print("  base URL   : %s" % base)
    print("  job        : %s" % args.job_id)
    print("  count      : %d" % args.count)
    print("  concurrency: %d" % args.concurrency)
    print("  mode       : %s" % ("submit + wait" if args.wait else "submit only"))
    print("")

    try:
        job = ensure_job(base, args.job_id, args.api_key, args.create_job)
        baseline = job_stats(base, args.job_id, args.api_key)
    except HttpError as exc:
        sys.stderr.write("Cannot reach job %s: %s\n" % (args.job_id, exc))
        if exc.status == 401:
            sys.stderr.write("The API has AUTH=1; pass --api-key <key>.\n")
        return 2
    except TransportError as exc:
        sys.stderr.write("Cannot reach %s: %s\n" % (base, exc))
        sys.stderr.write("Start the API (scripts/dev.ps1 api) or scripts/mock_server.py.\n")
        return 2
    baseline_apps = baseline.get("applications") or {}
    baseline_queued = int(baseline_apps.get("queued", 0) or 0)
    baseline_scored = int(baseline_apps.get("scored", 0) or 0)
    baseline_failed = int(baseline_apps.get("failed", 0) or 0)
    baseline_total = int(baseline_apps.get("total", 0) or 0)

    run_token = uuid.uuid4().hex[:8]
    payloads = build_payloads(args.count, args.job_id, job, run_token, args.seed)
    state = SharedState()
    started = time.perf_counter()
    monitor = threading.Thread(
        target=monitor_loop,
        args=(base, args.job_id, args.api_key, state, started, args.count),
        name="load-monitor",
    )
    monitor.daemon = True
    monitor.start()

    try:
        with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
            futures = [
                pool.submit(
                    submit_one, base, args.job_id, payload, 30, args.api_key, state
                )
                for payload in payloads
            ]
            for future in as_completed(futures):
                future.result()
    except KeyboardInterrupt:
        state.stop_monitor.set()
        print("\nInterrupted.")
        return 130
    ingestion_seconds = time.perf_counter() - started
    state.stop_monitor.set()
    monitor.join(timeout=2.0)

    with state.lock:
        accepted = state.accepted
        duplicates = state.duplicates
        rejected = state.rejected
        errors = state.errors
        latencies = list(state.latencies)
        outcomes = list(state.outcomes)
        samples = list(state.samples)

    accepted_ids = [item["app_id"] for item in outcomes if item["kind"] == "accepted"]
    drained = True
    if args.wait:
        print("")
        print("Waiting up to %.0f s for the queue to drain..." % args.timeout)
        drained = wait_for_drain(
            base, args.job_id, args.api_key, state, args.timeout, baseline_queued
        )

    final_stats = None
    for attempt in range(3):
        try:
            final_stats = job_stats(base, args.job_id, args.api_key)
            break
        except (HttpError, TransportError):
            time.sleep(0.5)
    if final_stats is None:
        final_stats = {}
    final_apps = final_stats.get("applications") or {}
    final_total = int(final_apps.get("total", 0) or 0)
    final_queued = int(final_apps.get("queued", 0) or 0)
    final_scored = int(final_apps.get("scored", 0) or 0)
    final_failed = int(final_apps.get("failed", 0) or 0)

    accepted_delta = final_total - baseline_total
    lost = max(0, accepted - accepted_delta)
    verify_result = None
    if args.verify:
        print("")
        print("Verifying %d accepted application ids..." % len(accepted_ids))
        verify_result = verify_ids(base, accepted_ids, args.api_key)
        print(
            "  found %d, missing %d, invalid %d"
            % (
                verify_result["checked"] - len(verify_result["missing"]) - len(verify_result["invalid"]),
                len(verify_result["missing"]),
                len(verify_result["invalid"]),
            )
        )

    peak_queued = max([sample["queued"] for sample in samples]) if samples else final_queued
    p50 = percentile(latencies, 50)
    p95 = percentile(latencies, 95)
    p99 = percentile(latencies, 99)
    metrics = {
        "job_id": args.job_id,
        "attempts": args.count,
        "accepted": accepted,
        "duplicates": duplicates,
        "rejected": rejected,
        "errors": errors,
        "ingestion_seconds": round(ingestion_seconds, 3),
        "accepted_per_second": round(accepted / ingestion_seconds, 2) if ingestion_seconds > 0 else 0.0,
        "attempts_per_second": round(args.count / ingestion_seconds, 2) if ingestion_seconds > 0 else 0.0,
        "submit_latency_p50_ms": round(p50, 2),
        "submit_latency_p95_ms": round(p95, 2),
        "submit_latency_p99_ms": round(p99, 2),
        "baseline": {
            "total": baseline_total,
            "queued": baseline_queued,
            "scored": baseline_scored,
            "failed": baseline_failed,
        },
        "final": {
            "total": final_total,
            "queued": final_queued,
            "scored": final_scored,
            "failed": final_failed,
        },
        "accepted_delta": accepted_delta,
        "lost": lost,
        "peak_backlog": peak_queued,
        "backlog_growth_per_second": round(
            (samples[-1]["queued"] - samples[0]["queued"]) / max(0.001, samples[-1]["t"] - samples[0]["t"]), 2
        )
        if len(samples) >= 2
        else 0.0,
        "scored_delta": max(0, final_scored - baseline_scored),
        "wait_mode": bool(args.wait),
        "drained": drained if args.wait else None,
        "verify": verify_result,
        "samples": samples,
    }

    print("")
    print("Results")
    print_table(
        ["Metric", "Value"],
        [
            ("Attempts", metrics["attempts"]),
            ("Accepted", metrics["accepted"]),
            ("Duplicates (409)", metrics["duplicates"]),
            ("Rejected (4xx)", metrics["rejected"]),
            ("Errors (5xx/transport)", metrics["errors"]),
            ("Ingestion time", "%.2f s" % metrics["ingestion_seconds"]),
            ("Accepted per second", "%.1f" % metrics["accepted_per_second"]),
            ("Attempts per second", "%.1f" % metrics["attempts_per_second"]),
            ("Submit p50", "%.2f ms" % metrics["submit_latency_p50_ms"]),
            ("Submit p95", "%.2f ms" % metrics["submit_latency_p95_ms"]),
            ("Submit p99", "%.2f ms" % metrics["submit_latency_p99_ms"]),
            ("Peak backlog (queued)", metrics["peak_backlog"]),
            ("Backlog growth", "%.2f /s" % metrics["backlog_growth_per_second"]),
            ("Job applications (delta)", accepted_delta),
            ("Job scored (delta)", metrics["scored_delta"]),
            ("Lost applications", metrics["lost"]),
            ("Still queued", final_queued),
            ("Worker failed", final_failed),
        ],
    )
    if args.verify:
        print("")
        print("Verification")
        print_table(
            ["Metric", "Value"],
            [
                ("Checked", verify_result["checked"]),
                ("Missing (404)", len(verify_result["missing"])),
                ("Invalid payloads", len(verify_result["invalid"])),
                ("QUEUED", verify_result["states"].get("QUEUED", 0)),
                ("SCORED", verify_result["states"].get("SCORED", 0)),
                ("FAILED", verify_result["states"].get("FAILED", 0)),
                ("Verify p50", "%.2f ms" % verify_result["latency_p50_ms"]),
                ("Verify p95", "%.2f ms" % verify_result["latency_p95_ms"]),
                ("Verify p99", "%.2f ms" % verify_result["latency_p99_ms"]),
            ],
        )

    report = {
        "generated_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "base_url": base,
        "metrics": metrics,
        "accepted_application_ids": accepted_ids,
        "missing_application_ids": verify_result["missing"] if verify_result else [],
    }
    if args.report:
        write_report(args.report, report)
        print("\nReport written to %s" % args.report)

    failed = (
        errors > 0
        or accepted != args.count
        or lost > 0
        or (args.verify and (verify_result["missing"] or verify_result["invalid"]))
    )
    if args.wait and not drained:
        print("\nQueue did not drain within %.0f s." % args.timeout)
    print("\n%s" % ("PASS: ingestion is consistent." if not failed else "FAIL: see metrics above."))
    return 1 if failed else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        sys.exit(130)
