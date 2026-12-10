# Local Infrastructure Setup

## Prerequisites
- Docker Desktop (running)

## Start Services
```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env.example up -d