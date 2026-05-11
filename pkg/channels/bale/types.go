package bale

import "fmt"

type ChatAction string

func (a ChatAction) Valid() bool {
	switch a {
	case ChatActionTyping,
		ChatActionUploadPhoto,
		ChatActionRecordVideo,
		ChatActionUploadVideo,
		ChatActionRecordVoice,
		ChatActionUploadVoice,
		ChatActionChooseSticker:
		return true
	default:
		return false
	}
}

const (
	ChatActionTyping        ChatAction = "typing"
	ChatActionUploadPhoto   ChatAction = "upload_photo"
	ChatActionRecordVideo   ChatAction = "record_video"
	ChatActionUploadVideo   ChatAction = "upload_video"
	ChatActionRecordVoice   ChatAction = "record_voice"
	ChatActionUploadVoice   ChatAction = "upload_voice"
	ChatActionChooseSticker ChatAction = "choose_sticker"
)

type SendChatActionRequest struct {
	ChatID int64
	Action ChatAction
}

type GetUpdatesOptions struct {
	Offset  int64 `json:"offset,omitempty"`
	Limit   int   `json:"limit,omitempty"`
	Timeout int   `json:"timeout,omitempty"`
}

type Update struct {
	UpdateID         int64             `json:"update_id"`
	Message          *Message          `json:"message,omitempty"`
	EditedMessage    *Message          `json:"edited_message,omitempty"`
	CallbackQuery    *CallbackQuery    `json:"callback_query,omitempty"`
	PreCheckoutQuery *PreCheckoutQuery `json:"pre_checkout_query,omitempty"`
}

type User struct {
	ID           int64  `json:"id"`
	IsBot        bool   `json:"is_bot"`
	FirstName    string `json:"first_name,omitempty"`
	LastName     string `json:"last_name,omitempty"`
	Username     string `json:"username,omitempty"`
	LanguageCode string `json:"language_code,omitempty"`
}

type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title,omitempty"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
}

type Message struct {
	MessageID      int64     `json:"message_id"`
	From           *User     `json:"from,omitempty"`
	Date           int64     `json:"date"`
	Chat           Chat      `json:"chat"`
	Text           string    `json:"text,omitempty"`
	ReplyToMessage *Message  `json:"reply_to_message,omitempty"`
	EditDate       int64     `json:"edit_date,omitempty"`
	Caption        string    `json:"caption,omitempty"`
	Contact        *Contact  `json:"contact,omitempty"`
	Location       *Location `json:"location,omitempty"`
}

type CallbackQuery struct {
	ID              string   `json:"id"`
	From            User     `json:"from"`
	Message         *Message `json:"message,omitempty"`
	Data            string   `json:"data,omitempty"`
	InlineMessageID string   `json:"inline_message_id,omitempty"`
}

type PreCheckoutQuery struct {
	ID               string `json:"id"`
	From             User   `json:"from"`
	Currency         string `json:"currency"`
	TotalAmount      int64  `json:"total_amount"`
	InvoicePayload   string `json:"invoice_payload"`
	ShippingOptionID string `json:"shipping_option_id,omitempty"`
}

type Contact struct {
	PhoneNumber string `json:"phone_number"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name,omitempty"`
	UserID      int64  `json:"user_id,omitempty"`
}

type Location struct {
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

type SendMessageRequest struct {
	ChatID           int64
	Text             string
	ReplyToMessageID int64
	ParseMode        string
}

type Response[T any] struct {
	OK          bool   `json:"ok"`
	Result      T      `json:"result"`
	Description string `json:"description,omitempty"`
	ErrorCode   int    `json:"error_code,omitempty"`
}

type APIError struct {
	Code        int
	Description string
}

func (e APIError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("bale api error %d: %s", e.Code, e.Description)
	}
	return fmt.Sprintf("bale api error: %s", e.Description)
}
