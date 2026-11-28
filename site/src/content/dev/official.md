---
title: Official apps and bots
nav: Official
order: 7
summary: Watch Together and the music bot come with every server. They use the same interfaces as yours.
---

## Watch Together

An app for watching YouTube in sync. Paste a link and everyone sees the same moment of the same video, with one shared queue. Play, pause, skip and jumping around happen for everyone.

- **As a channel:** New channel > App > Watch Together.
- **In a voice room:** join a voice channel, press **Activities**, pick Watch Together. The video sits next to the people in the call.

It is a normal app (shared state plus Decibel's video player), built into the server so nobody has to install it. Nothing loads from YouTube until each viewer agrees once; videos then play from youtube-nocookie.com. Anyone with the *Start activities* permission can start it in a voice room (everyone has it by default).

## Board

A shared whiteboard: draw with a few calm colors, stick notes on it, and see everyone else's pen and pointer move live. Undo takes back your own last change; moderators (or whoever started the activity) can clear it. As a channel the board stays; as an activity it is gone when the activity ends.

## Sketch & guess

A drawing party game for voice rooms: one person draws a secret word, everyone else types guesses. Three rounds, everyone draws in turn; quick guessers and the drawer score. Start it from **Activities** in a voice room (or as a channel), then press *Start the game*.

The secret word never leaves the drawer's computer while people guess: the others only get a fingerprint of it, and each guess is checked against that on the guesser's own computer.

## Music bot

A bot that plays music in voice channels.

**For hosts:** open the admin panel (server menu > **Admin panel** in the app, or `decibel admin-link` on the server computer) > **Music bot** > Turn on. The bot joins your server as a member called "Music"; you can rename it there. It uses [yt-dlp](https://github.com/yt-dlp/yt-dlp), which the server downloads from GitHub for your system, checks against the published checksums, and refreshes weekly. If you'd rather use your own copy, set `ytdlp_path` under `[musicbot]` in `decibel.toml`.

**For everyone:** join a voice channel, then type in any channel the bot can read:

| Command | Does |
|---|---|
| `!play <link or song name>` | Plays it, or adds it to the queue. YouTube links and playlists (up to 25 songs), song names, and Spotify song links. |
| `!pause`, `!resume`, `!skip` | What they say |
| `!stop` | Stops and empties the queue |
| `!queue`, `!nowplaying` | What's playing and what's next |
| `!remove 2` | Takes song 2 out of the queue |
| `!leave` | The bot leaves the voice channel |

The "Now playing" card sits at the top of the voice room with Pause, Skip and Stop. Only people in that room can use the buttons. The bot leaves by itself after three minutes alone or with nothing to play.

**Spotify:** Spotify's audio can only be played by Spotify. For a Spotify song link, the bot reads the song's name and artist from Spotify's public page and plays the matching song from YouTube. Albums and playlists from Spotify aren't supported.

**Good to know:** the server fetches the music, so YouTube sees the server's internet address, not the members'. The host decides what is played on their server; playing music for others can be limited by YouTube's terms and by copyright where you live.

## Helper bot

A bot for everyday server chores. Hosts turn it on in the admin panel > **Bots**.

| Command | Does |
|---|---|
| `!remind 10m stretch`, `!remind 2h call mom`, `!remind tomorrow 9:00 standup`, `!remind at 18:30 dinner` | Reminds you in the same channel, with a mention. Up to 20 waiting per person, 60 days ahead. |
| `!reminders`, `!forget 3` | Lists yours; drops number 3. |
| `!roles Minecraft, Valheim` | (Manage roles) Posts a message with a button per role. Pressing one gives you that role, pressing again gives it back. |
| `!welcome #general Welcome {name}!` / `!welcome off` | (Manage server) Greets everyone who joins; `{name}` mentions them. |

For role buttons the helper needs a role with *Manage roles* placed above the roles it hands out. Times are the server computer's local time.

