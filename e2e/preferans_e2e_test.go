package e2e_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"chatwright.dev/runtime/cw"
	"chatwright.dev/runtime/platform"
)

const (
	sneatBotCode       = "preferans_e2e"
	sneatBotToken      = "TEST:TOKEN"
	sneatBotWebhookURL = "/bot/tg/hook?id=" + sneatBotCode
)

func TestPreferansSneatBotJourneys(t *testing.T) {
	binary := buildSneatChatwrightServer(t)
	world := cw.New(t, cw.WithSafetyTimeout(20*time.Second))
	serverURL := startSneatChatwrightServer(t, binary, world.BotAPIURL())
	world.WebhookAt(serverURL + sneatBotWebhookURL)

	t.Run("games menu to timed robot game and final settlement", func(t *testing.T) {
		chat := world.PrivateChat(cw.User{
			ID: "alice", FirstName: "Alice", Username: "alice_pref_e2e",
		})
		chat.SendText("/games")
		menu := chat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		if !strings.Contains(menu.Snapshot().Text, "🎮 Sneat.Games") {
			t.Fatalf("/games did not render the games menu: %q", menu.Snapshot().Text)
		}
		clickActionContaining(t, menu, "🃏 Preferans")

		card := chat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, card.Snapshot().Text,
			"🃏 Preferans · Lobby",
			"Player | Offer | Status",
			"Alice | 🪙 50",
		)
		assertActionsContain(t, card,
			"🔗 Invite friend",
			"🎲 Add Random player",
			"🤖 Add Haiku AI",
			"🤖 Add Sonnet AI",
			"🤖 Add Opus AI",
		)

		card = clickAndExpectEdit(t, card, "🎲 Add Random player")
		card = clickAndExpectEdit(t, card, "🎲 Add Random player")
		assertContainsAll(t, card.Snapshot().Text,
			"House-backed",
			"Robot seats are house-backed and never debit a player wallet.",
			"🎲 Random",
		)

		// A forged move must be rejected by the engine and recover by editing
		// the same persistent card with a useful notice.
		gameID := gameIDFromActions(t, card.Snapshot())
		chat.SubmitCallback(
			card.Snapshot().MessageID,
			"pref?g="+url.QueryEscape(gameID)+"&a=x&x=forged",
		)
		card = card.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, card.Snapshot().Text,
			"That move is not legal now. Your card has been refreshed.",
		)

		card = clickAndExpectEdit(t, card, "⏱ 15s")
		card = clickAndExpectEdit(t, card, "🪙 25")
		card = clickAndExpectEdit(t, card, "✅ Ready")

		// The final explicit Ready both reserves the agreed minimum and starts
		// the table, so no absent host can lock everybody's stake.
		assertContainsAll(t, card.Snapshot().Text, "🃏 Preferans · Deal", "Your hand")

		// Deliberately go AWOL once. The local Sneat delayed-task host compresses
		// a 30-second product timeout to a few seconds while preserving the real
		// nonce, worker, facade, and Telegram edit path. Robot turns can cause
		// legitimate intermediate edits before the human deadline fires.
		card = expectEditContaining(t, card, 20*time.Second, "⏱ Auto-move:")

		card = playFirstLegalActionsUntilFinished(t, card, 5000)
		assertContainsAll(t, card.Snapshot().Text,
			"Game over",
			"🪙 Settlement complete",
			"Confirmed wallet settlement",
			"🪙",
		)
	})

	t.Run("Invitus join and public minimum stake", func(t *testing.T) {
		hostChat := world.PrivateChat(cw.User{
			ID: "charlie", FirstName: "Charlie", Username: "charlie_pref_e2e",
		})
		hostChat.SendText("/pref")
		hostCard := hostChat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()

		clickActionContaining(t, hostCard, "🔗 Invite friend")
		inviteMessage := hostChat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		payload := inviteStartPayload(t, inviteMessage.Snapshot())
		assertInviteCopyAction(t, inviteMessage)

		guestChat := world.PrivateChat(cw.User{
			ID: "bob", FirstName: "Bob", Username: "bob_pref_e2e",
		})
		guestChat.SendText("/start " + payload)
		guestCard := guestChat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "Charlie | 🪙 50", "Bob | 🪙 50")

		hostCard = clickAndExpectEdit(t, hostCard, "🎲 Add Random player")
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()

		clickActionContaining(t, guestCard, "🪙 25")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "Bob | 🪙 25")
		assertContainsAll(t, guestCard.Snapshot().Text, "Charlie | 🪙 50")

		clickActionContaining(t, guestCard, "✅ Ready")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()

		clickActionContaining(t, hostCard, "✅ Ready")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "🃏 Preferans · Deal")
		assertContainsAll(t, guestCard.Snapshot().Text, "🃏 Preferans · Deal")
	})
}

