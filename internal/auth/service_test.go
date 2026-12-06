package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/argon2id"
	"github.com/r3labs/sse/v2"
	"github.com/rs/zerolog"
)

const (
	oldPassword = "old-password-1"
	newPassword = "brand-new-pass"
)

var (
	testParams   = &argon2id.Params{Memory: 8 * 1024, Iterations: 1, Parallelism: 2, SaltLength: 16, KeyLength: 32}
	strongParams = &argon2id.Params{Memory: 8 * 1024, Iterations: 2, Parallelism: 2, SaltLength: 16, KeyLength: 32}
)

type fakeUsers struct {
	mu           sync.Mutex
	user         *domain.User
	updates      int
	rehashes     int
	findErr      error
	firstErr     error
	rehashErr    error
	createErr    error
	beforeRehash func()
}

func (f *fakeUsers) GetUserCount(context.Context) (int, error) {
	if f.user == nil {
		return 0, nil
	}
	return 1, nil
}

func (f *fakeUsers) FindByUsername(_ context.Context, username string) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.findErr != nil {
		return nil, f.findErr
	}
	if f.user == nil || f.user.Username != username {
		return nil, nil
	}
	copied := *f.user
	return &copied, nil
}

func (f *fakeUsers) FindFirst(context.Context) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.firstErr != nil {
		return nil, f.firstErr
	}
	if f.user == nil {
		return nil, nil
	}
	copied := *f.user
	return &copied, nil
}

func (f *fakeUsers) UpdatePassword(_ context.Context, id int, hash, stamp string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates++
	f.user.Password = hash
	f.user.Stamp = stamp
	return nil
}

func (f *fakeUsers) RehashPassword(_ context.Context, id int, oldHash, newHash string) (bool, error) {
	if f.beforeRehash != nil {
		f.beforeRehash()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rehashErr != nil {
		return false, f.rehashErr
	}
	if f.user.Password != oldHash {
		return false, nil
	}
	f.rehashes++
	if f.user.Stamp == "" {
		f.user.Stamp = f.user.LegacyPasswordStamp()
	}
	f.user.Password = newHash
	return true, nil
}

func (f *fakeUsers) CreateUser(_ context.Context, user domain.User) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.user = &user
	return nil
}

func (f *fakeUsers) storedHash() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.user.Password
}

type fakeNotifier struct {
	mu     sync.Mutex
	events []domain.NotificationPayload
}

func (n *fakeNotifier) Send(_ domain.NotificationEvent, payload domain.NotificationPayload) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, payload)
}

func (n *fakeNotifier) sent() []domain.NotificationPayload {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]domain.NotificationPayload(nil), n.events...)
}

type bufferLogger struct {
	zerolog.Logger
}

func (l bufferLogger) Log() *zerolog.Event   { return l.Logger.Log() }
func (l bufferLogger) Fatal() *zerolog.Event { return l.Logger.Fatal() }
func (l bufferLogger) Err(err error) *zerolog.Event {
	return l.Logger.Err(err)
}
func (l bufferLogger) Error() *zerolog.Event         { return l.Logger.Error() }
func (l bufferLogger) Warn() *zerolog.Event          { return l.Logger.Warn() }
func (l bufferLogger) Info() *zerolog.Event          { return l.Logger.Info() }
func (l bufferLogger) Trace() *zerolog.Event         { return l.Logger.Trace() }
func (l bufferLogger) Debug() *zerolog.Event         { return l.Logger.Debug() }
func (l bufferLogger) With() zerolog.Context         { return l.Logger.With() }
func (l bufferLogger) RegisterSSEWriter(*sse.Server) {}
func (l bufferLogger) SetLogLevel(string)            {}

type fakeRevoker struct {
	calls  int
	err    error
	onCall func()
}

func (f *fakeRevoker) DeleteAll(context.Context) (int, error) {
	f.calls++
	if f.onCall != nil {
		f.onCall()
	}
	return 0, f.err
}

type fixture struct {
	svc      *service
	users    *fakeUsers
	notifier *fakeNotifier
	revoker  *fakeRevoker
	logs     *bytes.Buffer
}

