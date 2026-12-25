---
title: Что делать, если…
description: Все состояния задач и машин и ссылки на проверки.
sidebar:
  label: Обзор состояний
---

| В панели | Что случилось | Срочность |
|----------|---------------|-----------|
| [Ошибка](/Wozniak/guide/states/failed/) | Команда завершилась неудачно | Разберитесь |
| [Нет подтверждения завершения в срок](/Wozniak/guide/states/finish-overdue/) | Начало есть, конца нет | Разберитесь |
| [Нет ожидаемого запуска](/Wozniak/guide/states/start-overdue/) | Запуск не начался | Разберитесь |
| [Ожидает запуска](/Wozniak/guide/states/pending/) | Запусков ещё не было | Подождите |
| [Выполняется](/Wozniak/guide/states/running/) | Команда работает | Всё в порядке |
| [Успешно](/Wozniak/guide/states/succeeded/) | Последний запуск удался | Всё в порядке |
| [Машина не на связи](/Wozniak/guide/states/machine-down/) | Сервер не получил ответа агента | Разберитесь |

## Как состояния сменяют друг друга

```mermaid
stateDiagram-v2
  state "Ожидает запуска" as pending
  state "Выполняется" as running
  state "Успешно" as succeeded
  state "Ошибка" as failed
  state "Нет подтверждения завершения" as finish_overdue
  state "Нет ожидаемого запуска" as start_overdue

  [*] --> pending
  pending --> running: старт
  running --> succeeded: код 0
  running --> failed: другой код
  running --> finish_overdue: вышел срок
  finish_overdue --> succeeded: код 0, с опозданием
  finish_overdue --> failed: другой код
  pending --> start_overdue: старта нет в срок
  succeeded --> start_overdue: старта нет в срок
  failed --> start_overdue: старта нет в срок
  succeeded --> running: старт
  failed --> running: старт
  start_overdue --> running: старт
```

Если просрочены и завершение, и следующий старт, панель показывает завершение:
зависший запуск сам мешает начаться новому. Точные правила описаны в
[модели состояний](/Wozniak/dev/state-model/).
