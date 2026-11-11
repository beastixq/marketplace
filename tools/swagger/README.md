# Локальные файлы Swagger UI

Версия `swagger-ui-dist` закреплена на 5.34.1 в package.json и package-lock.json.
Сервер встраивает CSS, JavaScript bundle и LICENSE из `internal/handler/v2/swagger`;
браузер не обращается к CDN. YAML берётся из `api/spec.go`.

Восстановление исходных файлов:

```sh
npm ci --prefix tools/swagger --ignore-scripts --no-audit --no-fund
cp tools/swagger/node_modules/swagger-ui-dist/swagger-ui.css tools/swagger/node_modules/swagger-ui-dist/swagger-ui-bundle.js tools/swagger/node_modules/swagger-ui-dist/LICENSE internal/handler/v2/swagger/
```
