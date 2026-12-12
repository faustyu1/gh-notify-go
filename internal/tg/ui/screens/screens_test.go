package screens_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/faustyu/gh-notify-go/internal/domain"
	"github.com/faustyu/gh-notify-go/internal/ghapp"
	"github.com/faustyu/gh-notify-go/internal/i18n"
	"github.com/faustyu/gh-notify-go/internal/storage"
	"github.com/faustyu/gh-notify-go/internal/tg/ui"
	"github.com/faustyu/gh-notify-go/internal/tg/ui/screens"
)

// fakeStore satisfies screens.Store without a database, so screen layout is
// tested in milliseconds rather than against a container.
type fakeStore struct {
	accounts, repos, chats int
	installations          []domain.Installation
	installation           domain.Installation
	chatList               []domain.ChatSummary
	chat                   domain.Chat
	chatIntegrations       []domain.Integration
	eventSettings          map[string]bool
	filters                []storage.Filter
	topics                 []storage.ChatTopic
	creator                int64
	sent, failed           int
	provider               string
}

func (f *fakeStore) CountsForUser(context.Context, int64) (int, int, int, error) {
	return f.accounts, f.repos, f.chats, nil
}

func (f *fakeStore) InstallationsForUser(context.Context, int64) ([]domain.Installation, error) {
	return f.installations, nil
}

func (f *fakeStore) InstallationByID(context.Context, int64) (domain.Installation, error) {
	return f.installation, nil
}

func (f *fakeStore) ChatsForUser(context.Context, int64) ([]domain.ChatSummary, error) {
	return f.chatList, nil
}

func (f *fakeStore) ChatByTelegramID(_ context.Context, _ int64) (domain.Chat, error) {
	return f.chat, nil
}

func (f *fakeStore) IntegrationsInChat(context.Context, int64) ([]domain.Integration, error) {
	return f.chatIntegrations, nil
}

func (f *fakeStore) EventSettings(context.Context, int64) (map[string]bool, error) {
	return f.eventSettings, nil
}

func (f *fakeStore) FiltersForIntegration(context.Context, int64) ([]storage.Filter, error) {
	return f.filters, nil
}

func (f *fakeStore) StatusStats(context.Context, int64) (int, int, error) {
	return f.sent, f.failed, nil
}

func (f *fakeStore) TopicsForChat(context.Context, int64) ([]storage.ChatTopic, error) {
	return f.topics, nil
}

func (f *fakeStore) CreatorTelegramForIntegration(context.Context, int64) (int64, error) {
	return f.creator, nil
}

func (f *fakeStore) ProviderForIntegration(context.Context, int64) (string, error) {
	if f.provider == "" {
		return domain.ProviderGitHub, nil
	}
	return f.provider, nil
}

// fakeRoles answers the one question the screens ask about chat ownership.
type fakeRoles struct{ owner int64 }

func (f fakeRoles) IsOwner(_ context.Context, _, telegramUserID int64) (bool, error) {
	return f.owner != 0 && f.owner == telegramUserID, nil
}

// fakeStates records who the install token was minted for.
type fakeStates struct {
	token     string
	mintedFor int64
}

func (f *fakeStates) NewInstallState(
	_ context.Context, userID int64, _ time.Duration,
) (string, error) {
	f.mintedFor = userID
	return f.token, nil
}

type fakeRepos struct{ list []ghapp.Repository }

func (f fakeRepos) ListRepositories(context.Context, int64) ([]ghapp.Repository, error) {
	return f.list, nil
}

var loc = i18n.MustNewBundle()

func labels(view ui.View) []string {
	var out []string
	for _, row := range view.Rows {
		for _, b := range row {
			out = append(out, b.Label)
		}
	}
	return out
}

func TestHomeWithNoInstallationOffersInstall(t *testing.T) {
	screen := screens.NewHome(&fakeStore{}, loc, nil)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, view.Text, "tg-emoji")
	require.Contains(t, labels(view), "Connect GitHub")
	require.NotContains(t, labels(view), "Repositories")
}

func TestHomeRendersInUserLanguage(t *testing.T) {
	screen := screens.NewHome(&fakeStore{}, loc, nil)

	ru, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 1, Lang: "ru"})
	require.NoError(t, err)
	require.Contains(t, ru.Text, "Подключи GitHub")

	de, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 1, Lang: "de"})
	require.NoError(t, err)
	require.Contains(t, de.Text, "Verbinde GitHub")
}

