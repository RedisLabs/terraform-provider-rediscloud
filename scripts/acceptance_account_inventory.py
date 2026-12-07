"""Report visible Redis Cloud acceptance resources following a teardown failure."""

import http.client
import json
import os
import re
import ssl
import sys
from contextlib import closing
from urllib.parse import urlsplit


# These account-scoped list operations return their entire collection.
COLLECTIONS = (
    ("Pro / Active-Active subscription", "/subscriptions", "subscriptions"),
    ("Essentials subscription", "/fixed/subscriptions", "subscriptions"),
    ("Cloud account", "/cloud-accounts", "cloudAccounts"),
    ("ACL user", "/acl/users", "users"),
    ("ACL role", "/acl/roles", "roles"),
    ("Custom ACL rule", "/acl/redisRules", "redisRules"),
    ("Agent Memory store", "/memory-stores", "data"),
)
PAGE_SIZE = 100


class InventoryError(Exception):
    """Only safe, locally constructed messages may be shown in a public job."""


def api_reader(env):
    url = urlsplit(env.get("REDISCLOUD_URL", ""))
    key = env.get("REDISCLOUD_ACCESS_KEY")
    secret = env.get("REDISCLOUD_SECRET_KEY")
    if not key or not secret:
        raise InventoryError("missing account credentials")
    if (
        url.scheme != "https"
        or not url.hostname
        or url.username is not None
        or url.query
        or url.fragment
    ):
        raise InventoryError("invalid Redis Cloud HTTPS endpoint")

    # Never forward credentials to a redirect target. Only the original
    # endpoint receives requests, including when a child collection is paged.
    def get(path):
        try:
            with closing(
                http.client.HTTPSConnection(url.hostname, url.port, timeout=10)
            ) as conn:
                conn.request(
                    "GET",
                    url.path.rstrip("/") + path,
                    headers={
                        "X-Api-Key": key,
                        "X-Api-Secret-Key": secret,
                        "Accept": "application/json",
                    },
                )
                response = conn.getresponse()
                if response.status != 200:
                    raise InventoryError(f"HTTP {response.status}")
                return json.load(response)
        except TimeoutError:
            raise InventoryError("request timed out") from None
        except ssl.SSLError:
            raise InventoryError("TLS connection failed") from None
        except (OSError, http.client.HTTPException):
            raise InventoryError("connection failed") from None
        except (ValueError, UnicodeError):
            raise InventoryError("invalid request or JSON response") from None

    return get


def array(body, key):
    if not isinstance(body, dict) or not isinstance(body.get(key), list):
        raise InventoryError("unexpected response structure")
    return body[key]


def resource_ids(rows, key):
    for row in rows:
        value = row.get(key) if isinstance(row, dict) else None
        if key == "storeId":
            if not isinstance(value, str) or not re.fullmatch(
                r"[A-Za-z0-9_-]{1,128}", value
            ):
                raise InventoryError("invalid store ID")
        elif type(value) is not int or value < 0:
            raise InventoryError("invalid numeric resource ID")
        yield value


def databases(get, path, subscription_id):
    offset = 0
    seen = set()
    while True:
        body = get(
            f"{path}/{subscription_id}/databases?limit={PAGE_SIZE}&offset={offset}"
        )
        if path == "/subscriptions":
            parents = array(body, "subscription")
            parent = parents[0] if len(parents) == 1 else None
        else:
            parent = body.get("subscription") if isinstance(body, dict) else None
        if (
            not isinstance(parent, dict)
            or parent.get("subscriptionId") != subscription_id
        ):
            raise InventoryError("unexpected subscription in database list")
        page = array(parent, "databases")
        for database_id in resource_ids(page, "databaseId"):
            if database_id in seen:
                raise InventoryError("duplicate database ID during pagination")
            seen.add(database_id)
            yield database_id
        if len(page) < PAGE_SIZE:
            return
        offset += len(page)


def report_inventory(get):
    complete = True
    nonempty = False

    def collect(label, iterator):
        nonlocal complete, nonempty
        found = []
        try:
            for value in iterator:
                found.append(value)
        except InventoryError as err:
            print(f"- {label} inventory incomplete ({err}).")
            complete = False
        if found:
            print(f"- {label} IDs: " + ", ".join(str(value) for value in found))
            nonempty = True
        return found

    def collection(path, key):
        rows = array(get(path), key)
        if key == "redisRules":
            # CAPI includes built-in ACL rules even on empty accounts, without a resource ID.
            rows = (
                row
                for row in rows
                if not (isinstance(row, dict) and row.get("isDefault") is True)
            )
        yield from resource_ids(rows, "storeId" if path == "/memory-stores" else "id")

    for label, path, key in COLLECTIONS:
        found = collect(label, collection(path, key))
        if key == "subscriptions":
            for subscription_id in found:
                collect(
                    f"Database in {label} {subscription_id}",
                    databases(get, path, subscription_id),
                )

    if nonempty:
        print("Resources are visible in the queried collections.")
    elif complete:
        print("No resources are visible in the queried collections.")
    else:
        print("Remaining resources unknown.")
    return complete


def main():
    print("### Account inventory after teardown failure\n")
    try:
        get = api_reader(os.environ)
    except (InventoryError, ValueError) as err:
        reason = (
            err
            if isinstance(err, InventoryError)
            else "invalid Redis Cloud HTTPS endpoint"
        )
        print(f"Inventory unavailable ({reason}).")
        return 1
    return 0 if report_inventory(get) else 1


if __name__ == "__main__":
    sys.exit(main())