func newFixture(t *testing.T, withUser bool) *fixture {
	t.Helper()
	return newFixtureWithParams(t, withUser, testParams, testParams)
}

func newFixtureWithParams(t *testing.T, withUser bool, params, legacyParams *argon2id.Params) *fixture {
	t.Helper()

	users := &fakeUsers{}
	if withUser {
		hash, err := argon2id.CreateHash(oldPassword, testParams)
		if err != nil {
			t.Fatalf("hash: %v", err)
		}
		users.user = &domain.User{ID: 1, Username: "admin", Password: hash}
	}

	logs := &bytes.Buffer{}
	notifier := &fakeNotifier{}
	revoker := &fakeRevoker{}

	svc := newService(bufferLogger{zerolog.New(logs)}, users, notifier, revoker, hashSlots, time.Second, params, legacyParams)

	return &fixture{
		svc:      svc,
		users:    users,
		notifier: notifier,
		revoker:  revoker,
		logs:     logs,
	}
}

func saturateHashSlots(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.svc.slots.Acquire(context.Background(), hashSlots); err != nil {
		t.Fatalf("acquire hash slots: %v", err)
	}
}

func matches(t *testing.T, password, hash string) bool {
	t.Helper()
	ok, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	return ok
}

func TestService_ChangePassword(t *testing.T) {
	ctx := context.Background()

	t.Run("stores a hash of the new password and notifies", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword})

		if err != nil {
			t.Fatalf("ChangePassword() error = %v", err)
		}
		if !matches(t, newPassword, f.users.storedHash()) {
			t.Error("stored hash does not verify the new password")
		}
		events := f.notifier.sent()
		if len(events) != 1 || events[0].Event != domain.NotificationEventPasswordChanged {
			t.Errorf("notifications = %+v, want one PASSWORD_CHANGED", events)
		}
	})

	t.Run("rejects a wrong current password and changes nothing", func(t *testing.T) {
		f := newFixture(t, true)
		before := f.users.storedHash()

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: "not-the-password", Next: newPassword})

		if !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("ChangePassword() error = %v, want ErrInvalidCredentials", err)
		}
		if f.users.storedHash() != before || f.users.updates != 0 {
			t.Error("password was updated despite a wrong current password")
		}
		if got := f.notifier.sent(); len(got) != 0 {
			t.Errorf("notifications = %+v, want none", got)
		}
	})

	t.Run("rejects an empty current password", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: "", Next: newPassword})

		if !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("ChangePassword() error = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("rejects a new password that is too short", func(t *testing.T) {
		for _, next := range []string{"", "short", "1234567"} {
			f := newFixture(t, true)

			err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: next})

			if !errors.Is(err, ErrPasswordTooShort) {
				t.Errorf("ChangePassword(%q) error = %v, want ErrPasswordTooShort", next, err)
			}
			if f.users.updates != 0 {
				t.Errorf("ChangePassword(%q) updated the password", next)
			}
		}
	})

	t.Run("counts characters, not bytes, for the minimum length", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: "密码很短"})

		if !errors.Is(err, ErrPasswordTooShort) {
			t.Errorf("ChangePassword() error = %v, want ErrPasswordTooShort for 4 characters (12 bytes)", err)
		}
	})

	t.Run("rejects a new password that is too long", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: strings.Repeat("a", MaxPasswordBytes+1)})

		if !errors.Is(err, ErrPasswordTooLong) {
			t.Errorf("ChangePassword() error = %v, want ErrPasswordTooLong", err)
		}
	})

	t.Run("fails when no user exists", func(t *testing.T) {
		f := newFixture(t, false)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword})

		if !errors.Is(err, ErrNoUser) {
			t.Errorf("ChangePassword() error = %v, want ErrNoUser", err)
		}
	})

	t.Run("gives up when the request is cancelled while waiting to hash", func(t *testing.T) {
		f := newFixture(t, true)
		saturateHashSlots(t, f)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		err := f.svc.ChangePassword(cancelled, PasswordChange{Current: oldPassword, Next: newPassword})

		if !errors.Is(err, context.Canceled) {
			t.Errorf("ChangePassword() error = %v, want context.Canceled", err)
		}
		if f.users.updates != 0 {
			t.Error("password was updated by a cancelled request")
		}
	})

	t.Run("never writes a password or hash to the log", func(t *testing.T) {
		f := newFixture(t, true)
		original := f.users.storedHash()

		_ = f.svc.ChangePassword(ctx, PasswordChange{Current: "wrong-current-pw", Next: newPassword})
		_ = f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword})
		_, _ = f.svc.Login(ctx, "admin", "wrong-login-pw")

		for _, secret := range []string{"wrong-current-pw", oldPassword, newPassword, "wrong-login-pw", original, f.users.storedHash()} {
			if strings.Contains(f.logs.String(), secret) {
				t.Errorf("log output contains secret %q: %s", secret, f.logs.String())
			}
		}
	})
}

