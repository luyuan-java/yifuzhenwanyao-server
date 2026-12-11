package service

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/monetization"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/store"
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/ticket"
)

const maxRetainedFinishedRooms = 128

type Config struct {
	BattleHTTPBaseURL     string
	BattleWSBaseURL       string
	PlatformPublicBaseURL string
	SharedSecret          string
	PaymentWebhookSecret  string
	DataFilePath          string
	RewardedAdSlotEnabled bool
}

type PlatformService struct {
	cfg           Config
	catalog       []monetization.CatalogItem
	catalogByID   map[string]monetization.CatalogItem
	passBooks     []monetization.PassBook
	passTiers     []monetization.PassTier
	antiWork      monetization.AntiWorkPolicy
	httpClient    *http.Client
	fileStore     *store.FileStore

	mu                sync.Mutex
	players           map[string]*domain.PlayerProfile
	tokenToPlayer     map[string]string
	playerToToken     map[string]string
	rooms             map[string]*domain.RoomView
	roomByCode        map[string]string
	finishedRoomIDs   []string
	settledMatch      map[string]bool
	orders            []domain.OrderRecord
	processedReceipts map[string]string
	analyticsCounts   map[string]int
	mmQueues          map[string][]*mmUnit
	mmMatched         map[string]mmMatchedGrant
	seq               int64
}

func NewPlatformService(cfg Config) (*PlatformService, error) {
	items := monetization.DefaultCatalog()
	books := monetization.DefaultTravelPassBooks()
	tiers := monetization.DefaultTravelPassTiers()
	if err := monetization.ValidateCatalog(items, tiers); err != nil {
		return nil, err
	}
	if err := monetization.ValidatePassBooks(items, books); err != nil {
		return nil, err
	}
	byID := make(map[string]monetization.CatalogItem, len(items))
	for _, it := range items {
		byID[it.ItemID] = it
	}
	if cfg.BattleWSBaseURL == "" {
		cfg.BattleWSBaseURL = "ws://127.0.0.1:18082"
	}
	if cfg.BattleHTTPBaseURL == "" {
		cfg.BattleHTTPBaseURL = "http://127.0.0.1:18082"
	}
	if cfg.PlatformPublicBaseURL == "" {
		cfg.PlatformPublicBaseURL = "http://127.0.0.1:18081"
	}
	fs := store.NewFileStore(cfg.DataFilePath)
	svc := &PlatformService{
		cfg:               cfg,
		catalog:           items,
		catalogByID:       byID,
		passBooks:         books,
		passTiers:         tiers,
		antiWork:          monetization.DefaultAntiWorkPolicy(),
		httpClient:        &http.Client{Timeout: 5 * time.Second},
		fileStore:         fs,
		players:           make(map[string]*domain.PlayerProfile),
		tokenToPlayer:     make(map[string]string),
		playerToToken:     make(map[string]string),
		rooms:             make(map[string]*domain.RoomView),
		roomByCode:        make(map[string]string),
		settledMatch:      make(map[string]bool),
		orders:            []domain.OrderRecord{},
		processedReceipts: make(map[string]string),
		analyticsCounts:   make(map[string]int),
		mmQueues:          make(map[string][]*mmUnit),
		mmMatched:         make(map[string]mmMatchedGrant),
	}
	if st, err := fs.Load(); err != nil {
		return nil, fmt.Errorf("load persisted platform state: %w", err)
	} else if st != nil {
		svc.seq = st.Seq
		if st.Players != nil {
			svc.players = st.Players
			for _, p := range svc.players {
				if p.EquippedPetID == "" {
					p.EquippedPetID = "pet_fox_free"
				}
				svc.ensurePassProgressesLocked(p)
			}
		}
		if st.SettledMatch != nil {
			svc.settledMatch = st.SettledMatch
		}
		if st.Orders != nil {
			svc.orders = st.Orders
		}
		if st.ProcessedReceipts != nil {
			svc.processedReceipts = st.ProcessedReceipts
		}
		if st.AnalyticsCounts != nil {
			svc.analyticsCounts = st.AnalyticsCounts
		}
	}
	return svc, nil
}

func (s *PlatformService) persistLocked() {
	if s.fileStore == nil || !s.fileStore.Enabled() {
		return
	}
	_ = s.fileStore.Save(store.PersistedState{
		Seq:               s.seq,
		Players:           s.players,
		SettledMatch:      s.settledMatch,
		Orders:            s.orders,
		ProcessedReceipts: s.processedReceipts,
		AnalyticsCounts:   s.analyticsCounts,
	})
}

func (s *PlatformService) incEventLocked(name string) {
	if name == "" {
		return
	}
	s.analyticsCounts[name]++
}

func (s *PlatformService) Login(req domain.LoginRequest) domain.LoginResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	platformID := strings.TrimSpace(req.PlatformID)
	if platformID == "" {
		platformID = "standalone_pc"
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" {
		deviceID = randomHex(6)
	}
	playerID := fmt.Sprintf("p_%s_%s", sanitizeID(platformID), sanitizeID(deviceID))
	p, ok := s.players[playerID]
	if !ok {
		nick := strings.TrimSpace(req.Nickname)
		if nick == "" {
			nick = "青云道友_" + deviceID[:minInt(4, len(deviceID))]
		}
		p = &domain.PlayerProfile{
			PlayerID:          playerID,
			Nickname:          nick,
			PlatformID:        platformID,
			SelectedHeroID:    "hero_daotong",
			EquippedPetID:     "pet_fox_free", // 全员免费自带道伴：青云小灵狐（0 战斗数值）
			FestiveCoins:      120,            // 新手初始纯外观体验币，0 战斗数值
			ClaimedFreeLevels: []int{},
			ClaimedPaidLevels: []int{},
			ActivePassID:      s.passBooks[0].PassID,
			PassProgresses:    []domain.TravelPassProgress{},
			OwnedItemIDs:      []string{},
			TrialUsedItemIDs:  []string{},
			ActiveTrials:      []domain.ActiveTrial{},
			ForgeTiers:        []int{0, 0, 0, 0},
			ForgeEssence:      80, // 新手初始免费 PvE 炼器灵粹（仅 PvE 生效，绝不付费出售）
		}
		s.players[playerID] = p
	} else {
		p.PlatformID = platformID
		if p.EquippedPetID == "" {
			p.EquippedPetID = "pet_fox_free"
		}
		if strings.TrimSpace(req.Nickname) != "" {
			p.Nickname = strings.TrimSpace(req.Nickname)
		}
	}
	s.ensurePassProgressesLocked(p)
	pruneExpiredTrialsLocked(p, time.Now().Unix())

	if oldTok, ok := s.playerToToken[p.PlayerID]; ok && oldTok != "" {
		delete(s.tokenToPlayer, oldTok)
	}
	sessTok := "sess_" + randomHex(12)
	s.playerToToken[p.PlayerID] = sessTok
	s.tokenToPlayer[sessTok] = p.PlayerID
	s.incEventLocked("login")
	s.persistLocked()

	return domain.LoginResponse{
		Ok:                 true,
		SessionToken:       sessTok,
		Profile:            cloneProfile(p),
		AntiWorkPolicy:     s.antiWork,
		MonetizationPolicy: monetization.BuildPlatformPolicy(platformID, s.cfg.RewardedAdSlotEnabled),
		BattleWsBaseUrl:    s.cfg.BattleWSBaseURL,
	}
}

