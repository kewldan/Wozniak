---
title: Подключить свою задачу
description: Описание задачи на сервере и запуск через systemd, cron или вручную.
---

Нужны два шага: рассказать серверу, как часто задача запускается, и поставить
`jobrun` перед командой.

## 1. Опишите задачу на сервере

Добавьте её в `config/jobs.yaml`:

```yaml
jobs:
  - id: nightly-backup
    name: Ночной бэкап базы
    start_interval: 24h
    max_duration: 30m
    start_grace: 10m
```

| Поле | Что значит |
|------|------------|
| `id` | Латиница в нижнем регистре, цифры, `-` и `_`. Этот же ID получает `jobrun` |
| `name` | Название в панели, необязательно |
| `start_interval` | Наибольшее время между началами запусков |
| `max_duration` | Сколько может длиться запуск |
| `start_grace` | Запас, прежде чем старт считается пропущенным. По умолчанию `1m` |
| `finish_grace` | Запас после `max_duration`. По умолчанию `0s` |

Сервер читает файл при запуске, поэтому перезапустите его:

```sh
docker compose restart server
```

### Как считаются сроки

Пример: задача раз в час, лимит 20 минут, запас на старт 10 минут.

```mermaid
gantt
  dateFormat YYYY-MM-DD HH:mm
  axisFormat %H:%M
  tickInterval 30minute
  section Завершение
  Запуск идёт                    :active, 2026-01-01 03:00, 20m
  Нет подтверждения завершения   :crit, 2026-01-01 03:20, 70m
  section Старт
  Интервал                       :2026-01-01 03:00, 60m
  Запас                          :active, 2026-01-01 04:00, 10m
  Нет запуска                    :crit, 2026-01-01 04:10, 20m
```

- Завершение ждём до: начало + `max_duration` + `finish_grace`.
- Следующий старт ждём до: последнее начало + `start_interval` + `start_grace`.

:::tip[Только по будням]
Wozniak знает интервалы, а не календарь. Для задачи по будням укажите самый
длинный промежуток: с пятницы до понедельника это `72h`.
:::

## 2. Запускайте команду через jobrun

Если `jobrun` на машине ещё нет, установите его
[скриптом из быстрого старта](/Wozniak/guide/quick-start/#3-включите-демо-задачи).
На другой машине склонируйте туда репозиторий, положите `WOZNIAK_TOKEN=…` в
файл с правами `0600` и передайте скрипту этот файл и адрес сервера.

### systemd

Положите команду в файл с именем задачи:

```sh
sudo tee /usr/local/lib/wozniak/jobs/nightly-backup <<'EOF'
#!/bin/sh
set -eu
exec /usr/local/bin/my-backup --all
EOF
sudo chmod 0755 /usr/local/lib/wozniak/jobs/nightly-backup
```

Задайте расписание и включите таймер:

```sh
sudo mkdir -p /etc/systemd/system/jobrun@nightly-backup.timer.d
sudo tee /etc/systemd/system/jobrun@nightly-backup.timer.d/schedule.conf <<'EOF'
[Timer]
OnCalendar=
OnCalendar=*-*-* 03:00:00
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now jobrun@nightly-backup.timer
```

Пустая строка `OnCalendar=` нужна: она отменяет расписание из шаблона «каждые
пять минут».

По умолчанию задача работает от root. Если ей это не нужно,
[задайте отдельного пользователя](/Wozniak/dev/stand/#run-a-job-as-another-user).

### cron

Файл `/etc/cron.d/nightly-backup`:

```sh
0 3 * * * root set -a; . /etc/wozniak/jobrun.env; install -d -m 0700 /run/wozniak/nightly-backup && exec flock --nonblock /run/wozniak/nightly-backup/lock /usr/local/bin/jobrun nightly-backup -- /usr/local/bin/my-backup --all
```

`flock` не даёт запуститься второй копии, пока идёт первая. Пропущенный из-за
этого старт ничего не отправляет серверу.

### Вручную

```sh
export WOZNIAK_URL=http://localhost:8080
export WOZNIAK_TOKEN="$(sed -n 's/^WOZNIAK_TOKEN=//p' .env)"
jobrun nightly-backup -- /usr/local/bin/my-backup --all
```

## 3. Проверьте

```sh
sudo systemctl start jobrun@nightly-backup.service
journalctl -u jobrun@nightly-backup.service -n 20
```

В панели задача станет «Успешно» или «Ошибка». Если не изменилась, загляните
в [частые проблемы](/Wozniak/guide/troubleshooting/).

## Что jobrun делает с вашей командой

- Возвращает её код завершения, а при сигнале — `128 + номер сигнала`.
- Передаёт ей ввод, вывод и сигналы.
- Убирает из её окружения токены Wozniak.
- Если сервер недоступен, всё равно запускает её. Перед командой он ждёт
  сервер не дольше 10 секунд, после неё — не дольше минуты.
