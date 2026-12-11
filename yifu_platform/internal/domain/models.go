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

type TravelPassProgress struct {
	PassID            string `json:"passId"`
	Unlocked          bool   `json:"unlocked"`
	Xp                int    `json:"xp"`
	ClaimedFreeLevels []int  `json:"claimedFreeLevels"`
	ClaimedPaidLevels []int  `json:"claimedPaidLevels"`
}

type ActiveTrial struct {
	ItemID        string `json:"itemId"`
	Category      string `json:"category"`
	ExpiresAtUnix int64  `json:"expiresAtUnix"`
}

type LoadoutPreset struct {
	PresetID    string   `json:"presetId"`
	Name        string   `json:"name"`
	Mode        string   `json:"mode"`
	HeroID      string   `json:"heroId"`
	FormationID string   `json:"formationId"`
	Affixes     []string `json:"affixes"`
}

type MatchHighlight struct {
	MatchID        string `json:"matchId"`
	Mode           string `json:"mode"`
	Result         string `json:"result"`
	WavesCleared   int    `json:"wavesCleared"`
	DurationSec    int    `json:"durationSec"`
	Kills          int    `json:"kills"`
	IsMvp          bool   `json:"isMvp"`
	HeroID         string `json:"heroId"`
	RecordedAtUnix int64  `json:"recordedAtUnix"`
}

type PlayerProfile struct {
	PlayerID                  string               `json:"playerId"`
	Nickname                  string               `json:"nickname"`
	PlatformID                string               `json:"platformId"`
	SelectedHeroID            string               `json:"selectedHeroId"`
	EquippedSkinID            string               `json:"equippedSkinId"`
	EquippedVfxID             string               `json:"equippedVfxId"`
	EquippedRoomThemeID       string               `json:"equippedRoomThemeId"`
	EquippedFormationSkinID   string               `json:"equippedFormationSkinId"`
	EquippedCardFrameID       string               `json:"equippedCardFrameId"`
	EquippedDamageStyleID     string               `json:"equippedDamageStyleId"`
	EquippedSealID            string               `json:"equippedSealId"`
	EquippedPetID             string               `json:"equippedPetId"`
	EquippedTauntID           string               `json:"equippedTauntId"`
	FestiveCoins              int                  `json:"festiveCoins"`
	HasPermanentAdFree        bool                 `json:"hasPermanentAdFree"`
	LightCardExpiresAtUnix    int64                `json:"lightCardExpiresAtUnix"`
	LightCardTrialWeekKey     int                  `json:"lightCardTrialWeekKey"`
	LightCardWeeklyTrialsUsed int                  `json:"lightCardWeeklyTrialsUsed"`
	AdRewardWeekKey           int                  `json:"adRewardWeekKey"`
	AdBagWeeklyUsed           int                  `json:"adBagWeeklyUsed"`
	AdTrialExtendWeeklyUsed   int                  `json:"adTrialExtendWeeklyUsed"`
	TravelPassUnlocked        bool                 `json:"travelPassUnlocked"`
	TravelPassXp              int                  `json:"travelPassXp"`
	ClaimedFreeLevels         []int                `json:"claimedFreeLevels"`
	ClaimedPaidLevels         []int                `json:"claimedPaidLevels"`
	ActivePassID              string               `json:"activePassId"`
	PassProgresses            []TravelPassProgress `json:"passProgresses"`
	OwnedItemIDs              []string             `json:"ownedItemIds"`
	TrialUsedItemIDs          []string             `json:"trialUsedItemIds"`
	ActiveTrials              []ActiveTrial        `json:"activeTrials"`
	MatchesPlayed             int                  `json:"matchesPlayed"`
	TotalKills                int                  `json:"totalKills"`
	TotalRevives              int                  `json:"totalRevives"`
	BestWave                  int                  `json:"bestWave"`
	ForgeTiers                []int                `json:"forgeTiers"`   // 4 槽免费 PvE 炼器阶数（0..5），严禁付费购买
	ForgePity                 int                  `json:"forgePity"`    // 炼器保底计数（满 3 次失败下次 100% 成功，永不掉级）
	ForgeEssence              int                  `json:"forgeEssence"` // 纯对局免费产出的炼器灵粹
	WeeklyCelebrationWeek     int                  `json:"weeklyCelebrationWeek"`
	WeeklyCelebrationCoins    int                  `json:"weeklyCelebrationCoins"` // 周领庆典沾喜气上限 300 币，UTC+8 周一 05:00 重置
	PresetSlotCap             int                  `json:"presetSlotCap"`          // 开黑快捷预设槽上限（免费 2 套，扩容至 5 套，轻享卡生效 +1）
	LoadoutPresets            []LoadoutPreset      `json:"loadoutPresets"`
	HighlightSlotCap          int                  `json:"highlightSlotCap"` // 精彩战绩收藏位上限（免费 5 席，扩容至 20 席）
	RecentMatches             []MatchHighlight     `json:"recentMatches"`
	PinnedHighlights          []MatchHighlight     `json:"pinnedHighlights"`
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
	PlayerID              string `json:"playerId"`
	ItemID                string `json:"itemId"`
	PayWithCoins          bool   `json:"payWithCoins"`
	PlatformReceipt       string `json:"platformReceipt"`
	ExpectedPriceCoins    int    `json:"expectedPriceCoins"`    // 可选报价防呆：>0 时服务端校验与当前缺口折算价一致
	ExpectedPriceCentsCNY int    `json:"expectedPriceCentsCny"` // 可选报价防呆：>0 时服务端校验与当前缺口折算价一致
}

