package domain

import "github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/monetization"

// 所有面向客户端的 JSON 结构严格采用扁平字段 + 强类型数组，禁止输出动态 map[string]T，
// 确保 Unity JsonUtility 在 WebGL / 小游戏 / 移动端 / PC / 主机下 100% 直接反序列化。

type LoginRequest struct {
	PlatformID    string `json:"platformId"`
	PlatformToken string `json:"platformToken"`
	DeviceID      string `json:"deviceId"`
	Nickname      string `json:"nickname"`
}

type PlayerProfile struct {
	PlayerID            string   `json:"playerId"`
	Nickname            string   `json:"nickname"`
	PlatformID          string   `json:"platformId"`
	SelectedHeroID      string   `json:"selectedHeroId"`
	EquippedSkinID      string   `json:"equippedSkinId"`
	EquippedVfxID       string   `json:"equippedVfxId"`
	EquippedRoomThemeID string   `json:"equippedRoomThemeId"`
	FestiveCoins        int      `json:"festiveCoins"`
	HasPermanentAdFree  bool     `json:"hasPermanentAdFree"`
	TravelPassUnlocked  bool     `json:"travelPassUnlocked"`
	TravelPassXp        int      `json:"travelPassXp"`
	ClaimedFreeLevels   []int    `json:"claimedFreeLevels"`
	ClaimedPaidLevels   []int    `json:"claimedPaidLevels"`
	OwnedItemIDs        []string `json:"ownedItemIds"`
	MatchesPlayed       int      `json:"matchesPlayed"`
	TotalKills          int      `json:"totalKills"`
	TotalRevives        int      `json:"totalRevives"`
	BestWave            int      `json:"bestWave"`
}

type LoginResponse struct {
	Ok                 bool                                    `json:"ok"`
	SessionToken       string                                  `json:"sessionToken"`
	Profile            PlayerProfile                           `json:"profile"`
	AntiWorkPolicy     monetization.AntiWorkPolicy             `json:"antiWorkPolicy"`
	MonetizationPolicy monetization.PlatformMonetizationPolicy `json:"monetizationPolicy"`
	BattleWsBaseUrl    string                                  `json:"battleWsBaseUrl"`
}

type ShopCatalogResponse struct {
	Ok                 bool                                    `json:"ok"`
	PlatformPolicy     monetization.PlatformMonetizationPolicy `json:"platformPolicy"`
	AntiWorkPolicy     monetization.AntiWorkPolicy             `json:"antiWorkPolicy"`
	FestiveCoins       int                                     `json:"festiveCoins"`
	HasPermanentAdFree bool                                    `json:"hasPermanentAdFree"`
	OwnedItemIDs       []string                                `json:"ownedItemIds"`
	Items              []monetization.CatalogItem              `json:"items"`
}

type PurchaseRequest struct {
	PlayerID       string `json:"playerId"`
	ItemID         string `json:"itemId"`
	PayWithCoins   bool   `json:"payWithCoins"`
	PlatformReceipt string `json:"platformReceipt"`
}

type PurchaseResponse struct {
	Ok                 bool          `json:"ok"`
	PurchasedItemID    string        `json:"purchasedItemId"`
	GrantedItemIDs     []string      `json:"grantedItemIds"`
	CombatBonusGranted int           `json:"combatBonusGranted"` // 恒为 0
	Profile            PlayerProfile `json:"profile"`
}

type EquipRequest struct {
	PlayerID string `json:"playerId"`
	HeroID   string `json:"heroId"`
	ItemID   string `json:"itemId"`
}

type GiftRequest struct {
	FromPlayerID string `json:"fromPlayerId"`
	ToPlayerID   string `json:"toPlayerId"`
	ItemID       string `json:"itemId"`
	PayWithCoins bool   `json:"payWithCoins"`
}

type GiftResponse struct {
	Ok              bool     `json:"ok"`
	FromPlayerID    string   `json:"fromPlayerId"`
	ToPlayerID      string   `json:"toPlayerId"`
	GiftedItemIDs   []string `json:"giftedItemIds"`
	CombatBonus     int      `json:"combatBonus"`
	SenderCoinsLeft int      `json:"senderCoinsLeft"`
}

type TravelPassStatusResponse struct {
	Ok                bool                    `json:"ok"`
	PassID            string                  `json:"passId"`
	Title             string                  `json:"title"`
	NeverExpires      bool                    `json:"neverExpires"`
	ExpiresAtUnix     int64                   `json:"expiresAtUnix"` // 恒为 0
	Unlocked          bool                    `json:"unlocked"`
	CurrentXp         int                     `json:"currentXp"`
	ClaimedFreeLevels []int                   `json:"claimedFreeLevels"`
	ClaimedPaidLevels []int                   `json:"claimedPaidLevels"`
	Tiers             []monetization.PassTier `json:"tiers"`
}

type ClaimPassRequest struct {
	PlayerID string `json:"playerId"`
	Level    int    `json:"level"`
	PaidTrack bool  `json:"paidTrack"`
}

