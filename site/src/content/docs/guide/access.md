---
title: Закрыть панель паролем
description: Как включить вход по паролю средствами nginx и не сломать приём событий.
---

Собственного входа у панели нет: её видит каждый, кто может открыть адрес.
Если это не подходит, включите basic auth в nginx, который уже стоит перед
панелью. Браузер спросит имя и пароль до загрузки страницы.

:::caution[Нужен HTTPS]
Basic auth передаёт пароль почти открытым текстом. Включайте его за прокси с
TLS, например [так](/Wozniak/dev/stand/), или в доверенной сети.
:::

## Включить

Все команды выполняйте на сервере, из каталога репозитория.

1. Создайте файл с паролем. `openssl` спросит его дважды:

   ```sh
   sudo install -d -m 0755 /etc/wozniak
   printf 'admin:%s\n' "$(openssl passwd -6)" | sudo tee /etc/wozniak/htpasswd >/dev/null
   sudo chown root:101 /etc/wozniak/htpasswd
   sudo chmod 0640 /etc/wozniak/htpasswd
   ```

   `101` — группа nginx внутри контейнера.

2. Создайте настройку nginx:

   ```sh
   sudo tee /etc/wozniak/nginx-auth.conf >/dev/null <<'EOF'
   map $uri $wozniak_auth {
     default          "Wozniak";
     /api/v1/events   off;
     /api/v1/health   off;
   }
   auth_basic           $wozniak_auth;
   auth_basic_user_file /etc/nginx/htpasswd;
   EOF
   ```

3. Подключите оба файла к контейнеру. Создайте `compose.override.yaml`:

   ```yaml
   services:
     nginx:
       volumes:
         - /etc/wozniak/nginx-auth.conf:/etc/nginx/conf.d/auth.conf:ro
         - /etc/wozniak/htpasswd:/etc/nginx/htpasswd:ro
   ```

   Если в `.env` есть `COMPOSE_FILE`, допишите файл в конец через двоеточие:

   ```ini
   COMPOSE_FILE=compose.yaml:deploy/traefik/compose.yaml:compose.override.yaml
   ```

4. Примените:

   ```sh
   docker compose up -d nginx
   ```

## Почему два адреса открыты

- **`/api/v1/events`** принимает события от `jobrun`. Он защищён своим токеном
  и передаёт его в том же заголовке `Authorization`, что и пароль. С паролем
  события перестали бы доходить.
- **`/api/v1/health`** нужен внешним проверкам и отвечает только, готовы ли
  сервер и база.

Остальное, включая историю и описание API, без пароля не откроется.

## Проверить

Подставьте свой адрес:

```sh
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/
curl -s -o /dev/null -w '%{http_code}\n' -u admin http://localhost:8080/
```

Первая команда выведет `401`, вторая спросит пароль и выведет `200`. Затем
запустите любую задачу через `jobrun` и убедитесь, что она появилась в панели.

## Добавить или убрать человека

Каждая строка файла — один пользователь. Перезапуск не нужен:

```sh
printf 'anna:%s\n' "$(openssl passwd -6)" | sudo tee -a /etc/wozniak/htpasswd >/dev/null
```

Чтобы закрыть доступ, удалите строку через `sudo nano /etc/wozniak/htpasswd` и
выполните `docker compose restart nginx`: редактор может заменить файл новым, а
контейнер продолжит видеть старый.

## Чего basic auth не умеет

Ролей, выхода из учётной записи и единого входа нет: все вошедшие видят одно и
то же. Вход через Keycloak с ролями записан в
[бэклоге](/Wozniak/dev/backlog/#2-sign-in-through-keycloak).
