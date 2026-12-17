#!/usr/bin/env python3
"""In-memory reference implementation of the Smart Hiring API v1 contract.

Why this exists
---------------
The real API needs Go, PostgreSQL, Redis, MongoDB and Kafka. This script is a
single-file, standard-library-only stand-in so the frontend and demo tooling can
run with nothing installed but Python. It is a *reference implementation*, not
the production backend: data lives in RAM and disappears when the process exits.

Routes: see scripts/README.md (all 19 JSON routes, SSE and the dashboard page).

Contract ambiguities resolved here (also documented in scripts/README.md):
  * The contract requires closing a job (403 JOB_CLOSED) but does not document
    a route to close one. This mock accepts PATCH/PUT /jobs/{job_id} with
    {"status": "CLOSED"} and the alias POST /jobs/{job_id}/close.
  * `weights` is described as both "must be present" and "optional". A missing
    weights object gets the documented defaults; a partial object gets defaults
    for missing keys and must still sum to 1.0 +/- 0.01.
  * Score histogram buckets are 10-point bands labelled "0".."90".
  * `missing_skills` lists missing *required* skills (matches the leaderboard
    example in the contract).

Usage:
    python scripts/mock_server.py
    python scripts/mock_server.py --host 0.0.0.0 --port 8081 --auth 0
    python scripts/mock_server.py --auth 1 --api-key dev-recruiter-key
"""

import argparse
import json
import queue
import re
import statistics
import sys
import threading
import time
import traceback
import uuid
from datetime import datetime, timezone
from email.parser import BytesParser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, unquote, urlparse

API = "/api/v1"
VERSION = "1.0.0"
API_KEY = "dev-recruiter-key"
AUTH_ENABLED = False
VERBOSE = False

DEFAULT_WEIGHTS = {
    "skills": 0.5,
    "experience": 0.2,
    "education": 0.1,
    "text_similarity": 0.2,
}

EDUCATION_RANK = {"NONE": 0, "HIGH_SCHOOL": 1, "BACHELOR": 2, "MASTER": 3, "PHD": 4}
DECISIONS = ("NEW", "SHORTLISTED", "REJECTED", "HIRED")
PERSISTED_CHANGES = {
    "TOP_CHANGED",
    "DECISION_CHANGED",
    "JOB_UPDATED",
    "RESCORE_COMPLETED",
    "JOB_CLOSED",
}

ALIASES = {
    "golang": "go",
    "go lang": "go",
    "postgres": "postgresql",
    "psql": "postgresql",
    "postgre": "postgresql",
    "k8s": "kubernetes",
    "js": "javascript",
    "node": "node.js",
    "nodejs": "node.js",
    "reactjs": "react",
    "react.js": "react",
    "py": "python",
    "ts": "typescript",
    "ci/cd": "cicd",
    "ci-cd": "cicd",
    "rest api": "rest",
    "restful": "rest",
}

STOPWORDS = set(
    "a an and are as at be been build by for from has have in into is it its "
    "of on or our that the their they this to using was we were will with you "
    "your".split()
)

LOCK = threading.RLock()
COND = threading.Condition(LOCK)
STOP = threading.Event()
WORK_QUEUE = queue.Queue()
JOBS = {}
APPS = {}
EMAIL_INDEX = {}
FEED = {}
SEQ = {}
START_TIME = time.time()


def now_iso():
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


class ApiError(Exception):
    def __init__(self, status, code, message, details=None):
        Exception.__init__(self, message)
        self.status = status
        self.code = code
        self.message = message
        self.details = details or []


def bad(message, details=None):
    return ApiError(400, "VALIDATION_ERROR", message, details)


def norm_skill(value):
    text = str(value or "").strip().lower()
    text = re.sub(r"\s+", " ", text)
    return ALIASES.get(text, text)


def token_set(text):
    raw = re.findall(r"[a-z0-9][a-z0-9+#.\-]*", (text or "").lower())
    out = set()
    for token in raw:
        token = token.strip(".-")
        if len(token) < 2 or token in STOPWORDS:
            continue
        out.add(ALIASES.get(token, token))
    return out


def jaccard(left, right):
    if not left or not right:
        return 0.0
    return len(left & right) / float(len(left | right))


def as_number(value, field, default=None):
    if value is None:
        return default
    if isinstance(value, bool):
        raise bad("%s must be a number" % field)
    try:
        return float(value)
    except (TypeError, ValueError):
        raise bad("%s must be a number" % field)


def as_int(value, field, default=None):
    number = as_number(value, field, None if default is None else float(default))
    if number is None:
        return None
    if number != int(number):
        raise bad("%s must be an integer" % field)
    return int(number)


def clean_number(value):
    number = float(value)
    if number.is_integer():
        return int(number)
    return round(number, 4)


def public_job(job):
    req = job["requirements"]
    return {
        "job_id": job["job_id"],
        "title": job["title"],
        "description": job["description"],
        "location": job["location"],
        "remote": job["remote"],
        "status": job["status"],
        "required_skills": [dict(item) for item in req["required_skills"]],
        "nice_to_have_skills": list(req["nice_to_have_skills"]),
        "min_years_experience": clean_number(req["min_years_experience"]),
        "min_education": req["min_education"],
        "closes_at": job["closes_at"],
    }


def job_view(job):
    return {
        "job_id": job["job_id"],
        "title": job["title"],
        "description": job["description"],
        "location": job["location"],
        "remote": job["remote"],
        "requirements": {
            "required_skills": [dict(item) for item in job["requirements"]["required_skills"]],
            "nice_to_have_skills": list(job["requirements"]["nice_to_have_skills"]),
            "min_years_experience": clean_number(job["requirements"]["min_years_experience"]),
            "min_education": job["requirements"]["min_education"],
        },
        "weights": dict(job["weights"]),
        "top_n": job["top_n"],
        "blind_review": job["blind_review"],
        "status": job["status"],
        "version": job["version"],
        "applications_count": job["applications_count"],
        "closes_at": job["closes_at"],
        "created_at": job["created_at"],
        "updated_at": job["updated_at"],
    }


def _normalize_skills(raw, field):
    if raw is None:
        raise bad("%s is required" % field)
    if isinstance(raw, str):
        raw = [part for part in re.split(r"[,\n]", raw)]
    if not isinstance(raw, list) or not raw:
        raise bad("%s must be a non-empty array" % field)
    cleaned = []
    seen = set()
    for item in raw:
        if isinstance(item, str):
            item = {"name": item, "weight": 1}
        if not isinstance(item, dict):
            raise bad("%s entries must be objects" % field)
        name = item.get("name")
        if not isinstance(name, str) or not name.strip():
            raise bad("%s entry name must be non-blank" % field)
        weight = as_number(item.get("weight", 1), "%s.weight" % field)
        if weight is None or weight <= 0:
            raise bad("%s entry weight must be > 0" % field)
        key = norm_skill(name)
        if key in seen:
            continue
        seen.add(key)
        cleaned.append(
            {
                "name": name.strip(),
                "weight": clean_number(weight),
                "must_have": bool(item.get("must_have", False)),
            }
        )
    return cleaned


def _normalize_nice(raw):
    if raw is None:
        return []
    if isinstance(raw, str):
        raw = [part for part in re.split(r"[,\n]", raw)]
    if not isinstance(raw, list):
        raise bad("nice_to_have_skills must be an array")
    out = []
    for item in raw:
        if not isinstance(item, str) or not item.strip():
            raise bad("nice_to_have_skills entries must be non-blank strings")
        out.append(item.strip())
    return out


def _normalize_education(value):
    if value is None:
        return "NONE"
    text = str(value).strip().upper()
    if text not in EDUCATION_RANK:
        raise bad("min_education must be one of NONE|HIGH_SCHOOL|BACHELOR|MASTER|PHD")
    return text


def _normalize_weights(raw):
    if raw is None:
        return dict(DEFAULT_WEIGHTS)
    if not isinstance(raw, dict):
        raise bad("weights must be an object")
    weights = dict(DEFAULT_WEIGHTS)
    for key in DEFAULT_WEIGHTS:
        if key in raw and raw[key] is not None:
            value = as_number(raw[key], "weights.%s" % key)
            if value is None or value < 0:
                raise bad("weights.%s must be >= 0" % key)
            weights[key] = value
    total = sum(weights.values())
    if abs(total - 1.0) > 0.01:
        raise bad(
            "weights must sum to 1.0",
            ["sum=%.4f" % total],
        )
    return weights


