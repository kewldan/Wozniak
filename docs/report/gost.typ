// Оформление по ГОСТ 7.32-2017.
#let mono-font = "PT Mono"
#let struct-names = state("struct", ())
#let app = state("app", none)

#let _mark(kind, key) = [#metadata((kind: kind, key: key))#label(kind)]
#let _items(kind) = query(label(kind))
#let _number(kind, el) = {
  let a = app.at(el.location())
  let n = 0
  for x in _items(kind) {
    if app.at(x.location()) == a { n += 1 }
    if x.location() == el.location() { break }
  }
  if a == none { str(n) } else { a + "." + str(n) }
}
#let _find(kind, key) = {
  let hit = _items(kind).filter(x => x.value.key == key)
  assert(hit.len() == 1, message: kind + ": ключ «" + key + "» найден " + str(hit.len()) + " раз")
  hit.first()
}
// Ссылки на номера таблиц, рисунков, формул и приложений.
#let nt(key) = context { let e = _find("tbl", key); link(e.location(), _number("tbl", e)) }
#let nf(key) = context { let e = _find("fig", key); link(e.location(), _number("fig", e)) }
#let ne(key) = context { let e = _find("eqn", key); link(e.location(), "(" + _number("eqn", e) + ")") }
#let na(key) = context { let e = _find("apx", key); link(e.location(), app.at(e.location())) }

// Ссылки на источники: номер равен порядку первого упоминания.
#let _order() = {
  let seen = ()
  for x in query(<src>) { if x.value not in seen { seen.push(x.value) } }
  seen
}
#let src(..keys) = {
  for k in keys.pos() [#metadata(k)<src>]
  context {
    let o = _order()
    let ns = keys.pos().map(k => o.position(x => x == k) + 1).sorted()
    ns.map(n => link(label("bib-" + str(n)), "[" + str(n) + "]")).join(", ")
  }
}
#let sources(db) = context {
  let o = _order()
  for k in db.keys() { assert(k in o, message: "источник не упомянут в тексте: " + k) }
  for (i, k) in o.enumerate() {
    [#par(first-line-indent: (amount: 1.25cm, all: true), justify: false)[#(i + 1). #db.at(k)]#label("bib-" + str(i + 1))]
  }
}

#let struct(body, outlined: true) = {
  pagebreak(weak: true)
  heading(level: 1, numbering: none, outlined: outlined, supplement: [struct], upper(body))
}
#let appendix(letter, key, title) = {
  pagebreak(weak: true)
  app.update(letter)
  counter(heading).update(0)
  _mark("apx", key)
  heading(level: 1, numbering: none, supplement: [apx], [ПРИЛОЖЕНИЕ #letter#linebreak()#title])
}

#let table-text(body) = {
  set text(size: 12pt, hyphenate: false)
  set par(leading: 0.28em, spacing: 0.28em, first-line-indent: 0pt, justify: false)
  body
}
// Таблица с заголовком слева и строкой «Продолжение таблицы N» на следующих страницах.
#let lead(body) = block(sticky: true, above: 0.725em, below: 0.725em, par(first-line-indent: (amount: 1.25cm, all: true), body))
#let tbl(key, title, columns, head, align: left, breakable: true, ..cells) = {
  let n = columns.len()
  let al = if type(align) == array { align } else { (align,) * n }
  block(above: 1.35em, below: 1.35em, breakable: breakable, width: 100%, {
    _mark("tbl", key)
    table-text(table(
      columns: columns, stroke: 0.5pt + black, inset: (x: 5pt, y: 4.5pt),
      align: (x, y) => if y == 1 { center + horizon } else { al.at(x) + top },
      table.header(
        table.cell(colspan: n, stroke: none, inset: (x: 0pt, top: 0pt, bottom: 6pt), align: left, {
          set text(size: 14pt, hyphenate: false)
          context {
            let e = _find("tbl", key)
            let num = _number("tbl", e)
            if here().page() == e.location().page() [Таблица #num – #title] else { std.align(right)[Продолжение таблицы #num] }
          }
        }),
        ..head.map(strong),
      ),
      ..cells.pos(),
    ))
  })
}
#let fig(key, title, body) = block(above: 1.35em, below: 1.35em, breakable: false, width: 100%, {
  set align(center)
  set par(first-line-indent: 0pt, justify: false)
  body
  v(0.55em, weak: true)
  _mark("fig", key)
  set text(hyphenate: false)
  context [Рисунок #_number("fig", _find("fig", key)) – #title]
})
#let eqn(key, body) = block(above: 1.6em, below: 1.6em, width: 100%, breakable: false, {
  _mark("eqn", key)
  set par(first-line-indent: 0pt)
  grid(columns: (1.5cm, 1fr, 1.5cm), align: (left, center + horizon, right + horizon),
    [], math.equation(block: true, numbering: none, body), context [(#_number("eqn", _find("eqn", key)))])
})
#let where(..items) = {
  set par(justify: true)
  for (i, it) in items.pos().enumerate() {
    let (s, d) = it
    if i == 0 [где #s – #d] else [#h(1.7em)#s – #d]
    if i < items.pos().len() - 1 [;] else [.]
    parbreak()
  }
}
#let code(body) = block(above: 0.9em, below: 0.9em, width: 100%, stroke: 0.5pt + black, inset: 7pt, breakable: true, {
  set par(leading: 0.42em, spacing: 0.42em, first-line-indent: 0pt, justify: false)
  set text(size: 10.5pt / 0.8 / 1.12)
  body
})
// Простые перечисления разделяются запятой, сложные (с запятыми внутри) – точкой с запятой.
#let items(sep: ";", ..xs) = for (i, x) in xs.pos().enumerate() {
  par[– #x#if i < xs.pos().len() - 1 [#sep] else [.]]
}

