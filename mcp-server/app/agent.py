"""Claude Agent SDK brain.

Each chat request builds an in-process MCP tool server whose tools close
over the caller's backend JWT, so the model only ever sees domain
arguments and never the token itself.
"""

from collections.abc import AsyncIterator, Callable
from typing import Any

from claude_agent_sdk import (
    AssistantMessage,
    ClaudeAgentOptions,
    ResultMessage,
    TextBlock,
    ToolUseBlock,
    create_sdk_mcp_server,
    query,
    tool,
)

from . import tools as core
from .backend import BackendClient, BackendError
from .config import AGENT_MAX_TURNS, AGENT_MODEL

SYSTEM_PROMPT = """Bạn là trợ lý quản lý chi tiêu Money Lover, trả lời bằng tiếng Việt.
Bạn có các công cụ ví, nhóm giao dịch, giao dịch và Telegram:
- Dùng list_wallets / get_wallet / wallet_summary cho số dư, list_categories / category_tree để gợi ý nhóm.
- Dùng get_transaction / transaction_summary khi cần chi tiết và tổng hợp.
- Khi tạo giao dịch: hỏi ví, nhóm, số tiền nếu thiếu; số tiền là số nguyên dương (VND không dấu phẩy).
- Nhóm loại DEBT cần debt_direction LEND (cho vay) hoặc COLLECT (thu nợ); thu nợ nên liên kết related_transaction_id tới khoản vay.
- Hành động xóa hoặc đóng băng ví cần xác nhận trước.
- Telegram: dùng get_telegram_account để kiểm tra liên kết, create_telegram_link_code để hướng dẫn liên kết.
- Trình bày số tiền với dấu chấm phân tách nghìn."""


def _schema(*, properties: dict[str, Any], required: list[str]) -> dict[str, Any]:
    return {"type": "object", "properties": properties, "required": required}


