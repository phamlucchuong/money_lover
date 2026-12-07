"""Expense-manager tools.

Core functions talk to the Go backend and are shared by two surfaces:
- the FastAPI-mounted MCP server below (external MCP clients), where the
  backend JWT travels as an explicit ``token`` argument;
- the Claude Agent brain in agent.py, which binds the token in a closure
  per chat request so the model never sees it.
"""

from typing import Any

from mcp.server.mcpserver import MCPServer

from .backend import BackendClient

mcp = MCPServer("money-lover")


def _params(**kwargs: Any) -> dict[str, Any]:
    return {k: v for k, v in kwargs.items() if v is not None}


TOKEN_DESC = "Backend JWT from the app login (Authorization Bearer token)."


# ---------------------------------------------------------------- wallets
async def core_list_wallets(client: BackendClient, token: str, page: int = 1, page_size: int = 20) -> Any:
    return await client.get("/api/v1/wallets", token, params={"page": page, "page_size": page_size})


async def core_get_wallet(client: BackendClient, token: str, wallet_id: str) -> Any:
    return await client.get(f"/api/v1/wallets/{wallet_id}", token)


async def core_create_wallet(
    client: BackendClient,
    token: str,
    name: str,
    type: str,
    currency: str,
    amount: int = 0,
    notification: bool = False,
    is_summary: bool = True,
    is_default: bool = False,
    icon: str = "",
    description: str = "",
) -> Any:
    return await client.post("/api/v1/wallets", token, json=_params(
        name=name, type=type, currency=currency, amount=amount,
        notification=notification, is_summary=is_summary,
        is_default=is_default, icon=icon, description=description,
    ))


async def core_update_wallet(client: BackendClient, token: str, wallet_id: str, **fields: Any) -> Any:
    return await client.put(f"/api/v1/wallets/{wallet_id}", token, json=_params(**fields))


async def core_delete_wallet(client: BackendClient, token: str, wallet_id: str) -> Any:
    return await client.delete(f"/api/v1/wallets/{wallet_id}", token)


async def core_transfer_wallet(client: BackendClient, token: str, from_wallet_id: str, to_wallet_id: str, amount: int) -> Any:
    return await client.post("/api/v1/wallets/transfer", token, json={
        "from_wallet_id": from_wallet_id, "to_wallet_id": to_wallet_id, "amount": amount,
    })


async def core_freeze_wallet(client: BackendClient, token: str, wallet_id: str) -> Any:
    return await client.post(f"/api/v1/wallets/{wallet_id}/freeze", token)


async def core_unfreeze_wallet(client: BackendClient, token: str, wallet_id: str) -> Any:
    return await client.post(f"/api/v1/wallets/{wallet_id}/unfreeze", token)


async def core_wallet_summary(client: BackendClient, token: str) -> Any:
    return await client.get("/api/v1/wallets/summary", token)


# ------------------------------------------------------- transaction groups
async def core_list_categories(
    client: BackendClient, token: str, type: str | None = None,
    root_only: bool = False, page: int = 1, page_size: int = 100,
) -> Any:
    return await client.get("/api/v1/transaction-categories", token, params=_params(
        type=type, root_only=str(root_only).lower() if root_only else None,
        page=page, page_size=page_size,
    ))


async def core_category_tree(client: BackendClient, token: str, type: str | None = None) -> Any:
    return await client.get("/api/v1/transaction-categories/tree", token, params=_params(type=type))


async def core_create_category(
    client: BackendClient, token: str, name: str, type: str,
    icon: str = "", description: str = "", parent_id: str | None = None,
) -> Any:
    return await client.post("/api/v1/transaction-categories", token, json=_params(
        name=name, type=type, icon=icon, description=description, parent_id=parent_id,
    ))


async def core_update_category(client: BackendClient, token: str, category_id: str, **fields: Any) -> Any:
    return await client.put(f"/api/v1/transaction-categories/{category_id}", token, json=_params(**fields))


async def core_get_category(client: BackendClient, token: str, category_id: str) -> Any:
    return await client.get(f"/api/v1/transaction-categories/{category_id}", token)


async def core_delete_category(client: BackendClient, token: str, category_id: str) -> Any:
    return await client.delete(f"/api/v1/transaction-categories/{category_id}", token)


# ------------------------------------------------------------ transactions
async def core_list_transactions(client: BackendClient, token: str, **filters: Any) -> Any:
    params = _params(**filters)
    params.setdefault("page", 1)
    params.setdefault("page_size", 20)
    return await client.get("/api/v1/transactions", token, params=params)


