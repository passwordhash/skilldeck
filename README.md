<img src="./assets/logo_header.png" alt="SkillDeck" width="716"/>


<a href="https://go.dev/"><img src="./assets/made-with-go.svg" alt="Made with Go" /></a>
<a href="https://www.sqlite.org/"><img src="./assets/storage-sqlite.svg" alt="Storage SQLite" /></a>
<a href="https://react.dev/"><img src="./assets/workbench-react.svg" alt="Workbench React" /></a>
<a href="https://github.com/passwordhash/skilldeck/releases"><img src="./assets/single-binary.svg" alt="Single Binary" /></a>


# SkillDeck

Локальный control plane для управления скиллами, промптами, субагентами и контекстным бюджетом AI-агентов (**Pi**, **Codex**, **Antigravity**)

<img src="./assets/workbench_preview.png" alt="SkillDeck Workbench UI" width="900"/>

## 🛠️ Технологический стек

**Сервер и CLI:** Golang 1.26, встроенный REST API, live-watcher на [fsnotify](https://github.com/fsnotify/fsnotify), статика через `go:embed`

**Веб-интерфейс:** [React 19](https://react.dev/), TypeScript, Tailwind CSS v4, [XYFlow](https://reactflow.dev/), ELKjs

**DB:** SQLite ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) — без CGO, один статический бинарник)

## ❕ Требования к установке

Для сборки из исходников на вашем компьютере должны быть установлены [Go](https://go.dev/) версии **1.26+**, [Node.js](https://nodejs.org/) **20+** с **npm** и утилита **make**. *(Для запуска готового бинарника из [Releases](https://github.com/passwordhash/skilldeck/releases) зависимости не требуются).*

## 💾 Установка

Склонируйте репозиторий

```bash
git clone git@github.com:passwordhash/skilldeck.git
```

Перейдите в папку с проектом

```bash
cd skilldeck
```

Соберите веб-интерфейс и бинарник через _make_

```bash
make web-build
make build
```

## 🚀 Запуск вручную

Запуск локального сервера и веб-панели (`http://127.0.0.1:7420`):

```bash
./bin/skilldeck serve --open
```

Основные команды CLI:

```bash
./bin/skilldeck status [--project <dir>]
./bin/skilldeck set <entity> --harness <id|all> --mode <auto|manual|off> [--project <dir>]
./bin/skilldeck profile list
./bin/skilldeck profile save <name> [--description <text>]
./bin/skilldeck profile apply <name-or-id>
./bin/skilldeck doctor
./bin/skilldeck backup list
./bin/skilldeck backup restore <id>
./bin/skilldeck analyze
```

Кросс-компиляция статических бинарников (`darwin/arm64` и `linux/amd64`):

```bash
make build-darwin-arm64
make build-linux-amd64
```

## 📄 Документация

- **Workbench UI** (`http://127.0.0.1:7420`) — четыре экрана: **Graph** (граф зависимостей и коллизий), **Matrix** (матрица видимости `auto` / `manual` / `off` глобально и по проектам), **Context & Sessions** (стартовый токен-бюджет и история сессий), **Doctor** (диагностика симлинков и дрейфа конфигов с откатом через бэкапы)
- **Хранение данных** — `~/.local/share/skilldeck/` (`state.db`, проекции, бэкапы) и `~/.config/skilldeck/` (`config.json`, кастомные адаптеры `harnesses/`); переопределяется переменной `SKILLDECK_HOME`
- [**Готовые сборки в Releases**](https://github.com/passwordhash/skilldeck/releases)

## 🙋‍♂️ Автор

*Backend разработчик на Go*

**Ярослав [@prostoYaroslav](https://t.me/prostoYaroslav)**