func TestService_ChangePasswordRevokingPasskeys(t *testing.T) {
	ctx := context.Background()

	t.Run("removes the passkeys before storing the new password when asked", func(t *testing.T) {
		f := newFixture(t, true)
		hashWhenRevoked := ""
		f.revoker.onCall = func() { hashWhenRevoked = f.users.storedHash() }
		original := f.users.storedHash()

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword, RevokePasskeys: true})

		if err != nil || f.revoker.calls != 1 {
			t.Fatalf("error = %v, revoke calls = %d, want success and one revocation", err, f.revoker.calls)
		}
		if hashWhenRevoked != original || f.users.storedHash() == original {
			t.Error("passkeys must be removed before the password is replaced, and the password must then change")
		}
	})

	t.Run("hashes the new password before removing the passkeys", func(t *testing.T) {
		f := newFixture(t, true)
		f.revoker.onCall = func() { saturateHashSlots(t, f) }
		original := f.users.storedHash()

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword, RevokePasskeys: true})

		if err != nil || f.users.storedHash() == original {
			t.Errorf("error = %v, password changed = %v, want the change to finish once the passkeys are gone", err, f.users.storedHash() != original)
		}
	})

	t.Run("leaves the passkeys alone by default", func(t *testing.T) {
		f := newFixture(t, true)

		if err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword}); err != nil {
			t.Fatal(err)
		}

		if f.revoker.calls != 0 {
			t.Errorf("revoke calls = %d, want 0", f.revoker.calls)
		}
	})

	t.Run("does not touch the passkeys when the current password is wrong", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: "wrong-current-pw", Next: newPassword, RevokePasskeys: true})

		if !errors.Is(err, ErrInvalidCredentials) || f.revoker.calls != 0 {
			t.Errorf("error = %v, revoke calls = %d, want ErrInvalidCredentials and no revocation", err, f.revoker.calls)
		}
	})

	t.Run("keeps the old password when the passkeys cannot be removed", func(t *testing.T) {
		f := newFixture(t, true)
		f.revoker.err = errors.New("database is read-only")
		original := f.users.storedHash()

		err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword, RevokePasskeys: true})

		if err == nil || f.users.storedHash() != original || len(f.notifier.sent()) != 0 {
			t.Errorf("error = %v, hash changed = %v, want a failure with the password untouched", err, f.users.storedHash() != original)
		}
	})
}

func TestService_VerifyCurrentPassword(t *testing.T) {
	ctx := context.Background()

	t.Run("accepts the current password", func(t *testing.T) {
		f := newFixture(t, true)

		if err := f.svc.VerifyCurrentPassword(ctx, oldPassword); err != nil {
			t.Errorf("VerifyCurrentPassword() error = %v", err)
		}
	})

	t.Run("rejects a wrong or empty password", func(t *testing.T) {
		for _, password := range []string{"wrong-password-1", "", strings.Repeat("a", MaxPasswordBytes+1)} {
			f := newFixture(t, true)

			if err := f.svc.VerifyCurrentPassword(ctx, password); !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("VerifyCurrentPassword(%d bytes) error = %v, want ErrInvalidCredentials", len(password), err)
			}
		}
	})

	t.Run("fails when no user exists", func(t *testing.T) {
		f := newFixture(t, false)

		if err := f.svc.VerifyCurrentPassword(ctx, oldPassword); !errors.Is(err, ErrNoUser) {
			t.Errorf("VerifyCurrentPassword() error = %v, want ErrNoUser", err)
		}
	})

	t.Run("does not change the stored password or notify", func(t *testing.T) {
		f := newFixture(t, true)
		before := f.users.storedHash()

		_ = f.svc.VerifyCurrentPassword(ctx, oldPassword)

		if f.users.storedHash() != before || len(f.notifier.sent()) != 0 {
			t.Error("VerifyCurrentPassword changed the password or sent a notification")
		}
	})
}

