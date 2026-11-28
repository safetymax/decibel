---
title: Build for Decibel
nav: Overview
order: 1
summary: Apps, bots and webhooks, and what each of them may do.
---

There are three ways to add something to a Decibel server. All of them run on the server of whoever installs them. There is no Decibel store, no central account and no review queue: a host decides what runs on their server.

| | What it is | Runs where | Good for |
|---|---|---|---|
| **App** | A web page shown inside Decibel, as a channel or as an activity in a voice room | In every viewer's Decibel, sealed off | Shared views and small tools: watching videos together, a board, a game, a dashboard |
| **Bot** | A program that is a member of the server | Anywhere: on the server computer, a Raspberry Pi, your laptop | Answering commands, playing music, moderation helpers, bridges to other services |
| **Webhook** | An address other services post messages to | The other service | Release notes, build results, GitHub activity in a channel |

## How much each one is trusted

- **Apps are sealed.** The page runs in a frame without network access, without storage and without access to the viewer's account or keys. Everything goes through a small set of calls that Decibel answers for the person viewing it. An app can't post as someone without them using it, and it can't phone home.
- **Bots are members.** A bot logs in with its own key, joins with an invite like a person, and has exactly the permissions of its roles. Its profile says it is a bot, so everyone sees a *Bot* tag next to its name.
- **Webhooks only post.** A webhook can write messages into one channel and nothing else. Anyone who has its address can post, so treat the address like a password.

## Start here

- [Build an app](/developers/apps/): a folder with a page and a `manifest.json`, installed by copying it onto the server.
- [Build a bot](/developers/bots/): a complete bot in one file, explained step by step.
- [Webhooks](/developers/webhooks/): post from scripts, GitHub, or anything that can post to Discord webhooks.
- [Official apps and bots](/developers/official/): Watch Together and the music bot, which every server has. They use the same interfaces described here.

## Versions

Apps talk to Decibel through the **bridge** (version 3), bots through the **protocol** (version 1). New calls are added without breaking old ones. An app can ask which calls the viewer's Decibel knows and show a note instead of breaking on an older version. When something has to change in a way that breaks things, these pages will say so first.
