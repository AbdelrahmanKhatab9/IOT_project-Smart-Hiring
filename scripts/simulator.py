#!/usr/bin/env python3
"""Load and behaviour simulator for the Smart Hiring API v1.

Generates realistic candidates, submits them concurrently, waits for the scoring
worker, then validates the results against the contract (scores, leaderboard
ordering, zero application loss and duplicate-email rejection).

Standard library only. Examples:
    python scripts/simulator.py --check
    python scripts/simulator.py --count 500 --concurrency 40 --check
    python scripts/simulator.py --job-id 3001 --create-job --batch --check
    python scripts/simulator.py --data scripts/sample_data/candidates.json --check
    python scripts/simulator.py --report reports/sim.json
"""

import argparse
import http.client
import json
import math
import os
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
    "Mostafa", "Nadia", "Rami", "Yasmin", "Hesham", "Reem",
]

LAST_NAMES = [
    "Adel", "Ali", "Hassan", "Fathy", "Ibrahim", "Samir", "Mostafa",
    "Youssef", "Nabil", "Khaled", "Farouk", "Mahmoud", "Nasser", "Saleh",
    "Kamel", "Rizk", "Haddad", "Mansour", "Aziz", "Fahmy", "Ghoneim",
    "Shawky", "Tawfik", "Sultan",
]

CITIES = ["Cairo", "Giza", "Alexandria", "Remote - Egypt", "Dubai", "Riyadh"]

EXTRA_SKILLS = [
    "docker", "kubernetes", "grpc", "elasticsearch", "terraform", "aws",
    "gcp", "mongodb", "rabbitmq", "python", "java", "typescript", "react",
    "node.js", "graphql", "ci/cd", "prometheus", "grafana", "helm", "linux",
]

EDUCATIONS = ["NONE", "HIGH_SCHOOL", "BACHELOR", "BACHELOR", "BACHELOR", "MASTER", "MASTER", "PHD"]

CV_TEMPLATES = [
    (
        "{name} is a backend engineer based in {city} with {years} years of experience "
        "designing distributed services and event-driven systems. Core stack: {skills}. "
        "Delivered high-throughput Kafka pipelines, Redis caching layers and PostgreSQL data "
        "models, and owns services end to end from design to production on-call."
    ),
    (
        "{name} has spent {years} years building reliable platforms in {city}. "
        "Daily tools include {skills}. Worked on low-latency APIs, event streaming, "
        "observability and data consistency, and mentored junior engineers through reviews."
    ),
    (
        "{name}, {city}. {years} years of hands-on engineering. Specialises in {skills}. "
        "Led migrations, tuned database queries, introduced Kubernetes deployments, and "
        "improved p99 latency for customer-facing services while keeping delivery predictable."
    ),
    (
        "{name} is a software engineer with {years} years of experience and a {education} "
        "degree. Strong background in {skills}. Built data-intensive backend services, "
        "wrote design documents, and collaborated with product and infrastructure teams."
    ),
]


class TransportError(Exception):
    pass


class HttpError(Exception):
    def __init__(self, status, code, message, details=None):
        Exception.__init__(self, message)
        self.status = status
        self.code = code
        self.message = message
        self.details = details or []

    def __str__(self):
        return "HTTP %s %s: %s" % (self.status, self.code or "ERROR", self.message)


def api_url(base, path):
    return base.rstrip("/") + path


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
    url = api_url(base, path)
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
        message = "request failed with HTTP %s" % status
        details = []
        if isinstance(body, dict) and isinstance(body.get("error"), dict):
            error = body["error"]
            code = error.get("code")
            message = error.get("message") or message
            details = error.get("details") or []
        elif raw:
            message = raw.decode("utf-8", "replace")[:300]
        raise HttpError(status, code, message, details)
    return status, body


def percentile(values, pct):
    if not values:
        return 0.0
    ordered = sorted(values)
    index = int(math.ceil((pct / 100.0) * len(ordered))) - 1
    if index < 0:
        index = 0
    if index >= len(ordered):
        index = len(ordered) - 1
    return ordered[index]


def slugify(text):
    cleaned = "".join(ch.lower() if ch.isalnum() else "." for ch in text)
    while ".." in cleaned:
        cleaned = cleaned.replace("..", ".")
    return cleaned.strip(".")