type ClaimRewardedAdRequest struct {
	PlayerID     string `json:"playerId"`
	PlatformID   string `json:"platformId"`
	SlotID       string `json:"slotId"`
	UserInitiated bool  `json:"userInitiated"`
}

type ClaimRewardedAdResponse struct {
	Ok                  bool   `json:"ok"`
	SkippedViaAdFree    bool   `json:"skippedViaAdFree"`
	RewardCoinsGranted  int    `json:"rewardCoinsGranted"`
	CombatBonusGranted  int    `json:"combatBonusGranted"`
	TotalFestiveCoins   int    `json:"totalFestiveCoins"`
	Message             string `json:"message"`
}

type RoomMember struct {
	PlayerID        string `json:"playerId"`
	Nickname        string `json:"nickname"`
	HeroID          string `json:"heroId"`
	SkinID          string `json:"skinId"`
	OwnsRoomThemeID string `json:"ownsRoomThemeId"`
	Ready           bool   `json:"ready"`
}

type RoomView struct {
	RoomID               string       `json:"roomId"`
	RoomCode             string       `json:"roomCode"`
	HostPlayerID         string       `json:"hostPlayerId"`
	Mode                 string       `json:"mode"` // "coop" | "solo" | "endless"
	MaxPlayers           int          `json:"maxPlayers"`
	Status               string       `json:"status"` // "waiting" | "in_battle" | "finished"
	MatchID              string       `json:"matchId"`
	Affixes              []string     `json:"affixes"`
	SharedRoomThemeID    string       `json:"sharedRoomThemeId"`
	SharedByPlayerID     string       `json:"sharedByPlayerId"`
	SharedThemeCombatBonus int        `json:"sharedThemeCombatBonus"` // 恒为 0
	Members              []RoomMember `json:"members"`
}

type CreateRoomRequest struct {
	PlayerID   string   `json:"playerId"`
	Mode       string   `json:"mode"`
	MaxPlayers int      `json:"maxPlayers"`
	HeroID     string   `json:"heroId"`
	Affixes    []string `json:"affixes"`
}

type JoinRoomRequest struct {
	PlayerID string `json:"playerId"`
	RoomID   string `json:"roomId"`
	RoomCode string `json:"roomCode"`
	HeroID   string `json:"heroId"`
}

type StartRoomRequest struct {
	PlayerID string `json:"playerId"`
	RoomID   string `json:"roomId"`
}

type ReconnectTicketRequest struct {
	PlayerID string `json:"playerId"`
	RoomID   string `json:"roomId"`
}

type PlayerBattleGrant struct {
	PlayerID     string `json:"playerId"`
	BattleTicket string `json:"battleTicket"`
	BattleWsUrl  string `json:"battleWsUrl"`
}

type RoomResponse struct {
	Ok   bool     `json:"ok"`
	Room RoomView `json:"room"`
}

type RoomListResponse struct {
	Ok    bool       `json:"ok"`
	Rooms []RoomView `json:"rooms"`
}

type StartRoomResponse struct {
	Ok           bool                `json:"ok"`
	MatchID      string              `json:"matchId"`
	Room         RoomView            `json:"room"`
	PlayerGrants []PlayerBattleGrant `json:"playerGrants"`
}

type ReconnectTicketResponse struct {
	Ok           bool   `json:"ok"`
	MatchID      string `json:"matchId"`
	RoomID       string `json:"roomId"`
	BattleTicket string `json:"battleTicket"`
	BattleWsUrl  string `json:"battleWsUrl"`
}

type PlayerSettlementRow struct {
	PlayerID         string `json:"playerId"`
	Nickname         string `json:"nickname"`
	HeroID           string `json:"heroId"`
	Kills            int    `json:"kills"`
	RevivesAssisted  int    `json:"revivesAssisted"`
	ShrinesCompleted int    `json:"shrinesCompleted"`
	PassXpEarned     int    `json:"passXpEarned"`
	FestiveCoins     int    `json:"festiveCoins"`
	IsMvp            bool   `json:"isMvp"`
}

type SettlementCallbackRequest struct {
	MatchID            string                `json:"matchId"`
	RoomID             string                `json:"roomId"`
	Result             string                `json:"result"`
	WavesCleared       int                   `json:"wavesCleared"`
	DurationSec        int                   `json:"durationSec"`
	EndlessModeReached bool                  `json:"endlessModeReached"`
	Affixes            []string              `json:"affixes"`
	RoomThemeID        string                `json:"roomThemeId"`
	TotalKills         int                   `json:"totalKills"`
	Players            []PlayerSettlementRow `json:"players"`
}

type SettlementCallbackResponse struct {
	Ok               bool   `json:"ok"`
	MatchID          string `json:"matchId"`
	DuplicateIgnored bool   `json:"duplicateIgnored"`
	ProcessedPlayers int    `json:"processedPlayers"`
}