func (s *PlatformService) GetProfile(playerID string) (domain.PlayerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[playerID]
	if !ok {
		return domain.PlayerProfile{}, errors.New("player not found")
	}
	s.ensurePassProgressesLocked(p)
	pruneExpiredTrialsLocked(p, time.Now().Unix())
	return cloneProfile(p), nil
}

func (s *PlatformService) GetShopCatalog(playerID, platformID string) (domain.ShopCatalogResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var coins int
	var adFree bool
	owned := []string{}
	p, hasPlayer := s.players[playerID]
	if hasPlayer {
		s.ensurePassProgressesLocked(p)
		pruneExpiredTrialsLocked(p, time.Now().Unix())
		coins = p.FestiveCoins
		adFree = p.HasPermanentAdFree
		owned = append(owned, p.OwnedItemIDs...)
		if platformID == "" {
			platformID = p.PlatformID
		}
	}
	quotedItems := make([]monetization.CatalogItem, 0, len(s.catalog))
	for _, it := range s.catalog {
		quotedItems = append(quotedItems, s.quoteCatalogItemLocked(p, it))
	}
	return domain.ShopCatalogResponse{
		Ok:                 true,
		PlatformPolicy:     monetization.BuildPlatformPolicy(platformID, s.cfg.RewardedAdSlotEnabled),
		AntiWorkPolicy:     s.antiWork,
		FestiveCoins:       coins,
		HasPermanentAdFree: adFree,
		OwnedItemIDs:       owned,
		Items:              quotedItems,
	}, nil
}

func (s *PlatformService) Purchase(req domain.PurchaseRequest) (domain.PurchaseResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PurchaseResponse{}, errors.New("player not found")
	}
	item, ok := s.catalogByID[req.ItemID]
	if !ok {
		return domain.PurchaseResponse{}, errors.New("catalog item not found")
	}
	if item.CombatBonus != 0 || item.IsGacha {
		return domain.PurchaseResponse{}, errors.New("item violates zero-p2w or no-gacha policy")
	}
	if req.PlatformReceipt != "" {
		if _, dup := s.processedReceipts[req.PlatformReceipt]; dup {
			return domain.PurchaseResponse{
				Ok:                 true,
				PurchasedItemID:    item.ItemID,
				GrantedItemIDs:     []string{},
				CombatBonusGranted: 0,
				Profile:            cloneProfile(p),
			}, nil
		}
	}
	quoted := s.quoteCatalogItemLocked(p, item)
	if len(item.BundleItemIDs) > 0 && len(quoted.MissingItemIDs) == 0 {
		return domain.PurchaseResponse{}, errors.New("bundle already completed")
	}
	if item.Category == "light_card" && !canStackLightCard(p, item.ItemID, time.Now().Unix()) {
		return domain.PurchaseResponse{}, fmt.Errorf("light card remaining duration cannot exceed %d days", maxLightCardDays)
	}
	if req.PayWithCoins {
		if quoted.EffectivePriceCoins <= 0 {
			return domain.PurchaseResponse{}, errors.New("item cannot be bought with coins")
		}
		if req.ExpectedPriceCoins > 0 && req.ExpectedPriceCoins != quoted.EffectivePriceCoins {
			return domain.PurchaseResponse{}, errors.New("bundle price changed, please refresh catalog")
		}
		if p.FestiveCoins < quoted.EffectivePriceCoins {
			return domain.PurchaseResponse{}, errors.New("insufficient festive coins")
		}
		p.FestiveCoins -= quoted.EffectivePriceCoins
	} else if req.ExpectedPriceCentsCNY > 0 && req.ExpectedPriceCentsCNY != quoted.EffectivePriceCentsCNY {
		return domain.PurchaseResponse{}, errors.New("bundle price changed, please refresh catalog")
	}

	granted := grantItemToPlayer(p, item)
	s.ensurePassProgressesLocked(p)
	s.recordOrderLocked(p, quoted, req.PayWithCoins, req.PlatformReceipt, p.PlatformID, "paid")
	s.refreshPlayerRoomsLocked(p)
	s.persistLocked()

	paidCoins := 0
	paidCents := 0
	if req.PayWithCoins {
		paidCoins = quoted.EffectivePriceCoins
	} else {
		paidCents = quoted.EffectivePriceCentsCNY
	}
	return domain.PurchaseResponse{
		Ok:                 true,
		PurchasedItemID:    item.ItemID,
		GrantedItemIDs:     granted,
		PaidAmountCoins:    paidCoins,
		PaidAmountCentsCNY: paidCents,
		CombatBonusGranted: 0,
		Profile:            cloneProfile(p),
	}, nil
}