def make_cv_text(rng, name, city, years, skills, education, description):
    template = rng.choice(CV_TEMPLATES)
    text = template.format(
        name=name,
        city=city,
        years=max(1, int(round(years))),
        skills=", ".join(skills),
        education=education.replace("_", " ").title(),
    )
    paragraphs = [
        text,
        "Selected projects: real-time ingestion service processing millions of events per day; "
        "PostgreSQL schema redesign and Redis cache with strict consistency guarantees; "
        "Kubernetes rollout with health checks and dashboards.",
        "Keywords: " + (description or "backend engineering, distributed systems") + ".",
    ]
    return "\n\n".join(paragraphs)


def load_cv_files(cv_dir):
    if not cv_dir:
        return []
    if not os.path.isdir(cv_dir):
        raise SystemExit("--cv-dir %s does not exist" % cv_dir)
    texts = []
    for name in sorted(os.listdir(cv_dir)):
        if not name.lower().endswith(".txt"):
            continue
        path = os.path.join(cv_dir, name)
        try:
            with open(path, "r", encoding="utf-8", errors="replace") as handle:
                content = handle.read().strip()
        except OSError as exc:
            sys.stderr.write("warning: cannot read %s: %s\n" % (path, exc))
            continue
        if content:
            texts.append(content)
    return texts


def load_candidates(path):
    if not path:
        return []
    with open(path, "r", encoding="utf-8") as handle:
        data = json.load(handle)
    if isinstance(data, dict):
        for key in ("candidates", "applications", "items"):
            if isinstance(data.get(key), list):
                data = data[key]
                break
    if not isinstance(data, list):
        raise SystemExit("--data must contain a JSON array of candidates")
    seen = set()
    out = []
    for item in data:
        if not isinstance(item, dict):
            continue
        candidate = dict(item)
        email = str(candidate.get("email") or "").strip().lower()
        if not email or "@" not in email:
            continue
        if email in seen:
            local, _, domain = email.partition("@")
            email = "%s+copy%d@%s" % (local, len(out), domain)
        seen.add(email)
        candidate["email"] = email
        candidate.setdefault("name", "Candidate %d" % (len(out) + 1))
        candidate.setdefault("skills", [])
        candidate.setdefault("years_experience", 0)
        candidate.setdefault("education", "BACHELOR")
        candidate.setdefault("cv_text", "")
        out.append(candidate)
    return out


def generate_candidate(rng, index, required_skills, nice_skills, description, used_emails, cv_files):
    first = rng.choice(FIRST_NAMES)
    last = rng.choice(LAST_NAMES)
    name = "%s %s" % (first, last)
    base_email = "%s.%s@example.com" % (slugify(first), slugify(last))
    email = base_email
    counter = 1
    while email in used_emails:
        counter += 1
        email = "%s.%s%d@example.com" % (slugify(first), slugify(last), counter)
    used_emails.add(email)

    skills = []
    seen = set()
    for item in required_skills:
        skill = str(item.get("name") if isinstance(item, dict) else item).strip()
        if not skill:
            continue
        key = skill.lower()
        if key in seen:
            continue
        must = bool(item.get("must_have")) if isinstance(item, dict) else False
        chance = 0.88 if must else 0.6
        if rng.random() < chance:
            skills.append(skill)
            seen.add(key)
    for skill in nice_skills:
        key = str(skill).strip().lower()
        if key and key not in seen and rng.random() < 0.35:
            skills.append(str(skill).strip())
            seen.add(key)
    extras = EXTRA_SKILLS[:]
    rng.shuffle(extras)
    for skill in extras[: rng.randint(0, 3)]:
        if skill.lower() not in seen:
            skills.append(skill)
            seen.add(skill.lower())
    if not skills:
        skills = ["go"]

    years = rng.choice([0, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 7, 8, 10, 12])
    education = rng.choice(EDUCATIONS)
    city = rng.choice(CITIES)
    phone = "+2010%08d" % rng.randint(0, 99999999)
    cv_text = rng.choice(cv_files) if cv_files else ""
    if not cv_text:
        cv_text = make_cv_text(rng, name, city, years, skills, education, description)
    elif name not in cv_text and rng.random() < 0.3:
        cv_text = "Candidate: %s\n\n%s" % (name, cv_text)
    return {
        "name": name,
        "email": email,
        "phone": phone,
        "location": city,
        "skills": skills,
        "years_experience": years,
        "education": education,
        "cv_text": cv_text,
        "_index": index,
    }


