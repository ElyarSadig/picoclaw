package bale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Client struct {
	Token      string
	BaseURL    string
	httpClient *http.Client
	Username   string
}

func NewClient(baseURL string, token string) *Client {
	if baseURL == "" {
		baseURL = "https://tapi.bale.ai"
	}
	return &Client{
		Token:   token,
		BaseURL: baseURL,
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