// VerifyPayment 为微信/抖音小游戏虚拟支付、Steamworks、App Store/Google Play 等渠道提供幂等验签与落账入口。
func (s *PlatformService) VerifyPayment(req domain.VerifyPaymentRequest) (domain.VerifyPaymentResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.VerifyPaymentResponse{}, errors.New("player not found")
	}
	item, ok := s.catalogByID[req.ItemID]
	if !ok {
		return domain.VerifyPaymentResponse{}, errors.New("catalog item not found")
	}
	if item.CombatBonus != 0 || item.IsGacha {
		return domain.VerifyPaymentResponse{}, errors.New("item violates zero-p2w or no-gacha policy")
	}
	receipt := strings.TrimSpace(req.ReceiptID)
	if receipt == "" {
		return domain.VerifyPaymentResponse{}, errors.New("receiptId is required")
	}
	if existingOrderID, dup := s.processedReceipts[receipt]; dup {
		var existing domain.OrderRecord
		for i := range s.orders {
			if s.orders[i].OrderID == existingOrderID {
				existing = s.orders[i]
				break
			}
		}
		return domain.VerifyPaymentResponse{
			Ok:                 true,
			Duplicate:          true,
			Order:              existing,
			GrantedItemIDs:     []string{},
			CombatBonusGranted: 0,
			Profile:            cloneProfile(p),
		}, nil
	}
	quoted := s.quoteCatalogItemLocked(p, item)
	if len(item.BundleItemIDs) > 0 && len(quoted.MissingItemIDs) == 0 {
		return domain.VerifyPaymentResponse{}, errors.New("bundle already completed")
	}
	if item.Category == "light_card" && !canStackLightCard(p, item.ItemID, time.Now().Unix()) {
		return domain.VerifyPaymentResponse{}, fmt.Errorf("light card remaining duration cannot exceed %d days", maxLightCardDays)
	}
	expectedCents := quoted.EffectivePriceCentsCNY
	if req.AmountCentsCNY > 0 && expectedCents > 0 && req.AmountCentsCNY < expectedCents {
		return domain.VerifyPaymentResponse{}, errors.New("paid amount lower than catalog price")
	}
	if s.cfg.PaymentWebhookSecret != "" {
		signPayload := fmt.Sprintf("%s|%s|%s|%d", req.PlayerID, req.ItemID, receipt, expectedCents)
		if !ticket.VerifyBody([]byte(signPayload), req.Signature, s.cfg.PaymentWebhookSecret) {
			return domain.VerifyPaymentResponse{}, errors.New("invalid payment webhook signature")
		}
	}
	channel := strings.TrimSpace(req.PlatformID)
	if channel == "" {
		channel = p.PlatformID
	}
	granted := grantItemToPlayer(p, item)
	s.ensurePassProgressesLocked(p)
	order := s.recordOrderLocked(p, quoted, false, receipt, channel, "paid")
	s.refreshPlayerRoomsLocked(p)
	s.persistLocked()

	return domain.VerifyPaymentResponse{
		Ok:                 true,
		Duplicate:          false,
		Order:              order,
		GrantedItemIDs:     granted,
		CombatBonusGranted: 0,
		Profile:            cloneProfile(p),
	}, nil
}

func (s *PlatformService) ListOrders(playerID string) []domain.OrderRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.OrderRecord, 0, len(s.orders))
	for _, o := range s.orders {
		if playerID == "" || o.PlayerID == playerID {
			out = append(out, o)
		}
	}
	return out
}

func (s *PlatformService) RecordAnalyticsEvent(req domain.AnalyticsEventRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimSpace(req.EventName)
	if name == "" {
		return
	}
	s.incEventLocked(name)
	s.persistLocked()
}

func (s *PlatformService) GetAnalyticsSummary() domain.AnalyticsSummaryResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	var revenue int
	for _, o := range s.orders {
		if !o.PayWithCoins {
			revenue += o.AmountCentsCNY
		}
	}
	var adFreeOwners, passOwners int
	for _, p := range s.players {
		if p.HasPermanentAdFree {
			adFreeOwners++
		}
		hasPass := p.TravelPassUnlocked
		for _, pr := range p.PassProgresses {
			if pr.Unlocked {
				hasPass = true
				break
			}
		}
		if hasPass {
			passOwners++
		}
	}
	keys := make([]string, 0, len(s.analyticsCounts))
	for k := range s.analyticsCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]domain.AnalyticsCountRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, domain.AnalyticsCountRow{EventName: k, Count: s.analyticsCounts[k]})
	}
	return domain.AnalyticsSummaryResponse{
		Ok:                   true,
		TotalPlayers:         len(s.players),
		TotalOrders:          len(s.orders),
		TotalRevenueCentsCNY: revenue,
		AdFreeCardOwners:     adFreeOwners,
		TravelPassOwners:     passOwners,
		Events:               rows,
	}
}

func (s *PlatformService) recordOrderLocked(p *domain.PlayerProfile, item monetization.CatalogItem, payWithCoins bool, receipt, channel, status string) domain.OrderRecord {
	s.seq++
	orderID := fmt.Sprintf("ord_%d_%s", s.seq, randomHex(3))
	if payWithCoins && status == "paid" {
		status = "coin_redeemed"
	}
	rec := domain.OrderRecord{
		OrderID:         orderID,
		PlayerID:        p.PlayerID,
		PlatformID:      p.PlatformID,
		ItemID:          item.ItemID,
		PayWithCoins:    payWithCoins,
		AmountCoins:     0,
		AmountCentsCNY:  0,
		ReceiptID:       receipt,
		VerifiedChannel: channel,
		Status:          status,
		CreatedAtUnix:   time.Now().Unix(),
	}
	if payWithCoins {
		if item.EffectivePriceCoins > 0 {
			rec.AmountCoins = item.EffectivePriceCoins
		} else {
			rec.AmountCoins = item.PriceCoins
		}
	} else {
		if item.EffectivePriceCentsCNY > 0 {
			rec.AmountCentsCNY = item.EffectivePriceCentsCNY
		} else {
			rec.AmountCentsCNY = item.PriceCentsCNY
		}
	}
	s.orders = append(s.orders, rec)
	if receipt != "" {
		s.processedReceipts[receipt] = orderID
	}
	switch item.Category {
	case "perm_ad_free_card":
		s.incEventLocked("ad_free_card_buy")
	case "light_card":
		s.incEventLocked("light_card_buy")
	case "travel_pass":
		s.incEventLocked("travel_pass_unlock")
	case "dlc_pack":
		s.incEventLocked("dlc_purchase")
	default:
		s.incEventLocked("cosmetic_purchase")
	}
	return rec
}