def build_candidates(args, job, rng):
    required = job.get("requirements", {}).get("required_skills", [])
    nice = job.get("requirements", {}).get("nice_to_have_skills", [])
    if not required:
        required = [{"name": "go", "weight": 5, "must_have": True}]
    description = job.get("description", "")
    cv_files = load_cv_files(args.cv_dir)
    data_candidates = load_candidates(args.data)
    used_emails = set()
    candidates = []
    count = args.count
    for index in range(count):
        if index < len(data_candidates):
            candidate = dict(data_candidates[index])
            email = candidate["email"]
            if email in used_emails:
                local, _, domain = email.partition("@")
                email = "%s+dup%d@%s" % (local, index, domain)
                candidate["email"] = email
            used_emails.add(email)
            candidate["_index"] = index
            if not candidate.get("cv_text") and cv_files:
                candidate["cv_text"] = rng.choice(cv_files)
            candidates.append(candidate)
        else:
            candidates.append(
                generate_candidate(
                    rng, index, required, nice, description, used_emails, cv_files
                )
            )

    duplicate_count = int(round(count * max(0.0, min(1.0, args.dup_rate))))
    if duplicate_count > 0 and count > 1:
        duplicate_count = min(duplicate_count, max(0, count - 1))
        first_duplicate = count - duplicate_count
        originals = candidates[:first_duplicate]
        for offset in range(duplicate_count):
            source = originals[rng.randrange(len(originals))]
            clone = dict(source)
            clone["app_id"] = None
            clone["_is_duplicate"] = True
            clone["_duplicate_of"] = source["email"]
            clone["_index"] = first_duplicate + offset
            candidates[first_duplicate + offset] = clone
    else:
        duplicate_count = 0
    return candidates, duplicate_count


def ensure_job(args, base):
    try:
        status, job = request_json(
            base, "GET", "/jobs/%d" % args.job_id, timeout=15, api_key=args.api_key
        )
        return job
    except HttpError as exc:
        if exc.status != 404:
            raise
    body = {
        "job_id": args.job_id,
        "title": "Senior Backend Engineer",
        "description": (
            "Build high-throughput event pipelines with Go, Kafka, Redis and PostgreSQL. "
            "Design event-driven services, reliable data flows and low-latency APIs."
        ),
        "location": "Cairo",
        "remote": True,
        "required_skills": [
            {"name": "go", "weight": 5, "must_have": True},
            {"name": "kafka", "weight": 3, "must_have": False},
            {"name": "redis", "weight": 2, "must_have": False},
            {"name": "postgresql", "weight": 2, "must_have": False},
        ],
        "nice_to_have_skills": ["docker", "kubernetes"],
        "min_years_experience": 3,
        "min_education": "BACHELOR",
        "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
        "top_n": 10,
    }
    try:
        request_json(base, "POST", "/jobs", body, timeout=15, api_key=args.api_key)
    except HttpError as exc:
        if exc.status != 409:
            raise
    status, job = request_json(
        base, "GET", "/jobs/%d" % args.job_id, timeout=15, api_key=args.api_key
    )
    return job


def candidate_payload(candidate, job_id, index, run_token):
    payload = {
        "application_id": "sim-%d-%s-%06d" % (job_id, run_token, index),
        "name": candidate.get("name", "Candidate %d" % index),
        "email": candidate["email"],
        "phone": candidate.get("phone"),
        "location": candidate.get("location"),
        "skills": list(candidate.get("skills") or []),
        "years_experience": candidate.get("years_experience", 0),
        "education": candidate.get("education", "NONE"),
        "cv_text": candidate.get("cv_text") or "",
    }
    return payload


