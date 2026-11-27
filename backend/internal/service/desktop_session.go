package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/redis/go-redis/v9"
)

const DesktopClient = "luoyeai-desktop"
const DesktopScope = "profile announcements:read announcements:read-state"
const DesktopSummaryScope = "account-summary:read"
const DesktopModelKeyScope = "model-key:provision"
const desktopPrefix = "desktop:v1:"
const desktopCodeTTL = 120 * time.Second
const desktopAccessSeconds = 900
const desktopRefreshSeconds = 30 * 24 * 3600

var (
	desktopState      = regexp.MustCompile(`^[A-Za-z0-9_-]{22,128}$`)
	desktopVerifier   = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
	desktopSecret     = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	ErrDesktopRequest = infraerrors.BadRequest("invalid_request", "Invalid desktop authorization request")
	ErrDesktopGrant   = infraerrors.Unauthorized("invalid_grant", "Desktop credential expired or invalid")
	ErrDesktopAccess  = infraerrors.Unauthorized("desktop_unauthorized", "Desktop access token required")
)

type DesktopConsent struct {
	Client       string `json:"client_id"`
	Redirect     string `json:"redirect_uri"`
	Method       string `json:"code_challenge_method"`
	Challenge    string `json:"code_challenge"`
	State        string `json:"state"`
	ResponseType string `json:"response_type"`
	Scope        string `json:"scope,omitempty"`
}

func validDesktopRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1024 || port > 65535 {
		return false
	}
	return raw == "http://127.0.0.1:"+strconv.Itoa(port)+"/luoyeai/callback"
}

// Persist approved permissions with the session family, never with caller-supplied
// refresh parameters. Omitted fields in older grants/families default to false.
type DesktopPermissions struct {
	Summary  bool `json:",omitempty"`
	ModelKey bool `json:",omitempty"`
}

func desktopPermissions(raw string) (DesktopPermissions, bool) {
	var p DesktopPermissions
	if raw != "" {
		for _, scope := range strings.Split(raw, " ") {
			switch {
			case scope == DesktopSummaryScope && !p.Summary:
				p.Summary = true
			case scope == DesktopModelKeyScope && !p.ModelKey:
				p.ModelKey = true
			default:
				return DesktopPermissions{}, false
			}
		}
	}
	return p, true
}

func (d DesktopConsent) validate() (DesktopPermissions, bool) {
	perms, ok := desktopPermissions(d.Scope)
	_, err := base64.RawURLEncoding.Strict().DecodeString(d.Challenge)
	return perms, ok && d.Client == DesktopClient && d.Method == "S256" && d.ResponseType == "code" && desktopSecret.MatchString(d.Challenge) && err == nil && desktopState.MatchString(d.State) && validDesktopRedirect(d.Redirect)
}

type desktopPrincipal struct {
	UserID  int64
	Version int64
	DesktopPermissions
}

func (p DesktopPermissions) scope() string {
	scope := DesktopScope
	if p.Summary {
		scope += " " + DesktopSummaryScope
	}
	if p.ModelKey {
		scope += " " + DesktopModelKeyScope
	}
	return scope
}

type desktopGrant struct {
	DesktopConsent
	desktopPrincipal
}
type DesktopPair struct {
	Access         string `json:"access_token"`
	Refresh        string `json:"refresh_token"`
	Type           string `json:"token_type"`
	Expires        int    `json:"expires_in"`
	RefreshExpires int    `json:"refresh_expires_in"`
	Scope          string `json:"scope"`
}

type desktopUserReader interface {
	GetByID(context.Context, int64) (*User, error)
}

// All state is disposable and TTL bounded. Loss of Redis requires browser consent again.
type DesktopSessions struct {
	db    *redis.Client
	users desktopUserReader
}