def normalize_job_spec(body, job_id):
    if not isinstance(body, dict):
        raise bad("job body must be a JSON object")
    title = body.get("title")
    if not isinstance(title, str) or not title.strip():
        raise bad("title is required and must be non-blank")
    description = body.get("description")
    if not isinstance(description, str) or not description.strip():
        raise bad("description is required and must be non-blank")
    nested = body.get("requirements")
    if nested is None:
        nested = {}
    if not isinstance(nested, dict):
        raise bad("requirements must be an object")

    def pick(key):
        if key in body and body[key] is not None:
            return body[key]
        return nested.get(key)

    required = _normalize_skills(pick("required_skills"), "required_skills")
    nice = _normalize_nice(pick("nice_to_have_skills"))
    min_years = as_number(pick("min_years_experience"), "min_years_experience", 0.0)
    if min_years < 0:
        raise bad("min_years_experience must be >= 0")
    min_education = _normalize_education(pick("min_education"))

    top_n = as_int(body.get("top_n", 10), "top_n", 10)
    if top_n < 1 or top_n > 100:
        raise bad("top_n must be between 1 and 100")
    status = str(body.get("status", "OPEN")).strip().upper()
    if status not in ("OPEN", "CLOSED"):
        raise bad("status must be OPEN or CLOSED")
    remote = body.get("remote", False)
    if not isinstance(remote, bool):
        raise bad("remote must be a boolean")

    location = body.get("location")
    if location is not None and not isinstance(location, str):
        raise bad("location must be a string")

    closes_at = body.get("closes_at")
    if closes_at is not None and not isinstance(closes_at, str):
        raise bad("closes_at must be an ISO-8601 string or null")

    blind = body.get("blind_review", False)
    if not isinstance(blind, bool):
        raise bad("blind_review must be a boolean")

    weights = _normalize_weights(body.get("weights"))
    return {
        "job_id": int(job_id),
        "title": title.strip(),
        "description": description.strip(),
        "location": location,
        "remote": remote,
        "requirements": {
            "required_skills": required,
            "nice_to_have_skills": nice,
            "min_years_experience": min_years,
            "min_education": min_education,
        },
        "weights": weights,
        "top_n": top_n,
        "blind_review": blind,
        "status": status,
        "closes_at": closes_at,
    }


def compute_score(job, cv_text, skills, years_experience, education):
    req = job["requirements"]["required_skills"]
    candidate_skills = set(norm_skill(item) for item in (skills or []))
    total_weight = sum(float(item["weight"]) for item in req) or 1.0
    matched = []
    missing = []
    matched_weight = 0.0
    knocked_out = False
    for item in req:
        key = norm_skill(item["name"])
        if key in candidate_skills:
            matched.append(item["name"])
            matched_weight += float(item["weight"])
        else:
            missing.append(item["name"])
            if item.get("must_have"):
                knocked_out = True

    skill_score = matched_weight / total_weight
    min_years = float(job["requirements"]["min_years_experience"] or 0)
    if min_years <= 0:
        experience_score = 1.0
    else:
        experience_score = min(1.0, max(0.0, float(years_experience or 0)) / min_years)

    required_rank = EDUCATION_RANK.get(job["requirements"]["min_education"], 0)
    candidate_rank = EDUCATION_RANK.get(str(education or "NONE").upper(), 0)
    if required_rank == 0 or candidate_rank >= required_rank:
        education_score = 1.0
    else:
        education_score = candidate_rank / float(required_rank)

    corpus_tokens = job.get("_token_cache")
    if corpus_tokens is None:
        corpus = [job.get("description", "")]
        corpus.extend(item["name"] for item in req)
        corpus.extend(job["requirements"]["nice_to_have_skills"])
        corpus_tokens = token_set(" ".join(corpus))
        job["_token_cache"] = corpus_tokens
    text_score = jaccard(token_set(cv_text), corpus_tokens)

    weights = job["weights"]
    final = 100.0 * (
        weights["skills"] * skill_score
        + weights["experience"] * experience_score
        + weights["education"] * education_score
        + weights["text_similarity"] * text_score
    )
    final = round(final + 1e-9, 2)
    breakdown = {
        "skills": round(skill_score, 4),
        "experience": round(experience_score, 4),
        "education": round(education_score, 4),
        "text_similarity": round(text_score, 4),
        "weights": dict(weights),
        "final_score": final,
    }
    return {
        "score": final,
        "breakdown": breakdown,
        "matched_skills": matched,
        "missing_skills": missing,
        "knocked_out": knocked_out,
    }


def _rank_key(app):
    return (-float(app["score"] or 0.0), app["applied_at"], app["application_id"])


def _insert_top(job, app_id):
    ids = job["_top_ids"]
    key = _rank_key(APPS[app_id])
    position = len(ids)
    for index, other in enumerate(ids):
        if key < _rank_key(APPS[other]):
            position = index
            break
    ids.insert(position, app_id)


def refresh_top(job, changed_app=None):
    top_n = job["top_n"]
    ids = job["_top_ids"]
    if changed_app is not None:
        app_id = changed_app["application_id"]
        if app_id in ids:
            ids.remove(app_id)
        qualifies = (
            changed_app["processing_status"] == "SCORED"
            and changed_app["score"] is not None
            and not changed_app["knocked_out"]
        )
        if qualifies:
            _insert_top(job, app_id)
    if len(ids) > top_n:
        del ids[top_n:]
    signature = tuple(ids)
    if signature != tuple(job.get("_top_sig") or ()):
        job["_top_sig"] = list(signature)
        emit_change(job["job_id"], "TOP_CHANGED", {"top": list(signature)}, persist=True)


def rebuild_top(job):
    job["_top_ids"] = []
    apps = [
        app
        for app in APPS.values()
        if app["job_id"] == job["job_id"]
        and app["processing_status"] == "SCORED"
        and not app["knocked_out"]
        and app["score"] is not None
    ]
    apps.sort(key=_rank_key)
    for app in apps[: job["top_n"]]:
        job["_top_ids"].append(app["application_id"])
    signature = tuple(job["_top_ids"])
    if signature != tuple(job.get("_top_sig") or ()):
        job["_top_sig"] = list(signature)
        emit_change(job["job_id"], "TOP_CHANGED", {"top": list(signature)}, persist=True)


def emit_change(job_id, change_type, payload, persist=True):
    seq = SEQ.get(job_id, 0) + 1
    SEQ[job_id] = seq
    change = {
        "seq": seq,
        "type": change_type,
        "payload": payload,
        "ts": now_iso(),
    }
    FEED.setdefault(job_id, []).append(change)
    if persist:
        job = JOBS.get(job_id)
        if job is not None:
            job["_persisted"].append(change)
    COND.notify_all()
    return change


def app_fingerprint(data):
    payload = {
        "job_id": data["job_id"],
        "name": data["name"],
        "email": data["email"],
        "phone": data.get("phone"),
        "location": data.get("location"),
        "skills": sorted(norm_skill(item) for item in data.get("skills") or []),
        "years_experience": clean_number(data.get("years_experience") or 0),
        "education": data.get("education") or "NONE",
        "cv_text": data.get("cv_text") or "",
    }
    return json.dumps(payload, sort_keys=True, ensure_ascii=True)


def application_view(app, blind=False):
    record = {
        "application_id": app["application_id"],
        "job_id": app["job_id"],
        "name": None if blind else app["name"],
        "email": None if blind else app["email"],
        "phone": None if blind else app["phone"],
        "location": None if blind else app["location"],
        "skills": list(app["skills"]),
        "years_experience": clean_number(app["years_experience"]),
        "education": app["education"],
        "processing_status": app["processing_status"],
        "score": app["score"],
        "breakdown": app["breakdown"],
        "matched_skills": app["matched_skills"],
        "missing_skills": app["missing_skills"],
        "knocked_out": app["knocked_out"],
        "decision": app["decision"],
        "decision_note": app["decision_note"],
        "scored_version": app["scored_version"],
        "applied_at": app["applied_at"],
        "scored_at": app["scored_at"],
        "cv": dict(app["_cv"]) if app.get("_cv") else None,
    }
    return record


def public_application_view(app):
    return {
        "application_id": app["application_id"],
        "job_id": app["job_id"],
        "processing_status": app["processing_status"],
        "score": app["score"],
        "breakdown": app["breakdown"],
        "decision": app["decision"],
        "applied_at": app["applied_at"],
        "scored_at": app["scored_at"],
    }


