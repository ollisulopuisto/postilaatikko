package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/mail"
	"slices"
	"strings"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/email"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/sendlaterservice"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// ScheduledThreadMessage is a scheduled reply shown in the thread it answers.
type ScheduledThreadMessage struct {
	Job              scheduledsend.ClientJob `json:"job"`
	ContentAvailable bool                    `json:"contentAvailable"`
	FromName         string                  `json:"fromName"`
	FromEmail        string                  `json:"fromEmail"`
	BodyHTML         string                  `json:"bodyHtml"`
	BodyText         string                  `json:"bodyText"`
	AttachmentCount  int                     `json:"attachmentCount"`
}

// scheduledChanged tells every window that the queue changed. Without a Wails
// runtime (tests, headless) there is no window to tell.
func (a *App) scheduledChanged(err error) {
	if err != nil || a.runtimeEventEmitter == nil && (a.ctx == nil || a.ctx.Value("events") == nil) {
		return
	}
	a.emitRuntimeEvent("scheduled:changed")
}

func bareMessageID(id string) string { return strings.Trim(strings.TrimSpace(id), "<>") }

// GetScheduledInThread lists the messages waiting in the mailbox service's
// queue that answer any of the given Message-IDs, in sending order. Messages
// scheduled through the older Studio channel are not included: it does not
// tell which thread they belong to.
func (a *App) GetScheduledInThread(accountID string, messageIDs []string) ([]ScheduledThreadMessage, error) {
	result := []ScheduledThreadMessage{}
	thread := map[string]bool{}
	for _, id := range messageIDs {
		if id = bareMessageID(id); id != "" {
			thread[id] = true
		}
	}
	if len(thread) == 0 || !a.sendLaterViaService() {
		return result, nil
	}
	jobs, err := a.mailboxService.listScheduledSends(a.ctx)
	if err != nil {
		return nil, err
	}
	api, err := a.mailboxService.manager()
	if err != nil {
		return nil, err
	}
	for _, status := range jobs {
		if status.AccountID != accountID || !slices.ContainsFunc(status.ReplyTo, func(id string) bool { return thread[id] }) {
			continue
		}
		item := ScheduledThreadMessage{Job: sendlaterservice.JobFromStatus(status), FromEmail: status.From}
		message, err := scheduledCompose(a.ctx, api, status.ID)
		if err != nil {
			// The time and the way to the message still matter without its text.
			log := logging.WithComponent("app")
			log.Warn().Err(err).Str("jobID", status.ID).Msg("Could not read a scheduled message")
		} else {
			item.ContentAvailable = true
			item.FromName, item.FromEmail = message.From.Name, message.From.Address
			item.BodyHTML, item.BodyText = message.HTMLBody, message.TextBody
			for _, attachment := range message.Attachments {
				if !attachment.Inline {
					item.AttachmentCount++
				}
			}
		}
		result = append(result, item)
	}
	slices.SortStableFunc(result, func(x, y ScheduledThreadMessage) int { return x.Job.DueAt.Compare(y.Job.DueAt) })
	return result, nil
}

// EditScheduledMessage turns a scheduled message back into a draft and returns
// the draft's ID. The draft is saved first: the queue holds the only copy, and
// cancelling erases it.
func (a *App) EditScheduledMessage(id string) (string, error) {
	if !a.sendLaterViaService() && !a.remoteServiceMode {
		return "", errors.New("only messages scheduled through the mailbox service can be edited")
	}
	api, err := a.mailboxService.manager()
	if err != nil {
		return "", err
	}
	status, err := api.GetScheduledSend(a.ctx, id)
	if err != nil {
		return "", err
	}
	if status.Repeat != "" {
		return "", errors.New("a repeating message cannot be edited; cancel the series and write a new one")
	}
	content, err := api.GetScheduledSendContent(a.ctx, id)
	if err != nil {
		return "", err
	}
	draftID, _, err := a.scheduledToDraft(api, id, content)
	if err != nil {
		return "", err
	}
	a.scheduledChanged(nil)
	return draftID, nil
}

// errDraftNotSaved means the message is still scheduled: nothing was changed.
var errDraftNotSaved = errors.New("the message is still scheduled; its draft could not be saved")

