# Money Lover MCP Server + Claude Agent brain

Python (FastAPI) service that exposes the expense-manager domain as MCP
tools and answers natural-language requests through Claude Agent SDK.

## What it provides

- **MCP endpoint** `POST /mcp` (streamable HTTP): 19 tools covering
  wallets (`list/get/create/update/delete/transfer/freeze/unfreeze/summary`),
  transaction groups (`list/tree/create/update/delete`) and transactions
  (`list/create/update/delete/summary`). Every tool takes the user's
  backend JWT as `token` and forwards it as `Authorization: Bearer`,
  so all backend ownership rules still apply.
- **Agent endpoint** `POST /chat {message, token}`: runs one Claude Agent
  turn with an in-process MCP tool server. The token is bound in tool
  closures per request, so the model never sees it.
- **GET /health**: self status plus a best-effort backend probe.

The agent needs `ANTHROPIC_API_KEY` and the `claude` CLI
(`npm i -g @anthropic-ai/claude-code`), same as Claude Agent SDK requires.

## Run locally

```bash
cd mcp-server
python3 -m venv .venv && .venv/bin/pip install -e ".[dev]"
cp .env.example .env   # set BACKEND_URL + ANTHROPIC_API_KEY
BACKEND_URL=http://localhost:8080 .venv/bin/uvicorn app.main:app --port 8001
```

Backend must be running (`make run-be`). Log in via the app to get a JWT,
then:

```bash
curl -X POST localhost:8001/chat \
  -H 'Content-Type: application/json' \
  -d '{"message": "Liệt kê ví của tôi", "token": "<JWT>"}'
```

## Test

```bash
.venv/bin/python -m pytest -q
```

## Docker

```bash
docker build -t money-lover-mcp ./mcp-server
docker run -p 8001:8001 -e BACKEND_URL=http://host.docker.internal:8080 money-lover-mcp
```

## Notes / follow-ups

- The Telegram bot calls the Go backend directly today; routing it
  through `/chat` needs a bot-to-JWT exchange (link code currently only
  maps Telegram IDs, it does not mint JWTs).
- `/chat` is single-turn (no `session_id` passthrough yet); add it when
  multi-turn conversations are needed.