async def core_create_transaction(
    client: BackendClient,
    token: str,
    wallet_id: str,
    category_id: str,
    amount: int,
    note: str = "",
    occurred_at: str | None = None,
    exclude_from_report: bool = False,
    attachments: list[str] | None = None,
    debt_direction: str | None = None,
    debt_status: str | None = None,
    related_transaction_id: str | None = None,
) -> Any:
    return await client.post("/api/v1/transactions", token, json=_params(
        wallet_id=wallet_id, category_id=category_id, amount=amount, note=note,
        occurred_at=occurred_at, exclude_from_report=exclude_from_report or None,
        attachments=attachments, debt_direction=debt_direction, debt_status=debt_status,
        related_transaction_id=related_transaction_id,
    ))


async def core_update_transaction(client: BackendClient, token: str, transaction_id: str, **fields: Any) -> Any:
    return await client.put(f"/api/v1/transactions/{transaction_id}", token, json=_params(**fields))


async def core_get_transaction(client: BackendClient, token: str, transaction_id: str) -> Any:
    return await client.get(f"/api/v1/transactions/{transaction_id}", token)


async def core_delete_transaction(client: BackendClient, token: str, transaction_id: str) -> Any:
    return await client.delete(f"/api/v1/transactions/{transaction_id}", token)


async def core_transaction_summary(
    client: BackendClient, token: str, wallet_id: str | None = None,
    date_from: str | None = None, date_to: str | None = None,
) -> Any:
    return await client.get("/api/v1/transactions/summary", token, params=_params(
        wallet_id=wallet_id, date_from=date_from, date_to=date_to,
    ))


# ---------------------------------------------------------------- telegram
async def core_create_telegram_link_code(client: BackendClient, token: str) -> Any:
    return await client.post("/api/v1/telegram/link-code", token)


async def core_get_telegram_account(client: BackendClient, token: str) -> Any:
    return await client.get("/api/v1/telegram/account", token)


async def core_unlink_telegram(client: BackendClient, token: str) -> Any:
    return await client.delete("/api/v1/telegram/account", token)