func TestService_ResetPassword(t *testing.T) {
	ctx := context.Background()

	t.Run("sets the password without knowing the current one", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ResetPassword(ctx, newPassword)

		if err != nil {
			t.Fatalf("ResetPassword() error = %v", err)
		}
		if !matches(t, newPassword, f.users.storedHash()) {
			t.Error("stored hash does not verify the new password")
		}
	})

	t.Run("signs every session out by changing the stamp", func(t *testing.T) {
		f := newFixture(t, true)
		before, _ := f.svc.CurrentPasswordStamp(ctx)

		if err := f.svc.ResetPassword(ctx, newPassword); err != nil {
			t.Fatalf("ResetPassword() error = %v", err)
		}
		after, _ := f.svc.CurrentPasswordStamp(ctx)

		if before == after {
			t.Error("password stamp is unchanged after a reset, want a new stamp")
		}
	})

	t.Run("rejects a password that is too short", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.ResetPassword(ctx, "short")

		if !errors.Is(err, ErrPasswordTooShort) {
			t.Errorf("ResetPassword() error = %v, want ErrPasswordTooShort", err)
		}
	})

	t.Run("fails when no user exists", func(t *testing.T) {
		f := newFixture(t, false)

		err := f.svc.ResetPassword(ctx, newPassword)

		if !errors.Is(err, ErrNoUser) {
			t.Errorf("ResetPassword() error = %v, want ErrNoUser", err)
		}
	})
}

func TestService_CurrentPasswordStamp(t *testing.T) {
	ctx := context.Background()

	t.Run("changes after the password changes", func(t *testing.T) {
		f := newFixture(t, true)
		before, err := f.svc.CurrentPasswordStamp(ctx)
		if err != nil {
			t.Fatalf("CurrentPasswordStamp() error = %v", err)
		}

		if err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword}); err != nil {
			t.Fatalf("ChangePassword() error = %v", err)
		}
		after, err := f.svc.CurrentPasswordStamp(ctx)

		if err != nil || before == "" || before == after {
			t.Errorf("stamps before=%q after=%q err=%v, want two different non-empty stamps", before, after, err)
		}
	})

	t.Run("fails when no user exists", func(t *testing.T) {
		f := newFixture(t, false)

		_, err := f.svc.CurrentPasswordStamp(ctx)

		if !errors.Is(err, ErrNoUser) {
			t.Errorf("CurrentPasswordStamp() error = %v, want ErrNoUser", err)
		}
	})
}

func TestService_NotifyLoginBlocked(t *testing.T) {
	f := newFixture(t, true)

	f.svc.NotifyLoginBlocked("203.0.113.7", 15*time.Minute)

	events := f.notifier.sent()
	if len(events) != 1 || events[0].Event != domain.NotificationEventLoginBlocked {
		t.Fatalf("notifications = %+v, want one LOGIN_BLOCKED", events)
	}
	if block := events[0].LoginBlock; block == nil || block.Address != "203.0.113.7" || block.Duration != 15*time.Minute {
		t.Errorf("login block = %+v, want the blocked address and how long it is blocked", block)
	}
}

