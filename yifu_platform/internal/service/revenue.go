package service

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/monetization"
)

const (
	cosmeticTrialDurationSec  = 3600 // 1 小时免费试穿种草（0 数值，到期自动还原）
	lightCardWeeklyTrialQuota = 3    // 仙途轻享卡每周可重复实战试穿额度（UTC+8 周一 05:00 重置，绝无每日打卡）
	maxLightCardDays          = 180  // 仙途轻享/季享卡剩余时长叠加上限（防误购无限叠加）
	adBagWeeklyCap            = 14   // 小游戏自愿观影礼袋每周上限（UTC+8 周一 05:00 重置，无日清）
	adTrialExtendWeeklyCap    = 7    // 小游戏自愿观影续 1 小时试穿每周上限（0 通胀促转化）
	freePresetSlots           = 2    // 免费开黑快捷方案槽数量
	expandedPresetSlots       = 5    // 扩容后永久开黑快捷方案槽数量（轻享卡生效期再 +1）
	freeHighlightSlots        = 5    // 免费精彩战绩收藏位
	expandedHighlightSlots    = 20   // 扩容后精彩战绩收藏位
	maxRecentMatches          = 6    // 自动保留最近 6 场战绩供一键收藏
	celebrationDurationSec    = 180  // 开黑同乐礼炮/仙茶席房间停留 180 秒
	maxActiveRoomCelebrations = 3    // 单房同时最多 3 场同乐庆典防刷屏
	weeklyCelebrationCoinCap  = 300  // 每账号每周庆典沾喜气灵币上限（UTC+8 周一 05:00 重置，无日清打卡）
)

func currentWeekIndex(now time.Time) int {
	const mondayFiveAmUtc8Offset = int64(3*86400 + 21*3600)
	sec := now.UTC().Unix() - mondayFiveAmUtc8Offset
	week := int(sec / (7 * 86400))
	if week < 0 {
		return 0
	}
	return week
}

// --- 1. 永不绝版多卷游历手记书架（先玩后买、随时切换、单卷加点防刷穿、满级自动顺延） ---

func (s *PlatformService) findPassBook(passID string) *monetization.PassBook {
	for i := range s.passBooks {
		if s.passBooks[i].PassID == passID {
			return &s.passBooks[i]
		}
	}
	return nil
}

func (s *PlatformService) ensurePassProgressesLocked(p *domain.PlayerProfile) {
	if p == nil || len(s.passBooks) == 0 {
		return
	}
	byID := make(map[string]*domain.TravelPassProgress, len(p.PassProgresses))
	for i := range p.PassProgresses {
		byID[p.PassProgresses[i].PassID] = &p.PassProgresses[i]
	}
	ordered := make([]domain.TravelPassProgress, 0, len(s.passBooks))
	for idx, b := range s.passBooks {
		if existing, ok := byID[b.PassID]; ok {
			cp := *existing
			if cp.ClaimedFreeLevels == nil {
				cp.ClaimedFreeLevels = []int{}
			}
			if cp.ClaimedPaidLevels == nil {
				cp.ClaimedPaidLevels = []int{}
			}
			if slices.Contains(p.OwnedItemIDs, b.PassID) {
				cp.Unlocked = true
			}
			ordered = append(ordered, cp)
		} else {
			prog := domain.TravelPassProgress{
				PassID:            b.PassID,
				Unlocked:          slices.Contains(p.OwnedItemIDs, b.PassID),
				ClaimedFreeLevels: []int{},
				ClaimedPaidLevels: []int{},
			}
			// 兼容旧存档：把旧单本战令进度无缝迁移到第 1 卷
			if idx == 0 && (p.TravelPassXp > 0 || p.TravelPassUnlocked || len(p.ClaimedFreeLevels) > 0 || len(p.ClaimedPaidLevels) > 0) {
				prog.Xp = p.TravelPassXp
				prog.Unlocked = prog.Unlocked || p.TravelPassUnlocked
				prog.ClaimedFreeLevels = append([]int(nil), p.ClaimedFreeLevels...)
				prog.ClaimedPaidLevels = append([]int(nil), p.ClaimedPaidLevels...)
			}
			ordered = append(ordered, prog)
		}
	}
	p.PassProgresses = ordered
	if s.findPassBook(p.ActivePassID) == nil {
		p.ActivePassID = s.passBooks[0].PassID
	}
	s.syncLegacyPassFieldsLocked(p)
}

func (s *PlatformService) findPlayerPassProgressLocked(p *domain.PlayerProfile, passID string) *domain.TravelPassProgress {
	s.ensurePassProgressesLocked(p)
	if passID == "" {
		passID = p.ActivePassID
	}
	for i := range p.PassProgresses {
		if p.PassProgresses[i].PassID == passID {
			return &p.PassProgresses[i]
		}
	}
	return &p.PassProgresses[0]
}