def get_job(job_id):
    job = JOBS.get(job_id)
    if job is None:
        raise ApiError(404, "NOT_FOUND", "job %s was not found" % job_id)
    return job


def get_application(app_id):
    app = APPS.get(app_id)
    if app is None:
        raise ApiError(404, "NOT_FOUND", "application %s was not found" % app_id)
    return app


def get_job_application(job_id, app_id):
    app = get_application(app_id)
    if app["job_id"] != job_id:
        raise ApiError(404, "NOT_FOUND", "application %s does not belong to job %s" % (app_id, job_id))
    return app


def ensure_open(job):
    if job["status"] != "OPEN":
        raise ApiError(403, "JOB_CLOSED", "job %s is closed" % job["job_id"])


def _parse_skills(raw, field="skills"):
    if raw is None:
        return []
    if isinstance(raw, str):
        text = raw.strip()
        if text.startswith("["):
            try:
                raw = json.loads(text)
            except ValueError:
                raise bad("%s must be a JSON array or comma-separated list" % field)
        else:
            raw = [part for part in text.split(",")]
    if not isinstance(raw, list):
        raise bad("%s must be an array" % field)
    out = []
    seen = set()
    for item in raw:
        if not isinstance(item, str):
            raise bad("%s entries must be strings" % field)
        name = item.strip()
        if not name:
            continue
        key = norm_skill(name)
        if key not in seen:
            seen.add(key)
            out.append(name)
    return out


def _normalize_candidate(body, job_id, require_cv_text):
    if not isinstance(body, dict):
        raise bad("application body must be a JSON object")
    name = body.get("name")
    if not isinstance(name, str) or not name.strip():
        raise bad("name is required and must be non-blank")
    email = body.get("email")
    if not isinstance(email, str) or not re.match(r"^[^@\s]+@[^@\s]+\.[^@\s]+$", email.strip()):
        raise bad("email is required and must be valid")
    email = email.strip().lower()
    phone = body.get("phone")
    if phone is not None and not isinstance(phone, str):
        raise bad("phone must be a string")
    location = body.get("location")
    if location is not None and not isinstance(location, str):
        raise bad("location must be a string")
    cv_text = body.get("cv_text")
    if cv_text is None:
        if require_cv_text:
            raise bad("cv_text is required for JSON submissions")
        cv_text = ""
    if not isinstance(cv_text, str):
        raise bad("cv_text must be a string")
    skills = _parse_skills(body.get("skills"))
    years = as_number(body.get("years_experience"), "years_experience", 0.0)
    if years < 0 or years > 60:
        raise bad("years_experience must be between 0 and 60")
    education = body.get("education", "NONE")
    if not isinstance(education, str) or education.strip().upper() not in EDUCATION_RANK:
        raise bad("education must be one of NONE|HIGH_SCHOOL|BACHELOR|MASTER|PHD")
    education = education.strip().upper()
    applied_at = body.get("applied_at")
    if applied_at is None:
        applied_at = now_iso()
    elif not isinstance(applied_at, str) or not applied_at.strip():
        raise bad("applied_at must be an ISO-8601 string")
    application_id = body.get("application_id")
    if application_id is not None:
        if not isinstance(application_id, str) or not application_id.strip():
            raise bad("application_id must be a non-blank string")
        if len(application_id) > 64:
            raise bad("application_id must be <= 64 characters")
        application_id = application_id.strip()
    return {
        "job_id": job_id,
        "application_id": application_id,
        "name": name.strip(),
        "email": email,
        "phone": phone,
        "location": location,
        "cv_text": cv_text,
        "skills": skills,
        "years_experience": years,
        "education": education,
        "applied_at": applied_at,
    }


def parse_multipart(content_type, raw):
    match = re.search(r'boundary="?([^";]+)"?', content_type)
    if not match:
        raise bad("multipart/form-data requires a boundary")
    # Rebuild the MIME preamble without touching the caller's body.
    preamble = ("Content-Type: " + content_type + "\r\nMIME-Version: 1.0\r\n\r\n").encode(
        "latin-1", "replace"
    )
    message = BytesParser().parsebytes(preamble + raw)
    if not message.is_multipart():
        raise bad("malformed multipart body")
    fields = {}
    files = {}
    for part in message.get_payload():
        disposition = part.get("Content-Disposition", "")
        if "form-data" not in disposition.lower():
            continue
        name = part.get_param("name", header="content-disposition")
        if not name:
            continue
        filename = part.get_filename()
        payload = part.get_payload(decode=True) or b""
        if filename:
            files[name] = {"filename": filename, "data": payload}
        else:
            fields.setdefault(name, []).append(payload.decode("utf-8", "replace"))
    flat = {}
    for key, values in fields.items():
        flat[key] = values if key == "skills" and len(values) > 1 else values[-1]
    return flat, files


def _cv_meta(filename, content_type, size, cv_text, extraction_status):
    excerpt = (cv_text or "")[:400]
    return {
        "original_filename": filename,
        "file_type": content_type,
        "size_bytes": size,
        "extraction_status": extraction_status,
        "excerpt": excerpt,
    }


def parse_submission(content_type, raw):
    """Return a normalized candidate dict from JSON or multipart."""
    lower = (content_type or "").lower()
    if lower.startswith("application/json"):
        try:
            body = json.loads(raw.decode("utf-8") if raw else "{}")
        except (ValueError, UnicodeDecodeError):
            raise bad("request body is not valid JSON")
        cand = _normalize_candidate(body, None, True)
        cand["_cv"] = _cv_meta(
            None,
            "text/plain",
            len(cand["cv_text"].encode("utf-8")),
            cand["cv_text"],
            "SUCCESS" if cand["cv_text"].strip() else "EMPTY",
        )
        return cand
    if lower.startswith("multipart/form-data"):
        fields, files = parse_multipart(content_type, raw)
        data = {}
        for key in ("application_id", "name", "email", "phone", "location", "cv_text", "education", "applied_at"):
            value = fields.get(key)
            if isinstance(value, list):
                value = value[-1]
            if value is not None:
                data[key] = value
        skills_raw = fields.get("skills")
        if isinstance(skills_raw, list):
            merged = []
            for entry in skills_raw:
                if entry.strip().startswith("["):
                    merged.extend(_parse_skills(entry))
                else:
                    merged.extend([part.strip() for part in entry.split(",") if part.strip()])
            data["skills"] = merged
        elif skills_raw is not None:
            data["skills"] = _parse_skills(skills_raw)
        years = fields.get("years_experience")
        if years is not None:
            data["years_experience"] = years

        file_part = files.get("cv")
        cv_text = data.get("cv_text") or ""
        filename = None
        file_type = "text/plain"
        size = len(cv_text.encode("utf-8"))
        extraction = "SUCCESS" if cv_text.strip() else "EMPTY"
        if file_part is not None:
            filename = file_part["filename"]
            payload = file_part["data"]
            size = len(payload)
            if size > 10 * 1024 * 1024:
                raise ApiError(413, "PAYLOAD_TOO_LARGE", "CV upload must be <= 10 MB")
            extension = filename.rsplit(".", 1)[-1].lower() if "." in filename else ""
            if extension not in ("pdf", "docx", "txt"):
                raise ApiError(415, "UNSUPPORTED_MEDIA_TYPE", "CV must be PDF, DOCX or TXT")
            file_type = {
                "pdf": "application/pdf",
                "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                "txt": "text/plain",
            }[extension]
            if extension == "txt" and not cv_text.strip():
                cv_text = payload.decode("utf-8", "replace")
            if cv_text.strip():
                extraction = "SUCCESS"
            elif extension == "txt":
                extraction = "EMPTY"
            else:
                extraction = "UNSUPPORTED"
            data["cv_text"] = cv_text
        cand = _normalize_candidate(data, None, False)
        cand["_cv"] = _cv_meta(filename, file_type, size, cand["cv_text"], extraction)
        return cand
    raise ApiError(
        400,
        "VALIDATION_ERROR",
        "Content-Type must be application/json or multipart/form-data",
    )


