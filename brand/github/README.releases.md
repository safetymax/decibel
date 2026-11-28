<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.png">
    <source media="(prefers-color-scheme: light)" srcset=".github/assets/banner-light.png">
    <img alt="decibel: Group chat, without the middleman." src=".github/assets/banner-dark.png" width="820">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/safetymax/decibel-releases/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/safetymax/decibel-releases?label=release&color=ff8f7e&labelColor=15131c"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platforms-Linux%20%7C%20Windows-9db7d5?labelColor=15131c">
  <img alt="Status" src="https://img.shields.io/badge/status-early%20access-f3d67a?labelColor=15131c">
</p>

<p align="center">
  <b>Decibel</b> is a chat app for friends and communities where your group runs its own server.<br>
  No company in the middle, no ads, no ID checks, no paywall.
</p>

<p align="center">
  <a href="#download">Download</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#under-the-hood">Under the hood</a> ·
  <a href="#status">Status</a>
</p>

<p align="center">
  <img alt="The Decibel app: channels on the left, a group conversation in the middle, members on the right" src=".github/assets/screenshot-chat.png" width="900">
</p>

> [!NOTE]
> This repository holds the **desktop app releases** and the signed update manifest the app checks for new versions. Decibel is in early access: text chat works today, voice is being built.

## Why Decibel

The big chat apps put everyone in one building. They keep every message, pay for themselves with ads and tracking, can ask for your ID, and lock the fun parts behind a subscription.

Decibel gives every group **its own little place**: a server one of you runs, on a home PC, a spare machine or a cheap rented server. Your identity lives on your device, not in a company's account database.

## Features

| | |
|---|---|
| **Your own server** | One program for the host. Invite friends with a link; nobody else sits in between. |
| **Identity you own** | Accounts are keys on your device. No email, no phone number. Several accounts, switch with one shortcut. |
| **Know where you are** | Before joining you see the server's label: who can read what, how long messages are kept, whether it logs IP addresses. |
| **Proper chat** | Channels, replies, reactions, custom emoji, files, mentions, roles and permissions. |
| **Profiles with personality** | Pictures, banners and calm animated effects, checked against flashing so they stay comfortable to look at. |
| **Tools for hosts** | Invites, join password, anti-spam, raid lock, slowmode, kick/ban/timeout, audit log, all in an admin panel. |
| **Updates that ask first** | The desktop app updates itself, but only after you click. Every update is signed. |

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

Joining a server takes an invite link. The link carries the server's **fingerprint**, so the app can tell the real server from an impostor before anything is sent.

```mermaid
sequenceDiagram
    participant You as Your app
    participant Srv as Server
    You->>Srv: open the invite link
    Srv-->>You: server label + proof of its key
    Note over You: fingerprint matches the invite?
    You->>Srv: join, signed with your key
    Srv-->>You: welcome: channels, members, history
```

If a server's key ever changes, the app stops and shows a warning instead of quietly connecting.

## Under the hood

| Part | Built with | What it does |
|---|---|---|
| **Server** | Go, SQLite, one binary | Chat, files, permissions, moderation, the voice relay (coming), router port opening (UPnP / NAT-PMP) |
| **Desktop app** | Tauri 2 + Rust, Svelte 5 | The interface, an encrypted account vault in your OS keychain, and all server connections (TLS pinned to the invite's fingerprint) |
| **Voice** (in progress) | Google's WebRTC engine in the app, Pion relay in the server | Echo cancellation, noise suppression, up to 510 kbps stereo |
| **Updates** | Tauri updater, signed releases | `latest.json` in this repository; the app checks it and asks before installing |

<details>
<summary><b>Security in a few lines</b></summary>

- Accounts are Ed25519 key pairs created on your device. Servers only ever see your public key.
- Every connection is encrypted (TLS 1.3). Servers without a bought certificate make their own from their identity key, and the app trusts it by the fingerprint in your invite.
- The host of a server can read its channels, like any chat server. The server label says so before you join.
- Desktop updates are signed; the app refuses anything that isn't.

</details>

## Download

| Platform | File |
|---|---|
| **Windows** 10 / 11 | `Decibel_<version>_x64-setup.exe` |
| **Linux** (any distro) | `Decibel_<version>_amd64.AppImage`, updates itself |
| **Linux** (Debian / Ubuntu) | `Decibel_<version>_amd64.deb` |

Get them from the [latest release](https://github.com/safetymax/decibel-releases/releases/latest). The app checks for updates on its own and asks before installing.

## Status

```mermaid
timeline
    title Roadmap
    M1 : Text chat, identities, profiles, moderation
    M1.5 : New look, Home, desktop app, auto-update, home hosting
    M2 : Voice channels, then screen share
    M3 : Friends and direct messages
    M4 : Bots, app channels, activity
```

M1 and M1.5 are done. **Voice (M2) is being built now.**

<p align="center">
  <img alt="" src=".github/assets/mark.svg" width="40"><br>
  <sub>Made for friends who want their own place to talk.</sub>
</p>
