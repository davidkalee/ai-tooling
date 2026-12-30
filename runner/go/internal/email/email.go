// Package email sends reports through Amazon SES.
package email

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/yuin/goldmark"
)

// API is the one SES operation a Sender needs.
type API interface {
	SendEmail(context.Context, *sesv2.SendEmailInput, ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// Sender sends every email from one address to the same people. Both are fixed
// when the program starts, so neither a request nor the model can choose who
// gets a report.
type Sender struct {
	client   API
	from     string
	to       []string
	markdown goldmark.Markdown
}

// NewSender checks the addresses. to may list several, separated by commas. Only
// links that start with trustedURL can be clicked in the emails.
func NewSender(client API, from, to, trustedURL string) (*Sender, error) {
	if from == "" || to == "" {
		return nil, errors.New("both the sender and the recipient must be set")
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("sender address: %w", err)
	}
	recipients, err := mail.ParseAddressList(to)
	if err != nil {
		return nil, fmt.Errorf("recipient addresses: %w", err)
	}
	s := &Sender{client: client, from: sender.String(), markdown: newMarkdown(trustedURL)}
	for _, recipient := range recipients {
		s.to = append(s.to, recipient.String())
	}
	return s, nil
}

// Send emails a Markdown report as HTML, with the Markdown itself as the plain
// text version.
func (s *Sender) Send(ctx context.Context, subject, report string) error {
	html, err := render(s.markdown, report)
	if err != nil {
		return fmt.Errorf("render email: %w", err)
	}
	output, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(s.from),
		Destination:      &types.Destination{ToAddresses: s.to},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: content(subject),
			Body:    &types.Body{Html: content(html), Text: content(report)},
		}},
	})
	if err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	// The ID finds the message in SES's own records. No addresses in the logs.
	slog.Info("email sent", "message_id", aws.ToString(output.MessageId), "recipients", len(s.to))
	return nil
}

func content(text string) *types.Content {
	return &types.Content{Data: aws.String(text), Charset: aws.String("UTF-8")}
}
