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
	ItemID                 string   `json:"itemId"`
	Title                  string   `json:"title"`
	Description            string   `json:"description"`
	Category               string   `json:"category"` // "hero_skin" | "vfx_skin" | "pet_skin" | "taunt_banner" | "room_theme" | "formation_skin" | "card_frame" | "damage_style" | "settlement_seal" | "banner" | "mvp_pose" | "avatar_frame" | "title" | "chat_bubble" | "emote_pack" | "celebration" | "convenience" | "bundle" | "perm_ad_free_card" | "light_card" | "travel_pass" | "dlc_pack"
	PreviewSpriteID        string   `json:"previewSpriteId"`
	PriceCoins             int      `json:"priceCoins"`             // 可靠正常游玩获得的招财灵币直接兑换（0表示现金直购项）
	PriceCentsCNY          int      `json:"priceCentsCny"`          // 明码标价人民币分（如 1800 = 18元）
	BundleItemIDs          []string `json:"bundleItemIds"`          // 组合包展开项
	BundleDiscountBps      int      `json:"bundleDiscountBps"`      // 套装按缺口补齐折扣万分比（如 7000 = 7 折）
	OwnedInBundleCount     int      `json:"ownedInBundleCount"`     // 玩家视图动态字段：套装内已拥有件数
	EffectivePriceCoins    int      `json:"effectivePriceCoins"`    // 玩家视图动态字段：按缺口折算后的灵币价
	EffectivePriceCentsCNY int      `json:"effectivePriceCentsCny"` // 玩家视图动态字段：按缺口折算后的人民币分
	MissingItemIDs         []string `json:"missingItemIds"`         // 玩家视图动态字段：套装内尚未拥有的成员列表
	SupportsGifting        bool     `json:"supportsGifting"`        // 支持好友赠礼裂变
	SharesWithSquad        bool     `json:"sharesWithSquad"`        // 房间/共鸣主题一人拥有全队共享视觉
	SupportsTrial          bool     `json:"supportsTrial"`          // 支持 1 小时免费试穿种草（0 数值，每件终身 1 次）
	Consumable             bool     `json:"consumable"`             // 可复购社交气氛耗材（如全队招财礼炮/仙茶席）
	CombatBonus            int      `json:"combatBonus"`            // 硬红线：必须恒为 0
	AttackBonus            int      `json:"attackBonus"`            // 硬红线：必须恒为 0
	HpBonus                int      `json:"hpBonus"`                // 硬红线：必须恒为 0
	SpeedBonus             int      `json:"speedBonus"`             // 硬红线：必须恒为 0
	IsGacha                bool     `json:"isGacha"`                // 硬红线：必须恒为 false
	NeverExpires           bool     `json:"neverExpires"`
}

