#!/usr/bin/env python3
"""Checks the first path on a running Docker dev.

    make dev          in one terminal
    make dev-check    in another

Mails are in mockhub. Or on staging (kubectl port-forward -n mockhub svc/mockhub 8053). Its token is in the secret mockhub:

    BASE_URL=http://podzone.example.com BASE_DOMAIN=podzone.example.com MOCKHUB_URL=http://localhost:8053 MOCKHUB_TOKEN=... make dev-check

Somebody signs up at the address without a workspace, makes two workspaces, and stores and a partner in the first. The
script tries to reach them from the second, also with the first one named in the X-Tenant-ID header or by its
address. Then somebody is invited, gets a role in one store and tries to reach the other.
"""

import base64
import http.client
import json
import os
import re
import struct
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
import zlib

BASE = os.environ.get("BASE_URL", "http://localhost:8090")
MOCKHUB = os.environ.get("MOCKHUB_URL", "http://localhost:8053")
DOMAIN = os.environ.get("BASE_DOMAIN", "localhost")
failed = 0


def call(method, path, body=None, token=None, tenant=None, base=BASE, host=None):
    request = urllib.request.Request(base + path, method=method)
    request.add_header("Content-Type", "application/json")
    if body is not None:
        request.data = json.dumps(body).encode()
    if token:
        request.add_header("Authorization", "Bearer " + token)
    if tenant:
        request.add_header("X-Tenant-ID", tenant)
    if host:
        request.add_header("Host", host)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            status, raw = response.status, response.read()
    except urllib.error.HTTPError as error:
        status, raw = error.code, error.read()
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, raw.decode(errors="replace")


def decide(path, decision, host):
    """Presses a button on the page for the payment."""
    scheme, server = BASE.split("://")
    kind = http.client.HTTPSConnection if scheme == "https" else http.client.HTTPConnection
    connection = kind(server, timeout=30)
    form = {"Host": host, "Content-Type": "application/x-www-form-urlencoded"}
    connection.request("POST", path, "decision=" + decision, form)
    answer = connection.getresponse()
    answer.read()
    connection.close()
    return answer.status, answer.getheader("Location")


def check(name, passed, got=""):
    global failed
    failed += not passed
    print("ok  " if passed else "FAIL", name, "" if passed else str(got)[:400])


def need(name, passed, got):
    check(name, passed, got)
    if not passed:
        sys.exit("The rest needs this step.")


def until(read, seconds):
    end = time.time() + seconds
    while True:
        value = read()
        if value or time.time() > end:
            return value
        time.sleep(1)


def soon(read, enough, seconds):
    """The first answer that is enough, or the last one."""
    end = time.time() + seconds
    while True:
        value = read()
        if enough(value) or time.time() > end:
            return value
        time.sleep(0.3)


def token_from_mail(email, skip):
    """The token of the newest mail to email that is not in skip."""
    found = call("GET", f"/v1/mail/messages?limit=100&to={urllib.parse.quote(email)}", token=os.environ.get("MOCKHUB_TOKEN"), base=MOCKHUB)[1]["data"]
    mails = [mail for mail in found if mail["id"] not in skip]
    if not mails:
        return None
    skip.add(mails[0]["id"])
    return re.search(r"token=([\w.~%-]+)", mails[0]["text"]).group(1)


def sign_in(email, password, host=DOMAIN):
    """With a password. Only the address without a workspace knows any, and the page for blank products its own."""
    return call("POST", "/auth/login", {"email": email, "password": password}, host=host)


def step(url, host, token=None, cookies=None):
    """One page of the way of a browser through the sign-in: where it goes next, and the cookies that it gets."""
    scheme, server = BASE.split("://")
    kind = http.client.HTTPSConnection if scheme == "https" else http.client.HTTPConnection
    connection = kind(server, timeout=30)
    headers = {"Host": host, "Accept": "text/html"}
    if token:
        headers["Authorization"] = "Bearer " + token
    if cookies:
        headers["Cookie"] = "; ".join(f"{name}={value}" for name, value in cookies.items())
    connection.request("GET", url, headers=headers)
    answer = connection.getresponse()
    answer.read()
    given = dict(line.split(";")[0].split("=", 1) for line in answer.headers.get_all("Set-Cookie") or [])
    connection.close()
    return answer.getheader("Location") or f"{answer.status}", given


def path_of(url):
    parts = urllib.parse.urlsplit(url)
    return parts.path + ("?" + parts.query if parts.query else "")


def ask_for_code(account, host, again=False):
    """Goes from the workspace to the sign-in and back to its door, and does not go in."""
    url, browser = step("/auth/with/accounts/start?next=/" + ("&again=1" if again else ""), host)
    back, _ = step(path_of(url), DOMAIN, account)
    return back, browser


def enter(account, host, again=False):
    """Opens a workspace: where that ends, and the session there."""
    back, browser = ask_for_code(account, host, again)
    if "/callback" not in back:
        return back, None
    end, given = step(path_of(back), host, cookies=browser)
    return end, given.get("metap_session")