# ------------------------------------------------------- MCP registration
def register_tools(server: MCPServer, client: BackendClient) -> MCPServer:
    """Expose the core functions as MCP tools (token travels per call)."""

    @server.tool()
    async def list_wallets(token: str, page: int = 1, page_size: int = 20) -> dict:
        """List the user's wallets with balances. token is the backend JWT from the app login."""
        return await core_list_wallets(client, token, page, page_size)

    @server.tool()
    async def get_wallet(token: str, wallet_id: str) -> dict:
        """Get one wallet by ID."""
        return await core_get_wallet(client, token, wallet_id)

    @server.tool()
    async def create_wallet(
        token: str, name: str, type: str, currency: str, amount: int = 0,
        notification: bool = False, is_summary: bool = True, is_default: bool = False,
        icon: str = "", description: str = "",
    ) -> dict:
        """Create a wallet. type is CASH, BANK, E_WALLET, PAYLATER or CREDIT_CARD; currency is VND, USD, EUR, JPY or GBP."""
        return await core_create_wallet(
            client, token, name, type, currency, amount,
            notification, is_summary, is_default, icon, description,
        )

    @server.tool()
    async def update_wallet(
        token: str, wallet_id: str, name: str | None = None, amount: int | None = None,
        notification: bool | None = None, is_summary: bool | None = None,
        is_default: bool | None = None, icon: str | None = None,
        description: str | None = None,
    ) -> dict:
        """Update a wallet (also adjusts its balance via amount). Only pass fields to change."""
        return await core_update_wallet(
            client, token, wallet_id, name=name, amount=amount,
            notification=notification, is_summary=is_summary, is_default=is_default,
            icon=icon, description=description,
        )

    @server.tool()
    async def delete_wallet(token: str, wallet_id: str) -> dict:
        """Soft-delete a wallet. Fails while it is frozen."""
        return await core_delete_wallet(client, token, wallet_id)

    @server.tool()
    async def transfer_wallet(token: str, from_wallet_id: str, to_wallet_id: str, amount: int) -> dict:
        """Move money between two wallets of the same currency."""
        return await core_transfer_wallet(client, token, from_wallet_id, to_wallet_id, amount)

    @server.tool()
    async def freeze_wallet(token: str, wallet_id: str) -> dict:
        """Freeze a wallet to block balance changes."""
        return await core_freeze_wallet(client, token, wallet_id)

    @server.tool()
    async def unfreeze_wallet(token: str, wallet_id: str) -> dict:
        """Unfreeze a wallet."""
        return await core_unfreeze_wallet(client, token, wallet_id)

    @server.tool()
    async def wallet_summary(token: str) -> dict:
        """Totals grouped by currency over wallets counted in the total."""
        return await core_wallet_summary(client, token)

    @server.tool()
    async def list_categories(
        token: str, type: str | None = None, root_only: bool = False,
        page: int = 1, page_size: int = 100,
    ) -> dict:
        """List transaction groups. type is EXPENSE, INCOME or DEBT."""
        return await core_list_categories(client, token, type, root_only, page, page_size)

    @server.tool()
    async def category_tree(token: str, type: str | None = None) -> dict:
        """Transaction groups nested as a parent/children tree."""
        return await core_category_tree(client, token, type)

    @server.tool()
    async def create_category(
        token: str, name: str, type: str, icon: str = "",
        description: str = "", parent_id: str | None = None,
    ) -> dict:
        """Create a transaction group. Children must share the parent type."""
        return await core_create_category(client, token, name, type, icon, description, parent_id)

    @server.tool()
    async def update_category(
        token: str, category_id: str, name: str | None = None, type: str | None = None,
        icon: str | None = None, description: str | None = None,
        parent_id: str | None = None, clear_parent: bool = False,
    ) -> dict:
        """Update a transaction group. Only pass fields to change."""
        fields: dict[str, Any] = {"name": name, "type": type, "icon": icon,
                                  "description": description, "parent_id": parent_id}
        if clear_parent:
            fields["clear_parent"] = True
        return await core_update_category(client, token, category_id, **fields)

    @server.tool()
    async def delete_category(token: str, category_id: str) -> dict:
        """Delete a group. Fails while it has children or transactions."""
        return await core_delete_category(client, token, category_id)

    @server.tool()
    async def get_category(token: str, category_id: str) -> dict:
        """Get one transaction group by ID."""
        return await core_get_category(client, token, category_id)

    @server.tool()
    async def list_transactions(
        token: str, wallet_id: str | None = None, category_id: str | None = None,
        type: str | None = None, date_from: str | None = None, date_to: str | None = None,
        debt_status: str | None = None, exclude_from_report: bool | None = None,
        search: str | None = None, page: int = 1, page_size: int = 20,
    ) -> dict:
        """List transactions with filters (dates are RFC3339)."""
        return await core_list_transactions(
            client, token, wallet_id=wallet_id, category_id=category_id, type=type,
            date_from=date_from, date_to=date_to, debt_status=debt_status,
            exclude_from_report=exclude_from_report, search=search,
            page=page, page_size=page_size,
        )

    @server.tool()
    async def create_transaction(
        token: str, wallet_id: str, category_id: str, amount: int, note: str = "",
        occurred_at: str | None = None, exclude_from_report: bool = False,
        attachments: list[str] | None = None, debt_direction: str | None = None,
        debt_status: str | None = None, related_transaction_id: str | None = None,
    ) -> dict:
        """Record a transaction and update the wallet balance. debt_direction is LEND (cho vay) or COLLECT (thu nợ) for DEBT groups; related_transaction_id links a collection to its loan."""
        return await core_create_transaction(
            client, token, wallet_id, category_id, amount, note, occurred_at,
            exclude_from_report, attachments, debt_direction, debt_status,
            related_transaction_id,
        )

    @server.tool()
    async def update_transaction(
        token: str, transaction_id: str, wallet_id: str | None = None,
        category_id: str | None = None, amount: int | None = None, note: str | None = None,
        occurred_at: str | None = None, exclude_from_report: bool | None = None,
        attachments: list[str] | None = None, clear_attachments: bool = False,
        debt_direction: str | None = None, debt_status: str | None = None,
    ) -> dict:
        """Update a transaction (balance is reversed and re-applied). Only pass fields to change."""
        fields: dict[str, Any] = {"wallet_id": wallet_id, "category_id": category_id,
                                  "amount": amount, "note": note, "occurred_at": occurred_at,
                                  "exclude_from_report": exclude_from_report,
                                  "attachments": attachments, "debt_direction": debt_direction,
                                  "debt_status": debt_status}
        if clear_attachments:
            fields["clear_attachments"] = True
        return await core_update_transaction(client, token, transaction_id, **fields)

    @server.tool()
    async def delete_transaction(token: str, transaction_id: str) -> dict:
        """Delete a transaction and reverse its balance effect."""
        return await core_delete_transaction(client, token, transaction_id)

    @server.tool()
    async def get_transaction(token: str, transaction_id: str) -> dict:
        """Get one transaction by ID."""
        return await core_get_transaction(client, token, transaction_id)

    @server.tool()
    async def transaction_summary(
        token: str, wallet_id: str | None = None,
        date_from: str | None = None, date_to: str | None = None,
    ) -> dict:
        """Totals by type and currency plus net balance (report-excluded transactions ignored)."""
        return await core_transaction_summary(client, token, wallet_id, date_from, date_to)

    @server.tool()
    async def create_telegram_link_code(token: str) -> dict:
        """Create a short-lived code to link a Telegram account (valid 10 minutes)."""
        return await core_create_telegram_link_code(client, token)

    @server.tool()
    async def get_telegram_account(token: str) -> dict:
        """Get the linked Telegram account, if any."""
        return await core_get_telegram_account(client, token)

    @server.tool()
    async def unlink_telegram(token: str) -> dict:
        """Unlink the Telegram account from the current user."""
        return await core_unlink_telegram(client, token)

    return server