func (s *PlatformService) syncLegacyPassFieldsLocked(p *domain.PlayerProfile) {
	if len(p.PassProgresses) == 0 {
		return
	}
	active := &p.PassProgresses[0]
	for i := range p.PassProgresses {
		if p.PassProgresses[i].PassID == p.ActivePassID {
			active = &p.PassProgresses[i]
			break
		}
	}
	p.TravelPassUnlocked = active.Unlocked
	p.TravelPassXp = active.Xp
	p.ClaimedFreeLevels = append([]int(nil), active.ClaimedFreeLevels...)
	p.ClaimedPaidLevels = append([]int(nil), active.ClaimedPaidLevels...)
}

// creditTravelPassXpLocked 严格只给当前选定的 1 本在研手记加点（杜绝 1 局同时刷多本）；
// 若当前卷已满级，多余经验自动顺延注入下一本未满手记，保证玩家绝不白打。
func (s *PlatformService) creditTravelPassXpLocked(p *domain.PlayerProfile, xp int) {
	if xp <= 0 || len(s.passBooks) == 0 {
		return
	}
	s.ensurePassProgressesLocked(p)
	rem := xp
	activeIdx := 0
	for i := range s.passBooks {
		if s.passBooks[i].PassID == p.ActivePassID {
			activeIdx = i
			break
		}
	}
	for step := 0; step < len(s.passBooks) && rem > 0; step++ {
		idx := (activeIdx + step) % len(s.passBooks)
		book := s.passBooks[idx]
		prog := &p.PassProgresses[idx]
		need := book.MaxXp - prog.Xp
		if need <= 0 {
			continue
		}
		if step > 0 {
			p.ActivePassID = book.PassID
		}
		add := minInt(rem, need)
		prog.Xp += add
		rem -= add
	}
	s.syncLegacyPassFieldsLocked(p)
}

func (s *PlatformService) buildPassStatusLocked(p *domain.PlayerProfile, requestedPassID string) domain.TravelPassStatusResponse {
	s.ensurePassProgressesLocked(p)
	viewID := requestedPassID
	if s.findPassBook(viewID) == nil {
		viewID = p.ActivePassID
	}
	book := s.findPassBook(viewID)
	prog := s.findPlayerPassProgressLocked(p, viewID)

	books := make([]domain.TravelPassBookView, 0, len(s.passBooks))
	for i, b := range s.passBooks {
		pr := p.PassProgresses[i]
		claimable := 0
		for _, t := range b.Tiers {
			if pr.Xp >= t.RequiredXp {
				if !slices.Contains(pr.ClaimedFreeLevels, t.Level) {
					claimable++
				}
				if pr.Unlocked && !slices.Contains(pr.ClaimedPaidLevels, t.Level) {
					claimable++
				}
			}
		}
		books = append(books, domain.TravelPassBookView{
			PassID:         b.PassID,
			Title:          b.Title,
			Subtitle:       b.Subtitle,
			PriceCentsCNY:  b.PriceCentsCNY,
			MaxXp:          b.MaxXp,
			CurrentXp:      pr.Xp,
			Unlocked:       pr.Unlocked,
			Active:         b.PassID == p.ActivePassID,
			NeverExpires:   true,
			ClaimableCount: claimable,
		})
	}
	return domain.TravelPassStatusResponse{
		Ok:                true,
		PassID:            book.PassID,
		ActivePassID:      p.ActivePassID,
		Title:             book.Title,
		PriceCentsCNY:     book.PriceCentsCNY,
		MaxXp:             book.MaxXp,
		NeverExpires:      true,
		ExpiresAtUnix:     0,
		Unlocked:          prog.Unlocked,
		CurrentXp:         prog.Xp,
		ClaimedFreeLevels: append([]int(nil), prog.ClaimedFreeLevels...),
		ClaimedPaidLevels: append([]int(nil), prog.ClaimedPaidLevels...),
		Tiers:             append([]monetization.PassTier(nil), book.Tiers...),
		Books:             books,
	}
}

func (s *PlatformService) SelectActiveTravelPass(req domain.SelectPassRequest) (domain.TravelPassStatusResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.TravelPassStatusResponse{}, errors.New("player not found")
	}
	if s.findPassBook(req.PassID) == nil {
		return domain.TravelPassStatusResponse{}, errors.New("travel pass book not found")
	}
	s.ensurePassProgressesLocked(p)
	p.ActivePassID = req.PassID
	s.syncLegacyPassFieldsLocked(p)
	s.incEventLocked("travel_pass_switch_book")
	s.persistLocked()
	return s.buildPassStatusLocked(p, req.PassID), nil
}

// --- 2. Steam 式套装按缺口自动折算补齐包（绝不对已拥有项重复收费） ---