def sign_up(email, password):
    """An account for all workspaces, and its session."""
    status, got = call("POST", "/auth/signup", {"email": email}, host=DOMAIN)
    need(f"{email}: sign up", status == 202, (status, got))
    token = until(lambda: token_from_mail(email, seen), 15)
    need("the mail has a link", token, "no mail")
    ask = {"token": token, "password": password, "displayName": email.split("-")[0].title()}
    status, got = call("POST", "/auth/invitations/accept", ask, host=DOMAIN)
    need("the link opens an account", status == 200, (status, got))
    status, got = sign_in(email, password)
    need("sign in", status == 200, (status, got))
    return got["data"]["token"]


def member_of(token):
    claims = token.split(".")[1]
    return json.loads(base64.urlsafe_b64decode(claims + "=" * (-len(claims) % 4)))["sub"]


email = f"owner-{uuid.uuid4().hex[:8]}@example.com"
seen = set()


PASSWORD = "correct horse battery"
account = sign_up(email, PASSWORD)
check("a new account has no workspace", call("GET", "/me/workspaces", token=account, host=DOMAIN)[1]["data"] == [])


def workspace(name):
    address = f"shop-{uuid.uuid4().hex[:8]}"
    ask = {"name": f"{name} {address}", "address": ""}
    status, got = call("POST", "/me/workspaces", ask, account, host=DOMAIN)
    check(f"{name}: a workspace needs an address", 400 <= status < 500, (status, got))
    status, got = call("POST", "/me/workspaces", {**ask, "address": address}, account, host=DOMAIN)
    need(f"{name}: make a workspace", status == 201, (status, got))
    tenant, host = got["data"]["tenantId"], urllib.parse.urlsplit(got["data"]["url"]).hostname
    check(f"{name}: it has its address", host == address + "." + DOMAIN, got)
    end, token = enter(account, host)
    need(f"{name}: open it without another question", end == "/" and token, end)
    return tenant, host, token


a, host_a, token_a = workspace("Shop A")
b, host_b, token_b = workspace("Shop B")
member_a, member_b = member_of(token_a), member_of(token_b)

status, got = call("GET", "/me/workspaces", token=account, host=DOMAIN)
check("the list has both", sorted(one["tenantId"] for one in got["data"]) == sorted([a, b]), got)
check("a wrong password opens nothing", sign_in(email, "correct horse c")[0] == 401)
status, got = sign_in(email, PASSWORD, host_a)
check("a workspace knows no passwords", (status, got["error"]["code"]) == (403, "use_accounts"), (status, got))
check("the session of the account opens no workspace", call("GET", "/api/pod.stores", token=account, host=host_a)[0] == 401)
back, browser = ask_for_code(account, host_a)
check("a code is for one workspace", step(path_of(back), host_b, cookies=browser)[0].startswith("/login?error="))
back, browser = ask_for_code(account, host_a)
check("and for one browser", step(path_of(back), host_a)[0].startswith("/login?error="))
back, browser = ask_for_code(account, host_a)
check("and for once", [step(path_of(back), host_a, cookies=browser)[0].split("=")[0] for _ in range(2)] == ["/", "/login?error"])
unknown = step("/oauth/authorize?response_type=code&client_id=workspaces&state=x&scope=openid&redirect_uri="
               + urllib.parse.quote("https://evil.example/auth/with/accounts/callback"), DOMAIN, account)[0]
check("no code for another address", "evil" not in unknown, unknown)

STORES, PARTNERS = "/api/pod.stores", "/api/pod.partners"
status, got = call("POST", STORES, {"data": {"name": "Main shop"}}, token_a)
need("make a store", status in (200, 201), (status, got))
store = got["data"]
store_path = STORES + "/" + store["id"]
status, got = call("POST", store_path + "/transitions/activate", {"version": store["version"]}, token_a)
check("activate it", status == 200, (status, got))
status, got = call("POST", STORES, {"data": {"name": "Main shop"}}, token_a)
check("two stores cannot share a name", 400 <= status < 500, (status, got))

partner = {
    "name": "Print Fast & Co",
    "partnerType": "print_on_demand",
    "contactEmail": " Ops@Print.Example ",
    "supportedRegions": ["US", "us ", "EU"],
    "shippingCostRules": [{"region": "US", "cost": 3.5}],
}
status, got = call("POST", PARTNERS, {"data": partner}, token_a)
need("make a partner", status in (200, 201), (status, got))
made = got["data"]
check(
    "its code, email and regions are in one form",
    made["data"]["partnerCode"] == "print-fast-co"
    and made["data"]["contactEmail"] == "ops@print.example"
    and made["data"]["supportedRegions"] == ["us", "eu"],
    made,
)
status, got = call("POST", PARTNERS, {"data": partner}, token_a)
check("two partners cannot share a code", 400 <= status < 500, (status, got))
status, got = call(
    "PATCH", PARTNERS + "/" + made["id"], {"version": made["version"], "data": {"partnerCode": "x"}}, token_a
)
check("the code cannot change", 400 <= status < 500, (status, got))
call(
    "POST",
    PARTNERS + "/" + made["id"] + "/transitions/deactivate",
    {"version": made["version"], "data": {"partnerCode": "x"}},
    token_a,
)
code = call("GET", PARTNERS + "/" + made["id"], token=token_a)[1]["data"]["data"]["partnerCode"]
check("nor through a change of status", code == "print-fast-co", code)

