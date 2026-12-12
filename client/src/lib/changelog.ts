// What changed in each version, in plain words. Newest first.
// `big` releases show the "What's new" window once after updating. Keep `highlights` short (3-5).
export interface Release {
  version: string
  date: string
  big?: boolean
  title?: string
  /** The moth's pose in the What's new window for a big update (default: waving). */
  moth?: import('./mascot').MothPose
  highlights?: { icon: string; title: string; text: string }[]
  changes: string[]
}

export const CHANGELOG: Release[] = [
  {
    version: '0.14.1',
    date: '2026-12-12',
    changes: [
      'Fix: the profile editor said "No profileEffect" and "advanced profileEffect editor". It says "No effect" and "advanced effect editor" again.',
    ],
  },
  {
    version: '0.14.0',
    date: '2026-12-12',
    big: true,
    title: 'The New Look Update',
    moth: 'hello',
    highlights: [
      { icon: 'palette', title: 'A new look', text: 'A new Decibel logo and app icon, and Rosie the moth has been redrawn. Your theme, accent color and Mascot setting stay as they were.' },
      { icon: 'signal', title: 'Home shows who is here', text: 'If people are in a voice room, Home puts that room first with their pictures and one button to join or return to the call.' },
      { icon: 'mic', title: 'Calmer voice rooms', text: 'Tiles fit the window for 1 to 4 people, three people sit side by side, and the chat button now says Room chat.' },
    ],
    changes: [
      'First start and joining with an invite were redone: the account step explains what a local account is, and restoring from a backup file is right next to it.',
      'Hosts: the admin panel uses the new logo and moth too (needs server 0.14.0).',
    ],
  },
  {
    version: '0.13.11',
    date: '2026-11-28',
    changes: [
      'Fix: after the server restarted, voice could reconnect but stay silent until you restarted Decibel. Screen watching and sharing had the same problem.',
      'Linux: the taskbar shows the Decibel logo for the app window.',
    ],
  },
  {
    version: '0.13.10',
    date: '2026-11-28',
    changes: [
      'Hosts: the server\'s admin panel now opens in its own Decibel window, for any server you own, even a rented one. No SSH tunnel and no browser warning: it goes through the app\'s own trusted connection. Backups you download land in your Downloads folder.',
      'Narrow windows: below about 1000 pixels the member list steps aside (its button brings it back), and the channel name and message box stay on one line.',
      'Server settings: a plain line says what is set in the app and what in the admin panel, owners get an Open the admin panel button, reachability is said in a sentence, and the fingerprint is shown in groups of four everywhere.',
      'Home: one Settings entry instead of seven links. The voice bar keeps its buttons in a fixed order, and Leave is red.',
      'Small things: offline members are easier to read in Dawn, the moth greets you on the first-start screen, empty lists look the same everywhere, and the speaking ring no longer touches names in voice rooms.',
    ],
  },
  {
    version: '0.13.9',
    date: '2026-11-27',
    changes: [
      'Just start typing: in a text channel, typing anywhere goes straight into the message box.',
      'Voice rooms: each person\'s tile takes a soft color from their profile picture, tiles fit their content, and bots show their Bot tag in voice too.',
      'Profile pictures with transparent parts keep their outline, and initials stay readable on every profile color.',
      'Fixes: the member card stays on screen, dialog buttons are always visible, the owner tag looks like a tag, and reachability tips say plainly that voice needs UDP too.',
    ],
  },
  {
    version: '0.13.8',
    date: '2026-11-27',
    changes: [
      'Voice bar: the buttons (push to talk, overlay, voice clips, soundboard, screen share) now have their own row, so they never cover the connection status any more.',
    ],
  },
  {
    version: '0.13.7',
    date: '2026-11-27',
    changes: [
      'Safety testing round: the app now checks other people\'s profiles for the right types and formats itself (a server can\'t pass on a broken or tracking color), server addresses inside the app can\'t point anywhere else, and a late DM edit can\'t overwrite a newer one.',
      'If one account is open in too many places (more than 10), the oldest window says so and stays closed instead of reconnecting forever.',
    ],
  },
  {
    version: '0.13.6',
    date: '2026-11-27',
    changes: [
      'Signed messages: what you write is now signed with your account key, and the app checks everyone else\'s. If a server changes someone\'s message, it shows "Not what Alex wrote"; if a message claims to be from someone who signs but isn\'t signed, it shows "Not signed by Alex". Needs server 0.13.5; older messages and bots stay as they were.',
    ],
  },
  {
    version: '0.13.5',
    date: '2026-11-27',
    changes: [
      'Safer files: programs, scripts, installers and documents with macros now say "program file" and who sent them, and ask once before saving. Names that use right-to-left tricks to hide ".exe" are shown as they really are. On Windows, saved files are marked as downloaded from the internet, so Windows checks them when opened.',
      'The app now has a strict content policy: even if someone ever found a way to slip code into a message or profile, it couldn\'t load anything or reach your accounts. App channels stay sealed even on a server that tries to loosen that.',
      'Look-alikes: a member whose name looks like one of your friends\' ("S4rah") gets "Not your friend Sarah" in their card, and when several people have the same-looking name the card says so.',
      'Linked channels: "Mute this link" next to Unlink stops showing what the other server sends (needs server 0.13.4).',
      'Clearer warnings: the server label now says hosts can also change messages, joining a server whose name sounds official reminds you there are no official servers, and backup export says never to give the file and passphrase to anyone.',
    ],
  },
  {
    version: '0.13.4',
    date: '2026-11-27',
    changes: [
      'Linked channels now carry pictures and files, and replies point at the right message on the other server (needs server 0.13.2+ on both sides).',
      'Keyboard: Escape closes every dialog and card, and the message box shows a ring when it has focus. An automatic keyboard walkthrough now checks focus marks and names.',
    ],
  },
  {
    version: '0.13.3',
    date: '2026-11-27',
    changes: [
      'Home > Safety: one page that says plainly what each of your servers can see (from its own label), what you share, and what to do if someone bothers you.',
      'Names stay readable on every theme: a light name color or role color picked on Dusk turns a little darker on Dawn (and the other way round), keeping its hue.',
      'Screen readers: the microphone level and the channel list read correctly. An automatic accessibility check now runs over the main views in both Dusk and Dawn.',
    ],
  },
  {
    version: '0.13.2',
    date: '2026-11-27',
    changes: [
      'Co-owners: owners can make another member a co-owner from their member card, so a server never depends on one person. The last owner can\'t step down.',
      'Your server talks to you: owners see a calm note in the channel list when the disk is almost full or the daily backup failed, with a button to the admin panel (needs server 0.13.1).',
    ],
  },
  {
    version: '0.13.1',
    date: '2026-11-27',
    changes: [
      'Linked channels: share a text channel with a channel on another server, for sister communities. Channel settings > Linked server: one side makes a link code, the other pastes it. Messages, edits and deletes go both ways and show "via" the other server. The servers talk directly; each keeps its own copy and moderates it (needs server 0.13.1 on both sides).',
    ],
  },
  {
    version: '0.13.0',
    date: '2026-11-27',
    big: true,
    title: 'The Neighbors Update',
    moth: 'hello',
    highlights: [
      { icon: 'search', title: 'Find communities', text: 'Home > Find communities shows public servers from directories you add. Directories are lists people run; Decibel has no official one. Every server signs its own entry.' },
      { icon: 'ban', title: 'Shared ban lists', text: 'Moderators can share a ban with friendly servers, and hosts can follow their lists (admin panel > Ban lists). Nobody is removed automatically: moderators decide.' },
      { icon: 'layers', title: 'List your server', text: 'Hosts can list their server for directories (admin panel > Directories), with a short description, tags and language. Off unless you turn it on.' },
    ],
    changes: [
      'Ban dialog in the member card: a reason field and "Share this ban".',
      'Reports: people named on a followed ban list show up for moderators with "Let them stay", "Time out" and "Ban here too".',
      'For directory keepers: decibel directory build servers.txt makes a directory file you can put on any web host (needs server 0.13.0).',
    ],
  },
  {
    version: '0.12.3',
    date: '2026-11-27',
    changes: [
      'Voice clips (desktop app): press the scissors in the voice bar to keep the last 30 seconds of the voice channel on your computer, then the save button. Only the voices of people who turned on Settings > Voice > "Allow voice clips" are in it (off unless you turn it on). Everyone sees when someone saves a clip.',
    ],
  },
  {
    version: '0.12.2',
    date: '2026-11-27',
    changes: [
      'Linux app: screen share with sound. Tick "Share sound" and pick the app under "Sound from" (a game, a video in your browser). Only that app is sent, never your voice chat.',
      'Linux app: you now hear the sound of others\' screen shares, with the mute button and volume on the stream.',
    ],
  },
  {
    version: '0.12.1',
    date: '2026-11-27',
    changes: [
      'Watch Together: your own volume slider and mute button under the video. It only changes the sound for you and Decibel remembers it.',
      'Music bot: when YouTube refuses a download (HTTP Error 403), the bot now tries again on its own before giving up (needs server 0.12.1).',
    ],
  },
  {
    version: '0.12.0',
    date: '2026-11-26',
    big: true,
    title: 'The Game Night Update',
    moth: 'hello',
    highlights: [
      { icon: 'edit', title: 'Sketch & guess', text: 'A drawing party game for voice rooms: one draws a secret word, the others guess. Press Activities in a voice room and pick Sketch & guess.' },
      { icon: 'layers', title: 'Board', text: 'A shared whiteboard with sticky notes, as a channel or in a voice room. You see the others drawing as they draw.' },
      { icon: 'wave', title: 'Music bot', text: 'Hosts can turn on the music bot (admin panel > Music bot). Then !play and a song name or link in any channel.' },
    ],
    changes: [
      'For app makers: apps can see who has them open, send live signals and keep a log (bridge 3). See decibelchat.de/developers.',
    ],
  },
  {
    version: '0.11.2',
    date: '2026-11-26',
    changes: [
      'Watch Together: when YouTube won\'t play a video here (its owner turned that off, or it was removed), you now see why, with a button to open it on YouTube, instead of a black box.',
      'Voice: when an activity like Watch Together is running in your voice room, the voice bar says so, with a button to open it.',
      'Fixed: YouTube videos in the desktop app showed "Error 153" (YouTube now insists on knowing which page shows the player). The app now hosts the player on a small page on your own computer, so videos play in Watch Together and in chat.',
      'Fixed: apps (like Watch Together) could appear without their look and do nothing in the Linux app.',
    ],
  },
  {
    version: '0.11.1',
    date: '2026-11-26',
    changes: [
      'Music bot: hosts can turn on Decibel\'s own music bot (admin panel > Music bot). Join a voice channel and type !play with a YouTube link or a song name; Spotify song links work too. Its "Now playing" card sits at the top of the voice room with Pause, Skip and Stop.',
      'Bots can put buttons under their messages; pressing one tells the bot (only the bot sees who pressed it).',
    ],
  },
  {
    version: '0.11.0',
    date: '2026-11-26',
    big: true,
    title: 'The Watch Party Update',
    moth: 'hello',
    highlights: [
      { icon: 'play', title: 'Watch Together', text: 'Paste YouTube links and watch them in sync with everyone: one shared queue, and play, pause, skip and jumping around happen for all at once. Comes with every server, no installing.' },
      { icon: 'app', title: 'Activities in voice rooms', text: 'In a voice room, press Activities and start Watch Together: the video shows next to the people in the call. Hosts can also add it as its own channel (New channel > App).' },
      { icon: 'lock', title: 'Asked first', text: 'Nothing loads from YouTube until you press "Watch here" once; videos then play from youtube-nocookie.com. Change it any time in Settings > Privacy > Videos in apps.' },
    ],
    changes: [
      'Apps can now keep shared live state and play videos through Decibel (bridge 2). Developer docs follow soon on decibelchat.de.',
      'New permission "Start activities" (everyone has it by default).',
    ],
  },
  {
    version: '0.10.6',
    date: '2026-11-26',
    changes: [
      'Fixed: moth emotes picked in the emoji picker showed as text (":moth-hi:") in messages. They now show as the moth, in your own moth design.',
    ],
  },
  {
    version: '0.10.5',
    date: '2026-11-26',
    changes: [
      'Clips: when you share your screen, tick "Let watchers save clips" (off unless you do). Watchers can then press the scissors on your stream and "Save clip" to keep the last 30 seconds on their own computer. Nothing is uploaded, and everyone in the call sees when someone saves a clip.',
    ],
  },
  {
    version: '0.10.4',
    date: '2026-11-26',
    changes: [
      'Coming from Discord? Home > Coming from Discord explains what is different in two minutes, and invite pages have a short note too.',
      'Discord habits: ↑ in an empty message box edits your last message, Esc there marks the channel read, Ctrl+Shift+M mutes, Ctrl+/ lists every shortcut. Turn on "Discord shortcuts" to make Ctrl+Shift+D deafen.',
    ],
  },
  {
    version: '0.10.3',
    date: '2026-11-26',
    changes: [
      'Servers can move: when a host moves their server to another computer and announces the new address, Decibel switches over by itself, but only if the new address has the same server key. If the key is different, it does not switch and tells you.',
    ],
  },
  {
    version: '0.10.2',
    date: '2026-11-26',
    changes: [
      'Stage channels: turn on "Stage" in a voice channel\'s settings. Only people on stage are heard; everyone else listens and can raise a hand. Moderators invite people up or move them back, and speakers can step down. Good for game launches, talks and events.',
    ],
  },
  {
    version: '0.10.1',
    date: '2026-11-26',
    changes: [
      'Screen share with sound: tick "Share sound" when you start sharing (off unless you turn it on). In the Windows app, Windows then asks what to share: tick "Share system audio" there. Watchers hear it with a mute button and volume on the stream. Sharing sound from the Linux app comes later; watching with sound works where the app can play it.',
    ],
  },
  {
    version: '0.10.0',
    changes: [],
    date: '2026-11-26',
    big: true,
    title: 'The Community Update',
    moth: 'hello',
    highlights: [
      { icon: 'book', title: 'Wiki channels', text: 'Pages for your server guide, rules or build plans, with headings, lists and a contents list. Everyone who may write in the channel can edit; History keeps older versions. If two people edit at once, nobody loses their text.' },
      { icon: 'list', title: 'Welcome questions', text: 'Hosts can ask new members what they play (Server settings > Welcome); answers can give roles that open the right channels. Always skippable.' },
      { icon: 'clock', title: 'Send later', text: 'The clock next to Send schedules a message for this evening, tomorrow, or any time in the next 30 days.' },
      { icon: 'bookmark', title: 'Saved messages', text: 'Bookmark a message and find it again in Home > Saved, on all your devices.' },
    ],
  },
  {
    version: '0.9.15',
    date: '2026-11-26',
    changes: [
      'Saved messages: the bookmark in the message toolbar keeps a message for later. Home > Saved lists them from all your servers; click one to jump there. Your server keeps the list, so your other devices see it too, and only you see it.',
    ],
  },
  {
    version: '0.9.14',
    date: '2026-11-26',
    changes: [
      'Send later: type a message, then the clock next to Send. Pick in 1 hour, this evening, tomorrow morning, or any time up to 30 days ahead. The server sends it then, as you. Waiting messages show under the message box, where you can cancel them.',
    ],
  },
  {
    version: '0.9.13',
    date: '2026-11-26',
    changes: [
      'Welcome questions for servers: hosts can ask new members a few questions ("Which games do you play?") in Server settings > Welcome. Answers can give roles, and roles open the right channels. Members can skip, and change their answers later in the server menu.',
    ],
  },
  {
    version: '0.9.12',
    date: '2026-11-26',
    changes: [
      'Voice messages: when the message box is empty, the microphone button records one (up to 2 minutes). You see the time and a level meter, and can throw it away or send it. It plays right in the chat with its waveform; click the waveform to jump. Works in channels and, end-to-end encrypted, in DMs and groups.',
    ],
  },
  {
    version: '0.9.11',
    date: '2026-11-26',
    changes: [
      'Moth reactions: eight little moths (hi, yay, listening, gaming, sleepy, hmm, ouch, lost) at the top of the reaction picker. They work on every server and in DMs, and everyone sees them in their own moth design.',
      'Rosie got clearer outlines and deeper wings, so her body, fluff and wings are easier to tell apart at small sizes.',
      'Seasonal touches (off unless you turn them on in Settings > Appearance): the moth wears a scarf in winter, a flower in spring and a leaf in autumn.',
    ],
  },
  {
    version: '0.9.10',
    date: '2026-11-26',
    changes: [
      'A server that can\'t be reached now shows a sleeping moth by a dark lamp, with "Try now" to skip the wait (Decibel keeps trying by itself).',
      'If part of the app hits a bug, you see a moth with a bandage instead of a blank screen: "Try again" brings it back, and you can copy the details for a bug report.',
      'The What\'s new window has the moth too, in a pose that fits the update.',
      'New profile decoration: a little moth (Rosie, Luna or Dusk) sitting on the corner of your picture, with or without a frame. Pick it in Profile Studio > Decoration.',
    ],
  },
  {
    version: '0.9.9',
    date: '2026-11-26',
    changes: [
      'Meet the moth: a small mascot in quiet spots (an empty inbox, the first start). Four designs in Settings > Appearance > Mascot: Rosie, Luna, Dusk and Mark. "Match the theme" shows Rosie on dark themes and Dusk on light ones; or pick None.',
    ],
  },
  {
    version: '0.9.8',
    date: '2026-11-26',
    big: true,
    title: 'The Look Update',
    moth: 'caughtup',
    highlights: [
      { icon: 'wave', title: 'A waveform around talking people', text: 'Short bars around the picture move with the voice, slowly and without blinking. Prefer the old steady ring? Settings > Motion & effects > Who is talking.' },
      { icon: 'palette', title: 'Four new themes', text: 'Night (near black), Studio (calm grey), Forest (deep green) and High contrast, next to Dusk and Dawn in Settings > Appearance.' },
      { icon: 'mic', title: 'A real level meter', text: 'Settings > Voice shows your mic in dB, and you drag the yellow line to where your mic should open.' },
      { icon: 'sparkle', title: 'App icon and warmer words', text: 'Pick Dusk, Coral, Dawn or Mono as the app icon (desktop). Home talks a bit more like a friend.' },
    ],
    changes: [
      'Who is talking: a waveform ring around profile pictures in the voice list, voice room and Home (or the steady ring, your choice; always the ring with Reduce motion).',
      'Themes: Night, Studio, Forest and High contrast (with stronger focus outlines and underlined links).',
      'Settings > Voice: a dB meter with a draggable "opens here" line instead of a separate slider.',
      'App icon variants in Settings > Appearance (desktop app): Dusk, Coral, Dawn, Mono.',
      'Friendlier words on Home ("All caught up. Go make some noise.").',
      'AutoMod (Server settings > Join & safety, needs the server update): block words and phrases (whole words only, so "class" is safe from "ass"), keep new members from posting links for a while, and limit how many people one message can mention. Moderators are not checked. A blocked message shows why it wasn\'t sent.',
    ],
  },
  {
    version: '0.9.7',
    date: '2026-11-26',
    changes: [
      'Report a message to the moderators: the flag next to someone else\'s message. Pick what\'s wrong and add a note if you like. Only the server\'s moderators see it; the writer doesn\'t learn who reported.',
      'Moderators (Manage messages) see waiting reports in Server settings > Reports, with a count in the server menu. The reported text stays readable after the message is removed. One click: nothing wrong, remove the message, or a one-hour time-out.',
    ],
  },
  {
    version: '0.9.6',
    date: '2026-11-26',
    changes: [
      'Moving from Discord now brings the messages too (server admin panel > From Discord, needs the server update): all messages with their original time, replies, pictures and files. They show the writer\'s Discord name with a "from Discord" tag. Members don\'t come along; people join with an invite.',
      'Server settings > From Discord (servers that moved): when someone who wrote on Discord joins, pick them and their old messages become theirs, with their picture and profile (tagged "from Discord"). Decibel suggests the member with the same name; you can undo it.',
    ],
  },
  {
    version: '0.9.5',
    date: '2026-11-26',
    changes: [
      'Home is rebuilt around people: "Hanging out now" shows voice channels with people in them (with a big Join button) and your friends who are online, with the game they are playing if they share it.',
      'One inbox on Home for everything new: mentions, direct messages, groups and unread channels, newest first, with buttons to show only one kind. Home > Mentions still keeps your older mentions.',
      'Home has a short "Do something" list (join a server, add a friend, host your own) and shows servers it can\'t reach. The server list moved out, since the bar on the left already shows your servers.',
      'First steps shrink to one line with the next step once you have done half of them.',
      'Server admin panel (needs the server update): a new "From Discord" page brings over a Discord server you run: channels, categories, roles, channel permissions and custom emoji, using a bot you make in a minute. It shows what comes over first; messages and members stay behind.',
      'Sound styles: Settings > Notifications > Sound style picks how Decibel\'s few sounds feel: Soft (as before), Wood, Glass or Warm (low, for people who find high tones piercing). They all keep the same meaning: rising when someone arrives, falling when someone leaves.',
    ],
  },
  {
    version: '0.9.4',
    date: '2026-11-26',
    changes: [
      'Fixed (Windows): the app could freeze when the game overlay opened, when a screen share stopped, or while showing a notification. That work now happens in the background, so the window keeps responding.',
      'If the app ever stops responding for more than a few seconds, it writes a short note about it on your computer (never sent anywhere). Settings > About shows where, so you can attach it to a bug report.',
    ],
  },
  {
    version: '0.9.3',
    date: '2026-11-25',
    changes: [
      'Soundboard: the voice room shows who played a sound for a few seconds ("Jonas played Drum roll").',
      'Desktop app: a button in the voice bar turns the game overlay on and off, without going to Settings.',
    ],
  },
  {
    version: '0.9.2',
    date: '2026-11-25',
    changes: [
      'Fixed: in 0.9.1 the backgrounds of Settings and other screens turned see-through (white on Windows), which made text unreadable.',
      'Fixed: on Linux the app could stay grey or freeze at start when a notification sound or other audio played. The Linux app now brings its own audio parts, so it doesn\'t depend on what is installed.',
    ],
  },
  {
    version: '0.9.1',
    date: '2026-11-25',
    changes: [
      'Overlay for games (desktop app): Settings > Voice > Overlay for games shows a small list of who is in your voice channel, with the person talking highlighted, in a corner of your screen. It floats above games in windowed or borderless mode, clicks go through it, and it is not injected into games.',
    ],
  },
  {
    version: '0.9.0',
    date: '2026-11-25',
    big: true,
    title: 'The Sound Update',
    moth: 'listening',
    highlights: [
      { icon: 'wave', title: 'Soundboard', text: 'Play short sounds in voice from the button in the voice bar. Server admins turn it on and add sounds in Server settings > Sounds. Decibel trims clips to 5 seconds and evens out their loudness, and everyone hears them from their own app at their own volume (Settings > Voice > Soundboard sounds), or not at all.' },
      { icon: 'bell', title: 'A number on the app icon', text: 'The tray icon (and the taskbar on Windows) shows how many mentions and unread messages you have. Choose what it counts in Settings > Desktop app. Thanks to Aloyminium for the wish!' },
    ],
    changes: [],
  },
  {
    version: '0.8.4',
    date: '2026-11-25',
    changes: [
      'Code blocks are colored by language (write ```js, ```py, ```rust and so on after the three backticks), show the language and have a Copy button.',
      'Voice: when someone\'s connection gets weak, a small signal mark appears next to their name, so you know why they cut out. Only "weak" or "bad" is shared, never the numbers. The "?" next to your ping explains what it means.',
      'Home shows upcoming events from all your servers under "Coming up", with a button to say you\'re going.',
    ],
  },
  {
    version: '0.8.3',
    date: '2026-11-25',
    changes: [
      'Fixed: text channels and direct messages sometimes stopped short of the newest message, when pictures or previews loaded or the reply bar opened.',
    ],
  },
  {
    version: '0.8.2',
    date: '2026-11-25',
    changes: [
      'Input volume: Settings > Voice > Input volume makes your microphone louder (up to 400%) or quieter for everyone in the call. Loud peaks are softened instead of crackling. The mic test shows the new level.',
      'YouTube links show a card with the video\'s picture and title. Click play to watch it right in Decibel, or set Settings > Privacy > YouTube videos to open them in your browser. Nothing loads from YouTube before you click.',
      'Fixed: in the browser client, changing your microphone during a call made you silent.',
    ],
  },
  {
    version: '0.8.1',
    date: '2026-11-25',
    changes: [
      'One account on several devices: restore your backup on another computer and your friends, groups and direct messages come along. Messages reach all your devices, and what you write on one shows on the others.',
      'Settings > Accounts > Devices lists where your account is used; remove a lost or old device there.',
      'Direct messages and group messages go out right away instead of waiting a few seconds.',
      'Safety numbers now come from both accounts only, so a new device doesn\'t change them. They changed once with this update: compare and verify again.',
    ],
  },
  {
    version: '0.8.0',
    date: '2026-11-25',
    big: true,
    title: 'The Host Update',
    highlights: [
      { icon: 'signal', title: 'An admin panel for your server', text: 'Server menu > Admin panel opens your server\'s own page in the browser: how it\'s doing, who is online, load and disk, invites, backups, updates and logs. No password: the app signs you in with a one-time link.' },
      { icon: 'download', title: 'Host a server in a few clicks', text: 'Windows: run Decibel-Server-Setup.exe. Linux, Raspberry Pi or a rented server: one command. Both are on the Decibel releases page and set everything up, including starting with the computer.' },
      { icon: 'shield', title: 'Backups and signed updates', text: 'Servers make a backup every day and update themselves from the admin panel. Updates are signed; a changed download is refused.' },
    ],
    changes: [
      'Fixed: the clickable web invite link (for servers with a real certificate) didn\'t show in the invite window.',
      'If Decibel takes long to start, the start screen now says what it is waiting for.',
    ],
  },
  {
    version: '0.7.5',
    date: '2026-11-25',
    changes: [
      'Screen sharing from the desktop app uses Decibel\'s own picker: screens and windows with previews, plus the quality, in one window.',
      'The Linux app can share now too (your system asks which screen or window).',
      'If a shared window closes, sharing stops and tells you why.',
    ],
  },
  {
    version: '0.7.4',
    date: '2026-11-25',
    changes: [
      'Home > Mentions: every mention of you, reply to you and @everyone from all your servers in one list, unread ones marked. Older ones load on request.',
      'Mentions from while Decibel was closed now show up on Home when you open it again.',
    ],
  },
  {
    version: '0.7.3',
    date: '2026-11-25',
    changes: [
      'Fixed: notifications in the Windows app. Decibel now registers itself with Windows, and clicking a notification opens the message.',
      'Notifications play a soft two-note sound (Settings > Notifications > Sound to turn it off).',
      'Settings > Notifications has a "Send a test notification" button and shows why a notification failed.',
      'Hosts can copy a Discord server\'s channels, roles, permissions and custom emoji with "decibel import-discord".',
    ],
  },
  {
    version: '0.7.2',
    date: '2026-11-25',
    changes: [
      'Forum channels: posts with their own replies, sorted by latest activity, with a search box. Good for ideas, help and guides. Create one in the channel dialog.',
      'Hosts can export all channel history with "decibel export" (readable web page + JSON).',
    ],
  },
  {
    version: '0.7.1',
    date: '2026-11-25',
    changes: [
      'Voice channels have their own chat: press Chat in the call for links and screenshots while you play.',
      'Files and pictures in group messages.',
      'Inviting on servers with a real certificate gives you a normal web link too: it opens a page that explains Decibel, helps install it and opens the invite.',
      'New here? Home shows four first steps (profile picture, voice, a friend, a backup) until they are done or you hide them.',
    ],
  },
  {
    version: '0.7.0',
    date: '2026-11-25',
    big: true,
    title: 'The Conversation Update',
    highlights: [
      { icon: 'thread', title: 'Threads', text: 'Hover a message and choose "Reply in a thread": side conversations stay together and don\'t flood the channel. The message shows how many replies it has.' },
      { icon: 'bell', title: 'Your pop-ups, your rules', text: 'The bell above a channel sets pop-ups to all messages, only mentions or nothing; the server menu does the same for a whole server.' },
      { icon: 'moon', title: 'Away and Do not disturb', text: 'Click the dot next to your name. Do not disturb stops all pop-ups, and others see it.' },
      { icon: 'link', title: 'GitHub in a channel', text: 'Server settings > Webhooks now also gives a GitHub address: pushes, releases, issues and pull requests appear as short messages.' },
    ],
    changes: ['Online dots are bigger and easier to see; away and do not disturb have their own shapes.'],
  },
  {
    version: '0.6.0',
    date: '2026-11-25',
    big: true,
    title: 'The Group Chat Update',
    highlights: [
      { icon: 'users', title: 'Group messages', text: 'Start a group with up to 9 friends (Home > Direct messages > +). Your friends don\'t need to know each other. End-to-end encrypted like direct messages, with reactions, replies and edits.' },
      { icon: 'app', title: 'Bots get a tag', text: 'Accounts run by a program show a "Bot" tag. Try the test bot on the test server: type !help in #bot-test.' },
    ],
    changes: [
      'The group owner can add friends, remove people and rename the group; anyone can leave.',
      'Files in groups come in a later update; send them in a direct message for now.',
    ],
  },
  {
    version: '0.5.2',
    date: '2026-11-25',
    changes: [
      'Tag channels in messages: type # and pick one (or write #general). The tag is a link that opens the channel.',
      'Channels from newer servers no longer vanish: a channel this version can\'t show yet is listed and explains that an update brings it in.',
      'Apps ask Decibel what it can do and adapt, so new app features don\'t break older versions.',
      'App channels can have permissions per role in Server settings > Channels.',
    ],
  },
  {
    version: '0.5.1',
    date: '2026-11-25',
    changes: [
      'App channels: hosts can install small pages that show up as a channel (sealed off from your account and the internet). The first one is Dev News: the latest Decibel version, the changelog, open issues, and forms for bug reports and wishes that go straight to the developers.',
      'Videos in the desktop app can be skipped forward and back.',
    ],
  },
  {
    version: '0.5.0',
    date: '2026-11-25',
    big: true,
    title: 'The Show & Tell Update',
    highlights: [
      { icon: 'send', title: 'Direct messages grow up', text: 'DMs now look and work like channels: profile pictures, formatting, emoji and reactions. Your name and picture travel to friends inside the encrypted conversation.' },
      { icon: 'image', title: 'Server icons', text: 'Hosts can give their server a picture (Server settings > Overview). It shows in everyone\'s server list.' },
      { icon: 'speaker', title: 'Videos and sounds play in the chat', text: 'Video and audio files get a player right in the message. Nothing plays until you click.' },
      { icon: 'users', title: '@everyone and @here', text: 'Notify a whole channel, or everyone online. Needs the new "Mention @everyone" permission; you can mute them in Settings > Notifications.' },
      { icon: 'help', title: 'What is this?', text: 'Small "?" buttons next to security features explain in plain words how they work and why they are safe.' },
    ],
    changes: [
      'Opening a chat always lands at the newest message and stays there while pictures load.',
      'Home has a "Check for updates" button; the app also checks every 30 minutes and when you come back to it.',
      'Nameplate pictures open the fit window too. Avatar overlay pictures are gone (they looked odd as squares).',
      'Fixed: server settings no longer re-check reachability and reload invites over and over when opened.',
    ],
  },
  {
    version: '0.4.1',
    date: '2026-11-25',
    changes: [
      'Fit your picture: choosing an avatar or banner opens a window to zoom and move it into the frame.',
      'Nameplates: a gradient or picture behind your name in member lists.',
      'Avatar decorations: a frame (ring, double, glow, dashed, dots) in one or two slowly turning colors, and an optional transparent picture on top.',
      'Animated avatars and banners (GIF) are checked against flashing; with reduce motion on they stand still.',
      'Member cards: your theme and effect now cover the whole card.',
      'Fixed: you can change your own roles from your member card.',
    ],
  },
  {
    version: '0.4.0',
    date: '2026-11-25',
    big: true,
    title: 'The Self Expression Update',
    highlights: [
      { icon: 'user', title: 'One profile, everywhere', text: 'Settings > Profile is your profile studio. Edit once and every server shows it; pick a single server to change something just there.' },
      { icon: 'palette', title: 'Name styles and themes', text: 'Choose a font for your name (rounded, handwritten, pixel, poster and more), color it with a gradient and a soft glow, and give your profile card its own colors.' },
      { icon: 'gamepad', title: 'Widgets', text: 'Show the games you play (with cover pictures), your links and extra text sections on your profile card.' },
      { icon: 'clock', title: 'Pronouns and local time', text: 'Add your pronouns, and if you like, let others see what time it is for you.' },
    ],
    changes: [
      'Live previews of your card, a chat message, the member list and voice while you edit.',
      'Don\'t like other people\'s name styles? Settings > Motion & effects turns them off for you.',
      'Avatars on profile cards use the Decibel avatar shape.',
    ],
  },
  {
    version: '0.3.6',
    date: '2026-11-25',
    changes: [
      'Screen sharing looks much sharper: streams start at a good bitrate right away, keyframes are requested less often, and 60 fps keeps a balance between smoothness and detail.',
      'See your own stream: when you share, a preview tile in the voice room shows what others see (hide it to save power).',
      'The share line below the voice bar says when your upload or your computer limits the quality.',
      'Linux app: sharper picture when watching.',
    ],
  },
  {
    version: '0.3.5',
    date: '2026-11-25',
    changes: [
      'Linux app: watch other people\'s screen shares (sharing from Linux comes next).',
      'Emoji picker: the category buttons jump backwards too, and when you react to a message the picker opens next to it (below when there is room) instead of scrolling the message away.',
    ],
  },
  {
    version: '0.3.4',
    date: '2026-11-25',
    big: true,
    title: 'Voice rooms and webhooks',
    highlights: [
      { icon: 'speaker', title: 'Voice channels open in the middle', text: 'Click a voice channel to join it and see everyone in the call as tiles. Streams play right there, several at once; focus one to make it big, or go back to the chat and keep watching.' },
      { icon: 'link', title: 'Webhooks', text: 'Server settings > Webhooks makes a secret address that lets tools post into a channel. It speaks the same format as Discord webhooks, so GitHub, Grafana or game-server plugins only need the new address.' },
    ],
    changes: [
      'The emoji picker opens instantly and scrolls smoothly.',
      'Fixed: Server settings pages sometimes stayed empty ("too many requests"). Decibel now waits a moment and tries again.',
      'Watching streams in the Linux app is next; sharing and watching work in the Windows app and the browser.',
    ],
  },
  {
    version: '0.3.3',
    date: '2026-11-25',
    big: true,
    title: 'Screen sharing',
    highlights: [
      { icon: 'screen', title: 'Share your screen', text: 'In a voice channel, the screen button next to Leave shares a screen or window in 720p, 1080p or 1080p at 60 fps. Others click Live next to your name to watch; nobody downloads it otherwise. Windows app and browser for now; the Linux app follows.' },
      { icon: 'smile', title: 'Every emoji', text: 'The emoji picker has the full set, sorted into categories you can jump to, with search, your recent ones and this server\'s own emoji.' },
      { icon: 'move', title: 'Drag channels', text: 'Managers drag channel rows directly in the sidebar (the row lifts and follows the mouse), and in Server settings > Channels.' },
      { icon: 'user', title: 'One you, everywhere', text: 'Separate per-server identities are gone: servers you joined that way switch to your main identity automatically, keeping your messages and roles. Name and picture still differ per server. Use another account to keep something separate.' },
    ],
    changes: [
      'Friend requests now reach you on every server you share with someone.',
      'Hosts: new "Share screen" permission and [voice] screen_share, max_share_kbps, max_streams settings.',
    ],
  },
  {
    version: '0.3.2',
    date: '2026-11-25',
    big: true,
    title: 'New settings',
    highlights: [
      { icon: 'settings', title: 'Settings, explained', text: 'Every setting now says in plain words what it does. Search them with the box at the top, or press Ctrl+, from anywhere.' },
      { icon: 'sparkle', title: 'Right in Home', text: 'Voice, notifications, privacy and appearance open inside Home under "Your setup", next to your friends, instead of a separate screen.' },
      { icon: 'move', title: 'Your choice when closing', text: 'Settings > Desktop app: closing the window either keeps Decibel in the tray or quits it. Decibel can also start quietly with your computer.' },
      { icon: 'palette', title: 'Text size and more', text: 'Bigger or smaller text, 12 or 24 hour clock, compact messages, and headings in the serif or the plain font. Names now always use the plain font.' },
    ],
    changes: [
      'New sections: Privacy & safety (friend requests, typing, link previews), Notifications (mentions, DMs, event reminders each on or off), Game activity (share what you play, on all or only some servers), Keyboard shortcuts, Advanced (copy diagnostics for bug reports, clear drafts).',
      'Friends > "Where friends can reach you" says why a server isn\'t set up yet, with a Try again button.',
    ],
  },
  {
    version: '0.3.1',
    date: '2026-11-25',
    changes: [
      'Move channels and categories with the grip handle that appears when you hover them (managers only): drag up or down, onto a category to put a channel in it. Voice and text channels can be mixed in any order.',
      'Fixed: dragging did nothing in the Windows app.',
      'Members who share it show what they are playing ("Playing Valheim"); the setting to share your own comes with the new settings.',
      'Notification, text size and clock options are prepared for the new settings pages.',
    ],
  },
  {
    version: '0.3.0',
    date: '2026-11-25',
    big: true,
    title: 'Polls and events',
    highlights: [
      { icon: 'list', title: 'Polls', text: 'Ask the channel: the list button next to the message box creates a poll with up to 10 answers, one or many choices, open for an hour up to a week.' },
      { icon: 'calendar', title: 'Events', text: 'Plan game nights under Events at the top of the channel list. Say you are going, and Decibel reminds you 10 minutes before it starts.' },
    ],
    changes: [
      'Hosts: a new "Plan events" permission (everyone has it by default).',
    ],
  },
  {
    version: '0.2.9',
    date: '2026-11-24',
    big: true,
    title: 'Faster around Decibel',
    highlights: [
      { icon: 'search', title: 'Ctrl+K quick switcher', text: 'Jump to any channel, friend or server by typing a few letters. Alt+Up/Down moves between channels, Alt+Shift jumps to unread ones.' },
      { icon: 'list', title: 'New messages line', text: 'Opening a channel with unread messages starts at a "New messages" line instead of the bottom.' },
      { icon: 'edit', title: 'Drafts', text: 'Half-written messages stay in their channel when you switch away.' },
      { icon: 'lock', title: 'Better private messages', text: 'Edit, delete and reply to DMs, compare safety numbers with friends, and share your friend link as a QR code.' },
    ],
    changes: [
      'Friends page: "Where friends can reach you" explains for every server whether friends can find you there, and why not.',
    ],
  },
  {
    version: '0.2.8',
    date: '2026-11-24',
    big: true,
    title: 'Files in private messages',
    highlights: [
      { icon: 'paperclip', title: 'Send files to friends', text: 'Attach files and pictures in direct messages: click the paperclip, drop them in, or paste. They are encrypted on your device before they leave it.' },
      { icon: 'lock', title: 'Still only for the two of you', text: 'The server that carries a file sees a sealed box, never the picture or its name, and deletes it once your friend has it.' },
      { icon: 'speaker', title: 'Voice fixes', text: 'No more one-way or missing audio after people join, leave or reconnect, and unplugging a headset mid-call just switches devices.' },
      { icon: 'edit', title: 'No more lost edits', text: 'Server settings and your profile warn you about unsaved changes before you leave.' },
    ],
    changes: [
      'Fixed: in voice, sometimes one or both of you heard nothing, or someone sounded choppy, after people joined, left or reconnected.',
      'Unplugging your headset in a call no longer breaks the app: Decibel switches to your next speaker or microphone and tells you.',
      'Quitting Decibel leaves voice right away (others no longer see you for a few seconds after you quit).',
      'The dark theme is a little lighter.',
      'Pictures show inline in DMs (click for a bigger view); other files have a Save button. Files you receive are kept on your device.',
      'Hosts: "Largest attachment (MB)" in Server settings > Limits & storage, counted against each member\'s mailbox storage.',
      'Your profile editor shows an "Unsaved changes" bar and asks before you leave.',
    ],
  },
  {
    version: '0.2.7',
    date: '2026-11-24',
    changes: [
      'Fixed: uploads from the app failed with "multipart field \'file\' required" in 0.2.6.',
      'Server settings show an "Unsaved changes" bar (Save all / Discard) and ask before you leave with unsaved changes. Switching tabs no longer throws edits away.',
      'Server settings list channels the way the sidebar shows them: channels without a category on top, then each category with its channels.',
      'Home shows the app version.',
      'Hosts: `decibel invite` prints a new invite link from the command line.',
    ],
  },
  {
    version: '0.2.6',
    date: '2026-11-24',
    changes: [
      'Fixed: images, GIFs, avatars and banners uploaded from the app arrived as empty 0 KB files. Re-upload anything that shows as 0 KB.',
      'Fixed: downloading a file crashed the app (white screen). Files now save to your Downloads folder; clicking an image opens it in a viewer.',
      'Fixed: someone could show as offline while online (after a reconnect).',
      'Admins can give out roles at their own level (e.g. make someone an Admin). Taking them away still needs a higher role or the owner.',
      'Friend requests: inbox routes on servers you left or on local test servers no longer block real servers.',
      'Right-click no longer opens the browser menu; on people it opens their card.',
    ],
  },
  {
    version: '0.2.5',
    date: '2026-11-24',
    big: true,
    title: 'Voice, friends and a lot more',
    highlights: [
      { icon: 'speaker', title: 'Voice channels', text: 'Click a voice channel to join. Push to talk or voice activity, per-person volume, music mode, and strong noise suppression.' },
      { icon: 'lock', title: 'Friends and private messages', text: 'Add friends from a server or with a friend link. Direct messages are end-to-end encrypted and work even when you share no server.' },
      { icon: 'sparkle', title: 'A new Home', text: 'See who is in voice, what mentions you, and what you missed, across all your servers.' },
      { icon: 'search', title: 'Search, pins and link previews', text: 'Ctrl+F searches messages. Pin important ones. Links get previews fetched by the server, so sites never see your address.' },
      { icon: 'settings', title: 'Tray and title bar', text: 'Decibel stays in the tray when you close the window (Quit from the tray menu), with a title bar in its own colors.' },
    ],
    changes: [
      'This "What\'s new" window, and the full list of changes in Settings > What\'s new.',
      'Manage channels right in the sidebar: + on a category creates a channel in it, the gear edits one, drag channels to reorder or move them between categories.',
    ],
  },
  {
    version: '0.2.4', date: '2026-11-24',
    changes: ['Fixed: no sound in voice on Linux with PipeWire. Decibel checks that your speaker really plays and falls back to the sound server.', 'Linux only lists audio devices that work.'],
  },
  {
    version: '0.2.3', date: '2026-11-24',
    changes: ['System tray: shows whether you are in voice, talking or muted. Mute, deafen, leave voice and Quit from its menu.', 'Closing the window keeps Decibel in the tray (Settings > About to change).', 'New title bar in Decibel\'s colors with a voice status pill.'],
  },
  {
    version: '0.2.2', date: '2026-11-24',
    changes: ['Voice activity no longer cuts off the start of words (it looks 60 ms ahead).', 'Much stronger noise suppression (RNNoise); keyboards and fans no longer open your mic.', 'Friend links, quiet notifications for mentions and direct messages, link previews, typing indicators.', 'Server settings for voice, DM mailboxes, link previews and edit history.'],
  },
  {
    version: '0.2.0', date: '2026-11-24',
    changes: ['Voice channels with push to talk, voice activity, per-person volume and music mode.', 'Friends and end-to-end encrypted direct messages.', 'New Home overview, message search, pins, unread markers that survive restarts.'],
  },
  {
    version: '0.1.2', date: '2026-11-23',
    changes: ['The desktop app updates itself: a bar offers to restart when a new version is ready.'],
  },
  {
    version: '0.1.0', date: '2026-11-22',
    changes: ['First version: servers you join by invite, accounts that live on your device, text channels, profiles with effects, roles and moderation, themes.'],
  },
]

/** Compare dotted versions: negative if a < b. */
export function cmpVersion(a: string, b: string) {
  const pa = a.split('.').map(Number), pb = b.split('.').map(Number)
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const d = (pa[i] ?? 0) - (pb[i] ?? 0)
    if (d) return d
  }
  return 0
}

/** The big release to announce, if the user hasn't seen it yet. A first install sees nothing
 *  (everything is new then); `lastSeen` undefined means first run. */
export function toAnnounce(lastSeen: string | undefined, current: string = CHANGELOG[0].version): Release | null {
  if (!lastSeen) return null
  return CHANGELOG.find((r) => r.big && cmpVersion(r.version, lastSeen) > 0 && cmpVersion(r.version, current) <= 0) ?? null
}