func (s *PlatformService) quoteCatalogItemLocked(p *domain.PlayerProfile, item monetization.CatalogItem) monetization.CatalogItem {
	out := item
	out.BundleItemIDs = append([]string(nil), item.BundleItemIDs...)
	out.MissingItemIDs = []string{}
	out.EffectivePriceCoins = item.PriceCoins
	out.EffectivePriceCentsCNY = item.PriceCentsCNY
	if len(item.BundleItemIDs) == 0 {
		return out
	}
	if p == nil {
		out.MissingItemIDs = append([]string(nil), item.BundleItemIDs...)
		return out
	}

	missing := make([]string, 0, len(item.BundleItemIDs))
	missingCoinsSum := 0
	missingCentsSum := 0
	allBundleCentsSum := 0
	for _, memberID := range item.BundleItemIDs {
		if m, ok := s.catalogByID[memberID]; ok {
			allBundleCentsSum += m.PriceCentsCNY
		}
		if slices.Contains(p.OwnedItemIDs, memberID) {
			continue
		}
		missing = append(missing, memberID)
		if m, ok := s.catalogByID[memberID]; ok {
			missingCoinsSum += m.PriceCoins
			missingCentsSum += m.PriceCentsCNY
		}
	}
	ownedCount := len(item.BundleItemIDs) - len(missing)
	out.OwnedInBundleCount = ownedCount
	out.MissingItemIDs = missing
	// 若 DLC 本身定价高于附赠外观总价，差额即为 DLC 秘境共享本身底价，保证补齐报价单调递减
	dlcCoreCents := 0
	if item.Category == "dlc_pack" && item.PriceCentsCNY > allBundleCentsSum && !slices.Contains(p.OwnedItemIDs, item.ItemID) {
		dlcCoreCents = item.PriceCentsCNY - allBundleCentsSum
	}

	if len(missing) == 0 {
		if dlcCoreCents > 0 {
			out.MissingItemIDs = []string{item.ItemID}
			out.EffectivePriceCoins = 0
			out.EffectivePriceCentsCNY = dlcCoreCents
			return out
		}
		out.EffectivePriceCoins = 0
		out.EffectivePriceCentsCNY = 0
		return out
	}
	if ownedCount == 0 {
		return out
	}

	bps := item.BundleDiscountBps
	if bps <= 0 || bps > 10000 {
		bps = 8000
	}
	if item.PriceCentsCNY > 0 && missingCentsSum > 0 {
		effCents := dlcCoreCents + (missingCentsSum*bps+9999)/10000
		if effCents < 100 {
			effCents = 100
		}
		if effCents > item.PriceCentsCNY {
			effCents = item.PriceCentsCNY
		}
		out.EffectivePriceCentsCNY = effCents
	}
	if item.PriceCoins > 0 && missingCoinsSum > 0 {
		effCoins := (missingCoinsSum*bps + 9999) / 10000
		if effCoins < 1 {
			effCoins = 1
		}
		if effCoins > item.PriceCoins {
			effCoins = item.PriceCoins
		}
		out.EffectivePriceCoins = effCoins
	}
	return out
}

// --- 3. 1 小时免费试穿种草（先爽后买，直接透传现有战斗票据，0 战斗数值） ---

func pruneExpiredTrialsLocked(p *domain.PlayerProfile, nowUnix int64) {
	if p == nil || len(p.ActiveTrials) == 0 {
		return
	}
	kept := p.ActiveTrials[:0]
	for _, t := range p.ActiveTrials {
		if t.ExpiresAtUnix > nowUnix {
			kept = append(kept, t)
		}
	}
	p.ActiveTrials = kept
}

func activeTrialItemForCategory(p *domain.PlayerProfile, category string, nowUnix int64) string {
	if p == nil {
		return ""
	}
	for _, t := range p.ActiveTrials {
		if t.Category == category && t.ExpiresAtUnix > nowUnix {
			return t.ItemID
		}
	}
	return ""
}

func clearTrialForCategoryLocked(p *domain.PlayerProfile, category string) {
	if p == nil || len(p.ActiveTrials) == 0 {
		return
	}
	kept := p.ActiveTrials[:0]
	for _, t := range p.ActiveTrials {
		if t.Category != category {
			kept = append(kept, t)
		}
	}
	p.ActiveTrials = kept
}

