# Pull Request

## Summary

<!-- What changed and why? Link the main design decision. -->

## Related issue

<!-- Use "Closes #12" for the primary issue and "Refs #13" for related work. -->

Closes #

## Type of change

- [ ] Feature
- [ ] Bug fix
- [ ] Refactor
- [ ] Tests
- [ ] Documentation
- [ ] Infrastructure / CI
- [ ] Chore

## How was this tested?

<!-- Exact commands and results. State clearly what was NOT run. Do not claim unrun tests. -->

```bash
# backend
cd backend && go build ./... && go test ./...

# cache (requires local Redis; FLUSHDB is used by tests)
cd cache && go test ./...

# frontend
cd frontend && npm run lint && npm run build
```

## Checklist

- [ ] Code matches `docs/api-contract.md` (routes, fields, statuses, errors, events).
- [ ] Tests added or updated for the changed behaviour.
- [ ] `go test ./...` / `npm run build` pass locally (or the reason is explained above).
- [ ] Documentation updated (`README.md`, `docs/`, environment table).
- [ ] Screenshots or a short recording attached for UI changes.
- [ ] No secrets, credentials, `.env` files, real CVs or candidate PII.
- [ ] No debug prints, commented-out code or unrelated formatting.
- [ ] Migrations include both `.up.sql` and `.down.sql` (if applicable).
- [ ] Loading, empty and error states handled (if UI).
- [ ] Accessibility checked: labels, keyboard navigation, focus states (if UI).
- [ ] Contract changes reviewed by the backend, database and Kafka owners.

## Screenshots / recordings

<!-- Before/after for UI. Redact candidate data. -->

| Before | After |
|---|---|
|  |  |

## Risk and rollback

<!-- What could break? How do we roll back? Any data migration risk? -->

## Reviewer notes

<!-- Where should reviewers focus? Known limitations? -->
