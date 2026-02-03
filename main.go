package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// --- CONFIG ---
type Config struct {
	TelegramToken string   `json:"telegram_token"`
	ChatID        string   `json:"chat_id"`
	Port          string   `json:"port"`
	Messages      Messages `json:"messages"`
}

type Messages struct {
	DotaStarted        string `json:"dota_started"`
	MatchFound         string `json:"match_found"`
	MatchLoading       string `json:"match_loading"`
	DraftStarted       string `json:"draft_started"`
	GameStarted        string `json:"game_started"`
	GameOverRadiant    string `json:"game_over_radiant"`
	GameOverDire       string `json:"game_over_dire"`
	GameOutcomeVictory string `json:"game_outcome_victory"`
	GameOutcomeDefeat  string `json:"game_outcome_defeat"`
	GameOverGeneric    string `json:"game_over_generic"`
	HeroPick           string `json:"hero_pick"`
	DraftEnded         string `json:"draft_ended"`
	NoData             string `json:"no_data"`
	HeaderRadiant      string `json:"header_radiant"`
	HeaderDire         string `json:"header_dire"`

	// Console
	ConsoleAppStart   string `json:"console_app_start"`
	ConsoleWaiting    string `json:"console_waiting"`
	ConsoleNewMatch   string `json:"console_new_match"`
	ConsoleDotaClosed string `json:"console_dota_closed"`
	ConsoleConfigWarn string `json:"console_config_warn"`
}

// --- GLOBAL STATE ---
var (
	config  Config
	stateMu sync.Mutex

	// Statuses
	isDotaRunning    bool
	lastActivityTime time.Time
	lastMatchID      string
	lastGameState    string

	// Match Memory (Draft)
	pickedHeroes    map[string]bool   // To avoid duplicate notifications
	finalDraftTeam2 map[string]string // Radiant
	finalDraftTeam3 map[string]string // Dire
)

// --- GSI STRUCTS ---

type DotaGSI struct {
	Provider Provider `json:"provider"`
	Map      Map      `json:"map"`
	Player   Player   `json:"player"`
	Draft    Draft    `json:"draft"`
}

type Provider struct {
	Timestamp int64 `json:"timestamp"`
}

type Map struct {
	MatchID   string `json:"matchid"`
	GameState string `json:"game_state"`
	Name      string `json:"name"`
	WinTeam   string `json:"win_team"` // radiant / dire
}

type Player struct {
	Name     string `json:"name"`      // Your nickname
	Activity string `json:"activity"`  // playing / menu
	TeamName string `json:"team_name"` // radiant / dire / spectator

	// Info about other players
	Team2 map[string]PlayerInfo `json:"team2"` // Radiant Players
	Team3 map[string]PlayerInfo `json:"team3"` // Dire Players
}

type PlayerInfo struct {
	Name    string `json:"name"`
	SteamID string `json:"steamid"`
}

type Draft struct {
	Team2 map[string]interface{} `json:"team2"`
	Team3 map[string]interface{} `json:"team3"`
}

// --- MAIN ---

func main() {
	loadConfig()

	// Memory initialization
	pickedHeroes = make(map[string]bool)
	finalDraftTeam2 = make(map[string]string)
	finalDraftTeam3 = make(map[string]string)

	// Router
	http.HandleFunc("/", handleGSI)

	fmt.Printf(config.Messages.ConsoleAppStart+"\n", config.Port)
	fmt.Println("Made by Andrew Quardex (https://andrew-quardex.com)")
	fmt.Println(config.Messages.ConsoleWaiting)

	// Watchdog start
	go watchdog()

	if err := http.ListenAndServe(":"+config.Port, nil); err != nil {
		log.Fatal("Server Error: ", err)
	}
}

// --- HTTP HANDLER ---

func handleGSI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	defer r.Body.Close()

	var state DotaGSI
	if err := json.Unmarshal(body, &state); err != nil {
		return
	}

	processState(state)
	w.WriteHeader(http.StatusOK)
}

// --- CORE LOGIC ---

