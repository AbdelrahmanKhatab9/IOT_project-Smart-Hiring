<#
.SYNOPSIS
    Creates the 29 Smart Hiring Platform GitHub issues, labels and milestones.

.DESCRIPTION
    Self-contained PowerShell script for GitHub CLI (gh). It embeds every issue
    definition (title, body, labels, assignee placeholder, milestone and branch),
    checks `gh auth status`, creates missing labels and milestones, skips missing
    assignees, and prints the URL of every created issue.

    This script never runs automatically and never pushes code. Always run with
    -DryRun first. Review the repository and the issue list before creating.

.PARAMETER Repo
    Target repository as owner/name. If omitted, the repository of the current
    directory is used (`gh repo view`).

.PARAMETER DryRun
    Prints what would be created and makes no network writes.

.PARAMETER SkipAssignees
    Creates issues without assignees. Useful before real GitHub handles exist.

.PARAMETER SkipExisting
    Skips issues whose exact title already exists in the repository.

.EXAMPLE
    .\scripts\create_github_issues.ps1 -Repo owner/IOT_project -DryRun

.EXAMPLE
    .\scripts\create_github_issues.ps1 -Repo owner/IOT_project -SkipAssignees

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\create_github_issues.ps1 `
        -Repo owner/IOT_project -DryRun

.NOTES
    Requirements: GitHub CLI 2.40+, authenticated with `gh auth login`.
    Labels/milestones are created only if missing. Assignees are matched by
    login; placeholder handles that do not exist are skipped with a warning.
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $false)]
    [string]$Repo = "",

    [Parameter(Mandatory = $false)]
    [switch]$DryRun,

    [Parameter(Mandatory = $false)]
    [switch]$SkipAssignees,

    [Parameter(Mandatory = $false)]
    [switch]$SkipExisting
)

$ErrorActionPreference = "Stop"

$script:Repo = $Repo
$script:IsDryRun = [bool]$DryRun
$script:SkipAssigneesFlag = [bool]$SkipAssignees
$script:SkipExistingFlag = [bool]$SkipExisting
$script:UserCache = @{}
$script:ExistingLabels = @()
$script:ExistingMilestones = @()
$script:ExistingTitles = @()

$script:LabelColors = @{
    "type/feature"  = "1D76DB"
    "type/chore"    = "FBCA04"
    "type/test"     = "0E8A16"
    "type/docs"     = "5319E7"
    "type/bug"      = "D73A4A"
    "area/backend"  = "C2E0C6"
    "area/frontend" = "F9D0C4"
    "area/database" = "D4C5F9"
    "area/kafka"    = "BFDADC"
    "area/scoring"  = "FEF2C0"
    "area/cache"    = "BFD4F2"
    "area/infra"    = "E6E6E6"
    "area/realtime" = "D93F0B"
    "area/ci"       = "0E8A16"
    "priority/p0"   = "B60205"
    "priority/p1"   = "D93F0B"
    "priority/p2"   = "FBCA04"
}

function Write-Section {
    param([string]$Text)
    Write-Host ""
    Write-Host "== $Text ==" -ForegroundColor Cyan
}

function Get-LabelDescription {
    param([string]$Name)
    if ($Name -like "type/*") { return "Work type: " + $Name.Substring(5) }
    if ($Name -like "area/*") { return "Ownership area: " + $Name.Substring(5) }
    if ($Name -like "priority/*") { return "Priority: " + $Name.Substring(9) }
    return "Smart Hiring Platform label"
}

function Get-LabelColor {
    param([string]$Name)
    if ($script:LabelColors.ContainsKey($Name)) { return $script:LabelColors[$Name] }
    return "EDEDED"
}

function Ensure-Label {
    param([string]$Name)

    if ($script:ExistingLabels -contains $Name) { return }

    if ($script:IsDryRun) {
        Write-Host ("  would create label        {0}" -f $Name) -ForegroundColor DarkGray
        $script:ExistingLabels += $Name
        return
    }

    $color = Get-LabelColor -Name $Name
    $description = Get-LabelDescription -Name $Name
    & gh label create $Name --repo $script:Repo --color $color --description $description 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Warning ("Could not create label '{0}'. It may already exist or permissions are missing." -f $Name)
    }
    else {
        Write-Host ("  created label             {0}" -f $Name) -ForegroundColor Green
    }
    $script:ExistingLabels += $Name
}

function Ensure-Milestone {
    param([string]$Title)

    if ($script:ExistingMilestones -contains $Title) { return }

    if ($script:IsDryRun) {
        Write-Host ("  would create milestone    {0}" -f $Title) -ForegroundColor DarkGray
        $script:ExistingMilestones += $Title
        return
    }

    & gh api "repos/$($script:Repo)/milestones" -f title="$Title" -f state="open" 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Warning ("Could not create milestone '{0}'. It may already exist or permissions are missing." -f $Title)
    }
    else {
        Write-Host ("  created milestone         {0}" -f $Title) -ForegroundColor Green
    }
    $script:ExistingMilestones += $Title
}

function Test-GitHubUser {
    param([string]$Login)

    if ([string]::IsNullOrWhiteSpace($Login)) { return $false }
    if ($script:UserCache.ContainsKey($Login)) { return [bool]$script:UserCache[$Login] }

    & gh api "users/$Login" --silent 2>&1 | Out-Null
    $exists = ($LASTEXITCODE -eq 0)
    $script:UserCache[$Login] = $exists
    return $exists
}

function New-IssueBody {
    param([object]$Issue)

    $builder = New-Object System.Text.StringBuilder

    [void]$builder.AppendLine("## Description")
    [void]$builder.AppendLine()
    [void]$builder.AppendLine($Issue.description)
    [void]$builder.AppendLine()
    [void]$builder.AppendLine(("**Branch:** ``{0}``" -f $Issue.branch))
    [void]$builder.AppendLine()
    [void]$builder.AppendLine("## Tasks")
    [void]$builder.AppendLine()
    foreach ($task in $Issue.tasks) {
        [void]$builder.AppendLine(("- [ ] {0}" -f $task))
    }
    [void]$builder.AppendLine()
    [void]$builder.AppendLine("## Acceptance criteria")
    [void]$builder.AppendLine()
    foreach ($criterion in $Issue.acceptance) {
        [void]$builder.AppendLine(("- [ ] {0}" -f $criterion))
    }
    [void]$builder.AppendLine()
    [void]$builder.AppendLine("## Dependencies")
    [void]$builder.AppendLine()
    [void]$builder.AppendLine($Issue.dependencies)
    [void]$builder.AppendLine()
    [void]$builder.AppendLine("---")
    [void]$builder.AppendLine()
    [void]$builder.AppendLine("*Part of the Smart Hiring Platform backlog. Contract: ``docs/api-contract.md``.*")

    return $builder.ToString().TrimEnd()
}

# ---------------------------------------------------------------------------
# Issue definitions (29)
# ---------------------------------------------------------------------------

$issues = @(

    [pscustomobject]@{
        number       = 1
        title        = "Bootstrap the Go API service"
        labels       = @("type/feature", "area/backend", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M0 Foundation"
        branch       = "feat/1-api-bootstrap"
        description  = "Create the backend Go module and a production-shaped API entrypoint: environment config, router, middleware, health endpoint, graceful shutdown and structured logging. This is the shell every backend issue builds on; do not implement job or application business logic here."
        tasks        = @(
            "Create ``backend/go.mod`` (Go 1.22) and ``backend/cmd/api/main.go``.",
            "Add ``internal/config`` loading every documented environment variable with its default.",
            "Add the ``/api/v1`` router, request ID, logging, panic recovery, CORS and JSON error middleware.",
            "Implement ``GET /health`` with per-dependency status; return HTTP 200 even when an optional dependency is down.",
            "Add graceful shutdown with a bounded drain timeout.",
            "Add a ``GET /stats`` shell wired to a storage interface (no fake numbers).",
            "Document local run and environment defaults."
        )
        acceptance   = @(
            "``cd backend && go build ./...`` succeeds.",
            "``GET /api/v1/health`` returns the documented shape when services are up.",
            "Unknown routes return a JSON 404 envelope.",
            "A handler panic returns 500 INTERNAL and does not kill the process.",
            "``AUTH=1`` without ``X-API-Key`` returns 401 on recruiter routes; public routes stay open.",
            "``go vet ./...`` passes."
        )
        dependencies = "None. Blocks #2, #6, #9 and #20. If importing ``cache/``, add a ``replace`` directive because it is a separate module."
    },

    [pscustomobject]@{
        number       = 2
        title        = "PostgreSQL pool and migration runner"
        labels       = @("type/feature", "area/backend", "area/database", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M0 Foundation"
        branch       = "feat/2-postgres-migrations"
        description  = "Wire PostgreSQL into the API with a bounded connection pool, health check, repositories for jobs/applications/job_changes, and a migration runner controlled by ``AUTO_MIGRATE`` and ``MIGRATIONS_DIR``."
        tasks        = @(
            "Add a pgx pool configured from ``DATABASE_URL`` with connect timeout and pool limits.",
            "Ping on startup and fail fast with a clear error when the database is unreachable.",
            "Apply ``backend/migrations/*.up.sql`` in lexical order and record applied versions.",
            "Honour ``AUTO_MIGRATE=false`` and the ``MIGRATIONS_DIR`` override.",
            "Add context-aware repositories for jobs, applications and job_changes.",
            "Implement batched score updates with ``UPDATE ... FROM (VALUES ...)`` and stale-version protection.",
            "Report PostgreSQL status in ``/health``.",
            "Add query-builder tests and an integration test gated on ``DATABASE_URL``."
        )
        acceptance   = @(
            "A fresh database with ``AUTO_MIGRATE=true`` creates all tables and indexes.",
            "Restarting the API is a no-op.",
            "``AUTO_MIGRATE=false`` starts without applying anything.",
            "Duplicate ``(job_id, email)`` and stale ``scored_version`` are rejected.",
            "Repository tests skip cleanly when ``DATABASE_URL`` is unset.",
            "Pool resources are closed on shutdown."
        )
        dependencies = "#1, #3, #4."
    },

    [pscustomobject]@{
        number       = 3
        title        = "Harden Docker Compose infrastructure"
        labels       = @("type/chore", "area/infra", "priority/p0")
        assignee     = "@member5-redis"
        milestone    = "M0 Foundation"
        branch       = "chore/3-compose-hardening"
        description  = "Make the existing Compose stack reliable for a fresh clone and for the live demo: health checks, named volumes, restart policy, documented ports and a short infrastructure runbook for PostgreSQL 16, MongoDB 7.0, Redis 7.2 and Kafka 3.7 (KRaft)."
        tasks        = @(
            "Validate ``infrastructure/docker-compose.yml`` with ``docker compose config``.",
            "Confirm every service has a health check and ``restart: unless-stopped``.",
            "Confirm named volumes for PostgreSQL, MongoDB, Redis (AOF) and Kafka.",
            "Verify KRaft listeners, controller quorum and host access on 9092.",
            "Document startup order, health checks, logs and ports in ``infrastructure/README.md``.",
            "Ensure ``.env.example`` covers every variable the Compose file reads.",
            "Test a fresh ``down -v`` then ``up -d`` cycle on Windows and Linux/macOS."
        )
        acceptance   = @(
            "All four services report healthy after ``up -d``.",
            "Host ports 5432, 27017, 6379 and 9092 are reachable.",
            "Data survives ``restart`` and ``down``/``up``.",
            "``docker compose config`` reports no warnings.",
            "The infrastructure README is enough to start and reset the stack."
        )
        dependencies = "None. Blocks #2 and every integration test."
    },

    [pscustomobject]@{
        number       = 4
        title        = "Finalise PostgreSQL schema, constraints and indexes"
        labels       = @("type/chore", "area/database", "priority/p0")
        assignee     = "@member3-database"
        milestone    = "M0 Foundation"
        branch       = "feat/4-schema-finalization"
        description  = "Review the three existing migrations against the API contract and database design, close any gaps, and prove the schema moves up and down cleanly. Changes must remain contract-compatible."
        tasks        = @(
            "Map every contract job/application field to a column or JSONB key.",
            "Verify defaults: OPEN, version 1, top_n 10, QUEUED, NEW, knocked_out false.",
            "Verify enum, range and lowercase-email checks.",
            "Verify ``UNIQUE (job_id, email)`` and the ranked partial index.",
            "Add any missing indexes for list, decision, status and changes queries.",
            "Ensure down migrations drop objects in dependency order.",
            "Add a migration test: apply all, insert valid/invalid rows, roll back, re-apply."
        )
        acceptance   = @(
            "``migrate up`` succeeds on an empty database and ``down 1`` is clean.",
            "Invalid enum, top_n and score values are rejected.",
            "Duplicate ``(job_id, email)`` insert fails.",
            "``EXPLAIN`` for the leaderboard query uses ``idx_app_rank``.",
            "No contract field is missing or renamed.",
            "Every migration has up and down files."
        )
        dependencies = "#3. Blocks #2, #5, #12, #15 and #18."
    },

    [pscustomobject]@{
        number       = 5
        title        = "Deterministic seed dataset and SQL smoke checks"
        labels       = @("type/chore", "area/database", "priority/p1")
        assignee     = "@member3-database"
        milestone    = "M0 Foundation"
        branch       = "chore/5-seed-data"
        description  = "Make ``backend/migrations/seed.sql`` the canonical demo dataset: deterministic IDs, job 2001, and applications covering SCORED, QUEUED, knocked-out and tie-break cases. Add repeatable checks that prove the data behaves as expected."
        tasks        = @(
            "Keep job 2001 with required python (must-have), kafka and redis, weights 0.5/0.2/0.1/0.2.",
            "Include at least two scored candidates, one knocked-out, one queued and a tie case.",
            "Keep all inserts idempotent with ``ON CONFLICT DO NOTHING``.",
            "Use valid 64-character ``cv_sha256`` values and lowercase emails.",
            "Add smoke queries for ranking, duplicate email and idempotent replay.",
            "Ensure the seed runs after migrations without changing schema."
        )
        acceptance   = @(
            "Running ``seed.sql`` twice leaves the same row counts.",
            "Ranked query returns the intended order.",
            "Duplicate-email insert fails with the unique constraint.",
            "Replay insert with an existing ``application_id`` fails with the primary key.",
            "The queued application is visible through route 8 immediately.",
            "Demo instructions reference job 2001."
        )
        dependencies = "#4."
    },

    [pscustomobject]@{
        number       = 6
        title        = "Jobs create/read API"
        labels       = @("type/feature", "area/backend", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/6-jobs-api"
        description  = "Implement contract routes 3-6: create, list, get and public job view. Validation must match the contract exactly, including flat and nested skill fields and weights summing to 1.0 plus or minus 0.01."
        tasks        = @(
            "``POST /jobs`` accepts nested or flat skill fields, optional job_id, optional weights and documented defaults.",
            "``GET /jobs`` supports status, search, limit (max 200) and offset with count/total.",
            "``GET /jobs/{job_id}`` returns the full job or 404 NOT_FOUND.",
            "``GET /jobs/{job_id}/public`` omits weights and recruiter-only fields.",
            "Validate education, title/description, positive weights, required skills and top_n 1..100.",
            "Set or invalidate the ``job:{job_id}`` cache on write.",
            "Add handler tests for both create shapes and validation failures."
        )
        acceptance   = @(
            "``POST /jobs`` returns 201 with status created, job_id and version 1.",
            "Weights summing to 0.90 return 400 VALIDATION_ERROR.",
            "Missing job_id generates a millisecond timestamp ID.",
            "List paging returns consistent count and total.",
            "The public view never leaks weights.",
            "Unknown job returns 404 everywhere.",
            "At least five validation failures are tested."
        )
        dependencies = "#1, #2, #4. Blocks #7 and #21."
    },

    [pscustomobject]@{
        number       = 7
        title        = "Application submission: multipart and idempotency"
        labels       = @("type/feature", "area/backend", "area/cache", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/7-submit-application"
        description  = "Implement contract route 7, the highest-risk path: JSON and multipart submissions, CV validation and extraction, atomic email reservation, idempotent replay, best-effort MongoDB storage and event publication. The API must return 202 quickly."
        tasks        = @(
            "Parse JSON (``cv_text`` required) and multipart (file part ``cv``, max 10 MB, PDF/DOCX/TXT).",
            "Validate that the job exists and is OPEN; return 404 or 403 JOB_CLOSED.",
            "Reserve the normalized email with ``cache.Client.ReserveEmail`` and return 409 on duplicates.",
            "Insert a QUEUED row with application_id, lowercased email, ``cv_sha256`` and applied_at.",
            "Confirm the reservation after commit; release it if the insert fails.",
            "Store the CV document in MongoDB best effort and never block acceptance.",
            "Publish ``application.submitted`` with the exact contract shape, keyed by application_id.",
            "Implement idempotent replay and 409 CONFLICT for a changed payload.",
            "Return 413 for files over 10 MB and 415 for unsupported types.",
            "Test duplicate email, replay, closed job, oversized file, unsupported type and empty extraction."
        )
        acceptance   = @(
            "JSON and multipart submissions return 202 with status, application_id, job_id, QUEUED and score null.",
            "``GET /applications/{id}`` works immediately after 202.",
            "A duplicate email with a new ID returns 409 DUPLICATE_APPLICATION.",
            "Replaying the same application_id returns 202 and publishes exactly one event.",
            "Reusing an application_id with changed fields returns 409 CONFLICT.",
            "A 12 MB file returns 413 and a PNG returns 415.",
            "An unreadable CV is accepted and later becomes FAILED.",
            "MongoDB being down does not change the 202.",
            "A unique-constraint race still ends with one row and one 409."
        )
        dependencies = "#6, #9 and the existing cache reservation helpers. Blocks #8, #14, #22 and #27."
    },

    [pscustomobject]@{
        number       = 8
        title        = "Candidate status, batch intake and recruiter application reads"
        labels       = @("type/feature", "area/backend", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/8-application-reads"
        description  = "Implement contract routes 8-11: candidate status, recruiter batch intake, recruiter list with filters/sort/paging, and recruiter detail. Blind-review redaction must be enforced server-side."
        tasks        = @(
            "``GET /applications/{application_id}`` returns the public status view.",
            "``POST /jobs/{job_id}/applications/batch`` accepts up to 500 and processes items independently.",
            "``GET /jobs/{job_id}/applications`` supports search, decision, processing_status, min_score, max_score, include_knocked_out, sort, order, limit and offset.",
            "``GET /jobs/{job_id}/applications/{application_id}`` returns the full record with CV metadata.",
            "Apply blind-review redaction to name, email, phone and location in recruiter views.",
            "Hydrate ``cv`` from MongoDB or null; excerpt is the first 400 characters.",
            "Add tests for filters, sort order, blind review and cross-job access."
        )
        acceptance   = @(
            "Candidate status never exposes PII.",
            "Batch partial success reports per-item errors.",
            "Batch over 500 returns 400 VALIDATION_ERROR.",
            "Recruiter list default sort is score DESC and paging works.",
            "Knocked-out rows are excluded by default.",
            "Blind review nulls all four PII fields in list and detail.",
            "Cross-job application_id returns 404.",
            "A queued row without a score does not break sorting."
        )
        dependencies = "#7. Blocks #15, #19, #24 and #26."
    },

    [pscustomobject]@{
        number       = 9
        title        = "Kafka producer, event contracts and memory fallback"
        labels       = @("type/feature", "area/kafka", "priority/p0")
        assignee     = "@member4-kafka"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/9-event-producer"
        description  = "Build the queue abstraction used by the API: a Kafka producer for applications and rescore, an in-memory implementation, and QUEUE_DRIVER=auto selection. Event JSON must match the contract field for field."
        tasks        = @(
            "Define a Queue interface with PublishApplication, PublishRescore and Close.",
            "Produce applications keyed by application_id and rescore keyed by job_id.",
            "Use KAFKA_TOPIC_APPLICATIONS and KAFKA_TOPIC_RESCORE.",
            "Enable idempotent producer and bounded retries/timeouts.",
            "Implement an in-memory queue with the same semantics.",
            "Resolve auto to Kafka when brokers are reachable at startup, otherwise memory.",
            "Serialize exactly the documented event fields.",
            "Add unit tests for serialization and driver selection."
        )
        acceptance   = @(
            "Each accepted application produces one applications message with the right key.",
            "Rescore messages have the documented shape and a job_id key.",
            "QUEUE_DRIVER=memory never attempts a Kafka connection.",
            "A broker outage does not panic the API.",
            "No event contains fields outside the contract.",
            "Golden JSON tests pass."
        )
        dependencies = "#1. Blocks #7, #10 and #17."
    },

    [pscustomobject]@{
        number       = 10
        title        = "Worker skeleton and Kafka consumer"
        labels       = @("type/feature", "area/kafka", "area/backend", "priority/p0")
        assignee     = "@member4-kafka"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/10-scoring-worker"
        description  = "Create ``backend/cmd/worker`` with a consumer group, graceful shutdown, manual commit after processing and dispatch for rescore. At this milestone the handler may log instead of scoring; #11 and #12 fill it in."
        tasks        = @(
            "Create ``cmd/worker/main.go`` with config, logging and signal handling.",
            "Consume applications and rescore in group KAFKA_GROUP.",
            "Commit offsets only after successful processing; retry transient failures with backoff.",
            "Handle malformed messages without poisoning the partition.",
            "Add a Processor interface so dispatch can be tested without Kafka.",
            "Skip startup with a clear message when QUEUE_DRIVER=memory.",
            "Log topic, partition, offset and application_id.",
            "Document worker run commands."
        )
        acceptance   = @(
            "The worker consumes a published event and logs the identifiers.",
            "Ctrl+C stops consumption and closes the consumer cleanly.",
            "A handler error does not commit the offset.",
            "Malformed JSON does not crash the worker.",
            "Processor dispatch is covered by a fake-queue test.",
            "The consumer group appears in kafka-consumer-groups output."
        )
        dependencies = "#9, #2. Blocks #11, #12 and #17."
    },

    [pscustomobject]@{
        number       = 11
        title        = "Pure scoring engine with unit tests"
        labels       = @("type/feature", "area/scoring", "priority/p0")
        assignee     = "@member4-kafka"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/11-scoring-engine"
        description  = "Implement ``backend/internal/scoring`` exactly as specified: skill normalization and aliases, S/E/D/T components, weights, knockout, breakdown and two-decimal rounding. No database, Kafka or Redis imports."
        tasks        = @(
            "Normalize skills with lowercase, trim, aliases and deduplication.",
            "Compute S from required weights, E from years, D from education ranks and T with Jaccard similarity.",
            "Apply weights, clamp 0..100 and round final_score to two decimals.",
            "Return breakdown, matched skills and missing skills.",
            "Detect knockout on missing must-have skills.",
            "Handle empty CV, empty token sets, zero minimum experience and education NONE.",
            "Add table-driven tests including the Mona Fathy worked example at 96.00."
        )
        acceptance   = @(
            "``go test ./internal/scoring/...`` passes without external services.",
            "Aliases and duplicate skills are covered.",
            "A perfect match scores 100.00 and a total miss scores 0.00.",
            "Knockout is true only when a must-have skill is missing.",
            "A zero minimum experience yields E=1.",
            "Education below requirement yields a fraction, never more than 1.",
            "Rounding boundaries are tested."
        )
        dependencies = "#10 for wiring; the package itself has no I/O dependencies."
    },

    [pscustomobject]@{
        number       = 12
        title        = "Knockout and versioned score persistence"
        labels       = @("type/feature", "area/scoring", "area/database", "priority/p0")
        assignee     = "@member4-kafka"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/12-knockout-versioning"
        description  = "Connect the scoring engine to the worker and persist results: SCORED or FAILED, score, breakdown, matched/missing skills, knocked_out, scored_version and scored_at. Enforce monotonic versions and batch writes."
        tasks        = @(
            "Load the job and application, including cv_text, for each event.",
            "Run the engine and set scored_version to the job version.",
            "Batch updates and never overwrite a newer scored_version.",
            "Mark FAILED when CV text is empty or unusable, logging a reason without PII.",
            "Set scored_at from the database clock.",
            "Handle deleted applications or jobs without infinite retries.",
            "Add integration tests for new, newer and stale versions."
        )
        acceptance   = @(
            "A queued application becomes SCORED with a 0-100 score and full breakdown.",
            "scored_version equals the producing job version.",
            "A duplicate event does not change score or scored_at.",
            "An older version cannot overwrite a newer one.",
            "Empty CV text produces FAILED, not a crash.",
            "Batch updates use one statement per batch.",
            "Tests skip cleanly without DATABASE_URL."
        )
        dependencies = "#8, #11, #4. Blocks #13, #17 and #18."
    },

    [pscustomobject]@{
        number       = 13
        title        = "Atomic Redis ranking integration"
        labels       = @("type/feature", "area/cache", "priority/p0")
        assignee     = "@member5-redis"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/13-redis-ranking"
        description  = "Wire the worker to ``cache.Client.ApplyScore`` so every accepted score updates the leaderboard ZSET, knocked-out ZSET, counters, histogram, sequence and change stream atomically. The Lua script already exists; integrate, test and document it."
        tasks        = @(
            "Call ApplyScore after a successful PostgreSQL score write with the same version.",
            "Verify the member format applied_at_ms:application_id and the negative score encoding.",
            "Verify ranking order for scores, applied_at and application_id.",
            "Verify counters, histogram buckets 0-9 and sequence increments.",
            "Invalidate the application cache on every update.",
            "Treat a Lua return of 0 as stale or redelivered.",
            "Add tests for ties, re-score, knockout moves and concurrency.",
            "Document key layout and read commands."
        )
        acceptance   = @(
            "Redis order matches SQL order for the same dataset.",
            "A lower version after a higher one changes nothing.",
            "A knocked-out score moves to the knocked-out ZSET.",
            "Counters and histogram stay consistent after re-scores.",
            "The change stream receives one entry per accepted score.",
            "Cache tests pass against local Redis and skip when unavailable.",
            "Each update is one atomic EVAL."
        )
        dependencies = "#10, #12 and the existing cache package."
    },

    [pscustomobject]@{
        number       = 14
        title        = "Redis caches and email reservation integration"
        labels       = @("type/feature", "area/cache", "priority/p1")
        assignee     = "@member5-redis"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/14-redis-dedup-cache"
        description  = "Integrate the cache and reservation package into the API: job and application caches with TTLs, the PENDING to CONFIRMED email lifecycle, rollback on database failure, and invalidation on score or decision changes. Redis must never be the only duplicate guard."
        tasks        = @(
            "Cache job reads for one hour and application status for thirty minutes.",
            "Invalidate on score, decision and job writes.",
            "Use ReserveEmail, ConfirmEmail and ReleaseEmail around persistence.",
            "Normalize email before every key.",
            "Fall back to the PostgreSQL unique constraint when Redis is unavailable.",
            "Add tests for reserve, confirm, release, TTL expiry, rollback and Redis-down submission.",
            "Document cache TTLs and reservation semantics."
        )
        acceptance   = @(
            "Concurrent submissions for one email produce exactly one success.",
            "A database failure releases the reservation so the candidate can retry.",
            "A confirmed reservation blocks future duplicates.",
            "Cached reads never serve stale data after an update.",
            "Redis down: submission fails safely or succeeds through the database constraint, with no orphan row.",
            "Tests are deterministic and clean up their keys."
        )
        dependencies = "#7, #13."
    },

    [pscustomobject]@{
        number       = 15
        title        = "Leaderboard API with PostgreSQL fallback"
        labels       = @("type/feature", "area/backend", "area/database", "priority/p0")
        assignee     = "@member3-database"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/15-leaderboard-fallback"
        description  = "Implement contract route 15. Read the Redis ZSET for the normal path, hydrate display fields from PostgreSQL, apply filters, and fall back to an identical PostgreSQL ordering when Redis is unavailable or empty."
        tasks        = @(
            "Implement limit (max 100), offset, include_knocked_out, decision and min_score.",
            "Read the correct ZSET, decode members and hydrate from PostgreSQL.",
            "Return rank, blind_review, items, total and updated_at.",
            "Implement the SQL fallback with score DESC, applied_at ASC, application_id ASC.",
            "Apply blind-review redaction.",
            "Handle missing jobs with 404 and empty jobs with total 0.",
            "Add a parity test between the Redis and SQL paths."
        )
        acceptance   = @(
            "Redis and PostgreSQL return identical order for scores, ties and knockout flags.",
            "Knocked-out candidates are excluded by default in both paths.",
            "Decision and min_score filters work in both paths.",
            "Limits above 100 are clamped or rejected per contract.",
            "Deep offsets return absolute ranks.",
            "A Redis outage produces a correct response, not a 500.",
            "Blind review never exposes names."
        )
        dependencies = "#8, #12, #13, #14."
    },

    [pscustomobject]@{
        number       = 16
        title        = "Change feed, SSE stream and dashboard page"
        labels       = @("type/feature", "area/backend", "area/realtime", "priority/p0")
        assignee     = "@member1-backend"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/16-sse-dashboard"
        description  = "Implement contract routes 16-17 and the dashboard page: durable change polling, an SSE endpoint with replay and heartbeats, and a zero-build dashboard that renders the live leaderboard. The SSE id must be the change sequence."
        tasks        = @(
            "Persist only TOP_CHANGED, DECISION_CHANGED, JOB_UPDATED, RESCORE_COMPLETED and JOB_CLOSED to job_changes.",
            "``GET /jobs/{job_id}/changes`` supports after_seq and limit and returns last_seq.",
            "``GET /jobs/{job_id}/stream`` supports after_seq and Last-Event-ID.",
            "Send STATS on connect and every 10 seconds; send a ping comment every 15 seconds.",
            "Replay missed stream entries, then live-tail; map Lua SCORED to APPLICATION_SCORED.",
            "Use id, event and one-line JSON data fields.",
            "Serve ``/dashboard/{job_id}`` with vanilla HTML and EventSource.",
            "Bound the per-connection buffer and close cleanly."
        )
        acceptance   = @(
            "The first SSE frame is STATS and later ids are monotonic.",
            "Reconnect with Last-Event-ID does not duplicate or skip an event.",
            "after_seq replays the same changes.",
            "Heartbeats arrive within 20 seconds on an idle connection.",
            "APPLICATION_SCORED is streamed but absent from job_changes.",
            "The dashboard updates without reload.",
            "An unknown job closes the stream with an error.",
            "A Redis restart allows a clean reconnect."
        )
        dependencies = "#13, #15. Blocks #19 and #23."
    },

    [pscustomobject]@{
        number       = 17
        title        = "Rescore workflows for jobs and single applications"
        labels       = @("type/feature", "area/cache", "area/kafka", "priority/p1")
        assignee     = "@member5-redis"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/17-rescore"
        description  = "Implement contract routes 12-13 and the worker rescore path. A job rescore increments the scoring version and re-processes all applications in batches; a single rescore re-queues one. Both must be idempotent, and the job-level run emits RESCORE_COMPLETED."
        tasks        = @(
            "``POST /jobs/{job_id}/rescore`` increments jobs.version, returns 202 and publishes with a null application_id.",
            "``POST /jobs/{job_id}/applications/{application_id}/score`` validates ownership and publishes a non-null application_id.",
            "Consume rescore events, page applications in batches, score and write with a strictly greater version.",
            "Ensure a single-application rescore produces a version that the Lua script accepts.",
            "Emit RESCORE_COMPLETED to the stream and job_changes when the job run finishes.",
            "Handle a rescore racing with new applications.",
            "Test version bump, stale rejection and the completion event."
        )
        acceptance   = @(
            "Job rescore returns accepted, job_id and the new job_version.",
            "All applications eventually carry the new scored_version.",
            "An in-flight older score cannot win.",
            "Single-application rescore updates only that application.",
            "RESCORE_COMPLETED is persisted and streamed.",
            "Triggering rescore twice is safe.",
            "Progress is logged without PII."
        )
        dependencies = "#10, #12, #13, #16."
    },

    [pscustomobject]@{
        number       = 18
        title        = "Global stats, job stats and analytics"
        labels       = @("type/feature", "area/database", "area/backend", "priority/p1")
        assignee     = "@member3-database"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/18-stats-analytics"
        description  = "Implement contract routes 2, 18 and 19: global counters, per-job stats and analytics. Queries must be efficient and match the documented shapes, including histogram buckets, skill coverage and median score."
        tasks        = @(
            "``GET /stats`` returns jobs, open jobs, applications, queued, scored, failed and uptime.",
            "``GET /jobs/{job_id}/stats`` returns application counters, decisions, histogram, average, knocked-out, top and skills.",
            "``GET /jobs/{job_id}/analytics`` returns funnel, histogram, skills, average, median and education mix.",
            "Use SQL aggregates with existing indexes.",
            "Define empty-job behaviour and 404 for unknown jobs.",
            "Add query tests against seeded data and EXPLAIN notes.",
            "Document the ten-band histogram rule."
        )
        acceptance   = @(
            "Response keys match the contract exactly.",
            "Counters reconcile with applications and job_changes.",
            "The histogram sums to the scored application count.",
            "Average and median handle zero scored applications.",
            "Skill coverage uses normalized names.",
            "Queries use indexes and stay under 200 ms on seed data.",
            "Unknown jobs return 404."
        )
        dependencies = "#8, #12, #15."
    },

    [pscustomobject]@{
        number       = 19
        title        = "Decision endpoint and DECISION_CHANGED"
        labels       = @("type/feature", "area/backend", "priority/p0")
        assignee     = "@member4-kafka"
        milestone    = "M2 Scoring & Live Ranking"
        branch       = "feat/19-decisions"
        description  = "Implement contract route 14: set NEW, SHORTLISTED, REJECTED or HIRED with an optional note, validate ownership, persist, and emit DECISION_CHANGED to the Redis stream and job_changes so the dashboard and analytics update."
        tasks        = @(
            "Validate the decision enum and application ownership.",
            "Update decision and decision_note and return the documented response.",
            "Append DECISION_CHANGED to the change stream and job_changes.",
            "Include previous and new decisions in the payload.",
            "Ensure decisions survive rescore.",
            "Keep the response free of PII under blind review.",
            "Test every enum, invalid values, cross-job access and event emission."
        )
        acceptance   = @(
            "All four decisions return 200 and persist.",
            "An invalid decision returns 400 VALIDATION_ERROR.",
            "A cross-job application returns 404.",
            "DECISION_CHANGED appears in SSE and job_changes.",
            "The analytics funnel reflects the decision on the next query.",
            "Rescore preserves decisions.",
            "Notes are optional and length-limited.",
            "The change payload contains no PII beyond application_id."
        )
        dependencies = "#8, #16."
    },

    [pscustomobject]@{
        number       = 20
        title        = "React scaffold and typed API client"
        labels       = @("type/feature", "area/frontend", "priority/p0")
        assignee     = "@member2-frontend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/20-frontend-scaffold"
        description  = "Create the React, TypeScript and Vite app with routing, layout, environment config and a typed client for the 19 contract routes. This unblocks the job console, apply form and dashboard while the backend is still landing."
        tasks        = @(
            "Scaffold ``frontend/`` with Vite, React, TypeScript, ESLint and Prettier.",
            "Add routes for jobs, new job, job detail, live board, apply and application status.",
            "Create a typed API client for all contract routes, including error envelope parsing.",
            "Configure VITE_API_BASE_URL and a Vite dev proxy to port 8080.",
            "Add the app shell, navigation, theme tokens, error boundary and 404 page.",
            "Add fetch helpers with loading, error and abort support.",
            "Document install, dev, build and environment variables."
        )
        acceptance   = @(
            "``npm run dev`` renders the shell on port 5173.",
            "``npm run build`` and ``npm run lint`` pass.",
            "The client calls /health and renders the result.",
            "A failed call shows a readable error.",
            "Contract payloads are typed and enums match the API.",
            "Routes are deep-linkable and refresh-safe."
        )
        dependencies = "None for the scaffold; #1 for live integration. Blocks #21-#25."
    },

    [pscustomobject]@{
        number       = 21
        title        = "Recruiter job list and create form"
        labels       = @("type/feature", "area/frontend", "priority/p1")
        assignee     = "@member2-frontend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/21-job-console"
        description  = "Build the recruiter landing experience: list and filter jobs, and create one with required skills, weights, top_n and blind review. Contract v1 has no edit or close route, so the UI must not imply those actions."
        tasks        = @(
            "Build the jobs list with status and search filters and paging.",
            "Build the create form with title, description, location, remote, skills, experience, education, weights and top_n.",
            "Show a live weights sum and disable submit unless it is within tolerance.",
            "Add a skill editor with duplicate validation.",
            "Submit to POST /jobs and navigate to the job page.",
            "Show field-level API errors without losing form state.",
            "Add empty, loading and error states."
        )
        acceptance   = @(
            "Creating a job succeeds against the real API and appears in the list.",
            "Invalid weights and skills are blocked client-side and handled server-side.",
            "Selected filters survive refresh through query parameters.",
            "All inputs have labels and the form is keyboard-operable.",
            "No edit or close buttons are shown.",
            "The list paginates 200 or more jobs."
        )
        dependencies = "#6, #20."
    },

    [pscustomobject]@{
        number       = 22
        title        = "Candidate apply form with CV upload"
        labels       = @("type/feature", "area/frontend", "priority/p0")
        assignee     = "@member2-frontend"
        milestone    = "M1 Intake Pipeline"
        branch       = "feat/22-apply-form"
        description  = "Build the public application page: read the public job, collect candidate details, upload a CV, submit multipart, and show the generated application_id with queued status."
        tasks        = @(
            "Fetch the public job and show required and nice-to-have skills.",
            "Build fields for name, email, phone, location, skills, years, education and CV.",
            "Validate required fields, file size and file type on the client.",
            "Add drag-and-drop upload with progress and removal.",
            "Submit multipart and handle 202, 409, 403, 413, 415 and validation errors.",
            "Show a success screen with application_id and a status link.",
            "Store the generated ID in session storage for safe retry.",
            "Make the layout responsive and errors accessible."
        )
        acceptance   = @(
            "A valid application returns 202 and shows the queued confirmation.",
            "A duplicate email shows a clear message.",
            "Oversized and unsupported files are blocked and also handled server-side.",
            "A closed job shows a friendly state.",
            "Refresh after success recovers the status from the stored ID.",
            "Keyboard-only submission works.",
            "No PII is logged to the console."
        )
        dependencies = "#7, #20."
    },

    [pscustomobject]@{
        number       = 23
        title        = "Live leaderboard dashboard with SSE"
        labels       = @("type/feature", "area/frontend", "area/realtime", "priority/p0")
        assignee     = "@member2-frontend"
        milestone    = "M3 Recruiter Experience"
        branch       = "feat/23-live-dashboard"
        description  = "Build the recruiter live board: ranked candidates, score and breakdown cues, queue and scored counters, connection state, and SSE-driven reordering with reconnect and polling fallback."
        tasks        = @(
            "Load initial data from the leaderboard and stats endpoints.",
            "Create one EventSource per job and parse every documented event type.",
            "Track Last-Event-ID and resync on reconnect.",
            "Show a live, reconnecting or polling badge.",
            "Fall back to polling every 5 seconds after two SSE failures.",
            "Animate rank changes without losing scroll position and respect reduced motion.",
            "Show queued, scored, knocked-out and total counters.",
            "Hide candidate identity under blind review."
        )
        acceptance   = @(
            "A new score reorders the board without a reload.",
            "Killing SSE shows reconnecting and recovers automatically.",
            "Polling keeps the board correct when SSE is unavailable.",
            "Reconnect does not duplicate rows or lose rank changes.",
            "Blind review hides identity.",
            "100 rows render smoothly.",
            "The page works at 1280 px and 768 px."
        )
        dependencies = "#15, #16, #20, #21."
    },

    [pscustomobject]@{
        number       = 24
        title        = "Application detail, blind review and decisions UI"
        labels       = @("type/feature", "area/frontend", "priority/p0")
        assignee     = "@member2-frontend"
        milestone    = "M3 Recruiter Experience"
        branch       = "feat/24-application-detail"
        description  = "Build the application detail view and decision workflow: profile, CV excerpt, score breakdown, matched and missing skills, knockout badge, and decision actions with notes. Blind-review jobs must never render PII."
        tasks        = @(
            "Add a detail route or drawer that fetches the recruiter application.",
            "Render candidate fields, CV excerpt, processing status, score and breakdown bars.",
            "Show matched and missing skills plus the knockout explanation.",
            "Add decision controls with an optional note and optimistic update.",
            "Hide PII for blind review even if the API sends it.",
            "Handle cv null, FAILED extraction, missing score and stale version.",
            "Add single-application rescore with a pending state.",
            "Link back to the live board preserving filters."
        )
        acceptance   = @(
            "Detail loads from the list and from a deep link.",
            "Every decision persists and failed updates roll back.",
            "Blind review renders zero PII.",
            "FAILED and QUEUED states are explained.",
            "Rescore updates the score without a full reload.",
            "Focus is trapped correctly in the drawer.",
            "CV text is never injected as HTML."
        )
        dependencies = "#8, #19, #23."
    },

    [pscustomobject]@{
        number       = 25
        title        = "Analytics and stats UI"
        labels       = @("type/feature", "area/frontend", "priority/p2")
        assignee     = "@member2-frontend"
        milestone    = "M3 Recruiter Experience"
        branch       = "feat/25-analytics-ui"
        description  = "Visualise job stats and analytics: funnel, score histogram, skill coverage, education mix, average and median, and top candidates. Keep it lightweight and honest about empty data."
        tasks        = @(
            "Render the applied, scored, shortlisted and hired funnel.",
            "Render the ten-band score histogram.",
            "Render skill coverage bars with normalized skill names.",
            "Show education mix and average/median cards.",
            "Link top candidates to the detail view.",
            "Add empty states for no applications or scores.",
            "Add refresh and an updated-at timestamp."
        )
        acceptance   = @(
            "Charts match API values with no client-side invention.",
            "An empty job shows zeros or empty states, not NaN.",
            "Values refresh after a decision or rescore.",
            "Charts are readable without color alone.",
            "Bundle impact is documented if a chart library is added.",
            "The page works on a 1280 px laptop without horizontal scroll."
        )
        dependencies = "#18, #23."
    },

    [pscustomobject]@{
        number       = 26
        title        = "Automated test suite and CI"
        labels       = @("type/test", "area/ci", "priority/p0")
        assignee     = "@member6-qa"
        milestone    = "M4 Hardening & Delivery"
        branch       = "test/26-test-suite"
        description  = "Turn manual checks into a repeatable suite: Go unit tests, integration tests with Compose services, frontend tests and build, and CI on push and pull requests. Unit tests must not require Docker; integration tests must skip cleanly when services are absent."
        tasks        = @(
            "Add backend unit tests for validation, scoring, handlers and queue serialization.",
            "Add cache tests for reservation, ranking, stale versions and counters.",
            "Add integration tests for migrations, submission, scoring, leaderboard parity.",
            "Add contract checks for status codes, error envelopes, enums and required fields.",
            "Add frontend tests for the apply form and SSE hook.",
            "Run Go build and test, cache tests with Redis and frontend build in CI.",
            "Publish coverage artifacts and document single-test commands."
        )
        acceptance   = @(
            "``go test ./...`` passes for backend and cache.",
            "``npm run build`` passes.",
            "CI is green on main and on a pull request.",
            "Integration tests skip with a clear message when services are missing.",
            "No test depends on execution order.",
            "The suite catches a broken scoring formula and a duplicate-email regression.",
            "Coverage artifacts are published."
        )
        dependencies = "#8, #13, #19, #23, #25."
    },

    [pscustomobject]@{
        number       = 27
        title        = "Load-test harness and performance report"
        labels       = @("type/test", "area/infra", "priority/p1")
        assignee     = "@member6-qa"
        milestone    = "M4 Hardening & Delivery"
        branch       = "test/27-load-test"
        description  = "Create ``scripts/load_test.py`` to drive ingest and SSE load, measure real latency and throughput, and produce a reproducible report. Never publish invented numbers; include the command, hardware and dataset."
        tasks        = @(
            "Use an async HTTP client to generate unique candidates and CV text.",
            "Support steady, burst and ramp modes with rate, duration, concurrency, job and base URL flags.",
            "Measure accepted, duplicate and error counts plus p50, p95 and p99 latency.",
            "Add an SSE mode for concurrent streams, event counts and reconnect.",
            "Sample Kafka consumer lag.",
            "Emit JSON or CSV results and a markdown summary.",
            "Add a preflight health check and cleanup guidance.",
            "Document the 5k/s burst, 1k/s sustained and latency targets."
        )
        acceptance   = @(
            "``python scripts/load_test.py --help`` documents every flag.",
            "A 30 second smoke run writes a machine-readable report.",
            "Results include environment, commit, command and timestamp.",
            "The harness fails loudly when the API is unhealthy.",
            "Duplicates are counted, not treated as server errors.",
            "The results template is added to docs/testing.md.",
            "No performance claim exists without an attached report."
        )
        dependencies = "#7, #9, #23."
    },

    [pscustomobject]@{
        number       = 28
        title        = "Documentation pack and demo runbook"
        labels       = @("type/docs", "area/frontend", "area/backend", "priority/p1")
        assignee     = "@member6-qa"
        milestone    = "M4 Hardening & Delivery"
        branch       = "docs/28-docs-pack"
        description  = "Make the repository understandable and demo-ready: verify the README, architecture, setup, testing, security and demo documents against the code; add missing examples and screenshots; fix every broken link and stale command."
        tasks        = @(
            "Verify quick start on a clean machine where possible.",
            "Refresh API examples for jobs, submission, status, leaderboard, SSE and decisions.",
            "Add screenshots or a short recording of the dashboard and apply flow.",
            "Check all relative links and anchors.",
            "Document environment variables in one table.",
            "Add troubleshooting entries for real errors.",
            "Write release notes and a known-limitations list."
        )
        acceptance   = @(
            "A new teammate can go from clone to 202 QUEUED using only the docs.",
            "All links resolve and no orphan documents remain.",
            "Commands are copy-pasteable on PowerShell and bash.",
            "Screenshots match the current UI.",
            "The API contract is unchanged unless reviewed by the team.",
            "Known limitations are explicit."
        )
        dependencies = "#1-#27 for content; #29 for the final link pass."
    },

    [pscustomobject]@{
        number       = 29
        title        = "Release hardening, security review and v1.0"
        labels       = @("type/chore", "area/infra", "area/docs", "priority/p0")
        assignee     = "@member6-qa"
        milestone    = "M4 Hardening & Delivery"
        branch       = "chore/29-release-hardening"
        description  = "Final gate before the demo: security review, secrets scan, auth/upload/blind-review checks, demo rehearsal, tag v1.0 and release notes. This issue adds no features."
        tasks        = @(
            "Run a secrets scan and confirm that .env is ignored.",
            "Enable AUTH=1 in a test run and verify 401 and the open candidate routes.",
            "Verify upload limits, MIME checks and that CVs are not served statically.",
            "Verify blind review on list, detail, SSE and logs.",
            "Confirm PII handling in Kafka events and log redaction.",
            "Review rate-limit suggestions and document what is implemented.",
            "Run the full test suite and a load smoke; attach results.",
            "Rehearse the demo twice, including one failure fallback.",
            "Tag v1.0 and publish release notes."
        )
        acceptance   = @(
            "No secrets, credentials or .env files are committed.",
            "Auth, upload and blind-review checks pass with evidence.",
            "CI is green on the release commit.",
            "The demo completes within 10 minutes with the documented fallback.",
            "The v1.0 tag exists and release notes link to docs.",
            "Known limitations are documented honestly.",
            "No P0 or P1 bug is open against the demo path."
        )
        dependencies = "#26, #27, #28."
    }
)

# ---------------------------------------------------------------------------
# Preflight
# ---------------------------------------------------------------------------

Write-Section "Smart Hiring issue automation"

if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
    throw "GitHub CLI (gh) was not found. Install it from https://cli.github.com/ and run 'gh auth login'."
}

& gh auth status 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) {
    if ($script:IsDryRun) {
        Write-Warning "gh is not authenticated. Dry run will print the plan, but creating issues later requires 'gh auth login'."
    }
    else {
        throw "GitHub CLI is not authenticated. Run 'gh auth login' and retry."
    }
}

if ([string]::IsNullOrWhiteSpace($script:Repo)) {
    $detected = & gh repo view --json nameWithOwner --jq ".nameWithOwner" 2>$null
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace("$detected")) {
        throw "Could not detect the repository. Pass -Repo owner/name explicitly."
    }
    $script:Repo = "$detected".Trim()
}

if ($script:Repo -notmatch "^[^/]+/[^/]+$") {
    throw "Repo must use the owner/name form, for example 'my-org/IOT_project'."
}

Write-Host ("Repository: {0}" -f $script:Repo)
Write-Host ("Mode:       {0}" -f $(if ($script:IsDryRun) { "DRY RUN (no writes)" } else { "CREATE" }))
Write-Host ("Issues:     {0}" -f $issues.Count)

if ($issues.Count -ne 29) {
    throw ("Expected 29 issue definitions, found {0}." -f $issues.Count)
}

# Read existing metadata only in create mode. Dry runs stay network-light.
if (-not $script:IsDryRun) {
    $script:ExistingLabels = @(& gh label list --repo $script:Repo --limit 200 --json name --jq ".[].name" 2>$null)
    if ($LASTEXITCODE -ne 0) {
        throw "Could not list labels. Check repository permissions and that gh is authenticated."
    }

    $script:ExistingMilestones = @(& gh api "repos/$($script:Repo)/milestones?state=all&per_page=100" --jq ".[].title" 2>$null)
    if ($LASTEXITCODE -ne 0) {
        throw "Could not list milestones. Check repository permissions."
    }

    if ($script:SkipExistingFlag) {
        $script:ExistingTitles = @(& gh issue list --repo $script:Repo --state all --limit 500 --json title --jq ".[].title" 2>$null)
        if ($LASTEXITCODE -ne 0) {
            Write-Warning "Could not list existing issues; -SkipExisting will be ignored."
            $script:ExistingTitles = @()
        }
    }
}

# ---------------------------------------------------------------------------
# Labels and milestones
# ---------------------------------------------------------------------------

Write-Section "Labels and milestones"

$allLabels = @($issues | ForEach-Object { $_.labels } | Sort-Object -Unique)
foreach ($label in $allLabels) {
    Ensure-Label -Name $label
}

$allMilestones = @($issues | ForEach-Object { $_.milestone } | Sort-Object -Unique)
foreach ($milestone in $allMilestones) {
    Ensure-Milestone -Title $milestone
}

# ---------------------------------------------------------------------------
# Issues
# ---------------------------------------------------------------------------

Write-Section "Issues"

$createdUrls = @()

foreach ($issue in $issues) {
    Write-Host ""
    Write-Host ("[{0}/{1}] #{2} {3}" -f $issue.number, $issues.Count, $issue.number, $issue.title) -ForegroundColor White
    Write-Host ("         branch:    {0}" -f $issue.branch) -ForegroundColor DarkGray
    Write-Host ("         milestone: {0}" -f $issue.milestone) -ForegroundColor DarkGray
    Write-Host ("         labels:    {0}" -f ($issue.labels -join ", ")) -ForegroundColor DarkGray
    Write-Host ("         assignee:  {0}" -f $issue.assignee) -ForegroundColor DarkGray

    if ($script:SkipExistingFlag -and $script:ExistingTitles -contains $issue.title) {
        Write-Host "         skipped:   an issue with this exact title already exists" -ForegroundColor Yellow
        continue
    }

    $assigneeLogin = ""
    if (-not $script:SkipAssigneesFlag) {
        $assigneeLogin = $issue.assignee.Replace("@", "")
        if ($script:IsDryRun) {
            Write-Host ("         would assign to {0}" -f $assigneeLogin) -ForegroundColor DarkGray
        }
        elseif (-not (Test-GitHubUser -Login $assigneeLogin)) {
            Write-Warning ("Assignee '{0}' does not exist; creating without an assignee." -f $assigneeLogin)
            $assigneeLogin = ""
        }
    }

    if ($script:IsDryRun) {
        Write-Host ("         body:      {0} tasks, {1} acceptance criteria" -f $issue.tasks.Count, $issue.acceptance.Count) -ForegroundColor DarkGray
        continue
    }

    $body = New-IssueBody -Issue $issue

    $ghArgs = @(
        "issue", "create",
        "--repo", $script:Repo,
        "--title", $issue.title,
        "--body", $body,
        "--milestone", $issue.milestone
    )

    foreach ($label in $issue.labels) {
        $ghArgs += @("--label", $label)
    }

    if (-not [string]::IsNullOrWhiteSpace($assigneeLogin)) {
        $ghArgs += @("--assignee", $assigneeLogin)
    }

    $url = & gh @ghArgs
    if ($LASTEXITCODE -ne 0) {
        Write-Warning ("Failed to create issue #{0}: {1}" -f $issue.number, $issue.title)
        continue
    }

    $createdUrls += "$url".Trim()
    Write-Host ("         created:   {0}" -f "$url".Trim()) -ForegroundColor Green
}

# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------

Write-Section "Summary"

if ($script:IsDryRun) {
    Write-Host ("Dry run complete. {0} issues would be created in {1}." -f $issues.Count, $script:Repo) -ForegroundColor Cyan
    Write-Host "Run again without -DryRun to create them." -ForegroundColor Cyan
}
else {
    Write-Host ("Created {0} of {1} issues." -f $createdUrls.Count, $issues.Count) -ForegroundColor Cyan
    foreach ($url in $createdUrls) {
        Write-Host (" - {0}" -f $url) -ForegroundColor Gray
    }
    if ($createdUrls.Count -ne $issues.Count) {
        Write-Host "Some issues were skipped or failed. Review the warnings above." -ForegroundColor Yellow
    }
}

Write-Host ""
Write-Host "Next: replace assignee placeholders, add the issues to the project board, and create the branches listed in docs/issue-backlog.md." -ForegroundColor DarkGray
