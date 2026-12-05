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
	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/ticket"
)

type Config struct {
	BattleHTTPBaseURL     string
	BattleWSBaseURL       string
	PlatformPublicBaseURL string
	SharedSecret          string
	RewardedAdSlotEnabled bool
}

type PlatformService struct {
	cfg           Config
	catalog       []monetization.CatalogItem
	catalogByID   map[string]monetization.CatalogItem
	passTiers     []monetization.PassTier
	antiWork      monetization.AntiWorkPolicy
	httpClient    *http.Client

	mu            sync.Mutex
	players       map[string]*domain.PlayerProfile
	tokenToPlayer map[string]string
	rooms         map[string]*domain.RoomView
	roomByCode    map[string]string
	settledMatch  map[string]bool
	seq           int64
}

func NewPlatformService(cfg Config) (*PlatformService, error) {
	items := monetization.DefaultCatalog()
	tiers := monetization.DefaultTravelPassTiers()
	if err := monetization.ValidateCatalog(items, tiers); err != nil {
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
	return &PlatformService{
		cfg:           cfg,
		catalog:       items,
		catalogByID:   byID,
		passTiers:     tiers,
		antiWork:      monetization.DefaultAntiWorkPolicy(),
		httpClient:    &http.Client{Timeout: 5 * time.Second},
		players:       make(map[string]*domain.PlayerProfile),
		tokenToPlayer: make(map[string]string),
		rooms:         make(map[string]*domain.RoomView),
		roomByCode:    make(map[string]string),
		settledMatch:  make(map[string]bool),
	}, nil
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
			FestiveCoins:      120, // 新手初始纯外观体验币，0 战斗数值
			ClaimedFreeLevels: []int{},
			ClaimedPaidLevels: []int{},
			OwnedItemIDs:      []string{},
		}
		s.players[playerID] = p
	} else {
		p.PlatformID = platformID
		if strings.TrimSpace(req.Nickname) != "" {
			p.Nickname = strings.TrimSpace(req.Nickname)
		}
	}

	sessTok := "sess_" + randomHex(12)
	s.tokenToPlayer[sessTok] = p.PlayerID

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
	return cloneProfile(p), nil
}

func (s *PlatformService) GetShopCatalog(playerID, platformID string) (domain.ShopCatalogResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var coins int
	var adFree bool
	owned := []string{}
	if p, ok := s.players[playerID]; ok {
		coins = p.FestiveCoins
		adFree = p.HasPermanentAdFree
		owned = append(owned, p.OwnedItemIDs...)
		if platformID == "" {
			platformID = p.PlatformID
		}
	}
	return domain.ShopCatalogResponse{
		Ok:                 true,
		PlatformPolicy:     monetization.BuildPlatformPolicy(platformID, s.cfg.RewardedAdSlotEnabled),
		AntiWorkPolicy:     s.antiWork,
		FestiveCoins:       coins,
		HasPermanentAdFree: adFree,
		OwnedItemIDs:       owned,
		Items:              append([]monetization.CatalogItem(nil), s.catalog...),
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
	if req.PayWithCoins {
		if item.PriceCoins <= 0 {
			return domain.PurchaseResponse{}, errors.New("item cannot be bought with coins")
		}
		if p.FestiveCoins < item.PriceCoins {
			return domain.PurchaseResponse{}, errors.New("insufficient festive coins")
		}
		p.FestiveCoins -= item.PriceCoins
	}

	granted := grantItemToPlayer(p, item)
	s.refreshPlayerRoomsLocked(p)

	return domain.PurchaseResponse{
		Ok:                 true,
		PurchasedItemID:    item.ItemID,
		GrantedItemIDs:     granted,
		CombatBonusGranted: 0,
		Profile:            cloneProfile(p),
	}, nil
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
	if req.PayWithCoins {
		if item.PriceCoins <= 0 || sender.FestiveCoins < item.PriceCoins {
			return domain.GiftResponse{}, errors.New("insufficient festive coins for gift")
		}
		sender.FestiveCoins -= item.PriceCoins
	}
	granted := grantItemToPlayer(target, item)
	s.refreshPlayerRoomsLocked(target)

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
		if !slices.Contains(p.OwnedItemIDs, req.ItemID) {
			return domain.PlayerProfile{}, errors.New("item not owned")
		}
		if item, exists := s.catalogByID[req.ItemID]; exists {
			switch item.Category {
			case "hero_skin":
				p.EquippedSkinID = item.ItemID
			case "vfx_skin":
				p.EquippedVfxID = item.ItemID
			case "room_theme":
				p.EquippedRoomThemeID = item.ItemID
			}
		}
	}
	s.refreshPlayerRoomsLocked(p)
	return cloneProfile(p), nil
}

