---
title: Webhooks
nav: Webhooks
order: 6
summary: Post into a channel from scripts and other services, with Discord's format.
---

A webhook is an address that posts messages into one channel. Make one in Decibel: Server settings > Webhooks > New webhook, pick the channel, copy the address. You need the *Manage channels* permission.

## Post a message

The address takes the same JSON as a Discord webhook, so tools that post to Discord can post to Decibel by swapping the address.

```sh
curl -X POST 'https://your-server:7700/api/webhooks/ID/TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{"content": "Build finished", "username": "CI"}'
```

- `content`: the text, up to 4000 characters.
- `username`: the name shown for this message (the webhook's name otherwise).
- `embeds`: Discord embeds are turned into text (title, description and fields).
- `?wait=true` answers with the created message instead of an empty `204`.

## GitHub

Point a repository's webhook (Settings > Webhooks) at the address plus `/github`, content type `application/json`. Pushes, releases, issues and pull requests show up as short messages:

```text
https://your-server:7700/api/webhooks/ID/TOKEN/github
```

## Keep it secret

Anyone with the address can post into the channel. If it leaks, delete the webhook and make a new one. Messages show a webhook mark, so nobody mistakes them for a member writing.