def submit_one(base, job_id, payload, timeout, api_key):
    started = time.perf_counter()
    try:
        status, body = request_json(
            base,
            "POST",
            "/jobs/%d/applications" % job_id,
            payload,
            timeout=timeout,
            api_key=api_key,
        )
        elapsed = (time.perf_counter() - started) * 1000.0
        app_id = None
        if isinstance(body, dict):
            app_id = body.get("application_id")
        app_id = app_id or payload.get("application_id")
        return {
            "kind": "accepted" if 200 <= status < 300 else "rejected",
            "status": status,
            "app_id": app_id,
            "latency_ms": elapsed,
            "error": None,
        }
    except HttpError as exc:
        elapsed = (time.perf_counter() - started) * 1000.0
        if exc.status == 409 and exc.code == "DUPLICATE_APPLICATION":
            kind = "duplicate"
        elif exc.status == 409:
            kind = "conflict"
        else:
            kind = "rejected"
        return {
            "kind": kind,
            "status": exc.status,
            "app_id": payload.get("application_id"),
            "latency_ms": elapsed,
            "error": exc.code or str(exc.status),
        }
    except TransportError as exc:
        elapsed = (time.perf_counter() - started) * 1000.0
        return {
            "kind": "error",
            "status": 0,
            "app_id": payload.get("application_id"),
            "latency_ms": elapsed,
            "error": str(exc),
        }


def submit_batch(base, job_id, payloads, timeout, api_key):
    """Submit payloads in chunks of 500 and return one outcome per payload."""
    outcomes = []
    for start in range(0, len(payloads), 500):
        chunk = payloads[start : start + 500]
        started = time.perf_counter()
        try:
            status, body = request_json(
                base,
                "POST",
                "/jobs/%d/applications/batch" % job_id,
                {"applications": chunk},
                timeout=timeout,
                api_key=api_key,
            )
            elapsed = (time.perf_counter() - started) * 1000.0
            per_item = elapsed / max(1, len(chunk))
            entries = body.get("results") if isinstance(body, dict) else None
            if not isinstance(entries, list):
                entries = []
            by_id = {}
            for entry in entries:
                if isinstance(entry, dict) and entry.get("application_id"):
                    by_id[entry["application_id"]] = entry
            for index, payload in enumerate(chunk):
                entry = by_id.get(payload["application_id"])
                if entry is None and index < len(entries) and isinstance(entries[index], dict):
                    entry = entries[index]
                if entry is None:
                    outcomes.append(
                        {
                            "kind": "accepted",
                            "status": status,
                            "app_id": payload["application_id"],
                            "latency_ms": per_item,
                            "error": None,
                        }
                    )
                    continue
                if entry.get("status") == "accepted":
                    kind = "accepted"
                    error = None
                else:
                    error = entry.get("error") or "REJECTED"
                    if error == "DUPLICATE_APPLICATION":
                        kind = "duplicate"
                    elif error == "CONFLICT":
                        kind = "conflict"
                    else:
                        kind = "rejected"
                outcomes.append(
                    {
                        "kind": kind,
                        "status": status,
                        "app_id": entry.get("application_id") or payload["application_id"],
                        "latency_ms": per_item,
                        "error": error,
                    }
                )
        except HttpError as exc:
            elapsed = (time.perf_counter() - started) * 1000.0
            per_item = elapsed / max(1, len(chunk))
            for payload in chunk:
                if exc.status == 409 and exc.code == "DUPLICATE_APPLICATION":
                    kind = "duplicate"
                elif exc.status == 409:
                    kind = "conflict"
                else:
                    kind = "rejected"
                outcomes.append(
                    {
                        "kind": kind,
                        "status": exc.status,
                        "app_id": payload["application_id"],
                        "latency_ms": per_item,
                        "error": exc.code or str(exc.status),
                    }
                )
        except TransportError as exc:
            elapsed = (time.perf_counter() - started) * 1000.0
            per_item = elapsed / max(1, len(chunk))
            for payload in chunk:
                outcomes.append(
                    {
                        "kind": "error",
                        "status": 0,
                        "app_id": payload["application_id"],
                        "latency_ms": per_item,
                        "error": str(exc),
                    }
                )
    return outcomes


def fetch_application(base, app_id, timeout, api_key):
    path = "/applications/" + quote(app_id, safe="")
    try:
        status, body = request_json(base, "GET", path, timeout=timeout, api_key=api_key)
        return "ok", body
    except HttpError as exc:
        if exc.status == 404:
            return "missing", None
        return "error", exc
    except TransportError as exc:
        return "error", exc


