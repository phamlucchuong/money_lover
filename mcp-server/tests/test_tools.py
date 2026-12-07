import httpx
import pytest

from app import tools
from app.backend import BackendClient, BackendError


def make_client(handler) -> BackendClient:
    return BackendClient(base_url="http://backend.test", transport=httpx.MockTransport(handler))


def ok(data):
    return httpx.Response(200, json={"data": data, "timestamp": "t"})


def err(status, message):
    return httpx.Response(status, json={
        "data": None, "timestamp": "t",
        "error": {"code": status, "message": message, "status": status},
    })


@pytest.mark.asyncio
async def test_create_wallet_forwards_payload():
    seen = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["method"] = request.method
        seen["path"] = request.url.path
        import json as js
        seen["body"] = js.loads(request.content.decode())
        return ok({"id": "w1"})

    client = make_client(handler)
    out = await tools.core_create_wallet(client, "tok", "Cash", "CASH", "VND", amount=1000)
    assert out == {"id": "w1"}
    assert seen["method"] == "POST"
    assert seen["path"] == "/api/v1/wallets"
    assert seen["body"]["name"] == "Cash"
    assert seen["body"]["amount"] == 1000
    await client.close()


@pytest.mark.asyncio
async def test_create_transaction_debt_link():
    seen = {}

    def handler(request: httpx.Request) -> httpx.Response:
        import json as js
        seen["body"] = js.loads(request.content.decode())
        return ok({"id": "t1"})

    client = make_client(handler)
    out = await tools.core_create_transaction(
        client, "tok", "w1", "c1", 400,
        debt_direction="COLLECT", related_transaction_id="t0",
    )
    assert out == {"id": "t1"}
    assert seen["body"]["debt_direction"] == "COLLECT"
    assert seen["body"]["related_transaction_id"] == "t0"
    # unset optionals are dropped
    assert "occurred_at" not in seen["body"]
    await client.close()


@pytest.mark.asyncio
async def test_backend_error_propagates():
    def handler(request: httpx.Request) -> httpx.Response:
        return err(403, "wallet is frozen")

    client = make_client(handler)
    with pytest.raises(BackendError) as exc:
        await tools.core_delete_wallet(client, "tok", "w1")
    assert exc.value.status == 403
    await client.close()


@pytest.mark.asyncio
async def test_list_transactions_filters():
    seen = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["query"] = dict(request.url.params)
        return ok([])

    client = make_client(handler)
    await tools.core_list_transactions(client, "tok", wallet_id="w1", type="EXPENSE")
    assert seen["query"]["wallet_id"] == "w1"
    assert seen["query"]["type"] == "EXPENSE"
    assert seen["query"]["page"] == "1"
    await client.close()


@pytest.mark.asyncio
async def test_summary_and_tree_paths():
    paths = []

    def handler(request: httpx.Request) -> httpx.Response:
        paths.append(request.url.path)
        return ok({})

    client = make_client(handler)
    await tools.core_wallet_summary(client, "tok")
    await tools.core_category_tree(client, "tok", "EXPENSE")
    await tools.core_transaction_summary(client, "tok", wallet_id="w1")
    assert paths == [
        "/api/v1/wallets/summary",
        "/api/v1/transaction-categories/tree",
        "/api/v1/transactions/summary",
    ]
    await client.close()


@pytest.mark.asyncio
async def test_get_single_paths():
    paths = []

    def handler(request: httpx.Request) -> httpx.Response:
        paths.append(request.url.path)
        return ok({"id": "x"})

    client = make_client(handler)
    await tools.core_get_wallet(client, "tok", "w1")
    await tools.core_get_category(client, "tok", "c1")
    await tools.core_get_transaction(client, "tok", "t1")
    assert paths == [
        "/api/v1/wallets/w1",
        "/api/v1/transaction-categories/c1",
        "/api/v1/transactions/t1",
    ]
    await client.close()


@pytest.mark.asyncio
async def test_telegram_paths():
    seen = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen.append((request.method, request.url.path))
        return ok({"linked": False})

    client = make_client(handler)
    await tools.core_create_telegram_link_code(client, "tok")
    await tools.core_get_telegram_account(client, "tok")
    await tools.core_unlink_telegram(client, "tok")
    assert seen == [
        ("POST", "/api/v1/telegram/link-code"),
        ("GET", "/api/v1/telegram/account"),
        ("DELETE", "/api/v1/telegram/account"),
    ]
    await client.close()