func NewDesktopSessions(db *redis.Client, users *UserService) *DesktopSessions {
	return &DesktopSessions{db: db, users: users}
}
func desktopRandom() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func desktopDigest(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h[:])
}
func desktopKey(token string) string { return desktopPrefix + desktopDigest(token) }
func desktopTokenOf(token, prefix string) bool {
	return strings.HasPrefix(token, prefix) && desktopSecret.MatchString(strings.TrimPrefix(token, prefix))
}
func desktopNewPair() DesktopPair {
	return DesktopPair{"dsa_" + desktopRandom(), "dsr_" + desktopRandom(), "Bearer", desktopAccessSeconds, desktopRefreshSeconds, DesktopScope}
}
func (s *DesktopSessions) load(ctx context.Context, id int64) (*User, error) {
	u, err := s.users.GetByID(ctx, id)
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrDesktopGrant
	}
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	if u == nil || !u.IsActive() {
		return nil, ErrDesktopGrant
	}
	return u, nil
}
func (s *DesktopSessions) Authorize(ctx context.Context, id int64, req DesktopConsent) (string, error) {
	perms, ok := req.validate()
	if !ok {
		return "", ErrDesktopRequest
	}
	u, err := s.load(ctx, id)
	if err != nil {
		return "", err
	}
	code := "dsc_" + desktopRandom()
	raw, err := json.Marshal(desktopGrant{req, desktopPrincipal{UserID: u.ID, Version: u.TokenVersion, DesktopPermissions: perms}})
	if err != nil {
		return "", ErrServiceUnavailable
	}
	if s.db == nil || s.db.Set(ctx, desktopKey(code), raw, desktopCodeTTL).Err() != nil {
		return "", ErrServiceUnavailable
	}
	return code, nil
}

// Keys never contain raw credentials. A family hash points at its current access and
// refresh indices, allowing immediate revocation even during concurrent rotation.
const desktopExchangeScript = `
if redis.call('GET',KEYS[1]) ~= ARGV[1] then return 0 end
redis.call('DEL',KEYS[1]); redis.call('HSET',KEYS[2],'p',ARGV[2],'a',KEYS[3],'r',KEYS[4]); redis.call('EXPIRE',KEYS[2],ARGV[4]); redis.call('SET',KEYS[3],KEYS[2],'EX',ARGV[3]); redis.call('SET',KEYS[4],KEYS[2],'EX',ARGV[4]); return 1`

func (s *DesktopSessions) Exchange(ctx context.Context, code, redirect, verifier string) (*DesktopPair, error) {
	if !desktopTokenOf(code, "dsc_") || !validDesktopRedirect(redirect) || !desktopVerifier.MatchString(verifier) {
		return nil, ErrDesktopGrant
	}
	if s.db == nil {
		return nil, ErrServiceUnavailable
	}
	ck := desktopKey(code)
	raw, err := s.db.Get(ctx, ck).Result()
	if err == redis.Nil {
		return nil, ErrDesktopGrant
	}
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	var g desktopGrant
	if json.Unmarshal([]byte(raw), &g) != nil {
		return nil, ErrDesktopGrant
	}
	if perms, ok := g.validate(); !ok || perms != g.DesktopPermissions || g.Redirect != redirect || g.Challenge != desktopDigest(verifier) {
		return nil, ErrDesktopGrant
	}
	u, err := s.load(ctx, g.UserID)
	if err != nil {
		return nil, err
	}
	if u.TokenVersion != g.Version {
		return nil, ErrDesktopGrant
	}
	p := desktopNewPair()
	p.Scope = g.desktopPrincipal.scope()
	principal, _ := json.Marshal(g.desktopPrincipal)
	ok, err := s.db.Eval(ctx, desktopExchangeScript, []string{ck, desktopPrefix + "family:" + desktopRandom(), desktopKey(p.Access), desktopKey(p.Refresh)}, raw, string(principal), p.Expires, p.RefreshExpires).Int()
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	if ok != 1 {
		return nil, ErrDesktopGrant
	}
	return &p, nil
}

const desktopDeleteFamily = `local function revoke(f)
 local a=redis.call('HGET',f,'a'); local r=redis.call('HGET',f,'r'); if a then redis.call('DEL',a) end; if r then redis.call('DEL',r) end; redis.call('DEL',f)
end
`