def submit_candidate(job_id, candidate):
    with LOCK:
        job = get_job(job_id)
        ensure_open(job)
        data = dict(candidate)
        data["job_id"] = job_id
        if not data.get("application_id"):
            data["application_id"] = "app_" + uuid.uuid4().hex
        app_id = data["application_id"]
        existing = APPS.get(app_id)
        fingerprint = app_fingerprint(data)
        if existing is not None:
            if existing["job_id"] != job_id or existing["_fingerprint"] != fingerprint:
                raise ApiError(
                    409,
                    "CONFLICT",
                    "application_id %s already exists with a different payload" % app_id,
                )
            return 202, {
                "status": "accepted",
                "application_id": app_id,
                "job_id": job_id,
                "processing_status": existing["processing_status"],
                "score": existing["score"],
            }
        email_key = (job_id, data["email"])
        if email_key in EMAIL_INDEX:
            raise ApiError(
                409,
                "DUPLICATE_APPLICATION",
                "this email already applied to job %s" % job_id,
            )
        app = {
            "application_id": app_id,
            "job_id": job_id,
            "name": data["name"],
            "email": data["email"],
            "phone": data.get("phone"),
            "location": data.get("location"),
            "cv_text": data.get("cv_text") or "",
            "skills": list(data.get("skills") or []),
            "years_experience": float(data.get("years_experience") or 0),
            "education": data.get("education") or "NONE",
            "processing_status": "QUEUED",
            "score": None,
            "breakdown": None,
            "matched_skills": None,
            "missing_skills": None,
            "knocked_out": False,
            "decision": "NEW",
            "decision_note": None,
            "scored_version": None,
            "applied_at": data.get("applied_at") or now_iso(),
            "scored_at": None,
            "_cv": data.get("_cv"),
            "_fingerprint": fingerprint,
        }
        APPS[app_id] = app
        EMAIL_INDEX[email_key] = app_id
        job["applications_count"] += 1
        WORK_QUEUE.put((app_id, False))
        return 202, {
            "status": "accepted",
            "application_id": app_id,
            "job_id": job_id,
            "processing_status": "QUEUED",
            "score": None,
        }


def _owns_top(app):
    return app["processing_status"] == "SCORED" and not app["knocked_out"] and app["score"] is not None


def process_application(app_id, force):
    with LOCK:
        app = APPS.get(app_id)
        if app is None:
            return
        job = JOBS.get(app["job_id"])
        if job is None:
            return
        if app["processing_status"] == "SCORED" and not force:
            return
        if app["scored_version"] is not None and job["version"] < app["scored_version"]:
            return
        cv_text = app.get("cv_text") or ""
        if not cv_text.strip():
            was_in_top = app_id in job["_top_ids"]
            app["processing_status"] = "FAILED"
            app["score"] = None
            app["breakdown"] = None
            app["scored_at"] = now_iso()
            app["scored_version"] = job["version"]
            app["knocked_out"] = False
            if was_in_top:
                refresh_top(job, app)
            _finish_rescore_item(job)
            return
        result = compute_score(
            job,
            cv_text,
            app["skills"],
            app["years_experience"],
            app["education"],
        )
        app["processing_status"] = "SCORED"
        app["score"] = result["score"]
        app["breakdown"] = result["breakdown"]
        app["matched_skills"] = result["matched_skills"]
        app["missing_skills"] = result["missing_skills"]
        app["knocked_out"] = result["knocked_out"]
        app["scored_at"] = now_iso()
        app["scored_version"] = job["version"]
        emit_change(
            job["job_id"],
            "APPLICATION_SCORED",
            {"application_id": app_id, "score": app["score"]},
            persist=False,
        )
        refresh_top(job, app)
        _finish_rescore_item(job)


def _finish_rescore_item(job):
    remaining = job.get("_rescore_remaining") or 0
    if remaining <= 0:
        return
    remaining -= 1
    job["_rescore_remaining"] = remaining
    if remaining == 0:
        emit_change(
            job["job_id"],
            "RESCORE_COMPLETED",
            {"job_version": job["version"]},
            persist=True,
        )


def worker_loop():
    while not STOP.is_set():
        try:
            item = WORK_QUEUE.get(timeout=0.5)
        except queue.Empty:
            continue
        try:
            app_id, force = item
            time.sleep(0.01)
            process_application(app_id, force)
        except Exception:
            traceback.print_exc()


def qs_value(query, key, default=None):
    values = query.get(key)
    if not values:
        return default
    return values[-1]


def qs_int(query, key, default, minimum=None, maximum=None):
    raw = qs_value(query, key)
    if raw is None or raw == "":
        return default
    try:
        value = int(raw)
    except ValueError:
        raise bad("%s must be an integer" % key)
    if minimum is not None and value < minimum:
        raise bad("%s must be >= %s" % (key, minimum))
    if maximum is not None and value > maximum:
        raise bad("%s must be <= %s" % (key, maximum))
    return value


def qs_float(query, key, default):
    raw = qs_value(query, key)
    if raw is None or raw == "":
        return default
    try:
        return float(raw)
    except ValueError:
        raise bad("%s must be a number" % key)


def qs_bool(query, key, default=False):
    raw = qs_value(query, key)
    if raw is None:
        return default
    return str(raw).strip().lower() in ("1", "true", "yes", "on")


def job_applications(job_id):
    with LOCK:
        return [app for app in APPS.values() if app["job_id"] == job_id]