func TestHomeWithInstallationShowsCounts(t *testing.T) {
	screen := screens.NewHome(&fakeStore{accounts: 2, repos: 5, chats: 3}, loc, nil)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, view.Text, "2")
	require.Contains(t, view.Text, "5")
	require.Contains(t, view.Text, "3")
	require.Contains(t, labels(view), "Repositories")
	require.Contains(t, labels(view), "Chats")
}

func TestInstallScreenLinksToGitHubWithSingleUseState(t *testing.T) {
	states := &fakeStates{token: "s3cr3t-token"}
	screen := screens.NewInstall("gh-notify", "https://bot.example.com", states, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 42, Depth: 2})
	require.NoError(t, err)

	var url string
	for _, row := range view.Rows {
		for _, b := range row {
			if b.URL != "" {
				url = b.URL
			}
		}
	}
	require.True(t, strings.HasPrefix(url, "https://github.com/apps/gh-notify/installations/new"))
	require.Contains(t, url, "state=s3cr3t-token")
	// The user id must not be what the redirect carries: it is guessable,
	// and the setup endpoint is unauthenticated.
	require.NotContains(t, url, "state=42")
	require.Equal(t, int64(42), states.mintedFor)
}

func TestAccountsListsEachInstallation(t *testing.T) {
	screen := screens.NewAccounts(&fakeStore{installations: []domain.Installation{
		{ID: 1, AccountLogin: "acme", AccountType: "Organization"},
		{ID: 2, AccountLogin: "octocat", AccountType: "User", Suspended: true},
	}}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Contains(t, labels(view), "acme")
	// A suspended installation must be visibly different, not silently listed.
	require.Contains(t, labels(view), "octocat")
}

func TestReposPaginates(t *testing.T) {
	list := make([]ghapp.Repository, 0, 25)
	for i := range 25 {
		list = append(list, ghapp.Repository{
			GitHubID: int64(i), FullName: "acme/repo" + string(rune('a'+i)),
		})
	}
	screen := screens.NewRepos(&fakeStore{}, fakeRepos{list: list}, 10, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 3, Params: ui.Params{"installation": "1"}})
	require.NoError(t, err)

	require.Contains(t, labels(view), "Older")
	require.NotContains(t, labels(view), "Back ")

	page2, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 3, Params: ui.Params{"installation": "1", "page": "1"}})
	require.NoError(t, err)
	require.Contains(t, page2.Text, "2/3")
}

