from decimal import Decimal
from urllib.parse import parse_qs, urlsplit

import allure

from tests.e2e.data import PurchaseData
from tests.e2e.faults import after_checkout


@allure.title("Buyer purchases a product through delivery and review")
@allure.parent_suite("E2E")
def test_purchase_until_review(purchase_data: PurchaseData) -> None:
    data = purchase_data
    api = data.api
    buyer_id = data.manifest["ids"]["buyer_id"]

    with allure.step("Buyer logs in and creates a fresh cart"):
        token = data.issue_token("buyer")
        item = api.call("POST", "/users/me/cart/items", 201, token=token, body={
            "product_id": data.product_id, "quantity": 2,
        })
        cart = api.call("GET", "/users/me/cart", token=token)
        assert cart["status"] == "draft"
        assert cart["items"] == [item]
        assert item["product_id"] == data.product_id
        assert item["quantity"] == 2

    with allure.step("Checkout fixes price and creates an owned pending order"):
        address = api.call("GET", f"/users/me/addresses/{data.address_id}", token=token)
        orders = api.call("POST", "/orders", 201, token=token, body={
            "cart_id": cart["id"], "address_id": data.address_id,
        }, idempotency_key=data.checkout_key())["orders"]
        assert len(orders) == 1
        order_id = data.remember("order_id", orders[0]["id"])
        order = api.call("GET", f"/orders/{order_id}", token=token)
        assert order == orders[0]
        assert order["id"] == order_id
        assert order["status"] == "pending"
        assert order["buyer_id"] == buyer_id
        assert order["seller_id"] == data.seller_id
        address_fields = ("id", "city", "street", "house", "zip_code", "is_default")
        assert order["address"] == {field: address[field] for field in address_fields}
        assert order["address"]["id"] == data.address_id
        assert Decimal(order["total_amount"]) == Decimal("251.00")
        items = order["items"]
        assert len(items) == 1
        assert items[0]["product_id"] == data.product_id
        assert items[0]["quantity"] == 2
        assert Decimal(items[0]["price_at_purchase"]) == Decimal("125.50")
        assert Decimal(items[0]["line_amount"]) == Decimal("251.00")

    after_checkout()

    with allure.step("Mock bank payment is persisted as paid"):
        link = api.call("GET", f"/orders/{order_id}/payment-link", token=token)
        assert link["order_id"] == order_id
        assert link["expires_at"] == order["payment_expires_at"]
        payment_token = parse_qs(urlsplit(link["payment_url"]).query)["token"][0]
        api.call("POST", "/payment-callbacks/mock-bank", 204, body={"token": payment_token})
        assert api.call("GET", f"/orders/{order_id}", token=token)["status"] == "paid"

    for status in ("shipped", "delivered"):
        with allure.step(f"Seller marks the order as {status}"):
            updated = api.call("PATCH", f"/orders/{order_id}", token=data.tokens["seller"], body={"status": status})
            assert updated["id"] == order_id
            assert updated["status"] == status
            assert api.call("GET", f"/orders/{order_id}", token=token)["status"] == status

    with allure.step("Buyer posts and reads the delivered-purchase review"):
        reviews_path = f"/products/{data.product_id}/reviews"
        review_id = data.remember("review_id", api.call("POST", reviews_path, 201, token=token, body={
            "rating": 5, "comment": "r1",
        })["id"])
        reviews = api.call("GET", reviews_path + "?page=1&limit=20")
        matching = [review for review in reviews["items"] if review["id"] == review_id]
        assert len(matching) == 1
        assert matching[0]["author_id"] == buyer_id
        assert matching[0]["product_id"] == data.product_id
        assert matching[0]["rating"] == 5
        assert matching[0]["comment"] == "r1"