def histogram(scores):
    buckets = {}
    for index in range(10):
        buckets[str(index * 10)] = 0
    for score in scores:
        bucket = int(float(score) // 10)
        if bucket < 0:
            bucket = 0
        if bucket > 9:
            bucket = 9
        buckets[str(bucket * 10)] += 1
    return buckets


def skill_coverage(job, apps=None):
    if apps is None:
        apps = [app for app in job_applications(job["job_id"]) if app["processing_status"] == "SCORED"]
    names = []
    for item in job["requirements"]["required_skills"]:
        names.append(item["name"])
    names.extend(job["requirements"]["nice_to_have_skills"])
    counts = {}
    for name in names:
        key = norm_skill(name)
        if key in counts:
            continue
        counts[key] = 0
    for app in apps:
        present = set(norm_skill(item) for item in app["skills"])
        for key in counts:
            if key in present:
                counts[key] += 1
    ordered = sorted(counts.items(), key=lambda pair: (-pair[1], pair[0]))
    return {key: value for key, value in ordered}


def leaderboard_sorted(job, include_knocked_out, decision=None, min_score=None):
    items = []
    for app in job_applications(job["job_id"]):
        if app["processing_status"] != "SCORED" or app["score"] is None:
            continue
        if app["knocked_out"] and not include_knocked_out:
            continue
        if decision and app["decision"] != decision:
            continue
        if min_score is not None and float(app["score"]) < min_score:
            continue
        items.append(app)
    items.sort(key=_rank_key)
    return items


def leaderboard_payload(job, limit, offset, include_knocked_out, decision, min_score):
    all_items = leaderboard_sorted(job, include_knocked_out, decision, min_score)
    page = all_items[offset : offset + limit]
    items = []
    for index, app in enumerate(page):
        items.append(
            {
                "rank": offset + index + 1,
                "application_id": app["application_id"],
                "name": None if job["blind_review"] else app["name"],
                "score": app["score"],
                "matched_skills": list(app["matched_skills"] or []),
                "missing_skills": list(app["missing_skills"] or []),
                "years_experience": clean_number(app["years_experience"]),
                "education": app["education"],
                "decision": app["decision"],
                "knocked_out": app["knocked_out"],
                "applied_at": app["applied_at"],
            }
        )
    return {
        "job_id": job["job_id"],
        "blind_review": job["blind_review"],
        "items": items,
        "total": len(all_items),
        "updated_at": job["updated_at"],
    }


def job_stats_payload(job):
    apps = job_applications(job["job_id"])
    queued = sum(1 for app in apps if app["processing_status"] == "QUEUED")
    scored_apps = [app for app in apps if app["processing_status"] == "SCORED"]
    failed = sum(1 for app in apps if app["processing_status"] == "FAILED")
    decisions = {decision: 0 for decision in DECISIONS}
    for app in apps:
        decisions[app["decision"]] = decisions.get(app["decision"], 0) + 1
    scores = [float(app["score"]) for app in scored_apps if app["score"] is not None]
    average = round(sum(scores) / len(scores), 2) if scores else 0.0
    knocked_out = sum(1 for app in scored_apps if app["knocked_out"])
    top = []
    for index, app_id in enumerate(job["_top_ids"][: job["top_n"]]):
        app = APPS.get(app_id)
        if app is not None and app["score"] is not None:
            top.append(
                {
                    "rank": index + 1,
                    "application_id": app_id,
                    "score": app["score"],
                }
            )
    return {
        "job_id": job["job_id"],
        "applications": {
            "total": len(apps),
            "queued": queued,
            "scored": len(scored_apps),
            "failed": failed,
        },
        "decisions": decisions,
        "score_histogram": histogram(scores),
        "average_score": average,
        "knocked_out": knocked_out,
        "top": top,
        "skills": skill_coverage(job, scored_apps),
        "updated_at": job["updated_at"],
    }


def analytics_payload(job):
    apps = job_applications(job["job_id"])
    scored_apps = [app for app in apps if app["processing_status"] == "SCORED"]
    scores = [float(app["score"]) for app in scored_apps if app["score"] is not None]
    decisions = {decision: 0 for decision in DECISIONS}
    education_mix = {key: 0 for key in EDUCATION_RANK}
    for app in apps:
        decisions[app["decision"]] = decisions.get(app["decision"], 0) + 1
    for app in scored_apps:
        education_mix[app["education"]] = education_mix.get(app["education"], 0) + 1
    return {
        "job_id": job["job_id"],
        "funnel": {
            "applied": len(apps),
            "scored": len(scored_apps),
            "shortlisted": decisions.get("SHORTLISTED", 0),
            "hired": decisions.get("HIRED", 0),
        },
        "score_histogram": histogram(scores),
        "skills": skill_coverage(job, scored_apps),
        "average_score": round(sum(scores) / len(scores), 2) if scores else 0.0,
        "median_score": round(statistics.median(scores), 2) if scores else 0.0,
        "education_mix": education_mix,
        "updated_at": job["updated_at"],
    }


def changes_payload(job, after_seq, limit):
    persisted = list(job["_persisted"])
    selected = [change for change in persisted if change["seq"] > after_seq][:limit]
    return {
        "job_id": job["job_id"],
        "changes": [
            {
                "seq": change["seq"],
                "type": change["type"],
                "payload": change["payload"],
                "ts": change["ts"],
            }
            for change in selected
        ],
        "last_seq": SEQ.get(job["job_id"], 0),
    }


def list_applications_route(job, query):
    search = (qs_value(query, "search", "") or "").strip().lower()
    decision = qs_value(query, "decision")
    if decision is not None:
        decision = decision.strip().upper()
        if decision not in DECISIONS:
            raise bad("decision must be NEW|SHORTLISTED|REJECTED|HIRED")
    processing = qs_value(query, "processing_status")
    if processing is not None:
        processing = processing.strip().upper()
        if processing not in ("QUEUED", "SCORED", "FAILED"):
            raise bad("processing_status must be QUEUED|SCORED|FAILED")
    include_ko = qs_bool(query, "include_knocked_out", False)
    min_score = qs_float(query, "min_score", None)
    max_score = qs_float(query, "max_score", None)
    sort = (qs_value(query, "sort", "score") or "score").strip().lower()
    order = (qs_value(query, "order", "desc") or "desc").strip().lower()
    limit = qs_int(query, "limit", 50, 1, 200)
    offset = qs_int(query, "offset", 0, 0)

    apps = []
    for app in job_applications(job["job_id"]):
        if app["knocked_out"] and not include_ko:
            continue
        if decision and app["decision"] != decision:
            continue
        if processing and app["processing_status"] != processing:
            continue
        if min_score is not None or max_score is not None:
            if app["score"] is None:
                continue
            if min_score is not None and float(app["score"]) < min_score:
                continue
            if max_score is not None and float(app["score"]) > max_score:
                continue
        if search:
            haystack = ("%s %s" % (app["name"], app["email"])).lower()
            if search not in haystack:
                continue
        apps.append(app)

    if sort == "score":
        apps.sort(key=lambda app: (float(app["score"] or 0.0), app["applied_at"], app["application_id"]))
    elif sort == "applied_at":
        apps.sort(key=lambda app: (app["applied_at"], app["application_id"]))
    elif sort == "name":
        apps.sort(key=lambda app: ((app["name"] or "").lower(), app["application_id"]))
    else:
        raise bad("sort must be score|applied_at|name")
    if order == "desc":
        if sort == "score":
            apps.sort(key=lambda app: (-float(app["score"] or 0.0), app["applied_at"], app["application_id"]))
        else:
            apps.reverse()
    elif order != "asc":
        raise bad("order must be asc|desc")

    total = len(apps)
    page = apps[offset : offset + limit]
    return {
        "job_id": job["job_id"],
        "items": [application_view(app, job["blind_review"]) for app in page],
        "total": total,
        "limit": limit,
        "offset": offset,
    }


def create_job_route(body):
    with LOCK:
        if not isinstance(body, dict):
            raise bad("job body must be a JSON object")
        raw_id = body.get("job_id")
        if raw_id is None:
            job_id = int(time.time() * 1000)
        else:
            job_id = as_int(raw_id, "job_id")
            if job_id <= 0:
                raise bad("job_id must be positive")
        if job_id in JOBS:
            raise ApiError(409, "CONFLICT", "job %s already exists" % job_id)
        spec = normalize_job_spec(body, job_id)
        timestamp = now_iso()
        job = {
            "job_id": job_id,
            "title": spec["title"],
            "description": spec["description"],
            "location": spec["location"],
            "remote": spec["remote"],
            "requirements": spec["requirements"],
            "weights": spec["weights"],
            "top_n": spec["top_n"],
            "blind_review": spec["blind_review"],
            "status": spec["status"],
            "version": 1,
            "applications_count": 0,
            "closes_at": spec["closes_at"],
            "created_at": timestamp,
            "updated_at": timestamp,
            "_top_ids": [],
            "_top_sig": [],
            "_persisted": [],
            "_token_cache": None,
            "_rescore_remaining": 0,
        }
        JOBS[job_id] = job
        FEED.setdefault(job_id, [])
        SEQ.setdefault(job_id, 0)
        return 201, {"status": "created", "job_id": job_id, "version": 1}


def update_job_route(job_id, body):
    with LOCK:
        job = get_job(job_id)
        if not isinstance(body, dict):
            raise bad("job body must be a JSON object")
        base = {
            "job_id": job["job_id"],
            "title": job["title"],
            "description": job["description"],
            "location": job["location"],
            "remote": job["remote"],
            "required_skills": job["requirements"]["required_skills"],
            "nice_to_have_skills": job["requirements"]["nice_to_have_skills"],
            "min_years_experience": job["requirements"]["min_years_experience"],
            "min_education": job["requirements"]["min_education"],
            "weights": job["weights"],
            "top_n": job["top_n"],
            "blind_review": job["blind_review"],
            "status": job["status"],
            "closes_at": job["closes_at"],
        }
        if "requirements" in body:
            for key in (
                "required_skills",
                "nice_to_have_skills",
                "min_years_experience",
                "min_education",
            ):
                base.pop(key, None)
        base.update(body)
        spec = normalize_job_spec(base, job_id)
        previous_status = job["status"]
        job.update(
            {
                "title": spec["title"],
                "description": spec["description"],
                "location": spec["location"],
                "remote": spec["remote"],
                "requirements": spec["requirements"],
                "weights": spec["weights"],
                "top_n": spec["top_n"],
                "blind_review": spec["blind_review"],
                "status": spec["status"],
                "closes_at": spec["closes_at"],
                "version": job["version"] + 1,
                "updated_at": now_iso(),
                "_token_cache": None,
            }
        )
        if spec["status"] == "CLOSED" and previous_status != "CLOSED":
            emit_change(job_id, "JOB_CLOSED", {"status": "CLOSED"}, persist=True)
        else:
            emit_change(job_id, "JOB_UPDATED", {"version": job["version"]}, persist=True)
        rebuild_top(job)
        return 200, job_view(job)


def list_jobs_route(query):
    status = qs_value(query, "status")
    search = (qs_value(query, "search", "") or "").strip().lower()
    limit = qs_int(query, "limit", 50, 1, 200)
    offset = qs_int(query, "offset", 0, 0)
    jobs = []
    for job in list(JOBS.values()):
        if status and job["status"] != status.strip().upper():
            continue
        if search:
            haystack = " ".join(
                [job["title"], job["description"], job["location"] or ""]
            ).lower()
            if search not in haystack:
                continue
        jobs.append(job)
    jobs.sort(key=lambda job: job["job_id"], reverse=True)
    total = len(jobs)
    page = jobs[offset : offset + limit]
    return {
        "jobs": [job_view(job) for job in page],
        "count": len(page),
        "total": total,
        "limit": limit,
        "offset": offset,
    }


def global_stats_route():
    apps = list(APPS.values())
    return {
        "jobs": len(JOBS),
        "open_jobs": sum(1 for job in list(JOBS.values()) if job["status"] == "OPEN"),
        "applications": len(apps),
        "queued": sum(1 for app in apps if app["processing_status"] == "QUEUED"),
        "scored": sum(1 for app in apps if app["processing_status"] == "SCORED"),
        "failed": sum(1 for app in apps if app["processing_status"] == "FAILED"),
        "uptime_seconds": int(time.time() - START_TIME),
    }


def batch_route(job_id, body):
    with LOCK:
        job = get_job(job_id)
        ensure_open(job)
    if not isinstance(body, dict):
        raise bad("batch body must be a JSON object")
    items = body.get("applications")
    if not isinstance(items, list) or not items:
        raise bad("applications must be a non-empty array")
    if len(items) > 500:
        raise bad("a batch may contain at most 500 applications")
    results = []
    accepted = 0
    rejected = 0
    for item in items:
        app_id = None
        try:
            if isinstance(item, dict):
                app_id = item.get("application_id")
            candidate = _normalize_candidate(item, job_id, True)
            candidate["_cv"] = _cv_meta(
                None,
                "text/plain",
                len(candidate["cv_text"].encode("utf-8")),
                candidate["cv_text"],
                "SUCCESS" if candidate["cv_text"].strip() else "EMPTY",
            )
            status, payload = submit_candidate(job_id, candidate)
            results.append(
                {"application_id": payload["application_id"], "status": "accepted"}
            )
            accepted += 1
        except ApiError as exc:
            rejected += 1
            detail = {"application_id": app_id, "status": "rejected", "error": exc.code}
            results.append(detail)
        except Exception:
            rejected += 1
            results.append(
                {"application_id": app_id, "status": "rejected", "error": "INTERNAL"}
            )
    return 202, {"accepted": accepted, "rejected": rejected, "results": results}


def decision_route(job_id, app_id, body):
    with LOCK:
        job = get_job(job_id)
        ensure_open(job)
        app = get_job_application(job_id, app_id)
        if not isinstance(body, dict):
            raise bad("decision body must be a JSON object")
        decision = body.get("decision")
        if not isinstance(decision, str) or decision.strip().upper() not in DECISIONS:
            raise bad("decision must be NEW|SHORTLISTED|REJECTED|HIRED")
        decision = decision.strip().upper()
        note = body.get("note")
        if note is not None and not isinstance(note, str):
            raise bad("note must be a string or null")
        app["decision"] = decision
        app["decision_note"] = note
        job["updated_at"] = now_iso()
        emit_change(
            job_id,
            "DECISION_CHANGED",
            {
                "application_id": app_id,
                "decision": decision,
                "note": note,
            },
            persist=True,
        )
        return 200, {
            "status": "updated",
            "application_id": app_id,
            "decision": decision,
        }


def single_rescore_route(job_id, app_id):
    with LOCK:
        job = get_job(job_id)
        ensure_open(job)
        app = get_job_application(job_id, app_id)
        app["processing_status"] = "QUEUED"
        app["score"] = None
        app["breakdown"] = None
        app["matched_skills"] = None
        app["missing_skills"] = None
        WORK_QUEUE.put((app_id, True))
        return 202, {
            "status": "queued",
            "application_id": app_id,
            "job_id": job_id,
        }


def job_rescore_route(job_id):
    with LOCK:
        job = get_job(job_id)
        ensure_open(job)
        job["version"] = job["version"] + 1
        job["updated_at"] = now_iso()
        apps = job_applications(job_id)
        job["_rescore_remaining"] = len(apps)
        for app in apps:
            app["processing_status"] = "QUEUED"
            WORK_QUEUE.put((app["application_id"], True))
        if not apps:
            emit_change(
                job_id,
                "RESCORE_COMPLETED",
                {"job_version": job["version"]},
                persist=True,
            )
        return 202, {
            "status": "accepted",
            "job_id": job_id,
            "job_version": job["version"],
        }


def _route_re(pattern):
    return re.compile("^" + re.escape(API) + pattern + "$")


JOB_RE = _route_re(r"/jobs/(\d+)")
PUBLIC_RE = _route_re(r"/jobs/(\d+)/public")
APPS_RE = _route_re(r"/jobs/(\d+)/applications")
BATCH_RE = _route_re(r"/jobs/(\d+)/applications/batch")
APP_RE = _route_re(r"/jobs/(\d+)/applications/([^/]+)")
APP_SCORE_RE = _route_re(r"/jobs/(\d+)/applications/([^/]+)/score")
APP_DECISION_RE = _route_re(r"/jobs/(\d+)/applications/([^/]+)/decision")
RESCORE_RE = _route_re(r"/jobs/(\d+)/rescore")
CLOSE_RE = _route_re(r"/jobs/(\d+)/close")
LEADERBOARD_RE = _route_re(r"/jobs/(\d+)/leaderboard")
CHANGES_RE = _route_re(r"/jobs/(\d+)/changes")
STREAM_RE = _route_re(r"/jobs/(\d+)/stream")
JOB_STATS_RE = _route_re(r"/jobs/(\d+)/stats")
ANALYTICS_RE = _route_re(r"/jobs/(\d+)/analytics")
APPLICATION_RE = _route_re(r"/applications/([^/]+)")


def is_public(method, path):
    if method == "OPTIONS":
        return True
    if path == API + "/health":
        return True
    if path.startswith("/dashboard/"):
        return True
    if method == "GET":
        if PUBLIC_RE.match(path) or LEADERBOARD_RE.match(path) or STREAM_RE.match(path):
            return True
        if APPLICATION_RE.match(path):
            return True
    if method == "POST" and APPS_RE.match(path):
        return True
    return False


def check_auth(handler, method, path):
    if not AUTH_ENABLED or is_public(method, path):
        return
    supplied = handler.headers.get("X-API-Key")
    if supplied != API_KEY:
        raise ApiError(401, "UNAUTHORIZED", "missing or invalid X-API-Key")


class MockServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True


class MockHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "SmartHiringMock/1.0"

    def log_message(self, fmt, *args):
        if VERBOSE:
            sys.stderr.write("%s - %s\n" % (self.address_string(), fmt % args))

    def do_OPTIONS(self):
        self.send_response(204)
        self._cors_headers()
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        self._dispatch("GET")

    def do_POST(self):
        self._dispatch("POST")

    def do_PATCH(self):
        self._dispatch("PATCH")

    def do_PUT(self):
        self._dispatch("PUT")

    def _cors_headers(self):
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header(
            "Access-Control-Allow-Headers", "Content-Type, X-API-Key, Last-Event-ID"
        )
        self.send_header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, OPTIONS")

    def _send_json(self, status, payload):
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self._cors_headers()
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _send_error_json(self, exc):
        payload = {
            "error": {
                "code": exc.code,
                "message": exc.message,
            }
        }
        if exc.details:
            payload["error"]["details"] = exc.details
        self._send_json(exc.status, payload)

    def _read_body(self):
        raw_length = self.headers.get("Content-Length")
        if raw_length is None:
            return b""
        try:
            length = int(raw_length)
        except ValueError:
            raise bad("invalid Content-Length")
        if length < 0:
            raise bad("invalid Content-Length")
        if length > 12 * 1024 * 1024:
            raise ApiError(413, "PAYLOAD_TOO_LARGE", "request body must be <= 12 MB")
        if length == 0:
            return b""
        return self.rfile.read(length)

    def _json_body(self, raw):
        try:
            return json.loads(raw.decode("utf-8") if raw else "{}")
        except (ValueError, UnicodeDecodeError):
            raise bad("request body is not valid JSON")

    def _dispatch(self, method):
        try:
            parsed = urlparse(self.path)
            path = parsed.path
            if len(path) > 1 and path.endswith("/"):
                path = path[:-1]
            query = parse_qs(parsed.query, keep_blank_values=True)

            if path == "/":
                self._send_json(
                    200,
                    {
                        "service": "smart-hiring-mock",
                        "api": API,
                        "dashboard": "/dashboard/{job_id}",
                        "docs": "docs/api-contract.md",
                    },
                )
                return

            if path.startswith("/dashboard/"):
                self._serve_dashboard(path)
                return

            if method == "OPTIONS":
                self.send_response(204)
                self._cors_headers()
                self.send_header("Content-Length", "0")
                self.end_headers()
                return

            if not path.startswith(API + "/"):
                raise ApiError(404, "NOT_FOUND", "route %s was not found" % path)

            check_auth(self, method, path)

            if method == "GET":
                self._handle_get(path, query)
            elif method == "POST":
                self._handle_post(path, query)
            elif method in ("PATCH", "PUT"):
                self._handle_update(path)
            else:
                raise ApiError(404, "NOT_FOUND", "route %s was not found" % path)
        except ApiError as exc:
            self._safe_error(exc)
        except (BrokenPipeError, ConnectionResetError):
            self.close_connection = True
        except Exception:
            traceback.print_exc()
            self._safe_error(ApiError(500, "INTERNAL", "unexpected mock server error"))

    def _safe_error(self, exc):
        try:
            self._send_error_json(exc)
        except (BrokenPipeError, ConnectionResetError, OSError):
            self.close_connection = True

    def _handle_get(self, path, query):
        if path == API + "/health":
            self._send_json(
                200,
                {
                    "status": "ok",
                    "dependencies": {
                        "postgres": "ok",
                        "redis": "ok",
                        "mongo": "ok",
                        "kafka": "ok",
                    },
                    "version": VERSION,
                },
            )
            return
        if path == API + "/stats":
            self._send_json(200, global_stats_route())
            return
        if path == API + "/jobs":
            self._send_json(200, list_jobs_route(query))
            return

        match = STREAM_RE.match(path)
        if match:
            self._serve_stream(int(match.group(1)), query)
            return

        match = PUBLIC_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            self._send_json(200, public_job(job))
            return

        match = LEADERBOARD_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            default_limit = job["top_n"]
            limit = qs_int(query, "limit", default_limit, 1, 100)
            offset = qs_int(query, "offset", 0, 0)
            include_ko = qs_bool(query, "include_knocked_out", False)
            decision = qs_value(query, "decision")
            if decision is not None:
                decision = decision.strip().upper()
                if decision not in DECISIONS:
                    raise bad("decision must be NEW|SHORTLISTED|REJECTED|HIRED")
            min_score = qs_float(query, "min_score", None)
            self._send_json(
                200,
                leaderboard_payload(job, limit, offset, include_ko, decision, min_score),
            )
            return

        match = CHANGES_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            after_seq = qs_int(query, "after_seq", 0, 0)
            limit = qs_int(query, "limit", 100, 1, 500)
            self._send_json(200, changes_payload(job, after_seq, limit))
            return

        match = JOB_STATS_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            self._send_json(200, job_stats_payload(job))
            return

        match = ANALYTICS_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            self._send_json(200, analytics_payload(job))
            return

        match = BATCH_RE.match(path)
        if match:
            raise ApiError(405, "NOT_FOUND", "use POST for this route")

        match = APPS_RE.match(path)
        if match:
            job = get_job(int(match.group(1)))
            self._send_json(200, list_applications_route(job, query))
            return

        match = APP_RE.match(path)
        if match:
            job_id = int(match.group(1))
            app_id = unquote(match.group(2))
            job = get_job(job_id)
            app = get_job_application(job_id, app_id)
            self._send_json(200, application_view(app, job["blind_review"]))
            return

        match = JOB_RE.match(path)
        if match:
            self._send_json(200, job_view(get_job(int(match.group(1)))))
            return

        match = APPLICATION_RE.match(path)
        if match:
            app_id = unquote(match.group(1))
            self._send_json(200, public_application_view(get_application(app_id)))
            return

        raise ApiError(404, "NOT_FOUND", "route %s was not found" % path)

    def _handle_post(self, path, query):
        raw = self._read_body()

        if path == API + "/jobs":
            body = self._json_body(raw)
            status, payload = create_job_route(body)
            self._send_json(status, payload)
            return

        match = BATCH_RE.match(path)
        if match:
            job_id = int(match.group(1))
            body = self._json_body(raw)
            status, payload = batch_route(job_id, body)
            self._send_json(status, payload)
            return

        match = APP_SCORE_RE.match(path)
        if match:
            status, payload = single_rescore_route(
                int(match.group(1)), unquote(match.group(2))
            )
            self._send_json(status, payload)
            return

        match = APP_DECISION_RE.match(path)
        if match:
            body = self._json_body(raw)
            status, payload = decision_route(
                int(match.group(1)), unquote(match.group(2)), body
            )
            self._send_json(status, payload)
            return

        match = RESCORE_RE.match(path)
        if match:
            status, payload = job_rescore_route(int(match.group(1)))
            self._send_json(status, payload)
            return

        match = CLOSE_RE.match(path)
        if match:
            status, payload = update_job_route(
                int(match.group(1)), {"status": "CLOSED"}
            )
            self._send_json(status, payload)
            return

        match = APPS_RE.match(path)
        if match:
            job_id = int(match.group(1))
            job = get_job(job_id)
            ensure_open(job)
            candidate = parse_submission(self.headers.get("Content-Type", ""), raw)
            status, payload = submit_candidate(job_id, candidate)
            self._send_json(status, payload)
            return

        raise ApiError(404, "NOT_FOUND", "route %s was not found" % path)

    def _handle_update(self, path):
        raw = self._read_body()
        match = JOB_RE.match(path)
        if not match:
            raise ApiError(404, "NOT_FOUND", "route %s was not found" % path)
        body = self._json_body(raw)
        status, payload = update_job_route(int(match.group(1)), body)
        self._send_json(status, payload)

    def _write_chunk(self, text):
        self.wfile.write(text.encode("utf-8"))
        self.wfile.flush()

    def _sse_stats_payload(self, job_id):
        job = JOBS.get(job_id)
        if job is None:
            return None
        stats = job_stats_payload(job)
        return {
            "job_id": job_id,
            "queued": stats["applications"]["queued"],
            "scored": stats["applications"]["scored"],
            "knocked_out": stats["knocked_out"],
            "top": [item["application_id"] for item in stats["top"]],
        }

    def _serve_stream(self, job_id, query):
        get_job(job_id)
        after = qs_int(query, "after_seq", 0, 0)
        header_last = self.headers.get("Last-Event-ID")
        if header_last:
            try:
                after = max(after, int(header_last))
            except ValueError:
                pass
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "close")
        self.send_header("X-Accel-Buffering", "no")
        self._cors_headers()
        self.end_headers()
        self.close_connection = True
        next_stats = 0.0
        next_ping = time.time() + 15.0
        try:
            while not STOP.is_set():
                now = time.time()
                wrote = False
                if now >= next_stats:
                    stats = self._sse_stats_payload(job_id)
                    if stats is not None:
                        self._write_chunk(
                            "event: STATS\ndata: %s\n\n"
                            % json.dumps(stats, ensure_ascii=False)
                        )
                        wrote = True
                    next_stats = now + 10.0
                with COND:
                    feed = FEED.get(job_id, [])
                    pending = [change for change in feed if change["seq"] > after]
                for change in pending:
                    data = {
                        "seq": change["seq"],
                        "type": change["type"],
                        "job_id": job_id,
                        "payload": change["payload"],
                        "ts": change["ts"],
                    }
                    self._write_chunk(
                        "id: %d\nevent: %s\ndata: %s\n\n"
                        % (
                            change["seq"],
                            change["type"],
                            json.dumps(data, ensure_ascii=False),
                        )
                    )
                    after = change["seq"]
                    wrote = True
                if now >= next_ping:
                    self._write_chunk(": ping\n\n")
                    wrote = True
                    next_ping = now + 15.0
                if not wrote:
                    with COND:
                        COND.wait(timeout=1.0)
        except (BrokenPipeError, ConnectionResetError, OSError):
            pass

    def _serve_dashboard(self, path):
        match = re.match(r"^/dashboard/(\d+)$", path)
        if not match:
            raise ApiError(404, "NOT_FOUND", "dashboard not found")
        job_id = int(match.group(1))
        get_job(job_id)
        html = DASHBOARD_HTML.replace("__JOB_ID__", str(job_id))
        body = html.encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self._cors_headers()
        self.end_headers()
        self.wfile.write(body)