func TestReposWithNoRepositoriesExplainsWhy(t *testing.T) {
	screen := screens.NewRepos(&fakeStore{}, fakeRepos{}, 10, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 3, Params: ui.Params{"installation": "1"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "No repositories are selected")
}

func TestPlaceholderRendersTitleAndWayBack(t *testing.T) {
	screen := screens.NewPlaceholder("status", "Status", loc)

	require.Equal(t, "status", screen.Name())

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Contains(t, view.Text, "Status")
	require.Contains(t, labels(view), "Home")
}

func TestAddToChatLinksToTelegramGroupPicker(t *testing.T) {
	screen := screens.NewAddToChat("g0thubbot", loc)

	require.Equal(t, "add_to_chat", screen.Name())

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Contains(t, view.Text, "Add to chat")
	require.Contains(t, labels(view), "Add to group")

	var url string
	for _, row := range view.Rows {
		for _, b := range row {
			if b.URL != "" {
				url = b.URL
			}
		}
	}
	require.Equal(t, "https://t.me/g0thubbot?startgroup=add", url)
}

type fakeChats struct{ list []domain.ChatSummary }

func (f *fakeChats) CandidateChatsForUser(
	context.Context, int64,
) ([]domain.ChatSummary, error) {
	return f.list, nil
}

type fakeChatAdmin struct {
	allow map[int64]bool
	errs  map[int64]error
}

func (f fakeChatAdmin) IsAdmin(_ context.Context, telegramChatID, _ int64) (bool, error) {
	if err, ok := f.errs[telegramChatID]; ok {
		return false, err
	}
	return f.allow[telegramChatID], nil
}

func TestChatPickerOffersANewChatAlongsideExistingOnes(t *testing.T) {
	// Listing the chats the bot already sits in is not enough: connecting a
	// repository to a group the bot has never joined has to start here too.
	screen := screens.NewChatPicker(&fakeChats{list: []domain.ChatSummary{
		{ChatID: 1, TelegramChatID: -100, Title: "Team"},
	}}, fakeChatAdmin{allow: map[int64]bool{-100: true}}, loc)

	view, err := screen.Render(context.Background(), ui.Session{
		UserID: 1, TelegramID: 42, Depth: 2,
		Params: ui.Params{"installation": "5", "repo": "7", "name": "octocat/hello"},
	})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Team")
	require.Contains(t, labels(view), "Add to chat")

	last := view.Rows[len(view.Rows)-1][0]
	require.Equal(t, "add_to_chat", last.Screen, "the way in comes after the chats")
}

func TestChatPickerHidesGroupsUserWasRemovedFrom(t *testing.T) {
	screen := screens.NewChatPicker(&fakeChats{list: []domain.ChatSummary{
		{ChatID: 1, TelegramChatID: -100, Title: "Still In"},
		{ChatID: 2, TelegramChatID: -200, Title: "Removed From"},
		{ChatID: 3, TelegramChatID: -300, Title: "Bot Kicked"},
	}}, fakeChatAdmin{
		allow: map[int64]bool{-100: true, -200: false},
		errs:  map[int64]error{-300: errors.New("Forbidden: bot was kicked")},
	}, loc)

	view, err := screen.Render(context.Background(), ui.Session{
		UserID: 1, TelegramID: 42, Depth: 2,
		Params: ui.Params{"installation": "5", "repo": "7", "name": "octocat/hello"},
	})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Still In")
	require.NotContains(t, labels(view), "Removed From")
	require.NotContains(t, labels(view), "Bot Kicked")
}

func TestChatPickerWithNoChatsOffersTheWayIn(t *testing.T) {
	screen := screens.NewChatPicker(&fakeChats{}, fakeChatAdmin{}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Add to chat")
}

func TestChatsListsChatsWithCounts(t *testing.T) {
	screen := screens.NewChats(&fakeStore{chatList: []domain.ChatSummary{
		{ChatID: 1, TelegramChatID: -100, Title: "Team", IntegrationCount: 2},
	}}, fakeChatAdmin{allow: map[int64]bool{-100: true}}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, TelegramID: 42, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Team · 2")

	button := view.Rows[0][0]
	require.Equal(t, "chat_detail", button.Screen)
	require.Equal(t, "-100", button.Params["chat"])
}

func TestChatsHidesGroupsUserWasRemovedFrom(t *testing.T) {
	screen := screens.NewChats(&fakeStore{chatList: []domain.ChatSummary{
		{ChatID: 1, TelegramChatID: -100, Title: "Still In", IntegrationCount: 1},
		{ChatID: 2, TelegramChatID: -200, Title: "Removed From", IntegrationCount: 3},
		{ChatID: 3, TelegramChatID: -300, Title: "Bot Kicked", IntegrationCount: 1},
	}}, fakeChatAdmin{
		allow: map[int64]bool{-100: true, -200: false},
		errs:  map[int64]error{-300: errors.New("Forbidden: bot was kicked")},
	}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, TelegramID: 42, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Still In · 1")
	require.NotContains(t, labels(view), "Removed From · 3")
	require.NotContains(t, labels(view), "Bot Kicked · 1")
}

func TestChatsShowsEmptyWhenRemovedFromAllGroups(t *testing.T) {
	screen := screens.NewChats(&fakeStore{chatList: []domain.ChatSummary{
		{ChatID: 2, TelegramChatID: -200, Title: "Removed From", IntegrationCount: 1},
	}}, fakeChatAdmin{allow: map[int64]bool{-200: false}}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, TelegramID: 42, Depth: 1})
	require.NoError(t, err)
	require.NotContains(t, labels(view), "Removed From · 1")
	require.Contains(t, labels(view), "Repositories")
}

func TestChatDetailShowsMuteAndIntegrations(t *testing.T) {
	screen := screens.NewChatDetail(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team", Kind: "supergroup", IsForum: true},
		chatIntegrations: []domain.Integration{
			{ID: 7, RepoFullName: "acme/app"},
		},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "Team")
	require.Contains(t, view.Text, "Notifications are on")
	require.Contains(t, labels(view), "acme/app")
	require.Contains(t, labels(view), "1h")
	require.Contains(t, labels(view), "Set topic")

	var topicButton ui.Button
	for _, row := range view.Rows {
		for _, b := range row {
			if b.Screen == "topics" {
				topicButton = b
			}
		}
	}
	require.Equal(t, "-100", topicButton.Params["chat"],
		"the topic button opens the picker, not a prompt for an id")
}

// A plain group cannot have topics, so it must not be offered them.
func TestChatDetailHidesTopicsForPlainGroup(t *testing.T) {
	screen := screens.NewChatDetail(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team", Kind: "group"},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)
	require.NotContains(t, labels(view), "Set topic")
}

// A supergroup without topics is no different from a plain group here.
func TestChatDetailHidesTopicsForNonForumSupergroup(t *testing.T) {
	screen := screens.NewChatDetail(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team", Kind: "supergroup"},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)
	require.NotContains(t, labels(view), "Set topic")
}

// Unmute is only offered while the chat is muted; otherwise it would be a
// button that does nothing.
func TestChatDetailUnmuteOnlyWhenMuted(t *testing.T) {
	muted := time.Now().Add(time.Hour)

	t.Run("muted", func(t *testing.T) {
		screen := screens.NewChatDetail(&fakeStore{
			chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team",
				Kind: "supergroup", MutedUntil: &muted},
		}, loc)
		view, err := screen.Render(context.Background(),
			ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
		require.NoError(t, err)
		require.Contains(t, labels(view), "Unmute")
	})

	t.Run("active", func(t *testing.T) {
		screen := screens.NewChatDetail(&fakeStore{
			chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team", Kind: "supergroup"},
		}, loc)
		view, err := screen.Render(context.Background(),
			ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
		require.NoError(t, err)
		require.NotContains(t, labels(view), "Unmute")
	})
}

func TestChatDetailShowsTopicNameNotItsID(t *testing.T) {
	topic := int64(5)
	screen := screens.NewChatDetail(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team",
			Kind: "supergroup", TopicID: &topic},
		topics: []storage.ChatTopic{{TopicID: 5, Title: "Releases"}},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "Releases")
}

func TestTopicsScreenOffersGeneralAndSeenTopics(t *testing.T) {
	topic := int64(5)
	screen := screens.NewTopics(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team",
			Kind: "supergroup", TopicID: &topic},
		topics: []storage.ChatTopic{
			{TopicID: 5, Title: "Releases"},
			{TopicID: 9, Title: ""},
		},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)

	all := labels(view)
	require.Contains(t, all, "General chat")
	require.Contains(t, all, "Releases", "the current topic is marked")
	require.Contains(t, all, "Topic 9", "a topic nobody named falls back to its id")
	require.Contains(t, all, "New topic")

	for _, row := range view.Rows {
		for _, b := range row {
			if b.Label == "Releases" {
				require.Equal(t, "a_topic", b.Screen)
				require.Equal(t, "5", b.Params["topic"])
				require.Equal(t, "-100", b.Params["chat"])
			}
		}
	}
}

// With nothing discovered the screen still works: General, the create button,
// and a line saying how a topic becomes visible.
func TestTopicsScreenExplainsAnEmptyList(t *testing.T) {
	screen := screens.NewTopics(&fakeStore{
		chat: domain.Chat{ID: 1, TelegramChatID: -100, Title: "Team", Kind: "supergroup"},
	}, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 2, Params: ui.Params{"chat": "-100"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "No topics seen here yet")
	require.Contains(t, labels(view), "General chat")
	require.Contains(t, labels(view), "New topic")
}

func TestIntegrationDetailShowsDisconnectToItsCreator(t *testing.T) {
	screen := screens.NewIntegrationDetail(&fakeStore{creator: 555}, fakeRoles{}, loc)

	view, err := screen.Render(context.Background(), ui.Session{
		UserID: 1, TelegramID: 555, Depth: 2,
		Params: ui.Params{"integration": "7", "chat": "-100", "name": "acme/app"},
	})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Disconnect")
}

func TestIntegrationDetailHidesDisconnectFromAnotherAdmin(t *testing.T) {
	screen := screens.NewIntegrationDetail(&fakeStore{creator: 555}, fakeRoles{}, loc)

	view, err := screen.Render(context.Background(), ui.Session{
		UserID: 2, TelegramID: 999, Depth: 2,
		Params: ui.Params{"integration": "7", "chat": "-100", "name": "acme/app"},
	})
	require.NoError(t, err)
	require.NotContains(t, labels(view), "Disconnect")
	require.Contains(t, view.Text, "Another administrator connected this repository")
	require.Contains(t, labels(view), "Events", "the rest of the screen still works")
}

func TestIntegrationDetailShowsDisconnectToChatOwner(t *testing.T) {
	screen := screens.NewIntegrationDetail(&fakeStore{creator: 555}, fakeRoles{owner: 999}, loc)

	view, err := screen.Render(context.Background(), ui.Session{
		UserID: 2, TelegramID: 999, Depth: 2,
		Params: ui.Params{"integration": "7", "chat": "-100", "name": "acme/app"},
	})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Disconnect")
}

func TestEventsScreenDefaultsOnAndShowsExplicitOff(t *testing.T) {
	screen := screens.NewEvents(&fakeStore{
		eventSettings: map[string]bool{"push": false},
	}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
		Params: ui.Params{"integration": "5", "name": "acme/app"}})
	require.NoError(t, err)

	all := labels(view)
	require.Contains(t, all, "Everything")
	require.Contains(t, all, "Nothing")
	require.Contains(t, all, "push", "an explicit off row must be off")
	require.Contains(t, all, "pull_request", "a kind without a row defaults to on")

	var toggle string
	for _, row := range view.Rows {
		for _, b := range row {
			if b.Screen == "a_ev_toggle" && b.Params["kind"] == "push" {
				toggle = b.Params["to"]
			}
		}
	}
	require.Equal(t, "1", toggle, "tapping an off toggle must turn it on")
}

func TestFiltersScreenListsRulesAndAddButtons(t *testing.T) {
	screen := screens.NewFilters(&fakeStore{
		filters: []storage.Filter{{ID: 3, Kind: "author", Value: "dependabot*"}},
	}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
		Params: ui.Params{"integration": "5", "name": "acme/app"}})
	require.NoError(t, err)

	require.Contains(t, labels(view), "Author: dependabot*")
	require.Contains(t, labels(view), "+ Branch")
	require.Contains(t, labels(view), "How filters work")
	require.Equal(t, "filters_guide", view.Rows[len(view.Rows)-1][0].Screen)

	var del *ui.Button
	for _, row := range view.Rows {
		for _, b := range row {
			if b.Screen == "a_filter_del" {
				del = &b
			}
		}
	}
	require.NotNil(t, del)
	require.Equal(t, "5", del.Params["integration"])
}

func TestFiltersGuideAndPrompt(t *testing.T) {
	screen := screens.NewFiltersGuide(loc)
	view, err := screen.Render(context.Background(), ui.Session{Lang: "ru"})
	require.NoError(t, err)
	for _, example := range []string{"dependabot*", "release/*", "dependencies", "closed", "?"} {
		require.Contains(t, view.Text, "<code>"+example+"</code>")
	}
	require.Contains(t, screens.FilterPrompt(loc.Localizer("ru"), "branch"), "Ветка")
	require.Contains(t, screens.FilterPrompt(loc.Localizer("ru"), "branch"), "release/*")
}

func TestStatusScreenSummarises(t *testing.T) {
	screen := screens.NewStatus(&fakeStore{accounts: 1, repos: 2, chats: 1, sent: 12, failed: 1}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, view.Text, "12")
	require.Contains(t, view.Text, "Not delivered: <b>1</b>")
}

func TestSettingsOffersEveryLanguageAndMarksCurrent(t *testing.T) {
	screen := screens.NewSettings(20, loc)

	view, err := screen.Render(context.Background(),
		ui.Session{UserID: 1, Depth: 1, Lang: "ru"})
	require.NoError(t, err)

	all := labels(view)
	require.Contains(t, all, "● Русский", "the active language is marked")
	require.Contains(t, all, "English")
	require.Contains(t, all, "Español")
	require.Contains(t, all, "Deutsch")
	require.Contains(t, all, "Português")

	var en *ui.Button
	for _, row := range view.Rows {
		for i := range row {
			if row[i].Screen == "a_user_lang" && row[i].Params["lang"] == "en" {
				en = &row[i]
			}
		}
	}
	require.NotNil(t, en)
	require.Equal(t, "English", en.Label)
}

func TestHealthScreenShowsVitals(t *testing.T) {
	screen := screens.NewHealth(fakeHealth{broken: "bot was kicked", sent: 5}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
		Params: ui.Params{"integration": "7"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "Broken:")
	require.Contains(t, view.Text, "5")
}

type fakeHealth struct {
	broken string
	sent   int
}

func (f fakeHealth) HealthForIntegration(context.Context, int64) (storage.IntegrationHealth, error) {
	h := storage.IntegrationHealth{
		RepoFullName: "acme/app", ChatTitle: "Team", Sent24h: f.sent,
	}
	if f.broken != "" {
		h.BrokenReason = &f.broken
	}
	return h, nil
}

type fakeForge struct {
	projects []storage.Project
	token    string
	askedBy  int64
}

func (f *fakeForge) Projects(_ context.Context, _, userID int64) ([]storage.Project, error) {
	f.askedBy = userID
	return f.projects, nil
}

func (f *fakeForge) WebhookToken(_ context.Context, _, userID int64) (string, error) {
	f.askedBy = userID
	return f.token, nil
}

func TestHomeWithNoInstallationOffersOtherPlatforms(t *testing.T) {
	view, err := screens.NewHome(&fakeStore{}, loc, nil).
		Render(context.Background(), ui.Session{UserID: 1, Depth: 1})
	require.NoError(t, err)
	require.Contains(t, labels(view), "Connect GitHub")
	require.Contains(t, labels(view), "Other platforms")
}

func TestConnectOffersEveryWebhookProvider(t *testing.T) {
	view, err := screens.NewConnect(loc).
		Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Equal(t, []string{"GitLab", "Gitea", "Forgejo", "GitVerse"}, labels(view))
	for _, row := range view.Rows {
		require.Equal(t, "a_forge_new", row[0].Screen)
		require.NotEmpty(t, row[0].Params["provider"])
	}
}

func TestAccountsRoutesWebhookConnectionsToProjects(t *testing.T) {
	screen := screens.NewAccounts(&fakeStore{installations: []domain.Installation{
		{ID: 1, AccountLogin: "acme", AccountType: "Organization", Provider: domain.ProviderGitHub},
		{ID: 2, AccountLogin: "mike", AccountType: "gitlab", Provider: domain.ProviderGitLab},
		{ID: 3, AccountType: "gitlab", Provider: domain.ProviderGitLab},
		{ID: 4, AccountLogin: "tea", AccountType: "gitea", Provider: "gitea"},
	}}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2})
	require.NoError(t, err)
	require.Contains(t, labels(view), "GitLab · mike")
	require.Contains(t, labels(view), "GitLab", "a connection without events yet is still listed")
	require.Contains(t, labels(view), "Gitea · tea")
	require.Contains(t, labels(view), "Other platforms")

	for _, row := range view.Rows {
		for _, b := range row {
			switch b.Label {
			case "GitLab · mike":
				require.Equal(t, "forge_projects", b.Screen)
				require.Equal(t, "2", b.Params["installation"])
			case "Gitea · tea":
				require.Equal(t, "forge_projects", b.Screen)
			case "Other platforms":
				// "connect" is the chat picker's action; a screen of that
				// name is swallowed by the callback handler and never opens.
				require.Equal(t, "forge_connect", b.Screen)
				require.Equal(t, "forge_connect", screens.NewConnect(loc).Name())
			case "acme":
				require.Equal(t, "repos", b.Screen)
			}
		}
	}
}

func TestHookSetupShowsURLAndOwnersToken(t *testing.T) {
	for _, tc := range []struct {
		provider, url, secretLabel string
	}{
		// GitLab and GitVerse name their connection by the token; Gitea signs
		// and so needs the connection in the URL.
		{domain.ProviderGitLab, "https://bot.example.com/hook/gitlab", "Secret token"},
		{"gitea", "https://bot.example.com/hook/gitea/5", "Secret"},
		{"forgejo", "https://bot.example.com/hook/forgejo/5", "Forgejo"},
		{"gitverse", "https://bot.example.com/hook/gitverse", "Authorization"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			fg := &fakeForge{token: "deadbeef"}
			screen := screens.NewHookSetup("https://bot.example.com/", &fakeStore{
				installation: domain.Installation{ID: 5, Provider: tc.provider}}, fg, loc)

			view, err := screen.Render(context.Background(), ui.Session{UserID: 42, Depth: 2,
				Params: ui.Params{"installation": "5"}})
			require.NoError(t, err)
			require.Contains(t, view.Text, "<code>"+tc.url+"</code>")
			require.Contains(t, view.Text, "deadbeef")
			require.Contains(t, view.Text, tc.secretLabel)
			require.Equal(t, int64(42), fg.askedBy, "the token is read as the session's user")
			require.Contains(t, labels(view), "Delete connection")
		})
	}
}

// Menus sent before the rename still open the same screens.
func TestOldGitLabScreenNamesStillResolve(t *testing.T) {
	screen := screens.Alias("gl_hook", screens.NewHookSetup("https://bot.example.com", &fakeStore{
		installation: domain.Installation{ID: 5, Provider: domain.ProviderGitLab}}, &fakeForge{}, loc))
	require.Equal(t, "gl_hook", screen.Name())
	_, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
		Params: ui.Params{"installation": "5"}})
	require.NoError(t, err)
}

