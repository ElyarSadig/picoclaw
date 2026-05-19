package bale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type Client struct {
	Token      string
	BaseURL    string
	httpClient *http.Client
	Username   string
}

func NewClient(token string) *Client {
	return &Client{
		Token:   token,
		BaseURL: "https://tapi.bale.ai",
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (c *Client) methodURL(method string) string {
	return fmt.Sprintf("%s/bot%s/%s", c.BaseURL, c.Token, method)
}

func (c *Client) postForm(ctx context.Context, method string, form url.Values, out any) error {
	body := bytes.NewBufferString(form.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.methodURL(method), body)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	return decodeAPIResponse(data, out)
}

func (c *Client) postMultipart(
	ctx context.Context,
	method string,
	fields map[string]string,
	fileField string,
	file InputFile,
	out any,
) error {
	// If FileID or URL is provided, no multipart upload is needed.
	if file.Reader == nil {
		value := file.value()
		if value == "" {
			return fmt.Errorf("%s is required", fileField)
		}

		form := url.Values{}
		for k, v := range fields {
			if v != "" {
				form.Set(k, v)
			}
		}
		form.Set(fileField, value)

		return c.postForm(ctx, method, form, out)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	for k, v := range fields {
		if v == "" {
			continue
		}
		if err := writer.WriteField(k, v); err != nil {
			return err
		}
	}

	fileName := file.FileName
	if fileName == "" {
		fileName = "file"
	}

	part, err := writer.CreateFormFile(fileField, fileName)
	if err != nil {
		return err
	}

	if _, err := io.Copy(part, file.Reader); err != nil {
		return err
	}

	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.methodURL(method), &body)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	return decodeAPIResponse(data, out)
}

func mediaFields(chatID int64, caption string, replyToMessageID int64, parseMode string) map[string]string {
	fields := map[string]string{
		"chat_id": strconv.FormatInt(chatID, 10),
	}

	if caption != "" {
		fields["caption"] = caption
	}
	if replyToMessageID != 0 {
		fields["reply_to_message_id"] = strconv.FormatInt(replyToMessageID, 10)
	}
	if parseMode != "" {
		fields["parse_mode"] = parseMode
	}

	return fields
}

func (c *Client) SendPhoto(ctx context.Context, req SendPhotoRequest) (*Message, error) {
	var msg Message

	err := c.postMultipart(
		ctx,
		"sendPhoto",
		mediaFields(req.ChatID, req.Caption, req.ReplyToMessageID, req.ParseMode),
		"photo",
		req.Photo,
		&msg,
	)
	if err != nil {
		return nil, err
	}

	return &msg, nil
}

func (c *Client) SendVideo(ctx context.Context, req SendVideoRequest) (*Message, error) {
	var msg Message

	err := c.postMultipart(
		ctx,
		"sendVideo",
		mediaFields(req.ChatID, req.Caption, req.ReplyToMessageID, req.ParseMode),
		"video",
		req.Video,
		&msg,
	)
	if err != nil {
		return nil, err
	}

	return &msg, nil
}

func (c *Client) SendDocument(ctx context.Context, req SendDocumentRequest) (*Message, error) {
	var msg Message

	err := c.postMultipart(
		ctx,
		"sendDocument",
		mediaFields(req.ChatID, req.Caption, req.ReplyToMessageID, req.ParseMode),
		"document",
		req.Document,
		&msg,
	)
	if err != nil {
		return nil, err
	}

	return &msg, nil
}

func (c *Client) SendAudio(ctx context.Context, req SendAudioRequest) (*Message, error) {
	var msg Message

	err := c.postMultipart(
		ctx,
		"sendAudio",
		mediaFields(req.ChatID, req.Caption, req.ReplyToMessageID, req.ParseMode),
		"audio",
		req.Audio,
		&msg,
	)
	if err != nil {
		return nil, err
	}

	return &msg, nil
}

func (c *Client) GetFileURL(fileID string) string {
	return fmt.Sprintf("%s/file/bot%s/%s", c.BaseURL, c.Token, fileID)
}

func (c *Client) GetFile(ctx context.Context, fileID string) ([]byte, error) {
	if fileID == "" {
		return nil, fmt.Errorf("file_id is required")
	}

	url := fmt.Sprintf("%s/file/bot%s/%s", c.BaseURL, c.Token, fileID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, http.NoBody)
	if err != nil {
		return nil, err
	}

	response, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("response status code not ok: %v", response.StatusCode)
	}

	return io.ReadAll(response.Body)
}

// GetUpdates fetches updates using long polling.
// Pass offset = last processed update_id + 1 to avoid duplicates.
func (c *Client) GetUpdates(ctx context.Context, opts GetUpdatesOptions) ([]Update, error) {
	form := url.Values{}

	if opts.Offset != 0 {
		form.Set("offset", strconv.FormatInt(opts.Offset, 10))
	}
	if opts.Limit != 0 {
		form.Set("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Timeout != 0 {
		form.Set("timeout", strconv.Itoa(opts.Timeout))
	}

	var updates []Update
	err := c.postForm(ctx, "getUpdates", form, &updates)
	return updates, err
}

func (c *Client) SendMessage(ctx context.Context, req SendMessageRequest) (*Message, error) {
	form := url.Values{}
	form.Set("chat_id", strconv.FormatInt(req.ChatID, 10))
	form.Set("text", req.Text)

	if req.ReplyToMessageID != 0 {
		form.Set("reply_to_message_id", strconv.FormatInt(req.ReplyToMessageID, 10))
	}
	if req.ParseMode != "" {
		form.Set("parse_mode", req.ParseMode)
	}

	var msg Message
	err := c.postForm(ctx, "sendMessage", form, &msg)
	if err != nil {
		return nil, err
	}

	return &msg, nil
}

func (c *Client) SendChatAction(ctx context.Context, req SendChatActionRequest) error {
	if !req.Action.Valid() {
		return fmt.Errorf("invalid chat action: %q", req.Action)
	}

	form := url.Values{}
	form.Set("chat_id", strconv.FormatInt(req.ChatID, 10))
	form.Set("action", string(req.Action))

	return c.postForm(ctx, "sendChatAction", form, nil)
}

// Poll continuously calls getUpdates and advances offset automatically.
// Your handler is called once per update.
func (c *Client) Poll(ctx context.Context, opts GetUpdatesOptions, handler func(Update)) error {
	if opts.Timeout == 0 {
		opts.Timeout = 30
	}
	if opts.Limit == 0 {
		opts.Limit = 100
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		updates, err := c.GetUpdates(ctx, opts)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}

		for _, update := range updates {
			if opts.Offset > 0 {
				handler(update)
			}

			if update.UpdateID >= opts.Offset {
				opts.Offset = update.UpdateID + 1
			}
		}
	}
}

func (c *Client) SendPhotoFile(ctx context.Context, chatID int64, path string, caption string) (*Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return c.SendPhoto(ctx, SendPhotoRequest{
		ChatID:  chatID,
		Photo:   InputFileReader(file, filepath.Base(path)),
		Caption: caption,
	})
}

func (c *Client) SendVideoFile(ctx context.Context, chatID int64, path string, caption string) (*Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return c.SendVideo(ctx, SendVideoRequest{
		ChatID:  chatID,
		Video:   InputFileReader(file, filepath.Base(path)),
		Caption: caption,
	})
}

func (c *Client) SendDocumentFile(ctx context.Context, chatID int64, path string, caption string) (*Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return c.SendDocument(ctx, SendDocumentRequest{
		ChatID:   chatID,
		Document: InputFileReader(file, filepath.Base(path)),
		Caption:  caption,
	})
}

func (c *Client) SendAudioFile(ctx context.Context, chatID int64, path string, caption string) (*Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return c.SendAudio(ctx, SendAudioRequest{
		ChatID:  chatID,
		Audio:   InputFileReader(file, filepath.Base(path)),
		Caption: caption,
	})
}

func decodeAPIResponse(data []byte, out any) error {
	var apiResp Response[json.RawMessage]
	if err := json.Unmarshal(data, &apiResp); err != nil {
		return fmt.Errorf("decode response: %w: %s", err, string(data))
	}

	if !apiResp.OK {
		return APIError{
			Code:        apiResp.ErrorCode,
			Description: apiResp.Description,
		}
	}

	if out == nil {
		return nil
	}

	if err := json.Unmarshal(apiResp.Result, out); err != nil {
		return fmt.Errorf("decode result: %w: %s", err, string(apiResp.Result))
	}

	return nil
}
