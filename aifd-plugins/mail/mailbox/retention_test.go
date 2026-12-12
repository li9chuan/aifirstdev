package mailbox

import (
	"context"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	mail "github.com/li9chuan/aifirstdev/aifd-plugins/mail"
	"github.com/li9chuan/aifirstdev/aifd-plugins/mail/generated/mailpb"
	"github.com/li9chuan/aifirstdev/aifd-plugins/mail/internal/redistest"
	rdb "github.com/li9chuan/aifirstdev/aifd-rdb"
	redis "github.com/redis/go-redis/v9"
)

func retentionDB(t *testing.T, addr string) (*redis.Client, *rdb.DB) {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
	t.Cleanup(func() { c.Close() })
	db, err := rdb.NewRedisDB(c, rdb.WithSaveDelay(time.Hour, time.Hour), rdb.WithSaveStayMin(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return c, db
}

func TestMailboxTTLOnlyDeliveriesRenew(t *testing.T) {
	ctx := context.Background()
	s := miniredis.RunT(t)
	c, db := retentionDB(t, s.Addr())
	const ttl = 72 * time.Hour
	now := time.Unix(1800000000, 0)
	opts := Options{DB: db, MailboxTTL: ttl, IDGenerator: &sequence{}, Clock: mail.ClockFunc(func() time.Time { return now })}
	m := newTestManager(t, opts)
	key := m.userKey(7)
	check := func(want time.Duration) {
		t.Helper()
		if err := db.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if got := c.TTL(ctx, key).Val(); got != want {
			t.Fatalf("TTL = %s, want %s", got, want)
		}
	}
	advance := func(d time.Duration) { now = now.Add(d); s.FastForward(d) }
	req := testRequest()
	req.SaveDays = 90
	first, err := m.AddPersonal(ctx, 7, req)
	if err != nil {
		t.Fatal(err)
	}
	// Marking read before the first flush coalesces the mail's HSET.
	if ids, err := m.MarkRead(ctx, 7, nil, []int64{first.MailId}); err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	check(ttl)
	advance(time.Hour)
	if got, ok, err := m.Get(ctx, 7, nil, first.MailId); err != nil || !ok || !got.Read {
		t.Fatal(got, ok, err)
	}
	check(ttl - time.Hour)
	second, err := m.AddPersonal(ctx, 7, req)
	if err != nil {
		t.Fatal(err)
	}
	check(ttl)
	advance(24 * time.Hour)
	if _, err := m.MarkRead(ctx, 7, nil, []int64{second.MailId}); err != nil {
		t.Fatal(err)
	}
	if deleted, err := m.DeleteRead(ctx, 7, nil, []int64{second.MailId}); err != nil || len(deleted) != 1 {
		t.Fatal(deleted, err)
	}
	check(48 * time.Hour)
	if err := m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	opts.MailboxTTL = 2 * ttl // Changing the policy must not renew the old box on restart.
	m = newTestManager(t, opts)
	if list, err := m.List(ctx, 7, nil, 0, 10); err != nil || len(list) != 1 || list[0].MailId != first.MailId {
		t.Fatal(list, err)
	}
	check(48 * time.Hour)
	advance(48 * time.Hour)
	check(-2)
	if list, err := m.List(ctx, 7, nil, 0, 10); err != nil || len(list) != 0 {
		t.Fatal("expired cached inbox", list, err)
	}
	if _, err := m.AddPersonal(ctx, 7, req); err != nil {
		t.Fatal(err)
	}
	check(2 * ttl)
	if c.HExists(ctx, key, "1").Val() {
		t.Fatal("expired body came back")
	}
}

func TestMailboxTTLSharedProgressSurvives(t *testing.T) {
	ctx := context.Background()
	s := miniredis.RunT(t)
	c, db := retentionDB(t, s.Addr())
	opts := Options{DB: db, MailboxTTL: time.Hour, IDGenerator: &sequence{}}
	m := newTestManager(t, opts)
	for _, kind := range []mailpb.MailType{mailpb.MailType_MAIL_TYPE_GLOBAL, mailpb.MailType_MAIL_TYPE_GROUP} {
		req := testRequest()
		req.Type = kind
		if kind == mailpb.MailType_MAIL_TYPE_GROUP {
			req.GroupKey = "team"
		}
		if _, err := m.PublishShared(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	for _, groups := range [][]string{nil, {"team"}} {
		if err := m.SyncShared(ctx, 7, groups); err != nil {
			t.Fatal(err)
		}
		if err := db.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if c.TTL(ctx, m.userKey(7)).Val() != time.Hour || c.TTL(ctx, m.metaKey(7)).Val() != -1 || c.TTL(ctx, m.sharedKey()).Val() != -1 {
			t.Fatal("retention applied to wrong hash or missing")
		}
		s.FastForward(10 * time.Minute)
		if err := m.SyncShared(ctx, 7, groups); err != nil {
			t.Fatal(err)
		}
		if err := db.Flush(ctx); err != nil || c.TTL(ctx, m.userKey(7)).Val() != 50*time.Minute {
			t.Fatal("already imported mail extended retention", err)
		}
	}
	if err := m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	s.FastForward(time.Hour)
	m = newTestManager(t, opts)
	if got, err := m.List(ctx, 7, []string{"team"}, 0, 20); err != nil || len(got) != 0 {
		t.Fatal("expired shared copies redelivered", got, err)
	}
}

func TestMailboxTTLDefaultAndDisable(t *testing.T) {
	ctx := context.Background()
	s := miniredis.RunT(t)
	c, db := retentionDB(t, s.Addr())
	gen := &sequence{}
	if _, err := NewManager(Options{DB: db, IDGenerator: gen, MailboxTTL: -time.Second}); err == nil {
		t.Fatal("negative mailbox TTL accepted")
	}
	for _, ttl := range []time.Duration{0, time.Hour, 0} {
		m := newTestManager(t, Options{DB: db, MailboxTTL: ttl, IDGenerator: gen})
		if _, err := m.AddPersonal(ctx, 7, testRequest()); err != nil {
			t.Fatal(err)
		}
		if err := m.Close(ctx); err != nil {
			t.Fatal(err)
		}
		key := m.userKey(7)
		if ttl == 0 {
			if c.TTL(ctx, key).Val() != -1 || c.HExists(ctx, key, deliveryField).Val() {
				t.Fatal("disabled TTL left expiry state")
			}
		} else if c.TTL(ctx, key).Val() != ttl {
			t.Fatal("new delivery failed to adopt an existing box")
		}
	}
}

func TestMailboxTTLClaimCompletesInNewInbox(t *testing.T) {
	ctx := context.Background()
	s := miniredis.RunT(t)
	c, db := retentionDB(t, s.Addr())
	now := time.Unix(1800000000, 0)
	started, resume := make(chan struct{}), make(chan struct{})
	m := newTestManager(t, Options{DB: db, MailboxTTL: time.Hour, Clock: mail.ClockFunc(func() time.Time { return now }),
		Awarder: mail.AwarderFunc(func(context.Context, int64, *mailpb.MailData) error {
			close(started)
			<-resume
			return nil
		})})
	req := testRequest()
	req.Base.ItemList = []*mailpb.MailItem{{Tid: 1, Num: 1}}
	first, err := m.AddPersonal(ctx, 7, req)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		result, err := m.Claim(ctx, 7, nil, []int64{first.MailId})
		if err == nil && len(result.MailIDs) != 1 {
			t.Errorf("missing award result: %v", result)
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatal("award never started", err)
	}
	now = now.Add(2 * time.Hour)
	next, err := m.AddPersonal(ctx, 7, testRequest())
	close(resume)
	claimErr := <-done
	if err != nil || claimErr != nil {
		t.Fatal(err, claimErr)
	}
	if err := db.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := m.List(ctx, 7, nil, 0, 10)
	if err != nil || len(got) != 1 || got[0].MailId != next.MailId || c.HExists(ctx, m.userKey(7), "1").Val() {
		t.Fatal("late award restored expired mail", got, err)
	}
}

func TestRealRedisMailboxTTL(t *testing.T) {
	ctx := context.Background()
	server := redistest.Start(t)
	c, db := retentionDB(t, server.Addr)
	m := newTestManager(t, Options{DB: db, MailboxTTL: 72 * time.Hour,
		Awarder: mail.AwarderFunc(func(context.Context, int64, *mailpb.MailData) error { return nil })})
	req := testRequest()
	req.Base.ItemList = []*mailpb.MailItem{{Tid: 1, Num: 1}}
	item, err := m.AddPersonal(ctx, 7, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	key := m.userKey(7)
	if ttl := c.TTL(ctx, key).Val(); ttl > 72*time.Hour || ttl < 72*time.Hour-time.Minute {
		t.Fatalf("unexpected initial TTL %v", ttl)
	}
	if err := c.Expire(ctx, key, time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	before := c.PExpireTime(ctx, key).Val()
	if result, err := m.Claim(ctx, 7, nil, []int64{item.MailId}); err != nil || len(result.MailIDs) != 1 {
		t.Fatal(result, err)
	}
	if err := db.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if after := c.PExpireTime(ctx, key).Val(); before <= 0 || after != before {
		t.Fatalf("claim changed expiry: %v -> %v", before, after)
	}
	t.Logf("remaining TTL after claim %v; deadline unchanged", c.TTL(ctx, key).Val())
}