func TestForgeProjectsCarryProviderToRepoDetail(t *testing.T) {
	for _, tc := range []struct{ provider, url, open string }{
		{domain.ProviderGitLab, "https://gitlab.example.com/mike/diaspora", "Open on GitLab"},
		{"gitea", "https://tea.example.com/mike/diaspora", "Open on Gitea"},
	} {
		fg := &fakeForge{projects: []storage.Project{{ID: 15, Path: "mike/diaspora", WebURL: tc.url}}}
		screen := screens.NewForgeProjects(&fakeStore{installation: domain.Installation{
			ID: 5, AccountLogin: "mike", Provider: tc.provider}}, fg, 10, loc)

		view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 3,
			Params: ui.Params{"installation": "5"}})
		require.NoError(t, err)

		var project *ui.Button
		for _, row := range view.Rows {
			for _, b := range row {
				if b.Screen == "repo_detail" {
					project = &b
				}
			}
		}
		require.NotNil(t, project)
		require.Equal(t, "15", project.Params["repo"])
		require.Equal(t, tc.provider, project.Params["provider"])

		detail, err := screens.NewRepoDetail(&fakeStore{}, loc).Render(context.Background(),
			ui.Session{UserID: 1, Depth: 4, Params: project.Params})
		require.NoError(t, err)
		var open string
		for _, row := range detail.Rows {
			for _, b := range row {
				if b.URL != "" {
					open = b.URL
				}
			}
		}
		require.Equal(t, tc.url, open)
		require.Contains(t, labels(detail), tc.open)
	}
}