for path in (STORES, PARTNERS):
    status, got = call("GET", path, token=token_a)
    check(f"A lists 1 in {path}", status == 200 and len(got["data"]) == 1, (status, got))
    for tenant in (None, a):
        header = " with the header of A" if tenant else ""
        status, got = call("GET", path, token=token_b, tenant=tenant)
        check(f"B{header} lists 0 in {path}", status == 200 and got["data"] == [], (status, got))
check("a page knows that it is at the address of a workspace",
      call("GET", "/public/workspace", host=host_a)[0] == 200)
check("and that another address is none", call("GET", "/public/workspace", host="nobody." + DOMAIN)[0] == 404)
check("B at the address of A cannot open the store", call("GET", store_path, token=token_b, host=host_a)[0] == 404)
for tenant in (None, a):
    header = " with the header of A" if tenant else ""
    check(f"B{header} cannot open the store", call("GET", store_path, token=token_b, tenant=tenant)[0] == 404)
    status, got = call("GET", "/admin/users", token=token_b, tenant=tenant)
    text = json.dumps(got)
    check(f"B{header} lists its own members", status == 200 and member_b in text and member_a not in text, got)
    status, got = call("POST", f"/admin/users/{member_a}/disable", token=token_b, tenant=tenant)
    check(f"B{header} cannot disable a member of A", status in (400, 403, 404), (status, got))
check("nothing without signing in", call("GET", STORES, tenant=a)[0] == 401)
check("no list of workspaces in the API", call("GET", "/api/tm.tenants", token=token_a)[0] == 404)

# metap reads the list of workspaces every 30 seconds, so the first entries of a new one can wait.
history = store_path + "/audit-events"
entries = until(lambda: len(call("GET", history, token=token_a)[1]["data"]) >= 2, 45)
check("A reads the history of the store", entries, "no entries after 45 s")
status, got = call("GET", history, token=token_b, tenant=a)
check("B with the header of A cannot", status != 200 or not got["data"], (status, got))

# A member with a role in one of two stores.
status, got = call("POST", STORES, {"data": {"name": "Kids shop"}}, token_a)
need("make a second store", status in (200, 201), (status, got))
second = got["data"]
designer = f"designer-{uuid.uuid4().hex[:8]}@example.com"
guest_account = sign_up(designer, "correct horse d")
end, token = enter(guest_account, host_a)
check("nobody else gets in", end == "/login?error=no_tenant_access" and not token, end)
status, got = call("POST", "/admin/invitations", {"email": designer, "roles": ["member"]}, token_a)
need("invite somebody", status == 201, (status, got))


def invited():
    return call("GET", "/me/workspaces", token=guest_account, host=DOMAIN)[1]["data"]


got = soon(invited, lambda answer: answer != [], 60)
check("the invitation is in their list", [(one["tenantId"], one["state"]) for one in got] == [(a, "invited")], got)
end, token = enter(guest_account, host_a)
need("they join without another password", end == "/" and token, end)
member = member_of(token)
grant = {"role": "store_manager", "scopeType": "store", "scopeId": store["id"]}
status, got = call("POST", f"/admin/users/{member}/roles", grant, token_a)
check("give the member a role in the first store", status == 200, (status, got))
status, got = call("GET", STORES, token=token)
names = [one["data"]["name"] for one in got["data"]] if status == 200 else got
check("the member sees the first store only", names == ["Main shop"], (status, got))
check("and cannot open the second", call("GET", STORES + "/" + second["id"], token=token)[0] in (403, 404))
version = call("GET", store_path, token=token)[1]["data"]["version"]
status, got = call("PATCH", store_path, {"version": version, "data": {"description": "Mine"}}, token)
check("changes the first", status == 200, (status, got))
status, got = call("PATCH", STORES + "/" + second["id"], {"version": second["version"], "data": {"description": "x"}}, token)
check("but not the second", status in (403, 404), (status, got))
status, got = call("POST", STORES, {"data": {"name": "Third"}}, token)
check("and makes no store", status == 403, (status, got))
status, got = call("GET", PARTNERS, token=token)
check("reads the partners", status == 200 and len(got["data"]) == 1, (status, got))
status, got = call("POST", PARTNERS, {"data": {**partner, "name": "Other"}}, token)
check("but makes none", status == 403, (status, got))
check("cannot give a role", call("POST", f"/admin/users/{member}/roles", {**grant, "role": "viewer"}, token)[0] == 403)