// PassBook 永不绝版游历手记书架分卷定义（多期接力，随时切换，0 战斗数值）。
type PassBook struct {
	PassID        string     `json:"passId"`
	Title         string     `json:"title"`
	Subtitle      string     `json:"subtitle"`
	PriceCentsCNY int        `json:"priceCentsCny"`
	MaxXp         int        `json:"maxXp"`
	NeverExpires  bool       `json:"neverExpires"`
	Tiers         []PassTier `json:"tiers"`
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
			ItemID:          "light_card_monthly",
			Title:           "仙途轻享卡（30天 · 0打卡）",
			Description:     "绝不强制每日签到：30天内每周 3 次任意外观 1 小时试穿、结算纯外观灵币 +20%、额外 +1 套开黑快捷预设槽，0 战斗数值。",
			Category:        "light_card",
			PreviewSpriteID: "preserved-ui__reward_crystal_tile",
			PriceCoins:      0,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			Consumable:      true,
			NeverExpires:    false,
		},
		{
			ItemID:          "light_card_quarterly",
			Title:           "仙途季享卡（90天 · 省¥6 · 0打卡）",
			Description:     "90天轻享特权直省¥6（叠加上限180天）：每周 3 次外观试穿、结算纯外观灵币 +20%、额外 +1 套开黑预设槽，绝无每日打卡。",
			Category:        "light_card",
			PreviewSpriteID: "preserved-ui__badge_compass",
			PriceCoins:      0,
			PriceCentsCNY:   3000,
			SupportsGifting: true,
			Consumable:      true,
			NeverExpires:    false,
		},
		{
			ItemID:          "travel_pass_spring_v1",
			Title:           "第1卷 · 新春招财游历手记（永不过期）",
			Description:     "解锁后永久有效、绝不赛季清零，随时上线正常游玩即可自然累积进度领满全部道家 Q 版外观。",
			Category:        "travel_pass",
			PreviewSpriteID: "preserved-ui__icon_scroll",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "travel_pass_wuyue_v2",
			Title:           "第2卷 · 五岳仙锋游历手记（永不过期）",
			Description:     "书架第 2 卷永久手记：先玩后买、绝不清零，内含八卦金光阵纹、五岳灵玉名片与聚宝仙茶全队共享庭院（0 数值加成）。",
			Category:        "travel_pass",
			PreviewSpriteID: "preserved-ui__badge_taiji",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "travel_pass_classics_v3",
			Title:           "第3卷 · 群英赏灯游历手记（永不过期）",
			Description:     "书架第 3 卷永久手记：先玩后买、绝不清零，含桃花御剑拖尾与三套道家 Q 版新春装扮（0 数值加成）。",
			Category:        "travel_pass",
			PreviewSpriteID: "preserved-ui__badge_lotus",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
			NeverExpires:    true,
		},
		{
			ItemID:          "travel_pass_ten_realms_v4",
			Title:           "第4卷 · 十殿瑞兽游历手记（永不过期）",
			Description:     "书架第 4 卷永久手记：先玩后买、绝不清零，内含金玉贺岁飘字、财神结算朱印与丹炉小玉兔道伴（0 数值加成）。",
			Category:        "travel_pass",
			PreviewSpriteID: "pet_jade_rabbit",
			PriceCoins:      0,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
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
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "theme_immortal_tea_pavilion",
			Title:           "聚宝仙茶庭院主题（全队共享）",
			Description:     "翠竹灯笼、暖金祥云与仙茶雅阁庭院氛围皮肤。房内任一队友拥有或试穿，全队 5 人即刻共享视觉氛围（0 数值加成）。",
			Category:        "room_theme",
			PreviewSpriteID: "preserved-ui__icon_pavilion",
			PriceCoins:      600,
			PriceCentsCNY:   1800,
			SupportsGifting: true,
			SharesWithSquad: true,
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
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
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "pet_gold_toad_cub",
			Title:           "道伴灵宠 · 招财金蟾崽",
			Description:     "局内紧随身旁蹦跳同行、全队 5 人实时可见的招财金蟾小道伴，纯视觉陪伴 0 战斗数值（全员默认送青云小灵狐）。",
			Category:        "pet_skin",
			PreviewSpriteID: "pet_gold_toad_cub",
			PriceCoins:      420,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "pet_nian_lion_cub",
			Title:           "道伴灵宠 · 醒狮年兽崽",
			Description:     "喜庆红金醒狮小年兽局内贴身随行，全队 5 人实时可见，纯视觉陪伴 0 战斗数值加成。",
			Category:        "pet_skin",
			PreviewSpriteID: "pet_nian_lion_cub",
			PriceCoins:      520,
			PriceCentsCNY:   1500,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "pet_jade_rabbit",
			Title:           "道伴灵宠 · 丹炉小玉兔",
			Description:     "怀抱翠玉仙葫的道家小玉兔随行护道，全队 5 人实时可见，纯视觉陪伴 0 战斗数值加成。",
			Category:        "pet_skin",
			PreviewSpriteID: "pet_jade_rabbit",
			PriceCoins:      420,
			PriceCentsCNY:   1200,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "taunt_airdrop_caishen",
			Title:           "斗法空投喜报 · 财神送福旗",
			Description:     "镇妖斗法与阴阳易势满灵气向对手空投精英时，附赠喜庆锣鼓与『恭喜发财！送你一只招财精英』横幅播报，不改变精英任何属性（0 数值）。",
			Category:        "taunt_banner",
			PreviewSpriteID: "preserved-ui__tassel",
			PriceCoins:      180,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "formation_skin_bagua_gold",
			Title:           "脚底阵纹 · 八卦金光瑞纹",
			Description:     "战斗中角色脚底实时旋转金光八卦瑞纹，低干扰高辨识度，纯视觉无数值加成。",
			Category:        "formation_skin",
			PreviewSpriteID: "preserved-ui__badge_compass",
			PriceCoins:      280,
			PriceCentsCNY:   800,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "card_frame_wuyue_jade",
			Title:           "结算名片底纹 · 五岳灵玉笺",
			Description:     "联机结算与开黑战绩卡展示翠玉祥云宣纸金边底纹，纯视觉无数值加成。",
			Category:        "card_frame",
			PreviewSpriteID: "preserved-ui__reward_crystal_tile",
			PriceCoins:      240,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "damage_font_spring_gold",
			Title:           "飘字样式 · 金玉贺岁伤害字",
			Description:     "局内命中妖魔与首领时的伤害跳字升级为温润金玉描边大字，高频清屏爽感，0 伤害加成。",
			Category:        "damage_style",
			PreviewSpriteID: "preserved-ui__reward_coin_tile",
			PriceCoins:      220,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "seal_settlement_caishen",
			Title:           "结算朱印 · 财神御赐福印",
			Description:     "对局结算界面右上角加盖道家朱红招财福印，截图分享自带排面，0 战斗数值。",
			Category:        "settlement_seal",
			PreviewSpriteID: "preserved-ui__badge_taiji",
			PriceCoins:      220,
			PriceCentsCNY:   600,
			SupportsGifting: true,
			SupportsTrial:   true,
			NeverExpires:    true,
		},
		{
			ItemID:          "preset_slot_expand",
			Title:           "轻便利 · 快捷开房方案扩容（2→5套）",
			Description:     "永久将开黑快捷预设槽从免费 2 套扩至 5 套，一键切换英雄/阵法/词缀/模式，0 战斗数值。",
			Category:        "convenience",
			PreviewSpriteID: "preserved-ui__icon_scroll",
			PriceCoins:      240,
			PriceCentsCNY:   600,
			NeverExpires:    true,
		},
		{
			ItemID:          "highlight_vault_expand",
			Title:           "轻便利 · 精彩战绩收藏阁扩容（5→20席）",
			Description:     "永久将精彩战绩收藏位从免费 5 席扩至 20 席，长留无尽破纪录与 5v5 翻盘高光，0 战斗数值。",
			Category:        "convenience",
			PreviewSpriteID: "preserved-ui__title_plate",
			PriceCoins:      240,
			PriceCentsCNY:   600,
			NeverExpires:    true,
		},
		{
			ItemID:          "celebration_firework",
			Title:           "开黑同乐 · 招财红绸礼炮（请全队）",
			Description:     "房间内燃放新春招财礼炮，全房 1~5 名道友每人可沾喜气领 +35 纯外观招财灵币（周领有上限防刷，0 数值加成）。",
			Category:        "celebration",
			PreviewSpriteID: "preserved-ui__reward_mooncake_tile",
			PriceCoins:      90,
			PriceCentsCNY:   300,
			SharesWithSquad: true,
			Consumable:      true,
			NeverExpires:    true,
		},
		{
			ItemID:          "celebration_tea_feast",
			Title:           "开黑同乐 · 聚宝仙茶同乐席（请全队）",
			Description:     "房间内摆开聚宝仙茶席与队友庆功，全房 1~5 名道友每人可领 +70 纯外观招财灵币（周领有上限防刷，0 数值加成）。",
			Category:        "celebration",
			PreviewSpriteID: "preserved-ui__reward_gourd_tile",
			PriceCoins:      180,
			PriceCentsCNY:   600,
			SharesWithSquad: true,
			Consumable:      true,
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
			ItemID:            "bundle_spring_grand_set",
			Title:             "新春合家欢补齐合集包（按缺口 7 折）",
			Description:       "内含招财灯会庭院主题 + 青云道童招财装 + 金元宝特效 + 喜气表情包，已拥有部分自动抵扣仅付差价，0 数值加成。",
			Category:          "bundle",
			PreviewSpriteID:   "branding__yifu-zhen-wanyao-logo-primary",
			PriceCoins:        1100,
			PriceCentsCNY:     2800,
			BundleItemIDs:     []string{"theme_spring_golden_courtyard", "skin_daotong_spring_gold", "vfx_talisman_golden_ingot", "emote_pack_spring_coop"},
			BundleDiscountBps: 7000,
			SupportsGifting:   true,
			SharesWithSquad:   true,
			NeverExpires:      true,
		},
		{
			ItemID:            "bundle_vfx_trio",
			Title:             "万符齐辉 · 三套满屏特效补齐包（按缺口 75 折）",
			Description:       "内含金元宝祥云 + 桃花御剑 + 瑞雷金龙三套满屏特效，已拥有项自动扣除不重复收费，0 数值加成。",
			Category:          "bundle",
			PreviewSpriteID:   "vfx_proj_golden_ingot",
			PriceCoins:        840,
			PriceCentsCNY:     2200,
			BundleItemIDs:     []string{"vfx_talisman_golden_ingot", "vfx_sword_peach_blossom", "vfx_thunder_auspicious_dragon"},
			BundleDiscountBps: 7500,
			SupportsGifting:   true,
			NeverExpires:      true,
		},
		{
			ItemID:            "bundle_pets_trio",
			Title:             "三瑞呈祥 · 灵宠道伴补齐包（按缺口 75 折）",
			Description:       "内含招财金蟾崽 + 醒狮年兽崽 + 丹炉小玉兔三只局内随行道伴，已有灵宠自动抵扣差价，0 战斗数值。",
			Category:          "bundle",
			PreviewSpriteID:   "pet_nian_lion_cub",
			PriceCoins:        1020,
			PriceCentsCNY:     2900,
			BundleItemIDs:     []string{"pet_gold_toad_cub", "pet_nian_lion_cub", "pet_jade_rabbit"},
			BundleDiscountBps: 7500,
			SupportsGifting:   true,
			NeverExpires:      true,
		},
		{
			ItemID:            "bundle_five_blessings_coop",
			Title:             "五福临门 · 五人开黑补齐典藏（按缺口 65 折）",
			Description:       "内含招财灯会全队主题 + 金元宝特效 + 桃花御剑特效 + 赤焰符师与玉衡剑侠新春装 + 喜气表情包，已有自动折算差价，0 数值加成。",
			Category:          "bundle",
			PreviewSpriteID:   "preserved-ui__lantern",
			PriceCoins:        1480,
			PriceCentsCNY:     3800,
			BundleItemIDs:     []string{"theme_spring_golden_courtyard", "vfx_talisman_golden_ingot", "vfx_sword_peach_blossom", "skin_huofu_caishen_robe", "skin_jianxia_jade_spring", "emote_pack_spring_coop"},
			BundleDiscountBps: 6500,
			SupportsGifting:   true,
			SharesWithSquad:   true,
			NeverExpires:      true,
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
		{
			ItemID:            "dlc_ten_realms_expedition",
			Title:             "内容扩展 DLC · 十殿奇境秘境篇（房主共享全队）",
			Description:       "一人买断全队 5 人共享进入十殿奇境主题房，并附赠金玉贺岁飘字与财神结算朱印（已有项自动按 8 折折算，0 战斗数值）。",
			Category:          "dlc_pack",
			PreviewSpriteID:   "preserved-ui__badge_taiji",
			PriceCoins:        0,
			PriceCentsCNY:     1800,
			BundleItemIDs:     []string{"damage_font_spring_gold", "seal_settlement_caishen"},
			BundleDiscountBps: 8000,
			SharesWithSquad:   true,
			NeverExpires:      true,
		},
		{
			ItemID:            "dlc_founder_archive_pack",
			Title:             "初灯典藏全卷合集 DLC（3 卷手记 + 仙茶庭院）",
			Description:       "透明标价一次性典藏包：解锁全部 3 卷永不过期游历手记，并附聚宝仙茶全队共享庭院与八卦金光阵纹（已有项自动折算，0 数值加成）。",
			Category:          "dlc_pack",
			PreviewSpriteID:   "preserved-ui__badge_compass",
			PriceCoins:        0,
			PriceCentsCNY:     4800,
			BundleItemIDs:     []string{"travel_pass_spring_v1", "travel_pass_wuyue_v2", "travel_pass_classics_v3", "theme_immortal_tea_pavilion", "formation_skin_bagua_gold"},
			BundleDiscountBps: 7500,
			SharesWithSquad:   true,
			NeverExpires:      true,
		},
	}
}