func TestService_Login(t *testing.T) {
	ctx := context.Background()

	t.Run("accepts the right password", func(t *testing.T) {
		f := newFixture(t, true)

		if _, err := f.svc.Login(ctx, "admin", oldPassword); err != nil {
			t.Errorf("Login() error = %v", err)
		}
	})

	t.Run("reports bad credentials as ErrInvalidCredentials", func(t *testing.T) {
		tests := []struct{ name, username, password string }{
			{"wrong password", "admin", "wrong-login-pw"},
			{"unknown user", "nobody", oldPassword},
			{"empty username", "", oldPassword},
			{"empty password", "admin", ""},
			{"over-long password", "admin", strings.Repeat("a", MaxPasswordBytes+1)},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				f := newFixture(t, true)

				_, err := f.svc.Login(ctx, tt.username, tt.password)

				if !errors.Is(err, ErrInvalidCredentials) {
					t.Errorf("Login() error = %v, want ErrInvalidCredentials", err)
				}
			})
		}
	})

	t.Run("spends one password check whether or not the username exists", func(t *testing.T) {
		for _, username := range []string{"admin", "nobody"} {
			f := newFixture(t, true)
			calls := 0
			real := f.svc.compareHash
			f.svc.compareHash = func(password, hash string) (bool, error) {
				calls++
				return real(password, hash)
			}

			_, err := f.svc.Login(ctx, username, "wrong-login-pw")

			if calls != 1 || !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("Login(%q) ran %d password checks and returned %v, want 1 and ErrInvalidCredentials", username, calls, err)
			}
		}
	})

	t.Run("falls back to the target cost when the stored hash gives no better hint", func(t *testing.T) {
		tests := []struct {
			name  string
			setup func(f *fixture)
		}{
			{"stored hash already at the target cost", func(f *fixture) {}},
			{"no user yet", func(f *fixture) { f.users.user = nil }},
			{"undecodable stored hash", func(f *fixture) { f.users.user.Password = "not-a-hash" }},
			{"storage failure", func(f *fixture) { f.users.firstErr = errors.New("database is down") }},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				f := newFixtureWithParams(t, true, strongParams, testParams)
				f.users.user.Password = hashWith(t, oldPassword, strongParams)
				tt.setup(f)
				var hashedWith *argon2id.Params
				f.svc.compareHash = func(password, hash string) (bool, error) {
					params, _, _, err := argon2id.DecodeHash(hash)
					hashedWith = params
					return false, err
				}

				_, _ = f.svc.Login(ctx, "nobody", "wrong-login-pw")

				if hashedWith == nil || !hashedWith.SameCost(strongParams) {
					t.Errorf("unknown-user check used %+v, want the target cost", hashedWith)
				}
			})
		}
	})

	t.Run("hashes the dummy with the cost of the stored hash while old hashes remain", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)
		var hashedWith *argon2id.Params
		f.svc.compareHash = func(password, hash string) (bool, error) {
			params, _, _, err := argon2id.DecodeHash(hash)
			hashedWith = params
			return false, err
		}

		_, _ = f.svc.Login(ctx, "nobody", "wrong-login-pw")

		if hashedWith == nil || !hashedWith.SameCost(testParams) {
			t.Errorf("unknown-user check used %+v, want the stored hash's cost %+v", hashedWith, testParams)
		}
	})

	t.Run("reports a busy server the same way for known and unknown usernames", func(t *testing.T) {
		for _, username := range []string{"admin", "nobody"} {
			f := newFixture(t, true)
			f.svc.slotWait = 10 * time.Millisecond
			saturateHashSlots(t, f)

			_, err := f.svc.Login(ctx, username, "wrong-login-pw")

			if !errors.Is(err, ErrBusy) {
				t.Errorf("Login(%q) error = %v, want ErrBusy", username, err)
			}
		}
	})

	t.Run("does not report a storage failure as bad credentials", func(t *testing.T) {
		f := newFixture(t, true)
		f.users.findErr = errors.New("database is down")

		_, err := f.svc.Login(ctx, "admin", oldPassword)

		if err == nil || errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Login() error = %v, want a non-credential error", err)
		}
	})

	t.Run("reports ErrBusy instead of queuing without limit", func(t *testing.T) {
		f := newFixture(t, true)
		f.svc.slotWait = 10 * time.Millisecond
		saturateHashSlots(t, f)

		_, err := f.svc.Login(ctx, "admin", oldPassword)

		if !errors.Is(err, ErrBusy) {
			t.Errorf("Login() error = %v, want ErrBusy", err)
		}
	})
}

