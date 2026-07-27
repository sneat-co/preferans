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
			"Your max stake",
			"Add player",
			"Score rate",
			"Move timer",
			"On timeout",
		)

		card = clickAndExpectEdit(t, card, "Add player")
		assertActionsContain(t, card,
			"Invite friend",
			"Add Random player",
			"Add Haiku AI",
			"Add Sonnet AI",
			"Add Opus AI",
			"Back to table",
		)
		card = clickAndExpectEdit(t, card, "🎲 Add Random player")
		card = clickAndExpectEdit(t, card, "🎲 Add Random player")
		assertContainsAll(t, card.Snapshot().Text,
			"House-backed",
			"Robots are house-backed—they never use player coins.",
			"🎲 Random",
		)

		// A gameplay callback without the card's turn nonce must be rejected
		// before it reaches the engine and recover by editing the same card.
		gameID := gameIDFromActions(t, card.Snapshot())
		chat.SubmitCallback(
			card.Snapshot().MessageID,
			"pref?g="+url.QueryEscape(gameID)+"&a=x&x=forged",
		)
		card = card.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, card.Snapshot().Text,
			"This game card is out of date. No move was made; the card has been refreshed.",
		)

		card = clickAndExpectEdit(t, card, "Move timer")
		card = clickAndExpectEdit(t, card, "15s")
		card = clickAndExpectEdit(t, card, "Back to table")
		card = clickAndExpectEdit(t, card, "Your max stake")
		card = clickAndExpectEdit(t, card, "🪙 25")
		card = clickAndExpectEdit(t, card, "Back to table")
		card = clickAndExpectEdit(t, card, "✅ Ready")

		// The final explicit Ready both reserves the agreed minimum and starts
		// the table, so no absent host can lock everybody's stake.
		assertContainsAll(t, card.Snapshot().Text, "🃏 Preferans · Deal", "Your hand")

		// Deliberately go AWOL once. The local Sneat delayed-task host compresses
		// a 30-second product timeout to a few seconds while preserving the real
		// nonce, worker, facade, and Telegram edit path. Robot turns can cause
		// legitimate intermediate edits before the human deadline fires.
		card = expectEditContaining(t, card, 20*time.Second, "⏱ Auto-move:")

		card = playFirstLegalActionsUntilFinished(t, card, 2_000)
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

		hostCard = clickAndExpectEdit(t, hostCard, "Add player")
		hostCard = clickAndExpectEdit(t, hostCard, "Invite friend")
		hostChat.ExpectNoMessage(250 * time.Millisecond)

		inlineQuery := inlineQueryFromActions(t, hostCard.Snapshot())
		query := hostChat.SendInlineQuery(inlineQuery).ResultCount(1)
		inlineAnswer := query.Snapshot()
		payload := assertPreferansInlineInvitation(t, inlineAnswer)
		postedInvite := query.Select(0)

		guestChat := world.PrivateChat(cw.User{
			ID: "bob", FirstName: "Bob", Username: "bob_pref_e2e",
		})
		guestChat.SendText("/start " + payload)
		guestCard := guestChat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "Charlie | 🪙 50", "Bob | 🪙 50")

		hostCard = clickAndExpectEdit(t, hostCard, "Add player")
		hostCard = clickAndExpectEdit(t, hostCard, "🎲 Add Random player")
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		closedInvite := postedInvite.WaitForEdit()
		if !strings.Contains(closedInvite.Caption, "Table full") ||
			!strings.Contains(closedInvite.Caption, "joining is closed") ||
			len(closedInvite.Actions) != 0 {
			t.Fatalf("closed posted invitation = %#v", closedInvite)
		}

		guestCard = clickAndExpectEdit(t, guestCard, "Your max stake")
		clickActionContaining(t, guestCard, "🪙 25")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "Bob | 🪙 25")
		assertContainsAll(t, guestCard.Snapshot().Text, "Charlie | 🪙 50")

		guestCard = clickAndExpectEdit(t, guestCard, "Back to table")
		clickActionContaining(t, guestCard, "✅ Ready")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()

		clickActionContaining(t, hostCard, "✅ Ready")
		hostCard = hostCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		guestCard = guestCard.ExpectEdited().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, hostCard.Snapshot().Text, "🃏 Preferans · Deal")
		assertContainsAll(t, guestCard.Snapshot().Text, "🃏 Preferans · Deal")
	})

	t.Run("Russian lobby and setup stay localized", func(t *testing.T) {
		chat := world.PrivateChat(cw.User{
			ID:           "ivan",
			FirstName:    "Иван",
			Username:     "ivan_pref_e2e",
			LanguageCode: "ru",
		})
		chat.SendText("/pref")
		card := chat.ExpectBotMessage().Within(5 * time.Second).IsTextMessage()
		assertContainsAll(t, card.Snapshot().Text,
			"🃏 Преферанс · Стол",
			"Приватный стол на троих",
			"Сочинская система",
			"Место | Игрок | Ставка | Статус",
		)
		assertActionsContain(t, card,
			"Ваша макс. ставка",
			"Добавить игрока",
			"Курс очков",
			"Таймер хода",
			"При пропуске",
		)
		assertRussianPreferansCardHasNoCoreEnglish(t, card.Snapshot())

		card = clickAndExpectEdit(t, card, "Добавить игрока")
		assertActionsContain(t, card,
			"Пригласить друга",
			"Добавить случайного игрока",
			"Добавить ИИ Haiku",
			"Добавить ИИ Sonnet",
			"Добавить ИИ Opus",
			"Назад к столу",
		)
		assertRussianPreferansCardHasNoCoreEnglish(t, card.Snapshot())

		card = clickAndExpectEdit(t, card, "Назад к столу")
		card = clickAndExpectEdit(t, card, "Таймер хода")
		assertActionsContain(t, card, "Выкл.", "15 сек.", "60 сек.", "Назад к столу")
		assertRussianPreferansCardHasNoCoreEnglish(t, card.Snapshot())

		card = clickAndExpectEdit(t, card, "Назад к столу")
		card = clickAndExpectEdit(t, card, "При пропуске")
		assertActionsContain(t, card,
			"Случайный допустимый ход",
			"Самый безопасный ход",
			"Назад к столу",
		)
		assertRussianPreferansCardHasNoCoreEnglish(t, card.Snapshot())

		card = clickAndExpectEdit(t, card, "Назад к столу")
		card = clickAndExpectEdit(t, card, "Добавить игрока")
		card = clickAndExpectEdit(t, card, "Добавить случайного игрока")
		card = clickAndExpectEdit(t, card, "Добавить случайного игрока")
		card = clickAndExpectEdit(t, card, "Готов")
		assertContainsAll(t, card.Snapshot().Text,
			"🃏 Преферанс · Сдача",
			"Ваши карты",
		)
		assertActionsContain(t, card, "Пас")
		assertRussianPreferansCardHasNoCoreEnglish(t, card.Snapshot())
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
		"SNEAT_CHATWRIGHT_PREFERANS_POOL_TARGET=1",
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
		var row, column int
		var found bool
		if hasLegalActionWithPrefix(snapshot, "discard:") {
			row, column, found = findLastAction(snapshot, func(action platform.Action) bool {
				return strings.HasPrefix(legalActionValue(action), "discard:")
			})
		} else if strings.Contains(snapshot.Text, "Auction") {
			row, column, found = findAction(snapshot, func(action platform.Action) bool {
				return strings.HasPrefix(legalActionValue(action), "bid:")
			})
		} else if hasLegalActionValue(snapshot, "whist") {
			row, column, found = findAction(snapshot, func(action platform.Action) bool {
				return legalActionValue(action) == "pass"
			})
		}
		if !found {
			row, column, found = findAction(snapshot, func(action platform.Action) bool {
				return strings.Contains(action.ID, "a=x")
			})
		}
		if !found {
			card = card.ExpectEdited().Within(5 * time.Second).IsTextMessage()
			continue
		}
		card.ExpectAction(row, column).Click()
		card = card.ExpectEdited().Within(5 * time.Second).IsTextMessage()
	}
	t.Fatalf("game did not finish within %d card updates:\n%s", maxActions, card.Snapshot().Text)
	return card
}