func buildSneatChatwrightServer(t *testing.T) string {
	t.Helper()
	sneatGoDir := repositoryDir(t, "SNEAT_GO_DIR", "sneat-co", "sneat-go")
	workFile := os.Getenv("PREFERANS_E2E_GOWORK")
	if workFile == "" {
		workDir := t.TempDir()
		workFile = filepath.Join(workDir, "go.work")
		paths := []string{
			repositoryDir(t, "", "bots-go-framework", "bots-api-telegram"),
			repositoryDir(t, "", "bots-go-framework", "bots-go-core"),
			repositoryDir(t, "", "bots-go-framework", "bots-fw"),
			repositoryDir(t, "", "bots-go-framework", "bots-fw-telegram"),
			repositoryDir(t, "", "sneat-co", "sneat-bots"),
			preferansRepositoryDir(t),
			sneatGoDir,
		}
		args := append([]string{"work", "init"}, paths...)
		command := exec.Command("go", args...)
		command.Dir = workDir
		command.Env = append(os.Environ(), "GOWORK=off")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("create E2E Go workspace: %v\n%s", err, output)
		}
	}

	binary := filepath.Join(t.TempDir(), "sneat-chatwright-server")
	command := exec.Command("go", "build", "-o", binary, "./cmd/sneat-chatwright-server")
	command.Dir = sneatGoDir
	command.Env = append(os.Environ(), "GOWORK="+workFile)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build Sneat-Go Chatwright server: %v\n%s", err, output)
	}
	return binary
}

func startSneatChatwrightServer(
	t *testing.T,
	binary, telegramBotAPIURL string,
) string {
	t.Helper()
	port := freeTCPPort(t)
	logPath := filepath.Join(t.TempDir(), "sneat-chatwright-server.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary)
	command.Stdout = logFile
	command.Stderr = logFile
	command.Env = append(os.Environ(),
		"PORT="+port,
		"GOOGLE_CLOUD_PROJECT=",
		"SNEAT_TG_DEV_BOTS="+sneatBotCode+":SneatBot",
		"TELEGRAM_BOT_TOKEN_PREFERANS_E2E="+sneatBotToken,
		"TELEGRAM_WEBHOOK_SECRET=",
		"SNEAT_TELEGRAM_BOT_API_BASE_URL="+telegramBotAPIURL,
		"ANTHROPIC_API_KEY=",
	)
	if err = command.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	t.Cleanup(func() {
		if command.Process != nil {
			_ = command.Process.Signal(os.Interrupt)
			select {
			case <-exited:
			case <-time.After(3 * time.Second):
				_ = command.Process.Kill()
				<-exited
			}
		}
		_ = logFile.Close()
		if t.Failed() {
			t.Logf("Sneat-Go Chatwright server log:\n%s", readFile(logPath))
		}
	})

	serverURL := "http://127.0.0.1:" + port
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case runErr := <-exited:
			_ = logFile.Close()
			t.Fatalf("Sneat-Go Chatwright server exited: %v\n%s", runErr, readFile(logPath))
		default:
		}
		response, requestErr := (&http.Client{Timeout: 500 * time.Millisecond}).Get(serverURL + "/healthz")
		if requestErr == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusNoContent {
				return serverURL
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("Sneat-Go Chatwright server did not become ready\n%s", readFile(logPath))
	return ""
}

func playFirstLegalActionsUntilFinished(
	t *testing.T,
	card *cw.BotMessage,
	maxActions int,
) *cw.BotMessage {
	t.Helper()
	for i := 0; i < maxActions; i++ {
		snapshot := card.Snapshot()
		if strings.Contains(snapshot.Text, "Game over") {
			return card
		}
		row, column, found := findAction(snapshot, func(action platform.Action) bool {
			return strings.Contains(action.ID, "a=x")
		})
		if !found {
			t.Fatalf("active game has no legal action after %d moves: %q", i, snapshot.Text)
		}
		card.ExpectAction(row, column).Click()
		card = card.ExpectEdited().Within(5 * time.Second).IsTextMessage()
	}
	t.Fatalf("game did not finish within %d human actions", maxActions)
	return card
}

func clickAndExpectEdit(
	t *testing.T,
	message *cw.BotMessage,
	label string,
) *cw.BotMessage {
	t.Helper()
	clickActionContaining(t, message, label)
	return message.ExpectEdited().Within(5 * time.Second).IsTextMessage()
}

func expectEditContaining(
	t *testing.T,
	message *cw.BotMessage,
	within time.Duration,
	text string,
) *cw.BotMessage {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		message = message.ExpectEdited().Within(within).IsTextMessage()
		if strings.Contains(message.Snapshot().Text, text) {
			return message
		}
	}
	t.Fatalf("message was edited but did not contain %q within %s:\n%s",
		text, within, message.Snapshot().Text)
	return message
}

