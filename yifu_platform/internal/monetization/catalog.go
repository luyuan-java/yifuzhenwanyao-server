package monetization

import (
	"errors"
	"fmt"
	"strings"
)

// PlatformTier 定义全平台良心变现分层（PC/主机买断+DLC、小游戏纯自愿激励+永久免广告卡、移动端明码纯外观）。
const (
	TierPCConsole = "pc_console"
	TierMiniGame  = "minigame_web"
	TierMobile    = "mobile_native"
)

// AntiWorkPolicy 写死在平台服与客户端握手中的“反上班 / 零焦虑”玩家体验红线。
type AntiWorkPolicy struct {
	StaminaCap             int  `json:"staminaCap"`             // 恒为 0：无体力限制，想玩随时玩
	DailyMandatoryQuests   int  `json:"dailyMandatoryQuests"`   // 恒为 0：无强制每日一条龙
	LoginStreakPenalty     bool `json:"loginStreakPenalty"`     // 恒为 false：断签绝不惩罚
	FixedHourForcedEvents  bool `json:"fixedHourForcedEvents"`  // 恒为 false：无定点打卡活动
	CombatPowerLeaderboard bool `json:"combatPowerLeaderboard"` // 恒为 false：无滚服战力逼氪榜
	ZeroPayToWinEnforced   bool `json:"zeroPayToWinEnforced"`   // 恒为 true：商城全量 combatBonus == 0
}

// PlatformMonetizationPolicy 按渠道分层的合规商业化能力声明。
type PlatformMonetizationPolicy struct {
	PlatformID               string `json:"platformId"`
	Tier                     string `json:"tier"`
	BuyToPlayBase            bool   `json:"buyToPlayBase"`
	ContentDLCEnabled        bool   `json:"contentDlcEnabled"`
	InterstitialAdsAllowed   bool   `json:"interstitialAdsAllowed"` // 全平台恒为 false，严禁强制插屏
	RewardedAdsVoluntaryOnly bool   `json:"rewardedAdsVoluntaryOnly"`
	RewardedAdSlotEnabled    bool   `json:"rewardedAdSlotEnabled"` // 首审默认服务端关闭，避免拒审
	PermanentAdFreeCardAvail bool   `json:"permanentAdFreeCardAvailable"`
	DirectCosmeticShopAvail  bool   `json:"directCosmeticShopAvailable"`
	GachaLootboxAllowed      bool   `json:"gachaLootboxAllowed"` // 全平台恒为 false，拒绝概率赌博
	NeverExpiringPassAvail   bool   `json:"neverExpiringPassAvailable"`
}

