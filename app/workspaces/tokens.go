package workspaces

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/flakerimi/weft/warp"
	"github.com/flakerimi/weft/warp/data"
)

// tokenRow is a user token as the table keeps it: the secret only as its
// hash. No route answers it; each answers a Token.
type tokenRow struct {
	data.Record
	UserID    int64      `json:"user_id" data:"filter"`
	Name      string     `json:"name"`
	Access    string     `json:"access"`
	Prefix    string     `json:"prefix"`
	TokenHash string     `json:"token_hash" warp:"unique"`
	ExpiresAt time.Time  `json:"expires_at"`
	SeenAt    *time.Time `json:"seen_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

// Token is a user token as its person sees it, never with its secret.
type Token struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Access    string     `json:"access"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	SeenAt    *time.Time `json:"seen_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	State     string     `json:"state"`
}

// NewToken is a token as create_token answers it, the one time its secret
// is sent.
type NewToken struct {
	Token
	Secret string `json:"secret"`
}

// CurrentToken is what current_token answers: the token and its person.
type CurrentToken struct {
	Token Token       `json:"token"`
	User  TokenPerson `json:"user"`
}

// TokenPerson is the person a token acts for.
type TokenPerson struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type (
	newTokenInput struct {
		Name   string `json:"name" warp:"required,max=60"`
		Access string `json:"access" warp:"required,enum=full|read"`
		Days   int    `json:"days" warp:"min=0,max=365"`
	}
	tokenID struct {
		TokenID int64 `path:"token_id"`
	}
)

// defaultDays is how long a token or credential lasts when days is 0.
const defaultDays = 90

func (m *module) tokenRoutes(app *warp.App) {
	m.tokens = data.NewStore[tokenRow](m.db, "user_tokens")
	in := guard(m.db, "workspaces:read", false)
	warp.Get(app, "/tokens", m.listTokens, warp.Name("tokens"), in)
	warp.Post(app, "/tokens", m.createToken, warp.Name("create_token"), in)
	warp.Get(app, "/tokens/current", m.currentToken, warp.Name("current_token"), in)
	warp.Delete(app, "/tokens/current", m.endToken, warp.Name("end_token"), in)
	warp.Delete(app, "/tokens/{token_id}", m.revokeToken, warp.Name("revoke_token"), in)
}

// newSecret is a token of the CRM's own: start and 32 random bytes in
// base64url.
func newSecret(start string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return start + base64.RawURLEncoding.EncodeToString(raw), nil
}

// lifeOf is the end of something made at now to last days (0 is 90).
func lifeOf(now time.Time, days int) time.Time {
	if days == 0 {
		days = defaultDays
	}
	return now.Add(time.Duration(days) * 24 * time.Hour)
}

// stateOf is what a token or credential is at now.
func stateOf(revoked *time.Time, expires, now time.Time) string {
	switch {
	case revoked != nil:
		return "revoked"
	case !now.Before(expires):
		return "expired"
	}
	return "active"
}

func (r tokenRow) view(now time.Time) Token {
	return Token{ID: r.ID, Name: r.Name, Prefix: r.Prefix, Access: r.Access, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, SeenAt: r.SeenAt, RevokedAt: r.RevokedAt, State: stateOf(r.RevokedAt, r.ExpiresAt, now)}
}

// tokenByHash is the working token of hash, marked seen, or the 401 every
// token that does not work gets.
func tokenByHash(ctx context.Context, db *data.DB, hash string) (tokenRow, error) {
	var t tokenRow
	var revoked, seen *string
	var created, expires string
	err := db.QueryRow(ctx, `SELECT id, user_id, name, access, prefix, created_at, expires_at, revoked_at, seen_at FROM user_tokens WHERE token_hash = ?`, hash).
		Scan(&t.ID, &t.UserID, &t.Name, &t.Access, &t.Prefix, &created, &expires, &revoked, &seen)
	if err != nil {
		return t, warp.Unauthorized(badToken)
	}
	t.CreatedAt, t.ExpiresAt, t.RevokedAt, t.SeenAt = parsed(created), parsed(expires), parsedPtr(revoked), parsedPtr(seen)
	now := db.Now()
	if !alive(t.RevokedAt, t.ExpiresAt, now) {
		return t, warp.Unauthorized(badToken)
	}
	if _, err := db.Exec(ctx, `UPDATE user_tokens SET seen_at = ? WHERE id = ?`, now.UTC().Format(storedTime), t.ID); err != nil {
		return t, err
	}
	return t, nil
}

// parsed reads a time as the store writes it.
func parsed(s string) time.Time {
	t, _ := time.Parse(storedTime, s)
	return t
}

func parsedPtr(s *string) *time.Time {
	if s == nil || *s == "" {
		return nil
	}
	t := parsed(*s)
	return &t
}

func (m *module) listTokens(ctx context.Context, _ warp.None) ([]Token, error) {
	out := []Token{}
	if err := signedIn(ctx); err != nil {
		return out, err
	}
	// Every token, page by page: the store gives at most 100 at a time.
	now := m.db.Now()
	for page := 1; ; page++ {
		l, err := m.tokens.List(ctx, data.Query{Filter: map[string]string{"user_id": fmt.Sprint(user(ctx).ID)}, Sort: "-id", Page: page, PerPage: 100})
		if err != nil {
			return out, err
		}
		for _, r := range l.Items {
			out = append(out, r.view(now))
		}
		if len(l.Items) == 0 || len(out) >= l.Total {
			return out, nil
		}
	}
}

func (m *module) createToken(ctx context.Context, in newTokenInput) (NewToken, error) {
	if err := signedIn(ctx); err != nil {
		return NewToken{}, err
	}
	secret, err := newSecret(userTokenStart)
	if err != nil {
		return NewToken{}, err
	}
	r := tokenRow{UserID: user(ctx).ID, Name: in.Name, Access: in.Access, Prefix: secret[:12], TokenHash: hashOf(secret), ExpiresAt: lifeOf(m.db.Now(), in.Days)}
	if err := m.tokens.Create(ctx, &r); err != nil {
		return NewToken{}, err
	}
	return NewToken{Token: r.view(m.db.Now()), Secret: secret}, nil
}

// revokeToken ends one of the signed-in person's tokens; another's is not
// found. Ending one that ended already changes nothing.
func (m *module) revokeToken(ctx context.Context, in tokenID) (warp.None, error) {
	if err := signedIn(ctx); err != nil {
		return warp.None{}, err
	}
	res, err := m.db.Exec(ctx, `UPDATE user_tokens SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ? AND user_id = ?`, m.db.Now().UTC().Format(storedTime), in.TokenID, user(ctx).ID)
	if err != nil {
		return warp.None{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return warp.None{}, warp.NotFound(fmt.Sprintf("No token of yours has id %d.", in.TokenID))
	}
	return warp.None{}, nil
}

// theToken is the token a request was sent with, or a 400 for a session.
func theToken(ctx context.Context) (*tokenRow, error) {
	c := callerOf(ctx)
	if c.token == nil {
		return nil, warp.BadRequest("This route answers a user token; send one as Authorization: Bearer crmu_….")
	}
	return c.token, nil
}

func (m *module) currentToken(ctx context.Context, _ warp.None) (CurrentToken, error) {
	t, err := theToken(ctx)
	if err != nil {
		return CurrentToken{}, err
	}
	u := user(ctx)
	return CurrentToken{Token: t.view(m.db.Now()), User: TokenPerson{ID: u.ID, Email: u.Email, Name: u.Name}}, nil
}

// endToken is the device's sign-out: the one change any token, a read one
// too, may make, to itself.
func (m *module) endToken(ctx context.Context, _ warp.None) (warp.None, error) {
	t, err := theToken(ctx)
	if err != nil {
		return warp.None{}, err
	}
	_, err = m.db.Exec(ctx, `UPDATE user_tokens SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?`, m.db.Now().UTC().Format(storedTime), t.ID)
	return warp.None{}, err
}