DASHBOARD_HTML = """<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Smart Hiring - Live Leaderboard</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: ui-sans-serif, system-ui, "Segoe UI", sans-serif;
         background: #0b1020; color: #e6ebf5; }
  header { padding: 22px 28px; border-bottom: 1px solid #1e2a47;
           background: linear-gradient(120deg, #111a33, #0b1020); }
  h1 { margin: 0 0 6px; font-size: 22px; letter-spacing: .4px; }
  .muted { color: #8fa3c8; font-size: 13px; }
  main { padding: 22px 28px 40px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
           gap: 12px; margin-bottom: 20px; }
  .card { background: #111a33; border: 1px solid #1e2a47; border-radius: 10px;
          padding: 12px 14px; }
  .card .label { color: #8fa3c8; font-size: 12px; text-transform: uppercase;
                 letter-spacing: .6px; }
  .card .value { font-size: 22px; font-weight: 650; margin-top: 4px; }
  table { width: 100%; border-collapse: collapse; background: #0e1730;
          border: 1px solid #1e2a47; border-radius: 10px; overflow: hidden; }
  th, td { padding: 9px 12px; text-align: left; border-bottom: 1px solid #17223d;
           font-size: 14px; }
  th { background: #14203d; color: #a9bbdc; font-weight: 600; font-size: 12px;
       text-transform: uppercase; letter-spacing: .5px; }
  tr:last-child td { border-bottom: 0; }
  .score { font-variant-numeric: tabular-nums; font-weight: 650; }
  .bar { height: 8px; background: #1c2a4d; border-radius: 4px; overflow: hidden;
         min-width: 90px; }
  .bar > span { display: block; height: 100%;
                background: linear-gradient(90deg, #f0a23c, #f4d35e); }
  .badge { display: inline-block; padding: 2px 8px; border-radius: 999px;
           font-size: 11px; border: 1px solid #2a3a60; color: #b9c8e6; }
  .b-SHORTLISTED { background: #0f3524; color: #6ee7a8; border-color: #1d5c3d; }
  .b-REJECTED { background: #3a1418; color: #ff9aa2; border-color: #5c1d24; }
  .b-HIRED { background: #12324a; color: #7dd3fc; border-color: #1d5c7a; }
  .ko { color: #ff9aa2; font-weight: 600; }
  #status { margin-left: 12px; }
  .empty { padding: 30px; text-align: center; color: #8fa3c8; }
</style>
</head>
<body>
<header>
  <h1>Smart Hiring &mdash; Live Leaderboard</h1>
  <div class="muted">Job <strong id="jobid">__JOB_ID__</strong>
    <span id="title"></span>
    <span id="status">connecting...</span>
  </div>
</header>
<main>
  <section class="cards" id="cards"></section>
  <table>
    <thead>
      <tr>
        <th style="width:52px">#</th>
        <th style="width:150px">Score</th>
        <th>Candidate</th>
        <th>Matched skills</th>
        <th style="width:90px">Years</th>
        <th style="width:110px">Education</th>
        <th style="width:130px">Decision</th>
      </tr>
    </thead>
    <tbody id="rows"><tr><td colspan="7" class="empty">Loading leaderboard...</td></tr></tbody>
  </table>
</main>
<script>
(function () {
  var JOB_ID = __JOB_ID__;
  var base = "/api/v1";
  var events = 0;
  function esc(value) {
    return String(value === null || value === undefined ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }
  function card(label, value) {
    return '<div class="card"><div class="label">' + esc(label) +
      '</div><div class="value">' + esc(value) + '</div></div>';
  }
  function render(job, board, stats) {
    document.getElementById("title").textContent = " \u00b7 " + (job.title || "");
    var a = stats.applications || {};
    document.getElementById("cards").innerHTML =
      card("Applications", a.total || 0) +
      card("Scored", a.scored || 0) +
      card("Queued", a.queued || 0) +
      card("Knocked out", stats.knocked_out || 0) +
      card("Average score", stats.average_score || 0) +
      card("Status", job.status || "");
    var rows = board.items || [];
    if (!rows.length) {
      document.getElementById("rows").innerHTML =
        '<tr><td colspan="7" class="empty">No scored candidates yet.</td></tr>';
      return;
    }
    var html = "";
    rows.forEach(function (item) {
      var cls = "badge b-" + item.decision;
      var matched = (item.matched_skills || []).join(", ") || "&mdash;";
      html += "<tr>" +
        "<td>" + item.rank + "</td>" +
        '<td><div class="score">' + item.score.toFixed(2) + "</div>" +
        '<div class="bar"><span style="width:' + Math.max(0, Math.min(100, item.score)) + '%"></span></div></td>' +
        "<td>" + esc(item.name) + (item.knocked_out ? ' <span class="ko">KO</span>' : "") + "</td>" +
        '<td class="muted">' + matched + "</td>" +
        "<td>" + item.years_experience + "</td>" +
        "<td>" + esc(item.education) + "</td>" +
        '<td><span class="' + cls + '">' + esc(item.decision) + "</span></td>" +
        "</tr>";
    });
    document.getElementById("rows").innerHTML = html;
  }
  async function refresh() {
    try {
      var responses = await Promise.all([
        fetch(base + "/jobs/" + JOB_ID + "/public"),
        fetch(base + "/jobs/" + JOB_ID + "/leaderboard?limit=50"),
        fetch(base + "/jobs/" + JOB_ID + "/stats")
      ]);
      if (!responses[0].ok || !responses[1].ok || !responses[2].ok) {
        throw new Error("HTTP " + responses.map(function (r) { return r.status; }).join("/"));
      }
      var data = await Promise.all(responses.map(function (r) { return r.json(); }));
      render(data[0], data[1], data[2]);
      document.getElementById("status").textContent =
        "live \u00b7 " + events + " events \u00b7 updated " + new Date().toLocaleTimeString();
    } catch (err) {
      document.getElementById("status").textContent = "backend unavailable: " + err.message;
    }
  }
  var stream = new EventSource(base + "/jobs/" + JOB_ID + "/stream");
  ["TOP_CHANGED", "APPLICATION_SCORED", "DECISION_CHANGED", "JOB_UPDATED",
   "RESCORE_COMPLETED", "JOB_CLOSED", "STATS"].forEach(function (name) {
    stream.addEventListener(name, function () { events += 1; });
  });
  stream.onerror = function () {
    document.getElementById("status").textContent = "stream reconnecting...";
  };
  refresh();
  setInterval(refresh, 2000);
})();
</script>
</body>
</html>
"""