func legalActionValue(action platform.Action) string {
	values, err := url.ParseQuery(strings.TrimPrefix(action.ID, "pref?"))
	if err != nil {
		return ""
	}
	return values.Get("x")
}

func hasLegalActionValue(message platform.Message, value string) bool {
	_, _, found := findAction(message, func(action platform.Action) bool {
		return legalActionValue(action) == value
	})
	return found
}

func hasLegalActionWithPrefix(message platform.Message, prefix string) bool {
	_, _, found := findAction(message, func(action platform.Action) bool {
		return strings.HasPrefix(legalActionValue(action), prefix)
	})
	return found
}

func findLastAction(
	message platform.Message,
	match func(platform.Action) bool,
) (row, column int, found bool) {
	for rowIndex := len(message.Actions) - 1; rowIndex >= 0; rowIndex-- {
		actions := message.Actions[rowIndex]
		for columnIndex := len(actions) - 1; columnIndex >= 0; columnIndex-- {
			if match(actions[columnIndex]) {
				return rowIndex, columnIndex, true
			}
		}
	}
	return 0, 0, false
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

func assertRussianPreferansCardHasNoCoreEnglish(t *testing.T, message platform.Message) {
	t.Helper()
	var content strings.Builder
	content.WriteString(message.Text)
	for _, row := range message.Actions {
		for _, action := range row {
			content.WriteByte('\n')
			content.WriteString(action.Label)
		}
	}
	lower := strings.ToLower(content.String())
	for _, phrase := range []string{
		"preferans · lobby",
		"private three-player table",
		"player reserve",
		"table settings",
		"open seat",
		"waiting",
		"your max stake",
		"add player",
		"score rate",
		"move timer",
		"on timeout",
		"cancel table",
		"invite friend",
		"add random player",
		"back to table",
		"random legal move",
		"safest legal move",
	} {
		if strings.Contains(lower, phrase) {
			t.Errorf("Russian Preferans card leaked English UI phrase %q:\n%s", phrase, content.String())
		}
	}
}

func inlineQueryFromActions(t *testing.T, message platform.Message) string {
	t.Helper()
	for _, row := range message.Actions {
		for _, action := range row {
			if action.OpensInlineQuery {
				if action.InlineQuery == "" {
					t.Fatal("Preferans chosen-chat action has no inline query")
				}
				query, err := url.Parse(action.InlineQuery)
				if err != nil {
					t.Fatalf("parse Preferans chosen-chat query: %v", err)
				}
				if query.Path != "pref" || query.Query().Get("i") == "" ||
					len(query.Query()) != 1 || query.Query().Get("t") != "" {
					t.Fatalf("Preferans inline query must contain only opaque invite ID: %q", action.InlineQuery)
				}
				return action.InlineQuery
			}
		}
	}
	t.Fatalf("Preferans chosen-chat inline action is missing: text=%q actions=%#v",
		message.Text, message.Actions)
	return ""
}

func assertPreferansInlineInvitation(
	t *testing.T,
	answer platform.InlineQueryAnswer,
) string {
	t.Helper()
	if !answer.IsPersonal {
		t.Fatal("Preferans invitation inline answer must be personal")
	}
	if len(answer.Results) != 1 {
		t.Fatalf("Preferans inline answer results = %d, want 1", len(answer.Results))
	}
	result := answer.Results[0]
	if result.Type != "photo" {
		t.Fatalf("Preferans invitation result type = %q, want photo", result.Type)
	}
	const imageURL = "https://sneat.app/static/img/preferans/invite-card.jpg"
	if result.PhotoURL != imageURL || result.ThumbnailURL != imageURL {
		t.Fatalf("Preferans invitation image = %q / %q, want %q",
			result.PhotoURL, result.ThumbnailURL, imageURL)
	}
	assertContainsAll(t, result.Caption,
		"Charlie invited you to play Preferans",
		"Private 3-player table · Sochi scoring",
		"At the table: Charlie (host)",
		"2 seats are open",
		"Offers: Charlie 🪙 50",
		"Reserve: lowest player offer when everyone is ready",
		"10 game points = 🪙 1",
		"Timer off",
	)
	if strings.Contains(result.Caption, "https://") ||
		strings.Contains(result.Caption, "t.me/") ||
		strings.Contains(result.Caption, "?start=") {
		t.Fatalf("Preferans invitation caption exposes a raw link:\n%s", result.Caption)
	}
	if len(result.Actions) != 1 || len(result.Actions[0]) != 1 {
		t.Fatalf("Preferans invitation must expose only one Join button: %#v", result.Actions)
	}
	join := result.Actions[0][0]
	if join.Label != "🃏 Join table" || join.URL == "" || join.ID != "" {
		t.Fatalf("Preferans invitation Join action = %#v", join)
	}
	deepLink, err := url.Parse(join.URL)
	if err != nil {
		t.Fatalf("parse Preferans Join deep link: %v", err)
	}
	if !strings.EqualFold(deepLink.Host, "t.me") ||
		strings.Trim(deepLink.Path, "/") != "SneatBot" {
		t.Fatalf("Preferans Join deep link targets %q, want t.me/SneatBot", join.URL)
	}
	payload := deepLink.Query().Get("start")
	if payload == "" {
		t.Fatalf("Preferans Join deep link has no start payload: %q", join.URL)
	}
	inviteID, token, ok := strings.Cut(strings.TrimPrefix(payload, "pref_"), "_")
	if !ok || inviteID == "" || token == "" {
		t.Fatalf("Preferans Join deep link lacks invite credentials: %q", payload)
	}
	return payload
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