# The member sells a shirt and works on the order.
PRODUCTS, VARIANTS = "/api/pod.products", "/api/pod.variants"
ORDERS, WORK = "/api/pod.orders", "/api/pod.fulfillments"


def make(entity, data):
    status, got = call("POST", entity, {"data": {"storeId": store["id"], **data}}, token)
    need("the member makes " + entity.rsplit(".", 1)[1], status in (200, 201), (status, got))
    return got["data"]


def act(path, action, data=None, who=None):
    return call("POST", f"{path}/actions/{action}", {"input": data or {}}, who or token)


shirt = make(PRODUCTS, {"title": "Vintage Tee", "productType": "T-Shirt", "currency": "USD"})
activate = PRODUCTS + "/" + shirt["id"] + "/transitions/activate"
status, got = call("POST", activate, {"version": shirt["version"]}, token)
check("a product without a price is not for sale", status == 409, (status, got))
black = make(VARIANTS, {"productId": shirt["id"], "sku": "tee-b", "color": "Black", "baseCost": 8, "retailPrice": 20})
status, got = call("POST", activate, {"version": shirt["version"]}, token)
check("with a price it is", status == 200, (status, got))
order = {
    "storeId": store["id"], "requestId": uuid.uuid4().hex, "customerName": "Alex", "email": "alex@example.com",
    "addressLine1": "1 Main St", "city": "Austin", "country": "US", "lines": [{"variantId": black["id"], "quantity": 2}],
}
status, got = act(ORDERS, "place", order)
need("place an order", status == 200 and got["data"]["created"], (status, got))
placed = got["data"]["id"]
status, got = act(ORDERS, "place", order)
check("the same request makes no second one", got.get("data") == {"id": placed, "status": "queued", "created": False}, got)
status, got = act(ORDERS, "place", {**order, "storeId": second["id"], "requestId": "other"})
check("nor one in the other store", status in (403, 404, 422), (status, got))
status, got = call("GET", f"{WORK}?orderId={placed}", token=token)
need("the partner has work", status == 200 and len(got["data"]) == 1, (status, got))
work = got["data"][0]
check("with a margin", float(work["data"]["margin"]) == 40 - 16 - 3.5, work)
path = ORDERS + "/" + placed
contact = {"customerName": "Alex", "addressLine1": "2 Main St", "city": "Austin"}
check("correct the address", act(path, "changeContact", contact)[0] == 200)
status, got = call("GET", f"/api/pod.order_contacts?orderId={placed}", token=token)
check("the partner gets the new one", status == 200 and got["data"][0]["data"]["addressLine1"] == "2 Main St", (status, got))
note = {"data": {"storeId": store["id"], "orderId": placed, "text": "The buyer called."}}
status, got = call("POST", "/api/pod.order_notes", note, token)
check("write a note", status in (200, 201) and got["data"].get("createdBy"), (status, got))
check("B cannot", call("POST", "/api/pod.order_notes", note, token_b)[0] >= 400)
status, got = act(ORDERS, "place", {**order, "requestId": uuid.uuid4().hex})
need("place another order", status == 200, (status, got))
path = ORDERS + "/" + got["data"]["id"]
check("cancelling needs a reason", act(path, "cancel")[0] == 422)
status, got = act(path, "cancel", {"cancelReason": "The buyer asked"})
check("cancel it", status == 200 and got["data"]["status"] == "cancelled", (status, got))
status, got = call("GET", path, token=token)
check("the money goes back", status == 200 and float(got["data"]["data"]["refund"]) == 40, (status, got))
status, got = act(WORK, "sheet", {"ids": [work["id"]]})
row = got["data"]["work"][0] if status == 200 else {}
check("the sheet for the partner", row and row["address"]["line1"] == "2 Main St" and row["lines"][0]["quantity"] == 2, got)
check("B gets no sheet", act(WORK, "sheet", {"ids": [work["id"]]}, token_b)[0] in (403, 404))
path = WORK + "/" + work["id"]
status, got = call("PATCH", path, {"version": work["version"], "data": {"status": "shipped"}}, token_a)
check("nobody writes the status past the rules", status == 403, (status, got))
status, got = act(path, "ship", {"shipmentStatus": "in_transit"})
check("a parcel on its way needs a carrier", status == 422, (status, got))
status, got = act(path, "ship", {"shipmentStatus": "in_transit", "carrier": "DHL"})
check("the order is shipped", status == 200 and got["data"]["orderStatus"] == "shipped", (status, got))
status, got = act(path, "advance", who=token_b)
check("B cannot touch it", status in (403, 404), (status, got))

