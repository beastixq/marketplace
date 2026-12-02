import json
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


def post(
    base_url: str,
    path: str,
    payload: dict[str, str | bool],
    expected_status: int,
    token: str | None = None,
) -> dict:
    headers = {"Content-Type": "application/json"}
    if token is not None:
        headers["Authorization"] = f"Bearer {token}"
    request = Request(base_url + path, json.dumps(payload).encode(), headers)
    with urlopen(request, timeout=10) as response:
        if response.status != expected_status:
            raise RuntimeError(f"{path} returned HTTP {response.status}, expected {expected_status}")
        return json.load(response)


def login(base_url: str, email: str, password: str) -> str:
    result = post(base_url, "/api/v2/tokens", {"email": email, "password": password}, 201)
    token = result.get("access_token")
    if not isinstance(token, str) or not token:
        raise RuntimeError("Buyer login did not return a token.")
    return token


def prepare_buyer(base_url: str, index: int, password: str):
    name = f"p{index}"
    email = f"{name}@lab4.test"
    try:
        account = post(base_url, "/api/v2/users", {
            "email": email,
            "password": password,
            "full_name": f"{name} {name}",
            "role": "buyer",
        }, expected_status=201)
        if not isinstance(account.get("id"), int):
            raise RuntimeError("registration did not return an ID")
        token = login(base_url, email, password)
        address = post(base_url, "/api/v2/users/me/addresses", {
            "city": "c1",
            "street": "s1",
            "house": "1",
            "zip_code": "123456",
            "is_default": True,
        }, expected_status=201, token=token)
        if not isinstance(address.get("id"), int):
            raise RuntimeError("address creation did not return an ID")
    except HTTPError as error:
        message = error.read(1024).decode(errors="replace")
        raise RuntimeError(f"{name}: {error.url} returned HTTP {error.code}: {message}") from error
    except (URLError, RuntimeError) as error:
        raise RuntimeError(f"{name}: {error}") from error


def verify_buyer_login(base_url: str, password: str):
    try:
        login(base_url, "p1@lab4.test", password)
    except HTTPError as error:
        if error.code == 401:
            raise ValueError("The snapshot needs buyers with the current Lab 4 password. Run prepare again.") from error
        raise