func (s *PlatformService) GiftCosmetic(req domain.GiftRequest) (domain.GiftResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sender, ok := s.players[req.FromPlayerID]
	if !ok {
		return domain.GiftResponse{}, errors.New("sender not found")
	}
	target, ok := s.players[req.ToPlayerID]
	if !ok {
		return domain.GiftResponse{}, errors.New("recipient not found")
	}
	item, ok := s.catalogByID[req.ItemID]
	if !ok || !item.SupportsGifting {
		return domain.GiftResponse{}, errors.New("item is not giftable")
	}
	if !item.Consumable && len(item.BundleItemIDs) == 0 && slices.Contains(target.OwnedItemIDs, item.ItemID) {
		return domain.GiftResponse{}, errors.New("recipient already owns this item")
	}
	if item.Category == "light_card" && !canStackLightCard(target, item.ItemID, time.Now().Unix()) {
		return domain.GiftResponse{}, fmt.Errorf("recipient light card remaining duration cannot exceed %d days", maxLightCardDays)
	}
	if req.PayWithCoins {
		if item.PriceCoins <= 0 || sender.FestiveCoins < item.PriceCoins {
			return domain.GiftResponse{}, errors.New("insufficient festive coins for gift")
		}
		sender.FestiveCoins -= item.PriceCoins
	}
	granted := grantItemToPlayer(target, item)
	s.ensurePassProgressesLocked(target)
	s.recordOrderLocked(sender, item, req.PayWithCoins, "", sender.PlatformID, "gifted")
	s.incEventLocked("friend_gift")
	s.refreshPlayerRoomsLocked(target)
	s.persistLocked()

	return domain.GiftResponse{
		Ok:              true,
		FromPlayerID:    sender.PlayerID,
		ToPlayerID:      target.PlayerID,
		GiftedItemIDs:   granted,
		CombatBonus:     0,
		SenderCoinsLeft: sender.FestiveCoins,
	}, nil
}

func (s *PlatformService) Equip(req domain.EquipRequest) (domain.PlayerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PlayerProfile{}, errors.New("player not found")
	}
	if req.HeroID != "" {
		p.SelectedHeroID = req.HeroID
	}
	if req.ItemID != "" {
		if req.ItemID == "pet_fox_free" {
			p.EquippedPetID = "pet_fox_free"
			clearTrialForCategoryLocked(p, "pet_skin")
		} else {
			if !slices.Contains(p.OwnedItemIDs, req.ItemID) {
				return domain.PlayerProfile{}, errors.New("item not owned")
			}
			if item, exists := s.catalogByID[req.ItemID]; exists {
				switch item.Category {
				case "hero_skin":
					p.EquippedSkinID = item.ItemID
					clearTrialForCategoryLocked(p, "hero_skin")
				case "vfx_skin":
					p.EquippedVfxID = item.ItemID
					clearTrialForCategoryLocked(p, "vfx_skin")
				case "pet_skin":
					p.EquippedPetID = item.ItemID
					clearTrialForCategoryLocked(p, "pet_skin")
				case "taunt_banner":
					p.EquippedTauntID = item.ItemID
					clearTrialForCategoryLocked(p, "taunt_banner")
				case "room_theme":
					p.EquippedRoomThemeID = item.ItemID
					clearTrialForCategoryLocked(p, "room_theme")
				case "formation_skin":
					p.EquippedFormationSkinID = item.ItemID
					clearTrialForCategoryLocked(p, "formation_skin")
				case "card_frame":
					p.EquippedCardFrameID = item.ItemID
					clearTrialForCategoryLocked(p, "card_frame")
				case "damage_style":
					p.EquippedDamageStyleID = item.ItemID
					clearTrialForCategoryLocked(p, "damage_style")
				case "settlement_seal":
					p.EquippedSealID = item.ItemID
					clearTrialForCategoryLocked(p, "settlement_seal")
				}
			}
		}
	}
	s.refreshPlayerRoomsLocked(p)
	s.persistLocked()
	return cloneProfile(p), nil
}

func (s *PlatformService) GetTravelPassStatus(playerID string, requestedPassID ...string) (domain.TravelPassStatusResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[playerID]
	if !ok {
		return domain.TravelPassStatusResponse{}, errors.New("player not found")
	}
	wantID := ""
	if len(requestedPassID) > 0 {
		wantID = requestedPassID[0]
	}
	return s.buildPassStatusLocked(p, wantID), nil
}

func (s *PlatformService) ClaimTravelPass(req domain.ClaimPassRequest) (domain.PlayerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PlayerProfile{}, errors.New("player not found")
	}
	s.ensurePassProgressesLocked(p)
	passID := req.PassID
	if passID == "" {
		passID = p.ActivePassID
	}
	book := s.findPassBook(passID)
	if book == nil {
		return domain.PlayerProfile{}, errors.New("travel pass book not found")
	}
	prog := s.findPlayerPassProgressLocked(p, passID)
	var tier *monetization.PassTier
	for i := range book.Tiers {
		if book.Tiers[i].Level == req.Level {
			tier = &book.Tiers[i]
			break
		}
	}
	if tier == nil {
		return domain.PlayerProfile{}, errors.New("pass tier not found")
	}
	if prog.Xp < tier.RequiredXp {
		return domain.PlayerProfile{}, errors.New("not enough travel pass xp")
	}
	if req.PaidTrack {
		if !prog.Unlocked {
			return domain.PlayerProfile{}, errors.New("travel pass not unlocked")
		}
		if slices.Contains(prog.ClaimedPaidLevels, tier.Level) {
			return domain.PlayerProfile{}, errors.New("paid tier already claimed")
		}
		prog.ClaimedPaidLevels = append(prog.ClaimedPaidLevels, tier.Level)
		p.FestiveCoins += tier.PaidRewardCoins
		if tier.PaidRewardItemID != "" {
			if item, ok := s.catalogByID[tier.PaidRewardItemID]; ok {
				grantItemToPlayer(p, item)
			}
		}
	} else {
		if slices.Contains(prog.ClaimedFreeLevels, tier.Level) {
			return domain.PlayerProfile{}, errors.New("free tier already claimed")
		}
		prog.ClaimedFreeLevels = append(prog.ClaimedFreeLevels, tier.Level)
		p.FestiveCoins += tier.FreeRewardCoins
		if tier.FreeRewardItemID != "" {
			if item, ok := s.catalogByID[tier.FreeRewardItemID]; ok {
				grantItemToPlayer(p, item)
			}
		}
	}
	s.syncLegacyPassFieldsLocked(p)
	s.refreshPlayerRoomsLocked(p)
	s.incEventLocked("travel_pass_claim")
	s.persistLocked()
	return cloneProfile(p), nil
}

