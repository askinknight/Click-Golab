# Blog API

REST API สำหรับ web blog ด้วย Go Fiber + PostgreSQL

## Stack

- Go + Fiber
- PostgreSQL ผ่าน `docker compose`
- JWT auth
- OpenTelemetry ส่ง traces/logs/metrics ไป ClickStack/HyperDX

## Run

1. คัดลอกไฟล์ env

```powershell
Copy-Item .env.example .env
```

2. เปิด PostgreSQL

```powershell
docker compose up -d
```

3. รัน API

```powershell
go run ./cmd/api
```

API จะรันที่ `http://localhost:8080`

## Observability

- Backend ส่ง `traces`, `logs`, `metrics` ไป OTLP collector
- ค่า default ชี้ไปที่ `http://192.168.101.2:4318`
- ใช้ ingestion key ที่กำหนดใน `.env`
- Frontend ใช้ HyperDX browser SDK สำหรับ `session replay`, browser `traces`, browser `logs`

## Mock Data

- Seed mock users อัตโนมัติ `3000` รายตอน start ครั้งแรก
- Seed mock posts อัตโนมัติ `180` รายตอน start ครั้งแรก
- Password ของทุก mock user คือ `password123`
- ตัวอย่าง login:
  - `user0001@example.com`
  - `user0100@example.com` (role: `admin`)
  - `user0010@example.com` (role: `editor`)

## Main Endpoints

- `GET /api/v1/health`
- `POST /api/v1/auth/login`
- `GET /api/v1/auth/me`
- `GET /api/v1/users?page=1&limit=20`
- `GET /api/v1/posts?page=1&limit=10&status=published`
- `GET /api/v1/posts/:id`
- `POST /api/v1/posts`
- `PUT /api/v1/posts/:id`
- `DELETE /api/v1/posts/:id`

## Example Login

```json
POST /api/v1/auth/login
{
  "identity": "user0001@example.com",
  "password": "password123"
}
```

## Example Create Post

```json
POST /api/v1/posts
Authorization: Bearer <token>
{
  "title": "My first post",
  "excerpt": "short summary",
  "content": "long content for the blog post",
  "status": "published"
}
```

## Postgres Metrics

- `docker compose` now starts `postgres-exporter`
- local `otel-collector` scrapes PostgreSQL metrics from the exporter
- the collector forwards those metrics to HyperDX / ClickStack using the same OTLP endpoint and ingestion key from `.env`
