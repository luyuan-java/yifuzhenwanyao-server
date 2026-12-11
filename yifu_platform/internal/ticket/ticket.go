package ticket

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// BattleClaims 与独立战斗服共享的票据契约（CombatBonus 强制为 0）。
type BattleClaims struct {
	MatchID          string   `json:"matchId"`
	RoomID           string   `json:"roomId"`
	PlayerID         string   `json:"playerId"`
	Nickname         string   `json:"nickname"`
	HeroID           string   `json:"heroId"`
	SkinID           string   `json:"skinId"`
	EquippedVfxID    string   `json:"equippedVfxId"`
	EquippedPetID    string   `json:"equippedPetId"`
	EquippedTauntID  string   `json:"equippedTauntId"`
	RoomThemeID      string   `json:"roomThemeId"`
	SharedByPlayerID string   `json:"sharedByPlayerId"`
	Affixes          []string `json:"affixes"`
	IsReconnect      bool     `json:"isReconnect"`
	PveForgeLevel    int      `json:"pveForgeLevel"` // 免费 PvE 炼器总阶数（0..20），公平局自动忽略
	CombatBonus      int      `json:"combatBonus"`
	IssuedAtUnix     int64    `json:"issuedAtUnix"`
	ExpiresAtUnix    int64    `json:"expiresAtUnix"`
}

func SignBattleTicket(claims BattleClaims, secret string) (string, error) {
	if claims.CombatBonus != 0 {
		return "", errors.New("zero-p2w violation: combatBonus must be 0")
	}
	if claims.RoomID == "" || claims.PlayerID == "" {
		return "", errors.New("roomId and playerId are required")
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + SignBody([]byte(payload), secret), nil
}

func VerifyBattleTicket(tok string, secret string, now time.Time) (BattleClaims, error) {
	var zero BattleClaims
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return zero, errors.New("malformed ticket")
	}
	if !VerifyBody([]byte(parts[0]), parts[1], secret) {
		return zero, errors.New("invalid ticket signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return zero, err
	}
	var c BattleClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return zero, err
	}
	if c.ExpiresAtUnix > 0 && now.Unix() > c.ExpiresAtUnix {
		return zero, errors.New("ticket expired")
	}
	if c.CombatBonus != 0 {
		return zero, errors.New("zero-p2w violation: combatBonus must be 0")
	}
	return c, nil
}

func SignBody(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func VerifyBody(body []byte, signature string, secret string) bool {
	expected := SignBody(body, secret)
	return hmac.Equal([]byte(signature), []byte(expected))
}