def build_sdk_tools(client: BackendClient, token: str) -> list:
    """SDK tool functions with the token bound in closures."""

    @tool("list_wallets", "List the user's wallets with balances.",
          _schema(properties={"page": {"type": "integer"}, "page_size": {"type": "integer"}}, required=[]))
    async def list_wallets(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_list_wallets(client, token, args.get("page", 1), args.get("page_size", 20))}

    @tool("get_wallet", "Get one wallet by ID.",
          _schema(properties={"wallet_id": {"type": "string"}}, required=["wallet_id"]))
    async def get_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_get_wallet(client, token, args["wallet_id"])}

    @tool("wallet_summary", "Totals grouped by currency over wallets counted in the total.", _schema(properties={}, required=[]))
    async def wallet_summary(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_wallet_summary(client, token)}

    @tool("freeze_wallet", "Freeze a wallet to block balance changes.",
          _schema(properties={"wallet_id": {"type": "string"}}, required=["wallet_id"]))
    async def freeze_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_freeze_wallet(client, token, args["wallet_id"])}

    @tool("unfreeze_wallet", "Unfreeze a wallet.",
          _schema(properties={"wallet_id": {"type": "string"}}, required=["wallet_id"]))
    async def unfreeze_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_unfreeze_wallet(client, token, args["wallet_id"])}

    @tool("create_wallet", "Create a wallet. type: CASH, BANK, E_WALLET, PAYLATER, CREDIT_CARD; currency: VND, USD, EUR, JPY, GBP.",
          _schema(properties={
              "name": {"type": "string"}, "type": {"type": "string"}, "currency": {"type": "string"},
              "amount": {"type": "integer"}, "notification": {"type": "boolean"},
              "is_summary": {"type": "boolean"}, "is_default": {"type": "boolean"},
              "icon": {"type": "string"}, "description": {"type": "string"},
          }, required=["name", "type", "currency"]))
    async def create_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_create_wallet(
            client, token, args["name"], args["type"], args["currency"],
            args.get("amount", 0), args.get("notification", False), args.get("is_summary", True),
            args.get("is_default", False), args.get("icon", ""), args.get("description", ""))}

    @tool("update_wallet", "Update a wallet; amount adjusts the balance. Only pass fields to change.",
          _schema(properties={
              "wallet_id": {"type": "string"}, "name": {"type": "string"}, "amount": {"type": "integer"},
              "notification": {"type": "boolean"}, "is_summary": {"type": "boolean"},
              "is_default": {"type": "boolean"}, "icon": {"type": "string"}, "description": {"type": "string"},
          }, required=["wallet_id"]))
    async def update_wallet(args: dict[str, Any]) -> dict[str, Any]:
        fields = {k: v for k, v in args.items() if k != "wallet_id"}
        return {"data": await core.core_update_wallet(client, token, args["wallet_id"], **fields)}

    @tool("delete_wallet", "Soft-delete a wallet.",
          _schema(properties={"wallet_id": {"type": "string"}}, required=["wallet_id"]))
    async def delete_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_delete_wallet(client, token, args["wallet_id"])}

    @tool("transfer_wallet", "Move money between two wallets of the same currency.",
          _schema(properties={
              "from_wallet_id": {"type": "string"}, "to_wallet_id": {"type": "string"}, "amount": {"type": "integer"},
          }, required=["from_wallet_id", "to_wallet_id", "amount"]))
    async def transfer_wallet(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_transfer_wallet(
            client, token, args["from_wallet_id"], args["to_wallet_id"], args["amount"])}

    @tool("category_tree", "Transaction groups nested as a parent/children tree.",
          _schema(properties={"type": {"type": "string"}}, required=[]))
    async def category_tree(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_category_tree(client, token, args.get("type"))}

    @tool("list_categories", "List transaction groups. type is EXPENSE, INCOME or DEBT.",
          _schema(properties={
              "type": {"type": "string"}, "root_only": {"type": "boolean"},
              "page": {"type": "integer"}, "page_size": {"type": "integer"},
          }, required=[]))
    async def list_categories(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_list_categories(
            client, token, args.get("type"), args.get("root_only", False),
            args.get("page", 1), args.get("page_size", 100))}

    @tool("get_category", "Get one transaction group by ID.",
          _schema(properties={"category_id": {"type": "string"}}, required=["category_id"]))
    async def get_category(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_get_category(client, token, args["category_id"])}

    @tool("create_category", "Create a transaction group (EXPENSE, INCOME, DEBT). Children must share the parent type.",
          _schema(properties={
              "name": {"type": "string"}, "type": {"type": "string"}, "icon": {"type": "string"},
              "description": {"type": "string"}, "parent_id": {"type": "string"},
          }, required=["name", "type"]))
    async def create_category(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_create_category(
            client, token, args["name"], args["type"], args.get("icon", ""),
            args.get("description", ""), args.get("parent_id"))}

    @tool("update_category", "Update a transaction group. Only pass fields to change.",
          _schema(properties={
              "category_id": {"type": "string"}, "name": {"type": "string"}, "type": {"type": "string"},
              "icon": {"type": "string"}, "description": {"type": "string"},
              "parent_id": {"type": "string"}, "clear_parent": {"type": "boolean"},
          }, required=["category_id"]))
    async def update_category(args: dict[str, Any]) -> dict[str, Any]:
        fields = {k: v for k, v in args.items() if k not in ("category_id",)}
        return {"data": await core.core_update_category(client, token, args["category_id"], **fields)}

    @tool("delete_category", "Delete a group. Fails while it has children or transactions.",
          _schema(properties={"category_id": {"type": "string"}}, required=["category_id"]))
    async def delete_category(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_delete_category(client, token, args["category_id"])}

    @tool("list_transactions", "List transactions with optional filters (dates are RFC3339).",
          _schema(properties={
              "wallet_id": {"type": "string"}, "category_id": {"type": "string"}, "type": {"type": "string"},
              "date_from": {"type": "string"}, "date_to": {"type": "string"},
              "debt_status": {"type": "string"}, "exclude_from_report": {"type": "boolean"},
              "search": {"type": "string"}, "page": {"type": "integer"}, "page_size": {"type": "integer"},
          }, required=[]))
    async def list_transactions(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_list_transactions(client, token, **args)}

    @tool("get_transaction", "Get one transaction by ID.",
          _schema(properties={"transaction_id": {"type": "string"}}, required=["transaction_id"]))
    async def get_transaction(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_get_transaction(client, token, args["transaction_id"])}

    @tool("create_transaction",
          "Record a transaction and update the wallet balance. debt_direction LEND/COLLECT for DEBT groups; related_transaction_id links a collection to its loan.",
          _schema(properties={
              "wallet_id": {"type": "string"}, "category_id": {"type": "string"}, "amount": {"type": "integer"},
              "note": {"type": "string"}, "occurred_at": {"type": "string"},
              "exclude_from_report": {"type": "boolean"}, "attachments": {"type": "array"},
              "debt_direction": {"type": "string"},
              "debt_status": {"type": "string"}, "related_transaction_id": {"type": "string"},
          }, required=["wallet_id", "category_id", "amount"]))
    async def create_transaction(args: dict[str, Any]) -> dict[str, Any]:
        params = {"note": "", **args}
        return {"data": await core.core_create_transaction(
            client, token, params["wallet_id"], params["category_id"], params["amount"],
            params.get("note", ""), params.get("occurred_at"), params.get("exclude_from_report", False),
            params.get("attachments"), params.get("debt_direction"), params.get("debt_status"),
            params.get("related_transaction_id"))}

    @tool("update_transaction", "Update a transaction (balance is reversed and re-applied). Only pass fields to change.",
          _schema(properties={
              "transaction_id": {"type": "string"}, "wallet_id": {"type": "string"},
              "category_id": {"type": "string"}, "amount": {"type": "integer"}, "note": {"type": "string"},
              "occurred_at": {"type": "string"}, "exclude_from_report": {"type": "boolean"},
              "attachments": {"type": "array"}, "clear_attachments": {"type": "boolean"},
              "debt_direction": {"type": "string"}, "debt_status": {"type": "string"},
          }, required=["transaction_id"]))
    async def update_transaction(args: dict[str, Any]) -> dict[str, Any]:
        fields = {k: v for k, v in args.items() if k != "transaction_id"}
        return {"data": await core.core_update_transaction(client, token, args["transaction_id"], **fields)}

    @tool("delete_transaction", "Delete a transaction and reverse its balance effect.",
          _schema(properties={"transaction_id": {"type": "string"}}, required=["transaction_id"]))
    async def delete_transaction(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_delete_transaction(client, token, args["transaction_id"])}

    @tool("transaction_summary", "Totals by type and currency plus net balance.",
          _schema(properties={
              "wallet_id": {"type": "string"}, "date_from": {"type": "string"}, "date_to": {"type": "string"},
          }, required=[]))
    async def transaction_summary(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_transaction_summary(
            client, token, args.get("wallet_id"), args.get("date_from"), args.get("date_to"))}

    @tool("create_telegram_link_code", "Create a short-lived code to link a Telegram account (valid 10 minutes).",
          _schema(properties={}, required=[]))
    async def create_telegram_link_code(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_create_telegram_link_code(client, token)}

    @tool("get_telegram_account", "Get the linked Telegram account, if any.",
          _schema(properties={}, required=[]))
    async def get_telegram_account(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_get_telegram_account(client, token)}

    @tool("unlink_telegram", "Unlink the Telegram account from the current user.",
          _schema(properties={}, required=[]))
    async def unlink_telegram(args: dict[str, Any]) -> dict[str, Any]:
        return {"data": await core.core_unlink_telegram(client, token)}

    return [list_wallets, get_wallet, wallet_summary, create_wallet, update_wallet, delete_wallet,
            transfer_wallet, freeze_wallet, unfreeze_wallet,
            category_tree, list_categories, create_category, update_category, delete_category,
            get_category, list_transactions, get_transaction, create_transaction, update_transaction,
            delete_transaction, transaction_summary,
            create_telegram_link_code, get_telegram_account, unlink_telegram]