func (s *PlatformService) GetTravelPassStatus(playerID string) (domain.TravelPassStatusResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[playerID]
	if !ok {
		return domain.TravelPassStatusResponse{}, errors.New("player not found")
	}
	return domain.TravelPassStatusResponse{
		Ok:                true,
		PassID:            "travel_pass_spring_v1",
		Title:             "新春招财游历通行证（永不过期）",
		NeverExpires:      true,
		ExpiresAtUnix:     0,
		Unlocked:          p.TravelPassUnlocked,
		CurrentXp:         p.TravelPassXp,
		ClaimedFreeLevels: append([]int(nil), p.ClaimedFreeLevels...),
		ClaimedPaidLevels: append([]int(nil), p.ClaimedPaidLevels...),
		Tiers:             append([]monetization.PassTier(nil), s.passTiers...),
	}, nil
}

func (s *PlatformService) ClaimTravelPass(req domain.ClaimPassRequest) (domain.PlayerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[req.PlayerID]
	if !ok {
		return domain.PlayerProfile{}, errors.New("player not found")
	}
	var tier *monetization.PassTier
	for i := range s.passTiers {
		if s.passTiers[i].Level == req.Level {
			tier = &s.passTiers[i]
			break
		}
	}
	if tier == nil {
		return domain.PlayerProfile{}, errors.New("pass tier not found")
	}
	if p.TravelPassXp < tier.RequiredXp {
		return domain.PlayerProfile{}, errors.New("not enough travel pass xp")
	}
	if req.PaidTrack {
		if !p.TravelPassUnlocked {
			return domain.PlayerProfile{}, errors.New("travel pass not unlocked")
		}
		if slices.Contains(p.ClaimedPaidLevels, tier.Level) {
			return domain.PlayerProfile{}, errors.New("paid tier already claimed")
		}
		p.ClaimedPaidLevels = append(p.ClaimedPaidLevels, tier.Level)
		p.FestiveCoins += tier.PaidRewardCoins
		if tier.PaidRewardItemID != "" {
			if item, ok := s.catalogByID[tier.PaidRewardItemID]; ok {
				grantItemToPlayer(p, item)
			}
		}
	} else {
		if slices.Contains(p.ClaimedFreeLevels, tier.Level) {
			return domain.PlayerProfile{}, errors.New("free tier already claimed")
		}
		p.ClaimedFreeLevels = append(p.ClaimedFreeLevels, tier.Level)
		p.FestiveCoins += tier.FreeRewardCoins
		if tier.FreeRewardItemID != "" {
			if item, ok := s.catalogByID[tier.FreeRewardItemID]; ok {
				grantItemToPlayer(p, item)
			}
		}
	}
	s.refreshPlayerRoomsLocked(p)
	return cloneProfile(p), nil
}