def seed_demo_job():
    body = {
        "job_id": 2001,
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
    status, payload = create_job_route(body)
    return payload


def main(argv=None):
    global AUTH_ENABLED, API_KEY, VERBOSE
    parser = argparse.ArgumentParser(
        description="In-memory reference implementation of the Smart Hiring API v1."
    )
    parser.add_argument("--host", default="0.0.0.0", help="bind address (default 0.0.0.0)")
    parser.add_argument("--port", type=int, default=8081, help="bind port (default 8081)")
    parser.add_argument(
        "--auth",
        type=int,
        choices=[0, 1],
        default=0,
        help="1 enables X-API-Key checks on recruiter routes",
    )
    parser.add_argument(
        "--api-key",
        default="dev-recruiter-key",
        help="API key checked when --auth 1 (default dev-recruiter-key)",
    )
    parser.add_argument(
        "--no-seed", action="store_true", help="do not create demo job 2001 on startup"
    )
    parser.add_argument("--verbose", action="store_true", help="log every HTTP request")
    args = parser.parse_args(argv)

    AUTH_ENABLED = args.auth == 1
    API_KEY = args.api_key
    VERBOSE = args.verbose

    if not args.no_seed:
        seed_demo_job()

    workers = []
    for index in range(4):
        thread = threading.Thread(target=worker_loop, name="score-worker-%d" % index)
        thread.daemon = True
        thread.start()
        workers.append(thread)

    try:
        server = MockServer((args.host, args.port), MockHandler)
    except OSError as exc:
        sys.stderr.write("Could not bind %s:%s - %s\n" % (args.host, args.port, exc))
        return 1
    server.daemon_threads = True
    server.allow_reuse_address = True

    host_for_url = args.host
    if host_for_url in ("0.0.0.0", "::"):
        host_for_url = "localhost"
    base = "http://%s:%d" % (host_for_url, args.port)
    print("=" * 66)
    print(" Smart Hiring mock API - in-memory reference implementation")
    print("=" * 66)
    print(" API base       : %s/api/v1" % base)
    print(" Health         : %s/api/v1/health" % base)
    print(" Jobs           : %s/api/v1/jobs" % base)
    print(" Demo dashboard : %s/dashboard/2001" % base)
    print(" Auth           : %s" % ("ON (X-API-Key required)" if AUTH_ENABLED else "OFF"))
    if AUTH_ENABLED:
        print(" API key        : %s" % API_KEY)
    print(" Demo job       : %s" % ("2001 (Senior Backend Engineer)" if not args.no_seed else "not seeded"))
    print(" Data           : in-memory only; Ctrl+C discards it")
    print("=" * 66)
    sys.stdout.flush()

    try:
        server.serve_forever(poll_interval=0.4)
    except KeyboardInterrupt:
        print("\nShutting down mock server...")
    finally:
        STOP.set()
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