func TestService_CreateUser(t *testing.T) {
	ctx := context.Background()

	t.Run("stores a hash for a valid password", func(t *testing.T) {
		f := newFixture(t, false)

		err := f.svc.CreateUser(ctx, "admin", newPassword)

		if err != nil || !matches(t, newPassword, f.users.storedHash()) {
			t.Errorf("CreateUser() error = %v, want a stored hash of the password", err)
		}
	})

	t.Run("applies the same password policy as a change", func(t *testing.T) {
		tests := []struct {
			name     string
			password string
			want     error
		}{
			{"too short", "short", ErrPasswordTooShort},
			{"too long", strings.Repeat("a", MaxPasswordBytes+1), ErrPasswordTooLong},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				f := newFixture(t, false)

				err := f.svc.CreateUser(ctx, "admin", tt.password)

				if !errors.Is(err, tt.want) || f.users.user != nil {
					t.Errorf("CreateUser() error = %v, user stored = %v, want %v and no user", err, f.users.user != nil, tt.want)
				}
			})
		}
	})

	t.Run("reports an existing user", func(t *testing.T) {
		f := newFixture(t, true)

		err := f.svc.CreateUser(ctx, "second", newPassword)

		if !errors.Is(err, domain.ErrUserExists) {
			t.Errorf("CreateUser() error = %v, want %v", err, domain.ErrUserExists)
		}
	})

	t.Run("reports a user stored by a concurrent request", func(t *testing.T) {
		f := newFixture(t, false)
		f.users.createErr = domain.ErrUserExists

		err := f.svc.CreateUser(ctx, "second", newPassword)

		if !errors.Is(err, domain.ErrUserExists) {
			t.Errorf("CreateUser() error = %v, want %v", err, domain.ErrUserExists)
		}
		if strings.Contains(f.logs.String(), `"level":"error"`) {
			t.Errorf("logs = %s, want no error entry for a lost onboarding race", f.logs.String())
		}
	})

	t.Run("keeps the cause of a storage failure", func(t *testing.T) {
		f := newFixture(t, false)
		storageDown := errors.New("connection refused")
		f.users.createErr = storageDown

		err := f.svc.CreateUser(ctx, "admin", newPassword)

		if !errors.Is(err, storageDown) || errors.Is(err, domain.ErrUserExists) {
			t.Errorf("CreateUser() error = %v, want it to wrap %v", err, storageDown)
		}
	})

	t.Run("names empty credentials", func(t *testing.T) {
		f := newFixture(t, false)

		err := f.svc.CreateUser(ctx, "", newPassword)

		if !errors.Is(err, ErrEmptyCredentials) {
			t.Errorf("CreateUser() error = %v, want %v", err, ErrEmptyCredentials)
		}
	})
}