# The print was wrong, so the buyer gets a second one. Then the partner runs out of ink.
margin = float(call("GET", ORDERS + "/" + placed, token=token)[1]["data"]["data"]["margin"])
status, got = call("GET", f"/api/pod.order_lines?fulfillmentId={work['id']}", token=token)
again = {"partnerId": work["data"]["partnerId"], "lines": [{"lineId": got["data"][0]["id"], "quantity": 1}]}
check("nothing is printed again without an issue", act(path, "printAgain", again)[0] == 409)
check("the print is wrong", act(path, "openIssue", {"issueType": "artwork_issue"})[0] == 200)
check("B cannot print it again", act(path, "printAgain", again, token_b)[0] in (403, 404))
status, got = act(path, "printAgain", again)
need("the buyer gets a second print", status == 200 and got["data"]["orderStatus"] == "partially_shipped", (status, got))
second_print = WORK + "/" + got["data"]["id"]
order_now = call("GET", ORDERS + "/" + placed, token=token)[1]["data"]["data"]
check("that costs the store 8 and 3.50", float(order_now["margin"]) == margin - 11.5, (margin, order_now))
check("the same issue prints once", act(path, "printAgain", again)[0] == 409)
partner = call("GET", "/api/pod.partners/" + work["data"]["partnerId"], token=token_a)[1]["data"]["data"]
fields = ("partnerType", "supportedProductTypes", "supportedRegions", "slaDays", "routingPriority", "baseFulfillmentCost", "shippingCostRules")
status, got = call("POST", "/api/pod.partners", {"data": {
    **{k: partner[k] for k in fields if partner.get(k) is not None}, "name": "Other"}}, token_a)
need("a second partner", status in (200, 201), (status, got))
other = got["data"]["id"]
check("the second print starts", act(second_print, "advance")[0] == 200)
change = {"partnerId": other, "reason": "no ink", "fulfillmentCost": 0}
status, got = act(second_print, "changePartner", change)
need("the other partner goes on with it", status == 200 and got["data"]["status"] == "queued", (status, got))
status, got = act(WORK + "/" + got["data"]["id"], "ship", {"shipmentStatus": "in_transit", "carrier": "DHL"})
check("and ships it", status == 200 and got["data"]["orderStatus"] == "shipped", (status, got))
order_now = call("GET", ORDERS + "/" + placed, token=token)[1]["data"]["data"]
check("nobody owes the buyer money", not order_now.get("refundStatus"), order_now)


def png(size):
    """A blue square."""
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    head = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    rows = (b"\0" + b"\0\0\xff\xff" * size) * size
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", head) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")


def file(url, data=None):
    """Uses a link to the storage as a browser does: without a login."""
    ask = urllib.request.Request(url, data, {"Content-Type": "image/png"} if data else {}, method="PUT" if data else "GET")
    try:
        with urllib.request.urlopen(ask, timeout=20) as answer:
            return answer.status, answer.read()
    except urllib.error.HTTPError as error:
        return error.code, b""


def public_photo(path, host):
    """Opens a public photo at the address of a workspace, and says whether a browser may keep it for ever."""
    ask = urllib.request.Request(BASE + path, headers={"Host": host})
    try:
        with urllib.request.urlopen(ask, timeout=20) as answer:
            return answer.status, answer.headers["Content-Type"], "immutable" in answer.headers["Cache-Control"]
    except urllib.error.HTTPError as error:
        return error.code, "", False


# The member designs the shirt, and the next order prints it.
PICTURES, DESIGNS, REVISIONS = "/api/pod.pictures", "/api/pod.designs", "/api/pod.revisions"
status, got = call("GET", "/public/product-templates")
need("anybody sees the blank products", status == 200 and len([one for one in got["data"] if one["key"].startswith("sample-")]) == 6, (status, got))
template = next(one["id"] for one in got["data"] if one["key"] == "sample-t-shirt")
status, got = call("GET", "/public/product-templates/" + template)
need("and one of them with its photos", status == 200, (status, got))
check("the photos open", file(got["data"]["views"][0]["base"])[0] == 200)

square = png(1000)
status, got = act(PICTURES, "upload", {"storeId": store["id"], "name": "Sun", "bytes": len(square)})
need("ask to upload a picture", status == 200, (status, got))
picture, (link,) = got["data"]["id"], got["data"]["urls"]
check("the link takes no other size", file(link, square + b"x")[0] == 403)
need("it takes the file", file(link, square)[0] == 200, link)
check("the check starts", act(PICTURES + "/" + picture, "uploaded")[0] == 200)


def ready():
    status, got = act(PICTURES, "links", {"ids": [picture]})
    return got["data"]["pictures"][0] if status == 200 and got["data"]["pictures"][0]["status"] == "ready" else None