// ClaimRewardedAd 处理小游戏/移动端纯自愿激励视频奖励（PC端禁广告；首审默认关闭；永久免广告卡直接跳过播放；支持观影礼袋 14/周 与续 1 小时试穿 7/周）。
func (s *PlatformService) ClaimRewardedAd(req domain.ClaimRewardedAdRequest) (domain.ClaimRewardedAdResponse, error) {
	return s.claimRewardedAdWithTime(req, time.Now())
}

func (s *PlatformService) CreateRoom(req domain.CreateRoomRequest) (domain.RoomView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.RoomView{}, errors.New("player not found")
	}
	if req.HeroID != "" {
		p.SelectedHeroID = req.HeroID
	}
	maxP := req.MaxPlayers
	if maxP <= 0 || maxP > 5 {
		maxP = 5
	}
	mode := req.Mode
	if mode == "" {
		mode = "coop"
	}
	switch mode {
	case "solo":
		maxP = 1
	case "duel_1v1": // 1v1 好友演武
		maxP = 2
	case "doufa", "polarity_doufa": // 2v2~5v5 镇妖斗法 / 阴阳易势斗法
		if req.MaxPlayers < 2 || req.MaxPlayers > 10 {
			maxP = 10
		} else {
			maxP = req.MaxPlayers
		}
	case "coop", "endless", "skill_clone", "guard_furnace":
	default:
		return domain.RoomView{}, errors.New("unsupported room mode")
	}

	rot := s.GetCurrentRotation(time.Now())
	cloneWeapon := req.CloneWeaponID
	if mode == "skill_clone" && cloneWeapon == "" {
		cloneWeapon = rot.CloneWeaponID
	}
	s.seq++
	roomID := fmt.Sprintf("room_%d_%s", s.seq, randomHex(3))
	roomCode := strings.ToUpper(randomHex(3))
	room := &domain.RoomView{
		RoomID:                 roomID,
		RoomCode:               roomCode,
		HostPlayerID:           p.PlayerID,
		Mode:                   mode,
		MaxPlayers:             maxP,
		Status:                 "waiting",
		Affixes:                append([]string(nil), req.Affixes...),
		FormationID:            req.FormationID,
		WeeklyAffixID:          rot.WeeklyAffixID,
		CloneWeaponID:          cloneWeapon,
		SharedRoomThemeID:      "theme_daoist_courtyard_default",
		SharedThemeCombatBonus: 0,
		Members: []domain.RoomMember{
			buildRoomMember(p),
		},
	}
	recomputeTeamSharedTheme(room)
	s.rooms[roomID] = room
	s.roomByCode[roomCode] = roomID
	return cloneRoom(room), nil
}

func (s *PlatformService) JoinRoom(req domain.JoinRoomRequest) (domain.RoomView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.RoomView{}, errors.New("player not found")
	}
	if req.HeroID != "" {
		p.SelectedHeroID = req.HeroID
	}
	roomID := req.RoomID
	if roomID == "" && req.RoomCode != "" {
		roomID = s.roomByCode[strings.ToUpper(strings.TrimSpace(req.RoomCode))]
	}
	room, ok := s.rooms[roomID]
	if !ok {
		return domain.RoomView{}, errors.New("room not found")
	}
	if room.Status == "finished" {
		return domain.RoomView{}, errors.New("room already finished")
	}
	for i := range room.Members {
		if room.Members[i].PlayerID == p.PlayerID {
			room.Members[i] = buildRoomMember(p)
			recomputeTeamSharedTheme(room)
			return cloneRoom(room), nil
		}
	}
	if len(room.Members) >= room.MaxPlayers {
		return domain.RoomView{}, errors.New("room is full")
	}
	room.Members = append(room.Members, buildRoomMember(p))
	recomputeTeamSharedTheme(room)
	return cloneRoom(room), nil
}

func (s *PlatformService) ListRooms() []domain.RoomView {
	s.mu.Lock()
	defer s.mu.Unlock()
	nowUnix := time.Now().Unix()
	out := make([]domain.RoomView, 0, len(s.rooms))
	for _, r := range s.rooms {
		if r.Status != "finished" {
			pruneExpiredCelebrationsLocked(r, nowUnix)
			out = append(out, cloneRoom(r))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoomID < out[j].RoomID })
	return out
}

func (s *PlatformService) GetRoom(roomID string) (domain.RoomView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rooms[roomID]
	if !ok {
		return domain.RoomView{}, errors.New("room not found")
	}
	pruneExpiredCelebrationsLocked(r, time.Now().Unix())
	return cloneRoom(r), nil
}