type PurchaseResponse struct {
	Ok                 bool          `json:"ok"`
	PurchasedItemID    string        `json:"purchasedItemId"`
	GrantedItemIDs     []string      `json:"grantedItemIds"`
	PaidAmountCoins    int           `json:"paidAmountCoins"`
	PaidAmountCentsCNY int           `json:"paidAmountCentsCny"`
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

type TravelPassBookView struct {
	PassID            string `json:"passId"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle"`
	PriceCentsCNY     int    `json:"priceCentsCny"`
	MaxXp             int    `json:"maxXp"`
	CurrentXp         int    `json:"currentXp"`
	Unlocked          bool   `json:"unlocked"`
	Active            bool   `json:"active"`
	NeverExpires      bool   `json:"neverExpires"`
	ClaimableCount    int    `json:"claimableCount"`
}

type TravelPassStatusResponse struct {
	Ok                bool                    `json:"ok"`
	PassID            string                  `json:"passId"`
	ActivePassID      string                  `json:"activePassId"`
	Title             string                  `json:"title"`
	PriceCentsCNY     int                     `json:"priceCentsCny"`
	MaxXp             int                     `json:"maxXp"`
	NeverExpires      bool                    `json:"neverExpires"`
	ExpiresAtUnix     int64                   `json:"expiresAtUnix"` // 恒为 0
	Unlocked          bool                    `json:"unlocked"`
	CurrentXp         int                     `json:"currentXp"`
	ClaimedFreeLevels []int                   `json:"claimedFreeLevels"`
	ClaimedPaidLevels []int                   `json:"claimedPaidLevels"`
	Tiers             []monetization.PassTier `json:"tiers"`
	Books             []TravelPassBookView    `json:"books"`
}

type SelectPassRequest struct {
	PlayerID string `json:"playerId"`
	PassID   string `json:"passId"`
}

type ClaimPassRequest struct {
	PlayerID  string `json:"playerId"`
	PassID    string `json:"passId"` // 可选：为空时默认取当前在研手记
	Level     int    `json:"level"`
	PaidTrack bool   `json:"paidTrack"`
}

type StartTrialRequest struct {
	PlayerID string `json:"playerId"`
	ItemID   string `json:"itemId"`
}

type StartTrialResponse struct {
	Ok                 bool          `json:"ok"`
	ItemID             string        `json:"itemId"`
	Category           string        `json:"category"`
	DurationSec        int           `json:"durationSec"`
	ExpiresAtUnix      int64         `json:"expiresAtUnix"`
	CombatBonusGranted int           `json:"combatBonusGranted"` // 恒为 0
	Message            string        `json:"message"`
	Profile            PlayerProfile `json:"profile"`
}

type ClaimRewardedAdRequest struct {
	PlayerID      string `json:"playerId"`
	PlatformID    string `json:"platformId"`
	SlotID        string `json:"slotId"` // "lobby_voluntary_bag" | "settlement_bonus" | "shop_trial_extend"
	TargetItemID  string `json:"targetItemId"`
	UserInitiated bool   `json:"userInitiated"`
}

type ClaimRewardedAdResponse struct {
	Ok                  bool          `json:"ok"`
	SlotID              string        `json:"slotId"`
	SkippedViaAdFree    bool          `json:"skippedViaAdFree"`
	RewardCoinsGranted  int           `json:"rewardCoinsGranted"`
	CombatBonusGranted  int           `json:"combatBonusGranted"`
	TotalFestiveCoins   int           `json:"totalFestiveCoins"`
	WeeklyUsed          int           `json:"weeklyUsed"`
	WeeklyCap           int           `json:"weeklyCap"`
	TrialExtendedItemID string        `json:"trialExtendedItemId"`
	TrialExpiresAtUnix  int64         `json:"trialExpiresAtUnix"`
	Message             string        `json:"message"`
	Profile             PlayerProfile `json:"profile"`
}

// --- 轻便利（0 战斗数值）：快捷开房预设槽 & 精彩战绩永久收藏阁 ---

type SavePresetRequest struct {
	PlayerID    string   `json:"playerId"`
	PresetID    string   `json:"presetId"` // 为空则新建，非空则覆写既有预设
	Name        string   `json:"name"`
	Mode        string   `json:"mode"`
	HeroID      string   `json:"heroId"`
	FormationID string   `json:"formationId"`
	Affixes     []string `json:"affixes"`
}

type DeletePresetRequest struct {
	PlayerID string `json:"playerId"`
	PresetID string `json:"presetId"`
}

type PresetResponse struct {
	Ok             bool              `json:"ok"`
	PresetSlotCap  int               `json:"presetSlotCap"`
	LoadoutPresets []LoadoutPreset   `json:"loadoutPresets"`
	Message        string            `json:"message"`
	Profile        PlayerProfile     `json:"profile"`
}

type PinHighlightRequest struct {
	PlayerID string `json:"playerId"`
	MatchID  string `json:"matchId"`
}

type UnpinHighlightRequest struct {
	PlayerID string `json:"playerId"`
	MatchID  string `json:"matchId"`
}

type HighlightResponse struct {
	Ok               bool             `json:"ok"`
	HighlightSlotCap int              `json:"highlightSlotCap"`
	RecentMatches    []MatchHighlight `json:"recentMatches"`
	PinnedHighlights []MatchHighlight `json:"pinnedHighlights"`
	Message          string           `json:"message"`
	Profile          PlayerProfile    `json:"profile"`
}

type RoomMember struct {
	PlayerID        string `json:"playerId"`
	Nickname        string `json:"nickname"`
	HeroID          string `json:"heroId"`
	SkinID          string `json:"skinId"`
	EquippedVfxID   string `json:"equippedVfxId"`
	EquippedPetID   string `json:"equippedPetId"`
	EquippedTauntID string `json:"equippedTauntId"`
	OwnsRoomThemeID string `json:"ownsRoomThemeId"`
	OwnsDlcID       string `json:"ownsDlcId"`
	Ready           bool   `json:"ready"`
}

type RoomCelebration struct {
	CelebrationID     string   `json:"celebrationId"`
	ItemID            string   `json:"itemId"`
	Title             string   `json:"title"`
	CasterPlayerID    string   `json:"casterPlayerId"`
	CasterNickname    string   `json:"casterNickname"`
	RewardCoins       int      `json:"rewardCoins"`
	CombatBonus       int      `json:"combatBonus"` // 恒为 0
	CreatedAtUnix     int64    `json:"createdAtUnix"`
	ExpiresAtUnix     int64    `json:"expiresAtUnix"`
	ClaimedPlayerIDs  []string `json:"claimedPlayerIds"`
}

type RoomCelebrateRequest struct {
	PlayerID        string `json:"playerId"`
	RoomID          string `json:"roomId"`
	ItemID          string `json:"itemId"` // "celebration_firework" | "celebration_tea_feast"
	PayWithCoins    bool   `json:"payWithCoins"`
	PlatformReceipt string `json:"platformReceipt"`
}

type RoomCelebrateResponse struct {
	Ok                 bool            `json:"ok"`
	Celebration        RoomCelebration `json:"celebration"`
	Room               RoomView        `json:"room"`
	CombatBonusGranted int             `json:"combatBonusGranted"` // 恒为 0
	Message            string          `json:"message"`
	Profile            PlayerProfile   `json:"profile"`
}

type ClaimCelebrationRequest struct {
	PlayerID      string `json:"playerId"`
	RoomID        string `json:"roomId"`
	CelebrationID string `json:"celebrationId"`
}

type ClaimCelebrationResponse struct {
	Ok                     bool          `json:"ok"`
	CelebrationID          string        `json:"celebrationId"`
	CoinsGranted           int           `json:"coinsGranted"`
	WeeklyCoinsUsed        int           `json:"weeklyCoinsUsed"`
	WeeklyCoinsCap         int           `json:"weeklyCoinsCap"`
	CombatBonusGranted     int           `json:"combatBonusGranted"` // 恒为 0
	Message                string        `json:"message"`
	Profile                PlayerProfile `json:"profile"`
}

type RoomView struct {
	RoomID                 string            `json:"roomId"`
	RoomCode               string            `json:"roomCode"`
	HostPlayerID           string            `json:"hostPlayerId"`
	Mode                   string            `json:"mode"` // "coop" | "solo" | "endless" | "duel_1v1" | "doufa" | "skill_clone" | "guard_furnace" | "polarity_doufa"
	MaxPlayers             int               `json:"maxPlayers"`
	Status                 string            `json:"status"` // "waiting" | "in_battle" | "finished"
	MatchID                string            `json:"matchId"`
	Affixes                []string          `json:"affixes"`
	FormationID            string            `json:"formationId"`
	WeeklyAffixID          string            `json:"weeklyAffixId"`
	CloneWeaponID          string            `json:"cloneWeaponId"`
	SharedRoomThemeID      string            `json:"sharedRoomThemeId"`
	SharedByPlayerID       string            `json:"sharedByPlayerId"`
	SharedByNickname       string            `json:"sharedByNickname"`
	SharedDlcID            string            `json:"sharedDlcId"`
	SharedDlcByPlayerID    string            `json:"sharedDlcByPlayerId"`
	SharedDlcByNickname    string            `json:"sharedDlcByNickname"`
	SharedThemeCombatBonus int               `json:"sharedThemeCombatBonus"` // 恒为 0
	Members                []RoomMember      `json:"members"`
	Celebrations           []RoomCelebration `json:"celebrations"`
}

type CreateRoomRequest struct {
	PlayerID      string   `json:"playerId"`
	Mode          string   `json:"mode"`
	MaxPlayers    int      `json:"maxPlayers"`
	HeroID        string   `json:"heroId"`
	Affixes       []string `json:"affixes"`
	FormationID   string   `json:"formationId"`
	CloneWeaponID string   `json:"cloneWeaponId"`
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
	Team             int    `json:"team"`
	Won              bool   `json:"won"`
}

type SettlementCallbackRequest struct {
	MatchID            string                `json:"matchId"`
	RoomID             string                `json:"roomId"`
	Result             string                `json:"result"`
	Mode               string                `json:"mode"`
	WinnerTeam         int                   `json:"winnerTeam"`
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

type OrderRecord struct {
	OrderID         string `json:"orderId"`
	PlayerID        string `json:"playerId"`
	PlatformID      string `json:"platformId"`
	ItemID          string `json:"itemId"`
	PayWithCoins    bool   `json:"payWithCoins"`
	AmountCoins     int    `json:"amountCoins"`
	AmountCentsCNY  int    `json:"amountCentsCny"`
	ReceiptID       string `json:"receiptId"`
	VerifiedChannel string `json:"verifiedChannel"`
	Status          string `json:"status"` // "paid" | "coin_redeemed" | "gifted"
	CreatedAtUnix   int64  `json:"createdAtUnix"`
}

type VerifyPaymentRequest struct {
	PlayerID       string `json:"playerId"`
	PlatformID     string `json:"platformId"`
	ItemID         string `json:"itemId"`
	ReceiptID      string `json:"receiptId"`
	Signature      string `json:"signature"`
	AmountCentsCNY int    `json:"amountCentsCny"`
}

type VerifyPaymentResponse struct {
	Ok                 bool          `json:"ok"`
	Duplicate          bool          `json:"duplicate"`
	Order              OrderRecord   `json:"order"`
	GrantedItemIDs     []string      `json:"grantedItemIds"`
	CombatBonusGranted int           `json:"combatBonusGranted"` // 恒为 0
	Profile            PlayerProfile `json:"profile"`
}

type OrderListResponse struct {
	Ok     bool          `json:"ok"`
	Orders []OrderRecord `json:"orders"`
}

type AnalyticsEventRequest struct {
	PlayerID   string `json:"playerId"`
	PlatformID string `json:"platformId"`
	EventName  string `json:"eventName"`
	ItemID     string `json:"itemId"`
	Value      int    `json:"value"`
}

type AnalyticsCountRow struct {
	EventName string `json:"eventName"`
	Count     int    `json:"count"`
}

type AnalyticsSummaryResponse struct {
	Ok                   bool                `json:"ok"`
	TotalPlayers         int                 `json:"totalPlayers"`
	TotalOrders          int                 `json:"totalOrders"`
	TotalRevenueCentsCNY int                 `json:"totalRevenueCentsCny"`
	AdFreeCardOwners     int                 `json:"adFreeCardOwners"`
	TravelPassOwners     int                 `json:"travelPassOwners"`
	Events               []AnalyticsCountRow `json:"events"`
}

// --- 免费 PvE 炼器台（0 付费数值、永不掉级、保底必成、PvP 自动拉平） ---

type ForgeEnhanceRequest struct {
	PlayerID  string `json:"playerId"`
	SlotIndex int    `json:"slotIndex"` // 0=头冠, 1=道袍, 2=佩玉, 3=法器
}

type ForgeEnhanceResponse struct {
	Ok            bool          `json:"ok"`
	SlotIndex     int           `json:"slotIndex"`
	Succeeded     bool          `json:"succeeded"`
	PityTriggered bool          `json:"pityTriggered"`
	NewTier       int           `json:"newTier"`
	NewTierName   string        `json:"newTierName"`
	ForgePity     int           `json:"forgePity"`
	EssenceSpent  int           `json:"essenceSpent"`
	EssenceLeft   int           `json:"essenceLeft"`
	PveOnlyNotice string        `json:"pveOnlyNotice"`
	Profile       PlayerProfile `json:"profile"`
}

// --- 零加肝周常五行词缀与娱乐轮换信息 ---

type RotationInfoResponse struct {
	Ok                bool   `json:"ok"`
	WeekIndex         int    `json:"weekIndex"`
	WeeklyAffixID     string `json:"weeklyAffixId"`
	WeeklyAffixTitle  string `json:"weeklyAffixTitle"`
	WeeklyAffixDesc   string `json:"weeklyAffixDesc"`
	FeaturedMode      string `json:"featuredMode"` // "skill_clone" | "guard_furnace" | "polarity_doufa"
	FeaturedModeTitle string `json:"featuredModeTitle"`
	FeaturedModeDesc  string `json:"featuredModeDesc"`
	CloneWeaponID     string `json:"cloneWeaponId"`
	CloneWeaponTitle  string `json:"cloneWeaponTitle"`
}

// --- 一键快速匹配队列（散人 + 小队不可拆混排，动态扩窗兜底不卡死） ---

type MatchmakingEnqueueRequest struct {
	PlayerID    string `json:"playerId"`
	Mode        string `json:"mode"` // "coop" | "duel_1v1" | "doufa" | "skill_clone" | "guard_furnace" | "polarity_doufa"
	HeroID      string `json:"heroId"`
	FormationID string `json:"formationId"`
	RoomID      string `json:"roomId"` // 可选：整支开黑小队作为不可拆单位入队
}

type MatchmakingCancelRequest struct {
	PlayerID string `json:"playerId"`
}

type MatchmakingStatusResponse struct {
	Ok            bool   `json:"ok"`
	Status        string `json:"status"` // "idle" | "queued" | "matched"
	Mode          string `json:"mode"`
	WaitedSec     int    `json:"waitedSec"`
	QueuedPlayers int    `json:"queuedPlayers"`
	TargetPlayers int    `json:"targetPlayers"`
	RoomID        string `json:"roomId"`
	MatchID       string `json:"matchId"`
	BattleTicket  string `json:"battleTicket"`
	BattleWsUrl   string `json:"battleWsUrl"`
	Message       string `json:"message"`
}
