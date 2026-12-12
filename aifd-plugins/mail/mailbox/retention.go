package mailbox

import (
	"context"
	"fmt"
	"time"

	"github.com/li9chuan/aifirstdev/aifd-plugins/mail/generated/mailpb"
	rdb "github.com/li9chuan/aifirstdev/aifd-rdb"
)

// RDB merges queued writes by (hash, field). Keeping the TTL on a dedicated
// field prevents an immediate read/claim from replacing a pending renewal.
// The hash has a single protobuf codec. The two time fields describe this
// delivery (including a late shared copy) and the cache lifetime it started.
const deliveryField = "_delivery"

func (m *Manager) bindDelivery(uid int64, stamp *mailpb.MailData) (*mailEntry, error) {
	var opts []rdb.Option
	if m.MailboxTTL > 0 {
		opts = append(opts, rdb.WithTTL(m.MailboxTTL))
	}
	entry := new(mailEntry)
	if err := entry.BindDB(m.DB, m.userKey(uid), deliveryField, stamp, opts...); err != nil {
		return nil, err
	}
	return entry, nil
}

// restoreDelivery never renews a key on load. Old boxes without a marker
// opt in on their next delivery. Disabling TTL retires the marker as well.
func (m *Manager) restoreDelivery(ctx context.Context, uid int64, box *mailboxEntry, values map[string]*mailpb.MailData) error {
	stamp, ok := values[deliveryField]
	if !ok {
		return nil
	}
	delete(values, deliveryField)
	if stamp.GetMailId() != 0 || stamp.GetBase() != nil || stamp.GetEndTimeUnix() < stamp.GetSendTimeUnix() || stamp.GetEndTimeUnix() <= 0 {
		return fmt.Errorf("mailbox %d has an invalid delivery timestamp", uid)
	}
	entry, err := m.bindDelivery(uid, stamp)
	if err != nil {
		return err
	}
	if m.MailboxTTL == 0 {
		if !entry.Delete(ctx) {
			return fmt.Errorf("mailbox %d delivery timestamp delete rejected", uid)
		}
		return nil
	}
	box.delivery = entry
	// A larger configured TTL must not extend cached mail beyond the existing
	// Redis key's lifetime. The new duration applies at the next delivery.
	box.expiresAt = time.Unix(stamp.EndTimeUnix, 0)
	return nil
}

// deliverLocked admits a new personal mail or a first shared copy. Later
// mutations use the ordinary, non-renewing saver bound to the numeric ID.
func (m *Manager) deliverLocked(ctx context.Context, uid int64, box *mailboxEntry, data *mailpb.MailData) error {
	entry, err := m.bindMail(m.userKey(uid), data)
	if err != nil {
		return err
	}
	var stamp *mailEntry
	now := m.Clock.Now()
	if m.MailboxTTL > 0 {
		if box.expired(now) {
			if err := box.expireLocked(ctx); err != nil {
				return err
			}
		}
		stamp, err = m.bindDelivery(uid, &mailpb.MailData{SendTimeUnix: now.Unix(), EndTimeUnix: now.Add(m.MailboxTTL).Unix()})
		if err != nil {
			return err
		}
	}
	if err := entry.Save(ctx); err != nil {
		return err
	}
	if stamp != nil {
		// A client cancellation after admission must not split the two intents.
		// The service drains accepted operations before the DB closes.
		if err := stamp.Save(context.WithoutCancel(ctx)); err != nil {
			return err
		}
		box.delivery = stamp
		box.expiresAt = now.Add(m.MailboxTTL)
	}
	box.mails[data.GetMailId()] = entry
	return nil
}

func (box *mailboxEntry) expired(now time.Time) bool {
	return box.delivery != nil && !now.Before(box.expiresAt)
}

// A cached mailbox can outlive its backing key. Retire queued writes as well
// as in-memory bodies; the separate shared cursors must survive this cleanup.
func (box *mailboxEntry) expireLocked(ctx context.Context) error {
	for id, entry := range box.mails {
		if !entry.Delete(ctx) {
			return fmt.Errorf("mailbox expiry delete was rejected")
		}
		delete(box.mails, id)
	}
	if !box.delivery.Delete(ctx) {
		return fmt.Errorf("mailbox timestamp delete was rejected")
	}
	box.delivery = nil
	return nil
}