func (s *PlatformService) StartCosmeticTrial(req domain.StartTrialRequest, now time.Time) (domain.StartTrialResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.StartTrialResponse{}, errors.New("player not found")
	}
	item, ok := s.catalogByID[req.ItemID]
	if !ok {
		return domain.StartTrialResponse{}, errors.New("catalog item not found")
	}
	if !item.SupportsTrial || item.CombatBonus != 0 || item.IsGacha {
		return domain.StartTrialResponse{}, errors.New("item does not support free trial")
	}
	if slices.Contains(p.OwnedItemIDs, item.ItemID) {
		return domain.StartTrialResponse{}, errors.New("item already owned")
	}

	nowUnix := now.Unix()
	week := currentWeekIndex(now)
	if p.LightCardTrialWeekKey != week {
		p.LightCardTrialWeekKey = week
		p.LightCardWeeklyTrialsUsed = 0
	}
	usedLightCardQuota := false
	if slices.Contains(p.TrialUsedItemIDs, item.ItemID) {
		if p.LightCardExpiresAtUnix > nowUnix && p.LightCardWeeklyTrialsUsed < lightCardWeeklyTrialQuota {
			p.LightCardWeeklyTrialsUsed++
			usedLightCardQuota = true
		} else {
			return domain.StartTrialResponse{}, errors.New("free trial already used for this item")
		}
	} else {
		p.TrialUsedItemIDs = append(p.TrialUsedItemIDs, item.ItemID)
	}

	pruneExpiredTrialsLocked(p, nowUnix)
	clearTrialForCategoryLocked(p, item.Category)
	expUnix := now.Add(time.Duration(cosmeticTrialDurationSec) * time.Second).Unix()
	p.ActiveTrials = append(p.ActiveTrials, domain.ActiveTrial{
		ItemID:        item.ItemID,
		Category:      item.Category,
		ExpiresAtUnix: expUnix,
	})

	s.refreshPlayerRoomsLocked(p)
	s.incEventLocked("cosmetic_free_trial_start")
	s.persistLocked()

	msg := fmt.Sprintf("已免费开启【%s】1 小时实战试穿（0 数值加成，到期自动还原）！", item.Title)
	if usedLightCardQuota {
		msg = fmt.Sprintf("仙途轻享卡生效：已开启【%s】1 小时实战试穿（本周轻享试穿 %d/%d，0 数值）！", item.Title, p.LightCardWeeklyTrialsUsed, lightCardWeeklyTrialQuota)
	}
	return domain.StartTrialResponse{
		Ok:                 true,
		ItemID:             item.ItemID,
		Category:           item.Category,
		DurationSec:        cosmeticTrialDurationSec,
		ExpiresAtUnix:      expUnix,
		CombatBonusGranted: 0,
		Message:            msg,
		Profile:            cloneProfile(p),
	}, nil
}

// --- 4. 开黑同乐庆典：房间放招财礼炮 / 摆聚宝仙茶席（小额复购情绪引擎 + 周上限防刷） ---

func celebrationRewardCoins(itemID string) (int, bool) {
	switch itemID {
	case "celebration_firework":
		return 35, true
	case "celebration_tea_feast":
		return 70, true
	default:
		return 0, false
	}
}

func pruneExpiredCelebrationsLocked(room *domain.RoomView, nowUnix int64) {
	if room == nil || len(room.Celebrations) == 0 {
		return
	}
	kept := room.Celebrations[:0]
	for _, c := range room.Celebrations {
		if c.ExpiresAtUnix > nowUnix {
			kept = append(kept, c)
		}
	}
	room.Celebrations = kept
}

func (s *PlatformService) CastRoomCelebration(req domain.RoomCelebrateRequest, now time.Time) (domain.RoomCelebrateResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.RoomCelebrateResponse{}, errors.New("player not found")
	}
	room, ok := s.rooms[req.RoomID]
	if !ok {
		return domain.RoomCelebrateResponse{}, errors.New("room not found")
	}
	if room.Status == "finished" {
		return domain.RoomCelebrateResponse{}, errors.New("room already finished")
	}
	isMember := false
	for _, m := range room.Members {
		if m.PlayerID == p.PlayerID {
			isMember = true
			break
		}
	}
	if !isMember {
		return domain.RoomCelebrateResponse{}, errors.New("player is not in this room")
	}
	item, ok := s.catalogByID[req.ItemID]
	rewardCoins, validCel := celebrationRewardCoins(req.ItemID)
	if !ok || !validCel || !item.Consumable || item.CombatBonus != 0 {
		return domain.RoomCelebrateResponse{}, errors.New("unsupported celebration item")
	}

	if req.PlatformReceipt != "" {
		if _, dup := s.processedReceipts[req.PlatformReceipt]; dup {
			return domain.RoomCelebrateResponse{}, errors.New("duplicate celebration receipt")
		}
	}
	nowUnix := now.Unix()
	pruneExpiredCelebrationsLocked(room, nowUnix)
	if len(room.Celebrations) >= maxActiveRoomCelebrations {
		return domain.RoomCelebrateResponse{}, errors.New("room already has maximum active celebrations, please wait")
	}
	if req.PayWithCoins {
		if p.FestiveCoins < item.PriceCoins {
			return domain.RoomCelebrateResponse{}, errors.New("insufficient festive coins")
		}
		p.FestiveCoins -= item.PriceCoins
	}

	s.seq++
	cel := domain.RoomCelebration{
		CelebrationID:    fmt.Sprintf("cel_%d_%s", s.seq, randomHex(3)),
		ItemID:           item.ItemID,
		Title:            item.Title,
		CasterPlayerID:   p.PlayerID,
		CasterNickname:   p.Nickname,
		RewardCoins:      rewardCoins,
		CombatBonus:      0,
		CreatedAtUnix:    nowUnix,
		ExpiresAtUnix:    nowUnix + celebrationDurationSec,
		ClaimedPlayerIDs: []string{},
	}
	room.Celebrations = append(room.Celebrations, cel)
	s.recordOrderLocked(p, item, req.PayWithCoins, req.PlatformReceipt, p.PlatformID, "celebration")
	s.incEventLocked("room_celebration_cast")
	s.persistLocked()

	return domain.RoomCelebrateResponse{
		Ok:                 true,
		Celebration:        cel,
		Room:               cloneRoom(room),
		CombatBonusGranted: 0,
		Message:            fmt.Sprintf("【开黑同乐】%s 燃放了「%s」，全房道友点击即可沾喜气领 +%d 纯外观招财灵币！", p.Nickname, item.Title, rewardCoins),
		Profile:            cloneProfile(p),
	}, nil
}

