package bale

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/channels"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/identity"
	"github.com/sipeed/picoclaw/pkg/logger"
	"github.com/sipeed/picoclaw/pkg/media"
	"github.com/sipeed/picoclaw/pkg/utils"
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
		bale:        NewClient(cfg.Token.String()),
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

func (c *BaleChannel) downloadAndStore(kind, fileID, filename, chatID, messageID string, extra map[string]any) []string {
	if strings.TrimSpace(fileID) == "" {
		logger.DebugCF("bale", "Skipping media without file_id", map[string]any{
			"kind": kind,
		})
		return nil
	}

	filename = strings.TrimSpace(filename)
	if filename == "" {
		logger.DebugCF("bale", "Skipping media without filename", map[string]any{
			"kind":    kind,
			"file_id": fileID,
		})
		return nil
	}

	fields := map[string]any{
		"kind":     kind,
		"file_id":  fileID,
		"filename": filename,
	}
	for k, v := range extra {
		fields[k] = v
	}

	logger.DebugCF("bale", "Downloading inbound media", fields)

	urlStr := c.bale.GetFileURL(fileID)
	localPath := utils.DownloadFile(urlStr, filename, utils.DownloadOptions{
		LoggerPrefix: "bale",
	})
	if localPath == "" {
		logger.ErrorCF("bale", "Failed to downloadAndStore inbound media", fields)
		return nil
	}

	logger.DebugCF("bale", "Downloaded inbound media", map[string]any{
		"kind":       kind,
		"file_id":    fileID,
		"filename":   filename,
		"local_path": localPath,
		"ref":        localPath,
	})

	store := c.GetMediaStore()
	if store == nil {
		logger.DebugCF("bale", "returning default local_path", map[string]any{
			"kind":       kind,
			"file_id":    fileID,
			"filename":   filename,
			"local_path": localPath,
			"ref":        localPath,
		})
		return []string{localPath}
	}

	ref, err := store.Store(localPath, media.MediaMeta{}, channels.BuildMediaScope("bale", chatID, messageID))
	if err != nil {
		return []string{localPath}
	}

	return []string{ref}
}

