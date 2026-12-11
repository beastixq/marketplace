import secrets

import allure
import pytest
from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.data import AccountData


pytestmark = allure.parent_suite("E2E")
scenarios("features/authentication.feature")


@pytest.fixture
def new_password() -> str:
    return secrets.token_urlsafe(32)


@given("зарегистрирован покупатель", target_fixture="registered_user")
def registered_buyer(auth_data: AccountData) -> dict:
    user = auth_data.register("buyer")
    if {"password", "password_hash"} & user.keys():
        pytest.fail("registration response exposes password material")
    assert user["id"] > 0
    assert user["email"] == auth_data.manifest["emails"]["buyer"]
    assert user["role"] == "buyer"
    assert user["full_name"] == "u1"
    return user


@given("покупатель не зарегистрирован")
def unregistered_buyer(auth_data: AccountData) -> None:
    # The scenario owns a unique email but intentionally does not register it.
    assert not auth_data.manifest["ids"]


@given("у покупателя есть другой действующий сеанс", target_fixture="other_token")
def other_session(auth_data: AccountData) -> str:
    return auth_data.issue_token("buyer")


@when(parsers.parse("покупатель входит с {kind} паролем"), target_fixture="current_token")
def sign_in(auth_data: AccountData, kind: str, new_password: str) -> str:
    password = {"исходным": auth_data.passwords["buyer"], "новым": new_password}[kind]
    return auth_data.issue_token("buyer", password)


def check_profile(auth_data: AccountData, token: str, registered_user: dict) -> None:
    profile = auth_data.api.call("GET", "/users/me", token=token)
    if {"password", "password_hash"} & profile.keys():
        pytest.fail("profile response exposes password material")
    assert profile == registered_user


@then("текущий токен предоставляет доступ к профилю покупателя")
def current_profile(auth_data: AccountData, current_token: str, registered_user: dict) -> None:
    check_profile(auth_data, current_token, registered_user)


@then("другой сеанс по-прежнему предоставляет доступ к профилю покупателя")
def other_profile(auth_data: AccountData, other_token: str, registered_user: dict) -> None:
    check_profile(auth_data, other_token, registered_user)


@then(parsers.parse("вход с {kind} паролем отклонён"))
def rejected_sign_in(auth_data: AccountData, kind: str, new_password: str) -> None:
    password = {"исходным": auth_data.passwords["buyer"], "неверным": secrets.token_urlsafe(32),
                "новым": new_password}[kind]
    response = auth_data.api.call("POST", "/tokens", 401,
                                  body=auth_data.credentials("buyer", password))
    if "access_token" in response:
        pytest.fail("rejected sign-in returned an access token")
    assert response["code"] == "unauthorized"


@then(parsers.parse("запрос профиля {credential} отклонён"))
def rejected_profile(auth_data: AccountData, credential: str) -> None:
    token = {"без токена": None, "с недействительным токеном": "invalid-token"}[credential]
    auth_data.api.call("GET", "/users/me", 401, token=token)


@when("покупатель выходит из системы")
def sign_out(auth_data: AccountData, current_token: str) -> None:
    auth_data.api.call("DELETE", "/tokens/current", 204, token=current_token)


@then("текущий токен больше не предоставляет доступ")
def revoked_profile(auth_data: AccountData, current_token: str) -> None:
    auth_data.api.call("GET", "/users/me", 401, token=current_token)


@when("покупатель меняет пароль")
def change_password(auth_data: AccountData, current_token: str, new_password: str) -> None:
    auth_data.api.call("PATCH", "/users/me/password", 204, token=current_token, body={
        "current_password": auth_data.passwords["buyer"], "new_password": new_password,
    })


@then(parsers.parse("смена пароля {invalid_input} отклонена"))
def reject_change(auth_data: AccountData, current_token: str, new_password: str,
                  invalid_input: str) -> None:
    current = auth_data.passwords["buyer"]
    if invalid_input == "с неверным текущим паролем":
        current, status = secrets.token_urlsafe(32), 401
    else:
        assert invalid_input == "со слишком коротким новым паролем"
        new_password, status = "short", 422
    auth_data.api.call("PATCH", "/users/me/password", status, token=current_token, body={
        "current_password": current, "new_password": new_password,
    })


@when("покупатель удаляет аккаунт")
def delete_account(auth_data: AccountData, current_token: str, registered_user: dict) -> None:
    auth_data.api.call("DELETE", f"/users/{registered_user['id']}", 204, token=current_token)