links = until(ready, 30)
need("the picture is ready", links, "not after 30 s")
check("its preview opens", file(links["previewUrl"])[1][:4] == b"\x89PNG")
check("not without the signature", file(links["previewUrl"].split("?")[0])[0] == 403)
status, got = act(PICTURES, "upload", {"storeId": store["id"], "name": "Moon", "bytes": len(square)})
moon = PICTURES + "/" + got["data"]["id"]
check("a file that never came is not checked", act(moon, "uploaded")[0] == 409)
check("an upload cannot be deleted while it runs", act(moon, "remove")[0] == 409)
file(got["data"]["urls"][0], square)
act(moon, "uploaded")
check("a picture without a design can be deleted", until(lambda: act(moon, "remove")[0] == 200, 30))
status, got = act(PICTURES, "space")
check("the workspace knows its room", status == 200 and got["data"]["usedBytes"] == len(square), (status, got))
layer = {
    "id": "a", "type": "image", "name": "Sun", "hidden": False, "locked": False, "opacity": 1, "blend": "normal",
    "pictureId": picture, "flipX": False, "flipY": False, "x": 152.4, "y": 203.2, "width": 127, "height": 127, "rotation": 0,
}
design = {
    "productId": shirt["id"], "templateId": template, "version": 0,
    "document": {"version": 1, "places": {"front": {"layers": [layer], "guides": []}}},
}
status, got = act(DESIGNS, "save", design)
need("save the design", status == 200, (status, got))
version = got["data"]["version"]
path = DESIGNS + "/" + got["data"]["id"]
check("a second window cannot save over it", act(DESIGNS, "save", design)[0] == 409)
check("B cannot save it", act(DESIGNS, "save", design, token_b)[0] in (403, 404, 422))
status, got = act(path, "publish", {"version": version})
need("make a revision", status == 200, (status, got))
revision = REVISIONS + "/" + got["data"]["revisionId"]
check("it needs its images first", act(revision, "approve")[0] == 409)
status, got = act(revision, "render", {"colors": ["Black"]})
need("ask for the images", status == 200 and got["data"]["asked"] == 3, (status, got))


def made():
    status, got = act(revision, "images")
    images = got["data"]["images"] if status == 200 else []
    return got["data"] if images and all(one["status"] != "queued" for one in images) else None


images = until(made, 60)
need("the images are made", images and not images["problems"], images or "not after 60 s")
check("they open", all(file(one["url"])[0] == 200 for one in images["images"]))
check("B cannot see them", act(revision, "images", who=token_b)[0] in (403, 404))
check("approve it", act(revision, "approve")[0] == 200)
status, got = act(ORDERS, "place", {**order, "requestId": uuid.uuid4().hex})
need("order it again", status == 200, (status, got))
printed_order = got["data"]["id"]
status, got = call("GET", "/api/pod.order_lines?orderId=" + printed_order, token=token)
printed = got["data"][0]["data"].get("revisionId") if status == 200 else got
check("the order prints the design", printed == revision.rsplit("/", 1)[1], printed)

shop = "/public/shops/shirts"
guest = {"host": host_a}
check("the store shows nothing to a guest", call("GET", shop, **guest)[0] == 404)
version = call("GET", store_path, token=token_a)[1]["data"]["version"]
status, got = call("PATCH", store_path, {"version": version, "data": {"shopAddress": "Shirts"}}, token_a)
need("give it an address", status == 200, (status, got))
# The storefront knew that there is none. Kafka tells it, sooner than the 10 seconds after which it would ask.
status, got = soon(lambda: call("GET", shop, **guest), lambda answer: answer[0] == 200, 8)
need("a guest sees it", status == 200, (status, got))
shown = [one["id"] for one in got["data"]["products"]]
check("with the shirt and a photo", shirt["id"] in shown and any(one["photo"] for one in got["data"]["products"]), got)
photo = next(one["photo"] for one in got["data"]["products"] if one["photo"])
check("anybody can keep the photo for ever", public_photo(photo["url"], host_a) == (200, "image/jpeg", True), photo)
check("another workspace has no such photo", public_photo(photo["url"], "nobody." + DOMAIN)[0] == 404)
status, got = call("GET", shop + "/products/" + shirt["id"], **guest)
check("a product has no cost and no SKU", status == 200 and set(got["data"]["variants"][0]) == {"id", "color", "size", "price"}, got)
views = PRODUCTS + "/" + shirt["id"]
check("nobody saw it yet", act(views, "views", {})[1]["data"] == {"today": 0, "week": 0, "month": 0})
for _ in range(3):
    seen, _ = call("POST", shop + "/products/" + shirt["id"] + "/views", **guest)
check("a buyer looks at it", seen == 204, seen)
status, got = soon(lambda: act(views, "views", {}), lambda answer: answer[1]["data"]["today"] >= 3, 15)
check("three views count", got["data"]["month"] == 3, got)
check("B cannot see them", act(views, "views", {}, token_b)[0] in (403, 404))
check("the other workspace has no such shop", call("GET", shop, token=token_b)[0] == 404)