QueryFn = Callable[..., AsyncIterator[Any]]


async def run_chat(
    client: BackendClient,
    token: str,
    message: str,
    query_fn: QueryFn = query,
) -> dict[str, Any]:
    """Run one agent turn. query_fn is injectable for tests."""
    if not token:
        raise BackendError(401, "missing backend token (log in to the app first)")
    sdk_tools = build_sdk_tools(client, token)
    server = create_sdk_mcp_server("money-lover", tools=sdk_tools)
    tool_names = [f"mcp__money-lover__{t.name}" for t in sdk_tools]
    options = ClaudeAgentOptions(
        system_prompt=SYSTEM_PROMPT,
        mcp_servers={"money-lover": server},
        allowed_tools=tool_names,
        permission_mode="bypassPermissions",
        max_turns=AGENT_MAX_TURNS,
        model=AGENT_MODEL,
    )
    texts: list[str] = []
    result_text = ""
    async for msg in query_fn(prompt=message, options=options):
        if isinstance(msg, AssistantMessage):
            for block in msg.content:
                if isinstance(block, TextBlock):
                    texts.append(block.text)
                elif isinstance(block, ToolUseBlock):
                    texts.append(f"[{block.name}]")
        elif isinstance(msg, ResultMessage):
            result_text = msg.result or ""
            if msg.is_error:
                raise RuntimeError(result_text or "agent run failed")
    reply = result_text or "\n".join(texts)
    return {"reply": reply}
