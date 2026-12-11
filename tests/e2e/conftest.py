import os

import pytest

from tests.e2e.client import API
from tests.e2e.data import AccountData, PurchaseData


def configured_api() -> API:
    transport = os.getenv("TEST_HTTP_TRANSPORT", "requests")
    if transport not in {"requests", "curl"}:
        raise ValueError("TEST_HTTP_TRANSPORT must be requests or curl")
    return API(use_curl=transport == "curl")


@pytest.fixture
def purchase_data(request: pytest.FixtureRequest) -> PurchaseData:
    data = PurchaseData(configured_api())
    # Register before arrangement: partial fixture failures must still finalize.
    request.addfinalizer(data.cleanup)
    return data.prepare()


@pytest.fixture
def auth_data(request: pytest.FixtureRequest) -> AccountData:
    data = AccountData(configured_api())
    request.addfinalizer(data.cleanup)
    return data