status, got = call("GET", shop + "/products/" + shirt["id"], **guest)
check("the shop sells nothing yet", got["data"]["sells"] is False, got)
piece = {"variantId": got["data"]["variants"][0]["id"], "quantity": 2}
basket = {"shop": "shirts", "country": "US", "lines": [piece]}
CHECKOUTS = "/public/checkouts"
status, refusal = call("POST", CHECKOUTS + "/quote", basket, **guest)
check("so nobody orders there", (status, refusal["error"]["code"]) == (409, "not_selling"), (status, refusal))
version = call("GET", store_path, token=token_a)[1]["data"]["version"]
prices = [{"region": "US", "currency": "USD", "price": 5}]
status, got = call("PATCH", store_path, {"version": version, "data": {"shippingPrices": prices}}, token_a)
need("set the price of shipping", status == 200, (status, got))
status, got = call("POST", CHECKOUTS + "/quote", basket, **guest)
need("a buyer asks for the price", status == 200, (status, got))
total = got["data"]["total"]
check("not for another country", call("POST", CHECKOUTS + "/quote", {**basket, "country": "VN"}, **guest)[0] == 422)
check("not at the other workspace", call("POST", CHECKOUTS + "/quote", basket, host=host_b)[0] == 404)
bought = {
    **basket, "requestId": uuid.uuid4().hex, "total": total, "customerName": "Alex Doe", "email": "alex@example.com",
    "addressLine1": "1 Main St", "city": "Austin", "region": "TX", "postalCode": "78701",
}
status, got = call("POST", CHECKOUTS, {**bought, "total": "1.00"}, **guest)
check("the price is that of the server", (status, got["error"]["code"]) == (409, "price_changed"), (status, got))
status, got = call("POST", CHECKOUTS, bought, **guest)
need("order", status == 200, (status, got))
key, payment = got["data"]["key"], got["data"]["paymentUrl"]
again = call("POST", CHECKOUTS, bought, **guest)[1]["data"]
check("the same request makes no second one", again["key"] == key, again)
check("the page for the payment is there", call("GET", payment, **guest)[0] == 200)
back = f"/checkout/{key}"
check("leave without paying", decide(payment, "decline", host_a) == (303, back))
check("it waits for a payment", call("GET", CHECKOUTS + "/" + key, **guest)[1]["data"]["status"] == "open")
check("pay, two times", [decide(payment, "pay", host_a) for _ in range(2)] == [(303, back)] * 2)
status, got = soon(lambda: call("GET", CHECKOUTS + "/" + key, **guest),
                   lambda answer: answer[1]["data"]["status"] == "placed", 15)
need("it becomes an order", got["data"]["status"] == "placed", (status, got))
check("the buyer follows it with the same key", call("GET", "/public/orders/" + key, **guest)[0] == 200)
status, got = call("GET", ORDERS + "?limit=100", token=token_a)
paid = [one["data"] for one in got["data"] if one["data"].get("shareKey") == key]
check("one order, paid with the mock", [(one["paidWith"], float(one["total"])) for one in paid] == [("mock", float(total))], paid)
status, got = call("GET", "/api/pod.checkouts?limit=10", token=token_a)
check("the team sees one checkout, without the buyer", status == 200 and
      [one["data"].get("buyer") for one in got["data"]] == [None], (status, got))
check("B sees none", call("GET", "/api/pod.checkouts", token=token_b)[1]["data"] == [])

share = ORDERS + "/" + printed_order
status, got = act(share, "share", {"open": True})
need("make a link for the buyer", status == 200 and len(got["data"]["shareKey"] or "") == 40, (status, got))
page = "/public/orders/" + got["data"]["shareKey"]
status, got = call("GET", page, **guest)
check("the buyer follows the order", status == 200 and got["data"]["parcels"][0]["lines"], (status, got))
check("not in the other workspace", call("GET", page, token=token_b)[0] == 404)
check("B cannot make a link", act(share, "share", {"open": True}, token_b)[0] in (403, 404))
check("close it", act(share, "share", {"open": False})[0] == 200 and call("GET", page, **guest)[0] == 404)

status, got = act(share, "forgetBuyer", {})
check("no buyer is removed before the order is done", status == 409, (status, got))
check("B cannot remove a buyer", act(share, "forgetBuyer", {}, token_b)[0] in (403, 404))

status, got = call("POST", f"/admin/users/{member}/disable", token=token_a)
check("take the member out", status == 200, (status, got))
check("their session ends", soon(lambda: call("GET", STORES, token=token)[0], lambda code: code == 401, 10) == 401)
end, again_in = enter(guest_account, host_a)
check("and they cannot come back", end.startswith("/login?error=") and not again_in, end)

check("sign out", call("POST", "/auth/logout", token=token_a, host=host_a)[0] == 204)
check("the token no longer works", call("GET", STORES, token=token_a)[0] == 401)


