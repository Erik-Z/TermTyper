# TermTyper

A terminal typing test — play it locally or over SSH.

[![Deploy](https://github.com/Erik-Z/TermTyper/actions/workflows/deploy.yml/badge.svg)](https://github.com/Erik-Z/TermTyper/actions/workflows/deploy.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![SSH](https://img.shields.io/badge/play%20over-SSH-4D4D4D?logo=gnubash&logoColor=white)](#play-over-ssh)

![Demo](assets/demo.gif)

## Features

- **Three test modes** — timed, word count, and zen (type freely).
- **Replay** — watch your last run back, keystroke by keystroke.
- **Profile & levels** — best/average WPM, consistency, accuracy, per-mode stats, and levels.
- **Global leaderboard** — see how you stack up against other players on a global leaderboard.
- **Daily challenge** — a daily challenge that you can try once a day.
- **Play over SSH** — serve the whole app on a port and anyone with an SSH client can play.

## Screenshots

| | |
| --- | --- |
| ![Main menu](assets/main-menu.png) | ![Timer test](assets/timer.png) |
| ![Profile](assets/profile.png) | ![Leaderboard](assets/leaderboard.png) |

![Daily challenge](assets/daily.png)

## Run it

```sh
go run ./cmd/ssh-server        # play locally
```

### Play over SSH

```sh
go run ./cmd/ssh-server serve                  # serves on localhost:22222
go run ./cmd/ssh-server serve --host network   # reachable from the network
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

## Stack

Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), [Wish](https://github.com/charmbracelet/wish) for SSH, SQLite, and Sentry for error reporting.
