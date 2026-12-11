# Схема базы данных

## `users` — Пользователи системы
| Поле          | Тип          | Ограничения                                             |
| ------------- | ------------ | ------------------------------------------------------- |
| id            | BIGSERIAL    | PRIMARY KEY                                             |
| email         | VARCHAR(255) | NOT NULL, UNIQUE                                        |
| password_hash | VARCHAR(255) | NOT NULL                                                |
| full_name     | VARCHAR(255) | NOT NULL                                                |
| phone         | VARCHAR(30)  |                                                         |
| role          | VARCHAR(20)  | NOT NULL, CHECK IN ('buyer','seller','admin','analyst') |
| created_at    | TIMESTAMPTZ  | NOT NULL DEFAULT NOW()                                  |
| deleted_at    | TIMESTAMPTZ  | мягкое удаление                                         |

## `sellers` — Профили продавцов (1:1 с users)
| Поле         | Тип          | Ограничения                                         |
| ------------ | ------------ | --------------------------------------------------- |
| id           | BIGSERIAL    | PRIMARY KEY                                         |
| user_id      | BIGINT       | NOT NULL, FK → users(id) ON DELETE RESTRICT, UNIQUE |
| company_name | VARCHAR(255) | NOT NULL                                            |
| description  | TEXT         |                                                     |
| rating       | NUMERIC(3,2) |                                                     |
| created_at   | TIMESTAMPTZ  | NOT NULL DEFAULT NOW()                              |

## `categories` — Категории товаров (иерархия через самоссылку)
| Поле        | Тип          | Ограничения                            |
| ----------- | ------------ | -------------------------------------- |
| id          | BIGSERIAL    | PRIMARY KEY                            |
| parent_id   | BIGINT       | FK → categories(id) ON DELETE SET NULL |
| name        | VARCHAR(255) | NOT NULL, UNIQUE                       |
| description | TEXT         |                                        |

## `products` — Товары
| Поле              | Тип           | Ограничения                                                                   |
| ----------------- | ------------- | ----------------------------------------------------------------------------- |
| id                | BIGSERIAL     | PRIMARY KEY                                                                   |
| seller_id         | BIGINT        | NOT NULL, FK → sellers(id) ON DELETE RESTRICT                                 |
| name              | VARCHAR(255)  | NOT NULL                                                                      |
| description       | TEXT          |                                                                               |
| price             | NUMERIC(12,2) | NOT NULL, CHECK (price > 0)                                                   |
| stock_quantity    | INTEGER       | NOT NULL DEFAULT 0, CHECK (>= 0)                                              |
| reserved_quantity | INTEGER       | NOT NULL DEFAULT 0, CHECK (>= 0), CHECK (reserved_quantity <= stock_quantity) |
| rating            | NUMERIC(3,2)  | пересчитывается триггером                                                     |
| revision          | BIGINT        | NOT NULL DEFAULT 1, CHECK (> 0), увеличивается DB-триггерами                   |
| created_at        | TIMESTAMPTZ   | NOT NULL DEFAULT NOW()                                                        |
| deleted_at        | TIMESTAMPTZ   | мягкое удаление                                                               |

## `product_categories` — Связь M:N (товары ↔ категории)
| Поле        | Тип    | Ограничения                                     |
| ----------- | ------ | ----------------------------------------------- |
| product_id  | BIGINT | NOT NULL, FK → products(id) ON DELETE CASCADE   |
| category_id | BIGINT | NOT NULL, FK → categories(id) ON DELETE CASCADE |
|             |        | PRIMARY KEY (product_id, category_id)           |

## `addresses` — Адреса доставки
| Поле       | Тип          | Ограничения                                        |
| ---------- | ------------ | -------------------------------------------------- |
| id         | BIGSERIAL    | PRIMARY KEY                                        |
| user_id    | BIGINT       | NOT NULL, FK → users(id) ON DELETE CASCADE         |
| city       | VARCHAR(100) | NOT NULL                                           |
| street     | VARCHAR(255) | NOT NULL                                           |
| house      | VARCHAR(20)  | NOT NULL                                           |
| apartment  | VARCHAR(20)  | есть в БД, сейчас не используется доменной моделью |
| zip_code   | VARCHAR(20)  | NOT NULL                                           |
| is_default | BOOLEAN      | NOT NULL DEFAULT FALSE                             |
| created_at | TIMESTAMPTZ  | NOT NULL DEFAULT NOW()                             |