// CatalogItem 明码标价 0 数值商品项（严禁任何战斗数值加成与概率抽卡）。
type CatalogItem struct {
	ItemID            string   `json:"itemId"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	Category          string   `json:"category"` // "hero_skin" | "vfx_skin" | "room_theme" | "banner" | "mvp_pose" | "avatar_frame" | "title" | "chat_bubble" | "emote_pack" | "bundle" | "perm_ad_free_card" | "travel_pass" | "dlc_pack"
	PreviewSpriteID   string   `json:"previewSpriteId"`
	PriceCoins        int      `json:"priceCoins"`      // 可靠正常游玩获得的招财灵币直接兑换（0表示现金直购项）
	PriceCentsCNY     int      `json:"priceCentsCny"`   // 明码标价人民币分（如 1800 = 18元）
	BundleItemIDs     []string `json:"bundleItemIds"`   // 组合包展开项
	SupportsGifting   bool     `json:"supportsGifting"` // 支持好友赠礼裂变
	SharesWithSquad   bool     `json:"sharesWithSquad"` // 房间/共鸣主题一人拥有全队共享视觉
	CombatBonus       int      `json:"combatBonus"`     // 硬红线：必须恒为 0
	AttackBonus       int      `json:"attackBonus"`     // 硬红线：必须恒为 0
	HpBonus           int      `json:"hpBonus"`         // 硬红线：必须恒为 0
	SpeedBonus        int      `json:"speedBonus"`      // 硬红线：必须恒为 0
	IsGacha           bool     `json:"isGacha"`         // 硬红线：必须恒为 false
	NeverExpires      bool     `json:"neverExpires"`
}

// PassTier 永不过期游历通行证节点奖励（纯外观与招财灵币，0 战斗数值）。
type PassTier struct {
	Level             int    `json:"level"`
	RequiredXp        int    `json:"requiredXp"`
	FreeRewardTitle   string `json:"freeRewardTitle"`
	FreeRewardCoins   int    `json:"freeRewardCoins"`
	FreeRewardItemID  string `json:"freeRewardItemId"`
	PaidRewardTitle   string `json:"paidRewardTitle"`
	PaidRewardCoins   int    `json:"paidRewardCoins"`
	PaidRewardItemID  string `json:"paidRewardItemId"`
	CombatBonus       int    `json:"combatBonus"` // 硬红线：必须恒为 0
}

var forbiddenReviewWords = []string{
	"捐赠", "打赏", "收款码", "爱发电", "点广告支持", "支持作者", "Patreon", "Ko-fi", "微信转账", "支付宝转账",
}

func DefaultAntiWorkPolicy() AntiWorkPolicy {
	return AntiWorkPolicy{
		StaminaCap:             0,
		DailyMandatoryQuests:   0,
		LoginStreakPenalty:     false,
		FixedHourForcedEvents:  false,
		CombatPowerLeaderboard: false,
		ZeroPayToWinEnforced:   true,
	}
}

func ResolvePlatformTier(platformID string) string {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case "steam", "steam_deck", "wegame", "epic", "taptap_pc", "itch", "standalone_pc", "switch", "switch2", "ps5", "xbox":
		return TierPCConsole
	case "wechat_minigame", "douyin_minigame", "kuaishou_minigame", "qq_minigame", "bilibili_minigame",
		"alipay_minigame", "quickgame_huawei", "quickgame_oppo", "quickgame_vivo", "quickgame_xiaomi",
		"discord", "youtube_playables", "poki", "crazygames", "telegram", "webgl":
		return TierMiniGame
	default:
		return TierMobile
	}
}

func BuildPlatformPolicy(platformID string, rewardedAdSlotEnabled bool) PlatformMonetizationPolicy {
	if platformID == "" {
		platformID = "standalone_pc"
	}
	tier := ResolvePlatformTier(platformID)
	p := PlatformMonetizationPolicy{
		PlatformID:               platformID,
		Tier:                     tier,
		InterstitialAdsAllowed:   false, // 全局铁律：严禁强制插屏广告
		GachaLootboxAllowed:      false, // 全局铁律：严禁概率抽卡赌数值
		DirectCosmeticShopAvail:  true,
		NeverExpiringPassAvail:   true,
		RewardedAdsVoluntaryOnly: true,
	}
	switch tier {
	case TierPCConsole:
		p.BuyToPlayBase = true
		p.ContentDLCEnabled = true
		p.RewardedAdSlotEnabled = false
		p.PermanentAdFreeCardAvail = false
	case TierMiniGame:
		p.RewardedAdSlotEnabled = rewardedAdSlotEnabled
		p.PermanentAdFreeCardAvail = true
	default: // TierMobile
		p.RewardedAdSlotEnabled = rewardedAdSlotEnabled
		p.PermanentAdFreeCardAvail = true
		p.ContentDLCEnabled = true
	}
	return p
}

// DefaultCatalog 定义全平台统一良心直购目录（零数值、无抽卡、合规文案）。
func DefaultCatalog() []CatalogItem {
	return []CatalogItem{
		{
			ItemID:          "perm_ad_free_card",
			Title:           "永久免广告特权卡",
			Description:     "一次性买断永久生效：小游戏与移动端的自愿福利宝箱可直接免播放广告领取，0 数值加成。",
			Category:        "perm_ad_free_card",
			PreviewSpriteID: "preserved-ui__reward_coin_tile",
			PriceCoins:      0,
			PriceCentsCNY:   1200,
			NeverExpires:    true,
		},
		{
			ItemID:          "travel_pass_spring_v1",
			Title:           "新春招财游历通行证（永不过期）",
			Description:     "解锁后永久有效、绝不赛季清零，随时上线正常游玩即可自然累积进度领满全部道家 Q 版外观。",
			Category:        "travel_pass",
			PreviewSpriteID: "preserved-ui__icon_scroll",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			NeverExpires:    true,
		},
		{
			ItemID:          "theme_spring_golden_courtyard",
			Title:           "招财灯会庭院主题（全队共享）",
			Description:     "红灯笼、金元宝与春联庭院氛围皮肤。开黑房内只要任一队友拥有，全队共享节日视觉氛围（0 数值加成）。",
			Category:        "room_theme",
			PreviewSpriteID: "preserved-ui__lantern",
			PriceCoins:      600,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
			SharesWithSquad: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "skin_daotong_spring_gold",
			Title:           "青云道童 · 招财纳福装",
			Description:     "道家 Q 版新春喜庆外观，点缀红绸流苏与祥云金纹，纯视觉装扮无属性加成。",
			Category:        "hero_skin",
			PreviewSpriteID: "hero_daotong_walk_01",
			PriceCoins:      450,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "skin_lingyi_lotus_lantern",
			Title:           "清荷灵医 · 花灯祈福装",
			Description:     "手持花灯灵葫的春节纪念装扮，纯外观无数值加成。",
			Category:        "hero_skin",
			PreviewSpriteID: "hero_lingyi_walk_01",
			PriceCoins:      450,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "skin_leixiu_thunder_caishen",
			Title:           "玄霆道人 · 瑞雷迎春装",
			Description:     "融合福字云纹与金玉配饰的道家新春装扮，纯外观无数值加成。",
			Category:        "hero_skin",
			PreviewSpriteID: "hero_leixiu_walk_01",
			PriceCoins:      450,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "skin_huofu_caishen_robe",
			Title:           "赤焰符师 · 财神纳福袍",
			Description:     "朱红金绣道袍与聚宝元宝配饰，纯外观无数值加成。",
			Category:        "hero_skin",
			PreviewSpriteID: "hero_huofu",
			PriceCoins:      450,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "skin_jianxia_jade_spring",
			Title:           "玉衡剑侠 · 翠玉贺春装",
			Description:     "青白丝绸配红绸中国结的新春侠装，纯外观无数值加成。",
			Category:        "hero_skin",
			PreviewSpriteID: "hero_jianxia",
			PriceCoins:      450,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "vfx_talisman_golden_ingot",
			Title:           "飞剑与符阵 · 金元宝祥云特效",
			Description:     "局内满屏符法弹幕替换为柔和明亮的金元宝祥云外观，全队 5 人实时可见，纯视觉无伤害变化。",
			Category:        "vfx_skin",
			PreviewSpriteID: "vfx_proj_golden_ingot",
			PriceCoins:      350,
			PriceCentsCNY:   900,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "vfx_sword_peach_blossom",
			Title:           "飞剑与符阵 · 桃花御剑新春拖尾",
			Description:     "局内弹幕化作翠玉金柄桃花飞剑，附柔和桃花瓣拖尾，全队可见，纯视觉无伤害变化。",
			Category:        "vfx_skin",
			PreviewSpriteID: "vfx_proj_peach_sword",
			PriceCoins:      350,
			PriceCentsCNY:   900,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "vfx_thunder_auspicious_dragon",
			Title:           "掌心雷与符阵 · 瑞雷金龙祥云特效",
			Description:     "局内弹幕与雷印染上明金翡翠瑞光，全队可见，纯视觉无伤害变化。",
			Category:        "vfx_skin",
			PreviewSpriteID: "abilities__icon_thunder",
			PriceCoins:      420,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "banner_spring_caishen",
			Title:           "入场战旗 · 招财进宝旗",
			Description:     "联机准备与结算界面展示专属道家新春入场旗帜。",
			Category:        "banner",
			PreviewSpriteID: "preserved-ui__tassel",
			PriceCoins:      220,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "mvp_pose_lantern_salute",
			Title:           "MVP 结算动作 · 抱拳贺岁",
			Description:     "结算展示专属道家 Q 版拱手贺岁动作，纯视觉表现。",
			Category:        "mvp_pose",
			PreviewSpriteID: "preserved-ui__title_plate",
			PriceCoins:      220,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "frame_golden_cloud",
			Title:           "头像框 · 祥云金玉框",
			Description:     "道家宣纸金边头像装饰框。",
			Category:        "avatar_frame",
			PreviewSpriteID: "preserved-ui__portrait_ring",
			PriceCoins:      150,
			PriceCentsCNY:   300,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "emote_pack_spring_coop",
			Title:           "联机快捷表情包 · 喜气道童",
			Description:     "含「抱拳」「发元宝」「快救救我」「干得漂亮」四枚联机互动表情。",
			Category:        "emote_pack",
			PreviewSpriteID: "preserved-ui__notice_icon",
			PriceCoins:      180,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "bundle_spring_grand_set",
			Title:           "新春合家欢外观合集包（7 折直购）",
			Description:     "内含招财灯会庭院主题 + 青云道童招财装 + 金元宝特效 + 喜气表情包，明码组合直购，0 数值加成。",
			Category:        "bundle",
			PreviewSpriteID: "branding__yifu-zhen-wanyao-logo-primary",
			PriceCoins:      1100,
			PriceCentsCNY:   2800,
			BundleItemIDs:   []string{"theme_spring_golden_courtyard", "skin_daotong_spring_gold", "vfx_talisman_golden_ingot", "emote_pack_spring_coop"},
			SupportsGifting: true,
			SharesWithSquad: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "bundle_five_blessings_coop",
			Title:           "五福临门 · 五人开黑典藏合集（65 折直购）",
			Description:     "内含招财灯会全队主题 + 金元宝特效 + 桃花御剑特效 + 赤焰符师与玉衡剑侠新春装 + 喜气表情包，0 数值加成。",
			Category:        "bundle",
			PreviewSpriteID: "preserved-ui__lantern",
			PriceCoins:      1480,
			PriceCentsCNY:   3800,
			BundleItemIDs:   []string{"theme_spring_golden_courtyard", "vfx_talisman_golden_ingot", "vfx_sword_peach_blossom", "skin_huofu_caishen_robe", "skin_jianxia_jade_spring", "emote_pack_spring_coop"},
			SupportsGifting: true,
			SharesWithSquad: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "dlc_classic_heroes_gallery",
			Title:           "内容扩展 DLC · 名著群英秘境篇（房主共享全队）",
			Description:     "PC/主机/移动通用内容扩展包：解锁新秘境图鉴与名著群英词缀；开黑房主拥有后全队 5 人均可共同进入体验（0 数值加成）。",
			Category:        "dlc_pack",
			PreviewSpriteID: "preserved-ui__icon_pavilion",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			SharesWithSquad: true,
			NeverExpires:    true,
		},
	}
}

func DefaultTravelPassTiers() []PassTier {
	return []PassTier{
		{Level: 1, RequiredXp: 100, FreeRewardTitle: "招财灵币 x60", FreeRewardCoins: 60, PaidRewardTitle: "祥云金玉头像框", PaidRewardItemID: "frame_golden_cloud"},
		{Level: 2, RequiredXp: 240, FreeRewardTitle: "招财灵币 x80", FreeRewardCoins: 80, PaidRewardTitle: "喜气道童快捷表情包", PaidRewardItemID: "emote_pack_spring_coop"},
		{Level: 3, RequiredXp: 420, FreeRewardTitle: "招财灵币 x100", FreeRewardCoins: 100, PaidRewardTitle: "招财进宝入场战旗", PaidRewardItemID: "banner_spring_caishen"},
		{Level: 4, RequiredXp: 650, FreeRewardTitle: "招财灵币 x120", FreeRewardCoins: 120, PaidRewardTitle: "抱拳贺岁 MVP 动作", PaidRewardItemID: "mvp_pose_lantern_salute"},
		{Level: 5, RequiredXp: 920, FreeRewardTitle: "金元宝符阵特效（免费可肝满）", FreeRewardItemID: "vfx_talisman_golden_ingot", PaidRewardTitle: "招财灯会全队共享庭院主题", PaidRewardItemID: "theme_spring_golden_courtyard"},
	}
}

// ValidateCatalog 启动期与单测强制执行的“零数值 + 零抽卡 + 零拒审文案”守门函数。
func ValidateCatalog(items []CatalogItem, tiers []PassTier) error {
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		if it.ItemID == "" {
			return errors.New("catalog item missing itemId")
		}
		if seen[it.ItemID] {
			return fmt.Errorf("duplicate catalog itemId: %s", it.ItemID)
		}
		seen[it.ItemID] = true
		if it.CombatBonus != 0 || it.AttackBonus != 0 || it.HpBonus != 0 || it.SpeedBonus != 0 {
			return fmt.Errorf("zero-p2w violation on item %s: non-zero combat stat", it.ItemID)
		}
		if it.IsGacha {
			return fmt.Errorf("no-gacha violation on item %s: gacha lootboxes forbidden", it.ItemID)
		}
		combined := it.Title + " " + it.Description
		for _, bad := range forbiddenReviewWords {
			if strings.Contains(combined, bad) {
				return fmt.Errorf("store compliance violation on item %s: forbidden word %q", it.ItemID, bad)
			}
		}
	}
	for _, t := range tiers {
		if t.CombatBonus != 0 {
			return fmt.Errorf("zero-p2w violation on travel pass tier %d", t.Level)
		}
	}
	return nil
}