func clickActionContaining(t *testing.T, message *cw.BotMessage, label string) {
	t.Helper()
	row, column, found := findAction(message.Snapshot(), func(action platform.Action) bool {
		return strings.Contains(action.Label, label)
	})
	if !found {
		t.Fatalf("action containing %q is missing from %#v", label, message.Snapshot().Actions)
	}
	message.ExpectAction(row, column).Click()
}

func assertActionsContain(t *testing.T, message *cw.BotMessage, labels ...string) {
	t.Helper()
	snapshot := message.Snapshot()
	for _, label := range labels {
		if _, _, found := findAction(snapshot, func(action platform.Action) bool {
			return strings.Contains(action.Label, label)
		}); !found {
			t.Errorf("action containing %q is missing from %#v", label, snapshot.Actions)
		}
	}
}

func findAction(
	message platform.Message,
	match func(platform.Action) bool,
) (row, column int, found bool) {
	for row, actions := range message.Actions {
		for column, action := range actions {
			if match(action) {
				return row, column, true
			}
		}
	}
	return 0, 0, false
}

func assertContainsAll(t *testing.T, text string, values ...string) {
	t.Helper()
	for _, value := range values {
		if !strings.Contains(text, value) {
			t.Errorf("message does not contain %q:\n%s", value, text)
		}
	}
}

var inviteLinkPattern = regexp.MustCompile(`https://t\.me/SneatBot\?start=([A-Za-z0-9_-]+)`)

func inviteStartPayload(t *testing.T, message platform.Message) string {
	t.Helper()
	if match := inviteLinkPattern.FindStringSubmatch(message.Text); len(match) == 2 {
		return match[1]
	}
	for _, row := range message.Actions {
		for _, action := range row {
			if action.URL == "" {
				continue
			}
			shareURL, err := url.Parse(action.URL)
			if err != nil {
				continue
			}
			link := shareURL.Query().Get("url")
			if match := inviteLinkPattern.FindStringSubmatch(link); len(match) == 2 {
				return match[1]
			}
		}
	}
	t.Fatalf("Preferans invite start payload is missing: text=%q actions=%#v",
		message.Text, message.Actions)
	return ""
}

func assertInviteCopyAction(t *testing.T, message *cw.BotMessage) {
	t.Helper()
	snapshot := message.Snapshot()
	link := inviteLinkPattern.FindString(snapshot.Text)
	if link == "" {
		t.Fatalf("Preferans invite deep link is missing from %q", snapshot.Text)
	}
	row, column, found := findAction(snapshot, func(action platform.Action) bool {
		return strings.Contains(action.Label, "Copy invite link")
	})
	if !found {
		t.Fatalf("Preferans copy action is missing from %#v", snapshot.Actions)
	}
	message.ExpectAction(row, column).CopyText(link)
}

func gameIDFromActions(t *testing.T, message platform.Message) string {
	t.Helper()
	for _, row := range message.Actions {
		for _, action := range row {
			_, query, found := strings.Cut(action.ID, "?")
			if !found {
				continue
			}
			values, err := url.ParseQuery(query)
			if err == nil && values.Get("g") != "" {
				return values.Get("g")
			}
		}
	}
	t.Fatalf("Preferans game ID is missing from actions: %#v", message.Actions)
	return ""
}

func repositoryDir(
	t *testing.T,
	overrideEnv string,
	segments ...string,
) string {
	t.Helper()
	if overrideEnv != "" {
		if path := os.Getenv(overrideEnv); path != "" {
			requireDirectory(t, path)
			return path
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(append([]string{home, "projects"}, segments...)...)
	requireDirectory(t, path)
	return path
}

func preferansRepositoryDir(t *testing.T) string {
	t.Helper()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Dir(workingDirectory)
	requireDirectory(t, path)
	return path
}

func requireDirectory(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("required E2E source repository %s: %v", path, err)
	}
	if !info.IsDir() {
		t.Fatalf("required E2E source repository %s is not a directory", path)
	}
}

func freeTCPPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func readFile(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return err.Error()
	}
	defer file.Close()
	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err = scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
		lines = append(lines, err.Error())
	}
	return strings.Join(lines, "\n")
}
