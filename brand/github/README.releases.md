<p align="center">
  <img alt="decibel: self-hosted voice and chat. Your server. Your sound." src=".github/assets/banner.png" width="820">
</p>

<p align="center">
  <a href="https://github.com/safetymax/decibel-releases/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/safetymax/decibel-releases?label=release&color=ff8069&labelColor=29162a"></a>
  <img alt="Platforms: Linux and Windows" src="https://img.shields.io/badge/platforms-Linux%20%7C%20Windows-ffe8b2?labelColor=29162a">
  <a href="https://github.com/safetymax/decibel"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-ffe8b2?labelColor=29162a"></a>
</p>

<p align="center">
  One friend runs the server. Everyone else joins with an invite.<br>
  Talk, chat and share your screen on <b>Decibel</b>.
</p>

<p align="center">
  <a href="https://decibelchat.de">Website</a> ·
  <a href="#download">Download</a> ·
  <a href="#run-a-server">Run a server</a> ·
  <a href="https://github.com/safetymax/decibel">Source code</a>
</p>

<p align="center">
  <img alt="The Decibel app: servers on the left, a group conversation in the middle, members on the right" src=".github/assets/screenshot-chat.png" width="900">
</p>

> [!NOTE]
> This repository holds the **desktop app and server releases** and the signed update manifest the app checks for new versions. The source code lives in [safetymax/decibel](https://github.com/safetymax/decibel).

## Download

| Platform | File |
|---|---|
| **Windows** 10 / 11 | `Decibel_<version>_x64-setup.exe` |
| **Linux** (any distro) | `Decibel_<version>_amd64.AppImage`, updates itself |
| **Linux** (Debian / Ubuntu) | `Decibel_<version>_amd64.deb` |

Get them from the [latest release](https://github.com/safetymax/decibel-releases/releases/latest). Open the invite link a friend sent you, make an account on your device, and back it up when the app asks. The app checks this repository for updates and asks before installing. Every update is signed. macOS is not available yet.

## Run a server

A home PC, a Raspberry Pi 4/5, a NAS or a small rented server works. Get the server from the [server release](https://github.com/safetymax/decibel-releases/releases/tag/server-latest) (Windows installer, Linux / Pi `install.sh`) or as a Docker image, and follow the [hosting guide](https://decibelchat.de/host). The server prints a claim link; open it in the app and you are the owner. The admin panel checks whether friends can reach you, then you send invites.

## What you get

| | |
|---|---|
| **Voice and screen share** | Low-latency voice rooms, screen sharing with sound, watch videos together, soundboard. |
| **Proper chat** | Channels, threads, forums, replies, reactions, pins, search, files, polls and events. |
| **Private messages** | Direct and group messages are end-to-end encrypted. |
| **Identity on your device** | Accounts are keys on your device. No email, no phone number, no ID check. Several accounts, one shortcut to switch. |
| **Know where you are** | Before joining you see the server's label: what the host can see, how long messages are kept, whether it logs IP addresses. |
| **Profiles** | Pictures, banners, themes and calm effects, checked against flashing. |
| **Tools for hosts** | Roles, permissions, reports, word filters, raid lock, shared ban lists, bots, webhooks and a Discord importer. |

No usage analytics, no central account database, no paid tier.

## How it works

Each group's server is its own place. Your app talks to it directly, encrypted, and checks that it is really the server from your invite.

```mermaid
flowchart LR
    subgraph you["Your device"]
        A["Decibel app<br/>your keys + accounts"]
    end
    subgraph friends["Your friends"]
        B["Decibel app"]
        C["Decibel app"]
    end
    S[("Your group's server<br/>messages, files, voice")]
    A <-- "encrypted, fingerprint checked" --> S
    B <--> S
    C <--> S
```

The invite link carries the server's **fingerprint**, so the app can tell the real server from an impostor before anything is sent. If a server's key ever changes, the app stops and shows a warning instead of quietly connecting. A matching key says nothing about the host's character: hosts can read channel posts and can technically hear voice, like any chat server.

<p align="center">
  <img alt="" src=".github/assets/mark.svg" width="40"><br>
  <sub>Your server. Your sound.</sub>
</p>
