#!/usr/bin/env python3
"""
Validates docs/openapi.yaml structure and (optionally with --live) exercises the
Smart Hiring API contract end-to-end against a running backend server.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

REQUIRED_PATHS = [
    "/health",
    "/stats",
    "/auth/login",
    "/public/jobs",
    "/jobs",
    "/jobs/{job_id}",
    "/jobs/{job_id}/close",
    "/jobs/{job_id}/reopen",
    "/jobs/{job_id}/public",
    "/jobs/{job_id}/applications",
    "/jobs/{job_id}/applications/batch",
    "/applications",
    "/applications/lookup",
    "/applications/{application_id}",
    "/jobs/{job_id}/applications/{application_id}",
    "/jobs/{job_id}/applications/{application_id}/cv",
    "/jobs/{job_id}/applications/{application_id}/score",
    "/jobs/{job_id}/applications/{application_id}/decision",
    "/jobs/{job_id}/rescore",
    "/jobs/{job_id}/leaderboard",
    "/jobs/{job_id}/changes",
    "/jobs/{job_id}/stream",
    "/jobs/{job_id}/stats",
    "/jobs/{job_id}/analytics",
    "/dashboard/{job_id}",
]


def validate_openapi_spec(spec_path: Path) -> None:
    text = spec_path.read_text(encoding="utf-8")
    assert text.startswith("openapi: 3.0.3"), "docs/openapi.yaml must declare openapi: 3.0.3"
    lines = text.splitlines()

    defined_paths: set[str] = set()
    defined_sections: dict[str, set[str]] = {
        "schemas": set(),
        "responses": set(),
        "parameters": set(),
    }
    current_comp_section: str | None = None
    in_paths = False

    for line in lines:
        if line == "paths:":
            in_paths = True
            current_comp_section = None
            continue
        if line == "components:":
            in_paths = False
            continue
        if in_paths and re.match(r"^  (/[^:]+):\s*$", line):
            defined_paths.add(line.strip().rstrip(":"))
        m_sec = re.match(r"^  (schemas|responses|parameters):\s*$", line)
        if not in_paths and m_sec:
            current_comp_section = m_sec.group(1)
            continue
        if not in_paths and re.match(r"^  [a-zA-Z0-9_]+:\s*$", line):
            current_comp_section = None
            continue
        if current_comp_section:
            m_item = re.match(r"^    ([A-Za-z0-9_]+):\s*$", line)
            if m_item:
                defined_sections[current_comp_section].add(m_item.group(1))

    missing_paths = [p for p in REQUIRED_PATHS if p not in defined_paths]
    assert not missing_paths, f"Missing paths in openapi.yaml: {missing_paths}"

    refs = re.findall(r"#/components/(schemas|responses|parameters)/([A-Za-z0-9_]+)", text)
    assert refs, "Expected OpenAPI $ref references"
    unresolved = [
        f"#/components/{sec}/{name}"
        for sec, name in refs
        if name not in defined_sections[sec]
    ]
    assert not unresolved, f"Unresolved OpenAPI $ref targets: {sorted(set(unresolved))}"
    print(f"OPENAPI_SPEC_OK paths={len(defined_paths)} refs={len(refs)}")


def http_json(
    method: str,
    url: str,
    body: dict | None = None,
    headers: dict[str, str] | None = None,
) -> tuple[int, dict]:
    req_headers = {"Accept": "application/json", **(headers or {})}
    data = None
    if body is not None:
        req_headers["Content-Type"] = "application/json"
        data = json.dumps(body).encode("utf-8")
    req = urllib.request.Request(url, data=data, headers=req_headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, json.loads(raw) if raw else {}
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8")
        return err.code, json.loads(raw) if raw else {}


def run_live_contract_tests(base_url: str, admin_password: str) -> None:
    api = base_url.rstrip("/") + "/api/v1"

    # 1. Health & unauthorized error envelope
    status, health = http_json("GET", f"{api}/health")
    assert status == 200 and health.get("status") in ("ok", "degraded"), f"bad health: {status} {health}"

    unauth_status, unauth_body = http_json("GET", f"{api}/jobs")
    assert unauth_status == 401 and unauth_body.get("error", {}).get("code") == "UNAUTHORIZED", (
        f"expected 401 UNAUTHORIZED envelope, got {unauth_status} {unauth_body}"
    )

    login_status, login = http_json(
        "POST",
        f"{api}/auth/login",
        {"username": "admin", "password": admin_password},
    )
    assert login_status == 200 and login.get("api_key"), f"admin login failed: {login_status} {login}"
    auth_hdr = {"X-API-Key": login["api_key"]}

    job_id = int(time.time() * 1000) % 100000 + 900000
    closed_job_id = job_id + 1

    try:
        # 2. Validation error when weights do not sum to 1.0
        bad_code, bad_err = http_json(
            "POST",
            f"{api}/jobs",
            {
                "job_id": job_id,
                "title": "Contract Test Role",
                "description": "Verify weights validation",
                "required_skills": [{"name": "go", "weight": 5, "must_have": True}],
                "weights": {"skills": 0.9, "experience": 0.5, "education": 0.1, "text_similarity": 0.1},
            },
            auth_hdr,
        )
        assert bad_code == 400 and bad_err.get("error", {}).get("code") == "VALIDATION_ERROR", (
            f"expected 400 VALIDATION_ERROR, got {bad_code} {bad_err}"
        )

        # 3. Create open job + closed job
        for jid in (job_id, closed_job_id):
            c_status, _ = http_json(
                "POST",
                f"{api}/jobs",
                {
                    "job_id": jid,
                    "title": f"Contract Engineer {jid}",
                    "description": "Go PostgreSQL Kafka Redis backend services",
                    "required_skills": [
                        {"name": "go", "weight": 5, "must_have": True},
                        {"name": "kafka", "weight": 3, "must_have": False},
                    ],
                    "min_years_experience": 2,
                    "min_education": "BACHELOR",
                    "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
                },
                auth_hdr,
            )
            assert c_status == 201, f"create job {jid} failed: {c_status}"

        cl_status, _ = http_json("POST", f"{api}/jobs/{closed_job_id}/close", None, auth_hdr)
        assert cl_status == 200, f"close job failed: {cl_status}"

        # 4. Closed job rejects submission with 403 JOB_CLOSED
        closed_code, closed_err = http_json(
            "POST",
            f"{api}/jobs/{closed_job_id}/applications",
            {"name": "Closed Test", "email": "closed@example.com", "cv_text": "Go engineer"},
        )
        assert closed_code == 403 and closed_err.get("error", {}).get("code") == "JOB_CLOSED", (
            f"expected 403 JOB_CLOSED, got {closed_code} {closed_err}"
        )

        # 5. 202 Accepted + immediate QUEUED readability
        sub_code, sub = http_json(
            "POST",
            f"{api}/jobs/{job_id}/applications",
            {
                "name": "Top Candidate",
                "email": "top@example.com",
                "skills": ["go", "kafka"],
                "years_experience": 5,
                "education": "MASTER",
                "cv_text": "Senior Go PostgreSQL Kafka Redis backend engineer",
            },
        )
        assert sub_code == 202 and sub.get("status") == "accepted", f"submit failed: {sub_code} {sub}"
        top_id = sub["application_id"]

        st_code, st_body = http_json("GET", f"{api}/applications/{top_id}")
        assert st_code == 200 and st_body.get("processing_status") in ("QUEUED", "SCORED"), (
            f"expected immediate readable status, got {st_code} {st_body}"
        )

        # 6. Duplicate email rejected with 409 DUPLICATE_APPLICATION
        dup_code, dup_err = http_json(
            "POST",
            f"{api}/jobs/{job_id}/applications",
            {
                "name": "Top Candidate Clone",
                "email": "TOP@example.com",
                "cv_text": "Duplicate submission",
            },
        )
        assert dup_code == 409 and dup_err.get("error", {}).get("code") == "DUPLICATE_APPLICATION", (
            f"expected 409 DUPLICATE_APPLICATION, got {dup_code} {dup_err}"
        )

        # 7. Knockout candidate (missing must_have=true 'go')
        ko_code, ko_sub = http_json(
            "POST",
            f"{api}/jobs/{job_id}/applications",
            {
                "name": "KO Candidate",
                "email": "ko@example.com",
                "skills": ["kafka"],
                "years_experience": 4,
                "education": "BACHELOR",
                "cv_text": "Kafka developer",
            },
        )
        assert ko_code == 202, f"ko submit failed: {ko_code} {ko_sub}"
        ko_id = ko_sub["application_id"]

        # Wait for scoring worker to finish both applications
        deadline = time.time() + 15
        while time.time() < deadline:
            _, s1 = http_json("GET", f"{api}/applications/{top_id}")
            _, s2 = http_json("GET", f"{api}/applications/{ko_id}")
            if s1.get("processing_status") == "SCORED" and s2.get("processing_status") == "SCORED":
                break
            time.sleep(0.3)

        # Leaderboard excludes knocked-out candidate by default
        lb_code, lb = http_json("GET", f"{api}/jobs/{job_id}/leaderboard", None, auth_hdr)
        assert lb_code == 200 and len(lb.get("items", [])) == 1, f"leaderboard mismatch: {lb}"
        assert lb["items"][0]["application_id"] == top_id
        top_score_before = lb["items"][0]["score"]

        # 8. Decision + note reflected on tracker without changing score
        dec_note = "Selected for technical interview"
        d_code, d_body = http_json(
            "POST",
            f"{api}/jobs/{job_id}/applications/{top_id}/decision",
            {"decision": "SHORTLISTED", "note": dec_note},
            auth_hdr,
        )
        assert d_code == 200 and d_body.get("decision") == "SHORTLISTED", f"decision failed: {d_code} {d_body}"

        tr_code, tr = http_json("GET", f"{api}/applications/{top_id}")
        assert tr_code == 200 and tr.get("decision") == "SHORTLISTED"
        assert tr.get("decision_note") == dec_note, f"expected tracker decision_note, got {tr}"
        assert tr.get("score") == top_score_before, "decision must not alter candidate score"

        print(f"LIVE_CONTRACT_TESTS_OK job_id={job_id} top_id={top_id} ko_id={ko_id}")
    finally:
        http_json("DELETE", f"{api}/jobs/{job_id}", None, auth_hdr)
        http_json("DELETE", f"{api}/jobs/{closed_job_id}", None, auth_hdr)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--spec", default=str(Path(__file__).resolve().parents[1] / "docs" / "openapi.yaml"))
    parser.add_argument("--live", action="store_true", help="Run live HTTP contract tests against --base-url")
    parser.add_argument("--base-url", default="http://127.0.0.1:8080")
    parser.add_argument("--admin-password", default=os.environ.get("ADMIN_PASSWORD", "admin123"))
    args = parser.parse_args()

    validate_openapi_spec(Path(args.spec))
    if args.live:
        run_live_contract_tests(args.base_url, args.admin_password)
    return 0


if __name__ == "__main__":
    sys.exit(main())