// Spent refresh indices survive until expiry. Only a proven spent secret, not a
// guessed family identifier, can revoke a newer pair on replay.
const desktopRotateScript = desktopDeleteFamily + `
local f=redis.call('GET',KEYS[1]); if not f then return false end
if redis.call('HGET',f,'r') ~= KEYS[1] then revoke(f); return false end
local p=redis.call('HGET',f,'p'); if not p then return false end
redis.call('DEL',redis.call('HGET',f,'a')); redis.call('HSET',f,'a',KEYS[2],'r',KEYS[3]); redis.call('EXPIRE',f,ARGV[2]); redis.call('SET',KEYS[2],f,'EX',ARGV[1]); redis.call('SET',KEYS[3],f,'EX',ARGV[2]); return p`

func (s *DesktopSessions) principal(ctx context.Context, raw string) (*User, desktopPrincipal, error) {
	var p desktopPrincipal
	if json.Unmarshal([]byte(raw), &p) != nil || p.UserID < 1 {
		return nil, desktopPrincipal{}, ErrDesktopGrant
	}
	u, err := s.load(ctx, p.UserID)
	if err != nil {
		return nil, desktopPrincipal{}, err
	}
	if u.TokenVersion != p.Version {
		return nil, desktopPrincipal{}, ErrDesktopGrant
	}
	return u, p, nil
}
func (s *DesktopSessions) Refresh(ctx context.Context, token string) (*DesktopPair, error) {
	if !desktopTokenOf(token, "dsr_") {
		return nil, ErrDesktopGrant
	}
	if s.db == nil {
		return nil, ErrServiceUnavailable
	}
	p := desktopNewPair()
	raw, err := s.db.Eval(ctx, desktopRotateScript, []string{desktopKey(token), desktopKey(p.Access), desktopKey(p.Refresh)}, p.Expires, p.RefreshExpires).Text()
	if err == redis.Nil {
		return nil, ErrDesktopGrant
	}
	if err != nil {
		return nil, ErrServiceUnavailable
	}
	_, principal, err := s.principal(ctx, raw)
	if err != nil {
		_ = s.Revoke(ctx, p.Refresh)
		return nil, err
	}
	p.Scope = principal.scope()
	return &p, nil
}
func (s *DesktopSessions) Access(ctx context.Context, token string) (*User, error) {
	u, _, err := s.AccessWithPermissions(ctx, token)
	return u, err
}
func (s *DesktopSessions) AccessWithPermissions(ctx context.Context, token string) (*User, DesktopPermissions, error) {
	if !desktopTokenOf(token, "dsa_") {
		return nil, DesktopPermissions{}, ErrDesktopAccess
	}
	if s.db == nil {
		return nil, DesktopPermissions{}, ErrServiceUnavailable
	}
	raw, err := s.db.Eval(ctx, `local f=redis.call('GET',KEYS[1]); if f and redis.call('HGET',f,'a')==KEYS[1] then return redis.call('HGET',f,'p') end; return false`, []string{desktopKey(token)}).Text()
	if err == redis.Nil {
		return nil, DesktopPermissions{}, ErrDesktopAccess
	}
	if err != nil {
		return nil, DesktopPermissions{}, ErrServiceUnavailable
	}
	u, principal, err := s.principal(ctx, raw)
	if errors.Is(err, ErrDesktopGrant) {
		return nil, DesktopPermissions{}, ErrDesktopAccess
	}
	return u, principal.DesktopPermissions, err
}
func (s *DesktopSessions) Revoke(ctx context.Context, token string) error {
	if !desktopTokenOf(token, "dsa_") && !desktopTokenOf(token, "dsr_") {
		return nil
	}
	if s.db == nil {
		return ErrServiceUnavailable
	}
	if s.db.Eval(ctx, desktopDeleteFamily+`local f=redis.call('GET',KEYS[1]); if f then revoke(f) end; return 1`, []string{desktopKey(token)}).Err() != nil {
		return ErrServiceUnavailable
	}
	return nil
}