// scheduledToDraft saves a scheduled message as a draft and only then takes it
// off the queue, which holds the only copy.
func (a *App) scheduledToDraft(api sendlaterservice.Manager, id string, content *v1.ScheduledSendContent) (string, scheduledsend.ClientJob, error) {
	var none scheduledsend.ClientJob
	message, err := composeFromScheduled(content)
	if err != nil {
		return "", none, fmt.Errorf("%w: %w", errDraftNotSaved, err)
	}
	if identities, err := a.GetIdentities(content.AccountID); err == nil {
		for _, identity := range identities {
			if strings.EqualFold(identity.Email, message.From.Address) {
				message.IdentityID = identity.ID
				break
			}
		}
	}
	saved, err := a.SaveDraft(content.AccountID, *message, "")
	if err != nil {
		return "", none, fmt.Errorf("%w: %w", errDraftNotSaved, err)
	}
	job, err := sendlaterservice.Cancel(a.ctx, api, id)
	if err != nil {
		// Only a clear refusal means the queue still has the message. After a
		// lost answer it may be cancelled, and this draft the only copy.
		var refused *automationclient.APIError
		if !errors.As(err, &refused) && !sendlaterservice.IsRefusal(err) {
			return "", none, fmt.Errorf("could not confirm that the scheduled message was stopped; its text is in Drafts: %w", err)
		}
		if deleteErr := a.removeSavedDraft(a.ctx, content.AccountID, saved.Draft); deleteErr != nil {
			log := logging.WithComponent("app")
			log.Warn().Err(deleteErr).Msg("Could not remove the draft of a message that is still scheduled")
		}
		return "", none, err
	}
	return saved.Draft.ID, job, nil
}

// cancelKeepingText stops a scheduled message and keeps it as a draft. When the
// text cannot be kept the message stays scheduled and the result says so; the
// user may then stop it anyway with "cancel_discard".
func (a *App) cancelKeepingText(ctx context.Context, api sendlaterservice.Manager, id string) (ScheduleResult, error) {
	var result ScheduleResult
	content, err := api.GetScheduledSendContent(ctx, id)
	if err == nil {
		_, result.Job, err = a.scheduledToDraft(api, id, content)
		if errors.Is(err, errDraftNotSaved) {
			return ScheduleResult{Error: err.Error(), TextAtRisk: true}, nil
		}
		return result, err
	}
	var api404 *automationclient.APIError
	if errors.As(err, &api404) && api404.StatusCode == http.StatusNotFound {
		// Not pending any more: there is no text, and the answer says why.
		result.Job, err = sendlaterservice.Cancel(ctx, api, id)
		return result, err
	}
	return ScheduleResult{Error: err.Error(), TextAtRisk: true}, nil
}

func (a *App) removeSavedDraft(ctx context.Context, accountID string, saved *draft.Draft) error {
	if a.remoteServiceMode {
		return a.DeleteComposerDraft(accountID, saved.ID, saved.StorageVersion)
	}
	return a.deleteScheduledServiceDraft(ctx, accountID, saved.ID)
}

func scheduledCompose(ctx context.Context, api sendlaterservice.Manager, id string) (*smtp.ComposeMessage, error) {
	content, err := api.GetScheduledSendContent(ctx, id)
	if err != nil {
		return nil, err
	}
	return composeFromScheduled(content)
}

// composeFromScheduled reads a queued message back into the composer's form.
func composeFromScheduled(content *v1.ScheduledSendContent) (*smtp.ComposeMessage, error) {
	defer clear(content.RFC822)
	parsed, err := mail.ReadMessage(bytes.NewReader(content.RFC822))
	if err != nil {
		return nil, fmt.Errorf("read scheduled message: %w", err)
	}
	header := parsed.Header
	message := &smtp.ComposeMessage{From: smtp.Address{Address: content.From}, InReplyTo: header.Get("In-Reply-To"), References: strings.Fields(header.Get("References"))}
	if from, err := header.AddressList("From"); err == nil && len(from) == 1 {
		message.From = smtp.Address{Name: from[0].Name, Address: from[0].Address}
	}
	if message.Subject, err = new(mime.WordDecoder).DecodeHeader(header.Get("Subject")); err != nil {
		message.Subject = header.Get("Subject")
	}
	if message.InReplyTo != "" {
		message.ReplyMode = "reply"
	}
	visible := map[string]bool{}
	addresses := func(field string) []smtp.Address {
		list, _ := header.AddressList(field)
		result := make([]smtp.Address, 0, len(list))
		for _, item := range list {
			visible[strings.ToLower(item.Address)] = true
			result = append(result, smtp.Address{Name: item.Name, Address: item.Address})
		}
		return result
	}
	message.To, message.Cc = addresses("To"), addresses("Cc")
	// The queue strips the Bcc header; whoever is only on the envelope was Bcc.
	for _, recipient := range content.To {
		if !visible[strings.ToLower(recipient)] {
			message.Bcc = append(message.Bcc, smtp.Address{Address: recipient})
		}
	}
	message.HTMLBody, message.TextBody = sync.NewEngine(nil, nil, nil, nil, nil).ParseRawBody(content.RFC822)
	files, err := email.NewAttachmentExtractor().ExtractAttachments("", content.RFC822)
	if err != nil {
		return nil, fmt.Errorf("read scheduled attachments: %w", err)
	}
	for _, file := range files {
		message.Attachments = append(message.Attachments, smtp.Attachment{
			Filename: file.Attachment.Filename, ContentType: file.Attachment.ContentType, Content: bytes.Clone(file.Content),
			ContentID: file.Attachment.ContentID, Inline: file.Attachment.IsInline,
		})
	}
	return message, nil
}