## `orders` — Заказы
| Поле         | Тип           | Ограничения                                                                     |
| ------------ | ------------- | ------------------------------------------------------------------------------- |
| id           | BIGSERIAL     | PRIMARY KEY                                                                     |
| user_id      | BIGINT        | NOT NULL, FK → users(id) ON DELETE RESTRICT                                     |
| address_id   | BIGINT        | FK → addresses(id) ON DELETE RESTRICT (nullable для draft)                      |
| status       | VARCHAR(30)   | NOT NULL, CHECK IN ('draft','pending','paid','shipped','delivered','cancelled') |
| seller_id    | BIGINT        | FK → sellers(id) ON DELETE RESTRICT (добавлено миграцией 006)                   |
| total_amount | NUMERIC       | NOT NULL, конечное неотрицательное значение с не более чем 2 дробными знаками |
| created_at   | TIMESTAMPTZ   | NOT NULL DEFAULT NOW()                                                          |
| updated_at   | TIMESTAMPTZ   | NOT NULL DEFAULT NOW()                                                          |

Миграция `015_v2_order_snapshot.sql` добавляет поля checkout:

| Поле | Тип | Ограничения |
| --- | --- | --- |
| payment_policy | TEXT | NOT NULL DEFAULT 'legacy', legacy или v2 |
| checked_out_at | TIMESTAMPTZ | Обязательно для v2 |
| payment_expires_at | TIMESTAMPTZ | Для v2 обязательно и позже checked_out_at |
| snapshot_address_id | BIGINT | Исторический ID адреса, обязательно для v2 |
| snapshot_city | VARCHAR(100) | Обязательно для v2 |
| snapshot_street | VARCHAR(255) | Обязательно для v2 |
| snapshot_house | VARCHAR(20) | Обязательно для v2 |
| snapshot_zip_code | VARCHAR(20) | Обязательно для v2 |
| snapshot_is_default | BOOLEAN | Исторический флаг, обязательно для v2 |

V2-заказ обязан иметь продавца и ссылку на адрес, его статус не может быть draft.
Снимок, policy и сроки неизменяемы после checkout. Ссылка `address_id` сохраняет
запрет удаления используемого адреса; редактирование книги не меняет снимок.
Legacy-заказы сохраняют прежние nullable-поля и живой адрес. Новые базы создаются
полным прогоном миграций; массового преобразования legacy-данных нет.

Ограничения:
- одна draft-корзина на пользователя через partial unique index `ux_orders_one_draft_per_user`;

### Жизненный цикл заказа
```
draft → pending → paid → shipped → delivered
                    ↘       ↘
                  cancelled  cancelled
```
| Переход                  | Кто                      | Действие                         |
| ------------------------ | ------------------------ | -------------------------------- |
| draft → pending          | Покупатель               | Оформляет заказ (выбирает адрес) |
| pending → paid           | Покупатель               | Оплачивает                       |
| paid → shipped           | Продавец                 | Отмечает отправку                |
| shipped → delivered      | Продавец                 | Отмечает доставку                |
| pending/paid → cancelled | Покупатель/администратор | Отменяет до отправки             |
| pending → cancelled      | Фоновый worker           | Истечение окна оплаты            |

## `order_items` — Позиции заказа
| Поле              | Тип           | Ограничения                                    |
| ----------------- | ------------- | ---------------------------------------------- |
| id                | BIGSERIAL     | PRIMARY KEY                                    |
| order_id          | BIGINT        | NOT NULL, FK → orders(id) ON DELETE CASCADE    |
| product_id        | BIGINT        | NOT NULL, FK → products(id) ON DELETE RESTRICT |
| quantity          | INTEGER       | NOT NULL, CHECK (> 0)                          |
| price_at_purchase | NUMERIC(12,2) | NOT NULL, CHECK (> 0)                          |
|                   |               | UNIQUE (order_id, product_id)                  |

## `reviews` — Отзывы покупателей
| Поле       | Тип         | Ограничения                                   |
| ---------- | ----------- | --------------------------------------------- |
| id         | BIGSERIAL   | PRIMARY KEY                                   |
| user_id    | BIGINT      | NOT NULL, FK → users(id) ON DELETE CASCADE    |
| product_id | BIGINT      | NOT NULL, FK → products(id) ON DELETE CASCADE |
| rating     | SMALLINT    | NOT NULL, CHECK BETWEEN 1 AND 5               |
| comment    | TEXT        |                                               |
| created_at | TIMESTAMPTZ | NOT NULL DEFAULT NOW()                        |
|            |             | UNIQUE (user_id, product_id)                  |

