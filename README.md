# TermTyper

A terminal typing test — play it locally or over SSH.

[![Deploy](https://github.com/Erik-Z/TermTyper/actions/workflows/deploy.yml/badge.svg)](https://github.com/Erik-Z/TermTyper/actions/workflows/deploy.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![SSH](https://img.shields.io/badge/play%20over-SSH-4D4D4D?logo=gnubash&logoColor=white)](#play-over-ssh)

![Demo](assets/demo.gif)

## Features

- **Three test modes** — timed, word count, and zen (type freely).
- **Live WPM chart** — speed per second with WPM, raw WPM, and accuracy.
- **Replay** — watch your last run back, keystroke by keystroke.
- **Profile & levels** — best/average WPM, consistency, accuracy, per-mode stats, and Monkeytype-style XP levels.
- **Test history** — every run stored in SQLite and browsable, paginated.
- **Global leaderboard** — per mode and time window (today, week, all time), with your own rank.
- **Daily challenge** — one shared passage per day from a 1000-passage corpus of famous books; one attempt per player, results feed XP and the daily board.
- **Themes** — ten color themes.
- **Play over SSH** — serve the whole app on a port and anyone with an SSH client can play.

## Screenshots

| | |
| --- | --- |
| ![Main menu](assets/main-menu.png) | ![Timer test](assets/timer.png) |
| ![Profile](assets/profile.png) | ![Leaderboard](assets/leaderboard.png) |

![Daily challenge](assets/daily.png)

## Run it

```sh
go run .        # play locally
```

### Play over SSH

```sh
go run . serve                  # serves on localhost:22222
go run . serve --host network   # reachable from the network
```

Then connect from any terminal:

```sh
ssh -p 22222 localhost
```

### Docker

```sh
docker compose up -d --build
ssh -p 22222 localhost
```

The database and SSH host key live in the `termtyper-data` volume.

## Captures

The screenshots and demo GIF are recorded with [VHS](https://github.com/charmbracelet/vhs):

```sh
go build -o ./tmp/app.exe .
vhs assets/demo.tape
```

## Stack

Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), [Wish](https://github.com/charmbracelet/wish) for SSH, SQLite, and Sentry for error reporting.
