---
title: Быстрый старт
description: Сервер, панель и демо-задачи на одной машине с Ubuntu.
---

Поднимем всё на одной чистой машине с Ubuntu 24.04: сервер с панелью и
демо-задачи по таймерам systemd.

## 1. Подготовьте машину

Нужен Docker Engine с плагином Compose:
[инструкция по установке](https://github.com/kewldan/Wozniak/blob/main/CONTRIBUTING.md#linux-ubuntu-2404-docker-engine).

Сроки считаются по часам сервера, поэтому проверьте синхронизацию времени.
В выводе должно быть `System clock synchronized: yes`:

```sh
timedatectl
```

## 2. Запустите сервер и панель

```sh
git clone https://github.com/kewldan/Wozniak.git
cd Wozniak
cp config/jobs.example.yaml config/jobs.yaml
(umask 077; cat > .env <<EOF
POSTGRES_USER=wozniak
POSTGRES_PASSWORD=$(openssl rand -hex 24)
POSTGRES_DB=wozniak
WOZNIAK_HTTP_PORT=8080
WOZNIAK_TOKEN=$(openssl rand -hex 32)
NEXT_PUBLIC_API_MODE=real
EOF
)
docker compose up -d --build
```

Первая сборка занимает несколько минут. Проверьте, что сервер отвечает:

```sh
curl -s http://localhost:8080/api/v1/health
```

В ответе должно быть `"status":"ok"`. Откройте панель по адресу
`http://<адрес-машины>:8080`: там четыре задачи в состоянии «Ожидает запуска».

## 3. Включите демо-задачи

```sh
sudo WOZNIAK_URL=http://localhost:8080 deploy/install.sh --env-file .env
```

Скрипт установит `jobrun`, демо-команды и таймеры, которые срабатывают каждые
пять минут.

:::caution[Токен в командной строке]
Не передавайте `WOZNIAK_TOKEN` прямо в команде `sudo`: она записывает такие
значения в системный журнал. Флаг `--env-file` берёт токен из файла.
:::

## 4. Посмотрите на результат

| Задача | Что делает | Что покажет панель |
|--------|------------|--------------------|
| `demo-success` | Работает 3 с | Успешно |
| `demo-failure` | Завершается с кодом `3` | Ошибка, код `3` |
| `demo-slow` | Работает 45 с при лимите 30 с | Нет подтверждения завершения в срок, затем «Успешно» с опозданием |
| `nightly-backup` | Команды нет | Ожидает запуска, через 24 ч 10 мин — «Нет ожидаемого запуска» |

Не хочется ждать таймера — запустите задачу сразу:

```sh
sudo systemctl start jobrun@demo-success.service
journalctl -u jobrun@demo-success.service -n 20
```

## Дальше

- [Подключите свою задачу](/Wozniak/guide/add-job/).
- [Разберитесь в панели](/Wozniak/guide/panel/).
- [Включите уведомления в Telegram](/Wozniak/guide/telegram/).

:::note[Доступ к панели]
По умолчанию панель видит каждый, кто может открыть адрес. HTTPS она тоже не
настраивает. За пределами доверенной сети ставьте её за прокси с TLS, например
[так](/Wozniak/dev/stand/), и [закройте паролем](/Wozniak/guide/access/).
:::