func (s *PlatformService) ClaimRoomCelebration(req domain.ClaimCelebrationRequest, now time.Time) (domain.ClaimCelebrationResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.ClaimCelebrationResponse{}, errors.New("player not found")
	}
	room, ok := s.rooms[req.RoomID]
	if !ok {
		return domain.ClaimCelebrationResponse{}, errors.New("room not found")
	}
	isMember := false
	for _, m := range room.Members {
		if m.PlayerID == p.PlayerID {
			isMember = true
			break
		}
	}
	if !isMember {
		return domain.ClaimCelebrationResponse{}, errors.New("player is not in this room")
	}

	nowUnix := now.Unix()
	pruneExpiredCelebrationsLocked(room, nowUnix)
	var cel *domain.RoomCelebration
	for i := range room.Celebrations {
		if room.Celebrations[i].CelebrationID == req.CelebrationID {
			cel = &room.Celebrations[i]
			break
		}
	}
	if cel == nil {
		return domain.ClaimCelebrationResponse{}, errors.New("celebration not found or expired")
	}
	if slices.Contains(cel.ClaimedPlayerIDs, p.PlayerID) {
		return domain.ClaimCelebrationResponse{}, errors.New("already claimed this celebration")
	}

	week := currentWeekIndex(now)
	if p.WeeklyCelebrationWeek != week {
		p.WeeklyCelebrationWeek = week
		p.WeeklyCelebrationCoins = 0
	}
	cel.ClaimedPlayerIDs = append(cel.ClaimedPlayerIDs, p.PlayerID)

	remainingCap := weeklyCelebrationCoinCap - p.WeeklyCelebrationCoins
	if remainingCap <= 0 {
		s.persistLocked()
		return domain.ClaimCelebrationResponse{
			Ok:                 true,
			CelebrationID:      cel.CelebrationID,
			CoinsGranted:       0,
			WeeklyCoinsUsed:    p.WeeklyCelebrationCoins,
			WeeklyCoinsCap:     weeklyCelebrationCoinCap,
			CombatBonusGranted: 0,
			Message:            "已共赏烟花！本周庆典沾喜气已达 300 灵币上限（下周一 05:00 重置，绝不逼每日打卡）。",
			Profile:            cloneProfile(p),
		}, nil
	}
	grant := minInt(cel.RewardCoins, remainingCap)
	p.FestiveCoins += grant
	p.WeeklyCelebrationCoins += grant
	s.incEventLocked("room_celebration_claim")
	s.persistLocked()

	return domain.ClaimCelebrationResponse{
		Ok:                 true,
		CelebrationID:      cel.CelebrationID,
		CoinsGranted:       grant,
		WeeklyCoinsUsed:    p.WeeklyCelebrationCoins,
		WeeklyCoinsCap:     weeklyCelebrationCoinCap,
		CombatBonusGranted: 0,
		Message:            fmt.Sprintf("沾喜气成功！获得 +%d 纯外观招财灵币（本周 %d/%d，0 战斗数值）。", grant, p.WeeklyCelebrationCoins, weeklyCelebrationCoinCap),
		Profile:            cloneProfile(p),
	}, nil
}

// --- 5. 按需场景激励视频（小游戏无版号空窗期 IAA：观影礼袋 14/周 + 续 1 小时试穿 7/周，首审关闭、免广卡直领） ---

func lightCardAddDays(itemID string) int {
	switch itemID {
	case "light_card_monthly":
		return 30
	case "light_card_quarterly":
		return 90
	default:
		return 0
	}
}

func canStackLightCard(p *domain.PlayerProfile, itemID string, nowUnix int64) bool {
	addDays := lightCardAddDays(itemID)
	if addDays <= 0 {
		return true
	}
	base := p.LightCardExpiresAtUnix
	if base < nowUnix {
		base = nowUnix
	}
	return (base+int64(addDays)*86400)-nowUnix <= int64(maxLightCardDays)*86400
}