#let setup(body) = {
  set document(title: "Отчет по учебной ознакомительной практике. Wozniak – мониторинг периодических заданий", author: "Команда № 28 «Возняк»", date: datetime(year: 2026, month: 12, day: 25))
  set page(paper: "a4", margin: (left: 30mm, right: 15mm, top: 20mm, bottom: 20mm), footer-descent: 30%,
    footer: context if here().page() > 1 { align(center, text(size: 14pt, str(here().page()))) })
  set text(font: "Times New Roman", size: 14pt, lang: "ru", region: "RU", fill: black, top-edge: 0.7em, bottom-edge: -0.3em, hyphenate: true, costs: (widow: 1000%, orphan: 1000%))
  set par(leading: 0.725em, spacing: 0.725em, justify: true, first-line-indent: (amount: 1.25cm, all: true))
  show raw: set text(font: mono-font, size: 1.12em, hyphenate: false)
  show raw.where(block: false): it => if it.text.len() < 30 { box(it) } else { it }
  show math.equation: set text(font: ("New Computer Modern Math", "Times New Roman"))
  set heading(numbering: (..n) => n.pos().map(str).join("."))
  show heading: set text(size: 14pt, weight: "bold", hyphenate: false)
  show heading: it => {
    set par(justify: false, first-line-indent: 0pt)
    if it.supplement in ([struct], [apx]) {
      block(above: 0pt, below: 1.45em, width: 100%, sticky: true, align(center, it.body))
    } else {
      if it.level == 1 { pagebreak(weak: true) }
      block(above: if it.level == 1 { 0pt } else { 1.45em }, below: 1.1em, width: 100%, sticky: true,
        pad(left: 1.25cm, [#counter(heading).display() #it.body]))
    }
  }
  body
}

#let contents() = {
  struct([Содержание], outlined: false)
  context {
    set par(first-line-indent: 0pt, justify: false, spacing: 0.6em, leading: 0.4em)
    for h in query(heading.where(outlined: true)) {
      let loc = h.location()
      let num = if h.numbering != none { counter(heading).at(loc).map(str).join(".") + " " } else { "" }
      let ttl = if h.supplement == [apx] {
        let e = _items("apx").filter(x => x.location().page() == loc.page()).first()
        [ПРИЛОЖЕНИЕ #app.at(loc) #h.body.children.last()]
      } else { h.body }
      link(loc, grid(columns: (1fr, 1.6em), align: (left + bottom, right + bottom),
        pad(left: (h.level - 1) * 1em, [#num#ttl #box(width: 1fr, repeat(gap: 0.12em)[.])]), str(loc.page())))
    }
  }
}