# People of the platform add a blank product. PZEP-0071.
def blank_products():
    PLATFORM, BLANKS = "platform." + DOMAIN, "/api/cat.products"
    status, got = call("GET", "/public/workspace", host=PLATFORM)
    check("the page for blank products has its address", status == 200 and got["data"].get("blankProducts"), (status, got))
    check("an owner of a workspace is nobody there", sign_in(email, PASSWORD, PLATFORM)[0] == 401)
    check("nor with a token", call("GET", BLANKS, token=token_b, host=PLATFORM)[0] == 401)
    status, got = sign_in("admin@podzone.dev", "podzone-dev-admin", PLATFORM)
    need("sign in at the platform", status == 200, (status, got))
    platform = got["data"]["token"]
    check("its token opens no workspace", call("GET", STORES, token=platform, host=host_b)[0] == 401)

    def upload_photo(kind, data, token):
        ask = urllib.request.Request(f"{BASE}/blank-products/files?kind={kind}", data, method="POST")
        ask.add_header("Host", PLATFORM)
        ask.add_header("Content-Type", "image/png")
        if token:
            ask.add_header("Authorization", "Bearer " + token)
        try:
            with urllib.request.urlopen(ask, timeout=60) as response:
                return response.status, json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, error.read()

    check("a photo needs a login", upload_photo("photo", png(2000), None)[0] in (401, 403))
    check("a photo has one size", 400 <= upload_photo("photo", png(1000), platform)[0] < 500)
    status, got = upload_photo("photo", png(2000), platform)
    need("add a photo", status == 201, (status, got))
    layers, key = got["data"], f"check-{uuid.uuid4().hex[:8]}"
    corners = [{"x": x, "y": y} for x, y in ((600, 600), (1400, 600), (1400, 1400), (600, 1400))]
    surface = {"side": "front", "corners": corners, "mask": "", "displacement": layers["displacement"], "displacementPx": 6}
    blank = {
        "key": key, "name": "Check", "productType": "t-shirt", "source": "a test", "license": "a test",
        "colors": [{"name": "White", "hex": "#ffffff"}],
        "sides": [{"name": "front", "widthMm": 300, "heightMm": 300, "view": "front"}],
        "views": [{"name": "front", "kind": "angle", "base": layers["file"], "mask": "", "shading": layers["shading"],
                   "surfaces": [surface]}],
    }
    status, got = call("POST", BLANKS, {"data": blank}, platform, host=PLATFORM)
    need("add a blank product", status in (200, 201), (status, got))
    blank_path = f'{BLANKS}/{got["data"]["id"]}/actions/'

    def blank_keys():
        return [one["key"] for one in call("GET", "/public/product-templates")[1]["data"]]

    check("nobody sees it yet", key not in blank_keys())
    status, got = call("POST", blank_path + "publish", {"input": {}}, platform, host=PLATFORM)
    check("publish it", status == 200, (status, got))
    check("everybody sees it within a minute", key in soon(blank_keys, lambda keys: key in keys, 60))
    status, got = call("POST", blank_path + "withdraw", {"input": {}}, platform, host=PLATFORM)
    check("withdraw it", status == 200, (status, got))
    check("it is gone within a minute", key not in soon(blank_keys, lambda keys: key not in keys, 60))


# The account is that of Docker dev, and other environments are without the page.
if DOMAIN == "localhost":
    blank_products()

# The owner deletes the second workspace and comes back with the link of the mail. PZEP-0058.
name = call("GET", "/admin/owner", token=token_b)[1]["workspaceName"]
ask = {"confirmName": name}
status, got = call("POST", "/admin/workspace/deletion", ask, token=token_b)
check("who deletes a workspace has to sign in once more", (status, got["error"]["code"]) == (403, "sign_in_again"), (status, got))
# A sign-in of the last five minutes does, and the page asks for one after that.
end, token_b = enter(sign_in(email, PASSWORD)[1]["data"]["token"], host_b, again=True)
need("sign in once more", token_b, end)
status, got = call("POST", "/admin/workspace/deletion", ask, token=token_b)
check("the owner asks to delete the workspace, and the link is only in the mail",
      status == 200 and got.get("effectiveAt") and not got.get("cancelLink"), (status, got))
link = token_from_mail(email, set())
need("the link names its workspace", link and link.startswith(b + "."), link)
# Each process remembers for 30 seconds that the workspace was open.
status = soon(lambda: call("GET", STORES, token=token_b)[0], lambda code: code != 200, 40)
check("the workspace is closed", status in (401, 403), status)
check("the other one is not", enter(account, host_a)[1])
moved = a + link[len(b):]
status, got = call("POST", "/auth/workspace-deletion/cancel", {"token": moved})
check("the link does nothing for another workspace", status == 400, (status, got))
status, got = call("POST", "/auth/workspace-deletion/cancel", {"token": link})
check("the link opens the workspace again", status == 200, (status, got))
end, token_b = soon(lambda: enter(account, host_b), lambda answer: answer[1], 40)
check("the owner opens it again", token_b, end)
again = lambda: call("POST", "/auth/workspace-deletion/cancel", {"token": link})
status, got = soon(again, lambda answer: answer[0] != 429, 20)
check("the link works once", status == 400, (status, got))

sys.exit(f"{failed} failed" if failed else 0)