func processState(state DotaGSI) {
	stateMu.Lock()
	defer stateMu.Unlock()

	// 1. Status "Running"
	lastActivityTime = time.Now()
	if !isDotaRunning {
		isDotaRunning = true
		sendTelegram(config.Messages.DotaStarted)
	}

	// 0. FILTER: Spectators
	if state.Player.TeamName == "spectator" {
		return
	}

	// 2. FILTER: Match ID and State
	currentMatchID := state.Map.MatchID
	gameState := state.Map.GameState

	// Flag: are we in loading/finding stage
	isMatchLoading := gameState == "DOTA_GAMERULES_STATE_WAIT_FOR_PLAYERS_TO_LOAD"

	// If ID is empty/zero and we are NOT loading -> it's just Menu, do nothing
	if (currentMatchID == "" || currentMatchID == "0") && !isMatchLoading {
		// Reset status to menu if left the game
		if lastGameState == "DOTA_GAMERULES_STATE_POST_GAME" {
			lastGameState = "MENU"
		}
		return
	}

	// 3. NEW MATCH (ID Change)
	if currentMatchID != lastMatchID {
		// React to ID change only if it's not "0" (0 is exit to menu)
		if currentMatchID != "0" && currentMatchID != "" {
			fmt.Printf(config.Messages.ConsoleNewMatch+"\n", currentMatchID)

			// Clear draft data only for a new real match
			pickedHeroes = make(map[string]bool)
			finalDraftTeam2 = make(map[string]string)
			finalDraftTeam3 = make(map[string]string)
		}
		lastMatchID = currentMatchID
	}

	// 4. STAGE HANDLING
	if gameState != lastGameState {
		switch gameState {
		case "DOTA_GAMERULES_STATE_WAIT_FOR_PLAYERS_TO_LOAD":
			// [FIX] Ignore false positive on game close
			// If we were just in POST_GAME (stats) and ID is "0", it's a client close glitch.
			if lastGameState == "DOTA_GAMERULES_STATE_POST_GAME" && (currentMatchID == "0" || currentMatchID == "") {
				lastGameState = "MENU" // Quietly reset status
				return                 // And exit without sending message
			}

			// Normal logic: Match found
			idText := currentMatchID
			if idText == "0" || idText == "" {
				idText = config.Messages.MatchLoading
			}
			sendTelegram(fmt.Sprintf(config.Messages.MatchFound, idText))

		case "DOTA_GAMERULES_STATE_HERO_SELECTION":
			sendTelegram(config.Messages.DraftStarted)

		case "DOTA_GAMERULES_STATE_STRATEGY_TIME":
			// --- STAGE 1: DRAFT ENDED ---
			sendMatchTableEx(state.Player.Name, state.Player.TeamName)

		case "DOTA_GAMERULES_STATE_PRE_GAME":
			// --- STAGE 2: GAME STARTED ---
			sendTelegram(config.Messages.GameStarted)

		case "DOTA_GAMERULES_STATE_POST_GAME":
			// --- STAGE 3: DETERMINE WINNER ---
			winner := state.Map.WinTeam
			myTeam := state.Player.TeamName

			var header string

			myTeamFormatted := myTeam
			if len(myTeam) > 0 {
				myTeamFormatted = strings.ToUpper(string(myTeam[0])) + myTeam[1:] // "radiant" -> "Radiant"
			}

			// Determine header based on personal win/loss
			if winner == myTeam {
				header = fmt.Sprintf(config.Messages.GameOutcomeVictory, myTeamFormatted)
			} else {
				header = fmt.Sprintf(config.Messages.GameOutcomeDefeat, myTeamFormatted)
			}

			// Fallback if myTeam is unknown (spectator or error)
			if myTeam == "" || myTeam == "spectator" {
				// Use generic old logic or simple format
				if winner == "radiant" {
					header = config.Messages.GameOverRadiant
				} else if winner == "dire" {
					header = config.Messages.GameOverDire
				} else {
					header = config.Messages.GameOverGeneric
				}

			}

			// Send the message
			sendTelegram(fmt.Sprintf("%s\n%s", config.Messages.GameOverGeneric, header))
		}
		lastGameState = gameState
	}

	// 5. Pick collection logic
	if gameState == "DOTA_GAMERULES_STATE_HERO_SELECTION" || gameState == "DOTA_GAMERULES_STATE_STRATEGY_TIME" {
		processTeamDraft(state.Draft.Team2, state.Player.Team2, "Radiant", finalDraftTeam2, state.Player.Name)
		processTeamDraft(state.Draft.Team3, state.Player.Team3, "Dire", finalDraftTeam3, state.Player.Name)
	}
}

func processTeamDraft(draftData map[string]interface{}, playersData map[string]PlayerInfo, teamName string, store map[string]string, localName string) {
	if draftData != nil {
		for key, value := range draftData {
			if strings.HasPrefix(key, "pick") && strings.HasSuffix(key, "_id") {
				heroCode, ok := value.(string)
				if !ok || heroCode == "" {
					continue
				}

				if !pickedHeroes[heroCode] {
					heroName := formatHeroName(heroCode)
					slotID := strings.TrimSuffix(strings.TrimPrefix(key, "pick"), "_id")

					nick := ""
					playerKey := "player" + slotID
					if playersData != nil {
						if pInfo, found := playersData[playerKey]; found {
							nick = pInfo.Name
						}
					}

					entry := heroName
					if nick != "" {
						entry = fmt.Sprintf("%s (<b>%s</b>)", heroName, nick)
					}
					store[slotID] = entry

					sendTelegram(fmt.Sprintf(config.Messages.HeroPick, teamName, entry))
					pickedHeroes[heroCode] = true
				}
			}
		}
	}

	// [FIX] Ensure user is in the list even without a hero pick
	if playersData != nil && localName != "" {
		for key, pInfo := range playersData {
			if pInfo.Name == localName {
				// key e.g. "player0" -> slot "0"
				slotID := strings.TrimPrefix(key, "player")
				if _, exists := store[slotID]; !exists {
					store[slotID] = fmt.Sprintf("<b>%s</b>", localName)
				}
			}
		}
	}
}