// ClaimRewardedAd 处理小游戏/移动端纯自愿激励视频奖励（PC端禁广告；首审默认关闭；永久免广告卡直接跳过播放领奖）。
func (s *PlatformService) ClaimRewardedAd(req domain.ClaimRewardedAdRequest) (domain.ClaimRewardedAdResponse, error) {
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

	const rewardCoins = 40
	if p.HasPermanentAdFree {
		p.FestiveCoins += rewardCoins
		return domain.ClaimRewardedAdResponse{
			Ok:                 true,
			SkippedViaAdFree:   true,
			RewardCoinsGranted: rewardCoins,
			CombatBonusGranted: 0,
			TotalFestiveCoins:  p.FestiveCoins,
			Message:            "永久免广告特权卡生效：已免播放直接领取招财灵币（纯外观货币，0 战斗数值）。",
		}, nil
	}
	if !policy.RewardedAdSlotEnabled {
		return domain.ClaimRewardedAdResponse{}, errors.New("rewarded ad slot disabled by server review gate")
	}
	p.FestiveCoins += rewardCoins
	return domain.ClaimRewardedAdResponse{
		Ok:                 true,
		SkippedViaAdFree:   false,
		RewardCoinsGranted: rewardCoins,
		CombatBonusGranted: 0,
		TotalFestiveCoins:  p.FestiveCoins,
		Message:            "已领取自愿观影礼袋：获得招财灵币（纯外观货币，0 战斗数值）。",
	}, nil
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
	if mode == "solo" {
		maxP = 1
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
	out := make([]domain.RoomView, 0, len(s.rooms))
	for _, r := range s.rooms {
		if r.Status != "finished" {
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
	recomputeTeamSharedTheme(room)
	s.seq++
	matchID := fmt.Sprintf("match_%d_%s", s.seq, randomHex(4))
	room.MatchID = matchID
	room.Status = "in_battle"

	expectedIDs := make([]string, 0, len(room.Members))
	for _, m := range room.Members {
		expectedIDs = append(expectedIDs, m.PlayerID)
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
			RoomThemeID:      snapshotRoom.SharedRoomThemeID,
			SharedByPlayerID: snapshotRoom.SharedByPlayerID,
			Affixes:          snapshotRoom.Affixes,
			IsReconnect:      false,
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
		RoomThemeID:      room.SharedRoomThemeID,
		SharedByPlayerID: room.SharedByPlayerID,
		Affixes:          room.Affixes,
		IsReconnect:      true,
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
		if req.WavesCleared > p.BestWave {
			p.BestWave = req.WavesCleared
		}
		p.TravelPassXp += row.PassXpEarned
		p.FestiveCoins += row.FestiveCoins
		processed++
	}
	if room, ok := s.rooms[req.RoomID]; ok {
		room.Status = "finished"
	}

	return domain.SettlementCallbackResponse{
		Ok:               true,
		MatchID:          req.MatchID,
		DuplicateIgnored: false,
		ProcessedPlayers: processed,
	}
}

func grantItemToPlayer(p *domain.PlayerProfile, item monetization.CatalogItem) []string {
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
		case "theme_spring_golden_courtyard":
			if p.EquippedRoomThemeID == "" {
				p.EquippedRoomThemeID = id
			}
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
	ownedTheme := p.EquippedRoomThemeID
	if ownedTheme == "" && slices.Contains(p.OwnedItemIDs, "theme_spring_golden_courtyard") {
		ownedTheme = "theme_spring_golden_courtyard"
	}
	return domain.RoomMember{
		PlayerID:        p.PlayerID,
		Nickname:        p.Nickname,
		HeroID:          p.SelectedHeroID,
		SkinID:          p.EquippedSkinID,
		OwnsRoomThemeID: ownedTheme,
		Ready:           true,
	}
}

// recomputeTeamSharedTheme 实现开黑社交视觉裂变：只要房内任意一名队友拥有主题皮肤，全队共享（0 数值）。
func recomputeTeamSharedTheme(room *domain.RoomView) {
	room.SharedRoomThemeID = "theme_daoist_courtyard_default"
	room.SharedByPlayerID = ""
	room.SharedThemeCombatBonus = 0
	for _, m := range room.Members {
		if m.OwnsRoomThemeID != "" {
			room.SharedRoomThemeID = m.OwnsRoomThemeID
			room.SharedByPlayerID = m.PlayerID
			return
		}
	}
}

func cloneProfile(p *domain.PlayerProfile) domain.PlayerProfile {
	cp := *p
	cp.ClaimedFreeLevels = append([]int(nil), p.ClaimedFreeLevels...)
	cp.ClaimedPaidLevels = append([]int(nil), p.ClaimedPaidLevels...)
	cp.OwnedItemIDs = append([]string(nil), p.OwnedItemIDs...)
	return cp
}

func cloneRoom(r *domain.RoomView) domain.RoomView {
	cp := *r
	cp.Affixes = append([]string(nil), r.Affixes...)
	cp.Members = append([]domain.RoomMember(nil), r.Members...)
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