def poll_applications(base, app_ids, timeout, api_key):
    pending = set(app_ids)
    states = {}
    missing = set()
    not_found_counts = {}
    deadline = time.time() + timeout
    while pending and time.time() < deadline:
        chunk = list(pending)
        with ThreadPoolExecutor(max_workers=min(32, len(chunk))) as pool:
            futures = {
                pool.submit(fetch_application, base, app_id, 10, api_key): app_id
                for app_id in chunk
            }
            for future in as_completed(futures):
                app_id = futures[future]
                try:
                    kind, data = future.result()
                except Exception:
                    kind, data = "error", None
                if kind == "ok" and isinstance(data, dict):
                    if data.get("processing_status") in ("SCORED", "FAILED"):
                        states[app_id] = data
                        pending.discard(app_id)
                        not_found_counts.pop(app_id, None)
                elif kind == "missing":
                    count = not_found_counts.get(app_id, 0) + 1
                    not_found_counts[app_id] = count
                    if count >= 3:
                        missing.add(app_id)
                        pending.discard(app_id)
        if pending:
            time.sleep(0.3)

    queued_left = set()
    if pending:
        with ThreadPoolExecutor(max_workers=min(32, len(pending))) as pool:
            futures = {
                pool.submit(fetch_application, base, app_id, 10, api_key): app_id
                for app_id in pending
            }
            for future in as_completed(futures):
                app_id = futures[future]
                try:
                    kind, data = future.result()
                except Exception:
                    kind, data = "error", None
                if kind == "ok" and isinstance(data, dict):
                    if data.get("processing_status") in ("SCORED", "FAILED"):
                        states[app_id] = data
                    else:
                        queued_left.add(app_id)
                elif kind == "missing":
                    missing.add(app_id)
                else:
                    queued_left.add(app_id)
    return states, missing, queued_left


def fetch_leaderboard(base, job_id, timeout, api_key):
    started = time.perf_counter()
    items = []
    total = None
    offset = 0
    pages = 0
    while pages < 300:
        path = (
            "/jobs/%d/leaderboard?limit=100&offset=%d&include_knocked_out=true"
            % (job_id, offset)
        )
        status, body = request_json(base, "GET", path, timeout=timeout, api_key=api_key)
        if not isinstance(body, dict):
            raise RuntimeError("leaderboard returned a non-object body")
        page = body.get("items") or []
        total = int(body.get("total") or 0)
        items.extend(page)
        offset += len(page)
        pages += 1
        if not page or len(items) >= total:
            break
    elapsed = (time.perf_counter() - started) * 1000.0
    return items, total, elapsed


def validate_scores(states):
    issues = []
    for app_id, app in states.items():
        if app.get("processing_status") != "SCORED":
            continue
        score = app.get("score")
        if not isinstance(score, (int, float)) or isinstance(score, bool):
            issues.append("%s has non-numeric score" % app_id)
            continue
        if score < 0 or score > 100:
            issues.append("%s score %.2f is outside 0..100" % (app_id, score))
        breakdown = app.get("breakdown")
        if not isinstance(breakdown, dict):
            issues.append("%s has no breakdown" % app_id)
            continue
        for component in ("skills", "experience", "education", "text_similarity"):
            value = breakdown.get(component)
            if not isinstance(value, (int, float)) or isinstance(value, bool):
                issues.append("%s breakdown.%s missing or non-numeric" % (app_id, component))
            elif value < -0.0001 or value > 1.0001:
                issues.append("%s breakdown.%s is outside 0..1" % (app_id, component))
        final = breakdown.get("final_score")
        if not isinstance(final, (int, float)) or abs(float(final) - float(score)) > 0.02:
            issues.append("%s breakdown.final_score does not match score" % app_id)
    return issues