func (c *BaleChannel) handleMessage(u Update) {
	msg := u.Message
	if msg == nil {
		logger.DebugCF("bale", "Skipping update without message", map[string]any{
			"update_id": u.UpdateID,
		})
		return
	}

	if msg.From == nil {
		logger.DebugCF("bale", "Skipping message without sender", map[string]any{
			"update_id":  u.UpdateID,
			"message_id": msg.MessageID,
			"chat_id":    msg.Chat.ID,
		})
		return
	}

	platformID := strconv.FormatInt(msg.From.ID, 10)
	userID := platformID
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	messageID := strconv.FormatInt(msg.MessageID, 10)

	sender := bus.SenderInfo{
		Platform:    "bale",
		PlatformID:  platformID,
		CanonicalID: identity.BuildCanonicalID("bale", platformID),
		Username:    msg.Chat.Username,
		DisplayName: msg.Chat.Username,
	}

	if sender.Username == "" && msg.From.Username != "" {
		sender.Username = msg.From.Username
	}

	if sender.DisplayName == "" {
		switch {
		case msg.From.Username != "":
			sender.DisplayName = msg.From.Username
		case msg.From.FirstName != "" || msg.From.LastName != "":
			sender.DisplayName = strings.TrimSpace(msg.From.FirstName + " " + msg.From.LastName)
		default:
			sender.DisplayName = userID
		}
	}

	if !c.IsAllowedSender(sender) {
		logger.DebugCF("bale", "Message from unauthorized user", map[string]any{
			"user_id":      userID,
			"platform_id":  platformID,
			"canonical_id": sender.CanonicalID,
			"username":     sender.Username,
			"chat_id":      chatID,
			"message_id":   messageID,
		})
		return
	}

	var parts []string

	if text := strings.TrimSpace(msg.Text); text != "" {
		parts = append(parts, text)
	}

	if caption := strings.TrimSpace(msg.Caption); caption != "" {
		parts = append(parts, caption)
	}

	if len(msg.Photo) > 0 {
		parts = append(parts, "[image]")
	}

	if msg.Video != nil {
		if strings.TrimSpace(msg.Video.FileName) != "" {
			parts = append(parts, fmt.Sprintf("[video: %s]", msg.Video.FileName))
		} else {
			parts = append(parts, "[video]")
		}
	}

	if msg.Audio != nil {
		switch {
		case strings.TrimSpace(msg.Audio.FileName) != "":
			parts = append(parts, fmt.Sprintf("[audio: %s]", msg.Audio.FileName))
		case strings.TrimSpace(msg.Audio.Title) != "":
			parts = append(parts, fmt.Sprintf("[audio: %s]", msg.Audio.Title))
		default:
			parts = append(parts, "[audio]")
		}
	}

	if msg.Document != nil {
		if strings.TrimSpace(msg.Document.FileName) != "" {
			parts = append(parts, fmt.Sprintf("[file: %s]", msg.Document.FileName))
		} else {
			parts = append(parts, "[file]")
		}
	}

	content := strings.Join(parts, "\n")
	mediaRefs := make([]string, 0)

	logger.DebugCF("bale", "Received message", map[string]any{
		"sender_id":    sender.CanonicalID,
		"user_id":      userID,
		"chat_id":      chatID,
		"message_id":   messageID,
		"content_len":  len(content),
		"photo_count":  len(msg.Photo),
		"has_video":    msg.Video != nil,
		"has_document": msg.Document != nil,
		"has_audio":    msg.Audio != nil,
	})

	if len(msg.Photo) > 0 {
		photo := msg.Photo[len(msg.Photo)-1]

		refs := c.downloadAndStore("photo", photo.FileID, msg.Document.FileName, chatID, messageID,
			map[string]any{
				"index":     len(msg.Photo) - 1,
				"file_size": photo.FileSize,
				"width":     photo.Width,
				"height":    photo.Height,
			})

		mediaRefs = append(mediaRefs, refs...)
	}

	if msg.Video != nil {
		refs := c.downloadAndStore("video", msg.Video.FileID, msg.Video.FileName, chatID, messageID,
			map[string]any{
				"file_size": msg.Video.FileSize,
				"width":     msg.Video.Width,
				"height":    msg.Video.Height,
				"duration":  msg.Video.Duration,
				"mime_type": msg.Video.MimeType,
			})
		mediaRefs = append(mediaRefs, refs...)
	}

	if msg.Document != nil {
		refs := c.downloadAndStore("document", msg.Document.FileID, msg.Document.FileName, chatID, messageID, map[string]any{
			"file_size": msg.Document.FileSize,
			"mime_type": msg.Document.MimeType,
		})
		mediaRefs = append(mediaRefs, refs...)
	}

	if msg.Audio != nil {
		filename := msg.Audio.FileName
		if strings.TrimSpace(filename) == "" {
			filename = msg.Audio.Title
		}

		refs := c.downloadAndStore("audio", msg.Audio.FileID, filename, chatID, messageID, map[string]any{
			"file_size": msg.Audio.FileSize,
			"duration":  msg.Audio.Duration,
			"title":     msg.Audio.Title,
			"mime_type": msg.Audio.MimeType,
		})
		mediaRefs = append(mediaRefs, refs...)
	}

	if content == "" && len(mediaRefs) == 0 {
		logger.DebugCF("bale", "Skipping empty message", map[string]any{
			"chat_id":    chatID,
			"message_id": messageID,
		})
		return
	}

	if content == "" {
		content = "[media only]"
	}

	logger.DebugCF("bale", "Dispatching inbound context", map[string]any{
		"chat_id":     chatID,
		"message_id":  messageID,
		"sender_id":   sender.CanonicalID,
		"media_refs":  mediaRefs,
		"content_len": len(content),
		"media_count": len(mediaRefs),
	})

	c.HandleInboundContext(c.ctx, chatID, content, mediaRefs, bus.InboundContext{
		Channel:   "bale",
		ChatID:    chatID,
		ChatType:  "direct",
		SenderID:  userID,
		MessageID: messageID,
		Mentioned: false,
	}, sender)
}