// --- TABLE ---

// [FIX] Changed signature to accept player name and team
func sendMatchTableEx(myName, myTeam string) {
	msg := config.Messages.DraftEnded
	msg += "➖➖➖➖➖➖➖➖➖➖\n"

	radiantList := buildTeamList(finalDraftTeam2)
	direList := buildTeamList(finalDraftTeam3)

	noDataStr := config.Messages.NoData

	if radiantList == noDataStr && myTeam == "radiant" && myName != "" {
		radiantList = fmt.Sprintf("• <b>%s</b>\n", myName)
	}

	if direList == noDataStr && myTeam == "dire" && myName != "" {
		direList = fmt.Sprintf("• <b>%s</b>\n", myName)
	}

	msg += config.Messages.HeaderRadiant
	msg += radiantList

	msg += config.Messages.HeaderDire
	msg += direList

	sendTelegram(msg)
}

func buildTeamList(team map[string]string) string {
	if len(team) == 0 {
		return config.Messages.NoData
	}

	var keys []string
	for k := range team {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var result string
	for _, k := range keys {
		result += fmt.Sprintf("• %s\n", team[k])
	}
	return result
}

// --- UTILITIES ---

func formatHeroName(raw string) string {
	name := strings.ReplaceAll(raw, "npc_dota_hero_", "")
	name = strings.ReplaceAll(name, "_", " ")
	return strings.ToUpper(string(name[0])) + name[1:]
}

func loadConfig() {
	config.Port = "4000"
	// Set default English messages
	config.Messages = Messages{
		DotaStarted:        "🟢 <b>Dota 2 started!</b>",
		MatchFound:         "🔥 <b>Match found!</b> (ID: %s)",
		MatchLoading:       "loading...",
		DraftStarted:       "⚔️ <b>Draft started!</b>",
		GameStarted:        "🚀 <b>Game started!</b>",
		GameOverRadiant:    "🏁 <b>Game over.</b>\n🏆 <b>Radiant Victory!</b>",
		GameOverDire:       "🏁 <b>Game over.</b>\n🏆 <b>Dire Victory!</b>",
		GameOutcomeVictory: "🎉 <b>%s Victory!</b>",
		GameOutcomeDefeat:  "💔 <b>%s Defeat...</b>",
		GameOverGeneric:    "🏁 <b>Game over.</b>",
		HeroPick:           "⚡ %s pick: %s",
		DraftEnded:         "🏁 <b>Draft ended. Rosters:</b>\n",
		NoData:             "• (No data)\n",
		HeaderRadiant:      "<b>🌳 RADIANT:</b>\n",
		HeaderDire:         "\n<b>🌋 DIRE:</b>\n",
		ConsoleAppStart:    "🎮 Dota 2 GSI Bot v1.0 running on port %s",
		ConsoleWaiting:     "Waiting for Dota 2 data...",
		ConsoleNewMatch:    "🔥 New Match: %s",
		ConsoleDotaClosed:  "💤 Dota is closed or inactive.",
		ConsoleConfigWarn:  "⚠️ config.json not found. Using port 4000.",
	}

	fileContent, err := os.ReadFile("config.json")
	if err == nil {
		json.Unmarshal(fileContent, &config)
	} else {
		fmt.Println(config.Messages.ConsoleConfigWarn)
	}
}

func sendTelegram(text string) {
	if config.TelegramToken == "" {
		return
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", config.TelegramToken)
	payload := map[string]string{
		"chat_id":    config.ChatID,
		"text":       text,
		"parse_mode": "HTML",
	}

	jsonPayload, _ := json.Marshal(payload)
	go func() {
		http.Post(url, "application/json", bytes.NewBuffer(jsonPayload))
	}()
}

func watchdog() {
	for {
		time.Sleep(15 * time.Second)
		if isDotaRunning && time.Since(lastActivityTime) > 60*time.Second {
			isDotaRunning = false
			fmt.Println(config.Messages.ConsoleDotaClosed)
		}
	}
}
