# Dota 2 GSI Bot - Real-time Telegram Notifications & Draft Assistant

**Dota 2 GSI Bot** is a high-performance, open-source tool written in **Go (Golang)** that enhances your Dota 2 experience. By leveraging Valve's **Game State Integration (GSI)**, it tracks your game status in real-time and sends instant notifications directly to **Telegram**.

Never miss a "Match Found" or a hero pick again!

## 🚀 Why Use This Bot?

- **AFK Queueing**: Get notified on your phone when a match is found, so you can safely step away from your PC.
- **Draft Assistance**: Receive real-time updates on hero picks and bans during the drafting phase.
- **Match Results**: Automatically log match outcomes (Radiant/Dire victory) to your private chat or group.
- **Lightweight & Fast**: Built with Go, it uses minimal system resources and has zero impact on game performance.
- **Customizable**: Fully localized messages (English, Russian, or any other language) via `config.json`.

## ✨ Key Features

- **Instant Alerts**: Match Found, Game Loadded, Pre-Game start announcements.
- **Live Draft Tracker**: See every hero pick as it happens.
- **Roster Overview**: Get a full list of Radiant and Dire teams immediately after the draft.
- **Smart Watchdog**: Automatically detects when the Dota 2 client is closed or inactive.
- **Open Source**: Verify the code, build it yourself, and contribute!

## Installation

### 1. Set up the Bot
1. Download the latest release or build from source:
   ```bash
   go build -o dota-gsi-bot.exe main.go
   ```
2. Create a `config.json` file in the same directory (see [Configuration](#configuration)).

### 2. Configure Dota 2
You need to tell Dota 2 to send game data to this bot.
1. Go to your Dota 2 installation directory:
   `\Steam\steamapps\common\dota 2 beta\game\dota\cfg\gamestate_integration\`
2. Create a file named `gamestate_integration_bot.cfg`.
3. Paste the following content into it:
   ```cfg
   "Dota 2 Integration Configuration"
   {
       "uri"           "http://127.0.0.1:4000/"
       "timeout"       "5.0"
       "buffer"        "0.1"
       "throttle"      "0.1"
       "heartbeat"     "5.0"
       "data"
       {
           "provider"      "1"
           "map"           "1"
           "player"        "1"
           "hero"          "1"
           "abilities"     "1"
           "items"         "1"
           "draft"         "1"
       }
   }
   ```
   *Note: Ensure the port in "uri" matches the port in your `config.json`.*

## Configuration

Create a `config.json` file in the root directory:

```json
{
    "telegram_token": "YOUR_TELEGRAM_BOT_TOKEN",
    "chat_id": "YOUR_CHAT_ID",
    "port": "4000"
}
```

- `telegram_token`: The token you get from @BotFather.
- `chat_id`: The ID of the Telegram user or group to send notifications to.
- `port`: The local port to listen on (default is 4000).

## Localization

You can customize all bot messages in `config.json` by adding a `messages` object. This allows you to translate the bot into any language.

Example for Russian:
```json
{
  "messages": {
    "dota_started": "🟢 <b>Dota 2 запущена!</b>",
    "match_found": "🔥 <b>Матч найден!</b> (ID: %s)",
    "draft_started": "⚔️ <b>Драфт начался!</b>",
    "game_started": "🚀 <b>Игра началась!</b>",
    "game_over_radiant": "🏁 <b>Игра окончена.</b>\n🏆 <b>Победа Radiant!</b>",
    "game_over_dire": "🏁 <b>Игра окончена.</b>\n🏆 <b>Победа Dire!</b>"
  }
}
```

If a key is missing from `config.json`, the bot will use the default English text.

## Usage

Run the executable:
```bash
./dota-gsi-bot.exe
```
The bot will start listening for data from Dota 2. When you start a match, you should receive notifications in your Telegram chat.

## License

Apache License 2.0

---
Made by [Andrew Quardex](https://andrew-quardex.com)