def validate_leaderboard(items, scored_ids):
    issues = []
    keys = []
    seen = set()
    for item in items:
        if not isinstance(item, dict):
            issues.append("leaderboard entry is not an object")
            continue
        app_id = item.get("application_id")
        seen.add(app_id)
        try:
            key = (-float(item.get("score")), str(item.get("applied_at")), str(app_id))
        except (TypeError, ValueError):
            issues.append("leaderboard entry %s has an invalid score" % app_id)
            continue
        keys.append(key)
    if keys != sorted(keys):
        for index in range(1, len(keys)):
            if keys[index] < keys[index - 1]:
                issues.append(
                    "leaderboard order breaks at rank %d (%s before %s)"
                    % (index + 1, keys[index - 1], keys[index])
                )
                break
    if len(seen) != len(items):
        issues.append("leaderboard contains duplicate application ids")
    missing_from_board = sorted(scored_ids - seen)
    if missing_from_board:
        issues.append(
            "%d scored application(s) missing from leaderboard, e.g. %s"
            % (len(missing_from_board), missing_from_board[0])
        )
    return issues


def print_table(headers, rows):
    widths = [len(header) for header in headers]
    for row in rows:
        for index, value in enumerate(row):
            widths[index] = max(widths[index], len(str(value)))
    line = "  ".join("-" * width for width in widths)
    print("  ".join(str(header).ljust(widths[index]) for index, header in enumerate(headers)))
    print(line)
    for row in rows:
        print("  ".join(str(value).ljust(widths[index]) for index, value in enumerate(row)))


def format_seconds(value):
    return "%.2f s" % value


def format_ms(value):
    return "%.2f ms" % value