// StartRoom 调用独立多人战斗服建房并为全队成员签发 HMAC-SHA256 战斗票据与 WSS 接入地址。
func (s *PlatformService) StartRoom(req domain.StartRoomRequest) (domain.StartRoomResponse, error) {
	s.mu.Lock()
	room, ok := s.rooms[req.RoomID]
	if !ok {
		s.mu.Unlock()
		return domain.StartRoomResponse{}, errors.New("room not found")
	}
	if room.HostPlayerID != req.PlayerID && req.PlayerID != "" {
		s.mu.Unlock()
		return domain.StartRoomResponse{}, errors.New("only room host can start match")
	}
	if (room.Mode == "duel_1v1" || room.Mode == "doufa" || room.Mode == "polarity_doufa") && len(room.Members) < 2 {
		s.mu.Unlock()
		return domain.StartRoomResponse{}, errors.New("pvp modes need at least 2 players")
	}
	// 开战前用当前最新玩家装备与试穿态刷新成员，确保 1 小时免费试穿即时进入战斗票据（0 改动战斗服）
	for i := range room.Members {
		if mp, exists := s.players[room.Members[i].PlayerID]; exists {
			room.Members[i] = buildRoomMember(mp)
		}
	}
	recomputeTeamSharedTheme(room)
	s.seq++
	matchID := fmt.Sprintf("match_%d_%s", s.seq, randomHex(4))
	room.MatchID = matchID
	room.Status = "in_battle"

	expectedIDs := make([]string, 0, len(room.Members))
	forgeLevels := make(map[string]int, len(room.Members))
	for _, m := range room.Members {
		expectedIDs = append(expectedIDs, m.PlayerID)
		forgeLevels[m.PlayerID] = sumForgeTiers(s.players[m.PlayerID])
	}
	snapshotRoom := cloneRoom(room)
	s.mu.Unlock()

	// 通知独立战斗服注册对局（允许开发期若战斗服未开启也降级可签票；若战斗服在线则严校验建房成功）
	createBody, _ := json.Marshal(map[string]any{
		"matchId":             matchID,
		"roomId":              snapshotRoom.RoomID,
		"mode":                snapshotRoom.Mode,
		"maxPlayers":          snapshotRoom.MaxPlayers,
		"affixes":             snapshotRoom.Affixes,
		"formationId":         snapshotRoom.FormationID,
		"weeklyAffixId":       snapshotRoom.WeeklyAffixID,
		"cloneWeaponId":       snapshotRoom.CloneWeaponID,
		"roomThemeId":         snapshotRoom.SharedRoomThemeID,
		"sharedByPlayerId":    snapshotRoom.SharedByPlayerID,
		"platformCallbackUrl": strings.TrimRight(s.cfg.PlatformPublicBaseURL, "/") + "/api/v1/battle/settle",
		"expectedPlayerIds":   expectedIDs,
	})
	httpReq, err := http.NewRequest(
		http.MethodPost,
		strings.TrimRight(s.cfg.BattleHTTPBaseURL, "/")+"/internal/v1/sessions/create",
		bytes.NewReader(createBody),
	)
	if err != nil {
		return domain.StartRoomResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Yifu-Signature", ticket.SignBody(createBody, s.cfg.SharedSecret))
	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return domain.StartRoomResponse{}, fmt.Errorf("battle server unreachable: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.StartRoomResponse{}, fmt.Errorf("battle server rejected session create: status=%d", resp.StatusCode)
	}

	now := time.Now()
	grants := make([]domain.PlayerBattleGrant, 0, len(snapshotRoom.Members))
	for _, m := range snapshotRoom.Members {
		tok, err := ticket.SignBattleTicket(ticket.BattleClaims{
			MatchID:          matchID,
			RoomID:           snapshotRoom.RoomID,
			PlayerID:         m.PlayerID,
			Nickname:         m.Nickname,
			HeroID:           m.HeroID,
			SkinID:           m.SkinID,
			EquippedVfxID:    m.EquippedVfxID,
			EquippedPetID:    m.EquippedPetID,
			EquippedTauntID:  m.EquippedTauntID,
			RoomThemeID:      snapshotRoom.SharedRoomThemeID,
			SharedByPlayerID: snapshotRoom.SharedByPlayerID,
			Affixes:          snapshotRoom.Affixes,
			IsReconnect:      false,
			PveForgeLevel:    forgeLevels[m.PlayerID],
			CombatBonus:      0,
			IssuedAtUnix:     now.Unix(),
			ExpiresAtUnix:    now.Add(2 * time.Hour).Unix(),
		}, s.cfg.SharedSecret)
		if err != nil {
			return domain.StartRoomResponse{}, err
		}
		wsURL := fmt.Sprintf("%s/ws/battle?roomId=%s&playerId=%s&ticket=%s",
			strings.TrimRight(s.cfg.BattleWSBaseURL, "/"), snapshotRoom.RoomID, m.PlayerID, tok)
		grants = append(grants, domain.PlayerBattleGrant{
			PlayerID:     m.PlayerID,
			BattleTicket: tok,
			BattleWsUrl:  wsURL,
		})
	}

	return domain.StartRoomResponse{
		Ok:           true,
		MatchID:      matchID,
		Room:         snapshotRoom,
		PlayerGrants: grants,
	}, nil
}

func (s *PlatformService) IssueReconnectTicket(req domain.ReconnectTicketRequest) (domain.ReconnectTicketResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[req.RoomID]
	if !ok {
		return domain.ReconnectTicketResponse{}, errors.New("room not found")
	}
	var member *domain.RoomMember
	for i := range room.Members {
		if room.Members[i].PlayerID == req.PlayerID {
			member = &room.Members[i]
			break
		}
	}
	if member == nil {
		return domain.ReconnectTicketResponse{}, errors.New("player is not a member of this room")
	}
	now := time.Now()
	tok, err := ticket.SignBattleTicket(ticket.BattleClaims{
		MatchID:          room.MatchID,
		RoomID:           room.RoomID,
		PlayerID:         member.PlayerID,
		Nickname:         member.Nickname,
		HeroID:           member.HeroID,
		SkinID:           member.SkinID,
		EquippedVfxID:    member.EquippedVfxID,
		EquippedPetID:    member.EquippedPetID,
		EquippedTauntID:  member.EquippedTauntID,
		RoomThemeID:      room.SharedRoomThemeID,
		SharedByPlayerID: room.SharedByPlayerID,
		Affixes:          room.Affixes,
		IsReconnect:      true,
		PveForgeLevel:    sumForgeTiers(s.players[member.PlayerID]),
		CombatBonus:      0,
		IssuedAtUnix:     now.Unix(),
		ExpiresAtUnix:    now.Add(2 * time.Hour).Unix(),
	}, s.cfg.SharedSecret)
	if err != nil {
		return domain.ReconnectTicketResponse{}, err
	}
	wsURL := fmt.Sprintf("%s/ws/battle?roomId=%s&playerId=%s&ticket=%s",
		strings.TrimRight(s.cfg.BattleWSBaseURL, "/"), room.RoomID, member.PlayerID, tok)
	return domain.ReconnectTicketResponse{
		Ok:           true,
		MatchID:      room.MatchID,
		RoomID:       room.RoomID,
		BattleTicket: tok,
		BattleWsUrl:  wsURL,
	}, nil
}

// HandleSettlementCallback 幂等处理独立战斗服的对局结算回调，推进永不过期战令经验与外观币。
func (s *PlatformService) HandleSettlementCallback(req domain.SettlementCallbackRequest) domain.SettlementCallbackResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.MatchID != "" && s.settledMatch[req.MatchID] {
		return domain.SettlementCallbackResponse{
			Ok:               true,
			MatchID:          req.MatchID,
			DuplicateIgnored: true,
			ProcessedPlayers: 0,
		}
	}
	if req.MatchID != "" {
		s.settledMatch[req.MatchID] = true
	}

	processed := 0
	for _, row := range req.Players {
		p, ok := s.players[row.PlayerID]
		if !ok {
			continue
		}
		p.MatchesPlayed++
		p.TotalKills += row.Kills
		p.TotalRevives += row.RevivesAssisted
		if req.Mode != "duel_1v1" && req.WavesCleared > p.BestWave {
			p.BestWave = req.WavesCleared
		}
		s.creditTravelPassXpLocked(p, row.PassXpEarned)
		nowUnix := time.Now().Unix()
		earnedCoins := row.FestiveCoins
		if p.LightCardExpiresAtUnix > nowUnix && earnedCoins > 0 {
			// 仙途轻享卡：结算纯外观招财灵币 +20%（0 战斗数值加成，绝无每日打卡要求）
			earnedCoins += (earnedCoins*20 + 99) / 100
		}
		p.FestiveCoins += earnedCoins
		p.ForgeEssence += 20 + req.WavesCleared*5 // 纯免费对局灵粹，绝不付费售卖
		recordRecentMatchLocked(p, row, req, nowUnix)
		processed++
	}
	if room, ok := s.rooms[req.RoomID]; ok {
		if room.Status != "finished" {
			room.Status = "finished"
			delete(s.roomByCode, room.RoomCode)
			s.finishedRoomIDs = append(s.finishedRoomIDs, room.RoomID)
			for len(s.finishedRoomIDs) > maxRetainedFinishedRooms {
				evictID := s.finishedRoomIDs[0]
				s.finishedRoomIDs = s.finishedRoomIDs[1:]
				if old, exists := s.rooms[evictID]; exists && old.Status == "finished" {
					delete(s.rooms, evictID)
				}
			}
		}
	}
	s.incEventLocked("match_settled")
	if len(req.Players) >= 5 {
		s.incEventLocked("five_player_match_settled")
	}
	s.persistLocked()

	return domain.SettlementCallbackResponse{
		Ok:               true,
		MatchID:          req.MatchID,
		DuplicateIgnored: false,
		ProcessedPlayers: processed,
	}
}