func effectivePresetSlotCap(p *domain.PlayerProfile, nowUnix int64) int {
	capSlots := freePresetSlots
	if p != nil && slices.Contains(p.OwnedItemIDs, "preset_slot_expand") {
		capSlots = expandedPresetSlots
	}
	if p != nil && p.LightCardExpiresAtUnix > nowUnix {
		capSlots++ // 仙途轻享/季享卡激活期额外 +1 套临时便利预设槽
	}
	return capSlots
}

func effectiveHighlightSlotCap(p *domain.PlayerProfile) int {
	if p != nil && slices.Contains(p.OwnedItemIDs, "highlight_vault_expand") {
		return expandedHighlightSlots
	}
	return freeHighlightSlots
}

func (s *PlatformService) claimRewardedAdWithTime(req domain.ClaimRewardedAdRequest, now time.Time) (domain.ClaimRewardedAdResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.ClaimRewardedAdResponse{}, errors.New("player not found")
	}
	if !req.UserInitiated {
		return domain.ClaimRewardedAdResponse{}, errors.New("forced or non-user-initiated ads are forbidden")
	}
	platformID := req.PlatformID
	if platformID == "" {
		platformID = p.PlatformID
	}
	policy := monetization.BuildPlatformPolicy(platformID, s.cfg.RewardedAdSlotEnabled)
	if policy.Tier == monetization.TierPCConsole {
		return domain.ClaimRewardedAdResponse{}, errors.New("rewarded ads are disabled on PC/Console buy-to-play platforms")
	}
	skipped := p.HasPermanentAdFree
	if !skipped && !policy.RewardedAdSlotEnabled {
		return domain.ClaimRewardedAdResponse{}, errors.New("rewarded ad slot disabled by server review gate")
	}

	week := currentWeekIndex(now)
	if p.AdRewardWeekKey != week {
		p.AdRewardWeekKey = week
		p.AdBagWeeklyUsed = 0
		p.AdTrialExtendWeeklyUsed = 0
	}

	slotID := req.SlotID
	if slotID == "" {
		slotID = "lobby_voluntary_bag"
	}

	// 场景 B：商城按需「观影续 1 小时试穿」（0 通胀、绝不写入 ownedItemIds、周限 7 次）
	if slotID == "shop_trial_extend" {
		if p.AdTrialExtendWeeklyUsed >= adTrialExtendWeeklyCap {
			return domain.ClaimRewardedAdResponse{}, fmt.Errorf("weekly ad trial-extend quota reached (%d/%d, resets Mon 05:00 UTC+8)", p.AdTrialExtendWeeklyUsed, adTrialExtendWeeklyCap)
		}
		item, exists := s.catalogByID[req.TargetItemID]
		if !exists || !item.SupportsTrial || item.CombatBonus != 0 || item.IsGacha {
			return domain.ClaimRewardedAdResponse{}, errors.New("target item does not support trial extension")
		}
		if slices.Contains(p.OwnedItemIDs, item.ItemID) {
			return domain.ClaimRewardedAdResponse{}, errors.New("item already owned")
		}
		nowUnix := now.Unix()
		pruneExpiredTrialsLocked(p, nowUnix)
		clearTrialForCategoryLocked(p, item.Category)
		expUnix := now.Add(time.Duration(cosmeticTrialDurationSec) * time.Second).Unix()
		p.ActiveTrials = append(p.ActiveTrials, domain.ActiveTrial{
			ItemID:        item.ItemID,
			Category:      item.Category,
			ExpiresAtUnix: expUnix,
		})
		if !slices.Contains(p.TrialUsedItemIDs, item.ItemID) {
			p.TrialUsedItemIDs = append(p.TrialUsedItemIDs, item.ItemID)
		}
		p.AdTrialExtendWeeklyUsed++
		s.refreshPlayerRoomsLocked(p)
		if skipped {
			s.incEventLocked("ad_free_trial_extend")
		} else {
			s.incEventLocked("voluntary_ad_trial_extend")
		}
		s.persistLocked()
		prefix := "已自愿观影续享"
		if skipped {
			prefix = "永久免广告特权卡生效：已免播放续享"
		}
		return domain.ClaimRewardedAdResponse{
			Ok:                  true,
			SlotID:              slotID,
			SkippedViaAdFree:    skipped,
			RewardCoinsGranted:  0,
			CombatBonusGranted:  0,
			TotalFestiveCoins:   p.FestiveCoins,
			WeeklyUsed:          p.AdTrialExtendWeeklyUsed,
			WeeklyCap:           adTrialExtendWeeklyCap,
			TrialExtendedItemID: item.ItemID,
			TrialExpiresAtUnix:  expUnix,
			Message:             fmt.Sprintf("%s【%s】1 小时实战试穿（本周 %d/%d，0 战斗数值）。", prefix, item.Title, p.AdTrialExtendWeeklyUsed, adTrialExtendWeeklyCap),
			Profile:             cloneProfile(p),
		}, nil
	}

	// 场景 A：自愿招财灵币礼袋（周限 14 次防脚本，UTC+8 周一 05:00 重置，无日清打卡）
	if p.AdBagWeeklyUsed >= adBagWeeklyCap {
		return domain.ClaimRewardedAdResponse{}, fmt.Errorf("weekly voluntary reward bag quota reached (%d/%d, resets Mon 05:00 UTC+8)", p.AdBagWeeklyUsed, adBagWeeklyCap)
	}
	const rewardCoins = 40
	p.FestiveCoins += rewardCoins
	p.AdBagWeeklyUsed++
	if skipped {
		s.incEventLocked("ad_free_direct_claim")
	} else {
		s.incEventLocked("voluntary_ad_claim")
	}
	s.persistLocked()
	msg := fmt.Sprintf("已领取自愿观影礼袋：获得 +%d 招财灵币（本周 %d/%d，纯外观货币 0 数值）。", rewardCoins, p.AdBagWeeklyUsed, adBagWeeklyCap)
	if skipped {
		msg = fmt.Sprintf("永久免广告特权卡生效：已免播放直领 +%d 招财灵币（本周 %d/%d，0 战斗数值）。", rewardCoins, p.AdBagWeeklyUsed, adBagWeeklyCap)
	}
	return domain.ClaimRewardedAdResponse{
		Ok:                 true,
		SlotID:             slotID,
		SkippedViaAdFree:   skipped,
		RewardCoinsGranted: rewardCoins,
		CombatBonusGranted: 0,
		TotalFestiveCoins:  p.FestiveCoins,
		WeeklyUsed:         p.AdBagWeeklyUsed,
		WeeklyCap:          adBagWeeklyCap,
		Message:            msg,
		Profile:            cloneProfile(p),
	}, nil
}