def write_report(path, report):
    directory = os.path.dirname(os.path.abspath(path))
    if directory and not os.path.isdir(directory):
        os.makedirs(directory)
    with open(path, "w", encoding="utf-8") as handle:
        json.dump(report, handle, indent=2, sort_keys=True)
        handle.write("\n")


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Generate candidates, load-test the API and validate contract behaviour."
    )
    parser.add_argument("--base-url", default="http://localhost:8080/api/v1")
    parser.add_argument("--job-id", type=int, default=2001)
    parser.add_argument("--count", type=int, default=200, help="applications to submit")
    parser.add_argument("--concurrency", type=int, default=20, help="submit threads")
    parser.add_argument("--cv-dir", default=None, help="directory of .txt CV files")
    parser.add_argument("--check", action="store_true", help="fail on contract violations")
    parser.add_argument("--seed", type=int, default=None, help="random seed")
    parser.add_argument(
        "--dup-rate",
        type=float,
        default=0.02,
        help="fraction of attempts that reuse an email (expect 409)",
    )
    parser.add_argument("--batch", action="store_true", help="use the batch endpoint")
    parser.add_argument("--data", default=None, help="JSON fixture with candidates")
    parser.add_argument(
        "--create-job",
        action="store_true",
        help="create the job if missing (a missing job is created automatically)",
    )
    parser.add_argument("--api-key", default=None, help="X-API-Key for recruiter routes")
    parser.add_argument(
        "--timeout",
        type=float,
        default=120.0,
        help="seconds to wait for applications to reach SCORED/FAILED",
    )
    parser.add_argument("--report", default=None, help="write metrics JSON to this path")
    args = parser.parse_args(argv)

    if args.count < 1:
        parser.error("--count must be >= 1")
    if args.concurrency < 1:
        parser.error("--concurrency must be >= 1")
    if args.dup_rate < 0 or args.dup_rate > 1:
        parser.error("--dup-rate must be between 0 and 1")

    rng = random.Random(args.seed)
    base = args.base_url.rstrip("/")
    print("Smart Hiring simulator")
    print("  base URL      : %s" % base)
    print("  job           : %s" % args.job_id)
    print("  attempts      : %d (concurrency %d, batch %s)" % (args.count, args.concurrency, "on" if args.batch else "off"))
    print("  expected dups : ~%d" % int(round(args.count * args.dup_rate)))
    print("")

    try:
        job = ensure_job(args, base)
    except HttpError as exc:
        sys.stderr.write("Cannot load/create job %s: %s\n" % (args.job_id, exc))
        if exc.status == 401:
            sys.stderr.write("The API has AUTH=1; pass --api-key <key>.\n")
        return 2
    except TransportError as exc:
        sys.stderr.write("Cannot reach %s: %s\n" % (base, exc))
        sys.stderr.write("Start the API (scripts/dev.ps1 api) or scripts/mock_server.py.\n")
        return 2

    candidates, duplicate_count = build_candidates(args, job, rng)
    expected_accepted = args.count - duplicate_count
    run_token = "%d%s" % (int(time.time()), uuid.uuid4().hex[:6])
    payloads = [
        candidate_payload(candidate, args.job_id, index, run_token)
        for index, candidate in enumerate(candidates)
    ]

    started = time.perf_counter()
    outcomes = []
    try:
        if args.batch:
            outcomes = submit_batch(base, args.job_id, payloads, 30, args.api_key)
        else:
            with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
                futures = [
                    pool.submit(submit_one, base, args.job_id, payload, 30, args.api_key)
                    for payload in payloads
                ]
                for future in as_completed(futures):
                    outcomes.append(future.result())
    except KeyboardInterrupt:
        print("\nInterrupted during submission.")
        return 130
    ingestion_seconds = time.perf_counter() - started

    accepted_ids = [item["app_id"] for item in outcomes if item["kind"] == "accepted" and item["app_id"]]
    accepted = len([item for item in outcomes if item["kind"] == "accepted"])
    duplicates = len([item for item in outcomes if item["kind"] == "duplicate"])
    conflicts = len([item for item in outcomes if item["kind"] == "conflict"])
    rejected = len([item for item in outcomes if item["kind"] == "rejected"])
    errors = len([item for item in outcomes if item["kind"] == "error"])
    latencies = [item["latency_ms"] for item in outcomes]

    print(
        "Submitted %d attempts in %s (%.1f/s); accepted=%d duplicates=%d rejected=%d errors=%d"
        % (
            len(outcomes),
            format_seconds(ingestion_seconds),
            len(outcomes) / ingestion_seconds if ingestion_seconds > 0 else 0.0,
            accepted,
            duplicates,
            rejected,
            errors,
        )
    )
    print("Waiting up to %.0f s for scoring..." % args.timeout)

    states = {}
    missing = set()
    queued_left = set()
    if accepted_ids:
        states, missing, queued_left = poll_applications(
            base, accepted_ids, args.timeout, args.api_key
        )

    scored_ids = set(
        app_id
        for app_id, app in states.items()
        if app.get("processing_status") == "SCORED"
    )
    failed = len(
        [app_id for app_id, app in states.items() if app.get("processing_status") == "FAILED"]
    )

    leaderboard_items = []
    leaderboard_total = 0
    leaderboard_latency = 0.0
    leaderboard_error = None
    try:
        leaderboard_items, leaderboard_total, leaderboard_latency = fetch_leaderboard(
            base, args.job_id, 30, args.api_key
        )
    except (HttpError, TransportError, RuntimeError) as exc:
        leaderboard_error = str(exc)

    score_issues = validate_scores(states)
    ordering_issues = (
        validate_leaderboard(leaderboard_items, scored_ids) if leaderboard_error is None else []
    )

    checks = []
    checks.append(("job reachable", True, "job %s: %s" % (args.job_id, job.get("title"))))
    checks.append(
        (
            "attempts accounted for",
            accepted + duplicates + rejected + conflicts + errors == len(payloads),
            "accepted+duplicates+rejected+conflicts+errors == attempts",
        )
    )
    checks.append(
        (
            "duplicate emails rejected",
            duplicates == duplicate_count and conflicts == 0,
            "expected %d, got %d duplicate and %d conflict responses"
            % (duplicate_count, duplicates, conflicts),
        )
    )
    checks.append(
        (
            "no unexpected rejection",
            rejected == 0,
            "%d rejected (non-duplicate)" % rejected,
        )
    )
    checks.append(
        (
            "zero application loss",
            accepted == expected_accepted
            and not missing
            and not queued_left
            and len(states) + len(missing) == len(accepted_ids),
            "accepted %d/%d, missing %d, still queued %d"
            % (accepted, expected_accepted, len(missing), len(queued_left)),
        )
    )
    checks.append(
        (
            "all accepted applications finalised",
            len(states) + len(missing) == len(accepted_ids),
            "finalised %d of %d" % (len(states) + len(missing), len(accepted_ids)),
        )
    )
    checks.append(
        (
            "scores valid",
            not score_issues,
            score_issues[0] if score_issues else "all scores 0..100 with valid breakdowns",
        )
    )
    checks.append(
        (
            "leaderboard available",
            leaderboard_error is None,
            leaderboard_error or "%d entries (total %d)" % (len(leaderboard_items), leaderboard_total),
        )
    )
    checks.append(
        (
            "leaderboard ordering and coverage",
            not ordering_issues,
            ordering_issues[0] if ordering_issues else "score desc, applied_at asc, id asc",
        )
    )

    submit_p50 = percentile(latencies, 50)
    submit_p95 = percentile(latencies, 95)
    submit_p99 = percentile(latencies, 99)
    metrics = {
        "job_id": args.job_id,
        "attempts": len(payloads),
        "accepted": accepted,
        "expected_accepted": expected_accepted,
        "duplicates": duplicates,
        "expected_duplicates": duplicate_count,
        "rejected": rejected,
        "conflicts": conflicts,
        "errors": errors,
        "scored": len(scored_ids),
        "failed": failed,
        "missing": len(missing),
        "still_queued": len(queued_left),
        "ingestion_seconds": round(ingestion_seconds, 3),
        "throughput_per_second": round(len(outcomes) / ingestion_seconds, 2) if ingestion_seconds > 0 else 0.0,
        "submit_latency_p50_ms": round(submit_p50, 2),
        "submit_latency_p95_ms": round(submit_p95, 2),
        "submit_latency_p99_ms": round(submit_p99, 2),
        "leaderboard_latency_ms": round(leaderboard_latency, 2),
        "leaderboard_total": leaderboard_total,
        "batch": args.batch,
        "cv_dir": args.cv_dir,
        "data": args.data,
    }
    checks_rows = [
        (name, "PASS" if ok else "FAIL", detail) for name, ok, detail in checks
    ]
    print("")
    print("Metrics")
    print_table(
        ["Metric", "Value"],
        [
            ("Attempts", metrics["attempts"]),
            ("Accepted (202/2xx)", metrics["accepted"]),
            ("Duplicates rejected (409)", metrics["duplicates"]),
            ("Rejected (4xx)", metrics["rejected"] + metrics["conflicts"]),
            ("Transport/5xx errors", metrics["errors"]),
            ("Scored", metrics["scored"]),
            ("Failed (worker)", metrics["failed"]),
            ("Missing / not found", metrics["missing"]),
            ("Still queued at timeout", metrics["still_queued"]),
            ("Ingestion time", format_seconds(metrics["ingestion_seconds"])),
            ("Throughput", "%.1f req/s" % metrics["throughput_per_second"]),
            ("Submit p50", format_ms(metrics["submit_latency_p50_ms"])),
            ("Submit p95", format_ms(metrics["submit_latency_p95_ms"])),
            ("Submit p99", format_ms(metrics["submit_latency_p99_ms"])),
            ("Leaderboard latency", format_ms(metrics["leaderboard_latency_ms"])),
            ("Leaderboard total", metrics["leaderboard_total"]),
        ],
    )
    if args.batch:
        print("  note: batch mode reports amortised per-item submit latency.")
    print("")
    print("Checks")
    print_table(["Check", "Result", "Detail"], checks_rows)

    failed_checks = [check for check in checks if not check[1]]
    report = {
        "generated_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "base_url": base,
        "args": {
            "job_id": args.job_id,
            "count": args.count,
            "concurrency": args.concurrency,
            "dup_rate": args.dup_rate,
            "batch": args.batch,
            "cv_dir": args.cv_dir,
            "data": args.data,
            "seed": args.seed,
        },
        "metrics": metrics,
        "checks": checks_rows,
        "passed": not failed_checks,
        "accepted_application_ids": accepted_ids,
        "missing_application_ids": sorted(missing),
        "queued_application_ids": sorted(queued_left),
    }
    if args.report:
        write_report(args.report, report)
        print("\nReport written to %s" % args.report)

    if args.check:
        return 1 if failed_checks else 0
    hard_failure = (
        metrics["accepted"] != expected_accepted
        or metrics["errors"] > 0
        or metrics["missing"] > 0
        or metrics["still_queued"] > 0
        or leaderboard_error is not None
    )
    return 1 if hard_failure else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        sys.exit(130)
