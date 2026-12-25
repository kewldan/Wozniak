#import "@preview/cetz:0.4.2": canvas, draw
#let t(body, size: 11pt) = { set text(size: size, hyphenate: false); set par(leading: 0.35em, spacing: 0.35em, justify: false, first-line-indent: 0pt); align(center, body) }
#let s = 0.6pt + black
#let arr = (end: ">", fill: black, scale: 0.8)
#let box-at(x, y, w, h, body, dash: none) = {
  import draw: *
  rect((x - w / 2, y - h / 2), (x + w / 2, y + h / 2), stroke: if dash == none { s } else { (paint: black, thickness: 0.5pt, dash: dash) }, fill: white)
  content((x, y), box(width: w * 1cm - 4pt, t(body)))
}
#let lab(x, y, body, anchor: "center") = draw.content((x, y), box(fill: white, inset: 1.5pt, t(body, size: 10pt)), anchor: anchor)

#let architecture = canvas(length: 1cm, {
  import draw: *
  rect((0, -0.3), (5.2, 9.2), stroke: (paint: black, thickness: 0.5pt, dash: "dashed"))
  rect((7.6, -0.3), (16.3, 9.2), stroke: (paint: black, thickness: 0.5pt, dash: "dashed"))
  content((2.6, 8.75), t[Машина с заданиями])
  content((11.95, 8.75), t[Сервер мониторинга (Docker Compose)])
  box-at(2.6, 7.5, 4.2, 1.2)[Таймер systemd или cron, flock]
  box-at(2.6, 5.2, 4.2, 1.2)[Обёртка jobrun]
  box-at(2.6, 2.9, 4.2, 1.2)[Команда задания]
  box-at(2.6, 0.6, 4.2, 1.2)[Агент jobrun agent]
  box-at(9.6, 5.2, 3.0, 1.2)[nginx]
  box-at(14.4, 5.2, 3.2, 1.2)[Сервер (Go)]
  box-at(14.4, 7.5, 3.2, 1.2)[PostgreSQL, TimescaleDB]
  box-at(9.6, 2.9, 3.0, 1.2)[Панель (Next.js)]
  box-at(9.6, -1.7, 3.0, 1.0)[Браузер]
  box-at(14.4, -1.7, 3.2, 1.0)[Telegram]
  line((2.6, 6.9), (2.6, 5.8), stroke: s, mark: arr)
  line((2.6, 4.6), (2.6, 3.5), stroke: s, mark: arr)
  line((4.7, 5.2), (8.1, 5.2), stroke: s, mark: arr)
  lab(6.4, 5.75)[start, finish]
  line((11.1, 5.2), (12.8, 5.2), stroke: s, mark: arr)
  lab(11.95, 5.6)[/api/]
  line((9.6, 4.6), (9.6, 3.5), stroke: s, mark: arr)
  lab(9.75, 4.05, anchor: "west")[/]
  line((14.4, 5.8), (14.4, 6.9), stroke: s, mark: (start: ">", end: ">", fill: black, scale: 0.8))
  lab(14.55, 6.35, anchor: "west")[SQL]
  line((13.6, 4.6), (13.6, 0.6), (4.7, 0.6), stroke: s, mark: arr)
  lab(9.2, 0.98)[GET /healthz, GET /metrics]
  line((15.2, 4.6), (15.2, -1.2), stroke: s, mark: arr)
  line((8.1, -1.7), (6.5, -1.7), (6.5, 4.85), (8.1, 4.85), stroke: s, mark: arr)
  lab(6.5, 2.4)[HTTPS]
})

#let sequence = canvas(length: 1cm, {
  import draw: *
  let xs = (1.3, 5.1, 8.9, 12.6, 15.6)
  let names = ([Таймер], [jobrun], [Команда], [Сервер], [База данных])
  let bottom = -9.1
  for (x, n) in xs.zip(names) {
    line((x, -0.4), (x, bottom), stroke: (paint: black, thickness: 0.5pt, dash: "dashed"))
    box-at(x, 0, 2.3, 0.8, n)
  }
  let msg(a, b, y, body, ret: false) = {
    line((xs.at(a), y), (xs.at(b), y), stroke: if ret { (paint: black, thickness: 0.6pt, dash: "dashed") } else { s }, mark: arr)
    lab((xs.at(a) + xs.at(b)) / 2, y + 0.3, body)
  }
  msg(0, 1, -1.2)[запуск службы]
  msg(1, 3, -2.0)[start: run_id, host]
  msg(3, 4, -2.8)[запись]
  msg(3, 1, -3.6, ret: true)[201 Created]
  msg(1, 2, -4.4)[exec]
  msg(2, 1, -5.4, ret: true)[код выхода]
  msg(1, 3, -6.2)[finish: run_id, exit_code]
  msg(3, 4, -7.0)[запись, late]
  msg(3, 1, -7.8, ret: true)[201 Created]
  msg(1, 0, -8.6, ret: true)[код выхода]
})

#let timeline = canvas(length: 1cm, {
  import draw: *
  line((0, 0), (16.2, 0), stroke: s, mark: arr)
  content((16.1, -0.4), t(size: 11pt)[_t_])
  let tick(x, body) = { line((x, -0.18), (x, 0.18), stroke: 1pt + black); content((x, -0.6), t(body)) }
  tick(1.2)[_S_]
  tick(5.4)[_S_ + _D_]
  tick(7.6)[_T_#sub[ф]]
  tick(11.6)[_S_ + _I_]
  tick(14.2)[_T_#sub[с]]
  let span(a, b, y, body) = {
    line((a, y), (b, y), stroke: s, mark: (start: ">", end: ">", fill: black, scale: 0.7))
    content(((a + b) / 2, y + 0.32), t(size: 10.5pt, body))
    line((a, 0.18), (a, y + 0.12), stroke: 0.3pt + black)
    line((b, 0.18), (b, y + 0.12), stroke: 0.3pt + black)
  }
  span(1.2, 5.4, 0.9)[_D_, длительность]
  span(5.4, 7.6, 0.9)[_R_, запас]
  span(1.2, 11.6, 2.0)[_I_, интервал запуска]
  span(11.6, 14.2, 2.0)[_G_, запас]
})

#let run-states = canvas(length: 0.95cm, {
  import draw: *
  box-at(2.2, 0, 3.6, 1.1)[running]
  box-at(8.0, 0, 4.2, 1.1)[finish_overdue]
  box-at(14.1, 1.7, 3.6, 1.1)[succeeded]
  box-at(14.1, -1.7, 3.6, 1.1)[failed]
  line((-0.8, 0), (0.4, 0), stroke: s, mark: arr)
  lab(-0.3, 0.35)[start]
  line((4.0, 0), (5.9, 0), stroke: s, mark: arr)
  lab(4.95, 0.62)[срок #linebreak() истёк]
  line((2.2, 0.55), (2.2, 1.9), (12.3, 1.9), stroke: s, mark: arr)
  lab(7.0, 2.22)[finish, код 0]
  line((2.2, -0.55), (2.2, -1.9), (12.3, -1.9), stroke: s, mark: arr)
  lab(7.0, -2.22)[finish, код не 0]
  line((10.1, 0.25), (11.3, 0.25), (11.3, 1.45), (12.3, 1.45), stroke: s, mark: arr)
  line((10.1, -0.25), (11.3, -0.25), (11.3, -1.45), (12.3, -1.45), stroke: s, mark: arr)
  lab(13.3, 0)[поздний finish, late = true]
})
