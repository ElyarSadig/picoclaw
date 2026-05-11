package bale

import (
	"context"
	"strconv"
	"time"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/identity"
	"github.com/sipeed/picoclaw/pkg/logger"
)

type BaleChannel struct {
	*channels.BaseChannel
	config *config.BaleSettings
	bale   *Client
	ctx    context.Context
	cancel context.CancelFunc
}

func NewBaleChannel(
	bc *config.Channel,
	cfg *config.BaleSettings,
	bus *bus.MessageBus,
) (*BaleChannel, error) {
	base := channels.NewBaseChannel(
		"bale",
		cfg,
		bus,
		bc.AllowFrom,
		channels.WithMaxMessageLength(4096),
		channels.WithReasoningChannelID(bc.ReasoningChannelID),
	)

	return &BaleChannel{
		config:      cfg,
		BaseChannel: base,
		bale:        NewClient(cfg.BaseURL, cfg.Token.String()),
	}, nil
}

func (c *BaleChannel) Start(ctx context.Context) error {
	logger.InfoCF("bale", "Starting Bale channel", map[string]any{
		"url": c.config.BaseURL,
	})

	c.ctx, c.cancel = context.WithCancel(ctx)

	go c.bale.Poll(c.ctx, GetUpdatesOptions{}, c.handleMessage)

	c.SetRunning(true)

	return nil
}

func (c *BaleChannel) StartTyping(ctx context.Context, chatID string) (stop func(), err error) {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return nil, err
	}
	err = c.bale.SendChatAction(ctx, SendChatActionRequest{
		ChatID: id,
		Action: ChatActionTyping,
	})
	if err != nil {
		return nil, err
	}

	typingCtx, cancel := context.WithCancel(ctx)
	maxCtx, maxCancel := context.WithTimeout(typingCtx, 5*time.Minute)
	go func() {
		defer maxCancel()
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-maxCtx.Done():
				return
			case <-ticker.C:
				_ = c.bale.SendChatAction(ctx, SendChatActionRequest{
					ChatID: id,
					Action: ChatActionTyping,
				})
			}
		}
	}()

	return cancel, nil
}

func (c *BaleChannel) Send(ctx context.Context, msg bus.OutboundMessage) ([]string, error) {
	// TODO need better error handling at the same time as well!
	chatID, _ := strconv.ParseInt(msg.ChatID, 10, 64)
	messageID, _ := strconv.ParseInt(msg.ReplyToMessageID, 10, 64)

	messages := []string{}
	result, err := c.bale.SendMessage(ctx, SendMessageRequest{
		Text:             msg.Content,
		ChatID:           chatID,
		ReplyToMessageID: messageID,
	})
	if err != nil {
		return nil, err
	}
	messages = append(messages, strconv.FormatInt(result.MessageID, 10))

	return messages, nil
}

func (c *BaleChannel) Stop(ctx context.Context) error {
	logger.InfoC("bale", "Stopping Bale bot...")
	c.SetRunning(false)

	if c.cancel != nil {
		c.cancel()
	}

	return nil
}

func (c *BaleChannel) handleMessage(u Update) {
	if u.Message == nil {
		return
	}

	platformID := strconv.FormatInt(u.Message.From.ID, 10)
	userID := strconv.FormatInt(u.Message.From.ID, 10)

	sender := bus.SenderInfo{
		Platform:    "bale",
		PlatformID:  platformID,
		CanonicalID: identity.BuildCanonicalID("bale", platformID),
		Username:    u.Message.Chat.Username,
		DisplayName: u.Message.Chat.Username,
	}

	if !c.IsAllowedSender(sender) {
		logger.DebugCF("bale", "Message from unauthorized user", map[string]any{
			"user_id": userID,
		})
		return
	}

	chatID := strconv.FormatInt(u.Message.Chat.ID, 10)
	text := u.Message.Text
	messageID := strconv.FormatInt(u.Message.MessageID, 10)

	if text == "" {
		return
	}

	logger.DebugCF("bale", "Received message", map[string]any{
		"sender_id": sender.CanonicalID,
		"chat_id":   chatID,
	})

	metadata := map[string]string{}

	c.HandleInboundContext(c.ctx, chatID, text, nil, bus.InboundContext{
		Channel:   "bale",
		ChatID:    chatID,
		ChatType:  "direct",
		SenderID:  userID,
		MessageID: messageID,
		Mentioned: false,
		Raw:       metadata,
	}, sender)
}