func TestPolicyMessage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
		ok   bool
	}{
		{"too short", ErrPasswordTooShort, "Password must be at least 8 characters", true},
		{"too long", ErrPasswordTooLong, "Password must be at most 1024 bytes", true},
		{"wrapped", fmt.Errorf("ctx: %w", ErrPasswordTooShort), "Password must be at least 8 characters", true},
		{"unrelated", errors.New("boom"), "", false},
		{"nil", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PolicyMessage(tt.err)

			if got != tt.want || ok != tt.ok {
				t.Errorf("PolicyMessage() = %q, %v, want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestNewService_defaultsToTheRFC9106Profile(t *testing.T) {
	s := NewService(bufferLogger{zerolog.New(&bytes.Buffer{})}, &fakeUsers{}, &fakeNotifier{}, &fakeRevoker{}).(*service)

	if s.params != argon2id.DefaultParams || s.legacyParams != argon2id.LegacyParams {
		t.Errorf("params = %+v, legacy = %+v, want the package defaults", s.params, s.legacyParams)
	}
}

func hashWith(t *testing.T, password string, params *argon2id.Params) string {
	t.Helper()
	hash, err := argon2id.CreateHash(password, params)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return hash
}

func TestService_LoginUpgradesOutdatedHashes(t *testing.T) {
	ctx := context.Background()

	t.Run("rehashes with the current parameters and keeps sessions valid", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)
		stampBefore, _ := f.svc.CurrentPasswordStamp(ctx)

		user, err := f.svc.Login(ctx, "admin", oldPassword)

		if err != nil {
			t.Fatalf("Login() error = %v", err)
		}
		stored := f.users.storedHash()
		_, params, err := argon2id.CheckHash(oldPassword, stored)
		if err != nil || params.Iterations != strongParams.Iterations {
			t.Errorf("stored hash params = %+v, %v, want iterations %d", params, err, strongParams.Iterations)
		}
		if f.users.rehashes != 1 {
			t.Errorf("rehashes = %d, want 1", f.users.rehashes)
		}
		stampAfter, _ := f.svc.CurrentPasswordStamp(ctx)
		if stampAfter != stampBefore || user.PasswordStamp() != stampBefore {
			t.Errorf("stamp before = %q, after = %q, returned = %q, want all equal so sessions survive", stampBefore, stampAfter, user.PasswordStamp())
		}
	})

	t.Run("keeps the loaded user unchanged when a concurrent change wins", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)
		original := f.users.storedHash()
		stampBefore := f.users.user.PasswordStamp()
		f.users.beforeRehash = func() {
			f.users.mu.Lock()
			f.users.user.Password = "$argon2id$changed-by-someone-else"
			f.users.mu.Unlock()
		}

		user, err := f.svc.Login(ctx, "admin", oldPassword)

		if err != nil {
			t.Fatalf("Login() error = %v", err)
		}
		if user.Password != original || user.PasswordStamp() != stampBefore || f.users.rehashes != 0 {
			t.Errorf("returned hash = %q, stamp = %q (rehashes %d), want the pre-upgrade hash %q and stamp %q untouched", user.Password, user.PasswordStamp(), f.users.rehashes, original, stampBefore)
		}
	})

	t.Run("leaves a hash that already matches the current parameters alone", func(t *testing.T) {
		f := newFixture(t, true)

		if _, err := f.svc.Login(ctx, "admin", oldPassword); err != nil {
			t.Fatalf("Login() error = %v", err)
		}

		if f.users.rehashes != 0 {
			t.Errorf("rehashes = %d, want 0", f.users.rehashes)
		}
	})

	t.Run("never rehashes after a wrong password", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)

		_, _ = f.svc.Login(ctx, "admin", "wrong-login-pw")

		if f.users.rehashes != 0 {
			t.Errorf("rehashes = %d, want 0", f.users.rehashes)
		}
	})

	t.Run("still signs in when the upgrade cannot be stored", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)
		f.users.rehashErr = errors.New("database is read-only")

		_, err := f.svc.Login(ctx, "admin", oldPassword)

		if err != nil {
			t.Errorf("Login() error = %v, want the login to succeed without the upgrade", err)
		}
	})

	t.Run("does not rehash while verifying a password change", func(t *testing.T) {
		f := newFixtureWithParams(t, true, strongParams, testParams)

		if err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword}); err != nil {
			t.Fatalf("ChangePassword() error = %v", err)
		}

		if f.users.rehashes != 0 {
			t.Errorf("rehashes = %d, want 0", f.users.rehashes)
		}
	})
}

func TestService_StampsRotateOnExplicitPasswordSets(t *testing.T) {
	ctx := context.Background()

	t.Run("onboarding stores a random stamp", func(t *testing.T) {
		f := newFixture(t, false)

		if err := f.svc.CreateUser(ctx, "admin", newPassword); err != nil {
			t.Fatalf("CreateUser() error = %v", err)
		}

		if got := f.users.user.Stamp; len(got) != 16 || got == f.users.user.LegacyPasswordStamp() {
			t.Errorf("stamp = %q, want 16 random characters, not the hash-derived value", got)
		}
	})

	t.Run("a change and a reset each issue a new stamp", func(t *testing.T) {
		f := newFixture(t, true)
		seen := map[string]bool{}
		first, _ := f.svc.CurrentPasswordStamp(ctx)
		seen[first] = true

		if err := f.svc.ChangePassword(ctx, PasswordChange{Current: oldPassword, Next: newPassword}); err != nil {
			t.Fatal(err)
		}
		second, _ := f.svc.CurrentPasswordStamp(ctx)
		seen[second] = true
		if err := f.svc.ResetPassword(ctx, "another-pass-99"); err != nil {
			t.Fatal(err)
		}
		third, _ := f.svc.CurrentPasswordStamp(ctx)
		seen[third] = true

		if len(seen) != 3 {
			t.Errorf("stamps %q, %q, %q: want three different values", first, second, third)
		}
	})
}