func grantItemToPlayer(p *domain.PlayerProfile, item monetization.CatalogItem) []string {
	if addDays := lightCardAddDays(item.ItemID); addDays > 0 {
		nowUnix := time.Now().Unix()
		base := p.LightCardExpiresAtUnix
		if base < nowUnix {
			base = nowUnix
		}
		p.LightCardExpiresAtUnix = base + int64(addDays)*86400
		return []string{item.ItemID}
	}
	if item.Consumable {
		return []string{item.ItemID}
	}
	var toGrant []string
	if len(item.BundleItemIDs) > 0 {
		toGrant = append(toGrant, item.BundleItemIDs...)
	}
	toGrant = append(toGrant, item.ItemID)

	granted := make([]string, 0, len(toGrant))
	for _, id := range toGrant {
		if !slices.Contains(p.OwnedItemIDs, id) {
			p.OwnedItemIDs = append(p.OwnedItemIDs, id)
			granted = append(granted, id)
		}
		switch id {
		case "perm_ad_free_card":
			p.HasPermanentAdFree = true
		case "travel_pass_spring_v1":
			p.TravelPassUnlocked = true
		case "theme_spring_golden_courtyard", "theme_immortal_tea_pavilion":
			if p.EquippedRoomThemeID == "" {
				p.EquippedRoomThemeID = id
			}
			clearTrialForCategoryLocked(p, "room_theme")
		case "vfx_talisman_golden_ingot", "vfx_sword_peach_blossom", "vfx_thunder_auspicious_dragon":
			if p.EquippedVfxID == "" {
				p.EquippedVfxID = id
			}
			clearTrialForCategoryLocked(p, "vfx_skin")
		case "formation_skin_bagua_gold":
			if p.EquippedFormationSkinID == "" {
				p.EquippedFormationSkinID = id
			}
			clearTrialForCategoryLocked(p, "formation_skin")
		case "card_frame_wuyue_jade":
			if p.EquippedCardFrameID == "" {
				p.EquippedCardFrameID = id
			}
			clearTrialForCategoryLocked(p, "card_frame")
		case "damage_font_spring_gold":
			if p.EquippedDamageStyleID == "" {
				p.EquippedDamageStyleID = id
			}
			clearTrialForCategoryLocked(p, "damage_style")
		case "seal_settlement_caishen":
			if p.EquippedSealID == "" {
				p.EquippedSealID = id
			}
			clearTrialForCategoryLocked(p, "settlement_seal")
		case "pet_gold_toad_cub", "pet_nian_lion_cub", "pet_jade_rabbit":
			if p.EquippedPetID == "" || p.EquippedPetID == "pet_fox_free" {
				p.EquippedPetID = id
			}
			clearTrialForCategoryLocked(p, "pet_skin")
		case "taunt_airdrop_caishen":
			if p.EquippedTauntID == "" {
				p.EquippedTauntID = id
			}
			clearTrialForCategoryLocked(p, "taunt_banner")
		}
		if strings.HasPrefix(id, "skin_") {
			clearTrialForCategoryLocked(p, "hero_skin")
		}
	}
	sort.Strings(p.OwnedItemIDs)
	return granted
}

func (s *PlatformService) refreshPlayerRoomsLocked(p *domain.PlayerProfile) {
	for _, r := range s.rooms {
		changed := false
		for i := range r.Members {
			if r.Members[i].PlayerID == p.PlayerID {
				r.Members[i] = buildRoomMember(p)
				changed = true
			}
		}
		if changed {
			recomputeTeamSharedTheme(r)
		}
	}
}