// --- 6. 轻便利（0 战斗数值）：快捷开房预设槽 & 精彩战绩永久收藏阁 ---

func (s *PlatformService) SaveLoadoutPreset(req domain.SavePresetRequest, now time.Time) (domain.PresetResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PresetResponse{}, errors.New("player not found")
	}
	name := req.Name
	if len(name) == 0 {
		name = "开黑方案"
	}
	if len([]rune(name)) > 16 {
		name = string([]rune(name)[:16])
	}
	mode := req.Mode
	if mode == "" {
		mode = "coop"
	}
	heroID := req.HeroID
	if heroID == "" {
		heroID = p.SelectedHeroID
	}
	affixes := append([]string{}, req.Affixes...)
	if len(affixes) > 2 {
		affixes = affixes[:2]
	}

	slotCap := effectivePresetSlotCap(p, now.Unix())
	if req.PresetID != "" {
		for i := range p.LoadoutPresets {
			if p.LoadoutPresets[i].PresetID == req.PresetID {
				p.LoadoutPresets[i] = domain.LoadoutPreset{
					PresetID:    req.PresetID,
					Name:        name,
					Mode:        mode,
					HeroID:      heroID,
					FormationID: req.FormationID,
					Affixes:     affixes,
				}
				s.persistLocked()
				cp := cloneProfile(p)
				return domain.PresetResponse{
					Ok:             true,
					PresetSlotCap:  slotCap,
					LoadoutPresets: cp.LoadoutPresets,
					Message:        fmt.Sprintf("已更新开黑预设【%s】（当前 %d/%d 套，0 数值便利）", name, len(cp.LoadoutPresets), slotCap),
					Profile:        cp,
				}, nil
			}
		}
	}
	if len(p.LoadoutPresets) >= slotCap {
		return domain.PresetResponse{}, fmt.Errorf("preset slot limit reached (%d/%d); expand in shop or delete an existing preset", len(p.LoadoutPresets), slotCap)
	}
	s.seq++
	pid := fmt.Sprintf("pre_%d_%s", s.seq, randomHex(2))
	p.LoadoutPresets = append(p.LoadoutPresets, domain.LoadoutPreset{
		PresetID:    pid,
		Name:        name,
		Mode:        mode,
		HeroID:      heroID,
		FormationID: req.FormationID,
		Affixes:     affixes,
	})
	s.incEventLocked("loadout_preset_save")
	s.persistLocked()
	cp := cloneProfile(p)
	return domain.PresetResponse{
		Ok:             true,
		PresetSlotCap:  slotCap,
		LoadoutPresets: cp.LoadoutPresets,
		Message:        fmt.Sprintf("已保存开黑快捷方案【%s】（%d/%d 套）", name, len(cp.LoadoutPresets), slotCap),
		Profile:        cp,
	}, nil
}