func DefaultTravelPassTiers() []PassTier {
	return DefaultTravelPassBooks()[0].Tiers
}

// DefaultTravelPassBooks 返回永不绝版多卷游历手记书架（全部永不过期、绝不清零、0 战斗数值）。
func DefaultTravelPassBooks() []PassBook {
	return []PassBook{
		{
			PassID:        "travel_pass_spring_v1",
			Title:         "第1卷 · 新春招财游历手记（永不过期）",
			Subtitle:      "金元宝特效 · 招财灯会全队庭院",
			PriceCentsCNY: 1800,
			MaxXp:         920,
			NeverExpires:  true,
			Tiers: []PassTier{
				{Level: 1, RequiredXp: 100, FreeRewardTitle: "招财灵币 x60", FreeRewardCoins: 60, PaidRewardTitle: "祥云金玉头像框", PaidRewardItemID: "frame_golden_cloud"},
				{Level: 2, RequiredXp: 240, FreeRewardTitle: "招财灵币 x80", FreeRewardCoins: 80, PaidRewardTitle: "喜气道童快捷表情包", PaidRewardItemID: "emote_pack_spring_coop"},
				{Level: 3, RequiredXp: 420, FreeRewardTitle: "招财灵币 x100", FreeRewardCoins: 100, PaidRewardTitle: "招财进宝入场战旗", PaidRewardItemID: "banner_spring_caishen"},
				{Level: 4, RequiredXp: 650, FreeRewardTitle: "招财灵币 x120", FreeRewardCoins: 120, PaidRewardTitle: "抱拳贺岁 MVP 动作", PaidRewardItemID: "mvp_pose_lantern_salute"},
				{Level: 5, RequiredXp: 920, FreeRewardTitle: "金元宝符阵特效（免费可满）", FreeRewardItemID: "vfx_talisman_golden_ingot", PaidRewardTitle: "招财灯会全队共享庭院主题", PaidRewardItemID: "theme_spring_golden_courtyard"},
			},
		},
		{
			PassID:        "travel_pass_wuyue_v2",
			Title:         "第2卷 · 五岳仙锋游历手记（永不过期）",
			Subtitle:      "八卦金光阵纹 · 聚宝仙茶全队庭院",
			PriceCentsCNY: 1800,
			MaxXp:         920,
			NeverExpires:  true,
			Tiers: []PassTier{
				{Level: 1, RequiredXp: 100, FreeRewardTitle: "招财灵币 x60", FreeRewardCoins: 60, PaidRewardTitle: "五岳灵玉名片底纹", PaidRewardItemID: "card_frame_wuyue_jade"},
				{Level: 2, RequiredXp: 240, FreeRewardTitle: "招财灵币 x80", FreeRewardCoins: 80, PaidRewardTitle: "招财灵币 x120（可请全队礼炮）", PaidRewardCoins: 120},
				{Level: 3, RequiredXp: 420, FreeRewardTitle: "招财灵币 x100", FreeRewardCoins: 100, PaidRewardTitle: "赤焰符师 · 财神纳福袍", PaidRewardItemID: "skin_huofu_caishen_robe"},
				{Level: 4, RequiredXp: 650, FreeRewardTitle: "招财灵币 x120", FreeRewardCoins: 120, PaidRewardTitle: "八卦金光脚底阵纹", PaidRewardItemID: "formation_skin_bagua_gold"},
				{Level: 5, RequiredXp: 920, FreeRewardTitle: "瑞雷金龙祥云特效（免费可满）", FreeRewardItemID: "vfx_thunder_auspicious_dragon", PaidRewardTitle: "聚宝仙茶全队共享庭院主题", PaidRewardItemID: "theme_immortal_tea_pavilion"},
			},
		},
		{
			PassID:        "travel_pass_classics_v3",
			Title:         "第3卷 · 群英赏灯游历手记（永不过期）",
			Subtitle:      "桃花御剑拖尾 · 三英雄新春装",
			PriceCentsCNY: 1800,
			MaxXp:         920,
			NeverExpires:  true,
			Tiers: []PassTier{
				{Level: 1, RequiredXp: 100, FreeRewardTitle: "招财灵币 x60", FreeRewardCoins: 60, PaidRewardTitle: "清荷灵医 · 花灯祈福装", PaidRewardItemID: "skin_lingyi_lotus_lantern"},
				{Level: 2, RequiredXp: 240, FreeRewardTitle: "招财灵币 x80", FreeRewardCoins: 80, PaidRewardTitle: "招财灵币 x140", PaidRewardCoins: 140},
				{Level: 3, RequiredXp: 420, FreeRewardTitle: "招财灵币 x100", FreeRewardCoins: 100, PaidRewardTitle: "玉衡剑侠 · 翠玉贺春装", PaidRewardItemID: "skin_jianxia_jade_spring"},
				{Level: 4, RequiredXp: 650, FreeRewardTitle: "招财灵币 x120", FreeRewardCoins: 120, PaidRewardTitle: "玄霆道人 · 瑞雷迎春装", PaidRewardItemID: "skin_leixiu_thunder_caishen"},
				{Level: 5, RequiredXp: 920, FreeRewardTitle: "桃花御剑新春拖尾（免费可满）", FreeRewardItemID: "vfx_sword_peach_blossom", PaidRewardTitle: "招财灵币 x260（纯外观货币）", PaidRewardCoins: 260},
			},
		},
		{
			PassID:        "travel_pass_ten_realms_v4",
			Title:         "第4卷 · 十殿瑞兽游历手记（永不过期）",
			Subtitle:      "金玉飘字 · 财神朱印 · 丹炉玉兔",
			PriceCentsCNY: 1800,
			MaxXp:         920,
			NeverExpires:  true,
			Tiers: []PassTier{
				{Level: 1, RequiredXp: 100, FreeRewardTitle: "招财灵币 x60", FreeRewardCoins: 60, PaidRewardTitle: "金玉贺岁伤害飘字样式", PaidRewardItemID: "damage_font_spring_gold"},
				{Level: 2, RequiredXp: 240, FreeRewardTitle: "招财灵币 x80", FreeRewardCoins: 80, PaidRewardTitle: "斗法空投喜报 · 财神送福旗", PaidRewardItemID: "taunt_airdrop_caishen"},
				{Level: 3, RequiredXp: 420, FreeRewardTitle: "招财灵币 x100", FreeRewardCoins: 100, PaidRewardTitle: "财神御赐结算朱印", PaidRewardItemID: "seal_settlement_caishen"},
				{Level: 4, RequiredXp: 650, FreeRewardTitle: "招财灵币 x120", FreeRewardCoins: 120, PaidRewardTitle: "招财灵币 x160（纯外观货币）", PaidRewardCoins: 160},
				{Level: 5, RequiredXp: 920, FreeRewardTitle: "招财灵币 x200（免费可满）", FreeRewardCoins: 200, PaidRewardTitle: "道伴灵宠 · 丹炉小玉兔", PaidRewardItemID: "pet_jade_rabbit"},
			},
		},
	}
}