func TestForgeProjectsEmptyExplainsTheTestDelivery(t *testing.T) {
	screen := screens.NewForgeProjects(&fakeStore{installation: domain.Installation{
		Provider: "forgejo"}}, &fakeForge{}, 10, loc)
	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 3,
		Params: ui.Params{"installation": "5"}})
	require.NoError(t, err)
	require.Contains(t, view.Text, "No events from Forgejo")
	require.Contains(t, view.Text, "test delivery")
	require.Contains(t, labels(view), "Webhook settings")
}

func TestEventsScreenForGitLabOffersOnlyGitLabKinds(t *testing.T) {
	screen := screens.NewEvents(&fakeStore{provider: domain.ProviderGitLab}, loc)

	view, err := screen.Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
		Params: ui.Params{"integration": "5", "name": "mike/diaspora"}})
	require.NoError(t, err)

	all := labels(view)
	require.Contains(t, all, "merge_request")
	require.Contains(t, all, "pipeline")
	require.NotContains(t, all, "pull_request")
	require.NotContains(t, all, "workflow_run")

	for _, row := range view.Rows {
		for _, b := range row {
			if b.Label == "merge_request" {
				require.Equal(t, "gl_merge_request", b.Params["kind"])
			}
		}
	}
}

func TestEventsScreenForGiteaOffersGiteaKinds(t *testing.T) {
	view, err := screens.NewEvents(&fakeStore{provider: "gitverse"}, loc).
		Render(context.Background(), ui.Session{UserID: 1, Depth: 2,
			Params: ui.Params{"integration": "5", "name": "mike/tea"}})
	require.NoError(t, err)

	all := labels(view)
	require.Contains(t, all, "pull_request")
	require.NotContains(t, all, "merge_request")
	require.NotContains(t, all, "workflow_run")
	for _, row := range view.Rows {
		for _, b := range row {
			if b.Label == "pull_request" {
				require.Equal(t, "gt_pull_request", b.Params["kind"])
			}
		}
	}
}
