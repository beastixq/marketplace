import os
import secrets

import allure
import pytest
from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.data import AccountData
from tests.e2e.mailbox import Mailbox


pytestmark = [allure.parent_suite("E2E"), pytest.mark.bdd]
scenarios("features/authentication.feature")


@pytest.fixture
def new_password() -> str:
    return secrets.token_urlsafe(32)


@given("для технического покупателя задан пароль из защищённой переменной окружения")
def technical_password(auth_data: AccountData) -> None:
    password = os.getenv("E2E_TECHNICAL_PASSWORD")
    if not password:
        pytest.skip("E2E_TECHNICAL_PASSWORD is not configured")
    auth_data.passwords["buyer"] = password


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


@when(parsers.parse("покупатель вводит неверный пароль, число попыток — {count:d}"))
def password_failures(auth_data: AccountData, count: int) -> None:
    for _ in range(count):
        auth_data.api.call("POST", "/tokens", 401,
                           body=auth_data.credentials("buyer", secrets.token_urlsafe(32)))


@when("покупатель начинает вход с подтверждением по email", target_fixture="login_challenge")
def start_email_sign_in(auth_data: AccountData) -> str:
    result = auth_data.api.call("POST", "/tokens", 202, body=auth_data.credentials("buyer"))
    if "access_token" in result:
        pytest.fail("JWT issued before code confirmation")
    return result["challenge_id"]


@then("запрос подтверждения не предоставляет доступ к профилю")
def challenge_is_not_token(auth_data: AccountData, login_challenge: str) -> None:
    auth_data.api.call("GET", "/users/me", 401, token=login_challenge)


@then("код входа приходит по email", target_fixture="login_code")
def login_email(auth_data: AccountData, login_challenge: str) -> str:
    return Mailbox().code(auth_data.manifest["emails"]["buyer"], login_challenge)


@when("покупатель подтверждает код входа", target_fixture="current_token")
def confirm_login(auth_data: AccountData, login_challenge: str, login_code: str) -> str:
    return auth_data.confirm_token("buyer", login_challenge, login_code)


def incorrect_code(code: str) -> str:
    return "000000" if code != "000000" else "000001"


def refused_confirmation(auth_data: AccountData, path: str, body: dict[str, str]) -> None:
    result = auth_data.api.call("POST", path, 401, body=body)
    if "access_token" in result:
        pytest.fail("rejected confirmation returned a JWT")


@then("неверный код входа отклонён")
def reject_login_code(auth_data: AccountData, login_challenge: str, login_code: str) -> None:
    refused_confirmation(auth_data, "/tokens/confirmations",
                         {"challenge_id": login_challenge, "code": incorrect_code(login_code)})


@then("код входа нельзя использовать повторно")
@then("код входа не позволяет войти заблокированному покупателю")
def reject_used_or_locked_login(auth_data: AccountData, login_challenge: str, login_code: str) -> None:
    refused_confirmation(auth_data, "/tokens/confirmations",
                         {"challenge_id": login_challenge, "code": login_code})


@when("покупатель запрашивает восстановление доступа")
def request_recovery(auth_data: AccountData) -> None:
    result = auth_data.api.call("POST", "/account-recoveries", 202,
                                body={"email": auth_data.manifest["emails"]["buyer"]})
    if result is not None:
        pytest.fail("recovery request must return an empty response")


@then("код восстановления приходит по email", target_fixture="recovery_code")
def recovery_email(auth_data: AccountData) -> str:
    return Mailbox().code(auth_data.manifest["emails"]["buyer"])


@when("покупатель подтверждает код восстановления")
def confirm_recovery(auth_data: AccountData, recovery_code: str) -> None:
    result = auth_data.api.call("POST", "/account-recoveries/confirmations", 204,
                                body={"email": auth_data.manifest["emails"]["buyer"], "code": recovery_code})
    assert result is None


@when(parsers.parse("покупатель вводит неверный код восстановления, число попыток — {count:d}"))
def recovery_failures(auth_data: AccountData, recovery_code: str, count: int) -> None:
    for _ in range(count):
        refused_confirmation(auth_data, "/account-recoveries/confirmations", {
            "email": auth_data.manifest["emails"]["buyer"], "code": incorrect_code(recovery_code),
        })


@then("код восстановления нельзя использовать повторно")
@then("код восстановления отклонён")
def reject_recovery_code(auth_data: AccountData, recovery_code: str) -> None:
    refused_confirmation(auth_data, "/account-recoveries/confirmations", {
        "email": auth_data.manifest["emails"]["buyer"], "code": recovery_code,
    })


@then("письмо для восстановления не отправляется")
def no_recovery_mail(auth_data: AccountData) -> None:
    if Mailbox().messages(auth_data.manifest["emails"]["buyer"]):
        pytest.fail("recovery mail was delivered for an ineligible account")