// ValidatePassBooks 校验全部多卷永不过期游历手记的 0 数值、永不过期与文案合规性。
func ValidatePassBooks(items []CatalogItem, books []PassBook) error {
	itemByID := make(map[string]CatalogItem, len(items))
	for _, it := range items {
		itemByID[it.ItemID] = it
	}
	seen := make(map[string]bool, len(books))
	for _, b := range books {
		if b.PassID == "" {
			return errors.New("pass book missing passId")
		}
		if seen[b.PassID] {
			return fmt.Errorf("duplicate pass book: %s", b.PassID)
		}
		seen[b.PassID] = true
		if !b.NeverExpires {
			return fmt.Errorf("pass book %s violates never-expiring rule", b.PassID)
		}
		if _, ok := itemByID[b.PassID]; !ok {
			return fmt.Errorf("pass book %s missing matching catalog SKU", b.PassID)
		}
		if err := ValidateCatalog(items, b.Tiers); err != nil {
			return err
		}
		for _, t := range b.Tiers {
			if t.FreeRewardItemID != "" {
				if _, ok := itemByID[t.FreeRewardItemID]; !ok {
					return fmt.Errorf("pass book %s tier %d references unknown free item %s", b.PassID, t.Level, t.FreeRewardItemID)
				}
			}
			if t.PaidRewardItemID != "" {
				if _, ok := itemByID[t.PaidRewardItemID]; !ok {
					return fmt.Errorf("pass book %s tier %d references unknown paid item %s", b.PassID, t.Level, t.PaidRewardItemID)
				}
			}
		}
	}
	return nil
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