## `product_price_history` — Журнал изменений цен (заполняется триггером)
| Поле       | Тип           | Ограничения                                   |
| ---------- | ------------- | --------------------------------------------- |
| id         | BIGSERIAL     | PRIMARY KEY                                   |
| product_id | BIGINT        | NOT NULL, FK → products(id) ON DELETE CASCADE |
| old_price  | NUMERIC(12,2) | NOT NULL                                      |
| new_price  | NUMERIC(12,2) | NOT NULL                                      |
| changed_at | TIMESTAMPTZ   | NOT NULL DEFAULT NOW()                        |
| changed_by | TEXT          | NOT NULL DEFAULT current_user                 |

## Индексы
```sql
CREATE INDEX ON products (seller_id);
CREATE INDEX ON products (price);
CREATE INDEX ON orders (user_id);
CREATE UNIQUE INDEX ux_orders_one_draft_per_user ON orders (user_id) WHERE status = 'draft';
CREATE INDEX ON orders (status, created_at);
CREATE INDEX ON reviews (product_id);
CREATE INDEX ON product_categories (category_id);
CREATE INDEX ON products (id) WHERE deleted_at IS NULL;
CREATE INDEX ON users (id) WHERE deleted_at IS NULL;
```

## `checkout_receipts` — Результаты идемпотентного checkout

| Поле | Тип | Ограничения |
| --- | --- | --- |
| buyer_id | BIGINT | FK → users(id) ON DELETE RESTRICT, часть PK |
| idempotency_key | TEXT | Нормализованный UUID, часть PK, длина 1–200 |
| payload | BYTEA | NOT NULL, нормализованные cart_id/address_id |
| result | JSONB | NOT NULL, неизменяемый CheckoutResult |
| completed_at | TIMESTAMPTZ | NOT NULL |
| expires_at | TIMESTAMPTZ | NOT NULL, completed_at + 24 часа |

UPDATE receipt запрещён триггером. Истёкший receipt может быть удалён и заменён
в транзакции с guard ключа. Сохранение заказов, резервов и receipt атомарно.
Индекс `ix_checkout_receipts_expires_at` поддерживает выборку истёкших записей.

Индексы миграции 015 также покрывают `orders.address_id`, `orders.seller_id`
и pending v2 deadlines. `products.revision` увеличивается на product writes
и изменения product_categories, включая cascade при удалении категории.

Миграция 017 расширяет `users.phone` до `VARCHAR(30)` для v2. Legacy-адаптер
сохраняет прежнюю границу 20 символов. На `checkout_receipts` явно выданы
`ALL PRIVILEGES` роли `marketplace_admin` и `SELECT` роли `marketplace_analyst`.

## Схема `authentication`

В той же базе `marketplace` выделено отдельное пространство имён для
служебных данных аутентификации. Роль `marketplace_reader` не имеет доступа
к этой схеме, а прежнее право чтения каталога сохранено.

### `authentication.auth_state`

| Поле | Тип | Ограничения |
| --- | --- | --- |
| user_id | BIGINT | PK, FK → public.users(id) ON DELETE CASCADE |
| failed_attempts | INTEGER | NOT NULL, ≥ 0 |
| locked_until | TIMESTAMPTZ | Не NULL при блокировке; число попыток > 0 |

### `authentication.auth_challenges`

| Поле | Тип | Ограничения |
| --- | --- | --- |
| id | UUID | NOT NULL, UNIQUE |
| user_id | BIGINT | Часть PK, FK → public.users(id) ON DELETE CASCADE |
| purpose | TEXT | Часть PK, login или recovery |
| digest | BYTEA | NOT NULL, 32 байта; HMAC, не исходный код |
| created_at | TIMESTAMPTZ | NOT NULL |
| expires_at | TIMESTAMPTZ | NOT NULL, позже created_at |
| failed_attempts | INTEGER | NOT NULL, ≥ 0 (подтверждение восстановления) |
| sent | BOOLEAN | NOT NULL, DEFAULT FALSE; SMTP-сервер принял письмо |

Запись состояния и подтверждения изменяется в транзакции под блокировкой
строки пользователя. На один аккаунт допускается одно подтверждение каждого
назначения; физическое удаление аккаунта каскадно удаляет обе записи.
Лимит попыток задаёт конфигурация приложения, а не ограничение таблицы.
Признак `sent` обновляется после отправки письма только для исходного UUID
подтверждения. После замены или удаления записи запоздалое завершение отправки
не изменяет новое подтверждение. До принятия письма почтовым сервером код
не считается действительным; ранее созданные записи после миграции требуют
нового кода.
