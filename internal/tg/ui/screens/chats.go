package screens

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/faustyu/gh-notify-go/internal/domain"
	"github.com/faustyu/gh-notify-go/internal/events/render"
	"github.com/faustyu/gh-notify-go/internal/i18n"
	"github.com/faustyu/gh-notify-go/internal/tg/ui"
)

type chatsScreen struct {
	store  Store
	admins ChatAdmin
	loc    *i18n.Bundle
}

func NewChats(store Store, admins ChatAdmin, loc *i18n.Bundle) ui.Screen {
	return chatsScreen{store: store, admins: admins, loc: loc}
}

func (c chatsScreen) Name() string { return "chats" }

func (c chatsScreen) Render(ctx context.Context, s ui.Session) (ui.View, error) {
	list, err := c.store.ChatsForUser(ctx, s.UserID)
	if err != nil {
		return ui.View{}, err
	}
	list = filterAdminChats(ctx, c.admins, s.TelegramID, list)
	l := c.loc.Localizer(s.Lang)

	if len(list) == 0 {
		return ui.View{
			Text: render.Emoji(render.EmojiInfo, "ℹ") + " " + l.T("chats.empty"),
			Rows: [][]ui.Button{{{Label: l.T("btn.repos"),
				Icon: render.EmojiOffice, Screen: "accounts"}}},
		}, nil
	}

	rows := make([][]ui.Button, 0, len(list)+1)
	for _, chat := range list {
		rows = append(rows, []ui.Button{{
			Label: l.T("chats.entry",
				"title", chat.Title, "n", chat.IntegrationCount),
			Icon:   render.EmojiChat,
			Screen: "chat_detail",
			Params: ui.Params{"chat": strconv.FormatInt(chat.TelegramChatID, 10)},
		}})
	}
	rows = append(rows, []ui.Button{{Label: l.T("btn.add_to_chat"),
		Icon: render.EmojiPlus, Screen: "add_to_chat"}})

	return ui.View{
		Text: render.Emoji(render.EmojiPeople, "👥") + " <b>" + l.T("chats.title") +
			"</b>\n\n" + l.T("chats.hint"),
		Rows: rows,
	}, nil
}

// filterAdminChats drops groups where the user is no longer an administrator
// (removed, left, or demoted) or where Telegram cannot be queried (for example,
// the bot was removed while offline), so dead groups never linger in the list.
func filterAdminChats(
	ctx context.Context,
	admins ChatAdmin,
	telegramUserID int64,
	list []domain.ChatSummary,
) []domain.ChatSummary {
	kept := make([]domain.ChatSummary, 0, len(list))
	for _, chat := range list {
		ok, err := admins.IsAdmin(ctx, chat.TelegramChatID, telegramUserID)
		if err != nil {
			slog.Warn("check chat admin for list",
				"chat", chat.TelegramChatID, "user", telegramUserID, "error", err)
			continue
		}
		if ok {
			kept = append(kept, chat)
		}
	}
	return kept
}