func buildRoomMember(p *domain.PlayerProfile) domain.RoomMember {
	nowUnix := time.Now().Unix()
	pruneExpiredTrialsLocked(p, nowUnix)

	skinID := p.EquippedSkinID
	if trialSkin := activeTrialItemForCategory(p, "hero_skin", nowUnix); trialSkin != "" {
		skinID = trialSkin
	}
	vfxID := p.EquippedVfxID
	if trialVfx := activeTrialItemForCategory(p, "vfx_skin", nowUnix); trialVfx != "" {
		vfxID = trialVfx
	}
	petID := p.EquippedPetID
	if petID == "" {
		petID = "pet_fox_free"
	}
	if trialPet := activeTrialItemForCategory(p, "pet_skin", nowUnix); trialPet != "" {
		petID = trialPet
	}
	tauntID := p.EquippedTauntID
	if trialTaunt := activeTrialItemForCategory(p, "taunt_banner", nowUnix); trialTaunt != "" {
		tauntID = trialTaunt
	}
	ownedTheme := p.EquippedRoomThemeID
	if trialTheme := activeTrialItemForCategory(p, "room_theme", nowUnix); trialTheme != "" {
		ownedTheme = trialTheme
	} else if ownedTheme == "" {
		if slices.Contains(p.OwnedItemIDs, "theme_spring_golden_courtyard") {
			ownedTheme = "theme_spring_golden_courtyard"
		} else if slices.Contains(p.OwnedItemIDs, "theme_immortal_tea_pavilion") {
			ownedTheme = "theme_immortal_tea_pavilion"
		}
	}
	ownedDlc := ""
	if slices.Contains(p.OwnedItemIDs, "dlc_classic_heroes_gallery") {
		ownedDlc = "dlc_classic_heroes_gallery"
	} else if slices.Contains(p.OwnedItemIDs, "dlc_ten_realms_expedition") {
		ownedDlc = "dlc_ten_realms_expedition"
	} else if slices.Contains(p.OwnedItemIDs, "dlc_founder_archive_pack") {
		ownedDlc = "dlc_founder_archive_pack"
	}
	return domain.RoomMember{
		PlayerID:        p.PlayerID,
		Nickname:        p.Nickname,
		HeroID:          p.SelectedHeroID,
		SkinID:          skinID,
		EquippedVfxID:   vfxID,
		EquippedPetID:   petID,
		EquippedTauntID: tauntID,
		OwnsRoomThemeID: ownedTheme,
		OwnsDlcID:       ownedDlc,
		Ready:           true,
	}
}

// recomputeTeamSharedTheme 实现开黑社交视觉裂变：只要房内任意一名队友拥有主题皮肤或 DLC，全队共享（0 数值）。
func recomputeTeamSharedTheme(room *domain.RoomView) {
	room.SharedRoomThemeID = "theme_daoist_courtyard_default"
	room.SharedByPlayerID = ""
	room.SharedByNickname = ""
	room.SharedDlcID = ""
	room.SharedDlcByPlayerID = ""
	room.SharedDlcByNickname = ""
	room.SharedThemeCombatBonus = 0
	for _, m := range room.Members {
		if room.SharedByPlayerID == "" && m.OwnsRoomThemeID != "" {
			room.SharedRoomThemeID = m.OwnsRoomThemeID
			room.SharedByPlayerID = m.PlayerID
			room.SharedByNickname = m.Nickname
		}
		if room.SharedDlcByPlayerID == "" && m.OwnsDlcID != "" {
			room.SharedDlcID = m.OwnsDlcID
			room.SharedDlcByPlayerID = m.PlayerID
			room.SharedDlcByNickname = m.Nickname
		}
	}
}

func cloneProfile(p *domain.PlayerProfile) domain.PlayerProfile {
	cp := *p
	nowUnix := time.Now().Unix()
	if cp.EquippedPetID == "" {
		cp.EquippedPetID = "pet_fox_free"
	}
	cp.PresetSlotCap = effectivePresetSlotCap(p, nowUnix)
	cp.HighlightSlotCap = effectiveHighlightSlotCap(p)
	cp.ClaimedFreeLevels = append([]int{}, p.ClaimedFreeLevels...)
	cp.ClaimedPaidLevels = append([]int{}, p.ClaimedPaidLevels...)
	cp.OwnedItemIDs = append([]string{}, p.OwnedItemIDs...)
	cp.TrialUsedItemIDs = append([]string{}, p.TrialUsedItemIDs...)
	cp.ActiveTrials = append([]domain.ActiveTrial{}, p.ActiveTrials...)
	cp.LoadoutPresets = make([]domain.LoadoutPreset, len(p.LoadoutPresets))
	for i, pr := range p.LoadoutPresets {
		pr.Affixes = append([]string{}, pr.Affixes...)
		cp.LoadoutPresets[i] = pr
	}
	cp.RecentMatches = append([]domain.MatchHighlight{}, p.RecentMatches...)
	cp.PinnedHighlights = append([]domain.MatchHighlight{}, p.PinnedHighlights...)
	cp.PassProgresses = make([]domain.TravelPassProgress, len(p.PassProgresses))
	for i, pr := range p.PassProgresses {
		cp.PassProgresses[i] = domain.TravelPassProgress{
			PassID:            pr.PassID,
			Unlocked:          pr.Unlocked,
			Xp:                pr.Xp,
			ClaimedFreeLevels: append([]int{}, pr.ClaimedFreeLevels...),
			ClaimedPaidLevels: append([]int{}, pr.ClaimedPaidLevels...),
		}
	}
	cp.ForgeTiers = make([]int, 4)
	copy(cp.ForgeTiers, p.ForgeTiers)
	return cp
}

func cloneRoom(r *domain.RoomView) domain.RoomView {
	cp := *r
	cp.Affixes = append([]string{}, r.Affixes...)
	cp.Members = append([]domain.RoomMember{}, r.Members...)
	cp.Celebrations = make([]domain.RoomCelebration, len(r.Celebrations))
	for i, c := range r.Celebrations {
		c.ClaimedPlayerIDs = append([]string{}, c.ClaimedPlayerIDs...)
		cp.Celebrations[i] = c
	}
	return cp
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, ch := range strings.ToLower(s) {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			b.WriteRune(ch)
		}
	}
	if b.Len() == 0 {
		return "user"
	}
	return b.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