func (s *PlatformService) DeleteLoadoutPreset(req domain.DeletePresetRequest, now time.Time) (domain.PresetResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PresetResponse{}, errors.New("player not found")
	}
	found := false
	kept := p.LoadoutPresets[:0]
	for _, pr := range p.LoadoutPresets {
		if pr.PresetID == req.PresetID {
			found = true
			continue
		}
		kept = append(kept, pr)
	}
	if !found {
		return domain.PresetResponse{}, errors.New("preset not found")
	}
	p.LoadoutPresets = kept
	s.persistLocked()
	cp := cloneProfile(p)
	return domain.PresetResponse{
		Ok:             true,
		PresetSlotCap:  effectivePresetSlotCap(p, now.Unix()),
		LoadoutPresets: cp.LoadoutPresets,
		Message:        "已删除该快捷开房预设。",
		Profile:        cp,
	}, nil
}

func recordRecentMatchLocked(p *domain.PlayerProfile, row domain.PlayerSettlementRow, req domain.SettlementCallbackRequest, nowUnix int64) {
	if p == nil || req.MatchID == "" {
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "coop"
	}
	hero := row.HeroID
	if hero == "" {
		hero = p.SelectedHeroID
	}
	rec := domain.MatchHighlight{
		MatchID:        req.MatchID,
		Mode:           mode,
		Result:         req.Result,
		WavesCleared:   req.WavesCleared,
		DurationSec:    req.DurationSec,
		Kills:          row.Kills,
		IsMvp:          row.IsMvp,
		HeroID:         hero,
		RecordedAtUnix: nowUnix,
	}
	out := make([]domain.MatchHighlight, 0, maxRecentMatches)
	out = append(out, rec)
	for _, old := range p.RecentMatches {
		if old.MatchID == rec.MatchID {
			continue
		}
		out = append(out, old)
		if len(out) >= maxRecentMatches {
			break
		}
	}
	p.RecentMatches = out
}

func (s *PlatformService) PinMatchHighlight(req domain.PinHighlightRequest) (domain.HighlightResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.HighlightResponse{}, errors.New("player not found")
	}
	if req.MatchID == "" {
		return domain.HighlightResponse{}, errors.New("matchId is required")
	}
	capSlots := effectiveHighlightSlotCap(p)
	for _, h := range p.PinnedHighlights {
		if h.MatchID == req.MatchID {
			cp := cloneProfile(p)
			return domain.HighlightResponse{
				Ok:               true,
				HighlightSlotCap: capSlots,
				RecentMatches:    cp.RecentMatches,
				PinnedHighlights: cp.PinnedHighlights,
				Message:          "该场战绩已在永久收藏阁中。",
				Profile:          cp,
			}, nil
		}
	}
	var found *domain.MatchHighlight
	for i := range p.RecentMatches {
		if p.RecentMatches[i].MatchID == req.MatchID {
			found = &p.RecentMatches[i]
			break
		}
	}
	if found == nil {
		return domain.HighlightResponse{}, errors.New("match not found in recent history")
	}
	if len(p.PinnedHighlights) >= capSlots {
		return domain.HighlightResponse{}, fmt.Errorf("highlight vault limit reached (%d/%d); expand in shop or unpin an older match", len(p.PinnedHighlights), capSlots)
	}
	p.PinnedHighlights = append([]domain.MatchHighlight{*found}, p.PinnedHighlights...)
	s.incEventLocked("match_highlight_pin")
	s.persistLocked()
	cp := cloneProfile(p)
	return domain.HighlightResponse{
		Ok:               true,
		HighlightSlotCap: capSlots,
		RecentMatches:    cp.RecentMatches,
		PinnedHighlights: cp.PinnedHighlights,
		Message:          fmt.Sprintf("已永久收藏本局精彩战绩（%d/%d 席，0 数值纯纪念）。", len(cp.PinnedHighlights), capSlots),
		Profile:          cp,
	}, nil
}

func (s *PlatformService) UnpinMatchHighlight(req domain.UnpinHighlightRequest) (domain.HighlightResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.HighlightResponse{}, errors.New("player not found")
	}
	found := false
	kept := p.PinnedHighlights[:0]
	for _, h := range p.PinnedHighlights {
		if h.MatchID == req.MatchID {
			found = true
			continue
		}
		kept = append(kept, h)
	}
	if !found {
		return domain.HighlightResponse{}, errors.New("highlight not found")
	}
	p.PinnedHighlights = kept
	s.persistLocked()
	cp := cloneProfile(p)
	return domain.HighlightResponse{
		Ok:               true,
		HighlightSlotCap: effectiveHighlightSlotCap(p),
		RecentMatches:    cp.RecentMatches,
		PinnedHighlights: cp.PinnedHighlights,
		Message:          "已从永久收藏阁移除该场战绩。",
		Profile:          cp,
	}, nil
}
